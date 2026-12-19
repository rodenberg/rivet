// Package tabs keeps the open tabs, the drafts of unsaved edits and the
// scratch requests, so a restart (or a crash) loses no typed work.
package tabs

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/failures"
)

// Tab kinds.
const (
	KindRequest    = "request"
	KindScratch    = "scratch"
	KindCollection = "collection"
	KindFolder     = "folder"
	KindRunner     = "runner"
	KindHistory    = "history"
)

// Tab is an open tab as the window keeps it.
type Tab struct {
	Identifier           string `json:"identifier"`
	Kind                 string `json:"kind"`
	CollectionIdentifier string `json:"collectionIdentifier"`
	RelativePath         string `json:"relativePath"`
	ScratchIdentifier    string `json:"scratchIdentifier"`
	Preview              bool   `json:"preview"`
	Focused              bool   `json:"focused"`
	ViewState            string `json:"viewState"`
	LastSendIdentifier   string `json:"lastSendIdentifier"`
}

// Draft is the unsaved edit of a tab.
type Draft struct {
	TabIdentifier   string         `json:"tabIdentifier"`
	Request         domain.Request `json:"request"`
	BaseFingerprint string         `json:"baseFingerprint"`
}

// Scratch is a request that is in no collection.
type Scratch struct {
	Identifier string         `json:"identifier"`
	Request    domain.Request `json:"request"`
}

// Session is what the window restores at launch.
type Session struct {
	Tabs    []Tab     `json:"tabs"`
	Drafts  []Draft   `json:"drafts"`
	Scratch []Scratch `json:"scratch"`
}

// Service is bound to the frontend as Tabs.
type Service struct {
	database *sql.DB
}

// NewService returns the tabs service.
func NewService(connection *sql.DB) *Service {
	return &Service{database: connection}
}

// Load returns the tabs, drafts and scratch requests of the last session.
func (service *Service) Load() (Session, error) {
	session := Session{Tabs: []Tab{}, Drafts: []Draft{}, Scratch: []Scratch{}}
	rows, err := service.database.Query(`SELECT identifier, kind, COALESCE(collection_identifier, ''), COALESCE(relative_path, ''), COALESCE(scratch_identifier, ''),
		preview, focused, view_state, COALESCE(last_send_identifier, '') FROM tabs ORDER BY position`)
	if err != nil {
		return session, fmt.Errorf("reading the tabs: %w", err)
	}
	for rows.Next() {
		var tab Tab
		if err := rows.Scan(&tab.Identifier, &tab.Kind, &tab.CollectionIdentifier, &tab.RelativePath, &tab.ScratchIdentifier, &tab.Preview, &tab.Focused, &tab.ViewState, &tab.LastSendIdentifier); err != nil {
			rows.Close()
			return session, err
		}
		session.Tabs = append(session.Tabs, tab)
	}
	rows.Close()
	drafts, err := service.database.Query(`SELECT tab_identifier, content, base_fingerprint FROM drafts`)
	if err != nil {
		return session, err
	}
	for drafts.Next() {
		var draft Draft
		var content string
		if err := drafts.Scan(&draft.TabIdentifier, &content, &draft.BaseFingerprint); err != nil {
			drafts.Close()
			return session, err
		}
		if json.Unmarshal([]byte(content), &draft.Request) == nil {
			session.Drafts = append(session.Drafts, draft)
		}
	}
	drafts.Close()
	scratch, err := service.database.Query(`SELECT identifier, content FROM scratch_requests`)
	if err != nil {
		return session, err
	}
	defer scratch.Close()
	for scratch.Next() {
		var entry Scratch
		var content string
		if err := scratch.Scan(&entry.Identifier, &content); err != nil {
			return session, err
		}
		if json.Unmarshal([]byte(content), &entry.Request) == nil {
			session.Scratch = append(session.Scratch, entry)
		}
	}
	return session, scratch.Err()
}

// Save replaces the open tabs with the window's list, in order. Drafts of
// tabs that closed go with them.
func (service *Service) Save(tabs []Tab) error {
	transaction, err := service.database.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	keep := map[string]bool{}
	for position, tab := range tabs {
		keep[tab.Identifier] = true
		viewState := tab.ViewState
		if viewState == "" {
			viewState = "{}"
		}
		if _, err := transaction.Exec(`INSERT INTO tabs (identifier, kind, collection_identifier, relative_path, scratch_identifier, position, preview, focused, view_state, last_send_identifier, last_focused_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (identifier) DO UPDATE SET kind = excluded.kind, collection_identifier = excluded.collection_identifier,
			relative_path = excluded.relative_path, scratch_identifier = excluded.scratch_identifier, position = excluded.position, preview = excluded.preview,
			focused = excluded.focused, view_state = excluded.view_state, last_send_identifier = excluded.last_send_identifier,
			last_focused_at = CASE WHEN excluded.focused = 1 THEN excluded.last_focused_at ELSE tabs.last_focused_at END`,
			tab.Identifier, tab.Kind, nullable(tab.CollectionIdentifier), nullable(tab.RelativePath), nullable(tab.ScratchIdentifier), position,
			tab.Preview, tab.Focused, viewState, nullable(tab.LastSendIdentifier), database.FormatTime(time.Now())); err != nil {
			return fmt.Errorf("saving the tabs: %w", err)
		}
	}
	rows, err := transaction.Query(`SELECT identifier FROM tabs`)
	if err != nil {
		return err
	}
	stale := []string{}
	for rows.Next() {
		var identifier string
		if rows.Scan(&identifier) == nil && !keep[identifier] {
			stale = append(stale, identifier)
		}
	}
	rows.Close()
	for _, identifier := range stale {
		if _, err := transaction.Exec(`DELETE FROM drafts WHERE tab_identifier = ?`, identifier); err != nil {
			return err
		}
		if _, err := transaction.Exec(`DELETE FROM tabs WHERE identifier = ?`, identifier); err != nil {
			return err
		}
	}
	return transaction.Commit()
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// SaveDraft stores the unsaved edit of a tab.
func (service *Service) SaveDraft(tabIdentifier string, request domain.Request, baseFingerprint string) error {
	content, err := json.Marshal(request)
	if err != nil {
		return err
	}
	var exists int
	_ = service.database.QueryRow(`SELECT COUNT(*) FROM tabs WHERE identifier = ?`, tabIdentifier).Scan(&exists)
	if exists == 0 {
		if _, err := service.database.Exec(`INSERT INTO tabs (identifier, kind, position) VALUES (?, ?, (SELECT COALESCE(MAX(position), -1) + 1 FROM tabs))`, tabIdentifier, KindRequest); err != nil {
			return err
		}
	}
	_, err = service.database.Exec(`INSERT INTO drafts (tab_identifier, content, base_fingerprint, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (tab_identifier) DO UPDATE SET content = excluded.content, base_fingerprint = excluded.base_fingerprint, updated_at = excluded.updated_at`,
		tabIdentifier, string(content), baseFingerprint, database.FormatTime(time.Now()))
	return err
}

// DiscardDraft drops the unsaved edit of a tab.
func (service *Service) DiscardDraft(tabIdentifier string) error {
	_, err := service.database.Exec(`DELETE FROM drafts WHERE tab_identifier = ?`, tabIdentifier)
	return err
}

// CreateScratch stores a new scratch request and returns its identifier.
func (service *Service) CreateScratch(request domain.Request) (string, error) {
	identifier := domain.NewIdentifier()
	return identifier, service.SaveScratch(identifier, request)
}

// SaveScratch stores a scratch request.
func (service *Service) SaveScratch(identifier string, request domain.Request) error {
	content, err := json.Marshal(request)
	if err != nil {
		return err
	}
	now := database.FormatTime(time.Now())
	_, err = service.database.Exec(`INSERT INTO scratch_requests (identifier, name, content, created_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (identifier) DO UPDATE SET name = excluded.name, content = excluded.content, updated_at = excluded.updated_at`,
		identifier, request.Name, string(content), now, now)
	return err
}

// Scratch returns a scratch request.
func (service *Service) Scratch(identifier string) (domain.Request, error) {
	var content string
	err := service.database.QueryRow(`SELECT content FROM scratch_requests WHERE identifier = ?`, identifier).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Request{}, failures.New(failures.KindNotFound, "This scratch request is not there any more.")
	}
	if err != nil {
		return domain.Request{}, err
	}
	request := domain.Request{}
	return request, json.Unmarshal([]byte(content), &request)
}

// DeleteScratch removes a scratch request.
func (service *Service) DeleteScratch(identifier string) error {
	_, err := service.database.Exec(`DELETE FROM scratch_requests WHERE identifier = ?`, identifier)
	return err
}

// RenamePath keeps tabs pointing at a renamed or moved request or folder.
//
//wails:ignore
func (service *Service) RenamePath(collectionIdentifier string, oldPath string, newPath string, newCollection string) {
	_, _ = service.database.Exec(`UPDATE tabs SET relative_path = ?, collection_identifier = ? WHERE collection_identifier = ? AND relative_path = ?`,
		newPath, newCollection, collectionIdentifier, oldPath)
	// substr, not LIKE: LIKE treats _ and % as wildcards and ignores case.
	// substr counts characters, not bytes.
	prefix := oldPath + "/"
	_, _ = service.database.Exec(`UPDATE tabs SET relative_path = ? || substr(relative_path, ?), collection_identifier = ? WHERE collection_identifier = ? AND substr(relative_path, 1, ?) = ?`,
		newPath, utf8.RuneCountInString(oldPath)+1, newCollection, collectionIdentifier, utf8.RuneCountInString(prefix), prefix)
}
