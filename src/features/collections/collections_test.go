package collections

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/opencollection"
)

// recorder keeps the events published, safely for the watcher goroutine.
type recorder struct {
	mutex  sync.Mutex
	events []eventbus.Event
}

func (recorder *recorder) Publish(name string, payload any) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.events = append(recorder.events, eventbus.Event{Name: name, Payload: payload})
}

func (recorder *recorder) reset() {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.events = nil
}

func (recorder *recorder) changes() []domain.CollectionsChangedEvent {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	changes := []domain.CollectionsChangedEvent{}
	for _, event := range recorder.events {
		if event.Name == domain.EventCollectionsChanged {
			changes = append(changes, event.Payload.(domain.CollectionsChangedEvent))
		}
	}
	return changes
}

func (recorder *recorder) count(name string) int {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	count := 0
	for _, event := range recorder.events {
		if event.Name == name {
			count++
		}
	}
	return count
}

type pathChange struct {
	collection    string
	oldPath       string
	newPath       string
	newCollection string
}

type fixture struct {
	service     *Service
	events      *recorder
	pathChanges *[]pathChange
	root        string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	connection, err := database.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	root := t.TempDir()
	events := &recorder{}
	pathChanges := &[]pathChange{}
	service := NewService(Dependencies{
		Database:      connection,
		Publisher:     events,
		DefaultFolder: func() string { return filepath.Join(root, "default") },
		PathChanged: func(collection string, oldPath string, newPath string, newCollection string) {
			*pathChanges = append(*pathChanges, pathChange{collection, oldPath, newPath, newCollection})
		},
	})
	t.Cleanup(service.Stop)
	return &fixture{service: service, events: events, pathChanges: pathChanges, root: root}
}

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func requestYAML(name string, sequence int, method string, address string) string {
	return "info:\n  name: " + name + "\n  type: http\n  seq: " + strconv.Itoa(sequence) + "\n\nhttp:\n  method: " + method + "\n  url: " + address + "\n  auth: inherit\n"
}

func folderYAML(name string, sequence int) string {
	return "info:\n  name: " + name + "\n  type: folder\n  seq: " + strconv.Itoa(sequence) + "\nrequest:\n  auth: inherit\n"
}

// openCollection writes a collection folder by hand and opens it.
func (fixture *fixture) openCollection(t *testing.T, name string, files map[string]string) (Summary, string) {
	t.Helper()
	folder := filepath.Join(fixture.root, name)
	if _, found := files[opencollection.CollectionFile]; !found {
		writeFile(t, filepath.Join(folder, opencollection.CollectionFile), "opencollection: 1.0.0\ninfo:\n  name: "+name+"\n")
	}
	for relative, content := range files {
		writeFile(t, filepath.Join(folder, filepath.FromSlash(relative)), content)
	}
	summary, err := fixture.service.Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	return summary, folder
}

func (fixture *fixture) tree(t *testing.T, identifier string) domain.Item {
	t.Helper()
	tree, err := fixture.service.Tree(identifier)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// outline flattens a tree into "path" lines in sidebar order, indented.
func outline(item domain.Item, depth int) []string {
	lines := []string{}
	for _, child := range item.Children {
		lines = append(lines, strings.Repeat("  ", depth)+child.RelativePath)
		lines = append(lines, outline(child, depth+1)...)
	}
	return lines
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

func modifiedAt(t *testing.T, path string) time.Time {
	t.Helper()
	information, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return information.ModTime()
}

// ageFile sets a file's time in the past, so a rewrite shows in its time.
func ageFile(t *testing.T, path string) time.Time {
	t.Helper()
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	return past
}

func TestCreateWritesOpenCollectionFile(t *testing.T) {
	fixture := newFixture(t)
	parent := filepath.Join(fixture.root, "parent")
	summary, err := fixture.service.Create("  Shop: API  ", parent)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(parent, "Shop- API")
	if summary.Name != "Shop: API" || summary.Path != folder || summary.Identifier == "" || summary.Missing {
		t.Fatalf("summary is %+v", summary)
	}
	data, err := os.ReadFile(filepath.Join(folder, opencollection.CollectionFile))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := opencollection.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	collection := opencollection.ReadCollection(parsed)
	if collection.Name != "Shop: API" || collection.ScriptFlow != domain.ScriptFlowSandwich || !sameList(collection.Ignore, opencollection.DefaultIgnore...) {
		t.Fatalf("the file reads as %+v", collection)
	}
	if information, err := os.Stat(filepath.Join(folder, opencollection.EnvironmentsDirectory)); err != nil || !information.IsDir() {
		t.Fatal("the environments folder was not created")
	}
	if list := fixture.service.List(); len(list) != 1 || list[0].Identifier != summary.Identifier {
		t.Fatalf("list is %+v", list)
	}
	if fixture.events.count(domain.EventCollectionsRegistryChanged) == 0 {
		t.Fatal("no registry event")
	}
	if _, err := fixture.service.Create("Shop: API", parent); !failures.Is(err, failures.KindConflict) {
		t.Fatalf("creating it again gives %v", err)
	}
	if _, err := fixture.service.Create("   ", parent); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("an empty name gives %v", err)
	}
	// Without a parent the default folder is used.
	second, err := fixture.service.Create("Second", "")
	if err != nil {
		t.Fatal(err)
	}
	if second.Path != filepath.Join(fixture.root, "default", "Second") || second.Position != 1 {
		t.Fatalf("second summary is %+v", second)
	}
}

func TestOpenRefusesBruFormat(t *testing.T) {
	fixture := newFixture(t)
	legacy := filepath.Join(fixture.root, "legacy")
	writeFile(t, filepath.Join(legacy, opencollection.LegacyCollectionFile), `{"version": "1", "name": "Legacy"}`)
	writeFile(t, filepath.Join(legacy, "request.bru"), "meta {\n  name: x\n}\n")
	if _, err := fixture.service.Open(legacy); !failures.Is(err, failures.KindNotSupported) {
		t.Fatalf("a .bru collection gives %v", err)
	}
	if _, err := fixture.service.Open(filepath.Join(fixture.root, "nothing")); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("a folder without a collection gives %v", err)
	}
	broken := filepath.Join(fixture.root, "broken")
	writeFile(t, filepath.Join(broken, opencollection.CollectionFile), "info: [unclosed\n")
	if _, err := fixture.service.Open(broken); !failures.Is(err, failures.KindCollectionUnreadable) {
		t.Fatalf("a broken collection file gives %v", err)
	}
	if len(fixture.service.List()) != 0 {
		t.Fatal("a refused folder was opened")
	}

	// The opencollection.yml itself can be picked, and opening twice, or
	// after closing, keeps the identifier.
	summary, folder := fixture.openCollection(t, "Shop", nil)
	again, err := fixture.service.Open(filepath.Join(folder, opencollection.CollectionFile))
	if err != nil {
		t.Fatal(err)
	}
	if again.Identifier != summary.Identifier || len(fixture.service.List()) != 1 {
		t.Fatalf("opening twice gives %+v", again)
	}
	if err := fixture.service.Close(summary.Identifier); err != nil {
		t.Fatal(err)
	}
	if len(fixture.service.List()) != 0 {
		t.Fatal("Close left the collection in the list")
	}
	closed, err := fixture.service.RecentlyClosed()
	if err != nil || len(closed) != 1 || closed[0].Identifier != summary.Identifier || closed[0].Missing {
		t.Fatalf("recently closed is %+v, %v", closed, err)
	}
	if _, err := os.Stat(folder); err != nil {
		t.Fatal("Close touched the folder")
	}
	reopened, err := fixture.service.Open(folder)
	if err != nil || reopened.Identifier != summary.Identifier {
		t.Fatalf("reopening gives %+v, %v", reopened, err)
	}

	// A newer major version opens read-only.
	newer := filepath.Join(fixture.root, "newer")
	writeFile(t, filepath.Join(newer, opencollection.CollectionFile), "opencollection: 2.0.0\ninfo:\n  name: Newer\n")
	writeFile(t, filepath.Join(newer, "ping.yml"), requestYAML("Ping", 1, "GET", "https://example.com"))
	newerSummary, err := fixture.service.Open(newer)
	if err != nil {
		t.Fatal(err)
	}
	if !newerSummary.ReadOnly {
		t.Fatal("a newer format is not read-only")
	}
	file, err := fixture.service.ReadRequest(newerSummary.Identifier, "ping.yml")
	if err != nil {
		t.Fatal(err)
	}
	file.Request.URL = "https://example.org"
	if _, err := fixture.service.SaveRequest(newerSummary.Identifier, "ping.yml", file.Request, file.Fingerprint); !failures.Is(err, failures.KindDenied) {
		t.Fatalf("saving into a read-only collection gives %v", err)
	}
}

func TestTreeSortsBySequenceThenName(t *testing.T) {
	fixture := newFixture(t)
	summary, _ := fixture.openCollection(t, "Shop", map[string]string{
		"zeta.yml":                  requestYAML("Zeta", 1, "GET", "https://example.com/z"),
		"alpha.yml":                 requestYAML("alpha", 1, "GET", "https://example.com/a"),
		"later.yml":                 requestYAML("Later", 3, "DELETE", "https://example.com/l"),
		"orders/folder.yml":         folderYAML("Orders", 2),
		"orders/second.yml":         requestYAML("Second", 2, "POST", "https://example.com/o/2"),
		"orders/first.yml":          requestYAML("First", 1, "GET", "https://example.com/o/1"),
		"orders/archive/old.yml":    requestYAML("Old", 1, "GET", "https://example.com/o/old"),
		"plain/inside.yml":          requestYAML("Inside", 1, "GET", "https://example.com/p"),
		"environments/staging.yml":  "name: Staging\nvariables: []\n",
		"orders/archive/notes.txt":  "not a request",
		"opencollection-notes.json": "{}",
	})
	if err := fixture.service.SetFolderExpanded(summary.Identifier, "orders", true); err != nil {
		t.Fatal(err)
	}
	tree := fixture.tree(t, summary.Identifier)
	expected := []string{
		"plain",
		"  plain/inside.yml",
		"alpha.yml",
		"zeta.yml",
		"orders",
		"  orders/archive",
		"    orders/archive/old.yml",
		"  orders/first.yml",
		"  orders/second.yml",
		"later.yml",
	}
	if lines := outline(tree, 0); !sameList(lines, expected...) {
		t.Fatalf("tree is\n%s\nexpected\n%s", strings.Join(lines, "\n"), strings.Join(expected, "\n"))
	}
	if tree.Name != "Shop" || tree.Kind != domain.ItemFolder {
		t.Fatalf("root is %+v", tree)
	}
	orders := tree.Children[3]
	if orders.Name != "Orders" || orders.Sequence != 2 || !orders.Expanded {
		t.Fatalf("the orders folder is %+v", orders)
	}
	if tree.Children[0].Name != "plain" || tree.Children[0].Expanded {
		t.Fatalf("a folder without folder.yml is %+v", tree.Children[0])
	}
	later := tree.Children[4]
	if later.Method != "DELETE" || later.URL != "https://example.com/l" || later.Kind != domain.ItemRequest {
		t.Fatalf("a request item is %+v", later)
	}
	if list := fixture.service.List(); list[0].RequestCount != 7 {
		t.Fatalf("the request count is %d", list[0].RequestCount)
	}
}

func TestBrokenFileIsListedWithProblem(t *testing.T) {
	fixture := newFixture(t)
	summary, _ := fixture.openCollection(t, "Shop", map[string]string{
		"good.yml":   requestYAML("Good", 1, "GET", "https://example.com"),
		"broken.yml": "info: [unclosed\n",
	})
	tree := fixture.tree(t, summary.Identifier)
	var broken domain.Item
	for _, child := range tree.Children {
		if child.RelativePath == "broken.yml" {
			broken = child
		}
	}
	if !broken.Broken || broken.Problem == "" || broken.Name != "broken" {
		t.Fatalf("the broken file is listed as %+v", broken)
	}
	if _, err := fixture.service.ReadRequest(summary.Identifier, "broken.yml"); !failures.Is(err, failures.KindCollectionUnreadable) {
		t.Fatalf("reading it gives %v", err)
	}
	text, err := fixture.service.ReadText(summary.Identifier, "broken.yml")
	if err != nil || text != "info: [unclosed\n" {
		t.Fatalf("its text is %q, %v", text, err)
	}
	// Fixing the text in place makes it a request again.
	if err := fixture.service.SaveText(summary.Identifier, "broken.yml", requestYAML("Fixed", 2, "PUT", "https://example.com/fixed")); err != nil {
		t.Fatal(err)
	}
	file, err := fixture.service.ReadRequest(summary.Identifier, "broken.yml")
	if err != nil || file.Request.Name != "Fixed" || file.Request.Method != "PUT" {
		t.Fatalf("the fixed file reads as %+v, %v", file, err)
	}
	for _, child := range fixture.tree(t, summary.Identifier).Children {
		if child.Broken {
			t.Fatalf("%s is still broken", child.RelativePath)
		}
	}
	if _, err := fixture.service.ReadRequest(summary.Identifier, "missing.yml"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("a missing file gives %v", err)
	}
}

func TestPathsStayInsideTheCollection(t *testing.T) {
	fixture := newFixture(t)
	summary, folder := fixture.openCollection(t, "Shop", nil)
	writeFile(t, filepath.Join(fixture.root, "secret.txt"), "outside")
	if _, err := fixture.service.ReadText(summary.Identifier, "../secret.txt"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("reading outside the collection gives %v", err)
	}
	if err := fixture.service.SaveText(summary.Identifier, "../../escaped.txt", "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(folder, "escaped.txt")); err != nil {
		t.Fatal("the write did not land inside the collection")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(fixture.root), "escaped.txt")); err == nil {
		t.Fatal("the write escaped the collection")
	}
}

func TestSaveWritesNothingWhenUnchanged(t *testing.T) {
	fixture := newFixture(t)
	original := requestYAML("Ping", 1, "GET", "https://example.com/ping") + "# a comment the user wrote\n"
	summary, folder := fixture.openCollection(t, "Shop", map[string]string{"ping.yml": original})
	target := filepath.Join(folder, "ping.yml")
	past := ageFile(t, target)
	file, err := fixture.service.ReadRequest(summary.Identifier, "ping.yml")
	if err != nil {
		t.Fatal(err)
	}
	fixture.events.reset()
	saved, err := fixture.service.SaveRequest(summary.Identifier, "ping.yml", file.Request, file.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Fingerprint != file.Fingerprint || !modifiedAt(t, target).Equal(past) || len(fixture.events.changes()) != 0 {
		t.Fatal("saving an unchanged request wrote the file")
	}
	if data, _ := os.ReadFile(target); string(data) != original {
		t.Fatalf("the file changed:\n%s", data)
	}

	// A real change is written, keeping what the codec does not own.
	file.Request.URL = "https://example.com/pong"
	saved, err = fixture.service.SaveRequest(summary.Identifier, "ping.yml", file.Request, file.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Fingerprint == file.Fingerprint || saved.Request.URL != "https://example.com/pong" {
		t.Fatalf("saved %+v", saved)
	}
	data, _ := os.ReadFile(target)
	if !strings.Contains(string(data), "https://example.com/pong") || !strings.Contains(string(data), "# a comment the user wrote") {
		t.Fatalf("the file is\n%s", data)
	}
	changes := fixture.events.changes()
	if len(changes) != 1 || !sameList(changes[0].Changed, "ping.yml") || changes[0].External {
		t.Fatalf("change events are %+v", changes)
	}
}

func TestSaveRefusesOnConflict(t *testing.T) {
	fixture := newFixture(t)
	summary, folder := fixture.openCollection(t, "Shop", map[string]string{"ping.yml": requestYAML("Ping", 1, "GET", "https://example.com/ping")})
	file, err := fixture.service.ReadRequest(summary.Identifier, "ping.yml")
	if err != nil {
		t.Fatal(err)
	}
	outside := requestYAML("Ping", 1, "GET", "https://example.com/changed-outside-the-app")
	writeFile(t, filepath.Join(folder, "ping.yml"), outside)

	file.Request.Method = "POST"
	if _, err := fixture.service.SaveRequest(summary.Identifier, "ping.yml", file.Request, file.Fingerprint); !failures.Is(err, failures.KindFileConflict) {
		t.Fatalf("saving over an outside change gives %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(folder, "ping.yml")); string(data) != outside {
		t.Fatal("a refused save wrote the file")
	}
	// Reading again gives the outside version and a fingerprint that saves.
	fresh, err := fixture.service.ReadRequest(summary.Identifier, "ping.yml")
	if err != nil || fresh.Request.URL != "https://example.com/changed-outside-the-app" {
		t.Fatalf("reading again gives %+v, %v", fresh, err)
	}
	fresh.Request.Method = "POST"
	if _, err := fixture.service.SaveRequest(summary.Identifier, "ping.yml", fresh.Request, fresh.Fingerprint); err != nil {
		t.Fatal(err)
	}
	// "Keep mine" saves without a fingerprint.
	file.Request.Method = "PATCH"
	if _, err := fixture.service.SaveRequest(summary.Identifier, "ping.yml", file.Request, ""); err != nil {
		t.Fatal(err)
	}
	if read, _ := fixture.service.ReadRequest(summary.Identifier, "ping.yml"); read.Request.Method != "PATCH" {
		t.Fatalf("overwriting gives %+v", read.Request)
	}
}

func TestRenameKeepsFileNameUnique(t *testing.T) {
	fixture := newFixture(t)
	summary, folder := fixture.openCollection(t, "Shop", map[string]string{
		"users.yml":            requestYAML("Users", 1, "GET", "https://example.com/users"),
		"orders.yml":           requestYAML("Orders", 2, "GET", "https://example.com/orders"),
		"admin/folder.yml":     folderYAML("Admin", 3),
		"admin/list.yml":       requestYAML("List", 1, "GET", "https://example.com/admin"),
		"admin/deep/x.yml":     requestYAML("X", 1, "GET", "https://example.com/x"),
		"admin_old/folder.yml": folderYAML("Admin old", 4),
	})
	identifier := summary.Identifier
	newPath, err := fixture.service.Rename(identifier, "orders.yml", "Users")
	if err != nil {
		t.Fatal(err)
	}
	if newPath != "Users 2.yml" {
		t.Fatalf("renaming onto an existing name gives %q", newPath)
	}
	if file, err := fixture.service.ReadRequest(identifier, newPath); err != nil || file.Request.Name != "Users" || file.Request.URL != "https://example.com/orders" {
		t.Fatalf("the renamed request reads as %+v, %v", file, err)
	}
	if _, err := os.Stat(filepath.Join(folder, "orders.yml")); err == nil {
		t.Fatal("the old file is still there")
	}
	if len(*fixture.pathChanges) != 1 || (*fixture.pathChanges)[0] != (pathChange{identifier, "orders.yml", "Users 2.yml", identifier}) {
		t.Fatalf("path changes are %+v", *fixture.pathChanges)
	}

	// Renaming to the same file name with another case keeps the file.
	newPath, err = fixture.service.Rename(identifier, "users.yml", "USERS")
	if err != nil {
		t.Fatal(err)
	}
	if newPath != "USERS.yml" {
		t.Fatalf("a case change gives %q", newPath)
	}
	if file, err := fixture.service.ReadRequest(identifier, newPath); err != nil || file.Request.Name != "USERS" {
		t.Fatalf("after the case change %+v, %v", file, err)
	}

	// Unsafe characters are replaced in the file name, not in the name.
	newPath, err = fixture.service.Rename(identifier, newPath, "Users: all / active")
	if err != nil {
		t.Fatal(err)
	}
	if newPath != "Users- all - active.yml" {
		t.Fatalf("unsafe characters give %q", newPath)
	}

	if _, err := fixture.service.Rename(identifier, newPath, "  "); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("an empty name gives %v", err)
	}

	// A folder rename moves the folder, its expanded state, and the paths
	// of what is inside.
	for _, relative := range []string{"admin", "admin/deep", "admin_old"} {
		if err := fixture.service.SetFolderExpanded(identifier, relative, true); err != nil {
			t.Fatal(err)
		}
	}
	*fixture.pathChanges = nil
	newPath, err = fixture.service.Rename(identifier, "admin", "Back office")
	if err != nil {
		t.Fatal(err)
	}
	if newPath != "Back office" {
		t.Fatalf("the folder rename gives %q", newPath)
	}
	if (*fixture.pathChanges)[0] != (pathChange{identifier, "admin", "Back office", identifier}) {
		t.Fatalf("path changes are %+v", *fixture.pathChanges)
	}
	if file, err := fixture.service.ReadRequest(identifier, "Back office/deep/x.yml"); err != nil || file.Request.Name != "X" {
		t.Fatalf("a request inside reads as %+v, %v", file, err)
	}
	folderSettings, err := fixture.service.ReadFolder(identifier, "Back office")
	if err != nil || folderSettings.Name != "Back office" || folderSettings.Sequence != 3 {
		t.Fatalf("the folder reads as %+v, %v", folderSettings, err)
	}
	states, err := fixture.service.repository.folderStates(identifier)
	if err != nil {
		t.Fatal(err)
	}
	if !states["Back office"] || !states["Back office/deep"] || !states["admin_old"] || states["admin"] {
		t.Fatalf("folder states are %+v", states)
	}
	if _, found := states["Back officeold"]; found {
		t.Fatalf("a folder with a similar name was renamed: %+v", states)
	}
}

func TestRenameFolderStatesTakeTheNameLiterally(t *testing.T) {
	fixture := newFixture(t)
	summary, _ := fixture.openCollection(t, "Shop", map[string]string{
		"a_b/folder.yml":  folderYAML("a_b", 1),
		"aXb/folder.yml":  folderYAML("aXb", 2),
		"café/folder.yml": folderYAML("café", 3),
		"café/sub/x.yml":  requestYAML("X", 1, "GET", "https://example.com"),
	})
	identifier := summary.Identifier
	for _, relative := range []string{"a_b", "aXb/inner", "café", "café/sub"} {
		if err := fixture.service.SetFolderExpanded(identifier, relative, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := fixture.service.repository.renameFolderStates(identifier, "a_b", "renamed"); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.repository.renameFolderStates(identifier, "café", "bistro"); err != nil {
		t.Fatal(err)
	}
	states, err := fixture.service.repository.folderStates(identifier)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{}
	for relative := range states {
		paths = append(paths, relative)
	}
	sort.Strings(paths)
	if !sameList(paths, "aXb/inner", "bistro", "bistro/sub", "renamed") {
		t.Fatalf("folder states are %v", paths)
	}
}

func TestMoveAndClone(t *testing.T) {
	fixture := newFixture(t)
	summary, folder := fixture.openCollection(t, "Shop", map[string]string{
		"ping.yml":          requestYAML("Ping", 1, "GET", "https://example.com/ping"),
		"orders/folder.yml": folderYAML("Orders", 2),
		"orders/list.yml":   requestYAML("List", 5, "GET", "https://example.com/orders"),
		"orders/ping.yml":   requestYAML("Other ping", 6, "GET", "https://example.com/other"),
		"orders/sub/x.yml":  requestYAML("X", 1, "GET", "https://example.com/x"),
	})
	identifier := summary.Identifier

	// Moving into a folder goes last there, and keeps the name unique.
	newPath, err := fixture.service.Move(identifier, "ping.yml", identifier, "orders")
	if err != nil {
		t.Fatal(err)
	}
	if newPath != "orders/ping 2.yml" {
		t.Fatalf("the move gives %q", newPath)
	}
	file, err := fixture.service.ReadRequest(identifier, newPath)
	if err != nil || file.Request.Name != "Ping" || file.Request.Sequence != 7 {
		t.Fatalf("the moved request reads as %+v, %v", file.Request, err)
	}
	if _, err := os.Stat(filepath.Join(folder, "ping.yml")); err == nil {
		t.Fatal("the source is still there")
	}
	if (*fixture.pathChanges)[0] != (pathChange{identifier, "ping.yml", "orders/ping 2.yml", identifier}) {
		t.Fatalf("path changes are %+v", *fixture.pathChanges)
	}

	if _, err := fixture.service.Move(identifier, "orders", identifier, "orders/sub"); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("moving a folder into itself gives %v", err)
	}
	if _, err := fixture.service.Move(identifier, "orders", identifier, "orders"); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("moving a folder onto itself gives %v", err)
	}
	if _, err := fixture.service.Move(identifier, "missing.yml", identifier, "orders"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("moving a missing item gives %v", err)
	}

	// Moving to another collection.
	other, otherFolder := fixture.openCollection(t, "Other", nil)
	*fixture.pathChanges = nil
	newPath, err = fixture.service.Move(identifier, "orders/sub", other.Identifier, "")
	if err != nil {
		t.Fatal(err)
	}
	if newPath != "sub" {
		t.Fatalf("the move to another collection gives %q", newPath)
	}
	if _, err := os.Stat(filepath.Join(otherFolder, "sub", "x.yml")); err != nil {
		t.Fatal("the folder did not arrive")
	}
	if (*fixture.pathChanges)[0] != (pathChange{identifier, "orders/sub", "sub", other.Identifier}) {
		t.Fatalf("path changes are %+v", *fixture.pathChanges)
	}
	if file, err := fixture.service.ReadRequest(other.Identifier, "sub/x.yml"); err != nil || file.Request.Name != "X" {
		t.Fatalf("the moved request reads as %+v, %v", file, err)
	}

	// Clone a request beside the original.
	clonePath, err := fixture.service.Clone(identifier, "orders/list.yml")
	if err != nil {
		t.Fatal(err)
	}
	if clonePath != "orders/List copy.yml" {
		t.Fatalf("the clone is at %q", clonePath)
	}
	clone, err := fixture.service.ReadRequest(identifier, clonePath)
	if err != nil || clone.Request.Name != "List copy" || clone.Request.URL != "https://example.com/orders" || clone.Request.Sequence != 8 {
		t.Fatalf("the clone reads as %+v, %v", clone.Request, err)
	}
	second, err := fixture.service.Clone(identifier, "orders/list.yml")
	if err != nil || second != "orders/List copy 2.yml" {
		t.Fatalf("a second clone is at %q, %v", second, err)
	}

	// Clone a folder with what is inside.
	folderClone, err := fixture.service.Clone(identifier, "orders")
	if err != nil {
		t.Fatal(err)
	}
	if folderClone != "Orders copy" {
		t.Fatalf("the folder clone is at %q", folderClone)
	}
	settings, err := fixture.service.ReadFolder(identifier, folderClone)
	if err != nil || settings.Name != "Orders copy" || settings.Sequence != 3 {
		t.Fatalf("the folder clone reads as %+v, %v", settings, err)
	}
	if file, err := fixture.service.ReadRequest(identifier, "Orders copy/list.yml"); err != nil || file.Request.Name != "List" {
		t.Fatalf("a cloned request reads as %+v, %v", file, err)
	}
	if original, err := fixture.service.ReadFolder(identifier, "orders"); err != nil || original.Name != "Orders" {
		t.Fatalf("the original folder reads as %+v, %v", original, err)
	}
}

func TestReorderRewritesSequence(t *testing.T) {
	fixture := newFixture(t)
	summary, folder := fixture.openCollection(t, "Shop", map[string]string{
		"a.yml":             requestYAML("A", 1, "GET", "https://example.com/a"),
		"b.yml":             requestYAML("B", 2, "GET", "https://example.com/b"),
		"c.yml":             requestYAML("C", 3, "GET", "https://example.com/c"),
		"folder/folder.yml": folderYAML("Folder", 4),
	})
	identifier := summary.Identifier
	pastA := ageFile(t, filepath.Join(folder, "a.yml"))
	ageFile(t, filepath.Join(folder, "c.yml"))
	fixture.service.CheckForChanges()
	fixture.events.reset()

	if err := fixture.service.ReorderItems(identifier, "", []string{"c.yml", "folder", "a.yml", "b.yml"}); err != nil {
		t.Fatal(err)
	}
	if lines := outline(fixture.tree(t, identifier), 0); !sameList(lines, "c.yml", "folder", "a.yml", "b.yml") {
		t.Fatalf("the tree is %v", lines)
	}
	sequences := map[string]int{}
	for _, child := range fixture.tree(t, identifier).Children {
		sequences[child.RelativePath] = child.Sequence
	}
	if sequences["c.yml"] != 1 || sequences["folder"] != 2 || sequences["a.yml"] != 3 || sequences["b.yml"] != 4 {
		t.Fatalf("sequences are %+v", sequences)
	}
	changes := fixture.events.changes()
	if len(changes) != 1 {
		t.Fatalf("change events are %+v", changes)
	}
	changed := append([]string{}, changes[0].Changed...)
	sort.Strings(changed)
	if !sameList(changed, "a.yml", "b.yml", "c.yml", "folder") {
		t.Fatalf("changed %v", changed)
	}
	if modifiedAt(t, filepath.Join(folder, "a.yml")).Equal(pastA) {
		t.Fatal("a.yml was not rewritten")
	}

	// The same order again writes nothing.
	pastA = ageFile(t, filepath.Join(folder, "a.yml"))
	fixture.service.CheckForChanges()
	fixture.events.reset()
	if err := fixture.service.ReorderItems(identifier, "", []string{"c.yml", "folder", "a.yml", "b.yml"}); err != nil {
		t.Fatal(err)
	}
	if len(fixture.events.changes()) != 0 || !modifiedAt(t, filepath.Join(folder, "a.yml")).Equal(pastA) {
		t.Fatal("an unchanged order wrote files")
	}
}

func TestWatcherSeesOutsideChanges(t *testing.T) {
	fixture := newFixture(t)
	summary, folder := fixture.openCollection(t, "Shop", map[string]string{"ping.yml": requestYAML("Ping", 1, "GET", "https://example.com/ping")})
	identifier := summary.Identifier

	// Our own write is not an outside change.
	file, _ := fixture.service.ReadRequest(identifier, "ping.yml")
	file.Request.URL = "https://example.com/own"
	if _, err := fixture.service.SaveRequest(identifier, "ping.yml", file.Request, file.Fingerprint); err != nil {
		t.Fatal(err)
	}
	fixture.events.reset()
	fixture.service.CheckForChanges()
	if len(fixture.events.changes()) != 0 {
		t.Fatalf("our own write was seen as outside: %+v", fixture.events.changes())
	}

	// A file added and one changed outside.
	writeFile(t, filepath.Join(folder, "added.yml"), requestYAML("Added", 2, "POST", "https://example.com/added"))
	writeFile(t, filepath.Join(folder, "ping.yml"), requestYAML("Ping", 1, "GET", "https://example.com/changed-by-an-editor"))
	fixture.service.CheckForChanges()
	changes := fixture.events.changes()
	if len(changes) != 1 || !changes[0].External || !sameList(changes[0].Added, "added.yml") || !sameList(changes[0].Changed, "ping.yml") {
		t.Fatalf("change events are %+v", changes)
	}
	if lines := outline(fixture.tree(t, identifier), 0); !sameList(lines, "ping.yml", "added.yml") {
		t.Fatalf("the tree is %v", lines)
	}
	if read, _ := fixture.service.ReadRequest(identifier, "ping.yml"); read.Request.URL != "https://example.com/changed-by-an-editor" {
		t.Fatalf("the index kept the old request: %+v", read.Request)
	}

	// A removed file.
	fixture.events.reset()
	if err := os.Remove(filepath.Join(folder, "added.yml")); err != nil {
		t.Fatal(err)
	}
	fixture.service.CheckForChanges()
	if changes := fixture.events.changes(); len(changes) != 1 || !sameList(changes[0].Removed, "added.yml") {
		t.Fatalf("change events are %+v", changes)
	}

	// The collection file renamed outside reloads the collection.
	fixture.events.reset()
	writeFile(t, filepath.Join(folder, opencollection.CollectionFile), "opencollection: 1.0.0\ninfo:\n  name: Shop renamed outside\n")
	fixture.service.CheckForChanges()
	if name := fixture.service.Name(identifier); name != "Shop renamed outside" {
		t.Fatalf("the name is %q", name)
	}
	if fixture.events.count(domain.EventCollectionsRegistryChanged) == 0 {
		t.Fatal("no registry event after the collection file changed")
	}

	// The folder going away marks it missing; coming back reloads it.
	moved := folder + " moved"
	if err := os.Rename(folder, moved); err != nil {
		t.Fatal(err)
	}
	fixture.service.CheckForChanges()
	if list := fixture.service.List(); !list[0].Missing {
		t.Fatalf("the moved collection is %+v", list[0])
	}
	if _, err := fixture.service.Tree(identifier); !failures.Is(err, failures.KindCollectionMissing) {
		t.Fatalf("the tree of a missing collection gives %v", err)
	}
	if err := os.Rename(moved, folder); err != nil {
		t.Fatal(err)
	}
	fixture.service.CheckForChanges()
	if list := fixture.service.List(); list[0].Missing {
		t.Fatalf("the restored collection is %+v", list[0])
	}

	// Locate points a missing collection at its new folder.
	if err := os.Rename(folder, moved); err != nil {
		t.Fatal(err)
	}
	fixture.service.CheckForChanges()
	located, err := fixture.service.Locate(identifier, moved)
	if err != nil || located.Missing || located.Path != moved || located.Identifier != identifier {
		t.Fatalf("Locate gives %+v, %v", located, err)
	}

	// The background watcher sees changes by itself.
	fixture.events.reset()
	if err := fixture.service.Start(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(moved, "background.yml"), requestYAML("Background", 3, "GET", "https://example.com/b"))
	deadline := time.Now().Add(5 * watchInterval)
	for time.Now().Before(deadline) && len(fixture.events.changes()) == 0 {
		time.Sleep(50 * time.Millisecond)
	}
	if changes := fixture.events.changes(); len(changes) == 0 || !sameList(changes[0].Added, "background.yml") {
		t.Fatalf("the watcher saw %+v", changes)
	}
}

func TestFindRequestByNameAndPath(t *testing.T) {
	fixture := newFixture(t)
	summary, _ := fixture.openCollection(t, "Shop", map[string]string{
		"login.yml":                  requestYAML("Log in", 1, "POST", "https://example.com/login"),
		"orders/folder.yml":          folderYAML("Order book", 2),
		"orders/create-order.yml":    requestYAML("Create order", 1, "POST", "https://example.com/orders"),
		"orders/refunds/refund.yaml": requestYAML("Refund", 1, "POST", "https://example.com/refunds"),
	})
	identifier := summary.Identifier
	cases := map[string]string{
		"login.yml":                 "login.yml",
		"login":                     "login.yml",
		"/login/":                   "login.yml",
		"  orders/create-order  ":   "orders/create-order.yml",
		"orders/refunds/refund":     "orders/refunds/refund.yaml",
		"Order book/Create order":   "orders/create-order.yml",
		"Order book/refunds/Refund": "orders/refunds/refund.yaml",
		"Log in":                    "login.yml",
		"Refund":                    "orders/refunds/refund.yaml",
	}
	for reference, expected := range cases {
		found, ok := fixture.service.FindRequest(identifier, reference)
		if !ok || found != expected {
			t.Errorf("%q finds %q, %v; expected %q", reference, found, ok, expected)
		}
	}
	for _, reference := range []string{"Missing", "orders/Create order", "Order book/Missing", ""} {
		if found, ok := fixture.service.FindRequest(identifier, reference); ok {
			t.Errorf("%q found %q", reference, found)
		}
	}
	if _, ok := fixture.service.FindRequest("unknown", "login"); ok {
		t.Error("an unknown collection finds a request")
	}

	// The palette lists every request.
	results := fixture.service.Requests()
	if len(results) != 3 || results[0].RelativePath != "login.yml" || results[0].Method != "POST" || results[0].CollectionName != "Shop" {
		t.Fatalf("the palette lists %+v", results)
	}
}

func TestContextAndRequestsInheritFolders(t *testing.T) {
	fixture := newFixture(t)
	summary, _ := fixture.openCollection(t, "Shop", map[string]string{
		"orders/folder.yml":    "info:\n  name: Orders\n  type: folder\n  seq: 1\n  tags:\n    - orders\nrequest:\n  auth: inherit\n",
		"orders/list.yml":      requestYAML("List", 1, "GET", "https://example.com/orders"),
		"orders/refunds/x.yml": requestYAML("X", 1, "GET", "https://example.com/x"),
		"top.yml":              requestYAML("Top", 2, "GET", "https://example.com/top"),
	})
	identifier := summary.Identifier
	context, err := fixture.service.Context(identifier, "orders/refunds/x.yml")
	if err != nil {
		t.Fatal(err)
	}
	if context.Request.Name != "X" || len(context.Folders) != 2 || context.Folders[0].RelativePath != "orders" || context.Folders[1].RelativePath != "orders/refunds" {
		t.Fatalf("the context is %+v", context)
	}
	if !context.ScriptsAllowed {
		t.Fatal("scripts are allowed until the user says otherwise")
	}
	if err := fixture.service.SetScriptsAllowed(identifier, false); err != nil {
		t.Fatal(err)
	}
	context, _ = fixture.service.FolderContext(identifier, "")
	if context.ScriptsAllowed || len(context.Folders) != 0 {
		t.Fatalf("the folder context is %+v", context)
	}
	if identifiers := fixture.service.Identifiers(); len(identifiers) != 1 || identifiers[0] != identifier {
		t.Fatalf("the open collections are %v", identifiers)
	}

	all, err := fixture.service.RequestsIn(identifier, "", true)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{}
	for _, item := range all {
		paths = append(paths, item.RelativePath)
	}
	// A folder without folder.yml has seq 0, so it comes before list.yml.
	if !sameList(paths, "orders/refunds/x.yml", "orders/list.yml", "top.yml") {
		t.Fatalf("requests are %v", paths)
	}
	if !sameList(all[0].Tags, "orders") || !sameList(all[1].Tags, "orders") || len(all[2].Tags) != 0 {
		t.Fatalf("inherited tags are %v, %v, %v", all[0].Tags, all[1].Tags, all[2].Tags)
	}
	topOnly, _ := fixture.service.RequestsIn(identifier, "orders", false)
	if len(topOnly) != 1 || topOnly[0].RelativePath != "orders/list.yml" {
		t.Fatalf("requests of orders alone are %+v", topOnly)
	}
	if _, err := fixture.service.RequestsIn(identifier, "missing", true); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("a missing scope gives %v", err)
	}
}

func TestSafeFileName(t *testing.T) {
	cases := map[string]string{
		"Users":               "Users",
		"Get user / by id":    "Get user - by id",
		`a\b:c*d?e"f<g>h|i`:   "a-b-c-d-e-f-g-h-i",
		"  padded  ":          "padded",
		"..hidden.":           "hidden",
		"line\nbreak\ttab":    "line-break-tab",
		"":                    "Untitled",
		" . ":                 "Untitled",
		"café ünïcode":        "café ünïcode",
		"keep-dashes_and.dot": "keep-dashes_and.dot",
	}
	for name, expected := range cases {
		if got := SafeFileName(name); got != expected {
			t.Errorf("SafeFileName(%q) is %q, expected %q", name, got, expected)
		}
	}

	directory := t.TempDir()
	writeFile(t, filepath.Join(directory, "Users.yml"), "")
	writeFile(t, filepath.Join(directory, "users 2.yml"), "")
	if name := uniqueName(directory, "USERS", ".yml", ""); name != "USERS 3.yml" {
		t.Errorf("names differing by case clash, got %q", name)
	}
	if name := uniqueName(directory, "Users", ".yml", "Users.yml"); name != "Users.yml" {
		t.Errorf("a rename to itself keeps its name, got %q", name)
	}
	if name := uniqueName(directory, "Orders", ".yml", ""); name != "Orders.yml" {
		t.Errorf("a free name is kept, got %q", name)
	}
}

func TestIgnoredPathsAreNotIndexed(t *testing.T) {
	fixture := newFixture(t)
	summary, _ := fixture.openCollection(t, "Shop", map[string]string{
		opencollection.CollectionFile:      "opencollection: 1.0.0\ninfo:\n  name: Shop\nextensions:\n  bruno:\n    ignore:\n      - node_modules\n      - generated\n      - docs/drafts\n      - scratch.yml\n",
		"kept.yml":                         requestYAML("Kept", 1, "GET", "https://example.com"),
		"scratch.yml":                      requestYAML("Scratch", 2, "GET", "https://example.com"),
		"node_modules/package/request.yml": requestYAML("Module", 1, "GET", "https://example.com"),
		".git/HEAD.yml":                    requestYAML("Git", 1, "GET", "https://example.com"),
		".hidden/secret.yml":               requestYAML("Hidden", 1, "GET", "https://example.com"),
		"generated/output.yml":             requestYAML("Generated", 1, "GET", "https://example.com"),
		"sub/generated/nested.yml":         requestYAML("Nested generated", 1, "GET", "https://example.com"),
		"docs/drafts/draft.yml":            requestYAML("Draft", 1, "GET", "https://example.com"),
		"docs/published.yml":               requestYAML("Published", 1, "GET", "https://example.com"),
		"environments/staging.yml":         "name: Staging\nvariables: []\n",
		".rivet-123.tmp":                  "partial write",
		"notes.txt":                        "not a request",
	})
	lines := outline(fixture.tree(t, summary.Identifier), 0)
	if !sameList(lines, "docs", "  docs/published.yml", "sub", "kept.yml") {
		t.Fatalf("the tree is %v", lines)
	}
	if count := fixture.service.List()[0].RequestCount; count != 2 {
		t.Fatalf("the request count is %d", count)
	}
}

func TestTrashMovesToTheTrashFolder(t *testing.T) {
	// A fake home keeps the user's real Trash out of the test: moveToTrash
	// finds the Trash through the home folder.
	fixture := newFixture(t)
	home := filepath.Join(fixture.root, "home")
	trash := filepath.Join(home, ".Trash")
	if err := os.MkdirAll(trash, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	if current, err := os.UserHomeDir(); err != nil || current != home {
		t.Fatalf("the fake home is not in use: %q, %v", current, err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".local", "share", "Trash", "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	summary, folder := fixture.openCollection(t, "Shop", map[string]string{
		"ping.yml":       requestYAML("Ping", 1, "GET", "https://example.com"),
		"orders/one.yml": requestYAML("One", 1, "GET", "https://example.com"),
	})
	trashed := func() []string {
		names := []string{}
		for _, directory := range []string{trash, filepath.Join(home, ".local", "share", "Trash", "files")} {
			entries, _ := os.ReadDir(directory)
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
		}
		return names
	}
	if err := fixture.service.Trash(summary.Identifier, "ping.yml"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(folder, "ping.yml")); err == nil {
		t.Fatal("the file is still in the collection")
	}
	if names := trashed(); len(names) != 1 || !strings.HasPrefix(names[0], "ping") {
		t.Fatalf("the Trash holds %v", names)
	}
	if lines := outline(fixture.tree(t, summary.Identifier), 0); !sameList(lines, "orders", "  orders/one.yml") {
		t.Fatalf("the tree is %v", lines)
	}
	if err := fixture.service.Delete(summary.Identifier); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); err == nil {
		t.Fatal("the collection folder is still there")
	}
	if len(fixture.service.List()) != 0 || len(trashed()) != 2 {
		t.Fatalf("after Delete the list is %+v and the Trash holds %v", fixture.service.List(), trashed())
	}
}

func TestBatchAnnouncesManyWritesOnce(t *testing.T) {
	fixture := newFixture(t)
	summary, err := fixture.service.Create("Batch", fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.CreateRequest(summary.Identifier, "", domain.Request{Name: "Before"}); err != nil {
		t.Fatal(err)
	}
	fixture.events.reset()

	// Also when the work fails half way: what was written must show.
	failure := errors.New("stopped half way")
	err = fixture.service.Batch(summary.Identifier, func() error {
		folder, err := fixture.service.CreateFolder(summary.Identifier, "", "Users")
		if err != nil {
			return err
		}
		// What was just written can be read and written again in the batch.
		settings, err := fixture.service.ReadFolder(summary.Identifier, folder)
		if err != nil {
			return err
		}
		settings.Defaults.Docs = "About users"
		if err := fixture.service.SaveFolder(summary.Identifier, settings); err != nil {
			return err
		}
		for range 3 {
			if _, err := fixture.service.CreateRequest(summary.Identifier, folder, domain.Request{Name: "List"}); err != nil {
				return err
			}
		}
		fixture.service.CheckForChanges()
		if count := len(fixture.events.changes()); count != 0 {
			t.Errorf("%d events during the batch", count)
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("error = %v", err)
	}
	if count := len(fixture.events.changes()); count != 1 {
		t.Errorf("%d events after the batch, want 1", count)
	}
	tree, err := fixture.service.Tree(summary.Identifier)
	if err != nil {
		t.Fatal(err)
	}
	users, found := findItem(tree, "Users")
	if !found || len(users.Children) != 3 || users.Sequence != 2 {
		t.Fatalf("users = %+v", users)
	}
	for index, request := range users.Children {
		if request.Sequence != index+1 {
			t.Errorf("%s has sequence %d", request.RelativePath, request.Sequence)
		}
	}
	if settings, _ := fixture.service.ReadFolder(summary.Identifier, "Users"); settings.Defaults.Docs != "About users" {
		t.Errorf("folder settings = %+v", settings)
	}
	fixture.events.reset()
	fixture.service.CheckForChanges()
	if count := len(fixture.events.changes()); count != 0 {
		t.Error("the writes of the batch were taken for outside changes")
	}
}
