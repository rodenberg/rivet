package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rivet/src/domain"
)

type memorySettings map[string]string

func (settings memorySettings) Get(key string) (string, bool, error) {
	value, found := settings[key]
	return value, found, nil
}

func (settings memorySettings) Set(key string, value string) error {
	settings[key] = value
	return nil
}

type recordingThemes struct {
	themes map[string][]domain.Theme
}

func (sink *recordingThemes) SetPluginThemes(source string, themes []domain.Theme) {
	sink.themes[source] = themes
}

type countingPublisher struct {
	published []string
}

func (publisher *countingPublisher) Publish(name string, _ any) {
	publisher.published = append(publisher.published, name)
}

func writePlugin(t *testing.T, root string, folder string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, folder, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func newTestService(root string) (*Service, *recordingThemes, *countingPublisher) {
	themes := &recordingThemes{themes: map[string][]domain.Theme{}}
	publisher := &countingPublisher{}
	service := NewService(Dependencies{Directory: root, Themes: themes, Settings: memorySettings{}, Publisher: publisher})
	return service, themes, publisher
}

func TestReloadAppliesEnabledPluginsAndReportsBrokenOnes(t *testing.T) {
	root := t.TempDir()
	writePlugin(t, root, "nord", map[string]string{
		ManifestFileName:     `{"apiVersion":1,"identifier":"nordic","name":"Nordic","contributes":{"themeFiles":["themes/nordic.json"]}}`,
		"themes/nordic.json": `{"identifier":"nordic","name":"Nordic","appearance":"dark","tokens":{"--color-accent":"#88c0d0"}}`,
	})
	writePlugin(t, root, "broken", map[string]string{ManifestFileName: `{"apiVersion":9,"identifier":"broken","name":"Broken"}`})
	service, themes, publisher := newTestService(root)

	descriptions := service.Reload()
	if len(descriptions) != 2 {
		t.Fatalf("found %d plugins, want 2", len(descriptions))
	}
	source := "plugin:nordic"
	if len(themes.themes[source]) != 1 || themes.themes[source][0].Tokens["--color-accent"] != "#88c0d0" {
		t.Fatalf("themes = %+v", themes.themes)
	}
	for _, description := range descriptions {
		if description.Identifier == "broken" && (description.Error == "" || description.Enabled) {
			t.Fatalf("broken plugin = %+v", description)
		}
		if description.Identifier == "nordic" && (description.ThemeCount != 1 || !description.Enabled) {
			t.Fatalf("nordic plugin = %+v", description)
		}
	}
	if len(publisher.published) != 1 || publisher.published[0] != domain.EventPluginsChanged {
		t.Fatalf("published = %v", publisher.published)
	}

	if _, err := service.SetEnabled("nordic", false); err != nil {
		t.Fatal(err)
	}
	if len(themes.themes[source]) != 0 {
		t.Fatalf("disabling kept the themes: %+v", themes.themes)
	}
	for _, description := range service.List() {
		if description.Identifier == "nordic" && description.Enabled {
			t.Fatal("the plugin is still enabled")
		}
	}

	if _, err := service.SetEnabled("nordic", true); err != nil {
		t.Fatal(err)
	}
	if len(themes.themes[source]) != 1 {
		t.Fatalf("enabling again did not bring the themes back: %+v", themes.themes)
	}
}

func TestDisabledPluginsAreRememberedAcrossServices(t *testing.T) {
	root := t.TempDir()
	writePlugin(t, root, "glow", map[string]string{
		ManifestFileName: `{"apiVersion":1,"identifier":"glow","name":"Glow","contributes":{
			"commands":[{"identifier":"docs","title":"Docs","url":"https://example.com/docs"}]}}`,
	})
	settings := memorySettings{}
	first := NewService(Dependencies{Directory: root, Settings: settings})
	first.Reload()
	if _, err := first.SetEnabled("glow", false); err != nil {
		t.Fatal(err)
	}

	second := NewService(Dependencies{Directory: root, Settings: settings})
	descriptions := second.Reload()
	if len(descriptions) != 1 || descriptions[0].Enabled || len(second.UserInterface()) != 0 {
		t.Fatalf("descriptions = %+v, interfaces = %+v", descriptions, second.UserInterface())
	}
}

func TestReloadCollectsTheInterfaceOfEnabledPlugins(t *testing.T) {
	root := t.TempDir()
	writePlugin(t, root, "glow", map[string]string{
		ManifestFileName: `{"apiVersion":1,"identifier":"glow","name":"Glow","contributes":{
			"stylesheets":["styles/glow.css"],
			"statusBarItems":[{"identifier":"docs","title":"Docs","url":"https://example.com/docs"}],
			"commands":[{"identifier":"settings","title":"Glow settings","command":"settings.open","shortcut":"Mod+Alt+G"}]}}`,
		"styles/glow.css": `app-status-bar { color: red; }`,
	})
	service, _, _ := newTestService(root)

	descriptions := service.Reload()
	if len(descriptions) != 1 || descriptions[0].Error != "" || descriptions[0].InterfaceCount != 3 {
		t.Fatalf("descriptions = %+v", descriptions)
	}
	interfaces := service.UserInterface()
	if len(interfaces) != 1 || interfaces[0].Styles[0] != `app-status-bar { color: red; }` ||
		interfaces[0].StatusBarItems[0].URL != "https://example.com/docs" ||
		interfaces[0].Commands[0].Command != "settings.open" || interfaces[0].Commands[0].Shortcut != "Mod+Alt+G" {
		t.Fatalf("interfaces = %+v", interfaces)
	}

	if _, err := service.SetEnabled("glow", false); err != nil {
		t.Fatal(err)
	}
	if len(service.UserInterface()) != 0 {
		t.Fatalf("a disabled plugin kept its interface: %+v", service.UserInterface())
	}
}

func TestReloadSkipsHiddenFoldersAndFiles(t *testing.T) {
	root := t.TempDir()
	writePlugin(t, root, ".hidden", map[string]string{ManifestFileName: `{"apiVersion":1,"identifier":"hidden","name":"Hidden"}`})
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("not a plugin"), 0o644); err != nil {
		t.Fatal(err)
	}
	service, _, _ := newTestService(root)

	if descriptions := service.Reload(); len(descriptions) != 0 {
		t.Fatalf("descriptions = %+v", descriptions)
	}
}

func TestReloadRefusesASecondPluginWithTheSameIdentifier(t *testing.T) {
	root := t.TempDir()
	manifest := `{"apiVersion":1,"identifier":"twin","name":"Twin","contributes":{
		"themes":[{"identifier":"twin","name":"Twin","appearance":"light","tokens":{}}]}}`
	writePlugin(t, root, "a-twin", map[string]string{ManifestFileName: manifest})
	writePlugin(t, root, "b-twin", map[string]string{ManifestFileName: manifest})
	service, themes, _ := newTestService(root)

	descriptions := service.Reload()
	if len(descriptions) != 2 || descriptions[0].Error != "" || !strings.Contains(descriptions[1].Error, "already uses") {
		t.Fatalf("descriptions = %+v", descriptions)
	}
	if len(service.UserInterface()) != 1 || len(themes.themes["plugin:twin"]) != 1 {
		t.Fatalf("the duplicate was applied: %+v", service.UserInterface())
	}
}

func TestReadManifestRefusesInvalidContributions(t *testing.T) {
	cases := map[string]string{
		"a stylesheet outside the plugin": `"stylesheets":["../outside.css"]`,
		"a missing stylesheet":            `"stylesheets":["missing.css"]`,
		"a missing theme file":            `"themeFiles":["themes/missing.json"]`,
		"an invalid theme":                `"themes":[{"identifier":"bad","name":"Bad","appearance":"sepia"}]`,
		"an item without a title":         `"statusBarItems":[{"identifier":"docs","url":"https://example.com"}]`,
		"an item with no action":          `"statusBarItems":[{"identifier":"docs","title":"Docs"}]`,
		"an item with two actions":        `"commands":[{"identifier":"docs","title":"Docs","url":"https://example.com","command":"settings.open"}]`,
		"an item with a bad identifier":   `"commands":[{"identifier":"two words","title":"Docs","command":"settings.open"}]`,
		"a script address":                `"commands":[{"identifier":"docs","title":"Docs","url":"javascript:alert(1)"}]`,
		"a file address":                  `"statusBarItems":[{"identifier":"docs","title":"Docs","url":"file:///etc/passwd"}]`,
	}
	for name, contributions := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writePlugin(t, root, "plugin", map[string]string{
				ManifestFileName: `{"apiVersion":1,"identifier":"plugin","name":"Plugin","contributes":{` + contributions + `}}`,
			})
			if _, err := readManifest(filepath.Join(root, "plugin")); err == nil {
				t.Fatal("the manifest was accepted")
			}
		})
	}
}

func TestReadManifestRefusesWhatRivetDoesNotRead(t *testing.T) {
	cases := map[string]string{
		"a version 2 plugin":     `{"apiVersion":2,"identifier":"coded","name":"Coded","main":"main.js"}`,
		"no version":             `{"identifier":"plain","name":"Plain"}`,
		"no name":                `{"apiVersion":1,"identifier":"nameless"}`,
		"an unsafe identifier":   `{"apiVersion":1,"identifier":"../escape","name":"Escape"}`,
		"a manifest that is bad": `{"apiVersion":1,`,
	}
	for name, manifest := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writePlugin(t, root, "plugin", map[string]string{ManifestFileName: manifest})
			if _, err := readManifest(filepath.Join(root, "plugin")); err == nil {
				t.Fatal("the manifest was accepted")
			}
		})
	}
}

func TestShowDirectoryCreatesAndOpensTheFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plugins")
	var opened string
	service := NewService(Dependencies{Directory: root, ShowFolder: func(path string) error {
		opened = path
		return nil
	}})

	if err := service.ShowDirectory(); err != nil {
		t.Fatal(err)
	}
	if opened != root {
		t.Fatalf("opened %q, want %q", opened, root)
	}
	if information, err := os.Stat(root); err != nil || !information.IsDir() {
		t.Fatalf("the plugins folder was not created: %v", err)
	}
}
