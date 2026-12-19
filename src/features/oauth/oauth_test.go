package oauth

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/failures"
	"rivet/src/shared/secrets"
	"rivet/src/shared/transport"
)

const testCollection = "collection-1"

// recordingPublisher counts the events the service published.
type recordingPublisher struct {
	mutex  sync.Mutex
	events []string
}

func (publisher *recordingPublisher) Publish(name string, _ any) {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	publisher.events = append(publisher.events, name)
}

// receivedRequest is what the token endpoint saw.
type receivedRequest struct {
	form    url.Values
	query   url.Values
	headers http.Header
}

// tokenServer is a fake OAuth token endpoint on localhost.
type tokenServer struct {
	server   *httptest.Server
	mutex    sync.Mutex
	received []receivedRequest
	// answer writes the response of each token request.
	answer func(writer http.ResponseWriter, form url.Values)
}

func newTokenServer(t *testing.T, answer func(writer http.ResponseWriter, form url.Values)) *tokenServer {
	t.Helper()
	fake := &tokenServer{answer: answer}
	fake.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if err := request.ParseForm(); err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		fake.mutex.Lock()
		fake.received = append(fake.received, receivedRequest{form: request.PostForm, query: request.URL.Query(), headers: request.Header.Clone()})
		fake.mutex.Unlock()
		fake.answer(writer, request.PostForm)
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (fake *tokenServer) requests() []receivedRequest {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]receivedRequest{}, fake.received...)
}

func (fake *tokenServer) address() string {
	return fake.server.URL + "/token"
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func newTestService(t *testing.T, browser Browser) (*Service, *secrets.MemoryStore) {
	t.Helper()
	connection, err := database.OpenInMemory()
	if err != nil {
		t.Fatalf("opening the database: %v", err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	secretStore := secrets.NewMemoryStore()
	return NewService(connection, secretStore, &recordingPublisher{}, browser), secretStore
}

// sender sends token requests through the real transport.
func sender() Do {
	client := transport.NewClient()
	configuration := transport.Configuration{VerifyTLS: true, Proxy: transport.ProxySettings{Mode: transport.ProxyOff}}
	return func(ctx context.Context, request transport.Request) (transport.Outcome, error) {
		return client.Do(ctx, configuration, request)
	}
}

func TestClientCredentialsInBodyAndHeader(t *testing.T) {
	server := newTokenServer(t, func(writer http.ResponseWriter, form url.Values) {
		writeJSON(writer, http.StatusOK, map[string]any{"access_token": "token-" + form.Get("grant_type"), "token_type": "Bearer", "expires_in": 3600, "scope": "read"})
	})
	service, secretStore := newTestService(t, nil)

	inBody := domain.OAuth2Auth{
		GrantType: domain.GrantClientCredentials, AccessTokenURL: server.address(), ClientID: "client id", ClientSecret: "secret&value",
		Scope: "read", TokenIdentifier: "body", AutoFetch: true,
		AdditionalParameters: domain.OAuth2Parameters{Token: []domain.OAuth2Parameter{
			{Name: "audience", Value: "api", SendIn: "body"},
			{Name: "X-Extra", Value: "header-value", SendIn: "headers"},
			{Name: "tenant", Value: "acme", SendIn: "queryparams"},
			{Name: "ignored", Value: "no", Disabled: true},
		}},
	}
	result, err := service.Obtain(context.Background(), testCollection, inBody, sender(), nil, false)
	if err != nil {
		t.Fatalf("obtaining: %v", err)
	}
	if result.Value != "token-client_credentials" {
		t.Fatalf("token = %q", result.Value)
	}
	if len(result.Exchanges) != 1 || result.Exchanges[0].Label != LabelToken {
		t.Fatalf("exchanges = %+v", result.Exchanges)
	}
	request := server.requests()[0]
	if request.form.Get("grant_type") != "client_credentials" || request.form.Get("client_id") != "client id" ||
		request.form.Get("client_secret") != "secret&value" || request.form.Get("scope") != "read" || request.form.Get("audience") != "api" {
		t.Fatalf("body form = %v", request.form)
	}
	if request.form.Has("ignored") || request.headers.Get("Authorization") != "" {
		t.Fatalf("unexpected form or header: %v %v", request.form, request.headers)
	}
	if request.headers.Get("X-Extra") != "header-value" || request.query.Get("tenant") != "acme" {
		t.Fatalf("extra header or query missing: %v %v", request.headers, request.query)
	}
	if _, found, _ := secretStore.Get(secretName(testCollection, "body")); !found {
		t.Fatalf("the token was not stored in the Keychain")
	}
	info := service.Info(testCollection, "body")
	if !info.Present || info.Expired || info.Scope != "read" || info.ExpiresAt == nil || info.HasRefreshToken {
		t.Fatalf("info = %+v", info)
	}

	inHeader := inBody
	inHeader.TokenIdentifier = "header"
	inHeader.CredentialsPlacement = "basic_auth_header"
	inHeader.AdditionalParameters = domain.OAuth2Parameters{}
	if _, err := service.Obtain(context.Background(), testCollection, inHeader, sender(), nil, false); err != nil {
		t.Fatalf("obtaining with the header: %v", err)
	}
	request = server.requests()[1]
	if request.form.Has("client_id") || request.form.Has("client_secret") {
		t.Fatalf("credentials in the body with basic_auth_header: %v", request.form)
	}
	username, password, ok := (&http.Request{Header: request.headers}).BasicAuth()
	if !ok || username != url.QueryEscape("client id") || password != url.QueryEscape("secret&value") {
		t.Fatalf("basic auth = %q %q %v", username, password, ok)
	}
}

func TestPasswordGrant(t *testing.T) {
	server := newTokenServer(t, func(writer http.ResponseWriter, form url.Values) {
		if form.Get("username") != "ron" || form.Get("password") != "hunter2" {
			writeJSON(writer, http.StatusUnauthorized, map[string]any{"error": "invalid_grant"})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"access_token": "password-token", "refresh_token": "refresh-1", "id_token": "id-token", "expires_in": "120"})
	})
	service, _ := newTestService(t, nil)
	configuration := domain.OAuth2Auth{
		GrantType: domain.GrantPassword, AccessTokenURL: server.address(), ClientID: "client", Username: "ron", Password: "hunter2",
		Scope: "profile", AutoFetch: true,
	}
	result, err := service.Obtain(context.Background(), testCollection, configuration, sender(), nil, false)
	if err != nil {
		t.Fatalf("obtaining: %v", err)
	}
	if result.Value != "password-token" {
		t.Fatalf("token = %q", result.Value)
	}
	form := server.requests()[0].form
	if form.Get("grant_type") != "password" || form.Get("scope") != "profile" || form.Has("client_secret") {
		t.Fatalf("form = %v", form)
	}
	info := service.Info(testCollection, "credentials")
	if !info.HasRefreshToken || info.ExpiresAt == nil {
		t.Fatalf("a string expires_in or the refresh token was lost: %+v", info)
	}

	// The id_token source picks the ID token; forceNew fetches again.
	configuration.TokenSource = "id_token"
	result, err = service.Obtain(context.Background(), testCollection, configuration, sender(), nil, true)
	if err != nil || result.Value != "id-token" {
		t.Fatalf("id token = %q, %v", result.Value, err)
	}
	if len(server.requests()) != 2 {
		t.Fatalf("forceNew made %d requests", len(server.requests()))
	}
}

// freeLoopbackAddress returns a port on 127.0.0.1 nobody listens on.
func freeLoopbackAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a free port: %v", err)
	}
	defer listener.Close()
	return "127.0.0.1:" + strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}

func TestAuthorizationCodeWithPKCE(t *testing.T) {
	var authorizeQuery url.Values
	server := newTokenServer(t, func(writer http.ResponseWriter, form url.Values) {
		if form.Get("code") != "the-code" || challenge(form.Get("code_verifier")) != authorizeQuery.Get("code_challenge") {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": "bad verifier"})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"access_token": "code-token"})
	})
	callback := "http://" + freeLoopbackAddress(t) + "/callback"
	// The fake browser plays the provider: it checks the sign-in address
	// and redirects to the callback with a code.
	browser := func(address string) error {
		parsed, err := url.Parse(address)
		if err != nil {
			return err
		}
		authorizeQuery = parsed.Query()
		redirect := authorizeQuery.Get("redirect_uri") + "?code=the-code&state=" + url.QueryEscape(authorizeQuery.Get("state"))
		response, err := http.Get(redirect)
		if err != nil {
			return err
		}
		return response.Body.Close()
	}
	service, _ := newTestService(t, browser)
	configuration := domain.OAuth2Auth{
		GrantType: domain.GrantAuthorizationCode, AuthorizationURL: server.server.URL + "/authorize?prompt=login", AccessTokenURL: server.address(),
		CallbackURL: callback, ClientID: "client", Scope: "openid", UsePKCE: true, AutoFetch: true,
		AdditionalParameters: domain.OAuth2Parameters{Authorization: []domain.OAuth2Parameter{{Name: "audience", Value: "api"}}},
	}
	result, err := service.Obtain(context.Background(), testCollection, configuration, sender(), nil, false)
	if err != nil {
		t.Fatalf("obtaining: %v", err)
	}
	if result.Value != "code-token" {
		t.Fatalf("token = %q", result.Value)
	}
	if authorizeQuery.Get("response_type") != "code" || authorizeQuery.Get("client_id") != "client" || authorizeQuery.Get("scope") != "openid" ||
		authorizeQuery.Get("code_challenge_method") != "S256" || authorizeQuery.Get("prompt") != "login" || authorizeQuery.Get("audience") != "api" ||
		authorizeQuery.Get("state") == "" {
		t.Fatalf("authorize query = %v", authorizeQuery)
	}
	form := server.requests()[0].form
	if form.Get("grant_type") != "authorization_code" || form.Get("redirect_uri") != callback || form.Has("scope") {
		t.Fatalf("token form = %v", form)
	}

	// A callback that is not on this computer is pasted by the user.
	pasted := domain.OAuth2Auth{
		GrantType: domain.GrantAuthorizationCode, AuthorizationURL: server.server.URL + "/authorize", AccessTokenURL: server.address(),
		CallbackURL: "https://example.test/done", ClientID: "client", State: "fixed-state", TokenIdentifier: "pasted", AutoFetch: true,
	}
	opened := ""
	service.browser = func(address string) error { opened = address; return nil }
	ask := func(_ context.Context, _ string, _ string) (string, error) {
		return "https://example.test/done?code=the-code&state=fixed-state", nil
	}
	// Without PKCE no verifier is sent.
	server.answer = func(writer http.ResponseWriter, form url.Values) {
		if form.Has("code_verifier") {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "unexpected_verifier"})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"access_token": "pasted-token"})
	}
	result, err = service.Obtain(context.Background(), testCollection, pasted, sender(), ask, false)
	if err != nil || result.Value != "pasted-token" {
		t.Fatalf("pasted sign-in = %q, %v", result.Value, err)
	}
	if !strings.Contains(opened, "state=fixed-state") || strings.Contains(opened, "code_challenge") {
		t.Fatalf("opened address = %q", opened)
	}

	// Without an asker the manual sign-in cannot finish.
	pasted.TokenIdentifier = "no-asker"
	if _, err := service.Obtain(context.Background(), testCollection, pasted, sender(), nil, false); !failures.Is(err, failures.KindNotSupported) {
		t.Fatalf("no asker: error = %v", err)
	}
	// A cancelled prompt is reported as a cancelled sign-in.
	cancelled := func(_ context.Context, _ string, _ string) (string, error) {
		return "", failures.New(failures.KindCancelled, "cancelled")
	}
	if _, err := service.Obtain(context.Background(), testCollection, pasted, sender(), cancelled, false); !failures.Is(err, failures.KindOAuthCancelled) {
		t.Fatalf("cancelled: error = %v", err)
	}
}

func TestCachedTokenIsReused(t *testing.T) {
	server := newTokenServer(t, func(writer http.ResponseWriter, _ url.Values) {
		writeJSON(writer, http.StatusOK, map[string]any{"access_token": "cached-token", "expires_in": 3600})
	})
	service, _ := newTestService(t, nil)
	configuration := domain.OAuth2Auth{GrantType: domain.GrantClientCredentials, AccessTokenURL: server.address(), ClientID: "client", AutoFetch: true}

	// Parallel sends share one fetch.
	var group sync.WaitGroup
	const parallelSends = 5
	values := make([]string, parallelSends)
	for position := range parallelSends {
		group.Add(1)
		go func() {
			defer group.Done()
			result, err := service.Obtain(context.Background(), testCollection, configuration, sender(), nil, false)
			if err != nil {
				t.Errorf("obtaining: %v", err)
			}
			values[position] = result.Value
		}()
	}
	group.Wait()
	for _, value := range values {
		if value != "cached-token" {
			t.Fatalf("values = %v", values)
		}
	}
	if count := len(server.requests()); count != 1 {
		t.Fatalf("token requests = %d, want 1", count)
	}
	result, err := service.Obtain(context.Background(), testCollection, configuration, sender(), nil, false)
	if err != nil || result.Value != "cached-token" || len(result.Exchanges) != 0 {
		t.Fatalf("cached obtain = %+v, %v", result, err)
	}
	if service.CopyToken(testCollection, "credentials") != "cached-token" {
		t.Fatalf("CopyToken does not return the cached token")
	}

	// Without auto fetch and without a token, nothing is sent.
	manual := configuration
	manual.AutoFetch = false
	manual.TokenIdentifier = "manual"
	result, err = service.Obtain(context.Background(), testCollection, manual, sender(), nil, false)
	if err != nil || result.Value != "" {
		t.Fatalf("manual obtain = %+v, %v", result, err)
	}

	// Clearing forgets the token.
	if err := service.Clear(testCollection, "credentials"); err != nil {
		t.Fatalf("clearing: %v", err)
	}
	if service.Info(testCollection, "credentials").Present {
		t.Fatalf("the token is still present after Clear")
	}
}

func TestRefreshWhenExpired(t *testing.T) {
	server := newTokenServer(t, func(writer http.ResponseWriter, form url.Values) {
		switch form.Get("grant_type") {
		case "refresh_token":
			writeJSON(writer, http.StatusOK, map[string]any{"access_token": "refreshed-token", "expires_in": 3600})
		default:
			writeJSON(writer, http.StatusOK, map[string]any{"access_token": "first-token", "refresh_token": "refresh-1", "expires_in": 60})
		}
	})
	service, _ := newTestService(t, nil)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	service.now = func() time.Time { return now }
	configuration := domain.OAuth2Auth{
		GrantType: domain.GrantClientCredentials, AccessTokenURL: server.address(), ClientID: "client", AutoFetch: true, AutoRefresh: true,
		AdditionalParameters: domain.OAuth2Parameters{Refresh: []domain.OAuth2Parameter{{Name: "resource", Value: "api", SendIn: "body"}}},
	}
	result, err := service.Obtain(context.Background(), testCollection, configuration, sender(), nil, false)
	if err != nil || result.Value != "first-token" {
		t.Fatalf("first obtain = %q, %v", result.Value, err)
	}

	// Inside the slack before expiry the token counts as expired.
	now = now.Add(55 * time.Second)
	if !service.Info(testCollection, "credentials").Expired {
		t.Fatalf("the token is not expired within the slack")
	}
	result, err = service.Obtain(context.Background(), testCollection, configuration, sender(), nil, false)
	if err != nil || result.Value != "refreshed-token" {
		t.Fatalf("refreshed obtain = %q, %v", result.Value, err)
	}
	if len(result.Exchanges) != 1 || result.Exchanges[0].Label != LabelRefresh {
		t.Fatalf("refresh exchanges = %+v", result.Exchanges)
	}
	refresh := server.requests()[1].form
	if refresh.Get("refresh_token") != "refresh-1" || refresh.Get("resource") != "api" {
		t.Fatalf("refresh form = %v", refresh)
	}
	// The old refresh token is kept when the answer has none.
	if value, found := service.Credential(testCollection, "$oauth2.credentials.refresh_token"); !found || value != "refresh-1" {
		t.Fatalf("refresh token after refresh = %q, %v", value, found)
	}

	// With fetching and refreshing off, an expired token is still sent.
	now = now.Add(2 * time.Hour)
	configuration.AutoFetch = false
	configuration.AutoRefresh = false
	result, err = service.Obtain(context.Background(), testCollection, configuration, sender(), nil, false)
	if err != nil || result.Value != "refreshed-token" || len(server.requests()) != 2 {
		t.Fatalf("expired obtain without fetching = %q, %v, %d requests", result.Value, err, len(server.requests()))
	}
}

func TestTokenErrorIsReported(t *testing.T) {
	server := newTokenServer(t, func(writer http.ResponseWriter, form url.Values) {
		switch form.Get("client_id") {
		case "plain":
			writer.WriteHeader(http.StatusInternalServerError)
			_, _ = writer.Write([]byte("server exploded"))
		case "form":
			writer.Header().Set("Content-Type", "application/x-www-form-urlencoded")
			_, _ = writer.Write([]byte("access_token=form-token&token_type=bearer"))
		case "empty":
			writeJSON(writer, http.StatusOK, map[string]any{"token_type": "Bearer"})
		default:
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_client", "error_description": "Unknown client"})
		}
	})
	service, _ := newTestService(t, nil)
	obtain := func(clientID string) (Result, error) {
		configuration := domain.OAuth2Auth{GrantType: domain.GrantClientCredentials, AccessTokenURL: server.address(), ClientID: clientID, TokenIdentifier: clientID, AutoFetch: true}
		return service.Obtain(context.Background(), testCollection, configuration, sender(), nil, false)
	}

	result, err := obtain("unknown")
	if !failures.Is(err, failures.KindAuthFailed) || failures.MessageOf(err) != "The token request returned 400: invalid_client: Unknown client" {
		t.Fatalf("OAuth error = %v", err)
	}
	if len(result.Exchanges) != 1 {
		t.Fatalf("the failed exchange is not reported: %+v", result.Exchanges)
	}
	if service.Info(testCollection, "unknown").Present {
		t.Fatalf("a failed fetch stored a token")
	}
	if _, err := obtain("plain"); !failures.Is(err, failures.KindAuthFailed) || !strings.Contains(failures.MessageOf(err), "500: server exploded") {
		t.Fatalf("plain error = %v", err)
	}
	if _, err := obtain("empty"); !failures.Is(err, failures.KindAuthFailed) || !strings.Contains(failures.MessageOf(err), "no access_token") {
		t.Fatalf("missing token error = %v", err)
	}
	if result, err := obtain("form"); err != nil || result.Value != "form-token" {
		t.Fatalf("form answer = %q, %v", result.Value, err)
	}

	missingURL := domain.OAuth2Auth{GrantType: domain.GrantClientCredentials, AutoFetch: true}
	if _, err := service.Obtain(context.Background(), testCollection, missingURL, sender(), nil, false); !failures.Is(err, failures.KindAuthFailed) {
		t.Fatalf("missing URL error = %v", err)
	}
	unknownGrant := domain.OAuth2Auth{GrantType: "implicit", AccessTokenURL: server.address(), AutoFetch: true}
	if _, err := service.Obtain(context.Background(), testCollection, unknownGrant, sender(), nil, false); !failures.Is(err, failures.KindNotSupported) {
		t.Fatalf("unknown grant error = %v", err)
	}
}

func TestCredentialReference(t *testing.T) {
	service, _ := newTestService(t, nil)
	expires := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)
	token := Token{
		AccessToken: "access-value", RefreshToken: "refresh-value", IDToken: "id-value", TokenType: "Bearer",
		ExpiresAt: expires, ObtainedAt: expires.Add(-time.Hour), Raw: map[string]any{"custom_field": "custom-value", "number": 42.0},
	}
	if err := service.store(testCollection, "my.token", token); err != nil {
		t.Fatalf("storing: %v", err)
	}
	cases := []struct {
		reference string
		value     string
		found     bool
	}{
		{"$oauth2.my.token.access_token", "access-value", true},
		{"$oauth2.my.token.refresh_token", "refresh-value", true},
		{"$oauth2.my.token.id_token", "id-value", true},
		{"$oauth2.my.token.token_type", "Bearer", true},
		{"$oauth2.my.token.expires_at", expires.Format(time.RFC3339), true},
		{"$oauth2.my.token.custom_field", "custom-value", true},
		{"$oauth2.my.token.number", "42", true},
		{"$oauth2.my.token.missing", "", false},
		{"$oauth2.other.access_token", "", false},
		{"$oauth2.access_token", "", false},
	}
	for _, testCase := range cases {
		value, found := service.Credential(testCollection, testCase.reference)
		if value != testCase.value || found != testCase.found {
			t.Errorf("%s = %q, %v; want %q, %v", testCase.reference, value, found, testCase.value, testCase.found)
		}
	}
	if _, found := service.Credential("other-collection", "$oauth2.my.token.access_token"); found {
		t.Fatalf("a token leaked across collections")
	}
	service.ResetToken(testCollection, "my.token")
	if _, found := service.Credential(testCollection, "$oauth2.my.token.access_token"); found {
		t.Fatalf("ResetToken kept the token")
	}
}

func TestReadCallbackChecksState(t *testing.T) {
	cases := []struct {
		name    string
		address string
		state   string
		code    string
		problem string
	}{
		{"query", "http://127.0.0.1/callback?code=abc&state=s1", "s1", "abc", ""},
		{"fragment", "https://example.test/done#code=frag&state=s1", "s1", "frag", ""},
		{"no state returned", "http://127.0.0.1/callback?code=abc", "s1", "abc", ""},
		{"mismatch", "http://127.0.0.1/callback?code=abc&state=other", "s1", "", "state mismatch"},
		{"provider error", "http://127.0.0.1/callback?error=access_denied&error_description=User+said+no", "s1", "", "access_denied: User said no"},
		{"no code", "http://127.0.0.1/callback?state=s1", "s1", "", "no code"},
		{"unreadable", "%zz", "s1", "", "could not be read"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			code, err := readCallback(testCase.address, testCase.state)
			if testCase.problem == "" {
				if err != nil || code != testCase.code {
					t.Fatalf("code = %q, %v; want %q", code, err, testCase.code)
				}
				return
			}
			if !failures.Is(err, failures.KindAuthFailed) || !strings.Contains(failures.MessageOf(err), testCase.problem) {
				t.Fatalf("error = %v; want %q", err, testCase.problem)
			}
		})
	}
}
