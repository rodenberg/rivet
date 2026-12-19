// Package runner runs a collection or folder: its requests in order, for
// any number of iterations, optionally one per row of a CSV or JSON data
// file, with tags, flow control from scripts and reports. A run belongs to
// the backend, not its tab: closing the tab does not stop it.
package runner

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/preferences"
)

// Limits.
const (
	// loopGuard stops an iteration after this many requests, so a
	// setNextRequest loop cannot run forever.
	loopGuard         = 10000
	defaultKeptRuns   = 20
	keptRunsKey       = "runner.kept_runs"
	keepBodiesKey     = "runner.keep_bodies"
	maximumKeptRuns   = 500
	maximumIterations = 100000
)

// Collections is what the runner needs of the collections feature.
type Collections interface {
	RequestsIn(identifier string, scope string, includeSubfolders bool) ([]domain.Item, error)
	ReadRequest(identifier string, relativePath string) (domain.Request, error)
	Name(identifier string) string
	EnvironmentInUse() domain.EnvironmentReference
}

// Outcome is what one execution of a request produced for the runner.
type Outcome struct {
	Result         domain.SendResult
	NextRequestSet bool
	NextRequest    *string
	Stop           bool
}

// Executor runs one request through the send pipeline.
type Executor func(ctx context.Context, request Execution) Outcome

// Execution is one request of a run.
type Execution struct {
	CollectionIdentifier string
	RelativePath         string
	Request              domain.Request
	Environment          domain.EnvironmentReference
	IterationData        map[string]any
	IterationIndex       int
	TotalIterations      int
	RunIdentifier        string
	KeepBody             bool
}

// Notifier shows a system notification when a run ends in the background.
type Notifier interface {
	Notify(kind string, title string, body string, target string)
	WindowFocused() bool
}

// Dependencies wire the service.
type Dependencies struct {
	Database    *sql.DB
	Settings    preferences.Store
	Publisher   eventbus.Publisher
	Collections Collections
	Execute     Executor
	Notifier    Notifier
	ChooseSave  func(title string, name string) (string, error)
	ChooseFile  func(title string) (string, error)
}

// Service is bound to the frontend as Runner.
type Service struct {
	dependencies Dependencies
	mutex        sync.Mutex
	running      map[string]context.CancelFunc
}

// NewService returns the runner.
func NewService(dependencies Dependencies) *Service {
	return &Service{dependencies: dependencies, running: map[string]context.CancelFunc{}}
}

// Settings are the runner preferences.
type Settings struct {
	KeepBodies bool `json:"keepBodies"`
	KeptRuns   int  `json:"keptRuns"`
}

// Settings returns the runner preferences.
func (service *Service) Settings() Settings {
	return Settings{
		KeepBodies: preferences.Bool(service.dependencies.Settings, keepBodiesKey, true),
		KeptRuns:   preferences.Int(service.dependencies.Settings, keptRunsKey, defaultKeptRuns, 1, maximumKeptRuns),
	}
}

// SaveSettings stores the runner preferences.
func (service *Service) SaveSettings(settings Settings) error {
	if err := preferences.SetBool(service.dependencies.Settings, keepBodiesKey, settings.KeepBodies); err != nil {
		return err
	}
	return preferences.SetInt(service.dependencies.Settings, keptRunsKey, settings.KeptRuns)
}

// PlanItem is a request of a run's plan.
type PlanItem struct {
	RelativePath string             `json:"relativePath"`
	Name         string             `json:"name"`
	Method       string             `json:"method"`
	Type         domain.RequestType `json:"type"`
	Tags         []string           `json:"tags"`
	Enabled      bool               `json:"enabled"`
	SkipReason   string             `json:"skipReason"`
}

// Plan lists the requests a run would send, in order: the saved order
// when there is one, else the sidebar order.
func (service *Service) Plan(configuration domain.RunConfiguration) ([]PlanItem, error) {
	items, err := service.dependencies.Collections.RequestsIn(configuration.CollectionIdentifier, configuration.ScopePath, configuration.IncludeSubfolders)
	if err != nil {
		return nil, err
	}
	order := configuration.Order
	if len(order) == 0 {
		order, _ = service.Order(configuration.CollectionIdentifier, configuration.ScopePath)
	}
	items = applyOrder(items, order)
	plan := []PlanItem{}
	for _, item := range items {
		entry := PlanItem{RelativePath: item.RelativePath, Name: item.Name, Method: item.Method, Type: item.Type, Tags: item.Tags, Enabled: true}
		for _, ordered := range order {
			if ordered.RelativePath == item.RelativePath {
				entry.Enabled = ordered.Enabled
			}
		}
		if !matchesTags(item.Tags, configuration.IncludeTags, configuration.ExcludeTags) {
			continue
		}
		switch {
		case item.Broken:
			entry.SkipReason = "The file could not be read."
		case item.Type == domain.RequestWebSocket:
			entry.SkipReason = "WebSocket requests are not run by the runner."
		case item.Type == domain.RequestGRPC:
			entry.SkipReason = "gRPC requests are not run by the runner."
		}
		plan = append(plan, entry)
	}
	return plan, nil
}

// applyOrder puts items in a saved order; items the order does not know
// keep their sidebar place at the end.
func applyOrder(items []domain.Item, order []domain.RunOrderItem) []domain.Item {
	if len(order) == 0 {
		return items
	}
	byPath := map[string]domain.Item{}
	for _, item := range items {
		byPath[item.RelativePath] = item
	}
	ordered := []domain.Item{}
	used := map[string]bool{}
	for _, entry := range order {
		if item, found := byPath[entry.RelativePath]; found && !used[entry.RelativePath] {
			ordered = append(ordered, item)
			used[entry.RelativePath] = true
		}
	}
	for _, item := range items {
		if !used[item.RelativePath] {
			ordered = append(ordered, item)
		}
	}
	return ordered
}

// matchesTags: a request must have all include tags and none of the exclude
// tags.
func matchesTags(tags []string, include []string, exclude []string) bool {
	has := map[string]bool{}
	for _, tag := range tags {
		has[strings.ToLower(tag)] = true
	}
	for _, tag := range include {
		if !has[strings.ToLower(tag)] {
			return false
		}
	}
	for _, tag := range exclude {
		if has[strings.ToLower(tag)] {
			return false
		}
	}
	return true
}

// Start begins a run in the background and returns its identifier.
func (service *Service) Start(configuration domain.RunConfiguration) (domain.Run, error) {
	if configuration.CollectionIdentifier == "" {
		return domain.Run{}, failures.New(failures.KindInvalidInput, "Choose a collection or folder to run.")
	}
	if configuration.Iterations <= 0 {
		configuration.Iterations = 1
	}
	if configuration.Iterations > maximumIterations {
		return domain.Run{}, failures.New(failures.KindInvalidInput, fmt.Sprintf("A run can have at most %d iterations.", maximumIterations))
	}
	rows := []map[string]any{}
	if configuration.DataFile != "" {
		data, err := ReadDataFile(configuration.DataFile)
		if err != nil {
			return domain.Run{}, err
		}
		rows = data.Rows
		configuration.Iterations = max(1, len(rows))
	}
	plan, err := service.Plan(configuration)
	if err != nil {
		return domain.Run{}, err
	}
	// Fixed for the whole run, so switching meanwhile does not change it.
	environment := domain.EnvironmentReference{CollectionIdentifier: configuration.EnvironmentCollection, Name: configuration.EnvironmentName}
	if configuration.UseActiveEnvironment {
		environment = service.dependencies.Collections.EnvironmentInUse()
	}
	run := domain.Run{
		Identifier: domain.NewIdentifier(), CollectionIdentifier: configuration.CollectionIdentifier,
		CollectionName: service.dependencies.Collections.Name(configuration.CollectionIdentifier), ScopePath: configuration.ScopePath,
		EnvironmentName: environment.Name, Configuration: configuration, State: domain.RunRunning, StartedAt: time.Now(), DataRows: len(rows),
	}
	if err := service.insert(run); err != nil {
		return domain.Run{}, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	service.mutex.Lock()
	service.running[run.Identifier] = cancel
	service.mutex.Unlock()
	go service.execute(ctx, run, environment, plan, rows)
	return run, nil
}

// Stop stops a run after the request in flight is cancelled.
func (service *Service) Stop(runIdentifier string) {
	service.mutex.Lock()
	cancel, found := service.running[runIdentifier]
	service.mutex.Unlock()
	if found {
		cancel()
	}
}

// Running lists the runs in progress.
func (service *Service) Running() []string {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	identifiers := []string{}
	for identifier := range service.running {
		identifiers = append(identifiers, identifier)
	}
	return identifiers
}

// execute is the run loop.
func (service *Service) execute(ctx context.Context, run domain.Run, environment domain.EnvironmentReference, plan []PlanItem, rows []map[string]any) {
	defer func() {
		service.mutex.Lock()
		delete(service.running, run.Identifier)
		service.mutex.Unlock()
	}()
	configuration := run.Configuration
	started := time.Now()
	stopped := false
	failedAny := false
	delay := time.Duration(configuration.DelayMilliseconds) * time.Millisecond
	first := true
iterations:
	for iteration := 0; iteration < configuration.Iterations; iteration++ {
		var data map[string]any
		dataLabel := ""
		if iteration < len(rows) {
			data = rows[iteration]
			dataLabel = describeRow(data)
		}
		index := 0
		position := 0
		for index < len(plan) && position < loopGuard {
			if ctx.Err() != nil {
				stopped = true
				break iterations
			}
			item := plan[index]
			if !item.Enabled {
				index++
				continue
			}
			if !first && delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-timer.C:
				case <-ctx.Done():
					timer.Stop()
					stopped = true
					break iterations
				}
			}
			first = false
			result := domain.RunResult{Iteration: iteration, Position: position, RelativePath: item.RelativePath, RequestName: item.Name, Method: item.Method, Type: item.Type, DataRow: dataLabel, Failures: []domain.TestResult{}}
			next := index + 1
			stopAfter := false
			if item.SkipReason != "" {
				result.Outcome = domain.OutcomeSkipped
				result.SkippedReason = item.SkipReason
			} else {
				outcome := service.runOne(ctx, run, item, environment, data, iteration, configuration)
				result = fillResult(result, outcome)
				if outcome.Stop {
					stopAfter = true
				}
				if outcome.NextRequestSet {
					if outcome.NextRequest == nil {
						stopAfter = true
					} else if target := findInPlan(plan, *outcome.NextRequest); target >= 0 {
						next = target
						result.Redirected = true
					} else {
						result.ErrorMessage = strings.TrimSpace(result.ErrorMessage + " The next request " + *outcome.NextRequest + " is not in this run.")
					}
				}
			}
			if result.Outcome == domain.OutcomeFailed || result.Outcome == domain.OutcomeError {
				failedAny = true
			}
			service.record(&run, result)
			if ctx.Err() != nil {
				stopped = true
				break iterations
			}
			if stopAfter {
				stopped = true
				break iterations
			}
			if configuration.StopOnFailure && (result.Outcome == domain.OutcomeFailed || result.Outcome == domain.OutcomeError) {
				stopped = true
				break iterations
			}
			index = next
			position++
		}
		if index < len(plan) {
			// The loop guard tripped: a setNextRequest loop stops the run.
			stopped = true
			break iterations
		}
	}
	finished := time.Now()
	run.FinishedAt = &finished
	run.DurationMs = finished.Sub(started).Milliseconds()
	switch {
	case stopped && ctx.Err() != nil:
		run.State = domain.RunStopped
	case failedAny:
		run.State = domain.RunFailed
	case stopped:
		run.State = domain.RunStopped
	default:
		run.State = domain.RunPassed
	}
	service.finish(run)
}

func describeRow(row map[string]any) string {
	encoded, err := json.Marshal(row)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func findInPlan(plan []PlanItem, reference string) int {
	for index, item := range plan {
		if item.Name == reference || item.RelativePath == reference || strings.TrimSuffix(item.RelativePath, ".yml") == reference {
			return index
		}
	}
	return -1
}

// runOne sends one request of the run.
func (service *Service) runOne(ctx context.Context, run domain.Run, item PlanItem, environment domain.EnvironmentReference, data map[string]any, iteration int, configuration domain.RunConfiguration) Outcome {
	request, err := service.dependencies.Collections.ReadRequest(run.CollectionIdentifier, item.RelativePath)
	if err != nil {
		return Outcome{Result: domain.SendResult{Failure: &domain.Failure{Kind: string(failures.KindOf(err)), Message: failures.MessageOf(err)}}}
	}
	for _, header := range request.Headers {
		if !header.Disabled && strings.EqualFold(header.Name, "Accept") && strings.Contains(header.Value, "text/event-stream") {
			return Outcome{Result: domain.SendResult{Skipped: true, Failure: &domain.Failure{Kind: string(failures.KindNotSupported), Message: "Streaming (server-sent events) requests are not run by the runner."}}}
		}
	}
	return service.dependencies.Execute(ctx, Execution{
		CollectionIdentifier: run.CollectionIdentifier, RelativePath: item.RelativePath, Request: request,
		Environment: environment, IterationData: data, IterationIndex: iteration, TotalIterations: configuration.Iterations,
		RunIdentifier: run.Identifier, KeepBody: configuration.KeepBodies,
	})
}

// fillResult turns a send into a result row.
func fillResult(result domain.RunResult, outcome Outcome) domain.RunResult {
	send := outcome.Result
	result.SendIdentifier = send.Identifier
	if send.Response != nil {
		result.Status = send.Response.Status
		result.StatusText = send.Response.StatusText
		result.DurationMs = int64(send.Response.DurationMs)
	}
	result.TestsPassed = send.TestsPassed()
	result.TestsFailed = send.TestsFailed()
	for _, test := range send.Tests {
		if !test.Passed {
			result.Failures = append(result.Failures, test)
		}
	}
	for _, scriptError := range send.ScriptErrors {
		result.Failures = append(result.Failures, domain.TestResult{Kind: "script", Name: scriptError.Phase + " script (" + scriptError.Source + ")", Message: scriptError.Message})
	}
	switch {
	case send.Skipped:
		result.Outcome = domain.OutcomeSkipped
		if send.Failure != nil {
			result.SkippedReason = send.Failure.Message
		} else {
			result.SkippedReason = "Skipped by a script."
		}
	case send.Failure != nil && send.Response == nil:
		result.Outcome = domain.OutcomeError
		result.ErrorMessage = send.Failure.Message
	case result.TestsFailed > 0 || len(send.ScriptErrors) > 0:
		result.Outcome = domain.OutcomeFailed
	default:
		result.Outcome = domain.OutcomePassed
	}
	return result
}

func (service *Service) insert(run domain.Run) error {
	configuration, _ := json.Marshal(run.Configuration)
	_, err := service.dependencies.Database.Exec(`INSERT INTO runner_runs (identifier, collection_identifier, collection_name, scope_path, environment_name, configuration, state, started_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, run.Identifier, run.CollectionIdentifier, run.CollectionName, run.ScopePath, run.EnvironmentName, string(configuration), run.State, database.FormatTime(run.StartedAt))
	if err != nil {
		return fmt.Errorf("recording the run: %w", err)
	}
	return nil
}

// record stores a result row and updates the run's totals.
func (service *Service) record(run *domain.Run, result domain.RunResult) {
	failuresJSON, _ := json.Marshal(result.Failures)
	_, _ = service.dependencies.Database.Exec(`INSERT OR REPLACE INTO runner_results (run_identifier, iteration, position, relative_path, request_name, method, outcome, skipped_reason,
		send_identifier, status, status_text, duration_milliseconds, tests_passed, tests_failed, failures, redirected, data_row)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.Identifier, result.Iteration, result.Position, result.RelativePath, result.RequestName, result.Method, result.Outcome,
		nullable(result.SkippedReason+result.ErrorMessage), nullable(result.SendIdentifier), result.Status, result.StatusText, result.DurationMs,
		result.TestsPassed, result.TestsFailed, string(failuresJSON), result.Redirected, result.DataRow)
	if result.Outcome != domain.OutcomeSkipped {
		run.RequestsTotal++
	}
	if result.Outcome == domain.OutcomeFailed || result.Outcome == domain.OutcomeError {
		run.RequestsFailed++
	}
	run.TestsPassed += result.TestsPassed
	run.TestsFailed += result.TestsFailed
	_, _ = service.dependencies.Database.Exec(`UPDATE runner_runs SET requests_total = ?, requests_failed = ?, tests_passed = ?, tests_failed = ? WHERE identifier = ?`,
		run.RequestsTotal, run.RequestsFailed, run.TestsPassed, run.TestsFailed, run.Identifier)
	service.dependencies.Publisher.Publish(domain.EventRunnerProgress, domain.RunnerProgressEvent{RunIdentifier: run.Identifier, Result: result})
}

func nullable(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.TrimSpace(value)
}

func (service *Service) finish(run domain.Run) {
	_, _ = service.dependencies.Database.Exec(`UPDATE runner_runs SET state = ?, finished_at = ?, duration_milliseconds = ? WHERE identifier = ?`,
		run.State, database.FormatTime(*run.FinishedAt), run.DurationMs, run.Identifier)
	service.prune(run.CollectionIdentifier)
	service.dependencies.Publisher.Publish(domain.EventRunnerFinished, domain.RunnerFinishedEvent{Run: run})
	if notifier := service.dependencies.Notifier; notifier != nil && !notifier.WindowFocused() {
		notifier.Notify(domain.NotificationRunFinished, "Run finished: "+run.CollectionName, Headline(run), "run:"+run.Identifier)
	}
}

// Headline sums a run up: "All tests passed", "1 test failed", "Stopped".
func Headline(run domain.Run) string {
	switch {
	case run.State == domain.RunStopped:
		return "Stopped"
	case run.TestsFailed == 1:
		return "1 test failed"
	case run.TestsFailed > 1:
		return fmt.Sprintf("%d tests failed", run.TestsFailed)
	case run.RequestsFailed == 1:
		return "1 request failed"
	case run.RequestsFailed > 1:
		return fmt.Sprintf("%d requests failed", run.RequestsFailed)
	case run.TestsPassed > 0:
		return "All tests passed"
	}
	return "All requests sent"
}

// prune keeps the last runs of a collection.
func (service *Service) prune(collectionIdentifier string) {
	kept := service.Settings().KeptRuns
	_, _ = service.dependencies.Database.Exec(`DELETE FROM runner_runs WHERE collection_identifier = ? AND state != ? AND identifier NOT IN
		(SELECT identifier FROM runner_runs WHERE collection_identifier = ? ORDER BY started_at DESC LIMIT ?)`, collectionIdentifier, domain.RunRunning, collectionIdentifier, kept)
}

// MarkInterrupted marks runs that were running when the app quit.
//
//wails:ignore
func (service *Service) MarkInterrupted() {
	_, _ = service.dependencies.Database.Exec(`UPDATE runner_runs SET state = ?, finished_at = COALESCE(finished_at, started_at) WHERE state = ?`, domain.RunStopped, domain.RunRunning)
}

// StopAll stops every run, as when the app quits.
//
//wails:ignore
func (service *Service) StopAll() {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	for _, cancel := range service.running {
		cancel()
	}
}
