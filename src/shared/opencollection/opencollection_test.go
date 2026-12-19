package opencollection

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"rivet/src/domain"
)

// readTestdata reads a golden file.
func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// parse parses data or fails the test.
func parse(t *testing.T, data []byte) *Document {
	t.Helper()
	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, data)
	}
	return parsed
}

// encodeAndReadRequest writes a request into a new file and reads it back.
func encodeAndReadRequest(t *testing.T, request domain.Request) (domain.Request, []byte) {
	t.Helper()
	data, err := EncodeRequest(request, nil)
	if err != nil {
		t.Fatalf("EncodeRequest: %v", err)
	}
	return ReadRequest(parse(t, data), request.RelativePath), data
}

func pointer[Value any](value Value) *Value {
	return &value
}

func TestRequestRoundTripKeepsUnchangedFileByteForByte(t *testing.T) {
	for _, name := range []string{"create-order.yml", "graphql-query.yml", "form-and-params.yml"} {
		t.Run(name, func(t *testing.T) {
			original := readTestdata(t, name)
			parsed := parse(t, original)
			request := ReadRequest(parsed, "Orders/"+name)
			written, err := EncodeRequest(request, parsed)
			if err != nil {
				t.Fatalf("EncodeRequest: %v", err)
			}
			if !bytes.Equal(written, original) {
				t.Errorf("the file changed:\n--- original\n%s\n--- written\n%s", original, written)
			}
			// The document itself is left as it was.
			again, _ := EncodeRequest(request, parsed)
			if !bytes.Equal(again, original) {
				t.Errorf("a second save differs, so the first one changed the document")
			}
		})
	}

	// The sample request reads as the plan describes it.
	request := ReadRequest(parse(t, readTestdata(t, "create-order.yml")), "Orders/Create order.yml")
	if request.Name != "Create order" || request.Method != "POST" || request.URL != "{{baseUrl}}/v1/orders" || request.Sequence != 2 {
		t.Errorf("info and method: %+v", request)
	}
	if !reflect.DeepEqual(request.Tags, []string{"smoke"}) {
		t.Errorf("tags: %v", request.Tags)
	}
	wantHeaders := []domain.KeyValue{{Name: "X-Request-Id", Value: "{{$randomUUID}}"}, {Name: "X-Debug", Value: "1", Disabled: true}}
	if !reflect.DeepEqual(request.Headers, wantHeaders) {
		t.Errorf("headers: %+v", request.Headers)
	}
	if request.Body.Type != domain.BodyJSON || !strings.HasPrefix(request.Body.Text, "{\n  \"customerId\"") || !strings.HasSuffix(request.Body.Text, "}") {
		t.Errorf("body: %+v", request.Body)
	}
	if request.Auth.Mode != domain.AuthInherit {
		t.Errorf("auth: %+v", request.Auth)
	}
	if len(request.Variables.BeforeRequest) != 1 || request.Variables.BeforeRequest[0] != (domain.Variable{Name: "currency", Value: "USD", Type: domain.ValueString}) {
		t.Errorf("variables: %+v", request.Variables)
	}
	if !strings.Contains(request.Scripts.BeforeRequest, "X-Sent-At") || !strings.Contains(request.Scripts.AfterResponse, "orderId") || !strings.Contains(request.Scripts.Tests, "returns the new order") {
		t.Errorf("scripts: %+v", request.Scripts)
	}
	wantAssertions := []domain.Assertion{{Expression: "res.status", Operator: "eq", Value: "201"}, {Expression: "res.body.id", Operator: "matches", Value: "^ord_"}}
	if !reflect.DeepEqual(request.Assertions, wantAssertions) {
		t.Errorf("assertions: %+v", request.Assertions)
	}
	wantSettings := domain.RequestSettings{EncodeURL: pointer(true), FollowRedirects: pointer(true), MaximumRedirects: pointer(5)}
	if !reflect.DeepEqual(request.Settings, wantSettings) {
		t.Errorf("settings: %+v (a timeout of 0 inherits)", request.Settings)
	}
	if request.Docs != "Creates an order and stores its id in `orderId`." {
		t.Errorf("docs: %q", request.Docs)
	}

	header := ReadHeader(parse(t, readTestdata(t, "graphql-query.yml")), "List orders.yml")
	if !reflect.DeepEqual(header, Header{Name: "List orders", Type: domain.RequestGraphQL, Method: "POST", Sequence: 1, Tags: []string{}}) {
		t.Errorf("ReadHeader: %+v", header)
	}
}

func TestRequestSaveKeepsUnknownKeys(t *testing.T) {
	original := []byte(`# Written by Bruno
info:
  name: Get user
  type: http
  seq: 1

http:
  method: GET
  url: https://api.example.test/users/1 # the first user
  headers:
    - name: Accept
      value: application/json
      futureFlag: keep-me
  futureHTTPKey:
    nested: true
  auth: inherit

app:
  color: purple
  examples:
    - name: Saved
      status: 200
`)
	parsed := parse(t, original)
	request := ReadRequest(parsed, "Get user.yml")
	request.URL = "https://api.example.test/users/2"
	request.Headers[0].Value = "application/xml"
	request.Headers = append(request.Headers, domain.KeyValue{Name: "X-New", Value: "added"})
	written, err := EncodeRequest(request, parsed)
	if err != nil {
		t.Fatal(err)
	}
	text := string(written)
	for _, kept := range []string{
		"# Written by Bruno", "futureFlag: keep-me", "futureHTTPKey:\n    nested: true",
		"app:\n  color: purple\n  examples:\n    - name: Saved\n      status: 200", "# the first user",
	} {
		if !strings.Contains(text, kept) {
			t.Errorf("lost %q:\n%s", kept, text)
		}
	}
	reread := ReadRequest(parse(t, written), "Get user.yml")
	if reread.URL != request.URL || !reflect.DeepEqual(reread.Headers, request.Headers) {
		t.Errorf("changes not saved: %+v", reread)
	}
	// Key order stays: info, http, app.
	if strings.Index(text, "info:") > strings.Index(text, "http:") || strings.Index(text, "http:") > strings.Index(text, "app:") {
		t.Errorf("key order changed:\n%s", text)
	}
	// The original document is untouched by the save.
	if unchanged, _ := EncodeRequest(ReadRequest(parsed, "Get user.yml"), parsed); !bytes.Equal(unchanged, original) {
		t.Errorf("the original document was modified:\n%s", unchanged)
	}

	// An unknown request type keeps its block (WebSocket arrives later).
	socket := parse(t, []byte("info:\n  name: Live\n  type: ws\nws:\n  url: wss://example.test\n  message: hello\n"))
	socketRequest := ReadRequest(socket, "Live.yml")
	if socketRequest.Type != domain.RequestWebSocket || socketRequest.URL != "wss://example.test" {
		t.Errorf("ws request: %+v", socketRequest)
	}
	socketWritten, _ := EncodeRequest(socketRequest, socket)
	if !strings.Contains(string(socketWritten), "message: hello") {
		t.Errorf("ws block lost its keys:\n%s", socketWritten)
	}
}

func TestRequestBodies(t *testing.T) {
	cases := []struct {
		name        string
		requestType domain.RequestType
		body        domain.Body
	}{
		{"none", domain.RequestHTTP, domain.Body{Type: domain.BodyNone}},
		{"json", domain.RequestHTTP, domain.Body{Type: domain.BodyJSON, Text: "{\n  \"a\": 1\n}"}},
		{"json one line", domain.RequestHTTP, domain.Body{Type: domain.BodyJSON, Text: `{"a":1}`}},
		{"text with trailing spaces", domain.RequestHTTP, domain.Body{Type: domain.BodyText, Text: "line one  \nline two"}},
		{"text with leading newline", domain.RequestHTTP, domain.Body{Type: domain.BodyText, Text: "\nafter a blank line"}},
		{"xml", domain.RequestHTTP, domain.Body{Type: domain.BodyXML, Text: "<a>\n  <b/>\n</a>"}},
		{"sparql", domain.RequestHTTP, domain.Body{Type: domain.BodySPARQL, Text: "SELECT * WHERE { ?s ?p ?o }"}},
		{"form-urlencoded", domain.RequestHTTP, domain.Body{Type: domain.BodyFormURLEncoded, Form: []domain.FormField{
			{KeyValue: domain.KeyValue{Name: "grant", Value: "client_credentials"}, Kind: domain.FieldText},
			{KeyValue: domain.KeyValue{Name: "off", Value: "1", Disabled: true, Description: "unused"}, Kind: domain.FieldText},
		}}},
		{"empty form", domain.RequestHTTP, domain.Body{Type: domain.BodyFormURLEncoded, Form: []domain.FormField{}}},
		{"multipart", domain.RequestHTTP, domain.Body{Type: domain.BodyMultipartForm, Form: []domain.FormField{
			{KeyValue: domain.KeyValue{Name: "title", Value: "A"}, Kind: domain.FieldText},
			{KeyValue: domain.KeyValue{Name: "one"}, Kind: domain.FieldFile, Files: []string{"./a.png"}, ContentType: "image/png"},
			{KeyValue: domain.KeyValue{Name: "many"}, Kind: domain.FieldFile, Files: []string{"./a.png", "./b.png"}},
		}}},
		{"binary file", domain.RequestHTTP, domain.Body{Type: domain.BodyBinaryFile, File: &domain.BodyFile{Path: "./data.bin", ContentType: "application/octet-stream"}}},
		{"graphql request", domain.RequestGraphQL, domain.Body{Type: domain.BodyGraphQL, Query: "{ me { id } }", Variables: `{"a":1}`}},
		{"graphql body in http", domain.RequestHTTP, domain.Body{Type: domain.BodyGraphQL}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := domain.Request{Name: "Body", Type: testCase.requestType, Method: "POST", URL: "https://example.test", Body: testCase.body}
			got, data := encodeAndReadRequest(t, request)
			if !reflect.DeepEqual(got.Body, testCase.body) {
				t.Errorf("body:\n got %+v\nwant %+v\n%s", got.Body, testCase.body, data)
			}
		})
	}

	// Multi-line text is written as block text.
	_, data := encodeAndReadRequest(t, domain.Request{Name: "Block", Method: "POST", URL: "u", Body: domain.Body{Type: domain.BodyJSON, Text: "{\n  \"a\": 1\n}"}})
	if !strings.Contains(string(data), "data: |-\n") {
		t.Errorf("multi-line body not written as block text:\n%s", data)
	}

	// A file body written by Bruno as a list picks the selected entry.
	listed := parse(t, []byte(`info:
  name: Upload
http:
  method: POST
  url: u
  body:
    type: file
    data:
      - filePath: ./first.bin
      - filePath: ./second.bin
        contentType: text/plain
        selected: true
`))
	if file := ReadRequest(listed, "Upload.yml").Body.File; file == nil || *file != (domain.BodyFile{Path: "./second.bin", ContentType: "text/plain"}) {
		t.Errorf("selected file: %+v", file)
	}
	// An unknown body type reads as none.
	unknown := parse(t, []byte("http:\n  url: u\n  body:\n    type: protobuf\n"))
	if body := ReadRequest(unknown, "x.yml").Body; body.Type != domain.BodyNone {
		t.Errorf("unknown body type: %+v", body)
	}
}

func TestAuthModes(t *testing.T) {
	oauth := &domain.OAuth2Auth{
		GrantType: domain.GrantAuthorizationCode, CallbackURL: "http://localhost:8080/callback",
		AuthorizationURL: "https://id.example.test/authorize", AccessTokenURL: "https://id.example.test/token",
		RefreshTokenURL: "https://id.example.test/refresh", ClientID: "client", ClientSecret: "{{clientSecret}}",
		Scope: "read write", State: "xyz", UsePKCE: true, CredentialsPlacement: "basic_auth_header",
		TokenIdentifier: "mine", TokenSource: "id_token", TokenPlacement: "url", TokenHeaderPrefix: "Token",
		TokenQueryKey: "token", AutoFetch: false, AutoRefresh: true,
		AdditionalParameters: domain.OAuth2Parameters{
			Authorization: []domain.OAuth2Parameter{{Name: "audience", Value: "api", SendIn: "queryparams"}},
			Token:         []domain.OAuth2Parameter{{Name: "resource", Value: "r", SendIn: "body", Disabled: true}},
			Refresh:       []domain.OAuth2Parameter{},
		},
	}
	defaultOAuth := &domain.OAuth2Auth{
		GrantType: domain.GrantClientCredentials, AccessTokenURL: "https://id.example.test/token", ClientID: "client",
		CredentialsPlacement: "body", TokenIdentifier: "credentials", TokenSource: "access_token", TokenPlacement: "header",
		TokenHeaderPrefix: "Bearer", TokenQueryKey: "access_token", AutoFetch: true,
		AdditionalParameters: domain.OAuth2Parameters{Authorization: []domain.OAuth2Parameter{}, Token: []domain.OAuth2Parameter{}, Refresh: []domain.OAuth2Parameter{}},
	}
	cases := []struct {
		name string
		auth domain.Auth
	}{
		{"inherit", domain.Auth{Mode: domain.AuthInherit}},
		{"none", domain.Auth{Mode: domain.AuthNone}},
		{"basic", domain.Auth{Mode: domain.AuthBasic, Basic: &domain.BasicAuth{Username: "ada", Password: "{{password}}"}}},
		{"bearer", domain.Auth{Mode: domain.AuthBearer, Bearer: &domain.BearerAuth{Token: "{{token}}"}}},
		{"api key in header", domain.Auth{Mode: domain.AuthAPIKey, APIKey: &domain.APIKeyAuth{Key: "X-Api-Key", Value: "k", Placement: domain.PlacementHeader}}},
		{"api key in query", domain.Auth{Mode: domain.AuthAPIKey, APIKey: &domain.APIKeyAuth{Key: "api_key", Value: "k", Placement: domain.PlacementQuery}}},
		{"digest", domain.Auth{Mode: domain.AuthDigest, Digest: &domain.BasicAuth{Username: "Mufasa", Password: "Circle of Life"}}},
		{"wsse", domain.Auth{Mode: domain.AuthWSSE, WSSE: &domain.BasicAuth{Username: "bob", Password: "pw"}}},
		{"aws", domain.Auth{Mode: domain.AuthAWS, AWS: &domain.AWSAuth{AccessKeyID: "AKID", SecretAccessKey: "secret", SessionToken: "token", Service: "s3", Region: "eu-west-1", ProfileName: "work"}}},
		{"ntlm", domain.Auth{Mode: domain.AuthNTLM, NTLM: &domain.NTLMAuth{Username: "user", Password: "pw", Domain: "CORP"}}},
		{"oauth2", domain.Auth{Mode: domain.AuthOAuth2, OAuth2: oauth}},
		{"oauth2 defaults", domain.Auth{Mode: domain.AuthOAuth2, OAuth2: defaultOAuth}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, data := encodeAndReadRequest(t, domain.Request{Name: "Auth", Method: "GET", URL: "u", Auth: testCase.auth})
			if !reflect.DeepEqual(got.Auth, testCase.auth) {
				t.Errorf("auth:\n got %+v\nwant %+v\n%s", got.Auth, testCase.auth, data)
			}
		})
	}

	// Defaults are not written out.
	_, data := encodeAndReadRequest(t, domain.Request{Name: "Auth", URL: "u", Auth: domain.Auth{Mode: domain.AuthOAuth2, OAuth2: defaultOAuth}})
	for _, absent := range []string{"tokenHeaderPrefix", "credentialsPlacement", "autoFetchToken", "additionalParameters"} {
		if strings.Contains(string(data), absent) {
			t.Errorf("default %s was written:\n%s", absent, data)
		}
	}
	_, data = encodeAndReadRequest(t, domain.Request{Name: "Auth", URL: "u"})
	if !strings.Contains(string(data), "auth: inherit") {
		t.Errorf("no auth should be written as inherit:\n%s", data)
	}

	// Older and missing forms.
	readAuthFrom := func(auth string) domain.Auth {
		return ReadRequest(parse(t, []byte("http:\n  url: u\n"+auth)), "x.yml").Auth
	}
	if got := readAuthFrom(""); got.Mode != domain.AuthInherit {
		t.Errorf("missing auth: %+v", got)
	}
	if got := readAuthFrom("  auth:\n    grantType: password\n    type: oauth2\n"); got.OAuth2 == nil || got.OAuth2.GrantType != domain.GrantPassword {
		t.Errorf("grantType key: %+v", got)
	}
	if got := readAuthFrom("  auth:\n    type: apikey\n    key: k\n"); got.APIKey == nil || got.APIKey.Placement != domain.PlacementHeader {
		t.Errorf("api key placement default: %+v", got)
	}
	if got := readAuthFrom("  auth:\n    username: x\n"); got.Mode != domain.AuthInherit {
		t.Errorf("auth without a type: %+v", got)
	}

	// Switching modes drops the old mode's fields.
	parsed := parse(t, []byte("http:\n  url: u\n  auth:\n    type: basic\n    username: old\n    password: old\n"))
	request := ReadRequest(parsed, "x.yml")
	request.Auth = domain.Auth{Mode: domain.AuthBearer, Bearer: &domain.BearerAuth{Token: "t"}}
	written, _ := EncodeRequest(request, parsed)
	if strings.Contains(string(written), "username") {
		t.Errorf("old fields kept after a mode change:\n%s", written)
	}
}

func TestQuotesStringsThatLookLikeOtherTypes(t *testing.T) {
	values := []string{"200", "true", "false", "1.0", "null", "~", "0x1F", "1e3", "-5", ""}
	headers := []domain.KeyValue{}
	for _, value := range values {
		headers = append(headers, domain.KeyValue{Name: "X-" + value, Value: value})
	}
	request := domain.Request{
		Name: "123", Method: "GET", URL: "u", Headers: headers,
		Assertions: []domain.Assertion{{Expression: "res.status", Operator: "eq", Value: "201"}},
		Variables:  domain.Variables{BeforeRequest: []domain.Variable{{Name: "flag", Value: "yes"}}},
	}
	got, data := encodeAndReadRequest(t, request)
	text := string(data)
	for _, value := range []string{"200", "true", "false", "1.0", "null", "~", "0x1F", "1e3", "-5"} {
		if !strings.Contains(text, `value: "`+value+`"`) && !strings.Contains(text, `value: '`+value+`'`) {
			t.Errorf("%s is not quoted:\n%s", value, text)
		}
	}
	if !strings.Contains(text, `name: "123"`) || !strings.Contains(text, `value: "201"`) {
		t.Errorf("name or assertion not quoted:\n%s", text)
	}
	if !reflect.DeepEqual(got.Headers, headers) || got.Name != "123" || got.Assertions[0].Value != "201" || got.Variables.BeforeRequest[0].Value != "yes" {
		t.Errorf("values did not come back as strings: %+v", got)
	}
	// Plain words are not quoted.
	if strings.Contains(text, `"GET"`) || strings.Contains(text, `"res.status"`) {
		t.Errorf("plain strings were quoted:\n%s", text)
	}
}

func TestFolderAndCollectionDefaults(t *testing.T) {
	defaults := domain.Defaults{
		Headers: []domain.KeyValue{{Name: "X-Team", Value: "orders"}},
		Auth:    domain.Auth{Mode: domain.AuthBearer, Bearer: &domain.BearerAuth{Token: "{{token}}"}},
		Variables: domain.Variables{
			BeforeRequest: []domain.Variable{{Name: "limit", Value: "10", Type: domain.ValueNumber}},
			FromResponse:  []domain.Variable{{Name: "orderId", Value: "res.body.id", Type: domain.ValueString, Local: true}},
		},
		Scripts:    domain.Scripts{BeforeRequest: "console.log(1);", Tests: "test(\"ok\", function () {});"},
		Tags:       []string{"smoke"},
		Docs:       "Line one\nLine two",
		Assertions: []domain.Assertion{{Expression: "res.status", Operator: "eq", Value: "200"}},
	}

	// Folder.
	folder := domain.Folder{RelativePath: "Orders", Name: "Orders", Sequence: 2, Defaults: defaults}
	data, err := EncodeFolder(folder, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := ReadFolder(parse(t, data), "Orders"); !reflect.DeepEqual(got, folder) {
		t.Errorf("folder:\n got %+v\nwant %+v\n%s", got, folder, data)
	}
	sample := readTestdata(t, "folder.yml")
	parsedFolder := parse(t, sample)
	readFolder := ReadFolder(parsedFolder, "Orders")
	if readFolder.Name != "Orders" || readFolder.Sequence != 2 || readFolder.Defaults.Auth.Mode != domain.AuthInherit {
		t.Errorf("sample folder: %+v", readFolder)
	}
	if written, _ := EncodeFolder(readFolder, parsedFolder); !bytes.Equal(written, sample) {
		t.Errorf("sample folder changed:\n%s", written)
	}
	// A folder without folder.yml is named after its directory.
	if got := ReadFolder(NewDocument(), "Orders/Archived"); got.Name != "Archived" {
		t.Errorf("folder name from path: %q", got.Name)
	}
	// Variables written directly in the request block are read, and moved
	// into its runtime block on save.
	flat := parse(t, []byte("info:\n  name: Flat\nrequest:\n  variables:\n    - name: a\n      value: b\n"))
	flatFolder := ReadFolder(flat, "Flat")
	if len(flatFolder.Defaults.Variables.BeforeRequest) != 1 || flatFolder.Defaults.Variables.BeforeRequest[0].Value != "b" {
		t.Errorf("flat variables: %+v", flatFolder.Defaults.Variables)
	}
	flatWritten, _ := EncodeFolder(flatFolder, flat)
	if !strings.Contains(string(flatWritten), "runtime:\n    variables:") {
		t.Errorf("flat variables not moved into runtime:\n%s", flatWritten)
	}
	if again := ReadFolder(parse(t, flatWritten), "Flat"); !reflect.DeepEqual(again.Defaults.Variables, flatFolder.Defaults.Variables) {
		t.Errorf("flat variables lost: %+v", again.Defaults.Variables)
	}

	// Collection.
	defaults.Tags = []string{}
	collection := domain.Collection{
		Name: "Orders API", Defaults: defaults, DefaultEnvironment: "Staging", ScriptFlow: domain.ScriptFlowSequential,
		Ignore:  []string{"node_modules", ".git", "dist"},
		Presets: domain.Presets{RequestType: domain.RequestGraphQL, BaseURL: "https://api.example.test"},
		Proxy:   &domain.ProxyOverride{Mode: "manual", Protocol: "socks5", Host: "proxy.test", Port: 1080, Username: "me", Bypass: "localhost"},
		ClientCertificates: []domain.ClientCertificate{
			{Identifier: "collection-0", HostPattern: "*.example.test", Kind: "pem", CertificatePath: "cert.pem", KeyPath: "key.pem", Enabled: true},
			{Identifier: "collection-1", HostPattern: "other.test:8443", Kind: "pfx", PFXPath: "client.pfx", Enabled: false},
		},
	}
	data, err = EncodeCollection(collection, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "opencollection: "+CurrentVersion+"\n") {
		t.Errorf("a new collection starts with its version:\n%s", data)
	}
	if got := ReadCollection(parse(t, data)); !reflect.DeepEqual(got, collection) {
		t.Errorf("collection:\n got %+v\nwant %+v\n%s", got, collection, data)
	}

	sample = readTestdata(t, "opencollection.yml")
	parsedCollection := parse(t, sample)
	readCollection := ReadCollection(parsedCollection)
	if readCollection.Name != "Orders API" || readCollection.DefaultEnvironment != "Staging" || readCollection.ScriptFlow != domain.ScriptFlowSandwich ||
		!reflect.DeepEqual(readCollection.Ignore, []string{"node_modules", ".git"}) || readCollection.Presets.RequestType != domain.RequestHTTP ||
		readCollection.Proxy != nil || readCollection.ReadOnly || readCollection.Defaults.Auth.Mode != domain.AuthInherit {
		t.Errorf("sample collection: %+v", readCollection)
	}
	if written, _ := EncodeCollection(readCollection, parsedCollection); !bytes.Equal(written, sample) {
		t.Errorf("sample collection changed:\n%s", written)
	}
	// Without an ignore list the default one applies.
	if got := ReadCollection(parse(t, []byte("opencollection: 1.0.0\ninfo:\n  name: X\n"))); !reflect.DeepEqual(got.Ignore, DefaultIgnore) {
		t.Errorf("default ignore: %v", got.Ignore)
	}
}

func TestEnvironmentNeverWritesSecretValues(t *testing.T) {
	environment := domain.Environment{
		Name: "Staging", Extends: "Base", Color: "#62a8f5",
		Variables: []domain.EnvironmentVariable{
			{Name: "baseUrl", Value: "https://staging.test", Type: domain.ValueString},
			{Name: "clientSecret", Value: "super-secret-value", Type: domain.ValueString, Secret: true},
			{Name: "retries", Value: "3", Type: domain.ValueNumber, Description: "How often", Disabled: true},
		},
	}
	data, err := EncodeEnvironment(environment, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "super-secret-value") {
		t.Fatalf("a secret value was written:\n%s", data)
	}
	got := ReadEnvironment(parse(t, data), "fallback")
	want := environment
	want.Variables = append([]domain.EnvironmentVariable{}, environment.Variables...)
	want.Variables[1].Value = ""
	if !reflect.DeepEqual(got, want) {
		t.Errorf("environment:\n got %+v\nwant %+v\n%s", got, want, data)
	}
	// Environment files have no blank lines.
	if strings.Contains(string(data), "\n\n") {
		t.Errorf("blank line in a new environment file:\n%s", data)
	}

	// A value left in the file for a variable now secret is removed.
	parsed := parse(t, []byte("name: Old\nvariables:\n  - name: token\n    value: leaked\n"))
	old := ReadEnvironment(parsed, "Old")
	old.Variables[0].Secret = true
	written, _ := EncodeEnvironment(old, parsed)
	if strings.Contains(string(written), "leaked") || !strings.Contains(string(written), "secret: true") {
		t.Errorf("secret value kept:\n%s", written)
	}

	// The sample environment round-trips byte for byte.
	sample := readTestdata(t, "staging.yml")
	parsedSample := parse(t, sample)
	readSample := ReadEnvironment(parsedSample, "staging")
	if readSample.Name != "Staging" || readSample.Extends != "Base" || len(readSample.Variables) != 3 || !readSample.Variables[2].Secret {
		t.Errorf("sample environment: %+v", readSample)
	}
	if written, _ := EncodeEnvironment(readSample, parsedSample); !bytes.Equal(written, sample) {
		t.Errorf("sample environment changed:\n%s", written)
	}
	// The name falls back to the file name.
	if got := ReadEnvironment(NewDocument(), "Local"); got.Name != "Local" || got.Variables == nil {
		t.Errorf("fallback name: %+v", got)
	}
}

func TestKeepsWindowsLineEndings(t *testing.T) {
	original := []byte(strings.ReplaceAll(string(readTestdata(t, "create-order.yml")), "\n", "\r\n"))
	parsed := parse(t, original)
	request := ReadRequest(parsed, "Create order.yml")
	if strings.Contains(request.Body.Text, "\r") || strings.Contains(request.Scripts.Tests, "\r") {
		t.Errorf("carriage returns leaked into values")
	}
	written, err := EncodeRequest(request, parsed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(written, original) {
		t.Errorf("CRLF file changed:\n%q", written)
	}

	request.URL = "https://changed.test"
	request.Docs = "Two\nlines"
	written, _ = EncodeRequest(request, parsed)
	if lone := bytes.Count(written, []byte("\n")) - bytes.Count(written, []byte("\r\n")); lone != 0 {
		t.Errorf("%d lines end with a bare \\n after a change", lone)
	}
	if got := ReadRequest(parse(t, written), "x.yml"); got.URL != "https://changed.test" || got.Docs != "Two\nlines" {
		t.Errorf("change lost: %+v", got)
	}

	// New files use \n.
	fresh, _ := EncodeRequest(domain.Request{Name: "New", URL: "u"}, nil)
	if bytes.Contains(fresh, []byte("\r")) {
		t.Errorf("a new file has CRLF: %q", fresh)
	}
}

func TestNewerMajorVersionIsReadOnly(t *testing.T) {
	cases := map[string]bool{
		"opencollection: 1.0.0\n":    false,
		"opencollection: 1.4.2\n":    false,
		"opencollection: 2.0.0\n":    true,
		"opencollection: \"10\"\n":   true,
		"info:\n  name: Unknown\n":   false,
		"opencollection: next\n":     false,
		"opencollection: 0.9.0\n":    false,
		"opencollection: 3.0-rc\n":   true,
		"opencollection: \" 2.1\"\n": true,
	}
	for content, readOnly := range cases {
		if got := ReadCollection(parse(t, []byte(content))).ReadOnly; got != readOnly {
			t.Errorf("%q: read-only %v, want %v", content, got, readOnly)
		}
	}
	versions := map[string]int{"1.0.0": 1, "12.3": 12, "": 0, "v2": 0, " 3.1 ": 3}
	for version, major := range versions {
		if got := MajorVersion(version); got != major {
			t.Errorf("MajorVersion(%q) = %d, want %d", version, got, major)
		}
	}
	if SupportedMajorVersion != MajorVersion(CurrentVersion) {
		t.Errorf("the version written is not the supported one")
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := Parse([]byte("info: [unclosed\n")); err == nil || strings.HasPrefix(err.Error(), "yaml: ") {
		t.Errorf("bad YAML: %v", err)
	}
	if _, err := Parse([]byte("- a\n- b\n")); err == nil {
		t.Errorf("a list at the top should fail")
	}
	if parsed, err := Parse([]byte("  \n")); err != nil || parsed == nil {
		t.Errorf("an empty file is an empty document: %v", err)
	}
}
