package runner

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/failures"
)

const (
	testCollection = "collection-one"
	runTimeout     = 30 * time.Second
)

// fakeSettings is an in-memory settings table.
type fakeSettings struct {
	mutex  sync.Mutex
	values map[string]string
}

func (settings *fakeSettings) Get(key string) (string, bool, error) {
	settings.mutex.Lock()
	defer settings.mutex.Unlock()
	value, found := settings.values[key]
	return value, found, nil
}

func (settings *fakeSettings) Set(key string, value string) error {
	settings.mutex.Lock()
	defer settings.mutex.Unlock()
	settings.values[key] = value
	return nil
}

// fakePublisher keeps the events and hands finished runs to the test.
type fakePublisher struct {
	mutex    sync.Mutex
	progress []domain.RunnerProgressEvent
	finished chan domain.Run
}

func (publisher *fakePublisher) Publish(name string, payload any) {
	switch name {
	case domain.EventRunnerProgress:
		publisher.mutex.Lock()
		publisher.progress = append(publisher.progress, payload.(domain.RunnerProgressEvent))
		publisher.mutex.Unlock()
	case domain.EventRunnerFinished:
		publisher.finished <- payload.(domain.RunnerFinishedEvent).Run
	}
}

// fakeCollections serves a fixed list of requests.
type fakeCollections struct {
	items    []domain.Item
	requests map[string]domain.Request
	scopes   []string
}

func (collections *fakeCollections) RequestsIn(identifier string, scope string, includeSubfolders bool) ([]domain.Item, error) {
	if identifier != testCollection {
		return nil, failures.New(failures.KindNotFound, "This collection is not open.")
	}
	collections.scopes = append(collections.scopes, scope+" subfolders="+strconv.FormatBool(includeSubfolders))
	return append([]domain.Item{}, collections.items...), nil
}

func (collections *fakeCollections) ReadRequest(identifier string, relativePath string) (domain.Request, error) {
	request, found := collections.requests[relativePath]
	if !found {
		return domain.Request{}, failures.New(failures.KindFileNotFound, relativePath+" is gone.")
	}
	return request, nil
}

func (collections *fakeCollections) Name(identifier string) string { return "Shop" }

func (collections *fakeCollections) EnvironmentInUse() domain.EnvironmentReference {
	return domain.EnvironmentReference{CollectionIdentifier: "elsewhere", Name: "staging"}
}

// fakeNotifier records notifications.
type fakeNotifier struct {
	mutex   sync.Mutex
	focused bool
	shown   []string
}

func (notifier *fakeNotifier) Notify(kind string, title string, body string, target string) {
	notifier.mutex.Lock()
	defer notifier.mutex.Unlock()
	notifier.shown = append(notifier.shown, kind+"|"+title+"|"+body)
}

func (notifier *fakeNotifier) WindowFocused() bool { return notifier.focused }

// behavior decides the outcome of one send of a request.
type behavior func(execution Execution) Outcome

// fakeExecutor plays behaviors by relative path and records the sends.
type fakeExecutor struct {
	mutex      sync.Mutex
	behaviors  map[string]behavior
	executions []Execution
}

func (executor *fakeExecutor) execute(ctx context.Context, execution Execution) Outcome {
	executor.mutex.Lock()
	executor.executions = append(executor.executions, execution)
	play := executor.behaviors[execution.RelativePath]
	executor.mutex.Unlock()
	if play == nil {
		return passing(1)(execution)
	}
	return play(execution)
}

func (executor *fakeExecutor) paths() []string {
	executor.mutex.Lock()
	defer executor.mutex.Unlock()
	paths := []string{}
	for _, execution := range executor.executions {
		paths = append(paths, execution.RelativePath)
	}
	return paths
}

// passing answers 200 with a number of passed tests.
func passing(tests int) behavior {
	return func(execution Execution) Outcome {
		result := domain.SendResult{Identifier: domain.NewIdentifier(), Response: &domain.Response{Status: 200, StatusText: "OK", DurationMs: 12}}
		for index := 0; index < tests; index++ {
			result.Tests = append(result.Tests, domain.TestResult{Kind: "test", Name: "test " + strconv.Itoa(index+1), Passed: true})
		}
		return Outcome{Result: result}
	}
}

// failing answers 500 with one passed and one failed test.
func failing(execution Execution) Outcome {
	return Outcome{Result: domain.SendResult{
		Identifier: domain.NewIdentifier(), Response: &domain.Response{Status: 500, StatusText: "Internal Server Error", DurationMs: 30},
		Tests: []domain.TestResult{
			{Kind: "test", Name: "has a body", Passed: true},
			{Kind: "assertion", Name: "res.status eq 200", Passed: false, Actual: "500", Message: "expected 500 to equal 200"},
		},
	}}
}

func unreachable(execution Execution) Outcome {
	return Outcome{Result: domain.SendResult{Failure: &domain.Failure{Kind: string(failures.KindConnectionRefused), Message: "Nothing is listening on localhost:1."}}}
}

func jumpTo(name *string) behavior {
	return func(execution Execution) Outcome {
		outcome := passing(0)(execution)
		outcome.NextRequestSet = true
		outcome.NextRequest = name
		return outcome
	}
}

// harness is a runner wired to fakes.
type harness struct {
	service     *Service
	database    *sql.DB
	collections *fakeCollections
	executor    *fakeExecutor
	publisher   *fakePublisher
	notifier    *fakeNotifier
	settings    *fakeSettings
	saved       string
}

func requestItem(path string, tags ...string) domain.Item {
	name := strings.TrimSuffix(filepath.Base(path), ".yml")
	return domain.Item{RelativePath: path, Kind: domain.ItemRequest, Name: name, Type: domain.RequestHTTP, Method: "GET", Tags: tags}
}

func newHarness(t *testing.T, items ...domain.Item) *harness {
	t.Helper()
	connection, err := database.OpenInMemory()
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { connection.Close() })
	requests := map[string]domain.Request{}
	for _, item := range items {
		requests[item.RelativePath] = domain.Request{RelativePath: item.RelativePath, Name: item.Name, Type: item.Type, Method: item.Method, Tags: item.Tags, Headers: []domain.KeyValue{}}
	}
	test := &harness{
		database:    connection,
		collections: &fakeCollections{items: items, requests: requests},
		executor:    &fakeExecutor{behaviors: map[string]behavior{}},
		publisher:   &fakePublisher{finished: make(chan domain.Run, 64)},
		notifier:    &fakeNotifier{focused: true},
		settings:    &fakeSettings{values: map[string]string{}},
	}
	test.service = NewService(Dependencies{
		Database: connection, Settings: test.settings, Publisher: test.publisher, Collections: test.collections,
		Execute: test.executor.execute, Notifier: test.notifier,
		ChooseSave: func(title string, name string) (string, error) { return test.saved, nil },
	})
	return test
}

// run starts a run and waits for it to finish; it returns the stored run
// and its results.
func (test *harness) run(t *testing.T, configuration domain.RunConfiguration) (domain.Run, []domain.RunResult) {
	t.Helper()
	if configuration.CollectionIdentifier == "" {
		configuration.CollectionIdentifier = testCollection
	}
	started, err := test.service.Start(configuration)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	finished := test.wait(t)
	if finished.Identifier != started.Identifier {
		t.Fatalf("finished run %s, want %s", finished.Identifier, started.Identifier)
	}
	stored, err := test.service.Run(started.Identifier)
	if err != nil {
		t.Fatalf("stored run: %v", err)
	}
	results, err := test.service.Results(started.Identifier)
	if err != nil {
		t.Fatalf("results: %v", err)
	}
	return stored, results
}

func (test *harness) wait(t *testing.T) domain.Run {
	t.Helper()
	var run domain.Run
	select {
	case run = <-test.publisher.finished:
	case <-time.After(runTimeout):
		t.Fatal("the run did not finish")
	}
	// The run leaves the running list last, after its notification.
	deadline := time.Now().Add(runTimeout)
	for len(test.service.Running()) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("the run did not leave the running list")
		}
		time.Sleep(time.Millisecond)
	}
	return run
}

func resultSummary(results []domain.RunResult) []string {
	summary := []string{}
	for _, result := range results {
		summary = append(summary, strconv.Itoa(result.Iteration)+":"+result.RelativePath+":"+result.Outcome)
	}
	return summary
}

func sameStrings(t *testing.T, label string, got []string, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("%s\n got %q\nwant %q", label, got, want)
	}
}

func TestRunsInSidebarOrder(t *testing.T) {
	test := newHarness(t, requestItem("users/list.yml"), requestItem("users/create.yml"), requestItem("orders.yml"))
	test.notifier.focused = false
	run, results := test.run(t, domain.RunConfiguration{ScopePath: "users", IncludeSubfolders: true, UseActiveEnvironment: true, KeepBodies: true})

	sameStrings(t, "sends", test.executor.paths(), []string{"users/list.yml", "users/create.yml", "orders.yml"})
	sameStrings(t, "scopes", test.collections.scopes, []string{"users subfolders=true"})
	sameStrings(t, "results", resultSummary(results), []string{"0:users/list.yml:passed", "0:users/create.yml:passed", "0:orders.yml:passed"})
	for position, result := range results {
		if result.Position != position || result.Status != 200 || result.StatusText != "OK" || result.DurationMs != 12 || result.TestsPassed != 1 || result.SendIdentifier == "" {
			t.Errorf("result %d: %+v", position, result)
		}
	}
	if run.State != domain.RunPassed || run.RequestsTotal != 3 || run.RequestsFailed != 0 || run.TestsPassed != 3 || run.FinishedAt == nil {
		t.Errorf("run %+v", run)
	}
	if run.CollectionName != "Shop" || run.ScopePath != "users" || run.EnvironmentName != "staging" || !run.Configuration.IncludeSubfolders {
		t.Errorf("run details %+v", run)
	}

	first := test.executor.executions[0]
	if first.Environment != (domain.EnvironmentReference{CollectionIdentifier: "elsewhere", Name: "staging"}) || first.RunIdentifier != run.Identifier || !first.KeepBody || first.TotalIterations != 1 {
		t.Errorf("execution %+v", first)
	}
	if first.Request.Name != "list" {
		t.Errorf("the request is read from the collection, got %+v", first.Request)
	}
	if len(test.publisher.progress) != 3 || test.publisher.progress[2].Result.RelativePath != "orders.yml" {
		t.Errorf("progress events %+v", test.publisher.progress)
	}
	sameStrings(t, "notifications", test.notifier.shown, []string{domain.NotificationRunFinished + "|Run finished: Shop|All tests passed"})

	runs, err := test.service.Runs(testCollection)
	if err != nil || len(runs) != 1 || runs[0].Identifier != run.Identifier {
		t.Errorf("past runs %+v %v", runs, err)
	}

	// Validation happens before anything runs.
	if _, err := test.service.Start(domain.RunConfiguration{}); failures.KindOf(err) != failures.KindInvalidInput {
		t.Errorf("a run needs a collection, got %v", err)
	}
	if _, err := test.service.Start(domain.RunConfiguration{CollectionIdentifier: testCollection, Iterations: maximumIterations + 1}); failures.KindOf(err) != failures.KindInvalidInput {
		t.Errorf("too many iterations should be refused, got %v", err)
	}
	if _, err := test.service.Start(domain.RunConfiguration{CollectionIdentifier: "closed"}); failures.KindOf(err) != failures.KindNotFound {
		t.Errorf("a closed collection should be refused, got %v", err)
	}
}

func TestIterationsWithCSVData(t *testing.T) {
	data, err := ReadDataFile(filepath.Join("testdata", "users.csv"))
	if err != nil {
		t.Fatalf("read CSV: %v", err)
	}
	sameStrings(t, "columns", data.Columns, []string{"user", "password", "role"})
	want := []map[string]any{
		{"user": "ron", "password": "secret, with comma", "role": "admin"},
		{"user": "ana", "password": "pw2", "role": ""},
		{"user": `bo "the" dev`, "password": "pw3", "role": "viewer"},
	}
	if !reflect.DeepEqual(data.Rows, want) {
		t.Errorf("rows\n got %v\nwant %v", data.Rows, want)
	}

	test := newHarness(t, requestItem("login.yml"), requestItem("profile.yml"))
	run, results := test.run(t, domain.RunConfiguration{Iterations: 7, DataFile: filepath.Join("testdata", "users.csv")})
	if run.Configuration.Iterations != 3 {
		t.Errorf("one iteration per row, got %d", run.Configuration.Iterations)
	}
	sameStrings(t, "results", resultSummary(results), []string{
		"0:login.yml:passed", "0:profile.yml:passed", "1:login.yml:passed", "1:profile.yml:passed", "2:login.yml:passed", "2:profile.yml:passed",
	})
	for index, execution := range test.executor.executions {
		iteration := index / 2
		if execution.IterationIndex != iteration || execution.TotalIterations != 3 || !reflect.DeepEqual(execution.IterationData, want[iteration]) {
			t.Errorf("execution %d: iteration %d of %d with %v", index, execution.IterationIndex, execution.TotalIterations, execution.IterationData)
		}
	}
	var row map[string]any
	if err := json.Unmarshal([]byte(results[2].DataRow), &row); err != nil || row["user"] != "ana" {
		t.Errorf("data row label %q", results[2].DataRow)
	}

	// Without a data file, iterations repeat the plan with no data.
	plain := newHarness(t, requestItem("a.yml"))
	_, results = plain.run(t, domain.RunConfiguration{Iterations: 2})
	sameStrings(t, "plain iterations", resultSummary(results), []string{"0:a.yml:passed", "1:a.yml:passed"})
	if plain.executor.executions[1].IterationData != nil || results[1].DataRow != "" || results[1].Position != 0 {
		t.Errorf("an iteration without data: %+v %+v", plain.executor.executions[1], results[1])
	}

	empty := filepath.Join(t.TempDir(), "empty.csv")
	os.WriteFile(empty, nil, 0o600)
	if _, err := ReadDataFile(empty); failures.KindOf(err) != failures.KindInvalidInput {
		t.Errorf("a CSV without a header should fail, got %v", err)
	}
	broken := filepath.Join(t.TempDir(), "broken.csv")
	os.WriteFile(broken, []byte("a,b\n\"open,1\n"), 0o600)
	if _, err := ReadDataFile(broken); failures.KindOf(err) != failures.KindInvalidInput {
		t.Errorf("a broken CSV should fail, got %v", err)
	}
}

func TestJSONDataFile(t *testing.T) {
	data, err := ReadDataFile(filepath.Join("testdata", "users.json"))
	if err != nil {
		t.Fatalf("read JSON: %v", err)
	}
	if len(data.Rows) != 3 || data.Rows[0]["age"] != float64(40) || data.Rows[1]["admin"] != true {
		t.Errorf("rows %v", data.Rows)
	}
	if !reflect.DeepEqual(data.Rows[2]["tags"], []any{"a", "b"}) {
		t.Errorf("nested values are kept, got %v", data.Rows[2]["tags"])
	}
	if len(data.Columns) != 4 || data.Columns[len(data.Columns)-1] != "tags" {
		t.Errorf("columns are every key, in first-seen row order: %v", data.Columns)
	}

	// A JSON array is recognised by its content too.
	folder := t.TempDir()
	disguised := filepath.Join(folder, "rows.txt")
	os.WriteFile(disguised, []byte("\n  [{\"id\": 1}]"), 0o600)
	if data, err := ReadDataFile(disguised); err != nil || len(data.Rows) != 1 {
		t.Errorf("array in a .txt file: %v %v", data.Rows, err)
	}
	object := filepath.Join(folder, "object.json")
	os.WriteFile(object, []byte(`{"id": 1}`), 0o600)
	if _, err := ReadDataFile(object); failures.KindOf(err) != failures.KindInvalidInput {
		t.Errorf("a JSON object is not a data file, got %v", err)
	}
	if _, err := ReadDataFile(filepath.Join(folder, "missing.json")); failures.KindOf(err) != failures.KindFileNotFound {
		t.Errorf("a missing data file, got %v", err)
	}

	many := filepath.Join(folder, "many.json")
	rows := []map[string]int{}
	for index := 0; index < 8; index++ {
		rows = append(rows, map[string]int{"index": index})
	}
	encoded, _ := json.Marshal(rows)
	os.WriteFile(many, encoded, 0o600)
	test := newHarness(t, requestItem("a.yml"))
	preview, err := test.service.PreviewDataFile(many)
	if err != nil || preview.Name != "many.json" || preview.Count != 8 || len(preview.Sample) != sampleRows {
		t.Errorf("preview %+v %v", preview, err)
	}

	_, results := test.run(t, domain.RunConfiguration{DataFile: filepath.Join("testdata", "users.json")})
	if len(results) != 3 || test.executor.executions[2].IterationData["user"] != "bo" {
		t.Errorf("one iteration per object: %v", resultSummary(results))
	}

	if _, err := test.service.Start(domain.RunConfiguration{CollectionIdentifier: testCollection, DataFile: object}); failures.KindOf(err) != failures.KindInvalidInput {
		t.Errorf("a run with a bad data file should not start, got %v", err)
	}
}

func TestTagsIncludeAndExclude(t *testing.T) {
	cases := []struct {
		name    string
		tags    []string
		include []string
		exclude []string
		want    bool
	}{
		{"no filters", []string{"smoke"}, nil, nil, true},
		{"untagged with no filters", nil, nil, nil, true},
		{"has every include tag", []string{"smoke", "users"}, []string{"smoke", "users"}, nil, true},
		{"misses an include tag", []string{"smoke"}, []string{"smoke", "users"}, nil, false},
		{"has an exclude tag", []string{"smoke", "slow"}, nil, []string{"slow"}, false},
		{"include and exclude", []string{"smoke"}, []string{"smoke"}, []string{"slow"}, true},
		{"case does not matter", []string{"Smoke"}, []string{"SMOKE"}, nil, true},
		{"exclude ignores case", []string{"Slow"}, nil, []string{"slow"}, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := matchesTags(testCase.tags, testCase.include, testCase.exclude); got != testCase.want {
				t.Errorf("matchesTags = %v, want %v", got, testCase.want)
			}
		})
	}

	test := newHarness(t, requestItem("a.yml", "smoke"), requestItem("b.yml", "smoke", "slow"), requestItem("c.yml"), requestItem("d.yml", "smoke", "users"))
	plan, err := test.service.Plan(domain.RunConfiguration{CollectionIdentifier: testCollection, IncludeTags: []string{"smoke"}, ExcludeTags: []string{"slow"}})
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{}
	for _, item := range plan {
		paths = append(paths, item.RelativePath)
	}
	sameStrings(t, "plan", paths, []string{"a.yml", "d.yml"})

	_, results := test.run(t, domain.RunConfiguration{IncludeTags: []string{"smoke"}, ExcludeTags: []string{"slow"}})
	sameStrings(t, "run", resultSummary(results), []string{"0:a.yml:passed", "0:d.yml:passed"})
}

func TestSetNextRequestJumpsAndStops(t *testing.T) {
	named := func(name string) *string { return &name }
	test := newHarness(t, requestItem("a.yml"), requestItem("b.yml"), requestItem("folder/c.yml"), requestItem("d.yml"))
	test.executor.behaviors["a.yml"] = jumpTo(named("c"))
	test.executor.behaviors["folder/c.yml"] = jumpTo(nil)
	run, results := test.run(t, domain.RunConfiguration{Iterations: 2})

	sameStrings(t, "sends", test.executor.paths(), []string{"a.yml", "folder/c.yml"})
	sameStrings(t, "results", resultSummary(results), []string{"0:a.yml:passed", "0:folder/c.yml:passed"})
	if !results[0].Redirected || results[1].Redirected || results[1].Position != 1 {
		t.Errorf("redirect flags %+v", results)
	}
	if run.State != domain.RunStopped {
		t.Errorf("setNextRequest(null) stops the run, state %s", run.State)
	}

	// A jump by relative path, a stop from bru.runner.stopExecution, and an
	// unknown target, which is reported and does not jump.
	test = newHarness(t, requestItem("a.yml"), requestItem("b.yml"), requestItem("folder/c.yml"), requestItem("d.yml"))
	test.executor.behaviors["a.yml"] = jumpTo(named("folder/c"))
	test.executor.behaviors["folder/c.yml"] = jumpTo(named("nowhere"))
	test.executor.behaviors["d.yml"] = func(execution Execution) Outcome {
		outcome := passing(0)(execution)
		outcome.Stop = true
		return outcome
	}
	run, results = test.run(t, domain.RunConfiguration{Iterations: 3})
	sameStrings(t, "sends", test.executor.paths(), []string{"a.yml", "folder/c.yml", "d.yml"})
	if !strings.Contains(results[1].ErrorMessage, "nowhere is not in this run") {
		t.Errorf("unknown target message %q", results[1].ErrorMessage)
	}
	if run.State != domain.RunStopped || len(results) != 3 {
		t.Errorf("stopExecution stops the run: %s %v", run.State, resultSummary(results))
	}

	// Jumping back is allowed; the request after the target runs next.
	test = newHarness(t, requestItem("a.yml"), requestItem("b.yml"), requestItem("c.yml"))
	calls := 0
	test.executor.behaviors["b.yml"] = func(execution Execution) Outcome {
		calls++
		if calls == 1 {
			return jumpTo(named("a"))(execution)
		}
		return passing(1)(execution)
	}
	run, results = test.run(t, domain.RunConfiguration{})
	sameStrings(t, "loop once", test.executor.paths(), []string{"a.yml", "b.yml", "a.yml", "b.yml", "c.yml"})
	if run.State != domain.RunPassed || len(results) != 5 || results[4].Position != 4 {
		t.Errorf("run %s results %v", run.State, resultSummary(results))
	}
}

func TestStopOnFirstFailure(t *testing.T) {
	test := newHarness(t, requestItem("a.yml"), requestItem("b.yml"), requestItem("c.yml"))
	test.executor.behaviors["b.yml"] = failing
	run, results := test.run(t, domain.RunConfiguration{StopOnFailure: true, Iterations: 2})
	sameStrings(t, "results", resultSummary(results), []string{"0:a.yml:passed", "0:b.yml:failed"})
	if run.State != domain.RunFailed || run.RequestsFailed != 1 || run.TestsFailed != 1 || run.TestsPassed != 2 {
		t.Errorf("run %+v", run)
	}
	failed := results[1]
	if failed.Status != 500 || failed.TestsPassed != 1 || failed.TestsFailed != 1 || len(failed.Failures) != 1 || failed.Failures[0].Actual != "500" {
		t.Errorf("failed result %+v", failed)
	}

	// Without the option the run goes on, and a network error counts too.
	test = newHarness(t, requestItem("a.yml"), requestItem("b.yml"), requestItem("c.yml"))
	test.executor.behaviors["a.yml"] = unreachable
	test.executor.behaviors["b.yml"] = failing
	run, results = test.run(t, domain.RunConfiguration{})
	sameStrings(t, "results", resultSummary(results), []string{"0:a.yml:error", "0:b.yml:failed", "0:c.yml:passed"})
	if results[0].ErrorMessage != "Nothing is listening on localhost:1." {
		t.Errorf("error message %q", results[0].ErrorMessage)
	}
	if run.State != domain.RunFailed || run.RequestsFailed != 2 || run.RequestsTotal != 3 {
		t.Errorf("run %+v", run)
	}
	if Headline(run) != "1 test failed" {
		t.Errorf("headline %q", Headline(run))
	}

	// A script error fails a request that got a response.
	test = newHarness(t, requestItem("a.yml"))
	test.executor.behaviors["a.yml"] = func(execution Execution) Outcome {
		outcome := passing(0)(execution)
		outcome.Result.ScriptErrors = []domain.ScriptError{{Phase: "after-response", Source: "request", Message: "TypeError: x is undefined"}}
		return outcome
	}
	run, results = test.run(t, domain.RunConfiguration{StopOnFailure: true})
	if results[0].Outcome != domain.OutcomeFailed || results[0].Failures[0].Kind != "script" || run.State != domain.RunFailed {
		t.Errorf("script error result %+v", results[0])
	}
}

func TestLoopGuard(t *testing.T) {
	self := "a"
	test := newHarness(t, requestItem("a.yml"), requestItem("b.yml"))
	test.executor.behaviors["a.yml"] = jumpTo(&self)
	run, results := test.run(t, domain.RunConfiguration{Iterations: 2})
	if len(test.executor.executions) != loopGuard || len(results) != loopGuard {
		t.Errorf("%d sends and %d results, want %d", len(test.executor.executions), len(results), loopGuard)
	}
	for _, path := range test.executor.paths() {
		if path != "a.yml" {
			t.Fatalf("only a.yml should run, got %s", path)
		}
	}
	if results[len(results)-1].Iteration != 0 {
		t.Errorf("the guard stops the run, not only the iteration")
	}
	if run.State != domain.RunStopped {
		t.Errorf("a run stopped by the guard should be marked stopped, got %s", run.State)
	}
}

func TestSkipsUnsupportedTypes(t *testing.T) {
	socket := requestItem("socket.yml")
	socket.Type = domain.RequestWebSocket
	remote := requestItem("remote.yml")
	remote.Type = domain.RequestGRPC
	broken := requestItem("broken.yml")
	broken.Broken = true
	query := requestItem("query.yml")
	query.Type = domain.RequestGraphQL
	test := newHarness(t, requestItem("stream.yml"), socket, remote, broken, query, requestItem("disabled-stream.yml"), requestItem("script-skip.yml"), requestItem("deleted.yml"))
	test.collections.requests["stream.yml"] = domain.Request{Name: "stream", Headers: []domain.KeyValue{{Name: "accept", Value: "text/event-stream"}}}
	test.collections.requests["disabled-stream.yml"] = domain.Request{Name: "disabled-stream", Headers: []domain.KeyValue{{Name: "Accept", Value: "text/event-stream", Disabled: true}}}
	delete(test.collections.requests, "deleted.yml")
	test.executor.behaviors["script-skip.yml"] = func(execution Execution) Outcome {
		return Outcome{Result: domain.SendResult{Skipped: true}}
	}

	plan, err := test.service.Plan(domain.RunConfiguration{CollectionIdentifier: testCollection})
	if err != nil {
		t.Fatal(err)
	}
	reasons := map[string]string{}
	for _, item := range plan {
		reasons[item.RelativePath] = item.SkipReason
	}
	if !strings.Contains(reasons["socket.yml"], "WebSocket") || !strings.Contains(reasons["remote.yml"], "gRPC") || !strings.Contains(reasons["broken.yml"], "could not be read") || reasons["query.yml"] != "" {
		t.Errorf("plan reasons %v", reasons)
	}

	run, results := test.run(t, domain.RunConfiguration{})
	sameStrings(t, "sends", test.executor.paths(), []string{"query.yml", "disabled-stream.yml", "script-skip.yml"})
	sameStrings(t, "results", resultSummary(results), []string{
		"0:stream.yml:skipped", "0:socket.yml:skipped", "0:remote.yml:skipped", "0:broken.yml:skipped",
		"0:query.yml:passed", "0:disabled-stream.yml:passed", "0:script-skip.yml:skipped", "0:deleted.yml:error",
	})
	if !strings.Contains(results[0].SkippedReason, "server-sent events") || results[6].SkippedReason != "Skipped by a script." {
		t.Errorf("skip reasons %q %q", results[0].SkippedReason, results[6].SkippedReason)
	}
	if results[1].SkippedReason != reasons["socket.yml"] || results[1].ErrorMessage != "" {
		t.Errorf("stored skip reason %+v", results[1])
	}
	if results[7].ErrorMessage != "deleted.yml is gone." {
		t.Errorf("unreadable request %q", results[7].ErrorMessage)
	}
	if run.RequestsTotal != 3 || run.State != domain.RunFailed {
		t.Errorf("skipped requests do not count as sent: total %d state %s", run.RequestsTotal, run.State)
	}
}

func TestSavedOrder(t *testing.T) {
	test := newHarness(t, requestItem("a.yml"), requestItem("b.yml"), requestItem("c.yml"))
	if order, err := test.service.Order(testCollection, "users"); err != nil || len(order) != 0 {
		t.Errorf("no saved order: %v %v", order, err)
	}
	saved := []domain.RunOrderItem{{RelativePath: "c.yml", Enabled: true}, {RelativePath: "gone.yml", Enabled: true}, {RelativePath: "a.yml", Enabled: false}}
	if err := test.service.SaveOrder(testCollection, "users", saved); err != nil {
		t.Fatal(err)
	}
	if order, _ := test.service.Order(testCollection, "users"); !reflect.DeepEqual(order, saved) {
		t.Errorf("stored order %v", order)
	}

	plan, err := test.service.Plan(domain.RunConfiguration{CollectionIdentifier: testCollection, ScopePath: "users"})
	if err != nil {
		t.Fatal(err)
	}
	entries := []string{}
	for _, item := range plan {
		entries = append(entries, item.RelativePath+"="+strconv.FormatBool(item.Enabled))
	}
	sameStrings(t, "plan", entries, []string{"c.yml=true", "a.yml=false", "b.yml=true"})

	_, results := test.run(t, domain.RunConfiguration{ScopePath: "users"})
	sameStrings(t, "run", resultSummary(results), []string{"0:c.yml:passed", "0:b.yml:passed"})

	// The order of a run's configuration wins over the saved one, and the
	// saved order belongs to its scope only.
	test.executor.executions = nil
	test.run(t, domain.RunConfiguration{ScopePath: "users", Order: []domain.RunOrderItem{{RelativePath: "b.yml", Enabled: true}}})
	sameStrings(t, "configured order", test.executor.paths(), []string{"b.yml", "a.yml", "c.yml"})
	test.executor.executions = nil
	test.run(t, domain.RunConfiguration{ScopePath: "orders"})
	sameStrings(t, "other scope", test.executor.paths(), []string{"a.yml", "b.yml", "c.yml"})

	// Saving again replaces the order; clearing it restores the sidebar order.
	if err := test.service.SaveOrder(testCollection, "users", []domain.RunOrderItem{{RelativePath: "b.yml", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	if order, _ := test.service.Order(testCollection, "users"); len(order) != 1 {
		t.Errorf("replaced order %v", order)
	}
	if err := test.service.ClearOrder(testCollection, "users"); err != nil {
		t.Fatal(err)
	}
	test.executor.executions = nil
	test.run(t, domain.RunConfiguration{ScopePath: "users"})
	sameStrings(t, "cleared", test.executor.paths(), []string{"a.yml", "b.yml", "c.yml"})
}

// junitDocument mirrors the JUnit report for reading it back.
type junitDocument struct {
	XMLName  xml.Name `xml:"testsuites"`
	Name     string   `xml:"name,attr"`
	Tests    int      `xml:"tests,attr"`
	Failures int      `xml:"failures,attr"`
	Errors   int      `xml:"errors,attr"`
	Suites   []struct {
		Name    string `xml:"name,attr"`
		Tests   int    `xml:"tests,attr"`
		Skipped int    `xml:"skipped,attr"`
		Cases   []struct {
			Name      string `xml:"name,attr"`
			ClassName string `xml:"classname,attr"`
			Failure   *struct {
				Message string `xml:"message,attr"`
				Text    string `xml:",chardata"`
			} `xml:"failure"`
			Error   *struct{} `xml:"error"`
			Skipped *struct{} `xml:"skipped"`
		} `xml:"testcase"`
	} `xml:"testsuite"`
}

func TestReportsJSONJUnitHTML(t *testing.T) {
	socket := requestItem("socket.yml")
	socket.Type = domain.RequestWebSocket
	tricky := requestItem("tricky.yml")
	tricky.Name = `<script>alert("x")</script> & "quotes"`
	test := newHarness(t, requestItem("passed.yml"), requestItem("failed.yml"), requestItem("down.yml"), socket, tricky)
	test.executor.behaviors["passed.yml"] = passing(2)
	test.executor.behaviors["failed.yml"] = failing
	test.executor.behaviors["down.yml"] = unreachable
	test.executor.behaviors["tricky.yml"] = passing(0)
	run, _ := test.run(t, domain.RunConfiguration{})

	// JSON: the full results.
	text, err := test.service.Report(run.Identifier, ReportJSON)
	if err != nil {
		t.Fatalf("JSON report: %v", err)
	}
	var report struct {
		Run     domain.Run         `json:"run"`
		Results []domain.RunResult `json:"results"`
	}
	if err := json.Unmarshal([]byte(text), &report); err != nil {
		t.Fatalf("the JSON report does not parse: %v", err)
	}
	if report.Run.Identifier != run.Identifier || len(report.Results) != 5 || report.Results[1].Failures[0].Message != "expected 500 to equal 200" {
		t.Errorf("JSON report %+v", report)
	}

	// JUnit: well formed, one suite per request.
	text, err = test.service.Report(run.Identifier, ReportJUnit)
	if err != nil {
		t.Fatalf("JUnit report: %v", err)
	}
	if !strings.HasPrefix(text, xml.Header) {
		t.Errorf("the JUnit report should start with the XML header")
	}
	decoder := xml.NewDecoder(strings.NewReader(text))
	for {
		if _, err := decoder.Token(); err != nil {
			if !errors.Is(err, io.EOF) {
				t.Fatalf("the JUnit report is not well formed: %v", err)
			}
			break
		}
	}
	var junit junitDocument
	if err := xml.Unmarshal([]byte(text), &junit); err != nil {
		t.Fatalf("the JUnit report does not read back: %v", err)
	}
	if junit.Name != "Shop" || len(junit.Suites) != 5 || junit.Tests != 7 || junit.Failures != 1 || junit.Errors != 1 {
		t.Errorf("JUnit totals: name %q suites %d tests %d failures %d errors %d", junit.Name, len(junit.Suites), junit.Tests, junit.Failures, junit.Errors)
	}
	if suite := junit.Suites[0]; suite.Name != "GET passed (iteration 1)" || len(suite.Cases) != 2 || suite.Cases[0].ClassName != "passed" {
		t.Errorf("passed suite %+v", suite)
	}
	failedCase := junit.Suites[1].Cases[1]
	if failedCase.Failure == nil || failedCase.Failure.Message != "expected 500 to equal 200" || !strings.Contains(failedCase.Failure.Text, "actual: 500") {
		t.Errorf("failed case %+v", failedCase)
	}
	if junit.Suites[2].Cases[0].Error == nil || junit.Suites[3].Cases[0].Skipped == nil || junit.Suites[3].Skipped != 1 {
		t.Errorf("error and skipped cases %+v %+v", junit.Suites[2], junit.Suites[3])
	}
	if name := junit.Suites[4].Cases[0].Name; name != "200 OK" || !strings.Contains(junit.Suites[4].Name, `<script>`) {
		t.Errorf("a request without tests gets one case named after its status, got %q in %q", name, junit.Suites[4].Name)
	}

	// HTML: one self-contained page, with names escaped.
	text, err = test.service.Report(run.Identifier, ReportHTML)
	if err != nil {
		t.Fatalf("HTML report: %v", err)
	}
	for _, expected := range []string{"<!doctype html>", "<h1>1 test failed</h1>", "Shop", "passed", "Nothing is listening on localhost:1.", "res.status eq 200: expected 500 to equal 200 · got 500", "Iteration 1", "&lt;script&gt;"} {
		if !strings.Contains(text, expected) {
			t.Errorf("the HTML report lacks %q", expected)
		}
	}
	if strings.Contains(text, `<script>alert`) || strings.Contains(text, "<link") || strings.Contains(text, "src=") {
		t.Errorf("the HTML report must escape names and load nothing from outside")
	}

	// Saving writes where the user chose.
	test.saved = filepath.Join(t.TempDir(), "report.xml")
	path, err := test.service.SaveReport(run.Identifier, ReportJUnit)
	if err != nil || path != test.saved {
		t.Fatalf("save report: %q %v", path, err)
	}
	if written, _ := os.ReadFile(path); !strings.HasPrefix(string(written), xml.Header) {
		t.Errorf("saved report %q", written)
	}
	test.saved = ""
	if path, err := test.service.SaveReport(run.Identifier, ReportHTML); path != "" || err != nil {
		t.Errorf("cancelling should save nothing, got %q %v", path, err)
	}
	if _, err := test.service.SaveReport(run.Identifier, "pdf"); failures.KindOf(err) != failures.KindInvalidInput {
		t.Errorf("unknown format, got %v", err)
	}
	if _, err := test.service.Report("missing", ReportJSON); failures.KindOf(err) != failures.KindNotFound {
		t.Errorf("unknown run, got %v", err)
	}
}

func TestKeepsLastRuns(t *testing.T) {
	test := newHarness(t, requestItem("a.yml"))
	if settings := test.service.Settings(); !settings.KeepBodies || settings.KeptRuns != defaultKeptRuns {
		t.Errorf("default settings %+v", settings)
	}
	if err := test.service.SaveSettings(Settings{KeepBodies: false, KeptRuns: 3}); err != nil {
		t.Fatal(err)
	}
	if settings := test.service.Settings(); settings.KeepBodies || settings.KeptRuns != 3 {
		t.Errorf("saved settings %+v", settings)
	}

	identifiers := []string{}
	for index := 0; index < 5; index++ {
		run, _ := test.run(t, domain.RunConfiguration{})
		identifiers = append(identifiers, run.Identifier)
		time.Sleep(2 * time.Millisecond)
	}
	runs, err := test.service.Runs(testCollection)
	if err != nil {
		t.Fatal(err)
	}
	kept := []string{}
	for _, run := range runs {
		kept = append(kept, run.Identifier)
	}
	sameStrings(t, "kept runs, newest first", kept, []string{identifiers[4], identifiers[3], identifiers[2]})

	if _, err := test.service.Run(identifiers[0]); failures.KindOf(err) != failures.KindNotFound {
		t.Errorf("a pruned run is gone, got %v", err)
	}
	var orphans int
	test.database.QueryRow(`SELECT COUNT(*) FROM runner_results WHERE run_identifier IN (?, ?)`, identifiers[0], identifiers[1]).Scan(&orphans)
	if orphans != 0 {
		t.Errorf("the results of pruned runs should go with them, %d left", orphans)
	}

	if err := test.service.DeleteRun(identifiers[4]); err != nil {
		t.Fatal(err)
	}
	if runs, _ := test.service.Runs(testCollection); len(runs) != 2 {
		t.Errorf("after delete, %d runs", len(runs))
	}
	if results, _ := test.service.Results(identifiers[4]); len(results) != 0 {
		t.Errorf("deleted run results %v", results)
	}

	// Settings are clamped.
	test.settings.Set(keptRunsKey, "0")
	if kept := test.service.Settings().KeptRuns; kept != 1 {
		t.Errorf("kept runs clamped to %d, want 1", kept)
	}
}

func TestStopCancelsTheRun(t *testing.T) {
	test := newHarness(t, requestItem("slow.yml"), requestItem("after.yml"))
	entered := make(chan struct{})
	test.executor.behaviors["slow.yml"] = func(execution Execution) Outcome {
		close(entered)
		time.Sleep(10 * time.Millisecond)
		return Outcome{Result: domain.SendResult{Failure: &domain.Failure{Kind: string(failures.KindCancelled), Message: "Cancelled."}}}
	}
	started, err := test.service.Start(domain.RunConfiguration{CollectionIdentifier: testCollection, Iterations: 3})
	if err != nil {
		t.Fatal(err)
	}
	<-entered
	if running := test.service.Running(); len(running) != 1 || running[0] != started.Identifier {
		t.Errorf("running %v", running)
	}
	test.service.Stop(started.Identifier)
	test.wait(t)
	run, _ := test.service.Run(started.Identifier)
	if run.State != domain.RunStopped {
		t.Errorf("state %s, want stopped", run.State)
	}
	sameStrings(t, "sends", test.executor.paths(), []string{"slow.yml"})
	if Headline(run) != "Stopped" {
		t.Errorf("headline %q", Headline(run))
	}

	// A run left running when the app quit is marked stopped at the next start.
	test.database.Exec(`UPDATE runner_runs SET state = ?, finished_at = NULL WHERE identifier = ?`, domain.RunRunning, started.Identifier)
	test.service.MarkInterrupted()
	run, _ = test.service.Run(started.Identifier)
	if run.State != domain.RunStopped || run.FinishedAt == nil {
		t.Errorf("interrupted run %+v", run)
	}
}
