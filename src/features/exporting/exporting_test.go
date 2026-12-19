package exporting

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"rivet/src/shared/failures"
)

// writeFiles creates files (slash-separated relative paths) under folder.
func writeFiles(t *testing.T, folder string, files map[string]string) {
	t.Helper()
	for relative, content := range files {
		path := filepath.Join(folder, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// zipContents reads every file of a zip into a name to content map.
func zipContents(t *testing.T, path string) map[string]string {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer reader.Close()
	contents := map[string]string{}
	for _, file := range reader.File {
		opened, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(opened)
		opened.Close()
		contents[file.Name] = string(data)
	}
	return contents
}

func sortedNames(contents map[string]string) []string {
	names := make([]string, 0, len(contents))
	for name := range contents {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func TestZipFolderSkipsIgnoredPaths(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "My API")
	writeFiles(t, folder, map[string]string{
		"collection.json":             `{"name":"My API"}`,
		"users/list.json":             `{"method":"GET"}`,
		".rivet/settings.json":       "hidden folder",
		".env":                        "hidden file is kept",
		"node_modules/lib/index.js":   "dependency",
		".git/HEAD":                   "ref",
		"build/output.txt":            "ignored folder",
		"users/secret.json":           "ignored file",
		"nested/node_modules/deep.js": "ignored by name anywhere",
	})
	target := filepath.Join(t.TempDir(), "export.zip")

	if err := ZipFolder(folder, target, []string{"/build/", "users/secret.json"}); err != nil {
		t.Fatalf("zip: %v", err)
	}
	contents := zipContents(t, target)
	want := []string{"My API/.env", "My API/collection.json", "My API/users/list.json"}
	if got := sortedNames(contents); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("zip entries\n got %v\nwant %v", got, want)
	}
	if contents["My API/users/list.json"] != `{"method":"GET"}` {
		t.Errorf("content not copied: %q", contents["My API/users/list.json"])
	}
}

func TestZipFolderRemovesTheTargetOnFailure(t *testing.T) {
	target := filepath.Join(t.TempDir(), "export.zip")
	if err := ZipFolder(filepath.Join(t.TempDir(), "missing"), target, nil); err == nil {
		t.Fatal("want an error for a missing folder")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("a failed zip should not be left behind: %v", err)
	}
}

type fakeCollections struct {
	folders map[string]string
}

func (collections fakeCollections) Folder(identifier string) (string, bool) {
	folder, found := collections.folders[identifier]
	return folder, found
}
func (collections fakeCollections) Name(identifier string) string { return "Shop" }
func (collections fakeCollections) Ignored(identifier string) []string {
	return []string{"drafts"}
}

func TestZipCollectionUsesTheChosenTarget(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "shop")
	writeFiles(t, folder, map[string]string{"collection.json": "{}", "drafts/a.json": "{}"})
	target := filepath.Join(t.TempDir(), "chosen.zip")
	var suggested string
	service := NewService(fakeCollections{folders: map[string]string{"one": folder}}, nil, func(title string, name string) (string, error) {
		suggested = name
		return target, nil
	})

	path, err := service.ZipCollection("one")
	if err != nil || path != target {
		t.Fatalf("zip collection: %q %v", path, err)
	}
	if suggested != "Shop.zip" {
		t.Errorf("suggested name %q, want Shop.zip", suggested)
	}
	if got := sortedNames(zipContents(t, target)); strings.Join(got, ",") != "shop/collection.json" {
		t.Errorf("entries %v, want the collection file without drafts", got)
	}

	var failure *failures.Failure
	if _, err := service.ZipCollection("missing"); !errors.As(err, &failure) || failure.Kind != failures.KindNotFound {
		t.Errorf("want not found for a closed collection, got %v", err)
	}

	cancelled := NewService(fakeCollections{folders: map[string]string{"one": folder}}, nil, func(string, string) (string, error) { return "", nil })
	if path, err := cancelled.ZipCollection("one"); path != "" || err != nil {
		t.Errorf("cancelling should return nothing, got %q %v", path, err)
	}
}

func TestEnvironmentPassesTheSecretsChoice(t *testing.T) {
	var received []string
	var secrets bool
	exporter := func(collectionIdentifier string, name string, target string, includeSecrets bool) error {
		received = []string{collectionIdentifier, name, target}
		secrets = includeSecrets
		return nil
	}
	service := NewService(fakeCollections{}, exporter, func(title string, name string) (string, error) { return "/chosen/" + name, nil })
	path, err := service.Environment("one", "staging", true)
	if err != nil || path != "/chosen/staging.json" {
		t.Fatalf("environment: %q %v", path, err)
	}
	if strings.Join(received, "|") != "one|staging|/chosen/staging.json" || !secrets {
		t.Errorf("exporter got %v secrets=%v", received, secrets)
	}
}
