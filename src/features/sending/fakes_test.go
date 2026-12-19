package sending

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rivet/src/domain"
	"rivet/src/features/scripting"
	"rivet/src/shared/interpolation"
	"rivet/src/shared/transport"
)

// testCollection is the identifier of the collection in the tests.
const testCollection = "pets"

// fakeCollections serves request contexts, requests and modules.
type fakeCollections struct {
	mutex      sync.Mutex
	contexts   map[string]RequestContext // by folder path
	requests   map[string]domain.Request // by relative path
	references map[string]string         // reference to relative path
	modules    map[string]string
	saved      []string
}

func (fake *fakeCollections) FolderContext(_ string, folderPath string) (RequestContext, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if context, found := fake.contexts[folderPath]; found {
		return context, nil
	}
	if context, found := fake.contexts[""]; found {
		return context, nil
	}
	return RequestContext{}, errors.New("no context for " + folderPath)
}

func (fake *fakeCollections) FindRequest(_ string, reference string) (string, bool) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	path, found := fake.references[reference]
	return path, found
}

func (fake *fakeCollections) ReadRequest(_ string, relativePath string) (domain.Request, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	request, found := fake.requests[relativePath]
	if !found {
		return domain.Request{}, errors.New("no request " + relativePath)
	}
	return request, nil
}

func (fake *fakeCollections) ReadModule(_ string, relativePath string) (string, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	source, found := fake.modules[relativePath]
	if !found {
		return "", errors.New("no module " + relativePath)
	}
	return source, nil
}

func (fake *fakeCollections) SaveCollectionVariable(_ string, name string, value string, remove bool) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if remove {
		fake.saved = append(fake.saved, "remove "+name)
	} else {
		fake.saved = append(fake.saved, name+"="+value)
	}
	return nil
}

// fakeEnvironments holds environment values by collection and name.
type fakeEnvironments struct {
	mutex   sync.Mutex
	values  map[string]map[string]interpolation.Value // collection + "/" + name
	inUse   domain.EnvironmentReference
	process map[string]string
	set     []string
}

func (fake *fakeEnvironments) Values(collectionIdentifier string, name string) (map[string]interpolation.Value, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	copied := map[string]interpolation.Value{}
	for key, value := range fake.values[collectionIdentifier+"/"+name] {
		copied[key] = value
	}
	return copied, nil
}

func (fake *fakeEnvironments) InUse() domain.EnvironmentReference { return fake.inUse }

func (fake *fakeEnvironments) ProcessEnvironment(string) map[string]string { return fake.process }

func (fake *fakeEnvironments) SetVariable(environment domain.EnvironmentReference, name string, value string, _ domain.ValueType) error {
	if environment.Name == "" {
		return errors.New("no environment is in use")
	}
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.set = append(fake.set, environment.CollectionIdentifier+"/"+environment.Name+":"+name+"="+value)
	return nil
}

func (fake *fakeEnvironments) DeleteVariable(domain.EnvironmentReference, string) error { return nil }
func (fake *fakeEnvironments) DeleteAllVariables(domain.EnvironmentReference) error     { return nil }

// fakeNetwork returns fixed settings and a direct connection.
type fakeNetwork struct {
	settings NetworkSettings
}

func (fake *fakeNetwork) Settings() NetworkSettings { return fake.settings }

func (fake *fakeNetwork) Configuration(*domain.Collection) transport.Configuration {
	return transport.Configuration{VerifyTLS: true, Proxy: transport.ProxySettings{Mode: transport.ProxyOff}}
}

func (fake *fakeNetwork) Trust(string, int, string, string) error { return nil }

// fakeOAuth returns a fixed token and cached credentials.
type fakeOAuth struct {
	mutex       sync.Mutex
	token       string
	credentials map[string]string
	obtained    int
}

func (fake *fakeOAuth) Obtain(context.Context, string, domain.OAuth2Auth, func(context.Context, transport.Request) (transport.Outcome, error), func(context.Context, string, string) (string, error), bool) (string, []domain.Exchange, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.obtained++
	return fake.token, nil, nil
}

func (fake *fakeOAuth) Credential(_ string, reference string) (string, bool) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	value, found := fake.credentials[reference]
	return value, found
}

func (fake *fakeOAuth) ResetToken(string, string) {}

// fakeCookies wraps a standard cookie jar.
type fakeCookies struct {
	jar http.CookieJar
}

func (fake *fakeCookies) Jar() http.CookieJar { return fake.jar }

func (fake *fakeCookies) ForURL(address string) []domain.Cookie {
	parsed, err := url.Parse(address)
	if err != nil {
		return nil
	}
	cookies := []domain.Cookie{}
	for _, cookie := range fake.jar.Cookies(parsed) {
		cookies = append(cookies, domain.Cookie{Name: cookie.Name, Value: cookie.Value, Domain: parsed.Hostname(), Path: "/"})
	}
	return cookies
}

func (fake *fakeCookies) Save(cookie domain.Cookie) error {
	fake.jar.SetCookies(&url.URL{Scheme: "http", Host: cookie.Domain, Path: "/"}, []*http.Cookie{{Name: cookie.Name, Value: cookie.Value, Path: cookie.Path}})
	return nil
}

func (fake *fakeCookies) Delete(string, string, string) error { return nil }
func (fake *fakeCookies) DeleteDomain(string) error           { return nil }
func (fake *fakeCookies) Clear() error                        { return nil }

// fakeHistory keeps body files in a temporary folder and the records in
// memory.
type fakeHistory struct {
	mutex     sync.Mutex
	directory string
	records   []HistoryRecord
	stored    map[string]string
}

func (fake *fakeHistory) BodyFile(sendIdentifier string, _ time.Time) (string, error) {
	return filepath.Join(fake.directory, sendIdentifier+".body"), nil
}

func (fake *fakeHistory) Add(record HistoryRecord) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.records = append(fake.records, record)
	return nil
}

func (fake *fakeHistory) StoredBodyFile(sendIdentifier string) string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.stored[sendIdentifier]
}

// fakePrompts answers every question with answer.
type fakePrompts struct {
	mutex  sync.Mutex
	answer string
	asked  []domain.PromptRequestedEvent
}

func (fake *fakePrompts) Ask(_ context.Context, prompt domain.PromptRequestedEvent) (domain.PromptAnswer, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.asked = append(fake.asked, prompt)
	values := map[string]string{}
	for _, question := range prompt.Questions {
		values[question] = fake.answer
	}
	return domain.PromptAnswer{Choice: domain.ChoiceAnswer, Values: values}, nil
}

// published is one event the service sent.
type published struct {
	name    string
	payload any
}

// recordingPublisher keeps every event.
type recordingPublisher struct {
	mutex  sync.Mutex
	events []published
}

func (publisher *recordingPublisher) Publish(name string, payload any) {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	publisher.events = append(publisher.events, published{name: name, payload: payload})
}

func (publisher *recordingPublisher) names() []string {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	names := []string{}
	for _, event := range publisher.events {
		names = append(names, event.name)
	}
	return names
}

// console lists the console entries of a level.
func (publisher *recordingPublisher) console(level string) []string {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	texts := []string{}
	for _, event := range publisher.events {
		if entry, ok := event.payload.(domain.ConsoleEntry); ok && event.name == domain.EventConsole && entry.Level == level {
			texts = append(texts, entry.Text)
		}
	}
	return texts
}

// harness is a sending service with fakes around it.
type harness struct {
	service      *Service
	collections  *fakeCollections
	environments *fakeEnvironments
	network      *fakeNetwork
	oauth        *fakeOAuth
	history      *fakeHistory
	prompts      *fakePrompts
	publisher    *recordingPublisher
}

// sharedEngine compiles the script libraries once for every test.
var sharedEngine = scripting.NewEngine()

func newHarness(t *testing.T) *harness {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("creating a cookie jar: %v", err)
	}
	fixture := &harness{
		collections:  &fakeCollections{contexts: map[string]RequestContext{}, requests: map[string]domain.Request{}, references: map[string]string{}, modules: map[string]string{}},
		environments: &fakeEnvironments{values: map[string]map[string]interpolation.Value{}, process: map[string]string{}},
		network: &fakeNetwork{settings: NetworkSettings{
			TimeoutMilliseconds: 5000, FollowRedirects: true, MaximumRedirects: 5, EncodeURL: true,
			ScriptTimeout: 5 * time.Second, ScriptRequests: true,
		}},
		oauth:     &fakeOAuth{credentials: map[string]string{}},
		history:   &fakeHistory{directory: t.TempDir(), stored: map[string]string{}},
		prompts:   &fakePrompts{},
		publisher: &recordingPublisher{},
	}
	fixture.service = NewService(Dependencies{
		Collections: fixture.collections, Environments: fixture.environments, Network: fixture.network, OAuth: fixture.oauth,
		Cookies: &fakeCookies{jar: jar}, History: fixture.history, Prompts: fixture.prompts, Engine: sharedEngine,
		Client: transport.NewClient(), Publisher: fixture.publisher, Version: "test", Home: t.TempDir(),
	})
	return fixture
}

// collectionContext is a collection with two nested folders.
func collectionContext() RequestContext {
	return RequestContext{
		Collection: domain.Collection{Identifier: testCollection, Name: "Pets", Path: "/collections/pets"},
		Folders: []domain.Folder{
			{RelativePath: "outer", Name: "outer"},
			{RelativePath: "outer/inner", Name: "inner"},
		},
		ScriptsAllowed: true,
	}
}

// setEnvironment uses an environment Local with these values.
func (fixture *harness) setEnvironment(values map[string]interpolation.Value) {
	fixture.environments.values[testCollection+"/Local"] = values
	fixture.environments.inUse = domain.EnvironmentReference{CollectionIdentifier: testCollection, Name: "Local"}
}

// receivedRequest is what the echo server saw.
type receivedRequest struct {
	Method           string
	URI              string
	Headers          http.Header
	Body             string
	ContentLength    int64
	TransferEncoding []string
}

// echoServer is a localhost server that records requests and answers
// with fixed bodies by path.
type echoServer struct {
	server   *httptest.Server
	mutex    sync.Mutex
	received []receivedRequest
}

func newEchoServer(t *testing.T) *echoServer {
	t.Helper()
	echo := &echoServer{}
	echo.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		echo.mutex.Lock()
		echo.received = append(echo.received, receivedRequest{
			Method: request.Method, URI: request.RequestURI, Headers: request.Header.Clone(), Body: string(body),
			ContentLength: request.ContentLength, TransferEncoding: request.TransferEncoding,
		})
		echo.mutex.Unlock()
		switch {
		case request.URL.Path == "/pet":
			writer.Header().Set("Content-Type", "application/json")
			writer.Header().Set("X-Thing", "thing-value")
			_, _ = writer.Write([]byte(`{"id":99,"name":"Rex","items":[{"name":"ball"},{"name":"bone"}]}`))
		case request.URL.Path == "/graphql":
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"data":null,"errors":[{"message":"no pets"}]}`))
		case strings.HasPrefix(request.URL.Path, "/login"):
			http.SetCookie(writer, &http.Cookie{Name: "session", Value: "session-value", Path: "/"})
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"loggedIn":true}`))
		default:
			writer.Header().Set("Content-Type", "application/json")
			encoded, _ := json.Marshal(map[string]any{"method": request.Method, "uri": request.RequestURI})
			_, _ = writer.Write(encoded)
		}
	}))
	t.Cleanup(echo.server.Close)
	return echo
}

func (echo *echoServer) requests() []receivedRequest {
	echo.mutex.Lock()
	defer echo.mutex.Unlock()
	return append([]receivedRequest{}, echo.received...)
}

func (echo *echoServer) last(t *testing.T) receivedRequest {
	t.Helper()
	requests := echo.requests()
	if len(requests) == 0 {
		t.Fatalf("the server received nothing")
	}
	return requests[len(requests)-1]
}

func plainValue(raw string) interpolation.Value {
	return interpolation.Value{Raw: raw, Type: domain.ValueString}
}

func secretValue(raw string) interpolation.Value {
	return interpolation.Value{Raw: raw, Type: domain.ValueString, Secret: true}
}
