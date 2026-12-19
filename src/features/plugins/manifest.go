// Package plugins loads plugins: folders holding a plugin.json manifest that
// contributes themes and changes to the interface (stylesheets, status bar
// items and commands). Rivet reads version 1 manifests only, which are
// declarative: a plugin runs no code, so it needs no permission. A plugin is
// installed by copying its folder into the plugins folder.
package plugins

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"rivet/src/domain"
)

// SupportedAPIVersion is the manifest version this application reads.
const SupportedAPIVersion = 1

// ManifestFileName is the name of the manifest at the root of a plugin.
const ManifestFileName = "plugin.json"

// Manifest describes a plugin and what it contributes.
type Manifest struct {
	APIVersion  int           `json:"apiVersion"`
	Identifier  string        `json:"identifier"`
	Name        string        `json:"name"`
	Version     string        `json:"version"`
	Description string        `json:"description"`
	Contributes Contributions `json:"contributes"`
}

// Contributions are what a plugin adds to the application.
type Contributions struct {
	Themes []domain.Theme `json:"themes"`
	// ThemeFiles are theme JSON files relative to the plugin folder.
	ThemeFiles []string `json:"themeFiles"`
	// Stylesheets are CSS files relative to the plugin folder, added to the
	// interface after its own styles.
	Stylesheets    []string `json:"stylesheets"`
	StatusBarItems []Action `json:"statusBarItems"`
	Commands       []Action `json:"commands"`

	// styles holds the content of the stylesheets, read with the manifest.
	styles []string
}

// Action is a status bar item or a command palette entry of a plugin. It
// opens a web page or runs a command of the application.
type Action struct {
	Identifier string `json:"identifier"`
	Title      string `json:"title"`
	Tooltip    string `json:"tooltip"`
	// Icon names an icon of the application, such as "external" or "globe".
	Icon string `json:"icon"`
	// URL is an http or https address opened in the browser.
	URL string `json:"url"`
	// Command is the identifier of a command of the application, such as
	// "settings.open".
	Command string `json:"command"`
	// Shortcut is the default keyboard shortcut of a command, such as "Mod+Alt+N".
	Shortcut string `json:"shortcut"`
}

// maximumStylesheetSize bounds the CSS a single stylesheet may hold.
const maximumStylesheetSize = 512 * 1024

// identifierPattern is what the identifier of a plugin or an action looks
// like, so that it can name a folder and a command.
var identifierPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func (action Action) validate(kind string) error {
	if strings.TrimSpace(action.Identifier) == "" || strings.TrimSpace(action.Title) == "" {
		return fmt.Errorf("every %s needs an identifier and a title", kind)
	}
	if !identifierPattern.MatchString(action.Identifier) {
		return fmt.Errorf("%s %s: the identifier may only hold letters, digits, dots, dashes and underscores", kind, action.Identifier)
	}
	hasURL := strings.TrimSpace(action.URL) != ""
	hasCommand := strings.TrimSpace(action.Command) != ""
	if hasURL == hasCommand {
		return fmt.Errorf("%s %s needs either a url or a command", kind, action.Identifier)
	}
	if hasURL {
		parsed, err := url.Parse(action.URL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("%s %s: the url must be an http or https address", kind, action.Identifier)
		}
	}
	return nil
}

// readManifest reads and validates the manifest of a plugin folder, loading
// its theme files and stylesheets.
func readManifest(directory string) (Manifest, error) {
	content, err := os.ReadFile(filepath.Join(directory, ManifestFileName))
	if err != nil {
		return Manifest{}, fmt.Errorf("reading %s: %w", ManifestFileName, err)
	}
	var manifest Manifest
	if err := json.Unmarshal(content, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("parsing %s: %w", ManifestFileName, err)
	}
	if manifest.APIVersion != SupportedAPIVersion {
		return manifest, fmt.Errorf("apiVersion %d is not supported, Rivet reads apiVersion %d",
			manifest.APIVersion, SupportedAPIVersion)
	}
	if strings.TrimSpace(manifest.Identifier) == "" || strings.TrimSpace(manifest.Name) == "" {
		return manifest, fmt.Errorf("a plugin needs an identifier and a name")
	}
	if !identifierPattern.MatchString(manifest.Identifier) {
		return manifest, fmt.Errorf("the identifier %s may only hold letters, digits, dots, dashes and underscores", manifest.Identifier)
	}

	for _, relativePath := range manifest.Contributes.ThemeFiles {
		theme, err := readThemeFile(directory, relativePath)
		if err != nil {
			return manifest, err
		}
		manifest.Contributes.Themes = append(manifest.Contributes.Themes, theme)
	}
	for _, theme := range manifest.Contributes.Themes {
		if err := theme.Validate(); err != nil {
			return manifest, fmt.Errorf("theme %s: %w", theme.Identifier, err)
		}
	}
	for _, relativePath := range manifest.Contributes.Stylesheets {
		style, err := readStylesheet(directory, relativePath)
		if err != nil {
			return manifest, err
		}
		manifest.Contributes.styles = append(manifest.Contributes.styles, style)
	}
	for _, action := range manifest.Contributes.StatusBarItems {
		if err := action.validate("status bar item"); err != nil {
			return manifest, err
		}
	}
	for _, action := range manifest.Contributes.Commands {
		if err := action.validate("command"); err != nil {
			return manifest, err
		}
	}
	return manifest, nil
}

// insidePlugin resolves a path of the manifest, refusing one that leaves the
// plugin folder.
func insidePlugin(directory string, relativePath string) (string, error) {
	cleaned := filepath.Clean(relativePath)
	if filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s must stay inside the plugin", relativePath)
	}
	return filepath.Join(directory, cleaned), nil
}

func readStylesheet(directory string, relativePath string) (string, error) {
	path, err := insidePlugin(directory, relativePath)
	if err != nil {
		return "", err
	}
	information, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("reading stylesheet %s: %w", relativePath, err)
	}
	if information.Size() > maximumStylesheetSize {
		return "", fmt.Errorf("stylesheet %s is larger than %d KiB", relativePath, maximumStylesheetSize/1024)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading stylesheet %s: %w", relativePath, err)
	}
	return string(content), nil
}

func readThemeFile(directory string, relativePath string) (domain.Theme, error) {
	path, err := insidePlugin(directory, relativePath)
	if err != nil {
		return domain.Theme{}, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return domain.Theme{}, fmt.Errorf("reading theme %s: %w", relativePath, err)
	}
	var theme domain.Theme
	if err := json.Unmarshal(content, &theme); err != nil {
		return domain.Theme{}, fmt.Errorf("parsing theme %s: %w", relativePath, err)
	}
	return theme, nil
}
