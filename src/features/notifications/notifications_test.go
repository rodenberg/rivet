package notifications

import (
	"path/filepath"
	"testing"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/preferences"
)

type recorder struct{ events []string }

func (recorder *recorder) Publish(name string, _ any) {
	recorder.events = append(recorder.events, name)
}

func newService(t *testing.T) (*Service, *recorder) {
	t.Helper()
	connection, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	events := &recorder{}
	return NewService(connection, preferences.Memory{}, events), events
}

func TestNotifyRecordsHistory(t *testing.T) {
	service, events := newService(t)
	service.Notify(domain.NotificationRunFinished, "Weekly sync, 32 min. Transcribing.", "", "recording:1")
	entries, err := service.History()
	if err != nil || len(entries) != 1 || entries[0].Title != "Weekly sync, 32 min. Transcribing." || entries[0].Read {
		t.Fatalf("history %+v (%v)", entries, err)
	}
	if len(events.events) != 1 || events.events[0] != domain.EventNotificationsChanged {
		t.Fatalf("events %v", events.events)
	}
	if err := service.MarkAllRead(); err != nil {
		t.Fatal(err)
	}
	entries, _ = service.History()
	if !entries[0].Read {
		t.Fatal("mark all read")
	}
	if err := service.ClearHistory(); err != nil {
		t.Fatal(err)
	}
	if entries, _ := service.History(); len(entries) != 0 {
		t.Fatal("clear")
	}
}

func TestKindsCanBeTurnedOff(t *testing.T) {
	service, _ := newService(t)
	if err := service.SetKindEnabled(domain.NotificationRequestFinished, false); err != nil {
		t.Fatal(err)
	}
	if service.Kinds()[domain.NotificationRequestFinished] || !service.Kinds()[domain.NotificationRunFinished] {
		t.Fatalf("kinds %v", service.Kinds())
	}
	if err := service.SetKindEnabled("unknown", true); err == nil {
		t.Fatal("an unknown kind is refused")
	}
}

func TestHistoryIsCapped(t *testing.T) {
	service, _ := newService(t)
	for range historyLimit + 5 {
		service.Notify(domain.NotificationRunFinished, "x", "", "")
	}
	if entries, _ := service.History(); len(entries) != historyLimit {
		t.Fatalf("%d entries kept", len(entries))
	}
}
