package collections

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/failures"
)

// RequestContext is a request with everything it inherits.
type RequestContext struct {
	Collection      domain.Collection
	Folders         []domain.Folder // outermost first
	Request         domain.Request
	ScriptsAllowed  bool
	HistoryExcluded bool
}

// Context returns a request with its collection and folders.
//
//wails:ignore
func (service *Service) Context(identifier string, relativePath string) (RequestContext, error) {
	file, err := service.ReadRequest(identifier, relativePath)
	if err != nil {
		return RequestContext{}, err
	}
	context, err := service.FolderContext(identifier, path.Dir(relativePath))
	if err != nil {
		return RequestContext{}, err
	}
	context.Request = file.Request
	return context, nil
}

// FolderContext returns the collection and the folders down to a folder.
//
//wails:ignore
func (service *Service) FolderContext(identifier string, folderPath string) (RequestContext, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return RequestContext{}, err
	}
	service.mutex.Lock()
	defer service.mutex.Unlock()
	context := RequestContext{
		Collection:      collection.collection,
		ScriptsAllowed:  collection.entry.ScriptsAllowed == nil || *collection.entry.ScriptsAllowed,
		HistoryExcluded: collection.entry.HistoryExcluded,
	}
	if folderPath == "." {
		folderPath = ""
	}
	if folderPath != "" {
		parts := strings.Split(folderPath, "/")
		for index := range parts {
			current := strings.Join(parts[:index+1], "/")
			if record, found := collection.folders[current]; found {
				folder := record.folder
				folder.RelativePath = current
				context.Folders = append(context.Folders, folder)
			}
		}
	}
	return context, nil
}

// RequestsIn lists the requests of a collection or folder in sidebar order.
//
//wails:ignore
func (service *Service) RequestsIn(identifier string, scope string, includeSubfolders bool) ([]domain.Item, error) {
	root, err := service.Tree(identifier)
	if err != nil {
		return nil, err
	}
	start := root
	if scope != "" {
		found, ok := findItem(root, scope)
		if !ok {
			return nil, failures.New(failures.KindNotFound, "The folder "+scope+" is not there any more.")
		}
		start = found
	}
	requests := []domain.Item{}
	var walk func(item domain.Item, top bool)
	walk = func(item domain.Item, top bool) {
		for _, child := range item.Children {
			if child.Kind == domain.ItemRequest {
				child.Tags = append(append([]string{}, child.Tags...), inheritedTags(root, child.RelativePath)...)
				requests = append(requests, child)
			} else if includeSubfolders {
				walk(child, false)
			}
		}
	}
	walk(start, true)
	return requests, nil
}

// inheritedTags are the tags of the folders above a request.
func inheritedTags(root domain.Item, relativePath string) []string {
	tags := []string{}
	parts := strings.Split(relativePath, "/")
	for index := 1; index < len(parts); index++ {
		if folder, found := findItem(root, strings.Join(parts[:index], "/")); found {
			tags = append(tags, folder.Tags...)
		}
	}
	return tags
}

func findItem(item domain.Item, relativePath string) (domain.Item, bool) {
	for _, child := range item.Children {
		if child.RelativePath == relativePath {
			return child, true
		}
		if child.Kind == domain.ItemFolder && strings.HasPrefix(relativePath, child.RelativePath+"/") {
			return findItem(child, relativePath)
		}
	}
	return domain.Item{}, false
}

// FindRequest resolves a reference used by bru.runRequest or
// setNextRequest: a relative path, a path without ".yml", "Folder/Name"
// with display names, or a bare request name.
//
//wails:ignore
func (service *Service) FindRequest(identifier string, reference string) (string, bool) {
	collection, err := service.get(identifier)
	if err != nil {
		return "", false
	}
	service.mutex.Lock()
	defer service.mutex.Unlock()
	reference = strings.Trim(strings.TrimSpace(reference), "/")
	candidates := []string{reference, reference + ".yml", reference + ".yaml"}
	for _, candidate := range candidates {
		if _, found := collection.requests[candidate]; found {
			return candidate, true
		}
	}
	for relativePath, record := range collection.requests {
		displayPath := record.header.Name
		if folder := path.Dir(relativePath); folder != "." {
			names := []string{}
			parts := strings.Split(folder, "/")
			for index := range parts {
				current := strings.Join(parts[:index+1], "/")
				if folderRecord, found := collection.folders[current]; found {
					names = append(names, folderRecord.folder.Name)
				}
			}
			displayPath = strings.Join(append(names, record.header.Name), "/")
		}
		if displayPath == reference {
			return relativePath, true
		}
	}
	for relativePath, record := range collection.requests {
		if record.header.Name == reference {
			return relativePath, true
		}
	}
	return "", false
}

// ReadModule reads a .js file of the collection for require().
//
//wails:ignore
func (service *Service) ReadModule(identifier string, relativePath string) (string, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(service.inside(collection, relativePath))
	if err != nil {
		return "", failures.Wrap(failures.KindNotFound, "The script file "+relativePath+" is not in the collection.", err)
	}
	return string(data), nil
}

// Folder returns the folder path of an open collection.
//
//wails:ignore
func (service *Service) Folder(identifier string) (string, bool) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	collection, found := service.collections[identifier]
	if !found {
		return "", false
	}
	return collection.entry.Path, true
}

// Name returns the name of an open collection.
//
//wails:ignore
func (service *Service) Name(identifier string) string {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if collection, found := service.collections[identifier]; found {
		return collection.collection.Name
	}
	return ""
}

// ActiveEnvironment returns the environment a collection starts with: its
// default one, or the one that was active in earlier versions.
//
//wails:ignore
func (service *Service) ActiveEnvironment(identifier string) string {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if collection, found := service.collections[identifier]; found && collection.entry.ActiveEnvironment != nil {
		return *collection.entry.ActiveEnvironment
	}
	return ""
}

// Identifiers lists the open collections, in sidebar order.
//
//wails:ignore
func (service *Service) Identifiers() []string {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	entries := make([]registryEntry, 0, len(service.collections))
	for _, collection := range service.collections {
		entries = append(entries, collection.entry)
	}
	sort.Slice(entries, func(left, right int) bool { return entries[left].Position < entries[right].Position })
	identifiers := make([]string, 0, len(entries))
	for _, entry := range entries {
		identifiers = append(identifiers, entry.Identifier)
	}
	return identifiers
}

// watchInterval is how often the folders are compared with the index.
const watchInterval = 1200 * time.Millisecond

// startWatcher scans the open collections for outside changes. A scan of
// modification times is used rather than kqueue, which needs a descriptor
// per file and runs out on large collections.
func (service *Service) startWatcher() {
	service.mutex.Lock()
	if service.stopWatcher != nil {
		service.mutex.Unlock()
		return
	}
	stop := make(chan struct{})
	service.stopWatcher = stop
	service.mutex.Unlock()
	go func() {
		ticker := time.NewTicker(watchInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				service.CheckForChanges()
			}
		}
	}()
}

// CheckForChanges compares every open collection with its folder now, as
// when the window comes to the front.
func (service *Service) CheckForChanges() {
	service.mutex.Lock()
	identifiers := make([]string, 0, len(service.collections))
	for identifier := range service.collections {
		identifiers = append(identifiers, identifier)
	}
	service.mutex.Unlock()
	for _, identifier := range identifiers {
		if service.batching(identifier) {
			// Our own writes are in progress; they are read at the end.
			continue
		}
		service.checkCollection(identifier)
	}
}

func (service *Service) checkCollection(identifier string) {
	service.mutex.Lock()
	collection, found := service.collections[identifier]
	if !found {
		service.mutex.Unlock()
		return
	}
	root := collection.entry.Path
	ignore := collection.collection.Ignore
	wasMissing := collection.missing
	previous := collection.snapshot
	entry := collection.entry
	service.mutex.Unlock()

	if _, err := os.Stat(filepath.Join(root, "opencollection.yml")); err != nil {
		if !wasMissing {
			service.mutex.Lock()
			collection.missing = true
			collection.problem = "The folder " + root + " is not there any more."
			service.mutex.Unlock()
			service.registryChanged()
		}
		return
	}
	if wasMissing {
		reloaded := service.load(entry)
		service.mutex.Lock()
		service.collections[identifier] = reloaded
		service.mutex.Unlock()
		service.registryChanged()
		service.changed(identifier, nil, nil, nil, true)
		return
	}
	snapshot, err := scan(root, ignore)
	if err != nil {
		return
	}
	changed, added, removed := diff(previous, snapshot)
	if len(changed)+len(added)+len(removed) == 0 {
		return
	}
	// Our own writes are not outside changes.
	service.mutex.Lock()
	external := false
	for _, relative := range append(append(append([]string{}, changed...), added...), removed...) {
		absolute := filepath.Join(root, filepath.FromSlash(relative))
		state, present := snapshot[relative]
		written, own := service.ownWrites[absolute]
		if own && present && written.Equal(state.modified) {
			continue
		}
		if state.directory {
			continue
		}
		external = true
	}
	for absolute, written := range service.ownWrites {
		if time.Since(written) > time.Minute {
			delete(service.ownWrites, absolute)
		}
	}
	service.mutex.Unlock()
	if changedCollectionFile(changed) {
		reloaded := service.load(entry)
		service.mutex.Lock()
		service.collections[identifier] = reloaded
		service.mutex.Unlock()
		service.registryChanged()
	} else {
		service.mutex.Lock()
		collection.refresh(snapshot)
		service.mutex.Unlock()
	}
	if external {
		service.changed(identifier, changed, added, removed, true)
	}
}

func changedCollectionFile(changed []string) bool {
	for _, relative := range changed {
		if relative == "opencollection.yml" {
			return true
		}
	}
	return false
}
