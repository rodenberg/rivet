//go:build !darwin

package secrets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	secretsDirectoryName = "secrets"
	privateDirectoryMode = 0o700
	privateFileMode      = 0o600
)

// fileStore keeps each secret in a file only the user can read.
type fileStore struct {
	directory string
}

// NewStore returns a store writing under the directory.
func NewStore(directory string) Store {
	return fileStore{directory: filepath.Join(directory, secretsDirectoryName)}
}

func (store fileStore) Get(name string) (string, bool, error) {
	content, err := os.ReadFile(store.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading secret %s: %w", name, err)
	}
	return string(content), true, nil
}

func (store fileStore) Set(name string, value string) error {
	if err := os.MkdirAll(store.directory, privateDirectoryMode); err != nil {
		return fmt.Errorf("creating the secrets directory: %w", err)
	}
	if err := os.WriteFile(store.path(name), []byte(value), privateFileMode); err != nil {
		return fmt.Errorf("saving secret %s: %w", name, err)
	}
	return nil
}

func (store fileStore) Delete(name string) error {
	err := os.Remove(store.path(name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing secret %s: %w", name, err)
	}
	return nil
}

func (store fileStore) path(name string) string {
	return filepath.Join(store.directory, filepath.Base(name))
}
