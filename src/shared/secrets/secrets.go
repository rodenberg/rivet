// Package secrets keeps credentials, such as API tokens, out of the database:
// in the macOS Keychain, or elsewhere in a file only the user can read.
package secrets

// serviceName groups the secrets of the application in the Keychain.
const serviceName = "rivet"

// Store reads and writes secrets by name.
type Store interface {
	// Get returns the secret and whether it exists.
	Get(name string) (string, bool, error)
	// Set stores the secret, replacing any previous value.
	Set(name string, value string) error
	// Delete removes the secret; a missing secret is not an error.
	Delete(name string) error
}
