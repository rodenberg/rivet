// Package environments owns the environments: those of each collection in
// its environments folder, and the global ones in the app's data folder.
// Secret values live in the Keychain, never in the files. It also reads a
// collection's .env file for {{process.env.NAME}}.
package environments

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/interpolation"
	"rivet/src/shared/opencollection"
	"rivet/src/shared/preferences"
	"rivet/src/shared/secrets"
)

// GlobalScope is the collection identifier of global environments.
const GlobalScope = ""

// activeGlobalKey held the active global environment in earlier versions.
const activeGlobalKey = "environments.active_global"

// maximumExtendsDepth refuses loops and absurd chains of "extends".
const maximumExtendsDepth = 16

// Collections is what the service needs of the collections feature.
type Collections interface {
	Folder(identifier string) (string, bool)
	// Identifiers lists the open collections, in sidebar order.
	Identifiers() []string
	Name(identifier string) string
	// ActiveEnvironment is a collection's default environment, used until
	// the user chooses one.
	ActiveEnvironment(identifier string) string
}

// Dependencies wire the service.
type Dependencies struct {
	GlobalDirectory string
	Collections     Collections
	Secrets         secrets.Store
	Settings        preferences.Store
	Publisher       eventbus.Publisher
}

// Service is bound to the frontend as Environments.
type Service struct {
	globalDirectory string
	collections     Collections
	secrets         secrets.Store
	settings        preferences.Store
	publisher       eventbus.Publisher

	// writeMutex queues writes to environment files, from the dialog and
	// from scripts of sends running at the same time.
	writeMutex  sync.Mutex
	cacheMutex  sync.Mutex
	secretCache map[string]string
}

// NewService returns the environments service.
func NewService(dependencies Dependencies) *Service {
	return &Service{
		globalDirectory: dependencies.GlobalDirectory, collections: dependencies.Collections,
		secrets: dependencies.Secrets, settings: dependencies.Settings, publisher: dependencies.Publisher,
		secretCache: map[string]string{},
	}
}

// Summary describes an environment in the list.
type Summary struct {
	Name          string `json:"name"`
	Color         string `json:"color"`
	Extends       string `json:"extends"`
	VariableCount int    `json:"variableCount"`
	Active        bool   `json:"active"`
	Problem       string `json:"problem"`
}

// directory returns where a scope keeps its environment files.
func (service *Service) directory(collectionIdentifier string) (string, error) {
	if collectionIdentifier == GlobalScope {
		return service.globalDirectory, nil
	}
	folder, found := service.collections.Folder(collectionIdentifier)
	if !found {
		return "", failures.New(failures.KindNotFound, "This collection is not open.")
	}
	return filepath.Join(folder, opencollection.EnvironmentsDirectory), nil
}

func (service *Service) file(collectionIdentifier string, name string) (string, error) {
	directory, err := service.directory(collectionIdentifier)
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, safeName(name)+".yml"), nil
}

// safeName turns an environment name into a file name.
func safeName(name string) string {
	var builder strings.Builder
	for _, character := range strings.TrimSpace(name) {
		if character < ' ' || strings.ContainsRune(`/\:*?"<>|`, character) {
			builder.WriteRune('-')
			continue
		}
		builder.WriteRune(character)
	}
	return strings.Trim(builder.String(), " .")
}

// List returns the environments of a collection, or the global ones.
func (service *Service) List(collectionIdentifier string) ([]Summary, error) {
	environments, problems, err := service.readAll(collectionIdentifier)
	if err != nil {
		return nil, err
	}
	inUse := service.chosen()
	summaries := []Summary{}
	for _, environment := range environments {
		summaries = append(summaries, Summary{
			Name: environment.Name, Color: environment.Color, Extends: environment.Extends,
			VariableCount: len(environment.Variables), Active: inUse == domain.EnvironmentReference{CollectionIdentifier: collectionIdentifier, Name: environment.Name},
		})
	}
	for name, problem := range problems {
		summaries = append(summaries, Summary{Name: name, Problem: problem})
	}
	sort.Slice(summaries, func(left, right int) bool {
		return strings.ToLower(summaries[left].Name) < strings.ToLower(summaries[right].Name)
	})
	return summaries, nil
}

// readAll parses every environment file of a scope.
func (service *Service) readAll(collectionIdentifier string) ([]domain.Environment, map[string]string, error) {
	directory, err := service.directory(collectionIdentifier)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(directory)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("reading %s: %w", directory, err)
	}
	environments := []domain.Environment{}
	problems := map[string]string{}
	for _, entry := range entries {
		extension := strings.ToLower(filepath.Ext(entry.Name()))
		if entry.IsDir() || (extension != ".yml" && extension != ".yaml") {
			continue
		}
		fallback := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		environment, err := readFile(filepath.Join(directory, entry.Name()), fallback)
		if err != nil {
			problems[fallback] = err.Error()
			continue
		}
		environment.CollectionIdentifier = collectionIdentifier
		environments = append(environments, environment)
	}
	return environments, problems, nil
}

func readFile(path string, fallbackName string) (domain.Environment, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return domain.Environment{}, err
	}
	parsed, err := opencollection.Parse(data)
	if err != nil {
		return domain.Environment{}, err
	}
	return opencollection.ReadEnvironment(parsed, fallbackName), nil
}

// find returns the environment of a scope with this name.
func (service *Service) find(collectionIdentifier string, name string) (domain.Environment, string, error) {
	environments, _, err := service.readAll(collectionIdentifier)
	if err != nil {
		return domain.Environment{}, "", err
	}
	for _, environment := range environments {
		if environment.Name == name {
			path, err := service.pathOf(collectionIdentifier, name)
			return environment, path, err
		}
	}
	return domain.Environment{}, "", failures.New(failures.KindNotFound, "The environment "+name+" does not exist.")
}

// pathOf finds the file holding an environment: usually <name>.yml, but a
// file may hold another name.
func (service *Service) pathOf(collectionIdentifier string, name string) (string, error) {
	directory, err := service.directory(collectionIdentifier)
	if err != nil {
		return "", err
	}
	expected := filepath.Join(directory, safeName(name)+".yml")
	if environment, err := readFile(expected, safeName(name)); err == nil && environment.Name == name {
		return expected, nil
	}
	entries, _ := os.ReadDir(directory)
	for _, entry := range entries {
		candidate := filepath.Join(directory, entry.Name())
		if environment, err := readFile(candidate, strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))); err == nil && environment.Name == name {
			return candidate, nil
		}
	}
	return expected, nil
}

// secretName is the Keychain name of a secret variable.
func secretName(collectionIdentifier string, environment string, variable string) string {
	scope := collectionIdentifier
	if scope == GlobalScope {
		scope = "global"
	}
	return "rivet.environment." + scope + "." + environment + "." + variable
}

func (service *Service) secret(name string) (string, bool) {
	service.cacheMutex.Lock()
	if value, found := service.secretCache[name]; found {
		service.cacheMutex.Unlock()
		return value, true
	}
	service.cacheMutex.Unlock()
	value, found, err := service.secrets.Get(name)
	if err != nil || !found {
		return "", false
	}
	service.cacheMutex.Lock()
	service.secretCache[name] = value
	service.cacheMutex.Unlock()
	return value, true
}

func (service *Service) setSecret(name string, value string) error {
	if err := service.secrets.Set(name, value); err != nil {
		return fmt.Errorf("saving the secret in the Keychain: %w", err)
	}
	service.cacheMutex.Lock()
	service.secretCache[name] = value
	service.cacheMutex.Unlock()
	return nil
}

func (service *Service) deleteSecret(name string) {
	_ = service.secrets.Delete(name)
	service.cacheMutex.Lock()
	delete(service.secretCache, name)
	service.cacheMutex.Unlock()
}

// Read returns an environment for the dialog. Secret values are left out;
// SecretSet tells which ones have a value.
func (service *Service) Read(collectionIdentifier string, name string) (domain.Environment, error) {
	environment, _, err := service.find(collectionIdentifier, name)
	if err != nil {
		return domain.Environment{}, err
	}
	for index, variable := range environment.Variables {
		if variable.Secret {
			_, found := service.secret(secretName(collectionIdentifier, name, variable.Name))
			environment.Variables[index].Value = ""
			environment.Variables[index].SecretSet = found
		}
	}
	return environment, nil
}

// RevealSecret returns a secret value, for the eye button of the dialog.
func (service *Service) RevealSecret(collectionIdentifier string, environment string, variable string) (string, error) {
	value, _ := service.secret(secretName(collectionIdentifier, environment, variable))
	return value, nil
}

// Save writes an environment. originalName is its name before the edit, so
// a rename moves the file and the Keychain entries.
func (service *Service) Save(collectionIdentifier string, originalName string, environment domain.Environment) error {
	service.writeMutex.Lock()
	defer service.writeMutex.Unlock()
	return service.save(collectionIdentifier, originalName, environment)
}

func (service *Service) save(collectionIdentifier string, originalName string, environment domain.Environment) error {
	environment.Name = strings.TrimSpace(environment.Name)
	if environment.Name == "" {
		return failures.New(failures.KindInvalidInput, "An environment needs a name.")
	}
	seen := map[string]bool{}
	for _, variable := range environment.Variables {
		if !interpolation.ValidName(variable.Name) {
			return failures.New(failures.KindInvalidInput, "The variable name \""+variable.Name+"\" may contain only letters, digits, \"_\", \"-\" and \".\".")
		}
		if seen[variable.Name] {
			return failures.New(failures.KindInvalidInput, "The variable "+variable.Name+" appears twice.")
		}
		seen[variable.Name] = true
	}
	if err := service.checkExtends(collectionIdentifier, environment); err != nil {
		return err
	}
	var original *opencollection.Document
	var originalPath string
	var previous domain.Environment
	if originalName != "" {
		found, path, err := service.find(collectionIdentifier, originalName)
		if err == nil {
			previous, originalPath = found, path
			if data, err := os.ReadFile(path); err == nil {
				original, _ = opencollection.Parse(data)
			}
		}
	}
	if originalName != environment.Name {
		if _, _, err := service.find(collectionIdentifier, environment.Name); err == nil {
			return failures.New(failures.KindConflict, "An environment named "+environment.Name+" already exists.")
		}
	}
	// Secrets: a new value goes to the Keychain; a kept one moves with a
	// rename; a variable that is no longer secret takes its value back.
	for index, variable := range environment.Variables {
		newName := secretName(collectionIdentifier, environment.Name, variable.Name)
		if variable.Secret {
			if variable.SecretChanged || (variable.Value != "" && !variable.SecretSet) {
				if err := service.setSecret(newName, variable.Value); err != nil {
					return err
				}
			} else if oldValue, found := service.findPreviousSecret(collectionIdentifier, originalName, previous, variable.Name); found && newName != secretName(collectionIdentifier, originalName, variable.Name) {
				if err := service.setSecret(newName, oldValue); err != nil {
					return err
				}
			}
			environment.Variables[index].Value = ""
		}
	}
	for _, old := range previous.Variables {
		if !old.Secret {
			continue
		}
		oldName := secretName(collectionIdentifier, originalName, old.Name)
		stillSecret := false
		for _, variable := range environment.Variables {
			if variable.Name == old.Name && variable.Secret && originalName == environment.Name {
				stillSecret = true
			}
		}
		if !stillSecret {
			service.deleteSecret(oldName)
		}
	}
	data, err := opencollection.EncodeEnvironment(environment, original)
	if err != nil {
		return err
	}
	target, err := service.file(collectionIdentifier, environment.Name)
	if err != nil {
		return err
	}
	if originalPath != "" && originalName == environment.Name {
		target = originalPath
	} else {
		target = availableFile(target, originalPath)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := writeAtomically(target, data); err != nil {
		return err
	}
	if originalPath != "" && originalPath != target {
		_ = os.Remove(originalPath)
	}
	if renamed := (domain.EnvironmentReference{CollectionIdentifier: collectionIdentifier, Name: originalName}); originalName != "" && originalName != environment.Name && service.chosen() == renamed {
		_ = service.Use(collectionIdentifier, environment.Name)
	}
	service.publisher.Publish(domain.EventEnvironmentsChanged, domain.EnvironmentsChangedEvent{CollectionIdentifier: collectionIdentifier, Name: environment.Name})
	return nil
}

// availableFile keeps two environments out of one file. Names that differ
// only by characters safeName replaces, or only by case on a disk that
// ignores case, share a file name: the newcomer gets a numbered one. A
// file that is the environment's own original file is reused.
func availableFile(target string, originalPath string) string {
	extension := filepath.Ext(target)
	base := strings.TrimSuffix(target, extension)
	candidate := target
	for counter := 2; ; counter++ {
		information, err := os.Stat(candidate)
		if err != nil {
			return candidate
		}
		if originalPath != "" {
			if original, err := os.Stat(originalPath); err == nil && os.SameFile(information, original) {
				return originalPath
			}
		}
		candidate = fmt.Sprintf("%s %d%s", base, counter, extension)
	}
}

func (service *Service) findPreviousSecret(collectionIdentifier string, originalName string, previous domain.Environment, variable string) (string, bool) {
	if originalName == "" {
		return "", false
	}
	for _, old := range previous.Variables {
		if old.Name == variable && old.Secret {
			return service.secret(secretName(collectionIdentifier, originalName, variable))
		}
	}
	return "", false
}

// checkExtends refuses a parent that does not exist or makes a loop.
func (service *Service) checkExtends(collectionIdentifier string, environment domain.Environment) error {
	if environment.Extends == "" {
		return nil
	}
	if environment.Extends == environment.Name {
		return failures.New(failures.KindInvalidInput, "An environment cannot inherit from itself.")
	}
	environments, _, err := service.readAll(collectionIdentifier)
	if err != nil {
		return err
	}
	byName := map[string]domain.Environment{environment.Name: environment}
	for _, candidate := range environments {
		if candidate.Name != environment.Name {
			byName[candidate.Name] = candidate
		}
	}
	current := environment
	for depth := 0; current.Extends != ""; depth++ {
		parent, found := byName[current.Extends]
		if !found {
			return failures.New(failures.KindInvalidInput, "The environment "+current.Extends+" does not exist.")
		}
		if parent.Name == environment.Name || depth > maximumExtendsDepth {
			return failures.New(failures.KindInvalidInput, "These environments would inherit from each other in a loop.")
		}
		current = parent
	}
	return nil
}

// Create makes an empty environment.
func (service *Service) Create(collectionIdentifier string, name string) error {
	if _, _, err := service.find(collectionIdentifier, name); err == nil {
		return failures.New(failures.KindConflict, "An environment named "+name+" already exists.")
	}
	return service.Save(collectionIdentifier, "", domain.Environment{Name: name, Variables: []domain.EnvironmentVariable{}})
}

// Clone copies an environment, secrets included, under a new name.
func (service *Service) Clone(collectionIdentifier string, name string, newName string) error {
	environment, _, err := service.find(collectionIdentifier, name)
	if err != nil {
		return err
	}
	environment.Name = newName
	for index, variable := range environment.Variables {
		if variable.Secret {
			value, found := service.secret(secretName(collectionIdentifier, name, variable.Name))
			environment.Variables[index].Value = value
			environment.Variables[index].SecretChanged = found
		}
	}
	return service.Save(collectionIdentifier, "", environment)
}

// Delete removes an environment file and its secrets.
func (service *Service) Delete(collectionIdentifier string, name string) error {
	service.writeMutex.Lock()
	defer service.writeMutex.Unlock()
	environment, path, err := service.find(collectionIdentifier, name)
	if err != nil {
		return err
	}
	wasInUse := service.chosen() == domain.EnvironmentReference{CollectionIdentifier: collectionIdentifier, Name: name}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("deleting %s: %w", path, err)
	}
	for _, variable := range environment.Variables {
		if variable.Secret {
			service.deleteSecret(secretName(collectionIdentifier, name, variable.Name))
		}
	}
	if wasInUse {
		_ = service.Use(GlobalScope, "")
	}
	service.publisher.Publish(domain.EventEnvironmentsChanged, domain.EnvironmentsChangedEvent{CollectionIdentifier: collectionIdentifier, Name: name})
	return nil
}

// ReadDotEnv returns the collection's .env file.
func (service *Service) ReadDotEnv(collectionIdentifier string) (string, error) {
	folder, found := service.collections.Folder(collectionIdentifier)
	if !found {
		return "", failures.New(failures.KindNotFound, "This collection is not open.")
	}
	data, err := os.ReadFile(filepath.Join(folder, opencollection.DotEnvFile))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}

// SaveDotEnv writes the collection's .env file.
func (service *Service) SaveDotEnv(collectionIdentifier string, text string) error {
	folder, found := service.collections.Folder(collectionIdentifier)
	if !found {
		return failures.New(failures.KindNotFound, "This collection is not open.")
	}
	return writeAtomically(filepath.Join(folder, opencollection.DotEnvFile), []byte(text))
}

// ParseDotEnv reads NAME=value lines; quotes are removed and # starts a
// comment.
func ParseDotEnv(text string) map[string]string {
	values := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		name, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			quote := value[0]
			value = value[1 : len(value)-1]
			if quote == '"' {
				value = strings.NewReplacer(`\n`, "\n", `\"`, `"`, `\\`, `\`).Replace(value)
			}
		} else if index := strings.Index(value, " #"); index >= 0 {
			value = strings.TrimSpace(value[:index])
		}
		values[strings.TrimSpace(name)] = value
	}
	return values
}

func writeAtomically(target string, data []byte) error {
	temporary := target + ".rivet-tmp"
	if err := os.WriteFile(temporary, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", target, err)
	}
	if err := os.Rename(temporary, target); err != nil {
		os.Remove(temporary)
		return fmt.Errorf("writing %s: %w", target, err)
	}
	return nil
}
