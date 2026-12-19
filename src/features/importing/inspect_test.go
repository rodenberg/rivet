package importing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func kindsOf(found []Found) []string {
	kinds := []string{}
	for _, item := range found {
		kinds = append(kinds, item.Kind+":"+filepath.Base(item.Path))
	}
	return kinds
}

func TestInspectPostmanExportFolder(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "Shop.postman_environment.json"), readFixture(t, "postman_environment.json"))
	writeTestFile(t, filepath.Join(root, "nested", "Shop.postman_collection.json"), readFixture(t, "postman_collection.json"))
	writeTestFile(t, filepath.Join(root, "package.json"), []byte(`{"name":"not an api"}`))
	writeTestFile(t, filepath.Join(root, "node_modules", "x", "openapi.yaml"), readFixture(t, "openapi3.yaml"))
	writeTestFile(t, filepath.Join(root, ".hidden", "openapi.yaml"), readFixture(t, "openapi3.yaml"))
	service := NewService(Dependencies{ParseEnvironment: parseEnvironmentFile})

	found := service.Inspect([]string{root, filepath.Join(root, "Shop.postman_environment.json")})
	sameStrings(t, "found", kindsOf(found), []string{"requests:Shop.postman_collection.json", "environment:Shop.postman_environment.json"})
	if found[0].Name != "Shop API" || found[0].Preview == nil || found[0].Preview.Requests != 7 {
		t.Errorf("collection = %+v", found[0])
	}
}

func TestInspectCollectionFolders(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "apis", "Orders", "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: Orders\n"))
	writeTestFile(t, filepath.Join(root, "apis", "Orders", "openapi.yaml"), readFixture(t, "openapi3.yaml"))
	service := NewService(Dependencies{ParseEnvironment: parseEnvironmentFile})

	want := []string{"collection:Orders"}
	sameStrings(t, "the folder", kindsOf(service.Inspect([]string{filepath.Join(root, "apis", "Orders")})), want)
	sameStrings(t, "its file", kindsOf(service.Inspect([]string{filepath.Join(root, "apis", "Orders", "opencollection.yml")})), want)
	sameStrings(t, "a parent folder", kindsOf(service.Inspect([]string{root})), want)
}

func TestInspectSaysWhyNothingCanBeUsed(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "empty", "notes.txt"), []byte("hello"))
	writeTestFile(t, filepath.Join(root, "old", "bruno.json"), []byte(`{"name":"old"}`))
	writeTestFile(t, filepath.Join(root, "photo.png"), []byte("not an image"))
	service := NewService(Dependencies{ParseEnvironment: parseEnvironmentFile})
	for path, message := range map[string]string{
		"empty":     "nothing in empty",
		"old":       ".bru",
		"photo.png": "not a format Rivet can import",
		"gone.json": "could not be read",
	} {
		found := service.Inspect([]string{filepath.Join(root, path)})
		if len(found) != 1 || found[0].Kind != FoundNothing || !strings.Contains(found[0].Message, message) {
			t.Errorf("%s: %+v", path, found)
		}
	}
}

func TestImportGlobalEnvironment(t *testing.T) {
	collections := newFakeCollections()
	environments := &fakeEnvironments{}
	service := NewService(Dependencies{Collections: collections, Environments: environments, ParseEnvironment: parseEnvironmentFile})
	report, err := service.Import(Input{Path: fixture("postman_environment.json")}, Target{Mode: "global"})
	if err != nil || report.Environments != 1 {
		t.Fatalf("report %+v, error %v", report, err)
	}
	sameStrings(t, "environments", environments.saved, []string{":Staging"})
	if len(collections.operations) != 0 {
		t.Errorf("a global environment wrote to a collection: %v", collections.operations)
	}
	if _, err := service.Import(Input{Path: fixture("postman_collection.json")}, Target{Mode: "global"}); err == nil {
		t.Error("requests cannot be global")
	}
}
