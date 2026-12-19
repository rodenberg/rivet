package collections

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/opencollection"
)

// fileState is what the scan keeps of each entry, to see changes.
type fileState struct {
	modified  time.Time
	size      int64
	directory bool
}

// requestRecord is the index entry of one request file.
type requestRecord struct {
	state   fileState
	header  domain.Item
	request *domain.Request
	parsed  *opencollection.Document
	raw     []byte
}

// folderRecord is a folder and its folder.yml, if any.
type folderRecord struct {
	folder domain.Folder
	parsed *opencollection.Document
	state  fileState
	exists bool
}

// loaded is an open collection in memory.
type loaded struct {
	entry      registryEntry
	collection domain.Collection
	parsed     *opencollection.Document
	missing    bool
	problem    string
	snapshot   map[string]fileState
	requests   map[string]*requestRecord
	folders    map[string]*folderRecord
	hasScripts bool
}

// alwaysIgnored are never part of a collection's tree.
var alwaysIgnored = map[string]bool{"node_modules": true, ".git": true}

// scan walks the collection folder and records every entry.
func scan(root string, ignore []string) (map[string]fileState, error) {
	ignored := map[string]bool{}
	for _, name := range ignore {
		ignored[strings.Trim(filepath.ToSlash(name), "/")] = true
	}
	snapshot := map[string]fileState{}
	err := filepath.WalkDir(root, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			if current == root {
				return err
			}
			return nil
		}
		if current == root {
			return nil
		}
		relative := toSlash(mustRelative(root, current))
		name := entry.Name()
		if entry.IsDir() {
			if alwaysIgnored[name] || ignored[relative] || ignored[name] || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
		} else if ignored[relative] || strings.HasPrefix(name, ".rivet-") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		snapshot[relative] = fileState{modified: info.ModTime(), size: info.Size(), directory: entry.IsDir()}
		return nil
	})
	return snapshot, err
}

func mustRelative(root string, target string) string {
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return target
	}
	return relative
}

// isRequestFile tells whether an entry of the snapshot is a request.
func isRequestFile(relative string, state fileState) bool {
	if state.directory {
		return false
	}
	base := path.Base(relative)
	if base == opencollection.CollectionFile || base == opencollection.FolderFile {
		return false
	}
	if strings.HasPrefix(relative, opencollection.EnvironmentsDirectory+"/") {
		return false
	}
	extension := strings.ToLower(path.Ext(base))
	return extension == ".yml" || extension == ".yaml"
}

// isFolder tells whether an entry is a folder of the tree.
func isFolder(relative string, state fileState) bool {
	return state.directory && relative != opencollection.EnvironmentsDirectory && !strings.HasPrefix(relative, opencollection.EnvironmentsDirectory+"/")
}

// fingerprint identifies the content of a file, to see a change on disk.
func fingerprint(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:12])
}

// refresh reads what changed since the last snapshot. Unchanged files keep
// their parsed record.
func (collection *loaded) refresh(snapshot map[string]fileState) {
	root := collection.entry.Path
	requests := map[string]*requestRecord{}
	folders := map[string]*folderRecord{}
	hasScripts := !collection.collection.Defaults.Scripts.Empty()
	for relative, state := range snapshot {
		switch {
		case isFolder(relative, state):
			record := collection.readFolder(relative, snapshot)
			hasScripts = hasScripts || !record.folder.Defaults.Scripts.Empty()
			folders[relative] = record
		case isRequestFile(relative, state):
			if previous, found := collection.requests[relative]; found && previous.state == state {
				requests[relative] = previous
			} else {
				requests[relative] = readRequestRecord(root, relative, state)
			}
			hasScripts = hasScripts || requests[relative].header.HasScripts
		}
	}
	collection.snapshot = snapshot
	collection.requests = requests
	collection.folders = folders
	collection.hasScripts = hasScripts
}

// readRequestRecord parses a request file for the index.
func readRequestRecord(root string, relative string, state fileState) *requestRecord {
	record := &requestRecord{state: state}
	record.header = domain.Item{RelativePath: relative, Kind: domain.ItemRequest, Name: strings.TrimSuffix(path.Base(relative), path.Ext(relative)), Type: domain.RequestHTTP, Method: "GET"}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		record.header.Broken = true
		record.header.Problem = err.Error()
		return record
	}
	record.raw = data
	parsed, err := opencollection.Parse(data)
	if err != nil {
		record.header.Broken = true
		record.header.Problem = err.Error()
		return record
	}
	request := opencollection.ReadRequest(parsed, relative)
	record.parsed = parsed
	record.request = &request
	record.header.Name = request.Name
	record.header.Type = request.Type
	record.header.Method = request.Method
	record.header.Sequence = request.Sequence
	record.header.Tags = request.Tags
	record.header.URL = request.URL
	record.header.Unsupported = !request.Type.Supported()
	record.header.HasScripts = !request.Scripts.Empty()
	return record
}

// tree builds the sidebar tree from the index.
func (collection *loaded) tree(expanded map[string]bool) domain.Item {
	root := domain.Item{Kind: domain.ItemFolder, Name: collection.collection.Name, Expanded: collection.entry.Expanded, Children: []domain.Item{}}
	folderPaths := make([]string, 0, len(collection.folders))
	for relative := range collection.folders {
		folderPaths = append(folderPaths, relative)
	}
	// Parents before children.
	sort.Slice(folderPaths, func(left, right int) bool {
		return strings.Count(folderPaths[left], "/") < strings.Count(folderPaths[right], "/") ||
			(strings.Count(folderPaths[left], "/") == strings.Count(folderPaths[right], "/") && folderPaths[left] < folderPaths[right])
	})
	children := map[string][]domain.Item{}
	for _, relative := range folderPaths {
		record := collection.folders[relative]
		item := domain.Item{
			RelativePath: relative, Kind: domain.ItemFolder, Name: record.folder.Name, Sequence: record.folder.Sequence,
			Tags: record.folder.Defaults.Tags, Expanded: expanded[relative], HasScripts: !record.folder.Defaults.Scripts.Empty(),
		}
		children[path.Dir(relative)] = append(children[path.Dir(relative)], item)
	}
	for relative, record := range collection.requests {
		children[path.Dir(relative)] = append(children[path.Dir(relative)], record.header)
	}
	var build func(parent string) []domain.Item
	build = func(parent string) []domain.Item {
		key := parent
		if key == "" {
			key = "."
		}
		items := children[key]
		sortItems(items)
		for index := range items {
			if items[index].Kind == domain.ItemFolder {
				items[index].Children = build(items[index].RelativePath)
			}
		}
		if items == nil {
			items = []domain.Item{}
		}
		return items
	}
	root.Children = build("")
	return root
}

// sortItems orders folders and requests together by seq, then by name.
func sortItems(items []domain.Item) {
	sort.SliceStable(items, func(left, right int) bool {
		if items[left].Sequence != items[right].Sequence {
			return items[left].Sequence < items[right].Sequence
		}
		return strings.ToLower(items[left].Name) < strings.ToLower(items[right].Name)
	})
}

// countRequests counts the request files.
func (collection *loaded) countRequests() int {
	return len(collection.requests)
}

// diff compares two snapshots.
func diff(previous map[string]fileState, current map[string]fileState) (changed []string, added []string, removed []string) {
	for relative, state := range current {
		old, found := previous[relative]
		switch {
		case !found:
			added = append(added, relative)
		case !state.directory && (old.modified != state.modified || old.size != state.size):
			changed = append(changed, relative)
		}
	}
	for relative := range previous {
		if _, found := current[relative]; !found {
			removed = append(removed, relative)
		}
	}
	sort.Strings(changed)
	sort.Strings(added)
	sort.Strings(removed)
	return changed, added, removed
}
