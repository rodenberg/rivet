package secrets

import "sync"

// MemoryStore keeps secrets in memory, for tests and for a development
// profile that must not touch the Keychain.
type MemoryStore struct {
	mutex  sync.Mutex
	values map[string]string
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{values: map[string]string{}}
}

// Get returns the secret and whether it exists.
func (store *MemoryStore) Get(name string) (string, bool, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	value, found := store.values[name]
	return value, found, nil
}

// Set stores the secret.
func (store *MemoryStore) Set(name string, value string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.values[name] = value
	return nil
}

// Delete removes the secret.
func (store *MemoryStore) Delete(name string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	delete(store.values, name)
	return nil
}
