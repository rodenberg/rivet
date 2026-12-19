package graphql

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rivet/src/shared/database"
	"rivet/src/shared/failures"
)

const (
	testCollection = "collection-one"
	testPath       = "requests/query.json"
	testRequest    = `{"method":"POST","url":"http://localhost/graphql"}`
)

const introspectionAnswer = `{"data":{"__schema":{"queryType":{"name":"Query"},"types":[{"kind":"OBJECT","name":"Query"}]}}}`

// openTestDatabase opens a migrated in-memory database closed at the end of the test.
func openTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	connection, err := database.OpenInMemory()
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { connection.Close() })
	return connection
}

// serverIntrospector posts the introspection query to a local test server,
// as the sending pipeline would, and returns the body.
func serverIntrospector(t *testing.T, address string) Introspector {
	return func(collectionIdentifier string, relativePath string, requestJSON string) (string, error) {
		response, err := http.Post(address, "application/json", strings.NewReader(`{"query":"`+strings.ReplaceAll(IntrospectionQuery, "\n", " ")+`"}`))
		if err != nil {
			return "", err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		return string(body), err
	}
}

// answeringServer starts a local GraphQL server answering every query with body.
func answeringServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		received, _ := io.ReadAll(request.Body)
		if request.Method != http.MethodPost || !strings.Contains(string(received), "__schema") {
			http.Error(writer, "expected the introspection query", http.StatusBadRequest)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		io.WriteString(writer, body)
	}))
	t.Cleanup(server.Close)
	return server
}

func noFileChooser(title string) (string, error) { return "", nil }

func TestIntrospectStoresTheSchema(t *testing.T) {
	connection := openTestDatabase(t)
	server := answeringServer(t, introspectionAnswer)
	service := NewService(connection, serverIntrospector(t, server.URL), noFileChooser)

	schema, err := service.Introspect(testCollection, testPath, server.URL, testRequest)
	if err != nil {
		t.Fatalf("introspect: %v", err)
	}
	if schema.Source != SourceIntrospection || schema.Format != "introspection" {
		t.Errorf("source %q format %q, want introspection for both", schema.Source, schema.Format)
	}
	if !strings.Contains(schema.Text, `"__schema"`) || strings.Contains(schema.Text, `"data"`) {
		t.Errorf("the schema should be the data member only, got %s", schema.Text)
	}

	cached, err := service.Schema(testCollection, server.URL)
	if err != nil || cached == nil {
		t.Fatalf("cached schema: %v %v", cached, err)
	}
	if cached.Text != schema.Text || cached.Source != SourceIntrospection || cached.FetchedAt.IsZero() {
		t.Errorf("cached schema differs: %+v", cached)
	}

	other, err := service.Schema("another-collection", server.URL)
	if err != nil || other != nil {
		t.Errorf("schemas are kept per collection, got %+v %v", other, err)
	}

	if err := service.Forget(testCollection, server.URL); err != nil {
		t.Fatalf("forget: %v", err)
	}
	if forgotten, _ := service.Schema(testCollection, server.URL); forgotten != nil {
		t.Errorf("schema still cached after forget: %+v", forgotten)
	}
}

func TestIntrospectionErrorsAreReported(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		message string
	}{
		{"refused", `{"data":null,"errors":[{"message":"introspection is disabled"}]}`, "introspection is disabled"},
		{"no schema", `{"data":null}`, "no schema"},
		{"not JSON", `<html>gateway</html>`, "JSON"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			connection := openTestDatabase(t)
			server := answeringServer(t, testCase.body)
			service := NewService(connection, serverIntrospector(t, server.URL), noFileChooser)

			schema, err := service.Introspect(testCollection, testPath, server.URL, testRequest)
			if err == nil {
				t.Fatalf("want an error, got schema %+v", schema)
			}
			var failure *failures.Failure
			if !errors.As(err, &failure) || failure.Kind != failures.KindInvalidInput {
				t.Fatalf("want an invalid input failure, got %v", err)
			}
			if !strings.Contains(failure.Message, testCase.message) {
				t.Errorf("message %q should mention %q", failure.Message, testCase.message)
			}
			if cached, _ := service.Schema(testCollection, server.URL); cached != nil {
				t.Errorf("nothing should be cached, got %+v", cached)
			}
		})
	}

	t.Run("transport failure", func(t *testing.T) {
		connection := openTestDatabase(t)
		sent := errors.New("connection refused")
		service := NewService(connection, func(string, string, string) (string, error) { return "", sent }, noFileChooser)
		if _, err := service.Introspect(testCollection, testPath, "http://localhost:1", testRequest); !errors.Is(err, sent) {
			t.Errorf("want the introspector error, got %v", err)
		}
	})
}

func TestLoadSchemaFileReadsSDLAndIntrospectionJSON(t *testing.T) {
	folder := t.TempDir()
	sdlPath := filepath.Join(folder, "schema.graphql")
	jsonPath := filepath.Join(folder, "schema.json")
	if err := os.WriteFile(sdlPath, []byte("\ntype Query { hello: String }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonPath, []byte(introspectionAnswer), 0o600); err != nil {
		t.Fatal(err)
	}
	connection := openTestDatabase(t)
	chosen := sdlPath
	service := NewService(connection, nil, func(string) (string, error) { return chosen, nil })

	schema, err := service.LoadSchemaFile(testCollection, "http://localhost/graphql")
	if err != nil {
		t.Fatalf("load SDL: %v", err)
	}
	if schema.Source != SourceFile || schema.Format != "sdl" || schema.Text != "type Query { hello: String }" {
		t.Errorf("unexpected SDL schema: %+v", schema)
	}

	chosen = jsonPath
	schema, err = service.LoadSchemaFile(testCollection, "http://localhost/graphql")
	if err != nil {
		t.Fatalf("load JSON: %v", err)
	}
	if schema.Format != "introspection" || strings.Contains(schema.Text, `"data"`) {
		t.Errorf("the data wrapper should be removed: %+v", schema)
	}
	cached, _ := service.Schema(testCollection, "http://localhost/graphql")
	if cached == nil || cached.Text != schema.Text {
		t.Errorf("the second load should replace the first, got %+v", cached)
	}

	chosen = ""
	if schema, err := service.LoadSchemaFile(testCollection, "http://localhost/graphql"); schema != nil || err != nil {
		t.Errorf("cancelling should return nothing, got %+v %v", schema, err)
	}
}
