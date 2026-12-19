// Package sending runs the send pipeline (plan, section 10.4): load the
// request with what it inherits, set variables, run the pre-request
// scripts, ask for prompts, fill variables, apply auth, build the request,
// send it, receive the body, run the post-response scripts, check the
// assertions and tests, and record the result.
package sending

import (
	"context"
	"net/http"
	"sync"
	"time"

	"rivet/src/domain"
	"rivet/src/features/scripting"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/interpolation"
	"rivet/src/shared/transport"
)

// Collections is what sending needs of the collections feature.
type Collections interface {
	FolderContext(identifier string, folderPath string) (RequestContext, error)
	FindRequest(identifier string, reference string) (string, bool)
	ReadRequest(identifier string, relativePath string) (domain.Request, error)
	ReadModule(identifier string, relativePath string) (string, error)
	SaveCollectionVariable(identifier string, name string, value string, remove bool) error
}

// RequestContext is a request's collection and folders.
type RequestContext struct {
	Collection      domain.Collection
	Folders         []domain.Folder
	ScriptsAllowed  bool
	HistoryExcluded bool
}

// Environments is what sending needs of the environments feature.
type Environments interface {
	Values(collectionIdentifier string, name string) (map[string]interpolation.Value, error)
	InUse() domain.EnvironmentReference
	ProcessEnvironment(collectionIdentifier string) map[string]string
	SetVariable(environment domain.EnvironmentReference, name string, value string, valueType domain.ValueType) error
	DeleteVariable(environment domain.EnvironmentReference, name string) error
	DeleteAllVariables(environment domain.EnvironmentReference) error
}

// NetworkSettings are the request defaults and connection settings.
type NetworkSettings struct {
	TimeoutMilliseconds  int
	FollowRedirects      bool
	MaximumRedirects     int
	ForwardAuthorization bool
	EncodeURL            bool
	UserAgent            string
	SendNoCache          bool
	BodyLimitBytes       int64
	ScriptTimeout        time.Duration
	ScriptRequests       bool
}

// Network is what sending needs of the network feature.
type Network interface {
	Settings() NetworkSettings
	Configuration(collection *domain.Collection) transport.Configuration
	Trust(host string, port int, fingerprint string, subject string) error
}

// OAuth is what sending needs of the OAuth feature.
type OAuth interface {
	Obtain(ctx context.Context, collectionIdentifier string, configuration domain.OAuth2Auth, do func(context.Context, transport.Request) (transport.Outcome, error), ask func(context.Context, string, string) (string, error), forceNew bool) (string, []domain.Exchange, error)
	Credential(collectionIdentifier string, reference string) (string, bool)
	ResetToken(collectionIdentifier string, identifier string)
}

// Cookies is what sending needs of the cookie jar.
type Cookies interface {
	Jar() http.CookieJar
	ForURL(address string) []domain.Cookie
	Save(cookie domain.Cookie) error
	Delete(cookieDomain string, cookiePath string, name string) error
	DeleteDomain(cookieDomain string) error
	Clear() error
}

// History is what sending needs of the history feature.
type History interface {
	BodyFile(sendIdentifier string, at time.Time) (string, error)
	Add(record HistoryRecord) error
	StoredBodyFile(sendIdentifier string) string
}

// HistoryRecord is a send to record.
type HistoryRecord struct {
	Result               domain.SendResult
	CollectionIdentifier string
	CollectionName       string
	RelativePath         string
	RequestName          string
	EnvironmentName      string
	RequestType          domain.RequestType
	RunIdentifier        string
}

// Prompts asks the user in the middle of a send.
type Prompts interface {
	Ask(ctx context.Context, prompt domain.PromptRequestedEvent) (domain.PromptAnswer, error)
}

// Notifier shows a system notification for a long request.
type Notifier interface {
	Notify(kind string, title string, body string, target string)
	WindowFocused() bool
	LongRequestSeconds() int
}

// Dependencies wire the service.
type Dependencies struct {
	Collections  Collections
	Environments Environments
	Network      Network
	OAuth        OAuth
	Cookies      Cookies
	History      History
	Prompts      Prompts
	Notifier     Notifier
	Engine       *scripting.Engine
	Client       *transport.Client
	Publisher    eventbus.Publisher
	Version      string
	Home         string
	OpenBrowser  func(address string) error
	ChooseSave   func(title string, name string) (string, error)
}

// Service is bound to the frontend as Sending.
type Service struct {
	dependencies Dependencies
	runtime      *runtimeVariables

	mutex  sync.Mutex
	active map[string]context.CancelFunc
	bodies map[string]bodyRecord
	// approvedFiles are body files outside their collection the user
	// agreed to send, for the rest of the session.
	approvedFiles map[string]bool
}

// bodyRecord is where the body of a recent send is, and what it is.
type bodyRecord struct {
	file        string
	contentType string
	charset     string
	size        int64
}

// NewService returns the sending service.
func NewService(dependencies Dependencies) *Service {
	return &Service{
		dependencies: dependencies, runtime: newRuntimeVariables(dependencies.Publisher),
		active: map[string]context.CancelFunc{}, bodies: map[string]bodyRecord{}, approvedFiles: map[string]bool{},
	}
}

// SendInput is what the window asks to send: the request as edited.
type SendInput struct {
	TabIdentifier        string         `json:"tabIdentifier"`
	CollectionIdentifier string         `json:"collectionIdentifier"`
	RelativePath         string         `json:"relativePath"`
	Request              domain.Request `json:"request"`
}

// Send runs the pipeline for a tab and returns when the send ends. The
// result also goes out as requests:send-finished.
func (service *Service) Send(input SendInput) (domain.SendResult, error) {
	ctx, cancel := context.WithCancel(context.Background())
	service.mutex.Lock()
	if previous, found := service.active[input.TabIdentifier]; found {
		previous()
	}
	service.active[input.TabIdentifier] = cancel
	service.mutex.Unlock()
	defer func() {
		service.mutex.Lock()
		delete(service.active, input.TabIdentifier)
		service.mutex.Unlock()
		cancel()
	}()
	started := time.Now()
	result, _ := service.Execute(ctx, Execution{
		TabIdentifier: input.TabIdentifier, CollectionIdentifier: input.CollectionIdentifier,
		RelativePath: input.RelativePath, Request: input.Request, Interactive: true, KeepBody: true,
	})
	service.notifyLongRequest(result, time.Since(started))
	return result, nil
}

// Cancel stops the send of a tab.
func (service *Service) Cancel(tabIdentifier string) {
	service.mutex.Lock()
	cancel, found := service.active[tabIdentifier]
	service.mutex.Unlock()
	if found {
		cancel()
	}
}

// Sending tells whether a tab has a send in flight.
func (service *Service) Sending(tabIdentifier string) bool {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	_, found := service.active[tabIdentifier]
	return found
}

// CancelAll stops every send, as when the app quits.
//
//wails:ignore
func (service *Service) CancelAll() {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	for _, cancel := range service.active {
		cancel()
	}
}

func (service *Service) notifyLongRequest(result domain.SendResult, duration time.Duration) {
	notifier := service.dependencies.Notifier
	if notifier == nil || notifier.WindowFocused() || duration < time.Duration(notifier.LongRequestSeconds())*time.Second {
		return
	}
	title := result.Request.Method + " " + result.Request.Name
	body := "Finished"
	if result.Response != nil {
		body = "Finished with " + itoa(result.Response.Status) + " " + result.Response.StatusText
	} else if result.Failure != nil {
		body = result.Failure.Message
	}
	notifier.Notify(domain.NotificationRequestFinished, title, body, "tab:"+result.TabIdentifier)
}

func (service *Service) publish(name string, payload any) {
	if service.dependencies.Publisher != nil {
		service.dependencies.Publisher.Publish(name, payload)
	}
}

func (service *Service) console(entry domain.ConsoleEntry) {
	if entry.At.IsZero() {
		entry.At = time.Now()
	}
	service.publish(domain.EventConsole, entry)
}

// failureOf turns an error into the result's failure.
func failureOf(err error) *domain.Failure {
	if err == nil {
		return nil
	}
	kind := failures.KindOf(err)
	if kind == "" {
		kind = failures.KindNetwork
	}
	return &domain.Failure{Kind: string(kind), Message: failures.MessageOf(err), Action: actionFor(kind)}
}

// actionFor names what the window offers for a failure kind.
func actionFor(kind failures.Kind) string {
	switch kind {
	case failures.KindTLSUntrusted:
		return "trustCertificate"
	case failures.KindTLSHandshake:
		return "openCertificateSettings"
	case failures.KindProxyFailed:
		return "openProxySettings"
	case failures.KindTimeout, failures.KindTooManyRedirects:
		return "openRequestSettings"
	case failures.KindAuthFailed:
		return "openAuth"
	case failures.KindFileNotFound:
		return "chooseFile"
	case failures.KindScriptTimeout:
		return "openScriptSettings"
	}
	return ""
}
