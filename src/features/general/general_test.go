package general

import (
	"os"
	"path/filepath"
	"testing"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/preferences"
)

const testHome = "/Users/example"

func newTestService(store preferences.Store) (*Service, *[]eventbus.Event) {
	bus := eventbus.New()
	events := &[]eventbus.Event{}
	bus.SubscribeAll(func(event eventbus.Event) { *events = append(*events, event) })
	return NewService(store, bus, testHome), events
}

func TestDefaults(t *testing.T) {
	service, _ := newTestService(preferences.Memory{})
	settings := service.Settings()
	expected := Settings{
		RestoreTabs:             true,
		PreviewTabs:             true,
		ConfirmCloseUnsaved:     true,
		AutoSave:                false,
		AutoSaveDelayMs:         defaultAutoSaveDelay,
		DefaultCollectionFolder: filepath.Join(testHome, "Library", "Rivet"),
		Language:                "en",
		SystemNotifications:     true,
		LongRequestSeconds:      defaultLongRequest,
	}
	if settings != expected {
		t.Fatalf("defaults are %+v, expected %+v", settings, expected)
	}
	if !service.SystemNotifications() || service.LongRequestSeconds() != defaultLongRequest {
		t.Fatal("the helpers return the defaults")
	}
}

func TestSaveSettingsRoundTripsAndPublishes(t *testing.T) {
	store := preferences.Memory{}
	service, events := newTestService(store)
	saved := Settings{
		RestoreTabs:             false,
		PreviewTabs:             false,
		ConfirmCloseUnsaved:     false,
		AutoSave:                true,
		AutoSaveDelayMs:         2500,
		DefaultCollectionFolder: "/Volumes/Work/Collections",
		Language:                "fr",
		SystemNotifications:     false,
		LongRequestSeconds:      30,
	}
	if err := service.SaveSettings(saved); err != nil {
		t.Fatal(err)
	}
	if read := service.Settings(); read != saved {
		t.Fatalf("read back %+v, expected %+v", read, saved)
	}
	if len(*events) != 1 || (*events)[0].Name != domain.EventSettingsChanged {
		t.Fatalf("expected one settings event, got %+v", *events)
	}
	if payload := (*events)[0].Payload.(domain.SettingsChangedEvent); payload.Feature != "general" {
		t.Fatalf("event names feature %q", payload.Feature)
	}
}

func TestOutOfRangeNumbersAreClamped(t *testing.T) {
	store := preferences.Memory{autoSaveDelayKey: "5", longRequestKey: "99999"}
	service, _ := newTestService(store)
	settings := service.Settings()
	if settings.AutoSaveDelayMs != 200 || settings.LongRequestSeconds != 3600 {
		t.Fatalf("clamped values are %d and %d", settings.AutoSaveDelayMs, settings.LongRequestSeconds)
	}
}

func TestDefaultFolderExpandsHome(t *testing.T) {
	cases := []struct {
		stored   string
		expected string
	}{
		{"", filepath.Join(testHome, "Library", "Rivet")},
		{"~/APIs", filepath.Join(testHome, "APIs")},
		{"~/", testHome},
		{"/Volumes/Shared/APIs", "/Volumes/Shared/APIs"},
		{"~other/APIs", "~other/APIs"},
		{"~", "~"},
	}
	for _, testCase := range cases {
		store := preferences.Memory{}
		if testCase.stored != "" {
			store[defaultFolderKey] = testCase.stored
		}
		service, _ := newTestService(store)
		if folder := service.DefaultFolder(); folder != testCase.expected {
			t.Errorf("stored %q gives %q, expected %q", testCase.stored, folder, testCase.expected)
		}
	}
}

func TestEnsureDefaultFolderCreatesIt(t *testing.T) {
	home := t.TempDir()
	service := NewService(preferences.Memory{defaultFolderKey: "~/Collections/Rivet"}, eventbus.New(), home)
	service.EnsureDefaultFolder()
	information, err := os.Stat(filepath.Join(home, "Collections", "Rivet"))
	if err != nil || !information.IsDir() {
		t.Fatalf("the default folder was not created: %v", err)
	}
}
