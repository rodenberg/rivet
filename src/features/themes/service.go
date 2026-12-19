// Package themes loads the themes that restyle the interface and the
// terminals: bundled ones, JSON files of the user and plugin contributions.
package themes

import (
	"embed"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
)

//go:embed bundled/*.json
var bundledThemeFiles embed.FS

// Theme sources.
const (
	SourceBundled = "bundled"
	SourceUser    = "user"
)

// Registry lists the themes. User themes are read from their directory each
// time, so a dropped file appears after a refresh.
type Registry struct {
	directory string
	publisher eventbus.Publisher

	mutex        sync.RWMutex
	pluginThemes map[string][]domain.Theme
}

// NewRegistry returns the themes of the bundled set, the directory and the
// plugins.
func NewRegistry(directory string, publisher eventbus.Publisher) *Registry {
	return &Registry{directory: directory, publisher: publisher, pluginThemes: map[string][]domain.Theme{}}
}

// Service lets the frontend list the themes.
type Service struct {
	registry *Registry
}

// NewService returns the frontend facade of the registry.
func NewService(registry *Registry) *Service {
	return &Service{registry: registry}
}

// List returns every valid theme, ordered by name.
func (service *Service) List() []domain.Theme {
	return service.registry.List()
}

// Directory returns the directory of the user themes.
func (service *Service) Directory() string {
	return service.registry.directory
}

// List returns every valid theme, ordered by name.
func (registry *Registry) List() []domain.Theme {
	themes := readThemes(bundledThemeFiles, "bundled", SourceBundled)
	themes = append(themes, readThemes(os.DirFS(registry.directory), ".", SourceUser)...)

	registry.mutex.RLock()
	for _, contributed := range registry.pluginThemes {
		themes = append(themes, contributed...)
	}
	registry.mutex.RUnlock()

	sort.SliceStable(themes, func(first int, second int) bool { return themes[first].Name < themes[second].Name })
	return themes
}

// SetPluginThemes replaces the themes a plugin contributes.
func (registry *Registry) SetPluginThemes(source string, themes []domain.Theme) {
	registry.mutex.Lock()
	valid := []domain.Theme{}
	for _, theme := range themes {
		theme.Source = source
		if theme.Validate() == nil {
			valid = append(valid, theme)
		}
	}
	if len(valid) == 0 {
		delete(registry.pluginThemes, source)
	} else {
		registry.pluginThemes[source] = valid
	}
	registry.mutex.Unlock()
	registry.publisher.Publish(domain.EventThemesChanged, domain.ThemesChangedEvent{})
}

func readThemes(files fs.FS, directory string, source string) []domain.Theme {
	entries, err := fs.ReadDir(files, directory)
	if err != nil {
		return nil
	}
	themes := []domain.Theme{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		content, err := fs.ReadFile(files, filepath.ToSlash(filepath.Join(directory, entry.Name())))
		if err != nil {
			continue
		}
		var theme domain.Theme
		if json.Unmarshal(content, &theme) != nil {
			continue
		}
		theme.Source = source
		if theme.Validate() == nil {
			themes = append(themes, theme)
		}
	}
	return themes
}
