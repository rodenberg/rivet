package domain

import "github.com/google/uuid"

// NewIdentifier returns a random identifier for a new entity. It is a UUID,
// which some agents also require for their session identifiers.
func NewIdentifier() string {
	return uuid.NewString()
}
