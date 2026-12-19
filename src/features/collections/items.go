package collections

import (
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"rivet/src/domain"
	"rivet/src/shared/failures"
	"rivet/src/shared/opencollection"
)

// RequestFile is a request with the fingerprint of the file it came from,
// so a save can tell whether the file changed on disk meanwhile.
type RequestFile struct {
	Request     domain.Request `json:"request"`
	Fingerprint string         `json:"fingerprint"`
}

// ReadRequest parses a request file.
func (service *Service) ReadRequest(identifier string, relativePath string) (RequestFile, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return RequestFile{}, err
	}
	record, err := service.freshRecord(collection, relativePath)
	if err != nil {
		return RequestFile{}, err
	}
	if record.request == nil {
		return RequestFile{}, failures.New(failures.KindCollectionUnreadable, path.Base(relativePath)+" could not be read: "+record.header.Problem)
	}
	return RequestFile{Request: *record.request, Fingerprint: fingerprint(record.raw)}, nil
}

// freshRecord returns the record of a request, reading the file again when
// it changed since the index saw it.
func (service *Service) freshRecord(collection *loaded, relativePath string) (*requestRecord, error) {
	target := filepath.Join(collection.entry.Path, filepath.FromSlash(relativePath))
	info, err := os.Stat(target)
	if err != nil {
		return nil, failures.New(failures.KindNotFound, "The request "+relativePath+" is not there any more.")
	}
	state := fileState{modified: info.ModTime(), size: info.Size()}
	service.mutex.Lock()
	record, found := collection.requests[relativePath]
	service.mutex.Unlock()
	if found && record.state == state {
		return record, nil
	}
	record = readRequestRecord(collection.entry.Path, relativePath, state)
	service.mutex.Lock()
	collection.requests[relativePath] = record
	service.mutex.Unlock()
	return record, nil
}

// ReadText returns a file of the collection as text, so a file that does
// not parse can be fixed in place.
func (service *Service) ReadText(identifier string, relativePath string) (string, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(service.inside(collection, relativePath))
	if err != nil {
		return "", failures.Wrap(failures.KindNotFound, "The file "+relativePath+" could not be read.", err)
	}
	return string(data), nil
}

// SaveText writes a file of the collection as text.
func (service *Service) SaveText(identifier string, relativePath string, text string) error {
	collection, err := service.get(identifier)
	if err != nil {
		return err
	}
	if err := service.write(service.inside(collection, relativePath), []byte(text)); err != nil {
		return err
	}
	service.rescan(identifier)
	service.changed(identifier, []string{relativePath}, nil, nil, false)
	return nil
}

// inside resolves a relative path, refusing one that leaves the collection.
func (service *Service) inside(collection *loaded, relativePath string) string {
	cleaned := path.Clean("/" + filepath.ToSlash(relativePath))
	return filepath.Join(collection.entry.Path, filepath.FromSlash(strings.TrimPrefix(cleaned, "/")))
}

// SaveRequest writes a request file. When baseFingerprint is given and the
// file changed on disk since, it refuses with file_conflict. Saving content
// that equals the file writes nothing.
func (service *Service) SaveRequest(identifier string, relativePath string, request domain.Request, baseFingerprint string) (RequestFile, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return RequestFile{}, err
	}
	if collection.collection.ReadOnly {
		return RequestFile{}, failures.New(failures.KindDenied, "This collection was made by a newer version of the format and is read-only.")
	}
	record, err := service.freshRecord(collection, relativePath)
	if err != nil {
		return RequestFile{}, err
	}
	if baseFingerprint != "" && record.raw != nil && fingerprint(record.raw) != baseFingerprint {
		return RequestFile{}, failures.New(failures.KindFileConflict, request.Name+" was changed on disk.")
	}
	if record.request != nil && sameRequest(*record.request, request, relativePath) {
		return RequestFile{Request: *record.request, Fingerprint: fingerprint(record.raw)}, nil
	}
	data, err := opencollection.EncodeRequest(request, record.parsed)
	if err != nil {
		return RequestFile{}, err
	}
	target := service.inside(collection, relativePath)
	if err := service.write(target, data); err != nil {
		return RequestFile{}, err
	}
	service.rescan(identifier)
	service.changed(identifier, []string{relativePath}, nil, nil, false)
	return service.ReadRequest(identifier, relativePath)
}

// sameRequest compares a saved request with an edited one, ignoring the
// path (which is not stored in the file).
func sameRequest(saved domain.Request, edited domain.Request, relativePath string) bool {
	saved.RelativePath, edited.RelativePath = relativePath, relativePath
	encodedSaved, errSaved := opencollection.EncodeRequest(saved, nil)
	encodedEdited, errEdited := opencollection.EncodeRequest(edited, nil)
	return errSaved == nil && errEdited == nil && reflect.DeepEqual(encodedSaved, encodedEdited)
}

// CreateRequest makes a new request file in a folder and returns its path.
func (service *Service) CreateRequest(identifier string, folderPath string, request domain.Request) (string, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(request.Name) == "" {
		request.Name = "New request"
	}
	if request.Type == "" {
		request.Type = collection.collection.Presets.RequestType
		if request.Type == "" {
			request.Type = domain.RequestHTTP
		}
	}
	if request.Method == "" {
		request.Method = "GET"
		if request.Type == domain.RequestGraphQL {
			request.Method = "POST"
		}
	}
	if request.URL == "" && collection.collection.Presets.BaseURL != "" {
		request.URL = collection.collection.Presets.BaseURL
	}
	if request.Auth.Mode == "" {
		request.Auth.Mode = domain.AuthInherit
	}
	if request.Body.Type == "" {
		request.Body.Type = domain.BodyNone
		if request.Type == domain.RequestGraphQL {
			request.Body.Type = domain.BodyGraphQL
		}
	}
	request.Sequence = service.nextSequence(collection, folderPath)
	directory := service.inside(collection, folderPath)
	name := uniqueName(directory, SafeFileName(request.Name), requestExtension, "")
	relativePath := joinRelative(folderPath, name)
	request.RelativePath = relativePath
	data, err := opencollection.EncodeRequest(request, nil)
	if err != nil {
		return "", err
	}
	if err := service.write(filepath.Join(directory, name), data); err != nil {
		return "", err
	}
	service.wrote(identifier, relativePath)
	service.changed(identifier, nil, []string{relativePath}, nil, false)
	return relativePath, nil
}

func joinRelative(folder string, name string) string {
	if folder == "" || folder == "." {
		return name
	}
	return folder + "/" + name
}

// nextSequence is one more than the highest seq in a folder.
func (service *Service) nextSequence(collection *loaded, folderPath string) int {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	parent := folderPath
	if parent == "" {
		parent = "."
	}
	highest := 0
	for relative, record := range collection.requests {
		if path.Dir(relative) == parent && record.header.Sequence > highest {
			highest = record.header.Sequence
		}
	}
	for relative, record := range collection.folders {
		if path.Dir(relative) == parent && record.folder.Sequence > highest {
			highest = record.folder.Sequence
		}
	}
	return highest + 1
}

// CreateFolder makes a folder with its folder.yml and returns its path.
func (service *Service) CreateFolder(identifier string, parentPath string, name string) (string, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(name) == "" {
		name = "New folder"
	}
	sequence := service.nextSequence(collection, parentPath)
	directory := service.inside(collection, parentPath)
	folderName := uniqueName(directory, SafeFileName(name), "", "")
	relativePath := joinRelative(parentPath, folderName)
	data, err := opencollection.EncodeFolder(domain.Folder{Name: strings.TrimSpace(name), Sequence: sequence, Defaults: domain.Defaults{Auth: domain.Auth{Mode: domain.AuthInherit}}}, nil)
	if err != nil {
		return "", err
	}
	if err := service.write(filepath.Join(directory, folderName, opencollection.FolderFile), data); err != nil {
		return "", err
	}
	service.wrote(identifier, relativePath+"/"+opencollection.FolderFile)
	service.changed(identifier, nil, []string{relativePath}, nil, false)
	return relativePath, nil
}

// ReadFolder returns a folder's settings.
func (service *Service) ReadFolder(identifier string, relativePath string) (domain.Folder, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return domain.Folder{}, err
	}
	service.mutex.Lock()
	defer service.mutex.Unlock()
	record, found := collection.folders[relativePath]
	if !found {
		return domain.Folder{}, failures.New(failures.KindNotFound, "The folder "+relativePath+" is not there any more.")
	}
	folder := record.folder
	folder.RelativePath = relativePath
	if folder.Defaults.Auth.Mode == "" {
		folder.Defaults.Auth.Mode = domain.AuthInherit
	}
	return folder, nil
}

// SaveFolder writes a folder.yml.
func (service *Service) SaveFolder(identifier string, folder domain.Folder) error {
	collection, err := service.get(identifier)
	if err != nil {
		return err
	}
	service.mutex.Lock()
	record, found := collection.folders[folder.RelativePath]
	service.mutex.Unlock()
	if !found {
		return failures.New(failures.KindNotFound, "The folder "+folder.RelativePath+" is not there any more.")
	}
	data, err := opencollection.EncodeFolder(folder, record.parsed)
	if err != nil {
		return err
	}
	if err := service.write(filepath.Join(service.inside(collection, folder.RelativePath), opencollection.FolderFile), data); err != nil {
		return err
	}
	service.wrote(identifier, folder.RelativePath+"/"+opencollection.FolderFile)
	service.changed(identifier, []string{folder.RelativePath}, nil, nil, false)
	return nil
}

// Rename changes the display name and the file or folder name, and returns
// the new relative path.
func (service *Service) Rename(identifier string, relativePath string, name string) (string, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", failures.New(failures.KindInvalidInput, "A name cannot be empty.")
	}
	service.mutex.Lock()
	_, isFolder := collection.folders[relativePath]
	service.mutex.Unlock()
	source := service.inside(collection, relativePath)
	directory := filepath.Dir(source)
	parent := path.Dir(relativePath)
	if parent == "." {
		parent = ""
	}
	if isFolder {
		folder, err := service.ReadFolder(identifier, relativePath)
		if err != nil {
			return "", err
		}
		folder.Name = name
		if err := service.SaveFolder(identifier, folder); err != nil {
			return "", err
		}
		newName := uniqueName(directory, SafeFileName(name), "", filepath.Base(source))
		newPath := joinRelative(parent, newName)
		if newPath != relativePath {
			if err := os.Rename(source, filepath.Join(directory, newName)); err != nil {
				return "", err
			}
			_ = service.repository.renameFolderStates(identifier, relativePath, newPath)
		}
		return service.finishMove(identifier, relativePath, newPath, identifier)
	}
	file, err := service.ReadRequest(identifier, relativePath)
	if err != nil {
		return "", err
	}
	file.Request.Name = name
	if _, err := service.SaveRequest(identifier, relativePath, file.Request, ""); err != nil {
		return "", err
	}
	newName := uniqueName(directory, SafeFileName(name), requestExtension, filepath.Base(source))
	newPath := joinRelative(parent, newName)
	if newPath != relativePath {
		if err := os.Rename(source, filepath.Join(directory, newName)); err != nil {
			return "", err
		}
	}
	return service.finishMove(identifier, relativePath, newPath, identifier)
}

// finishMove updates the index and tells the rest of the app.
func (service *Service) finishMove(identifier string, oldPath string, newPath string, targetIdentifier string) (string, error) {
	service.rescan(identifier)
	if targetIdentifier != identifier {
		service.rescan(targetIdentifier)
		service.changed(targetIdentifier, nil, []string{newPath}, nil, false)
		service.changed(identifier, nil, nil, []string{oldPath}, false)
	} else if oldPath != newPath {
		service.changed(identifier, nil, []string{newPath}, []string{oldPath}, false)
	} else {
		service.changed(identifier, []string{newPath}, nil, nil, false)
	}
	if service.pathChanged != nil && (oldPath != newPath || targetIdentifier != identifier) {
		service.pathChanged(identifier, oldPath, newPath, targetIdentifier)
	}
	return newPath, nil
}

// Move moves a request or folder into another folder, possibly of another
// collection, and returns its new path.
func (service *Service) Move(identifier string, relativePath string, targetIdentifier string, targetFolder string) (string, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return "", err
	}
	target, err := service.get(targetIdentifier)
	if err != nil {
		return "", err
	}
	if targetIdentifier == identifier && (targetFolder == relativePath || strings.HasPrefix(targetFolder, relativePath+"/")) {
		return "", failures.New(failures.KindInvalidInput, "A folder cannot be moved into itself.")
	}
	source := service.inside(collection, relativePath)
	directory := service.inside(target, targetFolder)
	base := filepath.Base(source)
	extension := filepath.Ext(base)
	info, err := os.Stat(source)
	if err != nil {
		return "", failures.New(failures.KindNotFound, "The item "+relativePath+" is not there any more.")
	}
	if info.IsDir() {
		extension = ""
	}
	newName := uniqueName(directory, strings.TrimSuffix(base, extension), extension, "")
	if filepath.Dir(source) == directory {
		newName = base
	}
	newPath := joinRelative(targetFolder, newName)
	if err := os.MkdirAll(directory, directoryMode); err != nil {
		return "", err
	}
	if err := os.Rename(source, filepath.Join(directory, newName)); err != nil {
		if err := copyTree(source, filepath.Join(directory, newName)); err != nil {
			return "", err
		}
		if err := moveToTrash(source); err != nil {
			return "", err
		}
	}
	// The moved item goes last in its new folder.
	if !info.IsDir() {
		if file, err := service.readAt(target, newPath); err == nil {
			file.Request.Sequence = service.nextSequence(target, targetFolder)
			service.rescan(targetIdentifier)
			if _, err := service.SaveRequest(targetIdentifier, newPath, file.Request, ""); err != nil {
				return "", err
			}
		}
	}
	return service.finishMove(identifier, relativePath, newPath, targetIdentifier)
}

// readAt reads a request file directly, before the index knows it.
func (service *Service) readAt(collection *loaded, relativePath string) (RequestFile, error) {
	info, err := os.Stat(service.inside(collection, relativePath))
	if err != nil {
		return RequestFile{}, err
	}
	record := readRequestRecord(collection.entry.Path, relativePath, fileState{modified: info.ModTime(), size: info.Size()})
	if record.request == nil {
		return RequestFile{}, failures.New(failures.KindCollectionUnreadable, record.header.Problem)
	}
	return RequestFile{Request: *record.request, Fingerprint: fingerprint(record.raw)}, nil
}

// Clone copies a request or folder beside the original as "<name> copy".
func (service *Service) Clone(identifier string, relativePath string) (string, error) {
	collection, err := service.get(identifier)
	if err != nil {
		return "", err
	}
	parent := path.Dir(relativePath)
	if parent == "." {
		parent = ""
	}
	service.mutex.Lock()
	folderRecord, isFolder := collection.folders[relativePath]
	service.mutex.Unlock()
	if isFolder {
		name := folderRecord.folder.Name + " copy"
		source := service.inside(collection, relativePath)
		folderName := uniqueName(filepath.Dir(source), SafeFileName(name), "", "")
		target := filepath.Join(filepath.Dir(source), folderName)
		if err := copyTree(source, target); err != nil {
			return "", err
		}
		newPath := joinRelative(parent, folderName)
		folder := folderRecord.folder
		folder.Name = name
		folder.Sequence = service.nextSequence(collection, parent)
		data, err := opencollection.EncodeFolder(folder, folderRecord.parsed)
		if err != nil {
			return "", err
		}
		if err := service.write(filepath.Join(target, opencollection.FolderFile), data); err != nil {
			return "", err
		}
		service.rescan(identifier)
		service.changed(identifier, nil, []string{newPath}, nil, false)
		return newPath, nil
	}
	file, err := service.ReadRequest(identifier, relativePath)
	if err != nil {
		return "", err
	}
	request := file.Request
	request.Name += " copy"
	request.Sequence = service.nextSequence(collection, parent)
	directory := service.inside(collection, parent)
	name := uniqueName(directory, SafeFileName(request.Name), requestExtension, "")
	newPath := joinRelative(parent, name)
	service.mutex.Lock()
	parsed := collection.requests[relativePath].parsed
	service.mutex.Unlock()
	data, err := opencollection.EncodeRequest(request, parsed)
	if err != nil {
		return "", err
	}
	if err := service.write(filepath.Join(directory, name), data); err != nil {
		return "", err
	}
	service.rescan(identifier)
	service.changed(identifier, nil, []string{newPath}, nil, false)
	return newPath, nil
}

// Trash moves a request or folder to the Trash.
func (service *Service) Trash(identifier string, relativePath string) error {
	collection, err := service.get(identifier)
	if err != nil {
		return err
	}
	if err := moveToTrash(service.inside(collection, relativePath)); err != nil {
		return err
	}
	service.rescan(identifier)
	service.changed(identifier, nil, nil, []string{relativePath}, false)
	return nil
}

// ReorderItems rewrites the seq of the items of one folder, in the given
// order. Only the items whose seq changes are written.
func (service *Service) ReorderItems(identifier string, folderPath string, relativePaths []string) error {
	collection, err := service.get(identifier)
	if err != nil {
		return err
	}
	changed := []string{}
	for position, relativePath := range relativePaths {
		sequence := position + 1
		service.mutex.Lock()
		folder, isFolder := collection.folders[relativePath]
		request, isRequest := collection.requests[relativePath]
		service.mutex.Unlock()
		switch {
		case isFolder && folder.folder.Sequence != sequence:
			updated := folder.folder
			updated.Sequence = sequence
			if updated.Defaults.Auth.Mode == "" {
				updated.Defaults.Auth.Mode = domain.AuthInherit
			}
			data, err := opencollection.EncodeFolder(updated, folder.parsed)
			if err != nil {
				return err
			}
			if err := service.write(filepath.Join(service.inside(collection, relativePath), opencollection.FolderFile), data); err != nil {
				return err
			}
			changed = append(changed, relativePath)
		case isRequest && request.request != nil && request.header.Sequence != sequence:
			updated := *request.request
			updated.Sequence = sequence
			data, err := opencollection.EncodeRequest(updated, request.parsed)
			if err != nil {
				return err
			}
			if err := service.write(service.inside(collection, relativePath), data); err != nil {
				return err
			}
			changed = append(changed, relativePath)
		}
	}
	_ = folderPath
	service.rescan(identifier)
	if len(changed) > 0 {
		service.changed(identifier, changed, nil, nil, false)
	}
	return nil
}

// SearchResult is a request found by the palette.
type SearchResult struct {
	CollectionIdentifier string             `json:"collectionIdentifier"`
	CollectionName       string             `json:"collectionName"`
	RelativePath         string             `json:"relativePath"`
	Name                 string             `json:"name"`
	Method               string             `json:"method"`
	Type                 domain.RequestType `json:"type"`
	URL                  string             `json:"url"`
}

// Requests lists every request of every open collection, for the palette.
func (service *Service) Requests() []SearchResult {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	results := []SearchResult{}
	for identifier, collection := range service.collections {
		for relativePath, record := range collection.requests {
			results = append(results, SearchResult{
				CollectionIdentifier: identifier, CollectionName: collection.collection.Name, RelativePath: relativePath,
				Name: record.header.Name, Method: record.header.Method, Type: record.header.Type, URL: record.header.URL,
			})
		}
	}
	sort.Slice(results, func(left, right int) bool {
		if results[left].CollectionName != results[right].CollectionName {
			return results[left].CollectionName < results[right].CollectionName
		}
		return results[left].RelativePath < results[right].RelativePath
	})
	return results
}
