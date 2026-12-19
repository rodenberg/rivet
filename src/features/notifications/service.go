// Package notifications shows system notifications when something needs the
// user while the window is in the background, and keeps their history for
// the bell of the status bar.
package notifications

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/preferences"
)

// historyLimit is the number of entries kept.
const historyLimit = 300

// targetData is the key of the target in the user info of a notification.
const targetData = "target"

// Kinds the user can turn off, with the key of their setting.
var kinds = domain.NotificationKinds

// systemSettingsCommands open the notification settings of the system.
var systemSettingsCommands = map[string][]string{
	"darwin":  {"open", "x-apple.systempreferences:com.apple.Notifications-Settings.extension"},
	"windows": {"rundll32", "url.dll,FileProtocolHandler", "ms-settings:notifications"},
}

// Service sends the notifications and keeps their history.
type Service struct {
	database  *sql.DB
	settings  preferences.Store
	publisher eventbus.Publisher

	mutex         sync.Mutex
	native        *notifications.NotificationService
	windowFocused bool
	stopped       bool
	systemEnabled func() bool
}

// NewService returns the notification service.
func NewService(connection *sql.DB, settings preferences.Store, publisher eventbus.Publisher) *Service {
	return &Service{database: connection, settings: settings, publisher: publisher, windowFocused: true}
}

// Start opens the native notifications. A failure, as in a build without a
// bundle identifier, leaves the history working.
//
//wails:ignore
func (service *Service) Start(ctx context.Context) error {
	native := notifications.New()
	if err := native.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		return err
	}
	native.OnNotificationResponse(func(result notifications.NotificationResult) {
		if result.Error != nil {
			return
		}
		target, _ := result.Response.UserInfo[targetData].(string)
		service.publisher.Publish(domain.EventNotificationOpened, domain.NotificationOpenedEvent{Target: target})
	})
	service.mutex.Lock()
	service.native = native
	service.mutex.Unlock()
	if _, err := native.RequestNotificationAuthorization(); err != nil {
		slog.Warn("asking for the notification permission", "error", err)
	}
	return nil
}

// Stop releases the native notifications.
//
//wails:ignore
func (service *Service) Stop() {
	service.mutex.Lock()
	native := service.native
	service.native = nil
	service.stopped = true
	service.mutex.Unlock()
	if native != nil {
		_ = native.ServiceShutdown()
	}
}

// SetSystemSwitch wires the app-wide "system notifications" setting.
//
//wails:ignore
func (service *Service) SetSystemSwitch(enabled func() bool) {
	service.systemEnabled = enabled
}

// WindowFocused tells whether the window is in front.
//
//wails:ignore
func (service *Service) WindowFocused() bool {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return service.windowFocused
}

// SetWindowFocused tells whether the window is in front: notifications only
// go to the system when it is not.
//
//wails:ignore
func (service *Service) SetWindowFocused(focused bool) {
	service.mutex.Lock()
	service.windowFocused = focused
	service.mutex.Unlock()
}

// Notify records a notification and shows it as a system notification
// when its kind is on and the window is not in front.
//
//wails:ignore
func (service *Service) Notify(kind string, title string, body string, target string) {
	entry := domain.Notification{ID: domain.NewIdentifier(), Kind: kind, Title: title, Body: body, Target: target, CreatedAt: time.Now()}
	if err := service.add(entry); err != nil {
		slog.Warn("recording a notification", "error", err)
	} else {
		service.publisher.Publish(domain.EventNotificationsChanged, domain.NotificationsChangedEvent{})
	}
	service.mutex.Lock()
	native := service.native
	stopped := service.stopped
	focused := service.windowFocused
	service.mutex.Unlock()
	if native == nil || stopped || focused || !service.KindEnabled(kind) || (service.systemEnabled != nil && !service.systemEnabled()) {
		return
	}
	if allowed, err := native.CheckNotificationAuthorization(); err != nil || !allowed {
		return
	}
	options := notifications.NotificationOptions{ID: entry.ID, Title: title, Body: body, Data: map[string]interface{}{targetData: target}}
	if err := native.SendNotification(options); err != nil {
		slog.Warn("sending a notification", "error", err)
	}
}

// Kinds returns whether each kind is on.
func (service *Service) Kinds() map[string]bool {
	result := map[string]bool{}
	for _, kind := range kinds {
		result[kind] = service.KindEnabled(kind)
	}
	return result
}

// KindEnabled tells whether a kind is on.
//
//wails:ignore
func (service *Service) KindEnabled(kind string) bool {
	return preferences.Bool(service.settings, "notifications."+kind, true)
}

// SetKindEnabled turns a kind on or off.
func (service *Service) SetKindEnabled(kind string, enabled bool) error {
	for _, known := range kinds {
		if known == kind {
			return preferences.SetBool(service.settings, "notifications."+kind, enabled)
		}
	}
	return failures.New(failures.KindInvalidInput, "Unknown notification kind "+kind)
}

// SystemState is what the system lets the application do.
type SystemState struct {
	Allowed     bool `json:"allowed"`
	HasSettings bool `json:"hasSettings"`
}

// SystemState reports whether a notification would reach the user.
func (service *Service) SystemState() SystemState {
	_, hasSettings := systemSettingsCommands[runtime.GOOS]
	state := SystemState{HasSettings: hasSettings}
	service.mutex.Lock()
	native := service.native
	service.mutex.Unlock()
	if native != nil {
		allowed, err := native.CheckNotificationAuthorization()
		state.Allowed = err == nil && allowed
	}
	return state
}

// SendTest shows a notification, even with the window in front.
func (service *Service) SendTest() error {
	service.mutex.Lock()
	native := service.native
	service.mutex.Unlock()
	if native == nil || !service.SystemState().Allowed {
		return failures.New(failures.KindDenied, "The system blocks the notifications of Rivet.")
	}
	return native.SendNotification(notifications.NotificationOptions{ID: "test", Title: "Rivet", Body: "Notifications work."})
}

// OpenSystemSettings opens the notification settings of the system.
func (service *Service) OpenSystemSettings() error {
	arguments, found := systemSettingsCommands[runtime.GOOS]
	if !found {
		return failures.New(failures.KindNotFound, "This system has no notification settings to open")
	}
	return exec.Command(arguments[0], arguments[1:]...).Run()
}

// History returns the notifications, newest first.
func (service *Service) History() ([]domain.Notification, error) {
	rows, err := service.database.Query(`SELECT id, kind, title, body, target, created_at, read_at FROM notification_history ORDER BY created_at DESC LIMIT ?`, historyLimit)
	if err != nil {
		return nil, fmt.Errorf("reading the notifications: %w", err)
	}
	defer rows.Close()
	entries := []domain.Notification{}
	for rows.Next() {
		var entry domain.Notification
		var createdAt, readAt string
		if err := rows.Scan(&entry.ID, &entry.Kind, &entry.Title, &entry.Body, &entry.Target, &createdAt, &readAt); err != nil {
			return nil, fmt.Errorf("reading a notification: %w", err)
		}
		entry.CreatedAt = database.ParseTime(createdAt)
		entry.Read = readAt != ""
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

// MarkAllRead marks every notification read.
func (service *Service) MarkAllRead() error {
	if _, err := service.database.Exec(`UPDATE notification_history SET read_at = ? WHERE read_at = ''`, database.FormatTime(time.Now())); err != nil {
		return fmt.Errorf("marking the notifications read: %w", err)
	}
	service.publisher.Publish(domain.EventNotificationsChanged, domain.NotificationsChangedEvent{})
	return nil
}

// ClearHistory forgets every notification.
func (service *Service) ClearHistory() error {
	if _, err := service.database.Exec(`DELETE FROM notification_history`); err != nil {
		return fmt.Errorf("clearing the notifications: %w", err)
	}
	service.publisher.Publish(domain.EventNotificationsChanged, domain.NotificationsChangedEvent{})
	return nil
}

func (service *Service) add(entry domain.Notification) error {
	if _, err := service.database.Exec(`INSERT INTO notification_history (id, kind, title, body, target, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		entry.ID, entry.Kind, entry.Title, entry.Body, entry.Target, database.FormatTime(entry.CreatedAt)); err != nil {
		return err
	}
	_, err := service.database.Exec(`DELETE FROM notification_history WHERE id NOT IN (SELECT id FROM notification_history ORDER BY created_at DESC LIMIT ?)`, historyLimit)
	return err
}
