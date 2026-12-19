package collections

import (
	"os"
	"path"
	"path/filepath"

	"rivet/src/domain"
	"rivet/src/shared/opencollection"
)

// batch collects what many writes to one collection changed.
type batch struct {
	changed []string
	added   []string
}

// Batch runs work that writes many files of a collection, such as an
// import. Each file updates the index by itself, and the whole folder is
// read and the window told once, at the end, rather than after every file.
//
//wails:ignore
func (service *Service) Batch(identifier string, work func() error) error {
	service.mutex.Lock()
	_, nested := service.batches[identifier]
	if !nested {
		service.batches[identifier] = &batch{}
	}
	service.mutex.Unlock()
	if nested {
		return work()
	}
	// Also when the work panics or fails: what was written must show.
	defer func() {
		service.mutex.Lock()
		finished := service.batches[identifier]
		delete(service.batches, identifier)
		service.mutex.Unlock()
		service.rescan(identifier)
		service.changed(identifier, finished.changed, finished.added, nil, false)
	}()
	return work()
}

func (service *Service) batching(identifier string) bool {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	_, found := service.batches[identifier]
	return found
}

// wrote updates the index after one file was written: just that file in a
// batch, else the whole folder.
func (service *Service) wrote(identifier string, relativePath string) {
	service.mutex.Lock()
	collection, found := service.collections[identifier]
	_, batching := service.batches[identifier]
	if found && batching {
		collection.add(relativePath)
	}
	service.mutex.Unlock()
	if !batching {
		service.rescan(identifier)
	}
}

// add indexes one file that was written, and the folder it is in.
func (collection *loaded) add(relativePath string) {
	state, found := stateOf(collection.entry.Path, relativePath)
	if !found {
		return
	}
	collection.snapshot[relativePath] = state
	parent := path.Dir(relativePath)
	if parent != "." {
		if folderState, found := stateOf(collection.entry.Path, parent); found {
			collection.snapshot[parent] = folderState
			if _, known := collection.folders[parent]; !known || path.Base(relativePath) == opencollection.FolderFile {
				record := collection.readFolder(parent, collection.snapshot)
				collection.folders[parent] = record
				collection.hasScripts = collection.hasScripts || !record.folder.Defaults.Scripts.Empty()
			}
		}
	}
	if isRequestFile(relativePath, state) {
		record := readRequestRecord(collection.entry.Path, relativePath, state)
		collection.requests[relativePath] = record
		collection.hasScripts = collection.hasScripts || record.header.HasScripts
	}
}

func stateOf(root string, relativePath string) (fileState, bool) {
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(relativePath)))
	if err != nil {
		return fileState{}, false
	}
	return fileState{modified: info.ModTime(), size: info.Size(), directory: info.IsDir()}, true
}

// readFolder reads a folder's folder.yml, keeping the record of one that
// did not change.
func (collection *loaded) readFolder(relative string, snapshot map[string]fileState) *folderRecord {
	record := &folderRecord{folder: domain.Folder{RelativePath: relative, Name: path.Base(relative)}}
	folderFile := relative + "/" + opencollection.FolderFile
	folderState, found := snapshot[folderFile]
	if !found {
		return record
	}
	record.state = folderState
	record.exists = true
	if previous, found := collection.folders[relative]; found && previous.exists && previous.state == folderState {
		record.folder, record.parsed = previous.folder, previous.parsed
	} else if data, err := os.ReadFile(filepath.Join(collection.entry.Path, filepath.FromSlash(folderFile))); err == nil {
		if parsed, err := opencollection.Parse(data); err == nil {
			record.parsed = parsed
			record.folder = opencollection.ReadFolder(parsed, relative)
		}
	}
	return record
}
