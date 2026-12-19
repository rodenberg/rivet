package history

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/preferences"
)

type fixture struct {
	service   *Service
	store     preferences.Memory
	events    *[]eventbus.Event
	directory string
	now       time.Time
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
	directory := filepath.Join(t.TempDir(), "responses")
	created := &fixture{
		service:   NewService(connection, store, bus, directory),
		store:     store,
		events:    events,
		directory: directory,
		now:       time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
	}
	created.service.now = func() time.Time { return created.now }
	return created
}

func (fixture *fixture) addRun(t *testing.T, identifier string) {
	t.Helper()
	if _, err := fixture.service.database.Exec(`INSERT INTO runner_runs (identifier, collection_identifier, collection_name, scope_path, configuration, state, started_at)
		VALUES (?, 'collection', 'Collection', '', '{}', 'finished', ?)`, identifier, database.FormatTime(fixture.now)); err != nil {
		t.Fatal(err)
	}
}

// bodyFile writes a response body where the sender would.
func (fixture *fixture) bodyFile(t *testing.T, identifier string, content string) string {
	t.Helper()
	file, err := fixture.service.BodyFile(identifier, fixture.now)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func result(identifier string, sentAt time.Time, method string, address string, status int) domain.SendResult {
	return domain.SendResult{
		Identifier: identifier,
		SentAt:     sentAt,
		Request:    domain.ResolvedRequest{Name: identifier, Method: method, URL: address, Body: `{"a":1}`},
		Response:   &domain.Response{Status: status, StatusText: strconv.Itoa(status) + " text", DurationMs: 42, BodySize: 2, Headers: []domain.Header{{Name: "Content-Type", Value: "application/json"}}},
	}
}

func identifiersOf(entries []domain.HistoryEntry) []string {
	identifiers := []string{}
	for _, entry := range entries {
		identifiers = append(identifiers, entry.Identifier)
	}
	return identifiers
}

func sameList(left []string, right ...string) bool {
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

func fileExists(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

func TestAddAndRead(t *testing.T) {
	fixture := newFixture(t)
	sent := result("send-1", fixture.now, "POST", "https://api.example.com:8443/users", 201)
	sent.Response.BodyFile = fixture.bodyFile(t, "send-1", "{}")
	sent.Tests = []domain.TestResult{{Name: "created", Passed: true}, {Name: "has id", Passed: false}}
	sent.ScriptErrors = []domain.ScriptError{}
	sent.Unresolved = []string{"token"}
	sent.Failure = &domain.Failure{Kind: "script_error", Message: "boom"}
	record := Record{Result: sent, CollectionIdentifier: "collection", CollectionName: "Shop", RelativePath: "users/create.yml",
		RequestName: "Create user", EnvironmentName: "Local", RequestType: domain.RequestHTTP}
	if err := fixture.service.Add(record); err != nil {
		t.Fatal(err)
	}
	if len(*fixture.events) != 1 || (*fixture.events)[0].Name != domain.EventHistoryAdded ||
		(*fixture.events)[0].Payload.(domain.HistoryAddedEvent).Identifier != "send-1" {
		t.Fatalf("events are %+v", *fixture.events)
	}
	entries, err := fixture.service.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("list is %+v", entries)
	}
	summary := entries[0]
	expected := domain.HistoryEntry{Identifier: "send-1", SentAt: fixture.now, CollectionIdentifier: "collection", CollectionName: "Shop",
		RelativePath: "users/create.yml", RequestName: "Create user", EnvironmentName: "Local", RequestType: "http", Method: "POST",
		URL: "https://api.example.com:8443/users", Host: "api.example.com:8443", Status: 201, StatusText: "201 text", FailureKind: "script_error",
		DurationMs: 42, ResponseSize: 2, TestsPassed: 1, TestsFailed: 1}
	if !summary.SentAt.Equal(expected.SentAt) {
		t.Fatalf("sent at %v", summary.SentAt)
	}
	summary.SentAt = expected.SentAt
	if summary != expected {
		t.Fatalf("summary is %+v\nexpected %+v", summary, expected)
	}

	entry, err := fixture.service.Read("send-1")
	if err != nil {
		t.Fatal(err)
	}
	read := entry.Result
	if read.Request.URL != sent.Request.URL || read.Request.Body != sent.Request.Body {
		t.Fatalf("request is %+v", read.Request)
	}
	if read.Response == nil || read.Response.Status != 201 || len(read.Response.Headers) != 1 || read.Response.Headers[0].Value != "application/json" {
		t.Fatalf("response is %+v", read.Response)
	}
	if read.Response.BodyFile != sent.Response.BodyFile {
		t.Fatalf("the body file is %q", read.Response.BodyFile)
	}
	if len(read.Tests) != 2 || len(read.Unresolved) != 1 || read.Failure == nil || read.Failure.Message != "boom" {
		t.Fatalf("result is %+v", read)
	}
	if fixture.service.StoredBodyFile("send-1") != sent.Response.BodyFile {
		t.Fatal("StoredBodyFile does not give the kept file")
	}

	// A body file that went missing is not offered.
	if err := os.Remove(sent.Response.BodyFile); err != nil {
		t.Fatal(err)
	}
	entry, _ = fixture.service.Read("send-1")
	if entry.Result.Response.BodyFile != "" {
		t.Fatal("a missing body file is still offered")
	}

	// A send without a response keeps its failure.
	failed := domain.SendResult{Identifier: "send-2", SentAt: fixture.now.Add(time.Second), Request: domain.ResolvedRequest{Method: "GET", URL: "https://down.example.com/"},
		Failure: &domain.Failure{Kind: "dns_failed", Message: "no such host"}}
	if err := fixture.service.Add(Record{Result: failed, RequestType: domain.RequestHTTP}); err != nil {
		t.Fatal(err)
	}
	entry, err = fixture.service.Read("send-2")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Result.Response != nil || entry.Result.Failure == nil || entry.Result.Failure.Kind != "dns_failed" || entry.Summary.Status != 0 {
		t.Fatalf("failed send reads back as %+v", entry)
	}

	if _, err := fixture.service.Read("missing"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("reading a missing entry gives %v", err)
	}

	if err := fixture.service.Delete("send-1"); err != nil {
		t.Fatal(err)
	}
	if entries, _ := fixture.service.List(); !sameList(identifiersOf(entries), "send-2") {
		t.Fatalf("after Delete %v", identifiersOf(entries))
	}
}

func TestDisabledHistoryKeepsRunSends(t *testing.T) {
	fixture := newFixture(t)
	if err := fixture.service.SaveSettings(Settings{Enabled: false, RetentionDays: 30, MaximumEntries: 1000, KeepBodies: false, BodyLimitBytes: 0}); err != nil {
		t.Fatal(err)
	}
	*fixture.events = nil
	if err := fixture.service.Add(Record{Result: result("plain", fixture.now, "GET", "https://example.com/", 200), RequestType: domain.RequestHTTP}); err != nil {
		t.Fatal(err)
	}
	if fixture.service.StoredBodyFile("plain") != "" {
		t.Fatal("nothing is recorded")
	}
	var count int
	_ = fixture.service.database.QueryRow(`SELECT COUNT(*) FROM history`).Scan(&count)
	if count != 0 {
		t.Fatal("a send was recorded with the history off")
	}

	fixture.addRun(t, "run-1")
	runSend := result("from-run", fixture.now, "GET", "https://example.com/", 200)
	runSend.Response.BodyFile = fixture.bodyFile(t, "from-run", "{}")
	if err := fixture.service.Add(Record{Result: runSend, RequestType: domain.RequestHTTP, RunIdentifier: "run-1"}); err != nil {
		t.Fatal(err)
	}
	if len(*fixture.events) != 0 {
		t.Fatalf("run sends publish no history event, got %+v", *fixture.events)
	}
	// The run keeps its body even with bodies off, and stays out of the list.
	if fixture.service.StoredBodyFile("from-run") != runSend.Response.BodyFile {
		t.Fatal("the run send lost its body")
	}
	if entries, _ := fixture.service.List(); len(entries) != 0 {
		t.Fatalf("run sends are listed: %v", identifiersOf(entries))
	}
	if entry, err := fixture.service.Read("from-run"); err != nil || entry.Result.Response.BodyFile == "" {
		t.Fatalf("the run send reads back as %+v, %v", entry, err)
	}
	// Clearing and pruning the history leave run sends alone.
	if err := fixture.service.Clear(); err != nil {
		t.Fatal(err)
	}
	fixture.now = fixture.now.AddDate(1, 0, 0)
	if err := fixture.service.Prune(); err != nil {
		t.Fatal(err)
	}
	if fixture.service.StoredBodyFile("from-run") == "" || !fileExists(runSend.Response.BodyFile) {
		t.Fatal("the run send was removed")
	}
}

func TestSearch(t *testing.T) {
	fixture := newFixture(t)
	sends := []domain.SendResult{
		result("users", fixture.now, "GET", "https://api.example.com/users", 200),
		result("orders", fixture.now.Add(time.Second), "POST", "https://api.example.com/orders", 404),
		result("percent", fixture.now.Add(2*time.Second), "GET", "https://api.example.com/search?q=100%25_off", 500),
	}
	for _, send := range sends {
		if err := fixture.service.Add(Record{Result: send, RequestName: send.Identifier + " request", RequestType: domain.RequestHTTP}); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		query    string
		expected []string
	}{
		{"", []string{"percent", "orders", "users"}},
		{"   ", []string{"percent", "orders", "users"}},
		{"post", []string{"orders"}},
		{"404", []string{"orders"}},
		{"/users", []string{"users"}},
		{"orders request", []string{"orders"}},
		{"500 text", []string{"percent"}},
		{"%25_", []string{"percent"}},
		{"_", []string{"percent"}},
		{"%", []string{"percent"}},
		{"nothing", []string{}},
	}
	for _, testCase := range cases {
		entries, err := fixture.service.Search(testCase.query)
		if err != nil {
			t.Fatal(err)
		}
		if !sameList(identifiersOf(entries), testCase.expected...) {
			t.Errorf("search %q found %v, expected %v", testCase.query, identifiersOf(entries), testCase.expected)
		}
	}
}

func TestForRequest(t *testing.T) {
	fixture := newFixture(t)
	fixture.addRun(t, "run-1")
	records := []Record{
		{Result: result("first", fixture.now, "GET", "https://example.com/a", 200), CollectionIdentifier: "one", RelativePath: "a.yml"},
		{Result: result("second", fixture.now.Add(time.Minute), "GET", "https://example.com/a", 500), CollectionIdentifier: "one", RelativePath: "a.yml"},
		{Result: result("other path", fixture.now, "GET", "https://example.com/b", 200), CollectionIdentifier: "one", RelativePath: "b.yml"},
		{Result: result("other collection", fixture.now, "GET", "https://example.com/a", 200), CollectionIdentifier: "two", RelativePath: "a.yml"},
		{Result: result("in a run", fixture.now, "GET", "https://example.com/a", 200), CollectionIdentifier: "one", RelativePath: "a.yml", RunIdentifier: "run-1"},
	}
	for _, record := range records {
		record.RequestType = domain.RequestHTTP
		if err := fixture.service.Add(record); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := fixture.service.ForRequest("one", "a.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(identifiersOf(entries), "second", "first") {
		t.Fatalf("for the request %v", identifiersOf(entries))
	}

	// A renamed request keeps its history.
	fixture.service.RenamePath("one", "a.yml", "renamed.yml", "three")
	if entries, _ := fixture.service.ForRequest("one", "a.yml"); len(entries) != 0 {
		t.Fatalf("the old path still has %v", identifiersOf(entries))
	}
	if entries, _ := fixture.service.ForRequest("three", "renamed.yml"); !sameList(identifiersOf(entries), "second", "first") {
		t.Fatalf("the new path has %v", identifiersOf(entries))
	}
}

func TestPruneByAgeAndCount(t *testing.T) {
	fixture := newFixture(t)
	if settings := fixture.service.Settings(); settings != (Settings{Enabled: true, RetentionDays: 30, MaximumEntries: 1000, KeepBodies: true, BodyLimitBytes: defaultBodyLimit}) {
		t.Fatalf("defaults are %+v", settings)
	}
	ages := map[string]time.Duration{
		"ancient": -40 * 24 * time.Hour,
		"old":     -31 * 24 * time.Hour,
		"week":    -7 * 24 * time.Hour,
		"day":     -24 * time.Hour,
		"hour":    -time.Hour,
		"now":     0,
	}
	files := map[string]string{}
	for identifier, age := range ages {
		send := result(identifier, fixture.now.Add(age), "GET", "https://example.com/", 200)
		send.Response.BodyFile = fixture.bodyFile(t, identifier, "{}")
		files[identifier] = send.Response.BodyFile
		if err := fixture.service.Add(Record{Result: send, RequestType: domain.RequestHTTP}); err != nil {
			t.Fatal(err)
		}
	}
	if err := fixture.service.Prune(); err != nil {
		t.Fatal(err)
	}
	entries, _ := fixture.service.List()
	if !sameList(identifiersOf(entries), "now", "hour", "day", "week") {
		t.Fatalf("after pruning by age %v", identifiersOf(entries))
	}
	if fileExists(files["ancient"]) || fileExists(files["old"]) || !fileExists(files["week"]) {
		t.Fatal("the bodies of pruned entries were not removed")
	}

	// Saving the settings prunes at once, by count, then bodies.
	if err := fixture.service.SaveSettings(Settings{Enabled: true, RetentionDays: 30, MaximumEntries: 2, KeepBodies: true, BodyLimitBytes: defaultBodyLimit}); err != nil {
		t.Fatal(err)
	}
	entries, _ = fixture.service.List()
	if !sameList(identifiersOf(entries), "now", "hour") {
		t.Fatalf("after pruning by count %v", identifiersOf(entries))
	}
	if fileExists(files["week"]) || !fileExists(files["now"]) {
		t.Fatal("pruning by count did not remove the right bodies")
	}
	if err := fixture.service.SaveSettings(Settings{Enabled: true, RetentionDays: 30, MaximumEntries: 2, KeepBodies: false, BodyLimitBytes: defaultBodyLimit}); err != nil {
		t.Fatal(err)
	}
	if fixture.service.StoredBodyFile("now") != "" || fileExists(files["now"]) {
		t.Fatal("turning bodies off keeps a body")
	}
	if entries, _ := fixture.service.List(); len(entries) != 2 {
		t.Fatal("turning bodies off removed entries")
	}

	// DeleteOlderThan keeps the entry itself and the newer ones.
	if err := fixture.service.DeleteOlderThan("now"); err != nil {
		t.Fatal(err)
	}
	if entries, _ := fixture.service.List(); !sameList(identifiersOf(entries), "now") {
		t.Fatalf("after DeleteOlderThan %v", identifiersOf(entries))
	}
	if err := fixture.service.DeleteOlderThan("missing"); err != nil {
		t.Fatalf("DeleteOlderThan of a missing entry gives %v", err)
	}
	if err := fixture.service.Clear(); err != nil {
		t.Fatal(err)
	}
	if entries, _ := fixture.service.List(); len(entries) != 0 {
		t.Fatal("Clear left entries")
	}
}

func TestLargeBodiesAreNotKept(t *testing.T) {
	fixture := newFixture(t)
	if err := fixture.service.SaveSettings(Settings{Enabled: true, RetentionDays: 30, MaximumEntries: 1000, KeepBodies: true, BodyLimitBytes: 10}); err != nil {
		t.Fatal(err)
	}
	small := result("small", fixture.now, "GET", "https://example.com/", 200)
	small.Response.BodyFile = fixture.bodyFile(t, "small", "0123456789")
	small.Response.BodySize = 10
	large := result("large", fixture.now, "GET", "https://example.com/", 200)
	large.Response.BodyFile = fixture.bodyFile(t, "large", "0123456789a")
	large.Response.BodySize = 11
	for _, send := range []domain.SendResult{small, large} {
		if err := fixture.service.Add(Record{Result: send, RequestType: domain.RequestHTTP}); err != nil {
			t.Fatal(err)
		}
	}
	if fixture.service.StoredBodyFile("small") != small.Response.BodyFile {
		t.Fatal("a body at the limit is kept")
	}
	if fixture.service.StoredBodyFile("large") != "" {
		t.Fatal("a body over the limit was kept")
	}
	entry, err := fixture.service.Read("large")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Result.Response.BodyFile != "" || entry.Summary.ResponseSize != 11 {
		t.Fatalf("the large send reads back as %+v", entry.Result.Response)
	}

	// A limit of zero means no limit.
	if err := fixture.service.SaveSettings(Settings{Enabled: true, RetentionDays: 30, MaximumEntries: 1000, KeepBodies: true, BodyLimitBytes: 0}); err != nil {
		t.Fatal(err)
	}
	unlimited := result("unlimited", fixture.now, "GET", "https://example.com/", 200)
	unlimited.Response.BodyFile = fixture.bodyFile(t, "unlimited", "a large body")
	unlimited.Response.BodySize = 1 << 30
	if err := fixture.service.Add(Record{Result: unlimited, RequestType: domain.RequestHTTP}); err != nil {
		t.Fatal(err)
	}
	if fixture.service.StoredBodyFile("unlimited") == "" {
		t.Fatal("with no limit the body is kept")
	}
}

func TestOrphanBodiesAreRemoved(t *testing.T) {
	fixture := newFixture(t)
	// Pruning without a responses folder is fine.
	if err := fixture.service.Prune(); err != nil {
		t.Fatal(err)
	}
	kept := result("kept", fixture.now, "GET", "https://example.com/", 200)
	kept.Response.BodyFile = fixture.bodyFile(t, "kept", "{}")
	if err := fixture.service.Add(Record{Result: kept, RequestType: domain.RequestHTTP}); err != nil {
		t.Fatal(err)
	}
	oldOrphan := fixture.bodyFile(t, "old-orphan", "{}")
	recentOrphan := fixture.bodyFile(t, "recent-orphan", "{}")
	old := fixture.now.Add(-2 * orphanGrace)
	for _, file := range []string{kept.Response.BodyFile, oldOrphan} {
		if err := os.Chtimes(file, old, old); err != nil {
			t.Fatal(err)
		}
	}
	recent := fixture.now.Add(-orphanGrace / 2)
	if err := os.Chtimes(recentOrphan, recent, recent); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.Prune(); err != nil {
		t.Fatal(err)
	}
	if !fileExists(kept.Response.BodyFile) {
		t.Fatal("a body still referenced was removed")
	}
	if fileExists(oldOrphan) {
		t.Fatal("an old orphan body was kept")
	}
	if !fileExists(recentOrphan) {
		t.Fatal("a recent orphan body that a tab may show was removed")
	}
	if filepath.Dir(kept.Response.BodyFile) != filepath.Join(fixture.directory, "2026-06") {
		t.Fatalf("bodies are written to %s", filepath.Dir(kept.Response.BodyFile))
	}
}
