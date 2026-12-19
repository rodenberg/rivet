// Package general owns the application preferences that belong to no
// other feature: tabs, auto save, the default folder for new collections,
// the language and the notification preferences of the app.
package general

import (
	"os"
	"path/filepath"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/preferences"
)

// Setting keys.
const (
	restoreTabsKey         = "general.restore_tabs"
	previewTabsKey         = "general.preview_tabs"
	confirmCloseKey        = "general.confirm_close_unsaved"
	autoSaveKey            = "general.auto_save"
	autoSaveDelayKey       = "general.auto_save_delay_milliseconds"
	defaultFolderKey       = "general.default_collection_folder"
	languageKey            = "general.language"
	systemNotificationsKey = "notifications.system"
	longRequestKey         = "notifications.long_request_seconds"
)

// Defaults.
const (
	defaultAutoSaveDelay = 1000
	defaultLongRequest   = 10
)

// Settings are the general preferences.
type Settings struct {
	RestoreTabs             bool   `json:"restoreTabs"`
	PreviewTabs             bool   `json:"previewTabs"`
	ConfirmCloseUnsaved     bool   `json:"confirmCloseUnsaved"`
	AutoSave                bool   `json:"autoSave"`
	AutoSaveDelayMs         int    `json:"autoSaveDelayMs"`
	DefaultCollectionFolder string `json:"defaultCollectionFolder"`
	Language                string `json:"language"`
	SystemNotifications     bool   `json:"systemNotifications"`
	LongRequestSeconds      int    `json:"longRequestSeconds"`
}

// Service is bound to the frontend as General.
type Service struct {
	settings  preferences.Store
	publisher eventbus.Publisher
	home      string
}

// NewService returns the general service.
func NewService(settings preferences.Store, publisher eventbus.Publisher, home string) *Service {
	return &Service{settings: settings, publisher: publisher, home: home}
}

// Settings returns the general preferences.
func (service *Service) Settings() Settings {
	store := service.settings
	return Settings{
		RestoreTabs:             preferences.Bool(store, restoreTabsKey, true),
		PreviewTabs:             preferences.Bool(store, previewTabsKey, true),
		ConfirmCloseUnsaved:     preferences.Bool(store, confirmCloseKey, true),
		AutoSave:                preferences.Bool(store, autoSaveKey, false),
		AutoSaveDelayMs:         preferences.Int(store, autoSaveDelayKey, defaultAutoSaveDelay, 200, 60000),
		DefaultCollectionFolder: service.DefaultFolder(),
		Language:                preferences.Text(store, languageKey, "en"),
		SystemNotifications:     preferences.Bool(store, systemNotificationsKey, true),
		LongRequestSeconds:      preferences.Int(store, longRequestKey, defaultLongRequest, 1, 3600),
	}
}

// SaveSettings stores the general preferences.
func (service *Service) SaveSettings(settings Settings) error {
	store := service.settings
	for _, err := range []error{
		preferences.SetBool(store, restoreTabsKey, settings.RestoreTabs),
		preferences.SetBool(store, previewTabsKey, settings.PreviewTabs),
		preferences.SetBool(store, confirmCloseKey, settings.ConfirmCloseUnsaved),
		preferences.SetBool(store, autoSaveKey, settings.AutoSave),
		preferences.SetInt(store, autoSaveDelayKey, settings.AutoSaveDelayMs),
		store.Set(defaultFolderKey, settings.DefaultCollectionFolder),
		store.Set(languageKey, settings.Language),
		preferences.SetBool(store, systemNotificationsKey, settings.SystemNotifications),
		preferences.SetInt(store, longRequestKey, settings.LongRequestSeconds),
	} {
		if err != nil {
			return err
		}
	}
	service.publisher.Publish(domain.EventSettingsChanged, domain.SettingsChangedEvent{Feature: "general"})
	return nil
}

// DefaultFolder is the parent folder offered for a new collection.
//
//wails:ignore
func (service *Service) DefaultFolder() string {
	folder := preferences.Text(service.settings, defaultFolderKey, "")
	if folder == "" {
		return filepath.Join(service.home, "Library", "Rivet")
	}
	if len(folder) > 1 && folder[:2] == "~/" {
		return filepath.Join(service.home, folder[2:])
	}
	return folder
}

// SystemNotifications tells whether system notifications are on.
//
//wails:ignore
func (service *Service) SystemNotifications() bool {
	return preferences.Bool(service.settings, systemNotificationsKey, true)
}

// LongRequestSeconds is when a background request is worth a notification.
//
//wails:ignore
func (service *Service) LongRequestSeconds() int {
	return preferences.Int(service.settings, longRequestKey, defaultLongRequest, 1, 3600)
}

// EnsureDefaultFolder creates the default folder when missing.
//
//wails:ignore
func (service *Service) EnsureDefaultFolder() {
	_ = os.MkdirAll(service.DefaultFolder(), 0o755)
}
