package cookies

import (
	"net/http"
	"net/url"
	"sort"
	"testing"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/preferences"
)

type fixture struct {
	service *Service
	store   preferences.Memory
	events  *[]eventbus.Event
	now     time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	connection, err := database.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	bus := eventbus.New()
	events := &[]eventbus.Event{}
	bus.SubscribeAll(func(event eventbus.Event) { *events = append(*events, event) })
	store := preferences.Memory{}
	created := &fixture{service: NewService(connection, store, bus), store: store, events: events, now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	created.service.now = func() time.Time { return created.now }
	return created
}

func parse(t *testing.T, address string) *url.URL {
	t.Helper()
	target, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return target
}

func (fixture *fixture) receive(t *testing.T, address string, cookies ...*http.Cookie) {
	t.Helper()
	fixture.service.SetFromResponse(parse(t, address), cookies)
}

func (fixture *fixture) sent(t *testing.T, address string) []string {
	t.Helper()
	names := []string{}
	for _, cookie := range fixture.service.ForURL(address) {
		names = append(names, cookie.Name+"="+cookie.Value)
	}
	return names
}

func sameNames(left []string, right ...string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func sortedNames(names []string) []string {
	copied := append([]string{}, names...)
	sort.Strings(copied)
	return copied
}

func TestStoresAndSendsMatchingCookies(t *testing.T) {
	fixture := newFixture(t)
	jar := fixture.service.Jar()
	if jar == nil {
		t.Fatal("the default settings give a jar")
	}
	jar.SetCookies(parse(t, "https://api.example.com/v1/login"), []*http.Cookie{
		{Name: "session", Value: "abc", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode},
		{Name: "scoped", Value: "xyz", Path: "/v1"},
	})
	stored, err := fixture.service.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 2 {
		t.Fatalf("stored %+v", stored)
	}
	for _, cookie := range stored {
		if cookie.Domain != "api.example.com" || !cookie.HostOnly || !cookie.CreatedAt.Equal(fixture.now) {
			t.Fatalf("stored cookie %+v", cookie)
		}
		if cookie.Name == "session" && (!cookie.HTTPOnly || cookie.SameSite != "Lax") {
			t.Fatalf("attributes were lost: %+v", cookie)
		}
	}
	sent := jar.Cookies(parse(t, "https://api.example.com/v1/users"))
	if len(sent) != 2 || sent[0].Name != "scoped" || sent[1].Name != "session" {
		t.Fatalf("expected the longest path first, got %+v", sent)
	}
	if other := jar.Cookies(parse(t, "https://other.example.org/")); len(other) != 0 {
		t.Fatalf("cookies leaked to another host: %+v", other)
	}
	if count := fixture.service.CountFor("https://api.example.com/v1/users"); count != 2 {
		t.Fatalf("CountFor gives %d", count)
	}
	if count := fixture.service.CountFor("not a url"); count != 0 {
		t.Fatalf("CountFor of a bad address gives %d", count)
	}
	last := (*fixture.events)[len(*fixture.events)-1]
	if last.Name != domain.EventCookiesChanged || !sameNames(last.Payload.(domain.CookiesChangedEvent).Domains, "api.example.com") {
		t.Fatalf("last event is %+v", last)
	}

	// The same cookie again replaces the value instead of adding a row.
	fixture.receive(t, "https://api.example.com/", &http.Cookie{Name: "session", Value: "def", Path: "/"})
	if names := sortedNames(fixture.sent(t, "https://api.example.com/v1/x")); !sameNames(names, "scoped=xyz", "session=def") {
		t.Fatalf("after the update %v", names)
	}
}

func TestHostOnlyAndDomainCookies(t *testing.T) {
	fixture := newFixture(t)
	fixture.receive(t, "https://example.com/",
		&http.Cookie{Name: "hostOnly", Value: "1"},
		&http.Cookie{Name: "wide", Value: "2", Domain: ".Example.com"},
	)
	if names := sortedNames(fixture.sent(t, "https://example.com/")); !sameNames(names, "hostOnly=1", "wide=2") {
		t.Fatalf("the host itself got %v", names)
	}
	if names := fixture.sent(t, "https://api.example.com/"); !sameNames(names, "wide=2") {
		t.Fatalf("a subdomain got %v", names)
	}
	if names := fixture.sent(t, "https://badexample.com/"); len(names) != 0 {
		t.Fatalf("a lookalike host got %v", names)
	}

	// A host may not set a cookie for a sibling or an unrelated domain.
	fixture.receive(t, "https://api.example.com/",
		&http.Cookie{Name: "sibling", Value: "3", Domain: "www.example.com"},
		&http.Cookie{Name: "foreign", Value: "4", Domain: "example.org"},
		&http.Cookie{Name: "parent", Value: "5", Domain: "example.com"},
	)
	if names := sortedNames(fixture.sent(t, "https://www.example.com/")); !sameNames(names, "parent=5", "wide=2") {
		t.Fatalf("www got %v", names)
	}
	if names := fixture.sent(t, "https://example.org/"); len(names) != 0 {
		t.Fatalf("example.org got %v", names)
	}

	// An IP address only matches itself.
	fixture.receive(t, "http://192.168.1.10/", &http.Cookie{Name: "address", Value: "6"})
	if names := fixture.sent(t, "http://192.168.1.10/"); !sameNames(names, "address=6") {
		t.Fatalf("the address got %v", names)
	}
}

func TestPublicSuffixIsRefused(t *testing.T) {
	fixture := newFixture(t)
	fixture.receive(t, "https://www.example.com/", &http.Cookie{Name: "tracker", Value: "1", Domain: "com"})
	fixture.receive(t, "https://shop.example.co.uk/", &http.Cookie{Name: "tracker", Value: "2", Domain: ".co.uk"})
	all, err := fixture.service.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 0 {
		t.Fatalf("public suffix cookies were stored: %+v", all)
	}
	if names := fixture.sent(t, "https://other.com/"); len(names) != 0 {
		t.Fatalf("other.com got %v", names)
	}
	// The registrable domain itself is fine.
	fixture.receive(t, "https://shop.example.co.uk/", &http.Cookie{Name: "cart", Value: "3", Domain: "example.co.uk"})
	if names := fixture.sent(t, "https://example.co.uk/"); !sameNames(names, "cart=3") {
		t.Fatalf("example.co.uk got %v", names)
	}
}

func TestPathMatching(t *testing.T) {
	cases := []struct {
		requestPath string
		cookiePath  string
		matches     bool
	}{
		{"/", "/", true},
		{"/docs", "/docs", true},
		{"/docs/page", "/docs", true},
		{"/docs/page", "/docs/", true},
		{"/docsearch", "/docs", false},
		{"/doc", "/docs", false},
		{"/", "/docs", false},
	}
	for _, testCase := range cases {
		if pathMatches(testCase.requestPath, testCase.cookiePath) != testCase.matches {
			t.Errorf("pathMatches(%q, %q) should be %v", testCase.requestPath, testCase.cookiePath, testCase.matches)
		}
	}
	defaults := map[string]string{"": "/", "relative": "/", "/": "/", "/login": "/", "/account/login": "/account", "/a/b/c": "/a/b"}
	for requestPath, expected := range defaults {
		if got := defaultPath(requestPath); got != expected {
			t.Errorf("defaultPath(%q) is %q, expected %q", requestPath, got, expected)
		}
	}

	fixture := newFixture(t)
	fixture.receive(t, "https://example.com/account/login",
		&http.Cookie{Name: "defaulted", Value: "1"},
		&http.Cookie{Name: "relative", Value: "2", Path: "nope"},
		&http.Cookie{Name: "docs", Value: "3", Path: "/docs"},
	)
	if names := sortedNames(fixture.sent(t, "https://example.com/account/settings")); !sameNames(names, "defaulted=1", "relative=2") {
		t.Fatalf("/account got %v", names)
	}
	if names := fixture.sent(t, "https://example.com/docsearch"); len(names) != 0 {
		t.Fatalf("/docsearch got %v", names)
	}
	if names := fixture.sent(t, "https://example.com/docs/intro"); !sameNames(names, "docs=3") {
		t.Fatalf("/docs/intro got %v", names)
	}
	if names := fixture.sent(t, "https://example.com"); len(names) != 0 {
		t.Fatalf("an empty path is the root and got %v", names)
	}
}

func TestSecureOnlyOverHTTPS(t *testing.T) {
	fixture := newFixture(t)
	fixture.receive(t, "https://example.com/", &http.Cookie{Name: "secure", Value: "1", Secure: true}, &http.Cookie{Name: "plain", Value: "2"})
	if names := fixture.sent(t, "http://example.com/"); !sameNames(names, "plain=2") {
		t.Fatalf("plain HTTP got %v", names)
	}
	if names := sortedNames(fixture.sent(t, "https://example.com/")); !sameNames(names, "plain=2", "secure=1") {
		t.Fatalf("HTTPS got %v", names)
	}
	if names := sortedNames(fixture.sent(t, "wss://example.com/")); !sameNames(names, "plain=2", "secure=1") {
		t.Fatalf("WSS got %v", names)
	}
	// localhost counts as a secure context.
	fixture.receive(t, "http://localhost:8080/", &http.Cookie{Name: "local", Value: "3", Secure: true})
	if names := fixture.sent(t, "http://localhost:8080/"); !sameNames(names, "local=3") {
		t.Fatalf("localhost got %v", names)
	}
}

func TestExpiryAndMaxAge(t *testing.T) {
	fixture := newFixture(t)
	fixture.receive(t, "https://example.com/",
		&http.Cookie{Name: "maxAge", Value: "1", MaxAge: 60},
		&http.Cookie{Name: "expires", Value: "2", Expires: fixture.now.Add(2 * time.Hour)},
		&http.Cookie{Name: "session", Value: "3"},
		&http.Cookie{Name: "past", Value: "4", Expires: fixture.now.Add(-time.Hour)},
	)
	all, _ := fixture.service.All()
	expiries := map[string]*time.Time{}
	for _, cookie := range all {
		expiries[cookie.Name] = cookie.ExpiresAt
	}
	if len(all) != 3 {
		t.Fatalf("stored %+v", all)
	}
	if expiries["maxAge"] == nil || !expiries["maxAge"].Equal(fixture.now.Add(time.Minute)) {
		t.Fatalf("Max-Age gives %v", expiries["maxAge"])
	}
	if expiries["expires"] == nil || !expiries["expires"].Equal(fixture.now.Add(2*time.Hour)) {
		t.Fatalf("Expires gives %v", expiries["expires"])
	}
	if expiries["session"] != nil {
		t.Fatal("a session cookie has no expiry")
	}

	// Max-Age wins over Expires.
	fixture.receive(t, "https://example.com/", &http.Cookie{Name: "both", Value: "5", MaxAge: 10, Expires: fixture.now.Add(-time.Hour)})
	if names := sortedNames(fixture.sent(t, "https://example.com/")); !sameNames(names, "both=5", "expires=2", "maxAge=1", "session=3") {
		t.Fatalf("sent %v", names)
	}

	// Time passes: the Max-Age cookie is no longer sent, and listing the
	// domains purges it.
	fixture.now = fixture.now.Add(90 * time.Second)
	if names := sortedNames(fixture.sent(t, "https://example.com/")); !sameNames(names, "expires=2", "session=3") {
		t.Fatalf("after 90 seconds %v", names)
	}
	domains, err := fixture.service.Domains()
	if err != nil {
		t.Fatal(err)
	}
	if len(domains) != 1 || domains[0].Count != 2 {
		t.Fatalf("domains are %+v", domains)
	}

	// A negative Max-Age or a past Expires deletes the cookie.
	fixture.receive(t, "https://example.com/", &http.Cookie{Name: "session", MaxAge: -1})
	fixture.receive(t, "https://example.com/", &http.Cookie{Name: "expires", Expires: fixture.now.Add(-time.Second)})
	if names := fixture.sent(t, "https://example.com/"); len(names) != 0 {
		t.Fatalf("deleted cookies are still sent: %v", names)
	}
}

func TestSettingsTurnStoreAndSendOff(t *testing.T) {
	fixture := newFixture(t)
	if settings := fixture.service.Settings(); settings != (Settings{Store: true, Send: true, ClearOnExit: false}) {
		t.Fatalf("defaults are %+v", settings)
	}
	fixture.receive(t, "https://example.com/", &http.Cookie{Name: "existing", Value: "1"})

	if err := fixture.service.SaveSettings(Settings{Store: false, Send: true}); err != nil {
		t.Fatal(err)
	}
	jar := fixture.service.Jar()
	jar.SetCookies(parse(t, "https://example.com/"), []*http.Cookie{{Name: "ignored", Value: "2"}})
	if sent := jar.Cookies(parse(t, "https://example.com/")); len(sent) != 1 || sent[0].Name != "existing" {
		t.Fatalf("with storing off the jar sent %+v", sent)
	}

	if err := fixture.service.SaveSettings(Settings{Store: true, Send: false}); err != nil {
		t.Fatal(err)
	}
	jar = fixture.service.Jar()
	if sent := jar.Cookies(parse(t, "https://example.com/")); len(sent) != 0 {
		t.Fatalf("with sending off the jar sent %+v", sent)
	}
	jar.SetCookies(parse(t, "https://example.com/"), []*http.Cookie{{Name: "stored", Value: "3"}})
	if all, _ := fixture.service.All(); len(all) != 2 {
		t.Fatalf("with sending off storing still works, got %+v", all)
	}

	if err := fixture.service.SaveSettings(Settings{Store: false, Send: false}); err != nil {
		t.Fatal(err)
	}
	if fixture.service.Jar() != nil {
		t.Fatal("with both off there is no jar")
	}

	settingsEvents := 0
	for _, event := range *fixture.events {
		if event.Name == domain.EventSettingsChanged && event.Payload.(domain.SettingsChangedEvent).Feature == "cookies" {
			settingsEvents++
		}
	}
	if settingsEvents != 3 {
		t.Fatalf("expected 3 settings events, got %d", settingsEvents)
	}

	// Clear on exit only clears when asked to.
	fixture.service.ClearOnExit()
	if all, _ := fixture.service.All(); len(all) != 2 {
		t.Fatal("the jar was cleared with the setting off")
	}
	if err := fixture.service.SaveSettings(Settings{Store: true, Send: true, ClearOnExit: true}); err != nil {
		t.Fatal(err)
	}
	fixture.service.ClearOnExit()
	if all, _ := fixture.service.All(); len(all) != 0 {
		t.Fatalf("the jar was not cleared: %+v", all)
	}
}

func TestManagerOperations(t *testing.T) {
	fixture := newFixture(t)
	if err := fixture.service.Save(domain.Cookie{Domain: " .Example.COM ", Name: "manual", Value: "1"}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.Save(domain.Cookie{Domain: "example.com", Path: "/api", Name: "other", Value: "2"}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.Save(domain.Cookie{Domain: "second.org", Name: "third", Value: "3"}); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []domain.Cookie{{Domain: "", Name: "x"}, {Domain: "example.com", Name: "  "}} {
		if err := fixture.service.Save(invalid); !failures.Is(err, failures.KindInvalidInput) {
			t.Fatalf("saving %+v gave %v", invalid, err)
		}
	}
	domains, err := fixture.service.Domains()
	if err != nil {
		t.Fatal(err)
	}
	if len(domains) != 2 || domains[0] != (DomainSummary{Domain: "example.com", Count: 2}) || domains[1] != (DomainSummary{Domain: "second.org", Count: 1}) {
		t.Fatalf("domains are %+v", domains)
	}
	cookies, err := fixture.service.ForDomain("example.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(cookies) != 2 || cookies[0].Path != "/" || cookies[0].Name != "manual" || cookies[1].Path != "/api" {
		t.Fatalf("example.com cookies are %+v", cookies)
	}
	// A cookie saved by hand without a host-only flag is a domain cookie.
	if names := fixture.sent(t, "https://www.example.com/"); !sameNames(names, "manual=1") {
		t.Fatalf("www got %v", names)
	}

	if err := fixture.service.Delete("example.com", "/api", "other"); err != nil {
		t.Fatal(err)
	}
	if cookies, _ := fixture.service.ForDomain("example.com"); len(cookies) != 1 {
		t.Fatalf("after Delete %+v", cookies)
	}
	if err := fixture.service.DeleteDomain("example.com"); err != nil {
		t.Fatal(err)
	}
	if cookies, _ := fixture.service.ForDomain("example.com"); len(cookies) != 0 {
		t.Fatalf("after DeleteDomain %+v", cookies)
	}
	if err := fixture.service.Clear(); err != nil {
		t.Fatal(err)
	}
	if all, _ := fixture.service.All(); len(all) != 0 {
		t.Fatalf("after Clear %+v", all)
	}
	last := (*fixture.events)[len(*fixture.events)-1]
	if last.Name != domain.EventCookiesChanged || last.Payload.(domain.CookiesChangedEvent).Domains == nil {
		t.Fatalf("Clear publishes an empty, non-nil domain list, got %+v", last)
	}
}
