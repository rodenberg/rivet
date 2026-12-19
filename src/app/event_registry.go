package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"rivet/src/domain"
)

// Registering the events lets the binding generator emit their TypeScript
// types and lets Wails check the payload of every emitted event.
func init() {
	application.RegisterEvent[domain.CollectionsChangedEvent](domain.EventCollectionsChanged)
	application.RegisterEvent[domain.RegistryChangedEvent](domain.EventCollectionsRegistryChanged)
	application.RegisterEvent[domain.EnvironmentsChangedEvent](domain.EventEnvironmentsChanged)
	application.RegisterEvent[domain.SendStartedEvent](domain.EventSendStarted)
	application.RegisterEvent[domain.SendProgressEvent](domain.EventSendProgress)
	application.RegisterEvent[domain.StreamEventEvent](domain.EventStreamEvent)
	application.RegisterEvent[domain.SendFinishedEvent](domain.EventSendFinished)
	application.RegisterEvent[domain.ConsoleEntry](domain.EventConsole)
	application.RegisterEvent[domain.PromptRequestedEvent](domain.EventPromptRequested)
	application.RegisterEvent[domain.PromptResolvedEvent](domain.EventPromptResolved)
	application.RegisterEvent[domain.OAuthTokenChangedEvent](domain.EventOAuthTokenChanged)
	application.RegisterEvent[domain.RunnerProgressEvent](domain.EventRunnerProgress)
	application.RegisterEvent[domain.RunnerFinishedEvent](domain.EventRunnerFinished)
	application.RegisterEvent[domain.CookiesChangedEvent](domain.EventCookiesChanged)
	application.RegisterEvent[domain.HistoryAddedEvent](domain.EventHistoryAdded)
	application.RegisterEvent[domain.SettingsChangedEvent](domain.EventSettingsChanged)
	application.RegisterEvent[domain.ThemesChangedEvent](domain.EventThemesChanged)
	application.RegisterEvent[domain.PluginsChangedEvent](domain.EventPluginsChanged)
	application.RegisterEvent[domain.NotificationsChangedEvent](domain.EventNotificationsChanged)
	application.RegisterEvent[domain.NotificationOpenedEvent](domain.EventNotificationOpened)
	application.RegisterEvent[domain.NavigateEvent](domain.EventNavigate)
	application.RegisterEvent[domain.FilesDroppedEvent](domain.EventFilesDropped)
	application.RegisterEvent[domain.RuntimeVariablesChangedEvent](domain.EventRuntimeVariablesChanged)
}
