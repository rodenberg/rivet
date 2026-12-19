// Package applicationpaths locates the files Rivet keeps on this
// computer: its database, the global environments, the response bodies,
// user themes, plugins and logs.
package applicationpaths

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	applicationDirectoryName = "rivet"
	privateDirectoryMode     = 0o700
)

// Paths holds the absolute locations of the application files.
type Paths struct {
	Root string
	Logs string
}

// dataDirectoryVariable names another folder for the data, such as a fresh
// one to try a first launch without touching the real data.
const dataDirectoryVariable = "RIVET_DATA_DIRECTORY"

// Resolve returns the paths under the user configuration directory
// (~/Library/Application Support/rivet on macOS), or under the folder
// RIVET_DATA_DIRECTORY names, and creates the directories that must exist.
func Resolve() (Paths, error) {
	if directory := os.Getenv(dataDirectoryVariable); directory != "" {
		return ResolveAt(directory)
	}
	configurationDirectory, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, fmt.Errorf("locating the configuration directory: %w", err)
	}
	return ResolveAt(filepath.Join(configurationDirectory, applicationDirectoryName))
}

// ResolveAt returns the paths under an explicit root, used by tests.
func ResolveAt(root string) (Paths, error) {
	paths := Paths{Root: root, Logs: filepath.Join(root, "logs")}
	for _, directory := range []string{root, paths.ThemesDirectory(), paths.PluginsDirectory(), paths.EnvironmentsDirectory(), paths.ResponsesDirectory(), paths.Logs} {
		if err := os.MkdirAll(directory, privateDirectoryMode); err != nil {
			return Paths{}, fmt.Errorf("creating %s: %w", directory, err)
		}
	}
	return paths, nil
}

// DatabaseFile is the SQLite database: settings, open collections, tabs,
// drafts, history, cookies and runs.
func (paths Paths) DatabaseFile() string {
	return filepath.Join(paths.Root, "rivet.db")
}

// ThemesDirectory holds user themes, one JSON file per theme.
func (paths Paths) ThemesDirectory() string {
	return filepath.Join(paths.Root, "themes")
}

// PluginsDirectory holds plugins, one folder per plugin with its plugin.json.
func (paths Paths) PluginsDirectory() string {
	return filepath.Join(paths.Root, "plugins")
}

// EnvironmentsDirectory holds the global environments, one YAML file each.
func (paths Paths) EnvironmentsDirectory() string {
	return filepath.Join(paths.Root, "environments")
}

// ResponsesDirectory holds response bodies, by month.
func (paths Paths) ResponsesDirectory() string {
	return filepath.Join(paths.Root, "responses")
}

// LogFile is the app's own log.
func (paths Paths) LogFile() string {
	return filepath.Join(paths.Logs, "rivet.log")
}
