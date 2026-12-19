// Package history records every send: the request as sent, the response
// headers, the body as a file, the Timeline and the test results. Secrets
// are shortened before anything is stored.
package history

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/preferences"
)

// Setting keys.
const (
	enabledKey        = "history.enabled"
	retentionDaysKey  = "history.retention_days"
	maximumEntriesKey = "history.maximum_entries"
	keepBodiesKey     = "history.keep_bodies"
	bodyLimitKey      = "history.body_limit_bytes"
)

// Defaults and bounds.
const (
	defaultRetentionDays  = 30
	defaultMaximumEntries = 1000
	defaultBodyLimit      = 5 * 1024 * 1024
	maximumRetentionDays  = 3650
	maximumEntriesLimit   = 100000
	listLimit             = 500
)

// Settings are the history preferences.
type Settings struct {
	Enabled        bool  `json:"enabled"`
	RetentionDays  int   `json:"retentionDays"`
	MaximumEntries int   `json:"maximumEntries"`
	KeepBodies     bool  `json:"keepBodies"`
	BodyLimitBytes int64 `json:"bodyLimitBytes"`
}

// Record is one send to store.
type Record struct {
	Result               domain.SendResult
	CollectionIdentifier string
	CollectionName       string
	RelativePath         string
	RequestName          string
	EnvironmentName      string
	RequestType          domain.RequestType
	RunIdentifier        string
}

// Service is bound to the frontend as History.
type Service struct {
	database           *sql.DB
	settings           preferences.Store
	publisher          eventbus.Publisher
	responsesDirectory string
	now                func() time.Time
}

// NewService returns the history service.
func NewService(connection *sql.DB, settings preferences.Store, publisher eventbus.Publisher, responsesDirectory string) *Service {
	return &Service{database: connection, settings: settings, publisher: publisher, responsesDirectory: responsesDirectory, now: time.Now}
}

// Settings returns the history preferences.
func (service *Service) Settings() Settings {
	return Settings{
		Enabled:        preferences.Bool(service.settings, enabledKey, true),
		RetentionDays:  preferences.Int(service.settings, retentionDaysKey, defaultRetentionDays, 1, maximumRetentionDays),
		MaximumEntries: preferences.Int(service.settings, maximumEntriesKey, defaultMaximumEntries, 1, maximumEntriesLimit),
		KeepBodies:     preferences.Bool(service.settings, keepBodiesKey, true),
		BodyLimitBytes: int64(preferences.Int(service.settings, bodyLimitKey, defaultBodyLimit, 0, 1<<31-1)),
	}
}

// SaveSettings stores the history preferences and prunes at once.
func (service *Service) SaveSettings(settings Settings) error {
	if err := preferences.SetBool(service.settings, enabledKey, settings.Enabled); err != nil {
		return err
	}
	if err := preferences.SetInt(service.settings, retentionDaysKey, settings.RetentionDays); err != nil {
		return err
	}
	if err := preferences.SetInt(service.settings, maximumEntriesKey, settings.MaximumEntries); err != nil {
		return err
	}
	if err := preferences.SetBool(service.settings, keepBodiesKey, settings.KeepBodies); err != nil {
		return err
	}
	if err := preferences.SetInt(service.settings, bodyLimitKey, int(settings.BodyLimitBytes)); err != nil {
		return err
	}
	service.publisher.Publish(domain.EventSettingsChanged, domain.SettingsChangedEvent{Feature: "history"})
	return service.Prune()
}

// BodyFile returns where the body of a send is written.
//
//wails:ignore
func (service *Service) BodyFile(sendIdentifier string, at time.Time) (string, error) {
	directory := filepath.Join(service.responsesDirectory, at.Format("2006-01"))
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", fmt.Errorf("creating %s: %w", directory, err)
	}
	return filepath.Join(directory, sendIdentifier+".body"), nil
}

// Add stores a send. Runner sends carry their run identifier and are kept
// even when the history is off, since the run's results need them.
//
//wails:ignore
func (service *Service) Add(record Record) error {
	settings := service.Settings()
	if !settings.Enabled && record.RunIdentifier == "" {
		return nil
	}
	result := record.Result
	snapshot, _ := json.Marshal(result.Request)
	timeline, _ := json.Marshal(result.Exchanges)
	tests, _ := json.Marshal(result.Tests)
	var status, duration, responseSize sql.NullInt64
	var statusText, failureKind, failureMessage, bodyFile, headers, meta sql.NullString
	if result.Response != nil {
		status = sql.NullInt64{Int64: int64(result.Response.Status), Valid: true}
		statusText = sql.NullString{String: result.Response.StatusText, Valid: true}
		duration = sql.NullInt64{Int64: int64(result.Response.DurationMs), Valid: true}
		responseSize = sql.NullInt64{Int64: result.Response.BodySize, Valid: true}
		encodedHeaders, _ := json.Marshal(result.Response.Headers)
		headers = sql.NullString{String: string(encodedHeaders), Valid: true}
		withoutHeaders := *result.Response
		withoutHeaders.Headers = nil
		encodedMeta, _ := json.Marshal(struct {
			Response      domain.Response         `json:"response"`
			ScriptErrors  []domain.ScriptError    `json:"scriptErrors"`
			VariablesSet  []domain.VariableChange `json:"variablesSet"`
			StreamEvents  []domain.StreamEvent    `json:"streamEvents"`
			Unresolved    []string                `json:"unresolved"`
			GraphQLErrors bool                    `json:"graphqlErrors"`
		}{withoutHeaders, result.ScriptErrors, result.VariablesSet, result.StreamEvents, result.Unresolved, result.GraphQLErrors})
		meta = sql.NullString{String: string(encodedMeta), Valid: true}
		keep := result.Response.BodyFile != "" && (settings.KeepBodies || record.RunIdentifier != "") &&
			(settings.BodyLimitBytes == 0 || result.Response.BodySize <= settings.BodyLimitBytes)
		if keep {
			bodyFile = sql.NullString{String: result.Response.BodyFile, Valid: true}
		}
	} else {
		encodedMeta, _ := json.Marshal(struct {
			ScriptErrors []domain.ScriptError `json:"scriptErrors"`
			Unresolved   []string             `json:"unresolved"`
		}{result.ScriptErrors, result.Unresolved})
		meta = sql.NullString{String: string(encodedMeta), Valid: true}
	}
	if result.Failure != nil {
		failureKind = sql.NullString{String: result.Failure.Kind, Valid: true}
		failureMessage = sql.NullString{String: result.Failure.Message, Valid: true}
	}
	var run any
	if record.RunIdentifier != "" {
		run = record.RunIdentifier
	}
	_, err := service.database.Exec(`INSERT INTO history (identifier, sent_at, collection_identifier, collection_name, relative_path, request_name, environment_name,
		request_type, method, url, host, status, status_text, failure_kind, failure_message, duration_milliseconds, request_size, response_size,
		request_snapshot, response_headers, response_meta, body_file, timeline, tests, tests_passed, tests_failed, run_identifier)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		result.Identifier, database.FormatTime(result.SentAt), nullable(record.CollectionIdentifier), nullable(record.CollectionName),
		nullable(record.RelativePath), nullable(record.RequestName), nullable(record.EnvironmentName), string(record.RequestType),
		result.Request.Method, result.Request.URL, hostOf(result.Request.URL), status, statusText, failureKind, failureMessage, duration,
		len(result.Request.Body), responseSize, string(snapshot), headers, meta, bodyFile, string(timeline), string(tests),
		result.TestsPassed(), result.TestsFailed(), run)
	if err != nil {
		return fmt.Errorf("recording the send: %w", err)
	}
	if record.RunIdentifier == "" {
		service.publisher.Publish(domain.EventHistoryAdded, domain.HistoryAddedEvent{Identifier: result.Identifier})
	}
	return nil
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func hostOf(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return parsed.Host
}

const listColumns = `identifier, sent_at, COALESCE(collection_identifier, ''), COALESCE(collection_name, ''), COALESCE(relative_path, ''),
	COALESCE(request_name, ''), COALESCE(environment_name, ''), request_type, method, url, host, COALESCE(status, 0), COALESCE(status_text, ''),
	COALESCE(failure_kind, ''), COALESCE(duration_milliseconds, 0), COALESCE(response_size, 0), tests_passed, tests_failed`

func scanEntries(rows *sql.Rows) ([]domain.HistoryEntry, error) {
	defer rows.Close()
	entries := []domain.HistoryEntry{}
	for rows.Next() {
		var entry domain.HistoryEntry
		var sentAt string
		if err := rows.Scan(&entry.Identifier, &sentAt, &entry.CollectionIdentifier, &entry.CollectionName, &entry.RelativePath, &entry.RequestName,
			&entry.EnvironmentName, &entry.RequestType, &entry.Method, &entry.URL, &entry.Host, &entry.Status, &entry.StatusText, &entry.FailureKind,
			&entry.DurationMs, &entry.ResponseSize, &entry.TestsPassed, &entry.TestsFailed); err != nil {
			return nil, fmt.Errorf("reading the history: %w", err)
		}
		entry.SentAt = database.ParseTime(sentAt)
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

// List returns the latest sends, newest first.
func (service *Service) List() ([]domain.HistoryEntry, error) {
	rows, err := service.database.Query(`SELECT `+listColumns+` FROM history WHERE run_identifier IS NULL ORDER BY sent_at DESC LIMIT ?`, listLimit)
	if err != nil {
		return nil, fmt.Errorf("reading the history: %w", err)
	}
	return scanEntries(rows)
}

// Search finds sends by URL, method, status or request name.
func (service *Service) Search(query string) ([]domain.HistoryEntry, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return service.List()
	}
	pattern := "%" + strings.NewReplacer("%", `\%`, "_", `\_`).Replace(query) + "%"
	rows, err := service.database.Query(`SELECT `+listColumns+` FROM history WHERE run_identifier IS NULL AND
		(url LIKE ? ESCAPE '\' OR method LIKE ? ESCAPE '\' OR CAST(status AS TEXT) LIKE ? ESCAPE '\' OR request_name LIKE ? ESCAPE '\' OR status_text LIKE ? ESCAPE '\')
		ORDER BY sent_at DESC LIMIT ?`, pattern, pattern, pattern, pattern, pattern, listLimit)
	if err != nil {
		return nil, fmt.Errorf("searching the history: %w", err)
	}
	return scanEntries(rows)
}

// ForRequest lists the earlier responses of a saved request.
func (service *Service) ForRequest(collectionIdentifier string, relativePath string) ([]domain.HistoryEntry, error) {
	rows, err := service.database.Query(`SELECT `+listColumns+` FROM history WHERE run_identifier IS NULL AND collection_identifier = ? AND relative_path = ? ORDER BY sent_at DESC LIMIT 50`,
		collectionIdentifier, relativePath)
	if err != nil {
		return nil, fmt.Errorf("reading the history: %w", err)
	}
	return scanEntries(rows)
}

// Entry is a full history entry: its summary and the send it recorded.
type Entry struct {
	Summary domain.HistoryEntry `json:"summary"`
	Result  domain.SendResult   `json:"result"`
}

// Read returns a send as it was recorded.
func (service *Service) Read(identifier string) (Entry, error) {
	rows, err := service.database.Query(`SELECT `+listColumns+` FROM history WHERE identifier = ?`, identifier)
	if err != nil {
		return Entry{}, err
	}
	entries, err := scanEntries(rows)
	if err != nil {
		return Entry{}, err
	}
	if len(entries) == 0 {
		return Entry{}, failures.New(failures.KindNotFound, "This history entry is not there any more.")
	}
	entry := Entry{Summary: entries[0]}
	var snapshot, timeline, tests string
	var headers, meta, bodyFile, failureKind, failureMessage sql.NullString
	if err := service.database.QueryRow(`SELECT request_snapshot, COALESCE(timeline, '[]'), COALESCE(tests, '[]'), response_headers, response_meta, body_file, failure_kind, failure_message FROM history WHERE identifier = ?`, identifier).
		Scan(&snapshot, &timeline, &tests, &headers, &meta, &bodyFile, &failureKind, &failureMessage); err != nil {
		return Entry{}, err
	}
	result := domain.SendResult{Identifier: identifier, SentAt: entry.Summary.SentAt}
	_ = json.Unmarshal([]byte(snapshot), &result.Request)
	_ = json.Unmarshal([]byte(timeline), &result.Exchanges)
	_ = json.Unmarshal([]byte(tests), &result.Tests)
	if meta.Valid {
		var decoded struct {
			Response      *domain.Response        `json:"response"`
			ScriptErrors  []domain.ScriptError    `json:"scriptErrors"`
			VariablesSet  []domain.VariableChange `json:"variablesSet"`
			StreamEvents  []domain.StreamEvent    `json:"streamEvents"`
			Unresolved    []string                `json:"unresolved"`
			GraphQLErrors bool                    `json:"graphqlErrors"`
		}
		_ = json.Unmarshal([]byte(meta.String), &decoded)
		result.Response = decoded.Response
		result.ScriptErrors = decoded.ScriptErrors
		result.VariablesSet = decoded.VariablesSet
		result.StreamEvents = decoded.StreamEvents
		result.Unresolved = decoded.Unresolved
		result.GraphQLErrors = decoded.GraphQLErrors
	}
	if result.Response != nil {
		if headers.Valid {
			_ = json.Unmarshal([]byte(headers.String), &result.Response.Headers)
		}
		result.Response.BodyFile = ""
		if bodyFile.Valid {
			if _, err := os.Stat(bodyFile.String); err == nil {
				result.Response.BodyFile = bodyFile.String
			}
		}
	}
	if failureKind.Valid {
		result.Failure = &domain.Failure{Kind: failureKind.String, Message: failureMessage.String}
	}
	entry.Result = result
	return entry, nil
}

// Delete removes one entry and its body.
func (service *Service) Delete(identifier string) error {
	return service.deleteWhere(`identifier = ?`, identifier)
}

// DeleteOlderThan removes the entries sent before this one.
func (service *Service) DeleteOlderThan(identifier string) error {
	var sentAt string
	if err := service.database.QueryRow(`SELECT sent_at FROM history WHERE identifier = ?`, identifier).Scan(&sentAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	return service.deleteWhere(`run_identifier IS NULL AND sent_at < ?`, sentAt)
}

// Clear removes every entry that is not part of a run.
func (service *Service) Clear() error {
	return service.deleteWhere(`run_identifier IS NULL`)
}

func (service *Service) deleteWhere(condition string, arguments ...any) error {
	rows, err := service.database.Query(`SELECT body_file FROM history WHERE body_file IS NOT NULL AND `+condition, arguments...)
	if err != nil {
		return err
	}
	files := []string{}
	for rows.Next() {
		var file string
		if rows.Scan(&file) == nil {
			files = append(files, file)
		}
	}
	rows.Close()
	if _, err := service.database.Exec(`DELETE FROM history WHERE `+condition, arguments...); err != nil {
		return fmt.Errorf("deleting history: %w", err)
	}
	for _, file := range files {
		_ = os.Remove(file)
	}
	service.publisher.Publish(domain.EventHistoryAdded, domain.HistoryAddedEvent{})
	return nil
}

// Prune deletes entries past the retention, keeps at most the maximum
// count, and removes body files that no entry refers to.
//
//wails:ignore
func (service *Service) Prune() error {
	settings := service.Settings()
	cutoff := database.FormatTime(service.now().AddDate(0, 0, -settings.RetentionDays))
	if err := service.deleteWhere(`run_identifier IS NULL AND sent_at < ?`, cutoff); err != nil {
		return err
	}
	if err := service.deleteWhere(`run_identifier IS NULL AND identifier NOT IN (SELECT identifier FROM history WHERE run_identifier IS NULL ORDER BY sent_at DESC LIMIT ?)`, settings.MaximumEntries); err != nil {
		return err
	}
	if !settings.KeepBodies {
		files := []string{}
		rows, err := service.database.Query(`SELECT body_file FROM history WHERE body_file IS NOT NULL AND run_identifier IS NULL`)
		if err == nil {
			for rows.Next() {
				var file string
				if rows.Scan(&file) == nil {
					files = append(files, file)
				}
			}
			rows.Close()
		}
		_, _ = service.database.Exec(`UPDATE history SET body_file = NULL WHERE run_identifier IS NULL`)
		for _, file := range files {
			_ = os.Remove(file)
		}
	}
	return service.removeOrphans()
}

// orphanGrace leaves alone body files of sends still being shown.
const orphanGrace = time.Hour

// removeOrphans removes body files without a history row, except recent
// ones that open tabs may still show.
func (service *Service) removeOrphans() error {
	known := map[string]bool{}
	rows, err := service.database.Query(`SELECT body_file FROM history WHERE body_file IS NOT NULL`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var file string
		if rows.Scan(&file) == nil {
			known[file] = true
		}
	}
	rows.Close()
	return filepath.WalkDir(service.responsesDirectory, func(current string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if known[current] {
			return nil
		}
		info, err := entry.Info()
		if err == nil && service.now().Sub(info.ModTime()) > orphanGrace {
			if removeErr := os.Remove(current); removeErr != nil {
				slog.Warn("removing an old response body", "file", current, "error", removeErr)
			}
		}
		return nil
	})
}

// RenamePath keeps history entries pointing at a renamed request.
//
//wails:ignore
func (service *Service) RenamePath(collectionIdentifier string, oldPath string, newPath string, newCollection string) {
	_, _ = service.database.Exec(`UPDATE history SET relative_path = ?, collection_identifier = ? WHERE collection_identifier = ? AND relative_path = ?`,
		newPath, newCollection, collectionIdentifier, oldPath)
}

// StoredBodyFile returns the body file a history entry kept, or "".
//
//wails:ignore
func (service *Service) StoredBodyFile(identifier string) string {
	var file sql.NullString
	_ = service.database.QueryRow(`SELECT body_file FROM history WHERE identifier = ?`, identifier).Scan(&file)
	return file.String
}
