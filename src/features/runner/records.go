package runner

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/failures"
)

const runColumns = `identifier, collection_identifier, collection_name, scope_path, COALESCE(environment_name, ''), configuration, state, started_at,
	finished_at, requests_total, requests_failed, tests_passed, tests_failed, COALESCE(duration_milliseconds, 0)`

func scanRun(row interface{ Scan(...any) error }) (domain.Run, error) {
	var run domain.Run
	var configuration, startedAt string
	var finishedAt sql.NullString
	if err := row.Scan(&run.Identifier, &run.CollectionIdentifier, &run.CollectionName, &run.ScopePath, &run.EnvironmentName, &configuration,
		&run.State, &startedAt, &finishedAt, &run.RequestsTotal, &run.RequestsFailed, &run.TestsPassed, &run.TestsFailed, &run.DurationMs); err != nil {
		return run, err
	}
	_ = json.Unmarshal([]byte(configuration), &run.Configuration)
	run.StartedAt = database.ParseTime(startedAt)
	if finishedAt.Valid && finishedAt.String != "" {
		finished := database.ParseTime(finishedAt.String)
		run.FinishedAt = &finished
	}
	return run, nil
}

// Runs lists the past runs of a collection, newest first.
func (service *Service) Runs(collectionIdentifier string) ([]domain.Run, error) {
	rows, err := service.dependencies.Database.Query(`SELECT `+runColumns+` FROM runner_runs WHERE collection_identifier = ? ORDER BY started_at DESC`, collectionIdentifier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := []domain.Run{}
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// Run returns one run.
func (service *Service) Run(runIdentifier string) (domain.Run, error) {
	run, err := scanRun(service.dependencies.Database.QueryRow(`SELECT `+runColumns+` FROM runner_runs WHERE identifier = ?`, runIdentifier))
	if errors.Is(err, sql.ErrNoRows) {
		return run, failures.New(failures.KindNotFound, "This run is not kept any more.")
	}
	return run, err
}

// Results returns the result rows of a run, in order.
func (service *Service) Results(runIdentifier string) ([]domain.RunResult, error) {
	rows, err := service.dependencies.Database.Query(`SELECT iteration, position, relative_path, request_name, method, outcome, COALESCE(skipped_reason, ''),
		COALESCE(send_identifier, ''), COALESCE(status, 0), COALESCE(status_text, ''), COALESCE(duration_milliseconds, 0), tests_passed, tests_failed, failures, redirected, data_row
		FROM runner_results WHERE run_identifier = ? ORDER BY iteration, position`, runIdentifier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := []domain.RunResult{}
	for rows.Next() {
		var result domain.RunResult
		var failuresJSON, reason string
		if err := rows.Scan(&result.Iteration, &result.Position, &result.RelativePath, &result.RequestName, &result.Method, &result.Outcome, &reason,
			&result.SendIdentifier, &result.Status, &result.StatusText, &result.DurationMs, &result.TestsPassed, &result.TestsFailed, &failuresJSON,
			&result.Redirected, &result.DataRow); err != nil {
			return nil, err
		}
		if result.Outcome == domain.OutcomeSkipped {
			result.SkippedReason = reason
		} else {
			result.ErrorMessage = reason
		}
		result.Failures = []domain.TestResult{}
		_ = json.Unmarshal([]byte(failuresJSON), &result.Failures)
		results = append(results, result)
	}
	return results, rows.Err()
}

// DeleteRun forgets a past run.
func (service *Service) DeleteRun(runIdentifier string) error {
	_, err := service.dependencies.Database.Exec(`DELETE FROM runner_runs WHERE identifier = ?`, runIdentifier)
	return err
}

// SaveOrder remembers a custom order for a collection or folder.
func (service *Service) SaveOrder(collectionIdentifier string, scopePath string, items []domain.RunOrderItem) error {
	encoded, err := json.Marshal(items)
	if err != nil {
		return err
	}
	_, err = service.dependencies.Database.Exec(`INSERT INTO runner_orders (collection_identifier, scope_path, items) VALUES (?, ?, ?)
		ON CONFLICT (collection_identifier, scope_path) DO UPDATE SET items = excluded.items`, collectionIdentifier, scopePath, string(encoded))
	return err
}

// ClearOrder forgets a custom order.
func (service *Service) ClearOrder(collectionIdentifier string, scopePath string) error {
	_, err := service.dependencies.Database.Exec(`DELETE FROM runner_orders WHERE collection_identifier = ? AND scope_path = ?`, collectionIdentifier, scopePath)
	return err
}

// Order returns the saved order of a collection or folder, if any.
func (service *Service) Order(collectionIdentifier string, scopePath string) ([]domain.RunOrderItem, error) {
	var encoded string
	err := service.dependencies.Database.QueryRow(`SELECT items FROM runner_orders WHERE collection_identifier = ? AND scope_path = ?`, collectionIdentifier, scopePath).Scan(&encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return []domain.RunOrderItem{}, nil
	}
	if err != nil {
		return nil, err
	}
	items := []domain.RunOrderItem{}
	_ = json.Unmarshal([]byte(encoded), &items)
	return items, nil
}

// DataFile is a parsed data file.
type DataFile struct {
	Path    string           `json:"path"`
	Columns []string         `json:"columns"`
	Rows    []map[string]any `json:"rows"`
}

// DataPreview describes a data file for the configuration panel.
type DataPreview struct {
	Path    string           `json:"path"`
	Name    string           `json:"name"`
	Columns []string         `json:"columns"`
	Count   int              `json:"count"`
	Sample  []map[string]any `json:"sample"`
}

// sampleRows is how many rows the preview shows.
const sampleRows = 5

// ChooseDataFile asks for a CSV or JSON file and describes it.
func (service *Service) ChooseDataFile() (*DataPreview, error) {
	if service.dependencies.ChooseFile == nil {
		return nil, nil
	}
	path, err := service.dependencies.ChooseFile("Choose a CSV or JSON data file")
	if err != nil || path == "" {
		return nil, err
	}
	preview, err := service.PreviewDataFile(path)
	if err != nil {
		return nil, err
	}
	return &preview, nil
}

// PreviewDataFile reads a data file and describes it.
func (service *Service) PreviewDataFile(path string) (DataPreview, error) {
	data, err := ReadDataFile(path)
	if err != nil {
		return DataPreview{}, err
	}
	preview := DataPreview{Path: path, Name: filepath.Base(path), Columns: data.Columns, Count: len(data.Rows), Sample: data.Rows[:min(len(data.Rows), sampleRows)]}
	return preview, nil
}

// ReadDataFile reads a CSV (first row is the header) or a JSON array of
// objects.
func ReadDataFile(path string) (DataFile, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return DataFile{}, failures.Wrap(failures.KindFileNotFound, "The data file "+filepath.Base(path)+" could not be read.", err)
	}
	content = bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))
	file := DataFile{Path: path, Columns: []string{}, Rows: []map[string]any{}}
	trimmed := bytes.TrimSpace(content)
	if strings.EqualFold(filepath.Ext(path), ".json") || bytes.HasPrefix(trimmed, []byte("[")) {
		var rows []map[string]any
		if err := json.Unmarshal(trimmed, &rows); err != nil {
			return file, failures.New(failures.KindInvalidInput, "The data file must be a JSON array of objects: "+err.Error())
		}
		seen := map[string]bool{}
		for _, row := range rows {
			for key := range row {
				if !seen[key] {
					seen[key] = true
					file.Columns = append(file.Columns, key)
				}
			}
		}
		file.Rows = rows
		return file, nil
	}
	reader := csv.NewReader(bytes.NewReader(content))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		return file, failures.New(failures.KindInvalidInput, "The CSV file has no header row.")
	}
	for index := range header {
		header[index] = strings.TrimSpace(header[index])
	}
	file.Columns = header
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return file, failures.New(failures.KindInvalidInput, "The CSV file could not be read: "+err.Error())
		}
		if len(record) == 1 && strings.TrimSpace(record[0]) == "" {
			continue
		}
		row := map[string]any{}
		for index, column := range header {
			if index < len(record) {
				row[column] = record[index]
			} else {
				row[column] = ""
			}
		}
		file.Rows = append(file.Rows, row)
	}
	return file, nil
}

// Report formats.
const (
	ReportJSON  = "json"
	ReportJUnit = "junit"
	ReportHTML  = "html"
)

// SaveReport writes a run's report where the user chooses, and returns
// the path, or "" when cancelled.
func (service *Service) SaveReport(runIdentifier string, format string) (string, error) {
	run, err := service.Run(runIdentifier)
	if err != nil {
		return "", err
	}
	extension := map[string]string{ReportJSON: ".json", ReportJUnit: ".xml", ReportHTML: ".html"}[format]
	if extension == "" {
		return "", failures.New(failures.KindInvalidInput, "Unknown report format "+format)
	}
	if service.dependencies.ChooseSave == nil {
		return "", failures.New(failures.KindNotSupported, "Saving is not available.")
	}
	name := fmt.Sprintf("%s run %s%s", run.CollectionName, run.StartedAt.Format("2006-01-02 15.04"), extension)
	target, err := service.dependencies.ChooseSave("Save the report", name)
	if err != nil || target == "" {
		return "", err
	}
	content, err := service.Report(runIdentifier, format)
	if err != nil {
		return "", err
	}
	return target, os.WriteFile(target, []byte(content), 0o644)
}

// Report builds a run's report from its stored results.
func (service *Service) Report(runIdentifier string, format string) (string, error) {
	run, err := service.Run(runIdentifier)
	if err != nil {
		return "", err
	}
	results, err := service.Results(runIdentifier)
	if err != nil {
		return "", err
	}
	switch format {
	case ReportJUnit:
		return junitReport(run, results)
	case ReportHTML:
		return htmlReport(run, results)
	default:
		encoded, err := json.MarshalIndent(struct {
			Run     domain.Run         `json:"run"`
			Results []domain.RunResult `json:"results"`
		}{run, results}, "", "  ")
		return string(encoded), err
	}
}

type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Name     string       `xml:"name,attr"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Errors   int          `xml:"errors,attr"`
	Time     string       `xml:"time,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name      string      `xml:"name,attr"`
	Tests     int         `xml:"tests,attr"`
	Failures  int         `xml:"failures,attr"`
	Errors    int         `xml:"errors,attr"`
	Skipped   int         `xml:"skipped,attr"`
	Time      string      `xml:"time,attr"`
	Timestamp string      `xml:"timestamp,attr"`
	Cases     []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name      string        `xml:"name,attr"`
	ClassName string        `xml:"classname,attr"`
	Time      string        `xml:"time,attr"`
	Failure   *junitProblem `xml:"failure,omitempty"`
	Error     *junitProblem `xml:"error,omitempty"`
	Skipped   *junitProblem `xml:"skipped,omitempty"`
}

type junitProblem struct {
	Message string `xml:"message,attr,omitempty"`
	Text    string `xml:",chardata"`
}

func seconds(milliseconds int64) string {
	return fmt.Sprintf("%.3f", float64(milliseconds)/1000)
}

// junitReport has one suite per request and one case per test, so CI tools
// show each test.
func junitReport(run domain.Run, results []domain.RunResult) (string, error) {
	suites := junitSuites{Name: run.CollectionName, Time: seconds(run.DurationMs)}
	for _, result := range results {
		suite := junitSuite{Name: fmt.Sprintf("%s %s (iteration %d)", result.Method, result.RequestName, result.Iteration+1), Time: seconds(result.DurationMs), Timestamp: run.StartedAt.Format(time.RFC3339)}
		className := strings.TrimSuffix(result.RelativePath, ".yml")
		switch result.Outcome {
		case domain.OutcomeSkipped:
			suite.Skipped = 1
			suite.Tests = 1
			suite.Cases = append(suite.Cases, junitCase{Name: result.RequestName, ClassName: className, Time: "0", Skipped: &junitProblem{Message: result.SkippedReason}})
		case domain.OutcomeError:
			suite.Errors = 1
			suite.Tests = 1
			suite.Cases = append(suite.Cases, junitCase{Name: result.RequestName, ClassName: className, Time: seconds(result.DurationMs), Error: &junitProblem{Message: result.ErrorMessage, Text: result.ErrorMessage}})
		default:
			for index := 0; index < result.TestsPassed; index++ {
				suite.Cases = append(suite.Cases, junitCase{Name: fmt.Sprintf("passed test %d", index+1), ClassName: className, Time: "0"})
			}
			for _, failed := range result.Failures {
				text := failed.Message
				if failed.Actual != "" {
					text += "\nactual: " + failed.Actual
				}
				suite.Cases = append(suite.Cases, junitCase{Name: failed.Name, ClassName: className, Time: "0", Failure: &junitProblem{Message: failed.Message, Text: text}})
			}
			if len(suite.Cases) == 0 {
				suite.Cases = append(suite.Cases, junitCase{Name: fmt.Sprintf("%d %s", result.Status, result.StatusText), ClassName: className, Time: seconds(result.DurationMs)})
			}
			suite.Tests = len(suite.Cases)
			suite.Failures = len(result.Failures)
		}
		suites.Tests += suite.Tests
		suites.Failures += suite.Failures
		suites.Errors += suite.Errors
		suites.Suites = append(suites.Suites, suite)
	}
	encoded, err := xml.MarshalIndent(suites, "", "  ")
	if err != nil {
		return "", err
	}
	return xml.Header + string(encoded) + "\n", nil
}

var htmlTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"add":      func(left int, right int) int { return left + right },
	"headline": Headline,
	"time":     func(value time.Time) string { return value.Local().Format("2006-01-02 15:04:05") },
}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>{{.Run.CollectionName}} run</title>
<style>
body { font: 14px -apple-system, "Segoe UI", sans-serif; margin: 32px; color: #1d2024; background: #fafafa; }
h1 { font-size: 20px; margin: 0 0 4px; }
.meta { color: #666; margin-bottom: 20px; }
table { border-collapse: collapse; width: 100%; background: #fff; }
th, td { text-align: left; padding: 8px 10px; border-bottom: 1px solid #eee; vertical-align: top; }
th { font-size: 12px; text-transform: uppercase; letter-spacing: .04em; color: #888; }
.passed { color: #18794e; } .failed, .error { color: #c62a2a; } .skipped { color: #888; }
.method { font: 600 12px ui-monospace, monospace; }
.iteration td { background: #f3f4f6; font-size: 12px; text-transform: uppercase; color: #666; }
.detail { font: 12px ui-monospace, monospace; color: #c62a2a; }
</style></head><body>
<h1>{{headline .Run}}</h1>
<div class="meta">{{.Run.CollectionName}}{{if .Run.ScopePath}} / {{.Run.ScopePath}}{{end}} · {{if .Run.EnvironmentName}}{{.Run.EnvironmentName}} · {{end}}{{time .Run.StartedAt}} ·
{{.Run.RequestsTotal}} requests · {{.Run.TestsPassed}} of {{add .Run.TestsPassed .Run.TestsFailed}} tests passed · {{.Run.DurationMs}} ms</div>
<table><thead><tr><th></th><th>Request</th><th>Status</th><th>Time</th><th>Tests</th></tr></thead><tbody>
{{range .Results}}{{if eq .Position 0}}<tr class="iteration"><td colspan="5">Iteration {{add .Iteration 1}}{{if .DataRow}} · {{.DataRow}}{{end}}</td></tr>{{end}}
<tr><td class="{{.Outcome}}">{{.Outcome}}</td><td><span class="method">{{.Method}}</span> {{.RequestName}}</td>
<td>{{if .Status}}{{.Status}} {{.StatusText}}{{end}}</td><td>{{.DurationMs}} ms</td><td>{{.TestsPassed}} / {{add .TestsPassed .TestsFailed}}</td></tr>
{{if .SkippedReason}}<tr><td></td><td colspan="4" class="skipped">{{.SkippedReason}}</td></tr>{{end}}
{{if .ErrorMessage}}<tr><td></td><td colspan="4" class="detail">{{.ErrorMessage}}</td></tr>{{end}}
{{range .Failures}}<tr><td></td><td colspan="4" class="detail">{{.Name}}{{if .Message}}: {{.Message}}{{end}}{{if .Actual}} · got {{.Actual}}{{end}}</td></tr>{{end}}
{{end}}</tbody></table>
<p class="meta">Made by Rivet. Secrets and sensitive headers are shortened.</p>
</body></html>
`))

func htmlReport(run domain.Run, results []domain.RunResult) (string, error) {
	var buffer bytes.Buffer
	err := htmlTemplate.Execute(&buffer, struct {
		Run     domain.Run
		Results []domain.RunResult
	}{run, results})
	return buffer.String(), err
}
