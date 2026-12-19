package plugins

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
)

// disabledPluginsSettingKey stores the identifiers of the disabled plugins,
// as a JSON list.
const disabledPluginsSettingKey = "plugins.disabled"

// themeSourcePrefix starts the source of the themes a plugin contributes.
const themeSourcePrefix = "plugin:"

// ThemeSink receives the themes of a plugin.
type ThemeSink interface {
	SetPluginThemes(source string, themes []domain.Theme)
}

// SettingsStore remembers which plugins are disabled.
type SettingsStore interface {
	Get(key string) (string, bool, error)
	Set(key string, value string) error
}

// Dependencies are what the plugins service needs from the application.
type Dependencies struct {
	// Directory is the plugins folder, one folder per plugin.
	Directory string
	Themes    ThemeSink
	Settings  SettingsStore
	Publisher eventbus.Publisher
	// ShowFolder opens a folder in the Finder.
	ShowFolder func(path string) error
}

// Description is what the frontend shows of a plugin.
type Description struct {
	Identifier  string `json:"identifier"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Error       string `json:"error"`
	ThemeCount  int    `json:"themeCount"`
	// InterfaceCount counts the stylesheets, status bar items and commands.
	InterfaceCount  int    `json:"interfaceCount"`
	Directory       string `json:"directory"`
	ManifestVersion int    `json:"manifestVersion"`
}

// UserInterface is what an enabled plugin changes in the interface.
type UserInterface struct {
	PluginIdentifier string   `json:"pluginIdentifier"`
	PluginName       string   `json:"pluginName"`
	Styles           []string `json:"styles"`
	StatusBarItems   []Action `json:"statusBarItems"`
	Commands         []Action `json:"commands"`
}

// Service loads the plugins and lets the frontend enable and disable them.
type Service struct {
	directory  string
	themes     ThemeSink
	settings   SettingsStore
	publisher  eventbus.Publisher
	showFolder func(path string) error

	mutex          sync.Mutex
	descriptions   []Description
	userInterfaces []UserInterface
	appliedSources []string
}

// NewService returns the plugins service; call Reload to load them.
func NewService(dependencies Dependencies) *Service {
	return &Service{
		directory:  dependencies.Directory,
		themes:     dependencies.Themes,
		settings:   dependencies.Settings,
		publisher:  dependencies.Publisher,
		showFolder: dependencies.ShowFolder,
	}
}

// List returns the plugins found at the last load.
func (service *Service) List() []Description {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return append([]Description{}, service.descriptions...)
}

// UserInterface returns the interface changes of the enabled plugins, in the
// order they were loaded.
func (service *Service) UserInterface() []UserInterface {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return append([]UserInterface{}, service.userInterfaces...)
}

// Directory returns the folder plugins are installed in.
func (service *Service) Directory() string {
	return service.directory
}

// ShowDirectory opens the plugins folder in the Finder, creating it first
// when it is missing.
func (service *Service) ShowDirectory() error {
	if err := os.MkdirAll(service.directory, 0o700); err != nil {
		return fmt.Errorf("creating the plugins folder: %w", err)
	}
	if service.showFolder == nil {
		return failures.New(failures.KindNotSupported, "This build cannot open a folder.")
	}
	return service.showFolder(service.directory)
}

// SetEnabled enables or disables a plugin, then reloads the plugins.
func (service *Service) SetEnabled(identifier string, enabled bool) ([]Description, error) {
	disabled := service.disabledPlugins()
	if enabled {
		delete(disabled, identifier)
	} else {
		disabled[identifier] = true
	}
	names := make([]string, 0, len(disabled))
	for name := range disabled {
		names = append(names, name)
	}
	sort.Strings(names)
	encoded, err := json.Marshal(names)
	if err != nil {
		return nil, fmt.Errorf("encoding the disabled plugins: %w", err)
	}
	if err := service.settings.Set(disabledPluginsSettingKey, string(encoded)); err != nil {
		return nil, failures.Wrap(failures.KindInvalidInput, "Could not save the plugin choice.", err)
	}
	return service.Reload(), nil
}

// Reload reads every plugin folder again and applies the contributions of
// the enabled ones.
func (service *Service) Reload() []Description {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	for _, source := range service.appliedSources {
		service.applyThemes(source, nil)
	}
	service.appliedSources = nil
	service.descriptions = []Description{}
	service.userInterfaces = []UserInterface{}

	disabled := service.disabledPlugins()
	loaded := map[string]bool{}
	entries, _ := os.ReadDir(service.directory)
	for _, entry := range entries {
		// Dot folders are hidden ones.
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		directory := filepath.Join(service.directory, entry.Name())
		manifest, err := readManifest(directory)
		description := Description{
			Identifier:      manifest.Identifier,
			Name:            manifest.Name,
			Version:         manifest.Version,
			Description:     manifest.Description,
			Directory:       directory,
			ManifestVersion: manifest.APIVersion,
		}
		if description.Identifier == "" {
			description.Identifier = entry.Name()
		}
		if description.Name == "" {
			description.Name = entry.Name()
		}
		if err == nil && loaded[manifest.Identifier] {
			err = fmt.Errorf("another plugin already uses the identifier %s", manifest.Identifier)
		}
		description.Enabled = !disabled[description.Identifier]
		if err != nil {
			description.Error = err.Error()
			description.Enabled = false
		} else {
			loaded[manifest.Identifier] = true
			contributions := manifest.Contributes
			description.ThemeCount = len(contributions.Themes)
			description.InterfaceCount = len(contributions.styles) + len(contributions.StatusBarItems) + len(contributions.Commands)
		}
		if description.Enabled {
			source := themeSourcePrefix + manifest.Identifier
			service.applyThemes(source, manifest.Contributes.Themes)
			service.appliedSources = append(service.appliedSources, source)
			service.userInterfaces = append(service.userInterfaces, userInterfaceOf(manifest))
		}
		service.descriptions = append(service.descriptions, description)
	}

	if service.publisher != nil {
		service.publisher.Publish(domain.EventPluginsChanged, domain.PluginsChangedEvent{})
	}
	return append([]Description{}, service.descriptions...)
}

func (service *Service) applyThemes(source string, themes []domain.Theme) {
	if service.themes != nil {
		service.themes.SetPluginThemes(source, themes)
	}
}

func userInterfaceOf(manifest Manifest) UserInterface {
	contributions := manifest.Contributes
	return UserInterface{
		PluginIdentifier: manifest.Identifier,
		PluginName:       manifest.Name,
		Styles:           append([]string{}, contributions.styles...),
		StatusBarItems:   append([]Action{}, contributions.StatusBarItems...),
		Commands:         append([]Action{}, contributions.Commands...),
	}
}

func (service *Service) disabledPlugins() map[string]bool {
	disabled := map[string]bool{}
	if service.settings == nil {
		return disabled
	}
	value, found, err := service.settings.Get(disabledPluginsSettingKey)
	if err != nil || !found {
		return disabled
	}
	var names []string
	if json.Unmarshal([]byte(value), &names) != nil {
		return disabled
	}
	for _, name := range names {
		disabled[name] = true
	}
	return disabled
}
