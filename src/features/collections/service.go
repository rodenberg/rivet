// Package collections owns the collections: the registry of open folders,
// the tree index, reading and writing collection, folder and request files,
// renames, moves, clones and the Trash, and live reload when files change
// on disk.
package collections

import (
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/opencollection"
)

// Summary describes an open collection for the sidebar.
type Summary struct {
	Identifier         string `json:"identifier"`
	Name               string `json:"name"`
	Path               string `json:"path"`
	Position           int    `json:"position"`
	Expanded           bool   `json:"expanded"`
	ActiveEnvironment  string `json:"activeEnvironment"`
	Missing            bool   `json:"missing"`
	Problem            string `json:"problem"`
	ReadOnly           bool   `json:"readOnly"`
	RequestCount       int    `json:"requestCount"`
	HasScripts         bool   `json:"hasScripts"`
	ScriptsAllowed     *bool  `json:"scriptsAllowed"`
	HistoryExcluded    bool   `json:"historyExcluded"`
	DefaultEnvironment string `json:"defaultEnvironment"`
}

// Dependencies are what the service needs from the rest of the app.
type Dependencies struct {
	Database      *sql.DB
	Publisher     eventbus.Publisher
	DefaultFolder func() string
	// PathChanged lets tabs, drafts and runner orders follow a rename or a
	// move.
	PathChanged func(collectionIdentifier string, oldPath string, newPath string, newCollection string)
}

// Service is bound to the frontend as Collections.
type Service struct {
	repository    *repository
	publisher     eventbus.Publisher
	defaultFolder func() string
	pathChanged   func(string, string, string, string)

	mutex       sync.Mutex
	collections map[string]*loaded
	ownWrites   map[string]time.Time
	batches     map[string]*batch
	stopWatcher chan struct{}
}

// NewService returns the collections service.
func NewService(dependencies Dependencies) *Service {
	return &Service{
		repository:    &repository{database: dependencies.Database},
		publisher:     dependencies.Publisher,
		defaultFolder: dependencies.DefaultFolder,
		pathChanged:   dependencies.PathChanged,
		collections:   map[string]*loaded{},
		ownWrites:     map[string]time.Time{},
		batches:       map[string]*batch{},
	}
}

// Start loads the open collections and starts watching them.
//
//wails:ignore
func (service *Service) Start() error {
	entries, err := service.repository.open()
	if err != nil {
		return err
	}
	service.mutex.Lock()
	for _, entry := range entries {
		service.collections[entry.Identifier] = service.load(entry)
	}
	service.mutex.Unlock()
	service.startWatcher()
	return nil
}

// Stop stops watching.
//
//wails:ignore
func (service *Service) Stop() {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if service.stopWatcher != nil {
		close(service.stopWatcher)
		service.stopWatcher = nil
	}
}

// load reads a collection folder into memory.
func (service *Service) load(entry registryEntry) *loaded {
	collection := &loaded{entry: entry, requests: map[string]*requestRecord{}, folders: map[string]*folderRecord{}, snapshot: map[string]fileState{}}
	collection.collection = domain.Collection{Identifier: entry.Identifier, Name: entry.Name, Path: entry.Path, Ignore: opencollection.DefaultIgnore}
	data, err := os.ReadFile(filepath.Join(entry.Path, opencollection.CollectionFile))
	if err != nil {
		collection.missing = true
		collection.problem = "The folder " + entry.Path + " is not there any more."
		if _, statErr := os.Stat(entry.Path); statErr == nil {
			collection.problem = opencollection.CollectionFile + " could not be read: " + err.Error()
		}
		return collection
	}
	parsed, err := opencollection.Parse(data)
	if err != nil {
		collection.problem = opencollection.CollectionFile + " could not be read: " + err.Error()
		parsed = opencollection.NewDocument()
	}
	collection.parsed = parsed
	collection.collection = opencollection.ReadCollection(parsed)
	collection.collection.Identifier = entry.Identifier
	collection.collection.Path = entry.Path
	if collection.collection.Name == "" {
		collection.collection.Name = filepath.Base(entry.Path)
	}
	if collection.collection.Name != entry.Name {
		_ = service.repository.setName(entry.Identifier, collection.collection.Name)
		collection.entry.Name = collection.collection.Name
	}
	snapshot, err := scan(entry.Path, collection.collection.Ignore)
	if err != nil {
		collection.problem = err.Error()
		return collection
	}
	collection.refresh(snapshot)
	return collection
}

func (service *Service) summary(collection *loaded) Summary {
	summary := Summary{
		Identifier: collection.entry.Identifier, Name: collection.collection.Name, Path: collection.entry.Path,
		Position: collection.entry.Position, Expanded: collection.entry.Expanded, Missing: collection.missing,
		Problem: collection.problem, ReadOnly: collection.collection.ReadOnly, RequestCount: collection.countRequests(),
		HasScripts: collection.hasScripts, ScriptsAllowed: collection.entry.ScriptsAllowed,
		HistoryExcluded: collection.entry.HistoryExcluded, DefaultEnvironment: collection.collection.DefaultEnvironment,
	}
	if collection.entry.ActiveEnvironment != nil {
		summary.ActiveEnvironment = *collection.entry.ActiveEnvironment
	}
	return summary
}

// List returns the open collections in sidebar order.
func (service *Service) List() []Summary {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	summaries := []Summary{}
	for _, collection := range service.collections {
		summaries = append(summaries, service.summary(collection))
	}
	sort.Slice(summaries, func(left, right int) bool {
		if summaries[left].Position != summaries[right].Position {
			return summaries[left].Position < summaries[right].Position
		}
		return summaries[left].Name < summaries[right].Name
	})
	return summaries
}

// RecentlyClosed lists closed collections, for the welcome screen.
func (service *Service) RecentlyClosed() ([]Summary, error) {
	entries, err := service.repository.closed()
	if err != nil {
		return nil, err
	}
	summaries := []Summary{}
	for _, entry := range entries {
		_, statErr := os.Stat(filepath.Join(entry.Path, opencollection.CollectionFile))
		summaries = append(summaries, Summary{Identifier: entry.Identifier, Name: entry.Name, Path: entry.Path, Missing: statErr != nil})
	}
	return summaries, nil
}

// DefaultParentFolder is where new collections go unless the user picks
// another folder.
func (service *Service) DefaultParentFolder() string {
	if service.defaultFolder != nil {
		return service.defaultFolder()
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Rivet")
}

// Create makes a new collection folder with its opencollection.yml.
func (service *Service) Create(name string, parent string) (Summary, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Summary{}, failures.New(failures.KindInvalidInput, "A collection needs a name.")
	}
	if parent == "" {
		parent = service.DefaultParentFolder()
	}
	if err := os.MkdirAll(parent, directoryMode); err != nil {
		return Summary{}, fmt.Errorf("creating %s: %w", parent, err)
	}
	folder := filepath.Join(parent, SafeFileName(name))
	if _, err := os.Stat(folder); err == nil {
		return Summary{}, failures.New(failures.KindConflict, "The folder "+folder+" already exists. Choose another name or open it.")
	}
	collection := domain.Collection{Name: name, Ignore: opencollection.DefaultIgnore, ScriptFlow: domain.ScriptFlowSandwich}
	data, err := opencollection.EncodeCollection(collection, nil)
	if err != nil {
		return Summary{}, err
	}
	if err := writeAtomically(filepath.Join(folder, opencollection.CollectionFile), data); err != nil {
		return Summary{}, err
	}
	if err := os.MkdirAll(filepath.Join(folder, opencollection.EnvironmentsDirectory), directoryMode); err != nil {
		return Summary{}, err
	}
	return service.Open(folder)
}

// Open adds a folder that holds an opencollection.yml to the sidebar.
func (service *Service) Open(folder string) (Summary, error) {
	folder = filepath.Clean(folder)
	if strings.HasSuffix(folder, opencollection.CollectionFile) {
		folder = filepath.Dir(folder)
	}
	data, err := os.ReadFile(filepath.Join(folder, opencollection.CollectionFile))
	if err != nil {
		if _, legacyErr := os.Stat(filepath.Join(folder, opencollection.LegacyCollectionFile)); legacyErr == nil {
			return Summary{}, failures.New(failures.KindNotSupported, "This is a Bruno collection in the older .bru format, which Rivet cannot open yet. In Bruno, convert it to YAML first.")
		}
		return Summary{}, failures.New(failures.KindInvalidInput, "The folder "+folder+" has no "+opencollection.CollectionFile+", so it is not a collection.")
	}
	parsed, err := opencollection.Parse(data)
	if err != nil {
		return Summary{}, failures.New(failures.KindCollectionUnreadable, opencollection.CollectionFile+" could not be read: "+err.Error())
	}
	collection := opencollection.ReadCollection(parsed)
	if collection.Name == "" {
		collection.Name = filepath.Base(folder)
	}
	entry, err := service.repository.add(folder, collection.Name, collection.DefaultEnvironment)
	if err != nil {
		return Summary{}, err
	}
	loadedCollection := service.load(entry)
	service.mutex.Lock()
	service.collections[entry.Identifier] = loadedCollection
	summary := service.summary(loadedCollection)
	service.mutex.Unlock()
	service.registryChanged()
	return summary, nil
}

// Close removes a collection from the sidebar. The folder is not touched.
func (service *Service) Close(identifier string) error {
	if err := service.repository.close(identifier); err != nil {
		return err
	}
	service.mutex.Lock()
	delete(service.collections, identifier)
	service.mutex.Unlock()
	service.registryChanged()
	return nil
}

// Locate points a missing collection at its new folder.
func (service *Service) Locate(identifier string, folder string) (Summary, error) {
	if _, err := os.Stat(filepath.Join(folder, opencollection.CollectionFile)); err != nil {
		return Summary{}, failures.New(failures.KindInvalidInput, "The folder "+folder+" has no "+opencollection.CollectionFile+".")
	}
	if err := service.repository.setPath(identifier, filepath.Clean(folder)); err != nil {
		return Summary{}, err
	}
	entry, err := service.repository.byIdentifier(identifier)
	if err != nil {
		return Summary{}, err
	}
	loadedCollection := service.load(entry)
	service.mutex.Lock()
	service.collections[identifier] = loadedCollection
	summary := service.summary(loadedCollection)
	service.mutex.Unlock()
	service.registryChanged()
	return summary, nil
}

// Delete moves the collection folder to the Trash and closes it.
func (service *Service) Delete(identifier string) error {
	collection, err := service.get(identifier)
	if err != nil {
		return err
	}
	if err := moveToTrash(collection.entry.Path); err != nil {
		return err
	}
	if err := service.repository.close(identifier); err != nil {
		return err
	}
	service.mutex.Lock()
	delete(service.collections, identifier)
	service.mutex.Unlock()
	service.registryChanged()
	return nil
}

// Reorder sets the order of the collections in the sidebar.
func (service *Service) Reorder(identifiers []string) error {
	if err := service.repository.reorder(identifiers); err != nil {
		return err
	}
	service.mutex.Lock()
	for position, identifier := range identifiers {
		if collection, found := service.collections[identifier]; found {
			collection.entry.Position = position
		}
	}
	service.mutex.Unlock()
	service.registryChanged()
	return nil
}

// Tree returns the sidebar tree of a collection.
func (service *Service) Tree(identifier string) (domain.Item, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return domain.Item{}, err
	}
	states, err := service.repository.folderStates(identifier)
	if err != nil {
		return domain.Item{}, err
	}
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return collection.tree(states), nil
}

// SetExpanded opens or closes a collection in the sidebar.
func (service *Service) SetExpanded(identifier string, expanded bool) error {
	service.mutex.Lock()
	if collection, found := service.collections[identifier]; found {
		collection.entry.Expanded = expanded
	}
	service.mutex.Unlock()
	return service.repository.setExpanded(identifier, expanded)
}

// SetFolderExpanded opens or closes a folder in the sidebar.
func (service *Service) SetFolderExpanded(identifier string, relativePath string, expanded bool) error {
	return service.repository.setFolderExpanded(identifier, relativePath, expanded)
}

// SetScriptsAllowed records the answer to the scripts notice.
func (service *Service) SetScriptsAllowed(identifier string, allowed bool) error {
	if err := service.repository.setScriptsAllowed(identifier, allowed); err != nil {
		return err
	}
	service.mutex.Lock()
	if collection, found := service.collections[identifier]; found {
		collection.entry.ScriptsAllowed = &allowed
	}
	service.mutex.Unlock()
	service.registryChanged()
	return nil
}

// SetHistoryExcluded keeps a collection's sends out of the history.
func (service *Service) SetHistoryExcluded(identifier string, excluded bool) error {
	if err := service.repository.setHistoryExcluded(identifier, excluded); err != nil {
		return err
	}
	service.mutex.Lock()
	if collection, found := service.collections[identifier]; found {
		collection.entry.HistoryExcluded = excluded
	}
	service.mutex.Unlock()
	service.registryChanged()
	return nil
}

// RevealInFinder selects the collection, or one of its items, in the Finder.
func (service *Service) RevealInFinder(identifier string, relativePath string) error {
	collection, err := service.get(identifier)
	if err != nil {
		return err
	}
	return revealInFinder(filepath.Join(collection.entry.Path, filepath.FromSlash(relativePath)))
}

// ReadCollection returns the collection's settings.
func (service *Service) ReadCollection(identifier string) (domain.Collection, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return domain.Collection{}, err
	}
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return collection.collection, nil
}

// SaveCollection writes opencollection.yml.
func (service *Service) SaveCollection(identifier string, settings domain.Collection) error {
	collection, err := service.get(identifier)
	if err != nil {
		return err
	}
	if collection.collection.ReadOnly {
		return failures.New(failures.KindDenied, "This collection was made by a newer version of the format and is read-only.")
	}
	service.mutex.Lock()
	parsed := collection.parsed
	service.mutex.Unlock()
	data, err := opencollection.EncodeCollection(settings, parsed)
	if err != nil {
		return err
	}
	target := filepath.Join(collection.entry.Path, opencollection.CollectionFile)
	if err := service.write(target, data); err != nil {
		return err
	}
	reparsed, err := opencollection.Parse(data)
	if err != nil {
		return err
	}
	service.mutex.Lock()
	collection.parsed = reparsed
	settings.Identifier, settings.Path = identifier, collection.entry.Path
	collection.collection = opencollection.ReadCollection(reparsed)
	collection.collection.Identifier, collection.collection.Path = identifier, collection.entry.Path
	if collection.collection.Name != collection.entry.Name {
		collection.entry.Name = collection.collection.Name
		_ = service.repository.setName(identifier, collection.collection.Name)
	}
	service.mutex.Unlock()
	service.changed(identifier, []string{opencollection.CollectionFile}, nil, nil, false)
	service.registryChanged()
	return nil
}

// get returns a loaded collection or a not-found failure.
func (service *Service) get(identifier string) (*loaded, error) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	collection, found := service.collections[identifier]
	if !found {
		return nil, failures.New(failures.KindNotFound, "This collection is not open.")
	}
	if collection.missing {
		return collection, failures.New(failures.KindCollectionMissing, collection.problem)
	}
	return collection, nil
}

// write writes a file atomically and remembers it as our own change.
func (service *Service) write(target string, data []byte) error {
	if err := writeAtomically(target, data); err != nil {
		if strings.Contains(err.Error(), "no space left") {
			return failures.Wrap(failures.KindNoSpace, "The disk is full.", err)
		}
		return err
	}
	if info, err := os.Stat(target); err == nil {
		service.mutex.Lock()
		service.ownWrites[target] = info.ModTime()
		service.mutex.Unlock()
	}
	return nil
}

func (service *Service) registryChanged() {
	service.publisher.Publish(domain.EventCollectionsRegistryChanged, domain.RegistryChangedEvent{})
}

func (service *Service) changed(identifier string, changed []string, added []string, removed []string, external bool) {
	service.mutex.Lock()
	current, batching := service.batches[identifier]
	if batching {
		// The window hears of it once, when the batch ends.
		current.changed = append(append(current.changed, changed...), removed...)
		current.added = append(current.added, added...)
	}
	service.mutex.Unlock()
	if batching {
		return
	}
	service.publisher.Publish(domain.EventCollectionsChanged, domain.CollectionsChangedEvent{
		CollectionIdentifier: identifier, Changed: nonNil(changed), Added: nonNil(added), Removed: nonNil(removed), External: external,
	})
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// rescan reads a collection's folder again after our own change.
func (service *Service) rescan(identifier string) {
	service.mutex.Lock()
	collection, found := service.collections[identifier]
	service.mutex.Unlock()
	if !found {
		return
	}
	snapshot, err := scan(collection.entry.Path, collection.collection.Ignore)
	if err != nil {
		slog.Warn("reading a collection", "path", collection.entry.Path, "error", err)
		return
	}
	service.mutex.Lock()
	collection.refresh(snapshot)
	service.mutex.Unlock()
}
