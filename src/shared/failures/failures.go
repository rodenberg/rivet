// Package failures defines errors the frontend reacts to by cause. A Failure
// serialises its kind in the error message so the frontend can read it from a
// rejected binding call.
package failures

import (
	"encoding/json"
	"errors"
)

// Kind identifies the cause of a failure.
type Kind string

// Failure kinds the frontend knows.
const (
	KindNotFound     Kind = "notFound"
	KindInvalidInput Kind = "invalidInput"
	KindConflict     Kind = "conflict"
	// KindDenied is an action the user refused.
	KindDenied Kind = "denied"
	// KindNoAnswer is a prompt nobody answered in time.
	KindNoAnswer Kind = "noAnswer"
	// KindNotSupported is something Rivet cannot do.
	KindNotSupported Kind = "notSupported"

	// Kinds of the plan (section 10.9), named as there.
	KindCollectionMissing    Kind = "collection_missing"
	KindCollectionUnreadable Kind = "collection_unreadable"
	KindFileConflict         Kind = "file_conflict"
	KindVariableCycle        Kind = "variable_cycle"
	KindFileNotFound         Kind = "file_not_found"
	KindDNSFailed            Kind = "dns_failed"
	KindConnectionRefused    Kind = "connection_refused"
	KindConnectionReset      Kind = "connection_reset"
	KindTimeout              Kind = "timeout"
	KindTLSUntrusted         Kind = "tls_untrusted"
	KindTLSHandshake         Kind = "tls_handshake"
	KindProxyFailed          Kind = "proxy_failed"
	KindTooManyRedirects     Kind = "too_many_redirects"
	KindAuthFailed           Kind = "auth_failed"
	KindOAuthCancelled       Kind = "oauth_cancelled"
	KindScriptError          Kind = "script_error"
	KindScriptTimeout        Kind = "script_timeout"
	KindScriptUnsupported    Kind = "script_unsupported"
	KindCancelled            Kind = "cancelled"
	KindImportUnrecognised   Kind = "import_unrecognised"
	KindNetwork              Kind = "network"
	KindNoSpace              Kind = "no_space"
)

// Failure is an error with a kind and a message meant for the user.
type Failure struct {
	Kind    Kind   `json:"kind"`
	Message string `json:"message"`
	cause   error
}

// New returns a failure without an underlying cause.
func New(kind Kind, message string) *Failure {
	return &Failure{Kind: kind, Message: message}
}

// Wrap returns a failure that keeps its cause for logs and errors.Is.
func Wrap(kind Kind, message string, cause error) *Failure {
	return &Failure{Kind: kind, Message: message, cause: cause}
}

// Error returns the failure as JSON, which the frontend parses.
func (failure *Failure) Error() string {
	encoded, err := json.Marshal(failure)
	if err != nil {
		return failure.Message
	}
	return string(encoded)
}

// Unwrap returns the underlying cause.
func (failure *Failure) Unwrap() error {
	return failure.cause
}

// Is reports whether err is a failure of the given kind.
func Is(err error, kind Kind) bool {
	var failure *Failure
	return errors.As(err, &failure) && failure.Kind == kind
}

// KindOf returns the kind of a failure, or an empty kind for another error.
func KindOf(err error) Kind {
	var failure *Failure
	if errors.As(err, &failure) {
		return failure.Kind
	}
	return ""
}

// MessageOf returns the message meant for the user: the failure message, or
// the error text.
func MessageOf(err error) string {
	var failure *Failure
	if errors.As(err, &failure) {
		return failure.Message
	}
	if err == nil {
		return ""
	}
	return err.Error()
}
