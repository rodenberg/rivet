// Package exporting writes things out of the app: a collection as a zip
// (it already is a folder), and an environment as JSON.
package exporting

import (
	"archive/zip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"rivet/src/shared/failures"
)

// Collections is what exporting needs of the collections feature.
type Collections interface {
	Folder(identifier string) (string, bool)
	Name(identifier string) string
	Ignored(identifier string) []string
}

// EnvironmentExporter writes an environment as JSON.
type EnvironmentExporter func(collectionIdentifier string, name string, target string, includeSecrets bool) error

// Service is bound to the frontend as Exporting.
type Service struct {
	collections Collections
	environment EnvironmentExporter
	chooseSave  func(title string, name string) (string, error)
}

// NewService returns the exporting service.
func NewService(collections Collections, environment EnvironmentExporter, chooseSave func(title string, name string) (string, error)) *Service {
	return &Service{collections: collections, environment: environment, chooseSave: chooseSave}
}

// ZipCollection saves a collection folder as a zip, without its ignored
// paths. It returns the path, or "" when cancelled.
func (service *Service) ZipCollection(collectionIdentifier string) (string, error) {
	folder, found := service.collections.Folder(collectionIdentifier)
	if !found {
		return "", failures.New(failures.KindNotFound, "This collection is not open.")
	}
	target, err := service.chooseSave("Export the collection", service.collections.Name(collectionIdentifier)+".zip")
	if err != nil || target == "" {
		return "", err
	}
	return target, ZipFolder(folder, target, service.collections.Ignored(collectionIdentifier))
}

// ZipFolder writes a folder into a zip, skipping ignored and hidden
// folders, with the folder's name as the top-level directory.
func ZipFolder(folder string, target string, ignore []string) error {
	output, err := os.Create(target)
	if err != nil {
		return err
	}
	archive := zip.NewWriter(output)
	ignored := map[string]bool{"node_modules": true, ".git": true}
	for _, name := range ignore {
		ignored[strings.Trim(filepath.ToSlash(name), "/")] = true
	}
	base := filepath.Base(folder)
	walkErr := filepath.WalkDir(folder, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(folder, current)
		relative = filepath.ToSlash(relative)
		if relative == "." {
			return nil
		}
		if ignored[relative] || ignored[entry.Name()] || (entry.IsDir() && strings.HasPrefix(entry.Name(), ".")) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		writer, err := archive.Create(base + "/" + relative)
		if err != nil {
			return err
		}
		input, err := os.Open(current)
		if err != nil {
			return err
		}
		defer input.Close()
		_, err = io.Copy(writer, input)
		return err
	})
	closeErr := archive.Close()
	fileErr := output.Close()
	if walkErr != nil {
		os.Remove(target)
		return walkErr
	}
	if closeErr != nil {
		return closeErr
	}
	return fileErr
}

// Environment saves an environment as JSON, with or without secret values.
// It returns the path, or "" when cancelled.
func (service *Service) Environment(collectionIdentifier string, name string, includeSecrets bool) (string, error) {
	target, err := service.chooseSave("Export the environment", name+".json")
	if err != nil || target == "" {
		return "", err
	}
	return target, service.environment(collectionIdentifier, name, target, includeSecrets)
}
