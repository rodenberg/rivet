// Package graphql loads GraphQL schemas, by introspection or from a file,
// and caches them per collection and URL.
package graphql

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"rivet/src/shared/database"
	"rivet/src/shared/failures"
)

// IntrospectionQuery is the standard query for a schema.
const IntrospectionQuery = `query IntrospectionQuery {
  __schema {
    queryType { name }
    mutationType { name }
    subscriptionType { name }
    types { ...FullType }
    directives { name description locations args { ...InputValue } }
  }
}
fragment FullType on __Type {
  kind name description
  fields(includeDeprecated: true) { name description args { ...InputValue } type { ...TypeRef } isDeprecated deprecationReason }
  inputFields { ...InputValue }
  interfaces { ...TypeRef }
  enumValues(includeDeprecated: true) { name description isDeprecated deprecationReason }
  possibleTypes { ...TypeRef }
}
fragment InputValue on __InputValue { name description type { ...TypeRef } defaultValue }
fragment TypeRef on __Type {
  kind name
  ofType { kind name ofType { kind name ofType { kind name ofType { kind name ofType { kind name ofType { kind name ofType { kind name } } } } } } }
}`

// Schema sources.
const (
	SourceIntrospection = "introspection"
	SourceFile          = "file"
)

// Schema is a cached schema: introspection JSON, or SDL text from a file.
type Schema struct {
	Source    string    `json:"source"`
	Format    string    `json:"format"` // introspection or sdl
	Text      string    `json:"text"`
	FetchedAt time.Time `json:"fetchedAt"`
}

// Introspector runs the introspection query with a request's headers and
// auth, and returns the response body.
type Introspector func(collectionIdentifier string, relativePath string, requestJSON string) (string, error)

// Service is bound to the frontend as GraphQL.
type Service struct {
	database   *sql.DB
	introspect Introspector
	chooseFile func(title string) (string, error)
}

// NewService returns the GraphQL service.
func NewService(connection *sql.DB, introspect Introspector, chooseFile func(title string) (string, error)) *Service {
	return &Service{database: connection, introspect: introspect, chooseFile: chooseFile}
}

// Schema returns the cached schema of a URL, if any.
func (service *Service) Schema(collectionIdentifier string, url string) (*Schema, error) {
	var source, text, fetchedAt string
	err := service.database.QueryRow(`SELECT source, schema, fetched_at FROM graphql_schemas WHERE collection_identifier = ? AND url = ?`, collectionIdentifier, url).Scan(&source, &text, &fetchedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Schema{Source: source, Format: formatOf(text), Text: text, FetchedAt: database.ParseTime(fetchedAt)}, nil
}

func formatOf(text string) string {
	if strings.HasPrefix(strings.TrimSpace(text), "{") {
		return "introspection"
	}
	return "sdl"
}

// Introspect fetches the schema of a request's URL and caches it. The
// request is passed as JSON, as the window holds it.
func (service *Service) Introspect(collectionIdentifier string, relativePath string, url string, requestJSON string) (*Schema, error) {
	body, err := service.introspect(collectionIdentifier, relativePath, requestJSON)
	if err != nil {
		return nil, err
	}
	var response struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		return nil, failures.New(failures.KindInvalidInput, "The server did not answer the introspection query with JSON.")
	}
	if len(response.Data) == 0 || string(response.Data) == "null" {
		message := "The server returned no schema."
		if len(response.Errors) > 0 {
			message = "The server refused the introspection query: " + response.Errors[0].Message
		}
		return nil, failures.New(failures.KindInvalidInput, message)
	}
	return service.store(collectionIdentifier, url, SourceIntrospection, string(response.Data))
}

// LoadSchemaFile reads SDL (.graphql) or introspection JSON from a file
// the user picks, and caches it for the URL. It returns nil when the
// user cancelled.
func (service *Service) LoadSchemaFile(collectionIdentifier string, url string) (*Schema, error) {
	path, err := service.chooseFile("Choose a GraphQL schema (.graphql or .json)")
	if err != nil || path == "" {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(data))
	if strings.HasPrefix(text, "{") {
		var wrapped struct {
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal([]byte(text), &wrapped) == nil && len(wrapped.Data) > 0 {
			text = string(wrapped.Data)
		}
	}
	return service.store(collectionIdentifier, url, SourceFile, text)
}

func (service *Service) store(collectionIdentifier string, url string, source string, text string) (*Schema, error) {
	now := time.Now()
	_, err := service.database.Exec(`INSERT INTO graphql_schemas (collection_identifier, url, source, schema, fetched_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (collection_identifier, url) DO UPDATE SET source = excluded.source, schema = excluded.schema, fetched_at = excluded.fetched_at`,
		collectionIdentifier, url, source, text, database.FormatTime(now))
	if err != nil {
		return nil, err
	}
	return &Schema{Source: source, Format: formatOf(text), Text: text, FetchedAt: now}, nil
}

// Forget drops a cached schema.
func (service *Service) Forget(collectionIdentifier string, url string) error {
	_, err := service.database.Exec(`DELETE FROM graphql_schemas WHERE collection_identifier = ? AND url = ?`, collectionIdentifier, url)
	return err
}
