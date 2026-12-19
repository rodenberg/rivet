package domain

// Event names, forwarded to the frontend under the same name.
const (
	EventCollectionsChanged         = "collections:changed"
	EventCollectionsRegistryChanged = "collections:registry-changed"
	EventEnvironmentsChanged        = "environments:changed"
	EventSendStarted                = "requests:send-started"
	EventSendProgress               = "requests:send-progress"
	EventStreamEvent                = "requests:stream-event"
	EventSendFinished               = "requests:send-finished"
	EventConsole                    = "scripts:console"
	EventPromptRequested            = "prompts:requested"
	EventPromptResolved             = "prompts:resolved"
	EventOAuthTokenChanged          = "oauth:token-changed"
	EventRunnerProgress             = "runner:progress"
	EventRunnerFinished             = "runner:finished"
	EventCookiesChanged             = "cookies:changed"
	EventHistoryAdded               = "history:added"
	EventSettingsChanged            = "settings:changed"
	EventThemesChanged              = "themes:changed"
	EventPluginsChanged             = "plugins:changed"
	EventNotificationsChanged       = "notifications:changed"
	EventNotificationOpened         = "notification:opened"
	EventNavigate                   = "app:navigate"
	EventFilesDropped               = "files:dropped"
	EventRuntimeVariablesChanged    = "variables:runtime-changed"
)

// CollectionsChangedEvent tells files of a collection changed on disk or
// were written by the app.
type CollectionsChangedEvent struct {
	CollectionIdentifier string   `json:"collectionIdentifier"`
	Changed              []string `json:"changed"`
	Added                []string `json:"added"`
	Removed              []string `json:"removed"`
	External             bool     `json:"external"`
}

// RegistryChangedEvent tells a collection was opened, closed, moved or went
// missing.
type RegistryChangedEvent struct{}

// EnvironmentsChangedEvent tells an environment changed.
type EnvironmentsChangedEvent struct {
	CollectionIdentifier string `json:"collectionIdentifier"`
	Name                 string `json:"name"`
}

// SendStartedEvent tells a send began.
type SendStartedEvent struct {
	TabIdentifier  string `json:"tabIdentifier"`
	SendIdentifier string `json:"sendIdentifier"`
}

// SendProgressEvent reports bytes received during a send.
type SendProgressEvent struct {
	TabIdentifier  string `json:"tabIdentifier"`
	SendIdentifier string `json:"sendIdentifier"`
	Phase          string `json:"phase"`
	BytesReceived  int64  `json:"bytesReceived"`
}

// StreamEventEvent carries one server-sent event.
type StreamEventEvent struct {
	TabIdentifier  string      `json:"tabIdentifier"`
	SendIdentifier string      `json:"sendIdentifier"`
	Event          StreamEvent `json:"event"`
}

// SendFinishedEvent carries the result of a send.
type SendFinishedEvent struct {
	TabIdentifier string     `json:"tabIdentifier"`
	Result        SendResult `json:"result"`
}

// ConsoleEvent carries a console line.
type ConsoleEvent = ConsoleEntry

// PromptRequestedEvent asks the user something in the middle of a send.
type PromptRequestedEvent struct {
	Identifier string            `json:"identifier"`
	Kind       string            `json:"kind"` // certificate, variable, outsideFile
	Title      string            `json:"title"`
	Message    string            `json:"message"`
	Questions  []string          `json:"questions"`
	Details    map[string]string `json:"details"`
	Choices    []string          `json:"choices"`
}

// Prompt choices.
const (
	ChoiceCancel = "cancel"
	ChoiceOnce   = "once"
	ChoiceTrust  = "trust"
	ChoiceAnswer = "answer"
)

// PromptAnswer is the user's reply to a prompt.
type PromptAnswer struct {
	Choice string            `json:"choice"`
	Values map[string]string `json:"values"`
}

// PromptResolvedEvent tells a prompt no longer waits.
type PromptResolvedEvent struct {
	Identifier string `json:"identifier"`
}

// OAuthTokenChangedEvent tells a token was fetched, refreshed or cleared.
type OAuthTokenChangedEvent struct {
	CollectionIdentifier string `json:"collectionIdentifier"`
	TokenIdentifier      string `json:"tokenIdentifier"`
}

// RunnerProgressEvent carries a finished request of a run.
type RunnerProgressEvent struct {
	RunIdentifier string    `json:"runIdentifier"`
	Result        RunResult `json:"result"`
}

// RunnerFinishedEvent carries the totals of a run.
type RunnerFinishedEvent struct {
	Run Run `json:"run"`
}

// CookiesChangedEvent tells the jar changed.
type CookiesChangedEvent struct {
	Domains []string `json:"domains"`
}

// HistoryAddedEvent tells a send was recorded.
type HistoryAddedEvent struct {
	Identifier string `json:"identifier"`
}

// SettingsChangedEvent tells settings of a feature changed.
type SettingsChangedEvent struct {
	Feature string `json:"feature"`
}

// ThemesChangedEvent tells the theme list changed.
type ThemesChangedEvent struct{}

// PluginsChangedEvent tells the plugins were reloaded.
type PluginsChangedEvent struct{}

// NotificationsChangedEvent tells the notification history changed.
type NotificationsChangedEvent struct{}

// NotificationOpenedEvent tells the user clicked a notification.
type NotificationOpenedEvent struct {
	Target string `json:"target"`
}

// NavigateEvent asks the window to show a screen.
type NavigateEvent struct {
	Screen string `json:"screen"`
	Target string `json:"target"`
}

// FilesDroppedEvent tells files or folders were dropped on the window from
// the Finder. Target names the area they were dropped on.
type FilesDroppedEvent struct {
	Paths  []string `json:"paths"`
	Target string   `json:"target"`
}

// RuntimeVariablesChangedEvent tells the runtime variables changed.
type RuntimeVariablesChangedEvent struct{}
