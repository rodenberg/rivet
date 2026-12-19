package database

import (
	"path/filepath"
	"testing"
	"time"
)

// expectedTables are the tables of the schema (plan, section 8.4).
var expectedTables = []string{
	"settings", "collections", "folder_states", "scratch_requests", "tabs", "drafts", "runner_runs", "runner_results",
	"runner_orders", "history", "cookies", "oauth_tokens", "certificate_exceptions", "client_certificates", "graphql_schemas",
	"notification_history",
}

func TestOpenAppliesMigrationsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rivet.db")
	for attempt := 0; attempt < 2; attempt++ {
		connection, err := Open(path)
		if err != nil {
			t.Fatalf("open %d: %v", attempt, err)
		}
		for _, table := range expectedTables {
			var count int
			if err := connection.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count); err != nil || count != 1 {
				t.Fatalf("table %s: count %d, error %v", table, count, err)
			}
		}
		var applied int
		if err := connection.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil || applied != 1 {
			t.Fatalf("applied migrations: %d, %v", applied, err)
		}
		connection.Close()
	}
}

func TestRefusesNewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rivet.db")
	connection, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(`INSERT INTO schema_migrations (name) VALUES ('9999_future.sql')`); err != nil {
		t.Fatal(err)
	}
	connection.Close()
	if _, err := Open(path); err != ErrNewerSchema {
		t.Fatalf("expected ErrNewerSchema, got %v", err)
	}
}

func TestCookiesKeepOneRowPerDomainPathAndName(t *testing.T) {
	connection, err := OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	insert := `INSERT INTO cookies (domain, path, name, value, created_at) VALUES ('example.com', '/', 'session', ?, '2026-01-01T00:00:00Z')
		ON CONFLICT (domain, path, name) DO UPDATE SET value = excluded.value`
	for _, value := range []string{"one", "two"} {
		if _, err := connection.Exec(insert, value); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	var value string
	if err := connection.QueryRow(`SELECT COUNT(*), MAX(value) FROM cookies`).Scan(&count, &value); err != nil || count != 1 || value != "two" {
		t.Fatalf("got %d rows with %q, error %v", count, value, err)
	}
}

func TestFormatTimeSortsLikeTime(t *testing.T) {
	base := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
	earlier := FormatTime(base.Add(100 * time.Millisecond))
	later := FormatTime(base.Add(150 * time.Millisecond))
	if earlier >= later {
		t.Fatalf("%q should sort before %q", earlier, later)
	}
	if !ParseTime(later).Equal(base.Add(150 * time.Millisecond)) {
		t.Fatalf("round trip lost the time: %q", later)
	}
	if !ParseTime("2026-12-18T09:30:00.1Z").Equal(base.Add(100 * time.Millisecond)) {
		t.Fatal("text written before the fixed width no longer reads")
	}
}
