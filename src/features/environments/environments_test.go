package environments

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/interpolation"
	"rivet/src/shared/opencollection"
	"rivet/src/shared/preferences"
	"rivet/src/shared/secrets"
)

const collectionIdentifier = "collection-1"

// fakeCollections stands in for the collections feature.
type fakeCollections struct {
	folders map[string]string
	active  map[string]string
}

func (collections *fakeCollections) Folder(identifier string) (string, bool) {
	folder, found := collections.folders[identifier]
	return folder, found
}

func (collections *fakeCollections) ActiveEnvironment(identifier string) string {
	return collections.active[identifier]
}

func (collections *fakeCollections) Identifiers() []string {
	identifiers := []string{}
	for identifier := range collections.folders {
		identifiers = append(identifiers, identifier)
	}
	sort.Strings(identifiers)
	return identifiers
}

func (collections *fakeCollections) Name(identifier string) string { return "Collection " + identifier }

type fixture struct {
	service     *Service
	secrets     *secrets.MemoryStore
	collections *fakeCollections
	settings    preferences.Memory
	folder      string
	global      string
	events      *[]eventbus.Event
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	folder := filepath.Join(root, "collection")
	global := filepath.Join(root, "global")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	store := secrets.NewMemoryStore()
	collections := &fakeCollections{folders: map[string]string{collectionIdentifier: folder}, active: map[string]string{}}
	settings := preferences.Memory{}
	bus := eventbus.New()
	events := &[]eventbus.Event{}
	bus.SubscribeAll(func(event eventbus.Event) { *events = append(*events, event) })
	service := NewService(Dependencies{GlobalDirectory: global, Collections: collections, Secrets: store, Settings: settings, Publisher: bus})
	return &fixture{service: service, secrets: store, collections: collections, settings: settings, folder: folder, global: global, events: events}
}

func (fixture *fixture) environmentsFolder() string {
	return filepath.Join(fixture.folder, opencollection.EnvironmentsDirectory)
}

func (fixture *fixture) save(t *testing.T, scope string, originalName string, environment domain.Environment) {
	t.Helper()
	if err := fixture.service.Save(scope, originalName, environment); err != nil {
		t.Fatalf("saving %s: %v", environment.Name, err)
	}
}

func (fixture *fixture) secret(name string) (string, bool) {
	value, found, _ := fixture.secrets.Get(name)
	return value, found
}

func (fixture *fixture) fileNames(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names
}

func plain(name string, value string) domain.EnvironmentVariable {
	return domain.EnvironmentVariable{Name: name, Value: value, Type: domain.ValueString}
}

func secretVariable(name string, value string) domain.EnvironmentVariable {
	return domain.EnvironmentVariable{Name: name, Value: value, Type: domain.ValueString, Secret: true, SecretChanged: true}
}

func summaryNames(summaries []Summary) []string {
	names := []string{}
	for _, summary := range summaries {
		names = append(names, summary.Name)
	}
	return names
}

func sameList(left []string, right ...string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func TestSaveKeepsSecretsOutOfTheFile(t *testing.T) {
	fixture := newFixture(t)
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Local", Color: "red", Variables: []domain.EnvironmentVariable{
		plain("baseUrl", "http://localhost:8080"),
		secretVariable("token", "s3cr3t-value"),
	}})
	data, err := os.ReadFile(filepath.Join(fixture.environmentsFolder(), "Local.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "s3cr3t-value") {
		t.Fatalf("the secret value is in the file:\n%s", data)
	}
	if !strings.Contains(string(data), "token") || !strings.Contains(string(data), "secret: true") || !strings.Contains(string(data), "http://localhost:8080") {
		t.Fatalf("the file is missing the variables:\n%s", data)
	}
	keychainName := "rivet.environment." + collectionIdentifier + ".Local.token"
	if value, found := fixture.secret(keychainName); !found || value != "s3cr3t-value" {
		t.Fatalf("the Keychain holds %q, %v", value, found)
	}

	// The dialog gets no secret value, only whether one is set.
	read, err := fixture.service.Read(collectionIdentifier, "Local")
	if err != nil {
		t.Fatal(err)
	}
	if read.Color != "red" || len(read.Variables) != 2 {
		t.Fatalf("read %+v", read)
	}
	token := read.Variables[1]
	if token.Value != "" || !token.SecretSet || !token.Secret {
		t.Fatalf("the secret reads as %+v", token)
	}
	if value, _ := fixture.service.RevealSecret(collectionIdentifier, "Local", "token"); value != "s3cr3t-value" {
		t.Fatalf("reveal gives %q", value)
	}

	// Saving the dialog back without a new value keeps the secret.
	read.Variables[0].Value = "http://localhost:9090"
	fixture.save(t, collectionIdentifier, "Local", read)
	if value, found := fixture.secret(keychainName); !found || value != "s3cr3t-value" {
		t.Fatalf("an untouched secret changed to %q, %v", value, found)
	}

	// A variable that is no longer secret goes back to the file and leaves
	// the Keychain.
	read.Variables[1] = plain("token", "now-plain")
	fixture.save(t, collectionIdentifier, "Local", read)
	if _, found := fixture.secret(keychainName); found {
		t.Fatal("the secret is still in the Keychain")
	}
	data, _ = os.ReadFile(filepath.Join(fixture.environmentsFolder(), "Local.yml"))
	if !strings.Contains(string(data), "now-plain") || strings.Contains(string(data), "secret: true") {
		t.Fatalf("the file is\n%s", data)
	}

	// Global environments live in the global folder with their own names.
	fixture.save(t, GlobalScope, "", domain.Environment{Name: "Personal", Variables: []domain.EnvironmentVariable{secretVariable("apiKey", "key")}})
	if names := fixture.fileNames(t, fixture.global); !sameList(names, "Personal.yml") {
		t.Fatalf("global files are %v", names)
	}
	if value, found := fixture.secret("rivet.environment.global.Personal.apiKey"); !found || value != "key" {
		t.Fatalf("the global secret is %q, %v", value, found)
	}
}

func TestRenameMovesSecrets(t *testing.T) {
	fixture := newFixture(t)
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Dev", Variables: []domain.EnvironmentVariable{plain("host", "dev.example.com"), secretVariable("token", "abc")}})
	if err := fixture.service.Use(collectionIdentifier, "Dev"); err != nil {
		t.Fatal(err)
	}
	read, err := fixture.service.Read(collectionIdentifier, "Dev")
	if err != nil {
		t.Fatal(err)
	}
	read.Name = "Development"
	fixture.save(t, collectionIdentifier, "Dev", read)

	if names := fixture.fileNames(t, fixture.environmentsFolder()); !sameList(names, "Development.yml") {
		t.Fatalf("files are %v", names)
	}
	if _, found := fixture.secret("rivet.environment." + collectionIdentifier + ".Dev.token"); found {
		t.Fatal("the old Keychain entry is still there")
	}
	if value, found := fixture.secret("rivet.environment." + collectionIdentifier + ".Development.token"); !found || value != "abc" {
		t.Fatalf("the new Keychain entry is %q, %v", value, found)
	}
	if active := fixture.service.InUse(); active != (domain.EnvironmentReference{CollectionIdentifier: collectionIdentifier, Name: "Development"}) {
		t.Fatalf("the environment in use is %+v", active)
	}
	values, err := fixture.service.Values(collectionIdentifier, "Development")
	if err != nil {
		t.Fatal(err)
	}
	if values["token"].Raw != "abc" || values["host"].Raw != "dev.example.com" {
		t.Fatalf("values are %+v", values)
	}

	// Renaming onto an existing environment is refused.
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Staging"})
	read, _ = fixture.service.Read(collectionIdentifier, "Development")
	read.Name = "Staging"
	if err := fixture.service.Save(collectionIdentifier, "Development", read); !failures.Is(err, failures.KindConflict) {
		t.Fatalf("renaming onto Staging gives %v", err)
	}

	// Clone copies the secrets under the new name.
	if err := fixture.service.Clone(collectionIdentifier, "Development", "Copy"); err != nil {
		t.Fatal(err)
	}
	if value, found := fixture.secret("rivet.environment." + collectionIdentifier + ".Copy.token"); !found || value != "abc" {
		t.Fatalf("the cloned secret is %q, %v", value, found)
	}
	if value, _ := fixture.secret("rivet.environment." + collectionIdentifier + ".Development.token"); value != "abc" {
		t.Fatal("cloning changed the original secret")
	}

	// Delete removes the file, its secrets and the active choice.
	if err := fixture.service.Delete(collectionIdentifier, "Development"); err != nil {
		t.Fatal(err)
	}
	if _, found := fixture.secret("rivet.environment." + collectionIdentifier + ".Development.token"); found {
		t.Fatal("Delete left the secret")
	}
	if active := fixture.service.InUse(); active.Name != "" {
		t.Fatalf("the environment in use is still %+v", active)
	}
	if names := fixture.fileNames(t, fixture.environmentsFolder()); !sameList(names, "Copy.yml", "Staging.yml") {
		t.Fatalf("files are %v", names)
	}
	if err := fixture.service.Delete(collectionIdentifier, "Development"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("deleting a missing environment gives %v", err)
	}
}

func TestExtendsChainAndLoopRefused(t *testing.T) {
	fixture := newFixture(t)
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Base"})
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Middle", Extends: "Base"})
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Leaf", Extends: "Middle"})

	cases := []struct {
		environment domain.Environment
		original    string
	}{
		{domain.Environment{Name: "Self", Extends: "Self"}, ""},
		{domain.Environment{Name: "Orphan", Extends: "Missing"}, ""},
		{domain.Environment{Name: "Base", Extends: "Leaf"}, "Base"},
		{domain.Environment{Name: "Base", Extends: "Middle"}, "Base"},
	}
	for _, testCase := range cases {
		err := fixture.service.Save(collectionIdentifier, testCase.original, testCase.environment)
		if !failures.Is(err, failures.KindInvalidInput) {
			t.Errorf("saving %+v gives %v", testCase.environment, err)
		}
	}
	read, err := fixture.service.Read(collectionIdentifier, "Base")
	if err != nil || read.Extends != "" {
		t.Fatalf("a refused save changed Base: %+v, %v", read, err)
	}
	summaries, err := fixture.service.List(collectionIdentifier)
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(summaryNames(summaries), "Base", "Leaf", "Middle") || summaries[1].Extends != "Middle" {
		t.Fatalf("list is %+v", summaries)
	}
}

func TestValuesIncludeInheritedAndSecrets(t *testing.T) {
	fixture := newFixture(t)
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Base", Variables: []domain.EnvironmentVariable{
		plain("host", "base.example.com"),
		plain("version", "1"),
		secretVariable("token", "base-token"),
		{Name: "off", Value: "x", Disabled: true},
	}})
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Child", Extends: "Base", Variables: []domain.EnvironmentVariable{
		plain("host", "child.example.com"),
		{Name: "retries", Value: "3", Type: domain.ValueNumber},
		{Name: "version", Value: "2", Disabled: true},
	}})
	values, err := fixture.service.Values(collectionIdentifier, "Child")
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]interpolation.Value{
		"host":    {Raw: "child.example.com", Type: domain.ValueString},
		"version": {Raw: "1", Type: domain.ValueString},
		"token":   {Raw: "base-token", Type: domain.ValueString, Secret: true},
		"retries": {Raw: "3", Type: domain.ValueNumber},
	}
	if len(values) != len(expected) {
		t.Fatalf("values are %+v", values)
	}
	for name, value := range expected {
		if values[name] != value {
			t.Errorf("%s is %+v, expected %+v", name, values[name], value)
		}
	}
	if empty, err := fixture.service.Values(collectionIdentifier, ""); err != nil || len(empty) != 0 {
		t.Fatalf("no environment gives %+v, %v", empty, err)
	}
	if missing, err := fixture.service.Values(collectionIdentifier, "Missing"); err != nil || len(missing) != 0 {
		t.Fatalf("a missing environment gives %+v, %v", missing, err)
	}

	// A loop written by hand does not hang.
	if err := os.WriteFile(filepath.Join(fixture.environmentsFolder(), "LoopA.yml"), []byte("name: LoopA\nextends: LoopB\nvariables:\n  - name: a\n    value: one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fixture.environmentsFolder(), "LoopB.yml"), []byte("name: LoopB\nextends: LoopA\nvariables:\n  - name: b\n    value: two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	looped, err := fixture.service.Values(collectionIdentifier, "LoopA")
	if err != nil {
		t.Fatal(err)
	}
	if looped["a"].Raw != "one" || looped["b"].Raw != "two" {
		t.Fatalf("looped values are %+v", looped)
	}
}

func TestSetVariableFromScripts(t *testing.T) {
	fixture := newFixture(t)
	dev := domain.EnvironmentReference{CollectionIdentifier: collectionIdentifier, Name: "Dev"}
	if err := fixture.service.SetVariable(fixture.service.InUse(), "x", "1", domain.ValueString); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("without an environment in use SetVariable gives %v", err)
	}
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Dev", Variables: []domain.EnvironmentVariable{
		plain("host", "a"),
		secretVariable("token", "old"),
		{Name: "flag", Value: "on", Type: domain.ValueString, Disabled: true},
	}})
	if err := fixture.service.Use(collectionIdentifier, "Dev"); err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct {
		name      string
		value     string
		valueType domain.ValueType
	}{
		{"host", "b", domain.ValueString},
		{"token", "new", domain.ValueString},
		{"flag", "on", domain.ValueString},
		{"count", "5", domain.ValueNumber},
	} {
		if err := fixture.service.SetVariable(dev, change.name, change.value, change.valueType); err != nil {
			t.Fatal(err)
		}
	}
	values, err := fixture.service.Values(collectionIdentifier, "Dev")
	if err != nil {
		t.Fatal(err)
	}
	if values["host"].Raw != "b" || values["flag"].Raw != "on" || values["count"] != (interpolation.Value{Raw: "5", Type: domain.ValueNumber}) {
		t.Fatalf("values are %+v", values)
	}
	if values["token"].Raw != "new" || !values["token"].Secret {
		t.Fatalf("the secret is %+v", values["token"])
	}
	data, _ := os.ReadFile(filepath.Join(fixture.environmentsFolder(), "Dev.yml"))
	if strings.Contains(string(data), "new") {
		t.Fatalf("a script wrote the secret into the file:\n%s", data)
	}

	// Writing the same value again does not touch the file.
	before, _ := os.Stat(filepath.Join(fixture.environmentsFolder(), "Dev.yml"))
	eventsBefore := len(*fixture.events)
	if err := fixture.service.SetVariable(dev, "host", "b", domain.ValueString); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(filepath.Join(fixture.environmentsFolder(), "Dev.yml"))
	if !before.ModTime().Equal(after.ModTime()) || len(*fixture.events) != eventsBefore {
		t.Fatal("an unchanged value rewrote the file")
	}

	if err := fixture.service.DeleteVariable(dev, "host"); err != nil {
		t.Fatal(err)
	}
	values, _ = fixture.service.Values(collectionIdentifier, "Dev")
	if _, found := values["host"]; found {
		t.Fatal("DeleteVariable left the variable")
	}
	if values["token"].Raw != "new" {
		t.Fatal("deleting another variable lost the secret")
	}
	if err := fixture.service.DeleteAllVariables(dev); err != nil {
		t.Fatal(err)
	}
	values, _ = fixture.service.Values(collectionIdentifier, "Dev")
	if len(values) != 0 {
		t.Fatalf("DeleteAllVariables left %+v", values)
	}
	if _, found := fixture.secret("rivet.environment." + collectionIdentifier + ".Dev.token"); found {
		t.Fatal("DeleteAllVariables left the secret in the Keychain")
	}

	// An environment of the app itself is written the same way.
	fixture.save(t, GlobalScope, "", domain.Environment{Name: "Personal"})
	if err := fixture.service.Use(GlobalScope, "Personal"); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.SetVariable(fixture.service.InUse(), "user", "ron", domain.ValueString); err != nil {
		t.Fatal(err)
	}
	if values, _ := fixture.service.Values(GlobalScope, "Personal"); values["user"].Raw != "ron" {
		t.Fatalf("global values are %+v", values)
	}
}

func writeFile(t *testing.T, directory string, name string, content string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const postmanEnvironment = `{
  "id": "1",
  "name": "Postman Dev",
  "values": [
    {"key": "baseUrl", "value": "https://dev.example.com", "type": "default", "enabled": true},
    {"key": "apiKey", "value": "postman-secret", "type": "secret", "enabled": true},
    {"key": "old", "value": "x", "enabled": false}
  ],
  "_postman_variable_scope": "environment"
}`

const brunoEnvironment = `{
  "name": "Bruno Prod",
  "color": "red",
  "variables": [
    {"name": "baseUrl", "value": "https://example.com", "enabled": true, "secret": false},
    {"name": "retries", "value": 3, "enabled": true, "secret": false, "type": "number"},
    {"name": "password", "value": "bruno-secret", "enabled": true, "secret": true},
    {"name": "empty", "value": null, "enabled": true, "secret": true}
  ]
}`

func TestImportPostmanAndBruno(t *testing.T) {
	fixture := newFixture(t)
	directory := t.TempDir()
	postman := writeFile(t, directory, "dev.postman_environment.json", postmanEnvironment)
	bruno := writeFile(t, directory, "prod.json", brunoEnvironment)
	yamlFile := writeFile(t, directory, "local.yml", "variables:\n  - name: host\n    value: localhost\n")
	broken := writeFile(t, directory, "broken.json", `{"name": "x"`)
	noVariables := writeFile(t, directory, "empty.json", `{"name": "nothing"}`)

	parsed, err := ParseEnvironmentFile(postman)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Name != "Postman Dev" || len(parsed.Variables) != 3 || !parsed.Variables[1].Secret || !parsed.Variables[1].SecretChanged || !parsed.Variables[2].Disabled {
		t.Fatalf("Postman parsed as %+v", parsed)
	}
	parsed, err = ParseEnvironmentFile(bruno)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Color != "red" || parsed.Variables[1].Value != "3" || parsed.Variables[1].Type != domain.ValueNumber || parsed.Variables[3].Value != "" || parsed.Variables[3].SecretChanged {
		t.Fatalf("Bruno parsed as %+v", parsed)
	}
	parsed, err = ParseEnvironmentFile(yamlFile)
	if err != nil || parsed.Name != "local" {
		t.Fatalf("YAML parsed as %+v, %v", parsed, err)
	}

	result, err := fixture.service.Import(collectionIdentifier, []string{postman, bruno, yamlFile, broken, noVariables}, "")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(result.Imported)
	if !sameList(result.Imported, "Bruno Prod", "Postman Dev", "local") || len(result.Problems) != 2 || len(result.Conflicts) != 0 {
		t.Fatalf("import result %+v", result)
	}
	if value, found := fixture.secret("rivet.environment." + collectionIdentifier + ".Postman Dev.apiKey"); !found || value != "postman-secret" {
		t.Fatalf("the Postman secret is %q, %v", value, found)
	}
	if value, found := fixture.secret("rivet.environment." + collectionIdentifier + ".Bruno Prod.password"); !found || value != "bruno-secret" {
		t.Fatalf("the Bruno secret is %q, %v", value, found)
	}
	for _, name := range fixture.fileNames(t, fixture.environmentsFolder()) {
		data, _ := os.ReadFile(filepath.Join(fixture.environmentsFolder(), name))
		if strings.Contains(string(data), "postman-secret") || strings.Contains(string(data), "bruno-secret") {
			t.Fatalf("%s holds a secret value:\n%s", name, data)
		}
	}
}

func TestImportConflicts(t *testing.T) {
	fixture := newFixture(t)
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Postman Dev", Variables: []domain.EnvironmentVariable{plain("baseUrl", "original"), secretVariable("stale", "old")}})
	file := writeFile(t, t.TempDir(), "dev.json", postmanEnvironment)

	result, err := fixture.service.Import(collectionIdentifier, []string{file}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(result.Conflicts, "Postman Dev") || len(result.Imported) != 0 {
		t.Fatalf("without an answer the import gives %+v", result)
	}
	if values, _ := fixture.service.Values(collectionIdentifier, "Postman Dev"); values["baseUrl"].Raw != "original" {
		t.Fatal("an unanswered conflict wrote the file")
	}

	result, _ = fixture.service.Import(collectionIdentifier, []string{file}, ConflictSkip)
	if !sameList(result.Skipped, "Postman Dev") || len(result.Imported) != 0 {
		t.Fatalf("skip gives %+v", result)
	}

	result, _ = fixture.service.Import(collectionIdentifier, []string{file}, ConflictKeepBoth)
	if !sameList(result.Imported, "Postman Dev 2") {
		t.Fatalf("keep both gives %+v", result)
	}
	result, _ = fixture.service.Import(collectionIdentifier, []string{file}, ConflictKeepBoth)
	if !sameList(result.Imported, "Postman Dev 3") {
		t.Fatalf("keep both again gives %+v", result)
	}

	result, _ = fixture.service.Import(collectionIdentifier, []string{file}, ConflictReplace)
	if !sameList(result.Imported, "Postman Dev") {
		t.Fatalf("replace gives %+v", result)
	}
	values, _ := fixture.service.Values(collectionIdentifier, "Postman Dev")
	if values["baseUrl"].Raw != "https://dev.example.com" || values["apiKey"].Raw != "postman-secret" {
		t.Fatalf("after replace %+v", values)
	}
	if _, found := values["stale"]; found {
		t.Fatal("replace kept a variable of the old environment")
	}
	if _, found := fixture.secret("rivet.environment." + collectionIdentifier + ".Postman Dev.stale"); found {
		t.Fatal("replace left the old secret in the Keychain")
	}
	summaries, _ := fixture.service.List(collectionIdentifier)
	if !sameList(summaryNames(summaries), "Postman Dev", "Postman Dev 2", "Postman Dev 3") {
		t.Fatalf("environments are %v", summaryNames(summaries))
	}
}

func TestExportWithAndWithoutSecrets(t *testing.T) {
	fixture := newFixture(t)
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Dev", Color: "blue", Extends: "", Variables: []domain.EnvironmentVariable{
		plain("host", "dev.example.com"),
		{Name: "retries", Value: "3", Type: domain.ValueNumber, Disabled: true},
		secretVariable("token", "abc"),
	}})
	directory := t.TempDir()
	read := func(path string) exportedEnvironment {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var exported exportedEnvironment
		if err := json.Unmarshal(data, &exported); err != nil {
			t.Fatal(err)
		}
		return exported
	}
	without := filepath.Join(directory, "without.json")
	if err := fixture.service.Export(collectionIdentifier, "Dev", without, false); err != nil {
		t.Fatal(err)
	}
	exported := read(without)
	if exported.Name != "Dev" || exported.Color != "blue" || len(exported.Variables) != 3 {
		t.Fatalf("exported %+v", exported)
	}
	if exported.Variables[0] != (exportedVariable{Name: "host", Value: "dev.example.com", Enabled: true}) ||
		exported.Variables[1] != (exportedVariable{Name: "retries", Value: "3", Enabled: false, Type: "number"}) ||
		exported.Variables[2] != (exportedVariable{Name: "token", Value: "", Enabled: true, Secret: true}) {
		t.Fatalf("exported variables %+v", exported.Variables)
	}
	with := filepath.Join(directory, "with.json")
	if err := fixture.service.Export(collectionIdentifier, "Dev", with, true); err != nil {
		t.Fatal(err)
	}
	if exported := read(with); exported.Variables[2].Value != "abc" {
		t.Fatalf("exported with secrets %+v", exported.Variables[2])
	}

	// The export imports back into another collection.
	parsed, err := ParseEnvironmentFile(with)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Variables[2].Value != "abc" || !parsed.Variables[2].SecretChanged || !parsed.Variables[1].Disabled {
		t.Fatalf("the export parses back as %+v", parsed)
	}
	if err := fixture.service.Export(collectionIdentifier, "Missing", with, true); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("exporting a missing environment gives %v", err)
	}
}

func TestParseDotEnv(t *testing.T) {
	text := strings.Join([]string{
		"# a comment",
		"",
		"PLAIN=value",
		"  SPACED = padded  ",
		"export EXPORTED=yes",
		`DOUBLE="line one\nline \"two\""`,
		`SINGLE='kept \n as is'`,
		"COMMENTED=value # trailing",
		"HASH=a#b",
		`QUOTED_HASH="a # b"`,
		"EMPTY=",
		"EQUALS=a=b",
		"NOEQUALS",
		`UNMATCHED="open`,
	}, "\n")
	expected := map[string]string{
		"PLAIN":       "value",
		"SPACED":      "padded",
		"EXPORTED":    "yes",
		"DOUBLE":      "line one\nline \"two\"",
		"SINGLE":      `kept \n as is`,
		"COMMENTED":   "value",
		"HASH":        "a#b",
		"QUOTED_HASH": "a # b",
		"EMPTY":       "",
		"EQUALS":      "a=b",
		"UNMATCHED":   `"open`,
	}
	values := ParseDotEnv(text)
	if len(values) != len(expected) {
		t.Fatalf("parsed %+v", values)
	}
	for name, value := range expected {
		if values[name] != value {
			t.Errorf("%s is %q, expected %q", name, values[name], value)
		}
	}

	fixture := newFixture(t)
	if text, err := fixture.service.ReadDotEnv(collectionIdentifier); err != nil || text != "" {
		t.Fatalf("a missing .env reads as %q, %v", text, err)
	}
	if err := fixture.service.SaveDotEnv(collectionIdentifier, "TOKEN=abc\n"); err != nil {
		t.Fatal(err)
	}
	if values := fixture.service.ProcessEnvironment(collectionIdentifier); values["TOKEN"] != "abc" {
		t.Fatalf("the process environment is %+v", values)
	}
	if values := fixture.service.ProcessEnvironment(GlobalScope); len(values) != 0 {
		t.Fatal("the global scope has no .env file")
	}
	if _, err := fixture.service.ReadDotEnv("unknown"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("an unknown collection gives %v", err)
	}
}

func TestDuplicateAndInvalidNames(t *testing.T) {
	fixture := newFixture(t)
	invalid := []domain.Environment{
		{Name: "   "},
		{Name: "Dev", Variables: []domain.EnvironmentVariable{plain("has space", "x")}},
		{Name: "Dev", Variables: []domain.EnvironmentVariable{plain("", "x")}},
		{Name: "Dev", Variables: []domain.EnvironmentVariable{plain("{{x}}", "x")}},
		{Name: "Dev", Variables: []domain.EnvironmentVariable{plain("host", "a"), plain("host", "b")}},
	}
	for _, environment := range invalid {
		if err := fixture.service.Save(collectionIdentifier, "", environment); !failures.Is(err, failures.KindInvalidInput) {
			t.Errorf("saving %+v gives %v", environment, err)
		}
	}
	if err := fixture.service.Create(collectionIdentifier, "Dev"); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.Create(collectionIdentifier, "Dev"); !failures.Is(err, failures.KindConflict) {
		t.Fatalf("creating Dev twice gives %v", err)
	}
	if err := fixture.service.Save(collectionIdentifier, "", domain.Environment{Name: " Dev "}); !failures.Is(err, failures.KindConflict) {
		t.Fatalf("a padded duplicate name gives %v", err)
	}
	if err := fixture.service.Create("unknown", "Dev"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("an unknown collection gives %v", err)
	}

	// Names with characters a file name cannot hold still get a file.
	if err := fixture.service.Create(collectionIdentifier, "QA/UAT: east"); err != nil {
		t.Fatal(err)
	}
	if names := fixture.fileNames(t, fixture.environmentsFolder()); !sameList(names, "Dev.yml", "QA-UAT- east.yml") {
		t.Fatalf("files are %v", names)
	}
	if _, err := fixture.service.Read(collectionIdentifier, "QA/UAT: east"); err != nil {
		t.Fatal(err)
	}

	// A broken file is listed with its problem.
	writeFile(t, fixture.environmentsFolder(), "Broken.yml", "name: [unclosed\n")
	summaries, err := fixture.service.List(collectionIdentifier)
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(summaryNames(summaries), "Broken", "Dev", "QA/UAT: east") || summaries[0].Problem == "" {
		t.Fatalf("list is %+v", summaries)
	}
}

func TestNamesSharingAFileNameKeepTheirOwnFiles(t *testing.T) {
	fixture := newFixture(t)
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "QA/UAT", Variables: []domain.EnvironmentVariable{plain("host", "first")}})
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "QA:UAT", Variables: []domain.EnvironmentVariable{plain("host", "second")}})
	summaries, err := fixture.service.List(collectionIdentifier)
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(summaryNames(summaries), "QA/UAT", "QA:UAT") {
		t.Fatalf("environments are %v", summaryNames(summaries))
	}
	first, _ := fixture.service.Values(collectionIdentifier, "QA/UAT")
	second, _ := fixture.service.Values(collectionIdentifier, "QA:UAT")
	if first["host"].Raw != "first" || second["host"].Raw != "second" {
		t.Fatalf("values are %+v and %+v", first, second)
	}
	// Editing the second one writes its own file.
	read, _ := fixture.service.Read(collectionIdentifier, "QA:UAT")
	read.Variables[0].Value = "edited"
	fixture.save(t, collectionIdentifier, "QA:UAT", read)
	first, _ = fixture.service.Values(collectionIdentifier, "QA/UAT")
	if first["host"].Raw != "first" {
		t.Fatalf("editing QA:UAT changed QA/UAT: %+v", first)
	}
}

func TestRenameChangingOnlyTheCase(t *testing.T) {
	fixture := newFixture(t)
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "dev", Variables: []domain.EnvironmentVariable{plain("host", "a")}})
	read, _ := fixture.service.Read(collectionIdentifier, "dev")
	read.Name = "Dev"
	fixture.save(t, collectionIdentifier, "dev", read)
	summaries, err := fixture.service.List(collectionIdentifier)
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(summaryNames(summaries), "Dev") {
		t.Fatalf("environments are %v", summaryNames(summaries))
	}
	if values, _ := fixture.service.Values(collectionIdentifier, "Dev"); values["host"].Raw != "a" {
		t.Fatalf("values are %+v", values)
	}
}

func inUseNames(t *testing.T, service *Service) []string {
	t.Helper()
	listed, err := service.All()
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, environment := range listed {
		if environment.Active {
			names = append(names, environment.CollectionIdentifier+"/"+environment.Name)
		}
	}
	return names
}

// There is one list and one environment in use, wherever the files are.
func TestOneListAndOneInUse(t *testing.T) {
	fixture := newFixture(t)
	fixture.collections.folders["other"] = filepath.Join(t.TempDir(), "other")
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "staging"})
	fixture.save(t, "other", "", domain.Environment{Name: "Production"})
	fixture.save(t, GlobalScope, "", domain.Environment{Name: "Staging"})
	fixture.save(t, GlobalScope, "", domain.Environment{Name: "Local"})

	listed, err := fixture.service.All()
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, environment := range listed {
		names = append(names, environment.CollectionIdentifier+"/"+environment.Name)
	}
	if !sameList(names, "/Local", "other/Production", "/Staging", collectionIdentifier+"/staging") {
		t.Fatalf("the list is %v", names)
	}
	if listed[1].CollectionName != "Collection other" || listed[0].CollectionName != "" {
		t.Fatalf("collection names are %+v", listed)
	}
	if fixture.service.InUse().Name != "" {
		t.Fatal("one is in use before any choice")
	}

	// Choosing one replaces the other, across collections and the app.
	for _, choice := range []domain.EnvironmentReference{{Name: "Local"}, {CollectionIdentifier: "other", Name: "Production"}, {Name: "Staging"}} {
		if err := fixture.service.Use(choice.CollectionIdentifier, choice.Name); err != nil {
			t.Fatal(err)
		}
		if fixture.service.InUse() != choice {
			t.Fatalf("in use: %+v, want %+v", fixture.service.InUse(), choice)
		}
		if names := inUseNames(t, fixture.service); !sameList(names, choice.CollectionIdentifier+"/"+choice.Name) {
			t.Fatalf("the list marks %v", names)
		}
	}
	if err := fixture.service.Use(GlobalScope, "Nope"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("an unknown environment gives %v", err)
	}

	// One whose collection is closed comes back with it.
	if err := fixture.service.Use("other", "Production"); err != nil {
		t.Fatal(err)
	}
	folder := fixture.collections.folders["other"]
	delete(fixture.collections.folders, "other")
	if fixture.service.InUse().Name != "" {
		t.Fatal("an environment of a closed collection is in use")
	}
	fixture.collections.folders["other"] = folder
	if fixture.service.InUse().Name != "Production" {
		t.Fatal("the choice was forgotten")
	}
}

// What earlier versions had active stays in use until the user chooses.
func TestFirstChoiceComesFromEarlierVersions(t *testing.T) {
	fixture := newFixture(t)
	fixture.save(t, collectionIdentifier, "", domain.Environment{Name: "Dev"})
	fixture.save(t, GlobalScope, "", domain.Environment{Name: "Personal"})
	fixture.collections.active[collectionIdentifier] = "Dev"
	if inUse := fixture.service.InUse(); inUse != (domain.EnvironmentReference{CollectionIdentifier: collectionIdentifier, Name: "Dev"}) {
		t.Fatalf("in use: %+v", inUse)
	}
	fixture.settings[activeGlobalKey] = "Personal"
	if inUse := fixture.service.InUse(); inUse != (domain.EnvironmentReference{Name: "Personal"}) {
		t.Fatalf("in use: %+v", inUse)
	}
	// Choosing none is a choice too.
	if err := fixture.service.Use(GlobalScope, ""); err != nil {
		t.Fatal(err)
	}
	if inUse := fixture.service.InUse(); inUse.Name != "" {
		t.Fatalf("in use after choosing none: %+v", inUse)
	}
}
