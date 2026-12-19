package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"rivet/src/shared/failures"
)

// Version is the version of the application, set at build time.
var Version = "0.1.0"

// ApplicationService gives the frontend what belongs to the window and the
// application itself: version, file choosers, links and quitting.
type ApplicationService struct {
	services *services
}

// About describes the application.
type About struct {
	Version       string `json:"version"`
	Platform      string `json:"platform"`
	DataDirectory string `json:"dataDirectory"`
	Logs          string `json:"logs"`
}

// About returns the version and where the data lives.
func (service *ApplicationService) About() About {
	return About{Version: Version, Platform: runtime.GOOS, DataDirectory: service.services.paths.Root, Logs: service.services.paths.Logs}
}

// ChooseFolder asks for a folder.
func (service *ApplicationService) ChooseFolder(title string, directory string) (string, error) {
	dialog := application.Get().Dialog.OpenFile().SetTitle(title).CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true)
	if directory != "" {
		dialog = dialog.SetDirectory(directory)
	}
	if service.services.mainWindow != nil {
		dialog = dialog.AttachToWindow(service.services.mainWindow)
	}
	return dialog.PromptForSingleSelection()
}

// ChooseFile asks for one file.
func (service *ApplicationService) ChooseFile(title string, directory string) (string, error) {
	dialog := application.Get().Dialog.OpenFile().SetTitle(title).CanChooseFiles(true).ShowHiddenFiles(true)
	if directory != "" {
		dialog = dialog.SetDirectory(directory)
	}
	if service.services.mainWindow != nil {
		dialog = dialog.AttachToWindow(service.services.mainWindow)
	}
	return dialog.PromptForSingleSelection()
}

// ChooseFiles asks for several files.
func (service *ApplicationService) ChooseFiles(title string) ([]string, error) {
	dialog := application.Get().Dialog.OpenFile().SetTitle(title).CanChooseFiles(true)
	if service.services.mainWindow != nil {
		dialog = dialog.AttachToWindow(service.services.mainWindow)
	}
	return dialog.PromptForMultipleSelection()
}

// chooseOneFile is ChooseFile for features.
func (service *ApplicationService) chooseOneFile(title string) (string, error) {
	return service.ChooseFile(title, "")
}

// chooseSave asks where to save a file.
func (service *ApplicationService) chooseSave(title string, name string) (string, error) {
	dialog := application.Get().Dialog.SaveFile().SetMessage(title).SetFilename(name).CanCreateDirectories(true)
	if service.services.mainWindow != nil {
		dialog = dialog.AttachToWindow(service.services.mainWindow)
	}
	return dialog.PromptForSingleSelection()
}

// OpenURL opens a web page in the browser.
func (service *ApplicationService) OpenURL(address string) error {
	if !strings.HasPrefix(address, "https://") && !strings.HasPrefix(address, "http://") {
		return failures.New(failures.KindInvalidInput, "Only web addresses are opened.")
	}
	return openInBrowser(address)
}

// RevealDataFolder shows the data folder in the Finder.
func (service *ApplicationService) RevealDataFolder() error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", service.services.paths.Root).Run()
	}
	return openInBrowser(service.services.paths.Root)
}

// CheckForChanges compares the collections with their folders now, as when
// the window comes to the front.
func (service *ApplicationService) CheckForChanges() {
	service.services.Collections.CheckForChanges()
}

// SetWindowFocused tells whether the window is in front.
func (service *ApplicationService) SetWindowFocused(focused bool) {
	service.services.Notifications.SetWindowFocused(focused)
}

// Quit quits the application.
func (service *ApplicationService) Quit() {
	application.Get().Quit()
}

// context is the background context of the application.
func (featureServices *services) context() context.Context {
	return context.Background()
}

// FolderOf returns a dropped folder, or the folder of a dropped file, for a
// setting that takes a folder.
func (service *ApplicationService) FolderOf(path string) string {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return path
	}
	return filepath.Dir(path)
}
