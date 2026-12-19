package collections

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"rivet/src/domain"
	"rivet/src/shared/database"
)

// registryEntry is a row of the collections table.
type registryEntry struct {
	Identifier        string
	Path              string
	Name              string
	Position          int
	Expanded          bool
	ActiveEnvironment *string
	ScriptsAllowed    *bool
	HistoryExcluded   bool
	Closed            bool
}

// repository stores which collections are open, their order and state.
type repository struct {
	database *sql.DB
}

func (repository *repository) open() ([]registryEntry, error) {
	return repository.query(`WHERE closed_at IS NULL ORDER BY position, name`)
}

func (repository *repository) closed() ([]registryEntry, error) {
	return repository.query(`WHERE closed_at IS NOT NULL ORDER BY closed_at DESC LIMIT 10`)
}

func (repository *repository) query(condition string) ([]registryEntry, error) {
	rows, err := repository.database.Query(`SELECT identifier, path, name, position, expanded, active_environment, scripts_allowed, history_excluded, closed_at IS NOT NULL FROM collections ` + condition)
	if err != nil {
		return nil, fmt.Errorf("reading the collections: %w", err)
	}
	defer rows.Close()
	entries := []registryEntry{}
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

type scanner interface {
	Scan(destinations ...any) error
}

func scanEntry(row scanner) (registryEntry, error) {
	var entry registryEntry
	var environment sql.NullString
	var scripts sql.NullBool
	if err := row.Scan(&entry.Identifier, &entry.Path, &entry.Name, &entry.Position, &entry.Expanded, &environment, &scripts, &entry.HistoryExcluded, &entry.Closed); err != nil {
		return entry, fmt.Errorf("reading a collection: %w", err)
	}
	if environment.Valid {
		entry.ActiveEnvironment = &environment.String
	}
	if scripts.Valid {
		entry.ScriptsAllowed = &scripts.Bool
	}
	return entry, nil
}

func (repository *repository) byIdentifier(identifier string) (registryEntry, error) {
	row := repository.database.QueryRow(`SELECT identifier, path, name, position, expanded, active_environment, scripts_allowed, history_excluded, closed_at IS NOT NULL FROM collections WHERE identifier = ?`, identifier)
	entry, err := scanEntry(row)
	if errors.Is(err, sql.ErrNoRows) || (err != nil && errors.Is(errors.Unwrap(err), sql.ErrNoRows)) {
		return entry, errNotFound
	}
	return entry, err
}

var errNotFound = errors.New("not found")

func (repository *repository) byPath(path string) (registryEntry, bool, error) {
	row := repository.database.QueryRow(`SELECT identifier, path, name, position, expanded, active_environment, scripts_allowed, history_excluded, closed_at IS NOT NULL FROM collections WHERE path = ?`, path)
	entry, err := scanEntry(row)
	if err != nil {
		if errors.Is(errors.Unwrap(err), sql.ErrNoRows) {
			return entry, false, nil
		}
		return entry, false, err
	}
	return entry, true, nil
}

// add registers a folder, or reopens it when it was closed: a closed
// collection keeps its row so its secrets and history still match.
func (repository *repository) add(path string, name string, defaultEnvironment string) (registryEntry, error) {
	existing, found, err := repository.byPath(path)
	if err != nil {
		return existing, err
	}
	var position int
	if err := repository.database.QueryRow(`SELECT COALESCE(MAX(position), -1) + 1 FROM collections WHERE closed_at IS NULL`).Scan(&position); err != nil {
		return existing, fmt.Errorf("ordering the collections: %w", err)
	}
	now := database.FormatTime(time.Now())
	if found {
		if _, err := repository.database.Exec(`UPDATE collections SET closed_at = NULL, name = ?, position = CASE WHEN closed_at IS NULL THEN position ELSE ? END, last_opened_at = ? WHERE identifier = ?`, name, position, now, existing.Identifier); err != nil {
			return existing, fmt.Errorf("reopening the collection: %w", err)
		}
		return repository.byIdentifier(existing.Identifier)
	}
	identifier := domain.NewIdentifier()
	var environment any
	if defaultEnvironment != "" {
		environment = defaultEnvironment
	}
	if _, err := repository.database.Exec(`INSERT INTO collections (identifier, path, name, position, active_environment, added_at, last_opened_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		identifier, path, name, position, environment, now, now); err != nil {
		return registryEntry{}, fmt.Errorf("registering the collection: %w", err)
	}
	return repository.byIdentifier(identifier)
}

func (repository *repository) close(identifier string) error {
	_, err := repository.database.Exec(`UPDATE collections SET closed_at = ? WHERE identifier = ?`, database.FormatTime(time.Now()), identifier)
	return err
}

func (repository *repository) forget(identifier string) error {
	_, err := repository.database.Exec(`DELETE FROM collections WHERE identifier = ?`, identifier)
	return err
}

func (repository *repository) setPath(identifier string, path string) error {
	_, err := repository.database.Exec(`UPDATE collections SET path = ? WHERE identifier = ?`, path, identifier)
	return err
}

func (repository *repository) setName(identifier string, name string) error {
	_, err := repository.database.Exec(`UPDATE collections SET name = ? WHERE identifier = ?`, name, identifier)
	return err
}

func (repository *repository) setExpanded(identifier string, expanded bool) error {
	_, err := repository.database.Exec(`UPDATE collections SET expanded = ? WHERE identifier = ?`, expanded, identifier)
	return err
}

func (repository *repository) setScriptsAllowed(identifier string, allowed bool) error {
	_, err := repository.database.Exec(`UPDATE collections SET scripts_allowed = ? WHERE identifier = ?`, allowed, identifier)
	return err
}

func (repository *repository) setHistoryExcluded(identifier string, excluded bool) error {
	_, err := repository.database.Exec(`UPDATE collections SET history_excluded = ? WHERE identifier = ?`, excluded, identifier)
	return err
}

func (repository *repository) reorder(identifiers []string) error {
	transaction, err := repository.database.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	for position, identifier := range identifiers {
		if _, err := transaction.Exec(`UPDATE collections SET position = ? WHERE identifier = ?`, position, identifier); err != nil {
			return err
		}
	}
	return transaction.Commit()
}

func (repository *repository) folderStates(identifier string) (map[string]bool, error) {
	rows, err := repository.database.Query(`SELECT relative_path, expanded FROM folder_states WHERE collection_identifier = ?`, identifier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := map[string]bool{}
	for rows.Next() {
		var path string
		var expanded bool
		if err := rows.Scan(&path, &expanded); err != nil {
			return nil, err
		}
		states[path] = expanded
	}
	return states, rows.Err()
}

func (repository *repository) setFolderExpanded(identifier string, relativePath string, expanded bool) error {
	_, err := repository.database.Exec(`INSERT INTO folder_states (collection_identifier, relative_path, expanded) VALUES (?, ?, ?)
		ON CONFLICT (collection_identifier, relative_path) DO UPDATE SET expanded = excluded.expanded`, identifier, relativePath, expanded)
	return err
}

func (repository *repository) renameFolderStates(identifier string, oldPath string, newPath string) error {
	// substr, not LIKE: LIKE treats _ and % as wildcards and ignores case.
	// substr counts characters, not bytes.
	prefix := oldPath + "/"
	_, err := repository.database.Exec(`UPDATE folder_states SET relative_path = ? || substr(relative_path, ?) WHERE collection_identifier = ? AND (relative_path = ? OR substr(relative_path, 1, ?) = ?)`,
		newPath, utf8.RuneCountInString(oldPath)+1, identifier, oldPath, utf8.RuneCountInString(prefix), prefix)
	return err
}
