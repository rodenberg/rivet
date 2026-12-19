// Package settings stores the application preferences as key and value pairs.
package settings

import (
	"database/sql"
	"errors"
	"fmt"
)

// Repository stores settings in the database.
type Repository struct {
	database *sql.DB
}

// NewRepository returns a repository backed by the database.
func NewRepository(connection *sql.DB) *Repository {
	return &Repository{database: connection}
}

// Get returns the value of a setting and whether it is set.
func (repository *Repository) Get(key string) (string, bool, error) {
	var value string
	err := repository.database.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading setting %s: %w", key, err)
	}
	return value, true, nil
}

// Set stores the value of a setting.
func (repository *Repository) Set(key string, value string) error {
	_, err := repository.database.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("saving setting %s: %w", key, err)
	}
	return nil
}
