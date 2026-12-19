package importing

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"rivet/src/shared/failures"
	"rivet/src/shared/opencollection"
)

// Kinds of a dropped or chosen path.
const (
	// FoundCollection is a collection folder, to open as it is.
	FoundCollection = "collection"
	// FoundRequests is a file holding requests, to import.
	FoundRequests = "requests"
	// FoundEnvironment is a file holding only environments.
	FoundEnvironment = "environment"
	// FoundNothing is a path Rivet cannot use; its message says why.
	FoundNothing = "unsupported"
)

const (
	inspectDepth        = 4
	inspectFileLimit    = 200
	inspectMaximumBytes = 64 << 20
)

// importableExtensions are the files looked at inside a dropped folder. A
// file dropped by itself is read whatever its extension.
var importableExtensions = map[string]bool{".json": true, ".yaml": true, ".yml": true}

// Found is something Rivet can open or import at a path.
type Found struct {
	Path    string   `json:"path"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Preview *Preview `json:"preview"`
	Message string   `json:"message"`
}

// Inspect says what files and folders hold, before anything is opened or
// written. A folder that is not a collection is searched for collections and
// importable files.
func (service *Service) Inspect(paths []string) []Found {
	found := []Found{}
	seen := map[string]bool{}
	for _, path := range paths {
		for _, item := range service.inspectPath(filepath.Clean(path)) {
			if !seen[item.Path] {
				seen[item.Path] = true
				found = append(found, item)
			}
		}
	}
	// Collections first, then requests, then the environments they use.
	rank := map[string]int{FoundCollection: 0, FoundRequests: 1, FoundEnvironment: 2, FoundNothing: 3}
	sort.SliceStable(found, func(first, second int) bool { return rank[found[first].Kind] < rank[found[second].Kind] })
	return found
}

func (service *Service) inspectPath(path string) []Found {
	info, err := os.Stat(path)
	if err != nil {
		return []Found{unusable(path, filepath.Base(path)+" could not be read.")}
	}
	if !info.IsDir() {
		if filepath.Base(path) == opencollection.CollectionFile {
			return []Found{collectionAt(filepath.Dir(path))}
		}
		return []Found{service.inspectFile(path)}
	}
	if isCollection(path) {
		return []Found{collectionAt(path)}
	}
	if exists(filepath.Join(path, "bruno.json")) {
		return []Found{unusable(path, filepath.Base(path)+" uses Bruno's older .bru files, which Rivet cannot read yet.")}
	}
	found := service.inspectFolder(path)
	if len(found) == 0 {
		return []Found{unusable(path, "There is nothing in "+filepath.Base(path)+" that Rivet can open or import.")}
	}
	return found
}

// inspectFolder searches a folder that is not a collection itself. Files
// that are not importable are left out without a message.
func (service *Service) inspectFolder(root string) []Found {
	found := []Found{}
	files := 0
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path == root {
			return nil
		}
		hidden := strings.HasPrefix(entry.Name(), ".")
		if entry.IsDir() {
			relative, _ := filepath.Rel(root, path)
			if hidden || entry.Name() == "node_modules" || strings.Count(relative, string(filepath.Separator)) >= inspectDepth {
				return fs.SkipDir
			}
			if isCollection(path) {
				found = append(found, collectionAt(path))
				return fs.SkipDir
			}
			return nil
		}
		if hidden || !entry.Type().IsRegular() || !importableExtensions[strings.ToLower(filepath.Ext(path))] {
			return nil
		}
		if files++; files > inspectFileLimit {
			return fs.SkipAll
		}
		if item := service.inspectFile(path); item.Kind != FoundNothing {
			found = append(found, item)
		}
		return nil
	})
	return found
}

func (service *Service) inspectFile(path string) Found {
	if info, err := os.Stat(path); err == nil && info.Size() > inspectMaximumBytes {
		return unusable(path, filepath.Base(path)+" is too large to import.")
	}
	preview, err := service.Detect(Input{Path: path})
	if err != nil {
		return unusable(path, filepath.Base(path)+": "+failures.MessageOf(err))
	}
	item := Found{Path: path, Name: preview.Name, Kind: FoundRequests, Preview: &preview}
	if preview.Requests == 0 && preview.Environments > 0 {
		item.Kind = FoundEnvironment
	}
	return item
}

func unusable(path string, message string) Found {
	return Found{Path: path, Name: filepath.Base(path), Kind: FoundNothing, Message: message}
}

func collectionAt(folder string) Found {
	return Found{Path: folder, Name: filepath.Base(folder), Kind: FoundCollection}
}

func isCollection(folder string) bool {
	return exists(filepath.Join(folder, opencollection.CollectionFile))
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
