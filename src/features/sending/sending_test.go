package sending

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rivet/src/domain"
	"rivet/src/shared/failures"
	"rivet/src/shared/interpolation"
)

func pathParameter(name string, value string) domain.Parameter {
	return domain.Parameter{KeyValue: domain.KeyValue{Name: name, Value: value}, Kind: domain.ParameterPath}
}

func TestBuildURLAddsSchemeAndFillsPathParameters(t *testing.T) {
	cases := []struct {
		name       string
		raw        string
		parameters []domain.Parameter
		want       string
	}{
		{"adds http", "api.test/users", nil, "http://api.test/users"},
		{"keeps https", "  https://api.test/users  ", nil, "https://api.test/users"},
		{"keeps other schemes", "ws://api.test/socket", nil, "ws://api.test/socket"},
		{"fills path parameters", "api.test/users/:id/posts/:postId?x=1#top", []domain.Parameter{pathParameter("id", "42"), pathParameter("postId", "7")}, "http://api.test/users/42/posts/7?x=1#top"},
		{"leaves empty parameters", "api.test/users/:id/posts/:postId", []domain.Parameter{pathParameter("id", "42"), pathParameter("postId", "")}, "http://api.test/users/42/posts/:postId"},
		{"ignores query parameters", "api.test/users/:id", []domain.Parameter{{KeyValue: domain.KeyValue{Name: "id", Value: "9"}, Kind: domain.ParameterQuery}}, "http://api.test/users/:id"},
		{"escapes a parameter value", "api.test/files/:name", []domain.Parameter{pathParameter("name", "a/b c")}, "http://api.test/files/a%2Fb%20c"},
		{"keeps the port", "localhost:8080/:id", []domain.Parameter{pathParameter("id", "1")}, "http://localhost:8080/1"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := buildURL(testCase.raw, testCase.parameters, true)
			if err != nil || got != testCase.want {
				t.Fatalf("buildURL(%q) = %q, %v; want %q", testCase.raw, got, err, testCase.want)
			}
		})
	}
	if _, err := buildURL("   ", nil, true); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("an empty URL: error = %v", err)
	}
	if names := PathParameterNames("https://api.test/users/:id/posts/:post_id?filter=:notThis"); strings.Join(names, ",") != "id,post_id" {
		t.Fatalf("path parameter names = %v", names)
	}
	if names := PathParameterNames("api.test"); len(names) != 0 {
		t.Fatalf("names of a bare host = %v", names)
	}
}

func TestBuildURLEncoding(t *testing.T) {
	cases := []struct {
		name   string
		raw    string
		encode bool
		want   string
	}{
		{"encodes spaces", "http://api.test/a b?q=hello world", true, "http://api.test/a%20b?q=hello%20world"},
		{"keeps escapes", "http://api.test/a%20b?q=%2F", true, "http://api.test/a%20b?q=%2F"},
		{"keeps reserved characters", "http://api.test/a:b@c/d?x=1&y=$z,(w)", true, "http://api.test/a:b@c/d?x=1&y=$z,(w)"},
		{"encodes braces", "http://api.test/{{name}}", true, "http://api.test/%7B%7Bname%7D%7D"},
		{"encodes unicode", "http://api.test/café?name=é", true, "http://api.test/caf%C3%A9?name=%C3%A9"},
		{"encodes the fragment", "http://api.test/a#b c", true, "http://api.test/a#b%20c"},
		{"leaves the URL when off", "http://api.test/a b?q=hello world", false, "http://api.test/a b?q=hello world"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := buildURL(testCase.raw, nil, testCase.encode)
			if err != nil || got != testCase.want {
				t.Fatalf("buildURL(%q, %v) = %q, %v; want %q", testCase.raw, testCase.encode, got, err, testCase.want)
			}
		})
	}
	if _, err := buildURL("http://api.test:port/", nil, true); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("an invalid URL: error = %v", err)
	}
	if got := encodePart("100%", pathAllowed); got != "100%25" {
		t.Fatalf("a lone percent = %q", got)
	}
}

func TestAssembleHeadersOverridesAndRemoves(t *testing.T) {
	context := RequestContext{
		Collection: domain.Collection{Defaults: domain.Defaults{Headers: []domain.KeyValue{
			{Name: "X-Team", Value: "collection"},
			{Name: "Accept", Value: "application/json"},
			{Name: "X-Off", Value: "off", Disabled: true},
		}}},
		Folders: []domain.Folder{{Name: "users", Defaults: domain.Defaults{Headers: []domain.KeyValue{{Name: "x-team", Value: "folder"}}}}},
	}
	base := append(defaultHeaders(NetworkSettings{SendNoCache: true}, "1.0"), inheritedHeaders(context)...)
	own := []domain.KeyValue{
		{Name: "user-agent", Disabled: true},
		{Name: "X-Multi", Value: "1"},
		{Name: "x-multi", Value: "2"},
		{Name: "X-Team", Value: "request"},
		{Name: "  ", Value: "skipped"},
		{Name: "Cache-Control", Disabled: true},
		{Name: "X-Multi", Value: "3", Disabled: true},
	}
	got := assembleHeaders(base, own)
	want := []SourcedHeader{
		{Name: "Accept", Value: "application/json", Source: sourceCollection},
		{Name: "Accept-Encoding", Value: acceptEncoding, Source: sourceDefault},
		{Name: "X-Multi", Value: "1", Source: sourceRequest},
		{Name: "x-multi", Value: "2", Source: sourceRequest},
		{Name: "X-Team", Value: "request", Source: sourceRequest},
	}
	if len(got) != len(want) {
		t.Fatalf("headers = %+v, want %+v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("header %d = %+v, want %+v", index, got[index], want[index])
		}
	}

	defaults := defaultHeaders(NetworkSettings{UserAgent: "Custom/1"}, "1.0")
	if defaults[0].Value != "Custom/1" || hasHeader(defaults, "Cache-Control") {
		t.Fatalf("defaults = %+v", defaults)
	}
	if defaults := defaultHeaders(NetworkSettings{}, "2.3"); defaults[0].Value != "rivet/2.3" {
		t.Fatalf("default user agent = %+v", defaults[0])
	}
	if inherited := inheritedHeaders(context); len(inherited) != 3 || inherited[2].Source != "folder users" {
		t.Fatalf("inherited = %+v", inherited)
	}
	replaced := setHeader([]SourcedHeader{{Name: "Authorization", Value: "old"}}, SourcedHeader{Name: "authorization", Value: "new"})
	if len(replaced) != 1 || replaced[0].Value != "new" {
		t.Fatalf("setHeader = %+v", replaced)
	}
}

func TestEffectiveAuthInheritance(t *testing.T) {
	bearer := func(token string) domain.Auth {
		return domain.Auth{Mode: domain.AuthBearer, Bearer: &domain.BearerAuth{Token: token}}
	}
	context := RequestContext{
		Collection: domain.Collection{Name: "Pets", Defaults: domain.Defaults{Auth: bearer("collection")}},
		Folders: []domain.Folder{
			{Name: "outer", Defaults: domain.Defaults{Auth: bearer("outer")}},
			{Name: "inner", Defaults: domain.Defaults{Auth: domain.Auth{Mode: domain.AuthInherit}}},
		},
	}
	cases := []struct {
		name    string
		request domain.Auth
		context RequestContext
		token   string
		mode    domain.AuthMode
		source  string
	}{
		{"own auth", bearer("own"), context, "own", domain.AuthBearer, "request"},
		{"own none", domain.Auth{Mode: domain.AuthNone}, context, "", domain.AuthNone, "request"},
		{"nearest folder that sets one", domain.Auth{Mode: domain.AuthInherit}, context, "outer", domain.AuthBearer, "folder outer"},
		{"empty mode inherits", domain.Auth{}, context, "outer", domain.AuthBearer, "folder outer"},
		{"collection", domain.Auth{Mode: domain.AuthInherit}, RequestContext{Collection: context.Collection, Folders: context.Folders[1:]}, "collection", domain.AuthBearer, "collection Pets"},
		{"nothing", domain.Auth{Mode: domain.AuthInherit}, RequestContext{}, "", domain.AuthNone, ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			auth, source := effectiveAuth(domain.Request{Auth: testCase.request}, testCase.context)
			token := ""
			if auth.Bearer != nil {
				token = auth.Bearer.Token
			}
			if auth.Mode != testCase.mode || token != testCase.token || source != testCase.source {
				t.Fatalf("auth = %s %q from %q; want %s %q from %q", auth.Mode, token, source, testCase.mode, testCase.token, testCase.source)
			}
		})
	}

	fixture := newHarness(t)
	fixture.collections.contexts["outer/inner"] = context
	inherited, err := fixture.service.InheritedAuth(testCollection, "outer/inner/Get.yml")
	if err != nil || inherited.Mode != domain.AuthBearer || inherited.Source != "folder outer" {
		t.Fatalf("InheritedAuth = %+v, %v", inherited, err)
	}
	if inherited, _ := fixture.service.InheritedAuth("", ""); inherited.Mode != domain.AuthNone {
		t.Fatalf("scratch InheritedAuth = %+v", inherited)
	}

	// Auth fields are filled with variables.
	filled := fillAuth(domain.Auth{Mode: domain.AuthBasic, Basic: &domain.BasicAuth{Username: "{{user}}", Password: "{{password}}"}}, func(text string) string {
		return strings.NewReplacer("{{user}}", "ron", "{{password}}", "hunter2").Replace(text)
	})
	if filled.Basic.Username != "ron" || filled.Basic.Password != "hunter2" {
		t.Fatalf("filled basic = %+v", filled.Basic)
	}
	if filled := fillAuth(domain.Auth{Mode: domain.AuthBearer}, func(text string) string { return text }); filled.Bearer == nil {
		t.Fatalf("a bearer without fields has no struct")
	}
}

func TestMultipartBodySizeIsExact(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "note.txt"), []byte("hello file"), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := make([]byte, 3000)
	_, _ = rand.Read(binary)
	if err := os.WriteFile(filepath.Join(directory, "data.bin"), binary, 0o600); err != nil {
		t.Fatal(err)
	}
	form := []domain.FormField{
		{KeyValue: domain.KeyValue{Name: "name", Value: "Rex"}, Kind: domain.FieldText},
		{KeyValue: domain.KeyValue{Name: "meta"}, Kind: domain.FieldText, ContentType: "application/json"},
		{KeyValue: domain.KeyValue{Name: "upload"}, Kind: domain.FieldFile, Files: []string{"note.txt", "data.bin"}},
		{KeyValue: domain.KeyValue{Name: "off", Value: "x", Disabled: true}, Kind: domain.FieldText},
		{KeyValue: domain.KeyValue{Name: `we"ird`, Value: "quoted"}, Kind: domain.FieldText},
	}
	built, err := buildBody(domain.Body{Type: domain.BodyMultipartForm, Form: form}, domain.RequestHTTP, directory)
	if err != nil {
		t.Fatalf("building: %v", err)
	}
	read := func() ([]byte, int64) {
		reader, size, err := built.source()
		if err != nil {
			t.Fatalf("opening the body: %v", err)
		}
		defer reader.Close()
		data, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("reading the body: %v", err)
		}
		return data, size
	}
	data, size := read()
	if int64(len(data)) != size {
		t.Fatalf("body is %d bytes, announced %d", len(data), size)
	}
	again, _ := read()
	if !bytes.Equal(data, again) {
		t.Fatalf("a second read differs")
	}
	if len(built.files) != 2 || built.preview != "name=Rex\nmeta=\nupload=@note.txt\nupload=@data.bin\nwe\"ird=quoted" {
		t.Fatalf("files = %v, preview = %q", built.files, built.preview)
	}
	mediaType, parameters, err := mime.ParseMediaType(built.contentType)
	if err != nil || mediaType != "multipart/form-data" {
		t.Fatalf("content type = %q, %v", built.contentType, err)
	}
	reader := multipart.NewReader(bytes.NewReader(data), parameters["boundary"])
	type part struct {
		name, file, contentType string
		content                 []byte
	}
	parts := []part{}
	for {
		next, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("reading a part: %v", err)
		}
		content, _ := io.ReadAll(next)
		parts = append(parts, part{name: next.FormName(), file: next.FileName(), contentType: next.Header.Get("Content-Type"), content: content})
	}
	if len(parts) != 5 {
		t.Fatalf("parts = %d", len(parts))
	}
	if parts[0].name != "name" || string(parts[0].content) != "Rex" || parts[1].contentType != "application/json" {
		t.Fatalf("text parts = %+v %+v", parts[0], parts[1])
	}
	if parts[2].name != "upload" || parts[2].file != "note.txt" || string(parts[2].content) != "hello file" || !strings.HasPrefix(parts[2].contentType, "text/plain") {
		t.Fatalf("first file = %+v", parts[2])
	}
	if parts[3].file != "data.bin" || !bytes.Equal(parts[3].content, binary) || parts[3].contentType != "application/octet-stream" {
		t.Fatalf("second file = %s %s %d bytes", parts[3].file, parts[3].contentType, len(parts[3].content))
	}
	if parts[4].name != `we"ird` || string(parts[4].content) != "quoted" {
		t.Fatalf("quoted part = %+v", parts[4])
	}

	missing := []domain.FormField{{KeyValue: domain.KeyValue{Name: "upload"}, Kind: domain.FieldFile, Files: []string{"missing.txt"}}}
	if _, err := buildBody(domain.Body{Type: domain.BodyMultipartForm, Form: missing}, domain.RequestHTTP, directory); !failures.Is(err, failures.KindFileNotFound) {
		t.Fatalf("a missing file: error = %v", err)
	}

	// On the wire the body has a length and is not chunked.
	server := newEchoServer(t)
	fixture := newHarness(t)
	absolute := []domain.FormField{form[0], {KeyValue: domain.KeyValue{Name: "upload"}, Kind: domain.FieldFile, Files: []string{filepath.Join(directory, "data.bin")}}}
	result, _ := fixture.service.Execute(context.Background(), Execution{Request: domain.Request{
		Method: "POST", URL: server.server.URL + "/upload", Body: domain.Body{Type: domain.BodyMultipartForm, Form: absolute},
	}})
	if result.Failure != nil {
		t.Fatalf("sending: %+v", result.Failure)
	}
	received := server.last(t)
	if received.ContentLength != int64(len(received.Body)) || len(received.TransferEncoding) != 0 {
		t.Fatalf("content length %d for %d bytes, transfer encoding %v", received.ContentLength, len(received.Body), received.TransferEncoding)
	}
	if !strings.HasPrefix(received.Headers.Get("Content-Type"), "multipart/form-data; boundary=") || !bytes.Contains([]byte(received.Body), binary) {
		t.Fatalf("received content type %q", received.Headers.Get("Content-Type"))
	}

	// The other body types.
	urlencoded, _ := buildBody(domain.Body{Type: domain.BodyFormURLEncoded, Form: []domain.FormField{
		{KeyValue: domain.KeyValue{Name: "a b", Value: "c&d"}}, {KeyValue: domain.KeyValue{Name: "off", Value: "x", Disabled: true}},
	}}, domain.RequestHTTP, "")
	if urlencoded.text != "a+b=c%26d" || urlencoded.contentType != "application/x-www-form-urlencoded" {
		t.Fatalf("urlencoded = %+v", urlencoded)
	}
	if _, err := buildBody(domain.Body{Type: domain.BodyBinaryFile}, domain.RequestHTTP, directory); !failures.Is(err, failures.KindFileNotFound) {
		t.Fatalf("a binary body without file: error = %v", err)
	}
	file, err := buildBody(domain.Body{Type: domain.BodyBinaryFile, File: &domain.BodyFile{Path: "data.bin"}}, domain.RequestHTTP, directory)
	if err != nil || file.contentType != "application/octet-stream" || file.preview != "<file data.bin, 3000 bytes>" {
		t.Fatalf("binary body = %+v, %v", file, err)
	}
}

func TestGraphQLBody(t *testing.T) {
	built, err := graphQLBody(domain.Body{Query: "query Pets($limit: Int) { pets(limit: $limit) { name } }", Variables: " {\n  \"limit\": 2\n} "})
	if err != nil {
		t.Fatalf("building: %v", err)
	}
	want := `{"query":"query Pets($limit: Int) { pets(limit: $limit) { name } }","variables":{"limit":2}}`
	if built.text != want || built.contentType != "application/json" {
		t.Fatalf("body = %s (%s)", built.text, built.contentType)
	}
	if empty, _ := graphQLBody(domain.Body{Query: "{ pets }"}); empty.text != `{"query":"{ pets }","variables":{}}` {
		t.Fatalf("empty variables = %s", empty.text)
	}
	if _, err := graphQLBody(domain.Body{Query: "{ pets }", Variables: "{not json"}); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("invalid variables: error = %v", err)
	}

	// A GraphQL request goes out as a POST with JSON, and errors in the
	// answer are flagged.
	server := newEchoServer(t)
	fixture := newHarness(t)
	result, _ := fixture.service.Execute(context.Background(), Execution{Request: domain.Request{
		Type: domain.RequestGraphQL, Method: "GET", URL: server.server.URL + "/graphql", Body: domain.Body{Query: "{ pets { name } }"},
	}})
	if result.Failure != nil {
		t.Fatalf("sending: %+v", result.Failure)
	}
	received := server.last(t)
	if received.Method != "POST" || received.Headers.Get("Content-Type") != "application/json" || received.Body != `{"query":"{ pets { name } }","variables":{}}` {
		t.Fatalf("received = %s %s %s", received.Method, received.Headers.Get("Content-Type"), received.Body)
	}
	if !result.GraphQLErrors || result.Request.Method != "POST" {
		t.Fatalf("GraphQLErrors = %v, method %s", result.GraphQLErrors, result.Request.Method)
	}
}

func TestSendEndToEnd(t *testing.T) {
	server := newEchoServer(t)
	fixture := newHarness(t)
	context := collectionContext()
	context.Collection.Defaults.Headers = []domain.KeyValue{{Name: "X-Collection", Value: "c"}}
	context.Collection.Defaults.Auth = domain.Auth{Mode: domain.AuthBearer, Bearer: &domain.BearerAuth{Token: "{{token}}"}}
	context.Folders[1].Defaults.Headers = []domain.KeyValue{{Name: "X-Folder", Value: "{{folderValue}}"}}
	context.Folders[1].Defaults.Variables.BeforeRequest = []domain.Variable{{Name: "folderValue", Value: "from-folder"}}
	fixture.collections.contexts["outer/inner"] = context
	fixture.setEnvironment(map[string]interpolation.Value{
		"base": plainValue(server.server.URL), "userId": plainValue("7"), "token": plainValue("token-value-123"),
	})
	request := domain.Request{
		Name: "Get user", Method: "post", URL: "{{base}}/users/:id?verbose=1",
		Parameters: []domain.Parameter{pathParameter("id", "{{userId}}")},
		Headers:    []domain.KeyValue{{Name: "X-Request", Value: "r"}},
		Body:       domain.Body{Type: domain.BodyJSON, Text: `{"name":"{{name}}"}`},
		Variables:  domain.Variables{BeforeRequest: []domain.Variable{{Name: "name", Value: "Rex"}}},
		Assertions: []domain.Assertion{{Expression: "res.status", Operator: "eq", Value: "200"}},
		Auth:       domain.Auth{Mode: domain.AuthInherit},
	}
	input := SendInput{TabIdentifier: "tab-1", CollectionIdentifier: testCollection, RelativePath: "outer/inner/Get user.yml", Request: request}
	result, err := fixture.service.Send(input)
	if err != nil || result.Failure != nil {
		t.Fatalf("sending = %+v, %v", result.Failure, err)
	}
	if result.Response == nil || result.Response.Status != 200 || result.TabIdentifier != "tab-1" {
		t.Fatalf("response = %+v", result.Response)
	}
	received := server.last(t)
	if received.Method != "POST" || received.URI != "/users/7?verbose=1" || received.Body != `{"name":"Rex"}` {
		t.Fatalf("received = %s %s %s", received.Method, received.URI, received.Body)
	}
	for name, want := range map[string]string{
		"X-Collection": "c", "X-Folder": "from-folder", "X-Request": "r", "Authorization": "Bearer token-value-123",
		"Content-Type": "application/json", "User-Agent": "rivet/test", "Accept": "*/*", "Accept-Encoding": acceptEncoding,
	} {
		if got := received.Headers.Get(name); got != want {
			t.Errorf("header %s = %q, want %q", name, got, want)
		}
	}
	if result.Request.URL != server.server.URL+"/users/7?verbose=1" || result.Request.Method != "POST" || result.Request.Body != `{"name":"Rex"}` {
		t.Fatalf("resolved request = %+v", result.Request)
	}
	if len(result.Exchanges) != 1 || result.Exchanges[0].Label != "main" || result.Exchanges[0].Status != 200 {
		t.Fatalf("exchanges = %+v", result.Exchanges)
	}
	if len(result.Tests) != 1 || !result.Tests[0].Passed || len(result.Unresolved) != 0 || len(result.ScriptErrors) != 0 {
		t.Fatalf("tests = %+v, unresolved = %v, script errors = %+v", result.Tests, result.Unresolved, result.ScriptErrors)
	}
	if len(fixture.history.records) != 1 {
		t.Fatalf("history records = %d", len(fixture.history.records))
	}
	record := fixture.history.records[0]
	if record.EnvironmentName != "Local" || record.RequestName != "Get user" || record.CollectionName != "Pets" || record.RequestType != domain.RequestHTTP {
		t.Fatalf("history record = %+v", record)
	}
	names := strings.Join(fixture.publisher.names(), ",")
	if !strings.Contains(names, domain.EventSendStarted) || !strings.Contains(names, domain.EventSendFinished) {
		t.Fatalf("events = %s", names)
	}
	if fixture.service.Sending("tab-1") {
		t.Fatalf("the tab is still sending")
	}

	// The body was kept on disk for the viewer.
	page, err := fixture.service.ResponseBody(result.Identifier, ViewText, 0, 1024)
	if err != nil || !strings.Contains(page.Text, `"uri":"/users/7?verbose=1"`) {
		t.Fatalf("body page = %+v, %v", page, err)
	}

	// Cookies set by a response go out with the next request.
	login := request
	login.URL = "{{base}}/login"
	login.Assertions = nil
	if result, _ := fixture.service.Send(SendInput{TabIdentifier: "tab-1", CollectionIdentifier: testCollection, RelativePath: "outer/inner/Login.yml", Request: login}); result.Failure != nil {
		t.Fatalf("logging in: %+v", result.Failure)
	}
	if _, err := fixture.service.Send(input); err != nil {
		t.Fatalf("sending again: %v", err)
	}
	if cookie := server.last(t).Headers.Get("Cookie"); cookie != "session=session-value" {
		t.Fatalf("cookie = %q", cookie)
	}

	// A connection failure is a result, not an error.
	broken := request
	broken.URL = "http://127.0.0.1:1/unreachable"
	result, _ = fixture.service.Send(SendInput{TabIdentifier: "tab-2", CollectionIdentifier: testCollection, RelativePath: "outer/inner/Get user.yml", Request: broken})
	if result.Failure == nil || result.Response != nil {
		t.Fatalf("an unreachable server = %+v", result)
	}
}

// orderScript appends a label to the runtime variable "order".
func orderScript(label string) string {
	return `bru.setVar("order", (bru.getVar("order") || "") + "` + label + `,");`
}

func scriptsFor(label string) domain.Scripts {
	return domain.Scripts{BeforeRequest: orderScript(label + ":pre"), AfterResponse: orderScript(label + ":post"), Tests: orderScript(label + ":tests")}
}

func TestScriptOrderSandwichAndSequential(t *testing.T) {
	server := newEchoServer(t)
	fixture := newHarness(t)
	context := collectionContext()
	context.Collection.Defaults.Scripts = scriptsFor("collection")
	context.Folders[0].Defaults.Scripts = scriptsFor("outer")
	context.Folders[1].Defaults.Scripts = scriptsFor("inner")
	request := domain.Request{Name: "Ordered", URL: server.server.URL + "/order", Scripts: scriptsFor("request")}
	run := func(flow domain.ScriptFlow, scriptsAllowed bool) string {
		t.Helper()
		context.Collection.ScriptFlow = flow
		context.ScriptsAllowed = scriptsAllowed
		fixture.collections.contexts["outer/inner"] = context
		fixture.service.runtime.clear(testCollection)
		result, _ := fixture.service.Execute(t.Context(), Execution{CollectionIdentifier: testCollection, RelativePath: "outer/inner/Ordered.yml", Request: request})
		if result.Failure != nil || len(result.ScriptErrors) != 0 {
			t.Fatalf("sending: %+v %+v", result.Failure, result.ScriptErrors)
		}
		value, _ := fixture.service.runtime.get(testCollection, "order")
		text, _ := value.(string)
		return text
	}
	sandwich := "collection:pre,outer:pre,inner:pre,request:pre," +
		"request:post,inner:post,outer:post,collection:post," +
		"request:tests,inner:tests,outer:tests,collection:tests,"
	if got := run(domain.ScriptFlowSandwich, true); got != sandwich {
		t.Errorf("sandwich =\n%s\nwant\n%s", got, sandwich)
	}
	if got := run("", true); got != sandwich {
		t.Errorf("the default order =\n%s\nwant sandwich", got)
	}
	sequential := "collection:pre,outer:pre,inner:pre,request:pre," +
		"collection:post,outer:post,inner:post,request:post," +
		"collection:tests,outer:tests,inner:tests,request:tests,"
	if got := run(domain.ScriptFlowSequential, true); got != sequential {
		t.Errorf("sequential =\n%s\nwant\n%s", got, sequential)
	}
	if got := run(domain.ScriptFlowSandwich, false); got != "" {
		t.Errorf("scripts ran while not allowed: %s", got)
	}
}

func TestPreRequestScriptChangesTheRequest(t *testing.T) {
	server := newEchoServer(t)
	fixture := newHarness(t)
	fixture.collections.contexts[""] = collectionContext()
	fixture.setEnvironment(map[string]interpolation.Value{"base": plainValue(server.server.URL), "userId": plainValue("7")})
	request := domain.Request{
		Name: "Change me", Method: "GET", URL: "{{base}}/original",
		Headers: []domain.KeyValue{{Name: "X-Remove", Value: "gone"}, {Name: "X-Keep", Value: "kept"}},
		Body:    domain.Body{Type: domain.BodyJSON, Text: `{"original":true}`},
		Scripts: domain.Scripts{
			BeforeRequest: `
				req.setUrl(req.getUrl().replace("/original", "/changed/{{userId}}"));
				req.setMethod("put");
				req.setHeader("X-Added", bru.getEnvVar("userId"));
				req.deleteHeader("x-remove");
				req.setBody({ changed: true });
			`,
			AfterResponse: `throw new Error("post-response broke");`,
			Tests:         `test("still runs", function () { expect(res.status).to.equal(200); });`,
		},
	}
	result, _ := fixture.service.Execute(t.Context(), Execution{CollectionIdentifier: testCollection, RelativePath: "Change me.yml", Request: request})
	if result.Failure != nil {
		t.Fatalf("sending: %+v", result.Failure)
	}
	received := server.last(t)
	if received.Method != "PUT" || received.URI != "/changed/7" || received.Body != `{"changed":true}` {
		t.Fatalf("received = %s %s %s", received.Method, received.URI, received.Body)
	}
	if received.Headers.Get("X-Added") != "7" || received.Headers.Get("X-Remove") != "" || received.Headers.Get("X-Keep") != "kept" {
		t.Fatalf("received headers = %v", received.Headers)
	}
	// An error in one phase leaves the others running.
	if len(result.ScriptErrors) != 1 || result.ScriptErrors[0].Message != "post-response broke" || result.ScriptErrors[0].Phase != "after-response" {
		t.Fatalf("script errors = %+v", result.ScriptErrors)
	}
	if len(result.Tests) != 1 || !result.Tests[0].Passed {
		t.Fatalf("tests = %+v", result.Tests)
	}
	if errors := fixture.publisher.console("error"); len(errors) != 1 || errors[0] != "post-response broke, post-response line 1" {
		t.Fatalf("console errors = %q", errors)
	}

	// Form fields change as an object.
	form := domain.Request{
		Name: "Form", Method: "POST", URL: server.server.URL + "/form",
		Body:    domain.Body{Type: domain.BodyFormURLEncoded, Form: []domain.FormField{{KeyValue: domain.KeyValue{Name: "a", Value: "1"}, Kind: domain.FieldText}}},
		Scripts: domain.Scripts{BeforeRequest: `req.setBody({ a: "2", b: "3" });`},
	}
	if result, _ := fixture.service.Execute(t.Context(), Execution{Request: form}); result.Failure != nil {
		t.Fatalf("sending the form: %+v", result.Failure)
	}
	if body := server.last(t).Body; body != "a=2&b=3" {
		t.Fatalf("form body = %q", body)
	}

	// A skipped request is not sent.
	count := len(server.requests())
	skipped := domain.Request{Name: "Skip", URL: server.server.URL + "/skip", Scripts: domain.Scripts{BeforeRequest: `bru.runner.skipRequest();`}}
	result, _ = fixture.service.Execute(t.Context(), Execution{Request: skipped})
	if !result.Skipped || len(server.requests()) != count {
		t.Fatalf("skipped = %v, requests %d -> %d", result.Skipped, count, len(server.requests()))
	}
	stopped := domain.Request{Name: "Stop", URL: server.server.URL + "/stop", Scripts: domain.Scripts{BeforeRequest: `bru.runner.stopExecution();`}}
	if result, _ := fixture.service.Execute(t.Context(), Execution{Request: stopped}); !result.StopRun || len(server.requests()) != count {
		t.Fatalf("stopped = %v", result.StopRun)
	}
}

func TestFromResponseVariablesAndAssertions(t *testing.T) {
	server := newEchoServer(t)
	fixture := newHarness(t)
	context := collectionContext()
	context.Collection.Defaults.Assertions = []domain.Assertion{{Expression: "res.body.id", Operator: "isNumber"}}
	context.Collection.Defaults.Variables.FromResponse = []domain.Variable{{Name: "collectionName", Value: "res.body.name"}}
	context.Folders[0].Defaults.Assertions = []domain.Assertion{{Expression: "res.headers.x-thing", Operator: "eq", Value: "thing-value"}}
	context.Folders[1].Defaults.Assertions = []domain.Assertion{
		{Expression: "res.body.id", Operator: "gt", Value: "1"},
		{Expression: "res.body.id", Operator: "eq", Value: "0", Disabled: true},
	}
	fixture.collections.contexts["outer/inner"] = context
	fixture.setEnvironment(map[string]interpolation.Value{"expectedName": plainValue("Rex")})
	request := domain.Request{
		Name: "Pet", URL: server.server.URL + "/pet",
		Variables: domain.Variables{FromResponse: []domain.Variable{
			{Name: "petId", Value: "res.body.id"},
			{Name: "petName", Value: "res('name')", Local: true},
			{Name: "firstItem", Value: "res.body.items[0]"},
			{Name: "broken", Value: "res.body.("},
			{Name: "off", Value: "res.status", Disabled: true},
		}},
		Assertions: []domain.Assertion{
			{Expression: "res.status", Operator: "eq", Value: "200"},
			{Expression: "res.body.name", Operator: "eq", Value: "{{expectedName}}"},
		},
		Scripts: domain.Scripts{
			AfterResponse: `bru.setVar("petId", "from-script");`,
			Tests:         `test("sees the response variable", function () { expect(bru.getVar("petId")).to.equal(99); });`,
		},
	}
	result, _ := fixture.service.Execute(t.Context(), Execution{CollectionIdentifier: testCollection, RelativePath: "outer/inner/Pet.yml", Request: request})
	if result.Failure != nil {
		t.Fatalf("sending: %+v", result.Failure)
	}
	if value, _ := fixture.service.runtime.get(testCollection, "petId"); toValue(value).Raw != "99" {
		t.Fatalf("runtime petId = %#v", value)
	}
	if _, found := fixture.service.runtime.get(testCollection, "petName"); found {
		t.Fatalf("a local variable went to the runtime scope")
	}
	if value, _ := fixture.service.runtime.get(testCollection, "collectionName"); value != "Rex" {
		t.Fatalf("collection row = %#v", value)
	}
	changes := map[string]domain.VariableChange{}
	for _, change := range result.VariablesSet {
		changes[change.Name] = change
	}
	if changes["petId"].Value != "99" || changes["petId"].Scope != interpolation.ScopeRuntime {
		t.Errorf("petId change = %+v", changes["petId"])
	}
	if changes["petName"].Value != "Rex" || changes["petName"].Scope != interpolation.ScopeRequest {
		t.Errorf("petName change = %+v", changes["petName"])
	}
	if changes["firstItem"].Value != `{"name":"ball"}` {
		t.Errorf("firstItem change = %+v", changes["firstItem"])
	}
	if _, found := changes["broken"]; found {
		t.Errorf("a broken row was stored")
	}
	if _, found := changes["off"]; found {
		t.Errorf("a disabled row was stored")
	}
	if warnings := fixture.publisher.console("warn"); len(warnings) != 1 || !strings.Contains(warnings[0], "The variable broken could not be read") {
		t.Errorf("warnings = %q", warnings)
	}

	type expectation struct {
		name   string
		source string
		kind   string
	}
	expected := []expectation{
		{"res.status eq 200", "request", domain.TestKindAssertion},
		{"res.body.name eq Rex", "request", domain.TestKindAssertion},
		{"res.body.id gt 1", "outer/inner", domain.TestKindAssertion},
		{"res.headers.x-thing eq thing-value", "outer", domain.TestKindAssertion},
		{"res.body.id isNumber", "collection", domain.TestKindAssertion},
		{"sees the response variable", "request", domain.TestKindTest},
	}
	if len(result.Tests) != len(expected) {
		t.Fatalf("tests = %+v", result.Tests)
	}
	for index, want := range expected {
		got := result.Tests[index]
		if got.Name != want.name || got.Source != want.source || got.Kind != want.kind || !got.Passed {
			t.Errorf("test %d = %+v, want %+v", index, got, want)
		}
	}
	if tests := fixture.publisher.console("test"); len(tests) != 1 || tests[0] != "6 of 6 tests passed" {
		t.Errorf("test console = %q", tests)
	}
}

func TestUnresolvedVariablesAreSentAsWritten(t *testing.T) {
	server := newEchoServer(t)
	fixture := newHarness(t)
	request := domain.Request{
		Name: "Unresolved", URL: server.server.URL + "/items/{{missing}}",
		Headers: []domain.KeyValue{{Name: "X-Missing", Value: "{{nothing}}"}, {Name: "X-Twice", Value: "{{missing}}"}},
		Body:    domain.Body{Type: domain.BodyText, Text: "value={{nothing}}"},
	}
	result, _ := fixture.service.Execute(t.Context(), Execution{Request: request})
	if result.Failure != nil {
		t.Fatalf("sending: %+v", result.Failure)
	}
	received := server.last(t)
	if received.URI != "/items/%7B%7Bmissing%7D%7D" || received.Headers.Get("X-Missing") != "{{nothing}}" || received.Body != "value={{nothing}}" {
		t.Fatalf("received = %s, %q, %q", received.URI, received.Headers.Get("X-Missing"), received.Body)
	}
	if strings.Join(result.Unresolved, ",") != "missing,nothing" {
		t.Fatalf("unresolved = %v", result.Unresolved)
	}
	warnings := fixture.publisher.console("warn")
	if len(warnings) != 2 || warnings[0] != "The variable {{missing}} has no value; it is sent as written." {
		t.Fatalf("warnings = %q", warnings)
	}
}

func TestSecretsAreMaskedInTheResult(t *testing.T) {
	const secret = "secret-api-key-12345"
	const masked = "secret…"
	server := newEchoServer(t)
	fixture := newHarness(t)
	fixture.collections.contexts[""] = collectionContext()
	fixture.setEnvironment(map[string]interpolation.Value{"apiKey": secretValue(secret), "base": plainValue(server.server.URL)})
	request := domain.Request{
		Name: "Secure", Method: "POST", URL: "{{base}}/secure?key={{apiKey}}",
		Headers: []domain.KeyValue{{Name: "X-Custom", Value: "{{apiKey}}"}, {Name: "X-Api-Key", Value: "short"}},
		Body:    domain.Body{Type: domain.BodyText, Text: "key={{apiKey}}"},
		Auth:    domain.Auth{Mode: domain.AuthBearer, Bearer: &domain.BearerAuth{Token: "{{apiKey}}"}},
		Scripts: domain.Scripts{AfterResponse: `bru.setVar("copy", bru.getEnvVar("apiKey"));`},
	}
	result, _ := fixture.service.Execute(t.Context(), Execution{CollectionIdentifier: testCollection, RelativePath: "Secure.yml", Request: request})
	if result.Failure != nil {
		t.Fatalf("sending: %+v", result.Failure)
	}
	received := server.last(t)
	if received.URI != "/secure?key="+secret || received.Headers.Get("X-Custom") != secret || received.Headers.Get("Authorization") != "Bearer "+secret || received.Body != "key="+secret {
		t.Fatalf("the server did not get the real values: %s %v", received.URI, received.Headers)
	}
	if !strings.HasSuffix(result.Request.URL, "/secure?key="+masked) || result.Request.Body != "key="+masked {
		t.Fatalf("request = %s %s", result.Request.URL, result.Request.Body)
	}
	headers := map[string]string{}
	for _, header := range result.Request.Headers {
		headers[header.Name] = header.Value
	}
	if headers["X-Custom"] != masked || headers["Authorization"] != "Bearer "+masked || headers["X-Api-Key"] != "•••" {
		t.Fatalf("headers = %v", headers)
	}
	encoded, _ := json.Marshal(result)
	if strings.Contains(string(encoded), secret) {
		t.Fatalf("the result still holds the secret: %s", encoded)
	}
	recorded, _ := json.Marshal(fixture.history.records[0].Result)
	if strings.Contains(string(recorded), secret) {
		t.Fatalf("the history record holds the secret")
	}
	// The runtime variable itself keeps the real value.
	if value, _ := fixture.service.runtime.get(testCollection, "copy"); value != secret {
		t.Fatalf("runtime copy = %v", value)
	}

	if got := maskCookie("session=abcdefghij; Path=/; HttpOnly"); got != "session=abcdef…; Path=/; HttpOnly" {
		t.Fatalf("maskCookie = %q", got)
	}
	if got := maskHeaderValue("Basic dXNlcjpwYXNzd29yZA=="); got != "Basic dXNlcj…" {
		t.Fatalf("maskHeaderValue = %q", got)
	}
	if got := secretReplacer([]string{"abc", "a b&c=d"})("x=a+b%26c%3Dd y=abc"); got != "x=a b&c=… y=abc" {
		t.Fatalf("secretReplacer = %q", got)
	}
}

func TestPromptVariablesInTheRunnerAreSkipped(t *testing.T) {
	server := newEchoServer(t)
	fixture := newHarness(t)
	request := domain.Request{
		Name: "Prompted", URL: server.server.URL + "/customers/{{?Which customer?}}",
		Headers: []domain.KeyValue{{Name: "X-Again", Value: "{{?Which customer?}}"}},
	}
	result, _ := fixture.service.Execute(t.Context(), Execution{Request: request, RunIdentifier: "run-1"})
	if !result.Skipped || result.Failure == nil || result.Failure.Kind != string(failures.KindNotSupported) {
		t.Fatalf("runner result = %+v", result)
	}
	if len(server.requests()) != 0 || len(fixture.prompts.asked) != 0 {
		t.Fatalf("the runner sent or asked: %d requests, %d prompts", len(server.requests()), len(fixture.prompts.asked))
	}

	fixture.prompts.answer = "acme"
	result, _ = fixture.service.Execute(t.Context(), Execution{Request: request, Interactive: true})
	if result.Failure != nil || result.Skipped {
		t.Fatalf("interactive result = %+v", result)
	}
	if len(fixture.prompts.asked) != 1 || len(fixture.prompts.asked[0].Questions) != 1 {
		t.Fatalf("prompts = %+v", fixture.prompts.asked)
	}
	received := server.last(t)
	if received.URI != "/customers/acme" || received.Headers.Get("X-Again") != "acme" {
		t.Fatalf("received = %s %v", received.URI, received.Headers)
	}
}

func TestResolvedKeepsSecretPlaceholders(t *testing.T) {
	fixture := newHarness(t)
	fixture.collections.contexts[""] = collectionContext()
	fixture.setEnvironment(map[string]interpolation.Value{
		"base": plainValue("https://api.test"), "plain": plainValue("plain-value"), "apiKey": secretValue("secret-api-key"),
	})
	fixture.oauth.credentials["$oauth2.credentials.access_token"] = "cached-oauth-token"
	request := domain.Request{
		Name: "Code", Method: "post", URL: "{{base}}/items",
		Headers: []domain.KeyValue{
			{Name: "X-Plain", Value: "{{plain}}"}, {Name: "X-Secret", Value: "{{apiKey}}"},
			{Name: "X-Token", Value: "{{$oauth2.credentials.access_token}}"},
		},
		Body: domain.Body{Type: domain.BodyJSON, Text: `{"key":"{{apiKey}}"}`},
		Auth: domain.Auth{Mode: domain.AuthOAuth2, OAuth2: &domain.OAuth2Auth{TokenHeaderPrefix: "Bearer"}},
	}
	input := SendInput{CollectionIdentifier: testCollection, RelativePath: "Code.yml", Request: request}
	headerMap := func(resolved domain.ResolvedRequest) map[string]string {
		headers := map[string]string{}
		for _, header := range resolved.Headers {
			headers[header.Name] = header.Value
		}
		return headers
	}

	hidden, err := fixture.service.Resolved(input, ResolveOptions{FillVariables: true})
	if err != nil {
		t.Fatalf("resolving: %v", err)
	}
	headers := headerMap(hidden)
	if hidden.URL != "https://api.test/items" || hidden.Method != "POST" || headers["X-Plain"] != "plain-value" {
		t.Fatalf("hidden = %s %s %v", hidden.Method, hidden.URL, headers)
	}
	if headers["X-Secret"] != "{{apiKey}}" || hidden.Body != `{"key":"{{apiKey}}"}` {
		t.Fatalf("a secret was filled: %v %s", headers, hidden.Body)
	}
	if headers["Authorization"] != "Bearer {{$oauth2.credentials.access_token}}" || headers["X-Token"] != "{{$oauth2.credentials.access_token}}" {
		t.Fatalf("a token was filled: %v", headers)
	}
	if headers["Content-Type"] != "application/json" {
		t.Fatalf("content type = %q", headers["Content-Type"])
	}

	shown, err := fixture.service.Resolved(input, ResolveOptions{FillVariables: true, ShowSecrets: true})
	if err != nil {
		t.Fatalf("resolving with secrets: %v", err)
	}
	headers = headerMap(shown)
	if headers["X-Secret"] != "secret-api-key" || headers["Authorization"] != "Bearer cached-oauth-token" || headers["X-Token"] != "cached-oauth-token" {
		t.Fatalf("shown headers = %v", headers)
	}

	raw, err := fixture.service.Resolved(input, ResolveOptions{})
	if err != nil {
		t.Fatalf("resolving without variables: %v", err)
	}
	if raw.URL != "{{base}}/items" || headerMap(raw)["X-Plain"] != "{{plain}}" {
		t.Fatalf("raw = %s %v", raw.URL, headerMap(raw))
	}

	// The variable preview hides secrets the same way.
	preview, err := NewVariables(fixture.service).Preview(testCollection, "Code.yml", request, "{{plain}} {{apiKey}} {{$oauth2.credentials.access_token}}")
	if err != nil || preview != "plain-value {{apiKey}} {{$oauth2.credentials.access_token}}" {
		t.Fatalf("preview = %q, %v", preview, err)
	}
	entries, err := NewVariables(fixture.service).Resolve(testCollection, "Code.yml", request)
	if err != nil {
		t.Fatalf("resolving the variables: %v", err)
	}
	for _, entry := range entries {
		if entry.Name == "apiKey" && entry.Value != "" {
			t.Fatalf("the variables view shows a secret: %+v", entry)
		}
	}
}

func TestRunRequestDepthLimit(t *testing.T) {
	server := newEchoServer(t)
	fixture := newHarness(t)
	fixture.collections.contexts[""] = collectionContext()
	self := domain.Request{
		Name: "Self", URL: server.server.URL + "/self",
		Scripts: domain.Scripts{BeforeRequest: `
			try { await bru.runRequest("Self"); } catch (error) { bru.setVar("depthError", error.message); }
			bru.setVar("calls", (bru.getVar("calls") || 0) + 1);
		`},
	}
	fixture.collections.requests["Self.yml"] = self
	fixture.collections.references["Self"] = "Self.yml"
	result, _ := fixture.service.Execute(t.Context(), Execution{CollectionIdentifier: testCollection, RelativePath: "Self.yml", Request: self})
	if result.Failure != nil || len(result.ScriptErrors) != 0 {
		t.Fatalf("sending: %+v %+v", result.Failure, result.ScriptErrors)
	}
	const levels = maximumRunRequestDepth + 1
	if count := len(server.requests()); count != levels {
		t.Fatalf("requests = %d, want %d", count, levels)
	}
	if value, _ := fixture.service.runtime.get(testCollection, "depthError"); value != "bru.runRequest went deeper than 10 requests" {
		t.Fatalf("depth error = %v", value)
	}
	if value, _ := fixture.service.runtime.get(testCollection, "calls"); value != int64(levels) && value != float64(levels) {
		t.Fatalf("calls = %#v", value)
	}
	script := 0
	for _, exchange := range result.Exchanges {
		if exchange.Label == "script" {
			script++
		}
	}
	if len(result.Exchanges) != levels || script != levels-1 {
		t.Fatalf("exchanges = %d, script exchanges = %d", len(result.Exchanges), script)
	}
	if len(fixture.history.records) != 1 {
		t.Fatalf("nested runs were recorded: %d", len(fixture.history.records))
	}

	// A missing request and a scratch request say why.
	missing := domain.Request{Name: "Missing", URL: server.server.URL + "/missing", Scripts: domain.Scripts{BeforeRequest: `await bru.runRequest("Nope");`}}
	result, _ = fixture.service.Execute(t.Context(), Execution{CollectionIdentifier: testCollection, RelativePath: "Missing.yml", Request: missing})
	if len(result.ScriptErrors) != 1 || !strings.Contains(result.ScriptErrors[0].Message, `the request "Nope" is not in the collection`) {
		t.Fatalf("missing request = %+v", result.ScriptErrors)
	}
	result, _ = fixture.service.Execute(t.Context(), Execution{Request: missing})
	if len(result.ScriptErrors) != 1 || !strings.Contains(result.ScriptErrors[0].Message, "needs a request in a collection") {
		t.Fatalf("scratch request = %+v", result.ScriptErrors)
	}
}

// writeBody stores a body file and makes the service remember it.
func writeBody(t *testing.T, fixture *harness, identifier string, content []byte, contentType string, charset string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), identifier)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	fixture.service.rememberBody(identifier, &domain.Response{BodyFile: path, ContentType: contentType, Charset: charset, BodySize: int64(len(content))})
}

func TestFilterBodyJSONPathAndXPath(t *testing.T) {
	fixture := newHarness(t)
	writeBody(t, fixture, "json-send", []byte(`{"items":[{"name":"ball","amount":3},{"name":"bone","amount":1}],"big":12345678901234567890}`), "application/json", "")
	writeBody(t, fixture, "xml-send", []byte(`<pets><pet id="1"><name>Rex</name></pet><pet id="2"><name>Fido</name></pet></pets>`), "application/xml", "")
	writeBody(t, fixture, "text-send", []byte(`not json <`), "text/plain", "")

	cases := []struct {
		identifier string
		language   string
		expression string
		count      int
		text       string
		problem    string
	}{
		{"json-send", "jsonpath", "$.items[*].name", 2, "[\n  \"ball\",\n  \"bone\"\n]", ""},
		{"json-send", "jsonpath", "$.items[?@.amount > 2].name", 1, "[\n  \"ball\"\n]", ""},
		{"json-send", "jsonpath", "$.big", 1, "[\n  12345678901234567890\n]", ""},
		{"json-send", "jsonpath", "$.nothing", 0, "[]", ""},
		{"json-send", "jsonpath", "$[", 0, "", "any"},
		{"text-send", "jsonpath", "$", 0, "", "The body is not valid JSON"},
		{"xml-send", "xpath", "//pet/@id", 2, "1\n2", ""},
		{"xml-send", "xpath", "//pet[name='Fido']/name/text()", 1, "Fido", ""},
		{"xml-send", "xpath", "//pet[@id='1']", 1, `<pet id="1"><name>Rex</name></pet>`, ""},
		{"xml-send", "xpath", "//pet[", 0, "", "any"},
	}
	for _, testCase := range cases {
		result, err := fixture.service.FilterBody(testCase.identifier, testCase.language, testCase.expression)
		if err != nil {
			t.Fatalf("%s: %v", testCase.expression, err)
		}
		if testCase.problem != "" {
			if result.Error == "" || (testCase.problem != "any" && !strings.HasPrefix(result.Error, testCase.problem)) {
				t.Errorf("%s: error = %q, want %q", testCase.expression, result.Error, testCase.problem)
			}
			continue
		}
		if result.Error != "" || result.Count != testCase.count || result.Text != testCase.text {
			t.Errorf("%s = %+v; want %d %q", testCase.expression, result, testCase.count, testCase.text)
		}
	}
	if _, err := fixture.service.FilterBody("unknown", "jsonpath", "$"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("an unknown send: error = %v", err)
	}

	// A body from the history is found by its stored file.
	stored := filepath.Join(t.TempDir(), "stored.json")
	if err := os.WriteFile(stored, []byte(`{"from":"history"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fixture.history.stored["old-send"] = stored
	if result, err := fixture.service.FilterBody("old-send", "jsonpath", "$.from"); err != nil || result.Count != 1 {
		t.Fatalf("a history body = %+v, %v", result, err)
	}
}

func TestResponseBodyViews(t *testing.T) {
	fixture := newHarness(t)
	document := []byte(`{"a":1,"b":[1,2]}`)
	writeBody(t, fixture, "json", document, "application/json", "")
	writeBody(t, fixture, "xml", []byte(`<a><b>1</b><c x="y"/></a>`), "application/xml", "")
	writeBody(t, fixture, "binary", []byte{0x89, 'P', 'N', 'G', 0, 1, 2, 0xff}, "image/png", "")
	writeBody(t, fixture, "latin", []byte("caf\xe9"), "text/plain", "iso-8859-1")
	writeBody(t, fixture, "invalid", []byte("bad \xff byte"), "text/plain", "")

	page, err := fixture.service.ResponseBody("json", ViewText, 0, 1024)
	if err != nil || page.Text != string(document) || page.TotalSize != 17 || page.Length != 17 || page.Truncated || page.Binary {
		t.Fatalf("text = %+v, %v", page, err)
	}
	page, _ = fixture.service.ResponseBody("json", ViewPretty, 0, 1024)
	if page.Text != "{\n  \"a\": 1,\n  \"b\": [\n    1,\n    2\n  ]\n}" {
		t.Fatalf("pretty JSON = %q", page.Text)
	}
	page, _ = fixture.service.ResponseBody("json", ViewBase64, 0, 1024)
	if page.Text != "eyJhIjoxLCJiIjpbMSwyXX0=" {
		t.Fatalf("base64 = %q", page.Text)
	}
	page, _ = fixture.service.ResponseBody("json", ViewHex, 0, 1024)
	lines := strings.Split(strings.TrimSuffix(page.Text, "\n"), "\n")
	if len(lines) != 2 || lines[0] != `00000000  7b 22 61 22 3a 31 2c 22  62 22 3a 5b 31 2c 32 5d  |{"a":1,"b":[1,2]|` ||
		!strings.HasPrefix(lines[1], "00000010  7d ") || !strings.HasSuffix(lines[1], " |}|") {
		t.Fatalf("hex =\n%s", page.Text)
	}

	// A page in the middle is cut and not prettified.
	page, _ = fixture.service.ResponseBody("json", ViewPretty, 5, 4)
	if page.Text != `1,"b` || page.Offset != 5 || page.Length != 4 || !page.Truncated {
		t.Fatalf("middle page = %+v", page)
	}
	page, _ = fixture.service.ResponseBody("json", ViewHex, 16, 16)
	if !strings.HasPrefix(page.Text, "00000010  7d") {
		t.Fatalf("hex offsets = %q", page.Text)
	}

	page, _ = fixture.service.ResponseBody("xml", ViewPretty, 0, 1024)
	if page.Text != "<a>\n  <b>1</b>\n  <c x=\"y\"></c>\n</a>" {
		t.Fatalf("pretty XML = %q", page.Text)
	}
	if page, _ := fixture.service.ResponseBody("binary", ViewText, 0, 1024); !page.Binary {
		t.Fatalf("binary body = %+v", page)
	}
	if page, _ := fixture.service.ResponseBody("latin", ViewText, 0, 1024); page.Text != "café" || page.Invalid {
		t.Fatalf("latin-1 body = %+v", page)
	}
	page, _ = fixture.service.ResponseBody("invalid", ViewText, 0, 1024)
	if !page.Invalid || page.Text != "bad \uFFFD byte" {
		t.Fatalf("invalid UTF-8 = %+v", page)
	}
	if _, err := fixture.service.ResponseBody("unknown", ViewText, 0, 1024); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("an unknown body: error = %v", err)
	}
	if text, err := fixture.service.bodyText("latin", 1024); err != nil || text != "café" {
		t.Fatalf("bodyText = %q, %v", text, err)
	}
}

func TestScriptMayTurnRedirectsOff(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/start" {
			http.Redirect(writer, request, "/end", http.StatusFound)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	fixture := newHarness(t)
	fixture.collections.contexts[""] = collectionContext()

	// The app setting follows redirects; the script's 0 means do not follow.
	stopped := domain.Request{Name: "No redirects", Method: "GET", URL: server.URL + "/start",
		Scripts: domain.Scripts{BeforeRequest: `req.setMaxRedirects(0);`}}
	result, _ := fixture.service.Execute(t.Context(), Execution{Request: stopped})
	if result.Failure != nil || result.Response == nil || result.Response.Status != http.StatusFound {
		t.Fatalf("with setMaxRedirects(0): failure %+v, response %+v", result.Failure, result.Response)
	}

	followed := domain.Request{Name: "Redirects", Method: "GET", URL: server.URL + "/start"}
	result, _ = fixture.service.Execute(t.Context(), Execution{Request: followed})
	if result.Failure != nil || result.Response == nil || result.Response.Status != http.StatusOK {
		t.Fatalf("without a script: failure %+v, response %+v", result.Failure, result.Response)
	}
}

// The environment in use applies to every request: in the collection its
// file is in, in another one, and in none. "Global" is the same one.
func TestEnvironmentInUseAppliesEverywhere(t *testing.T) {
	server := newEchoServer(t)
	fixture := newHarness(t)
	fixture.collections.contexts[""] = collectionContext()
	fixture.setEnvironment(map[string]interpolation.Value{"base": plainValue(server.server.URL)})
	fixture.environments.values["/Other"] = map[string]interpolation.Value{"base": plainValue(server.server.URL + "/other")}

	request := domain.Request{Name: "Anywhere", Method: "GET", URL: "{{base}}/x"}
	for _, collection := range []string{testCollection, "another-collection", ""} {
		result, _ := fixture.service.Execute(t.Context(), Execution{CollectionIdentifier: collection, Request: request})
		if result.Failure != nil || server.last(t).URI != "/x" {
			t.Fatalf("in collection %q: %+v, %s", collection, result.Failure, server.last(t).URI)
		}
	}

	// A run keeps the environment it was given, and scripts write there.
	request.Scripts = domain.Scripts{BeforeRequest: `bru.setEnvVar("a", "1"); bru.setGlobalEnvVar("b", "2"); req.setHeader("X-B", bru.getEnvVar("b"));`}
	other := domain.EnvironmentReference{Name: "Other"}
	result, _ := fixture.service.Execute(t.Context(), Execution{CollectionIdentifier: testCollection, Request: request, Environment: &other})
	if result.Failure != nil || len(result.ScriptErrors) != 0 {
		t.Fatalf("with a chosen environment: %+v %+v", result.Failure, result.ScriptErrors)
	}
	received := server.last(t)
	if received.URI != "/other/x" || received.Headers.Get("X-B") != "2" {
		t.Fatalf("received %s, X-B %q", received.URI, received.Headers.Get("X-B"))
	}
	if set := fixture.environments.set; len(set) != 2 || set[0] != "/Other:a=1" || set[1] != "/Other:b=2" {
		t.Fatalf("scripts wrote %v", set)
	}
}
