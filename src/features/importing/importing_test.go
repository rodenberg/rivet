package importing

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"rivet/src/domain"
	"rivet/src/shared/failures"
)

// fixture returns the path of a file in testdata.
func fixture(name string) string {
	return filepath.Join("testdata", name)
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(fixture(name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func parseCurl(t *testing.T, command string) domain.Request {
	t.Helper()
	request, err := ParseCurlCommand(command)
	if err != nil {
		t.Fatalf("parse %q: %v", command, err)
	}
	return request
}

func header(request domain.Request, name string) (string, bool) {
	for _, entry := range request.Headers {
		if strings.EqualFold(entry.Name, name) {
			return entry.Value, true
		}
	}
	return "", false
}

// formSummary writes form fields as "name=value" or "name=@file" for comparisons.
func formSummary(fields []domain.FormField) []string {
	summary := []string{}
	for _, field := range fields {
		entry := field.Name + "=" + field.Value
		if field.Kind == domain.FieldFile {
			entry = field.Name + "=@" + strings.Join(field.Files, ",")
		}
		if field.Disabled {
			entry += " (disabled)"
		}
		summary = append(summary, entry)
	}
	return summary
}

func parameterSummary(parameters []domain.Parameter) []string {
	summary := []string{}
	for _, parameter := range parameters {
		entry := string(parameter.Kind) + ":" + parameter.Name + "=" + parameter.Value
		if parameter.Disabled {
			entry += " (disabled)"
		}
		summary = append(summary, entry)
	}
	return summary
}

func sameStrings(t *testing.T, label string, got []string, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("%s\n got %q\nwant %q", label, got, want)
	}
}

func failureKind(err error) failures.Kind {
	var failure *failures.Failure
	if errors.As(err, &failure) {
		return failure.Kind
	}
	return ""
}

func TestCurlMethodsHeadersAndBodies(t *testing.T) {
	cases := []struct {
		name     string
		command  string
		method   string
		url      string
		bodyType domain.BodyType
		bodyText string
		form     []string
		headers  map[string]string
	}{
		{name: "plain get", command: "curl https://api.example.test/users", method: "GET", url: "https://api.example.test/users", bodyType: domain.BodyNone},
		{name: "put with json", command: `curl -X put https://api.example.test/users/1 -H 'Content-Type: application/json' -d '{"name":"Ron"}'`, method: "PUT", url: "https://api.example.test/users/1", bodyType: domain.BodyJSON, bodyText: `{"name":"Ron"}`, headers: map[string]string{"Content-Type": "application/json"}},
		{name: "joined method flag", command: "curl -XDELETE https://api.example.test/users/1", method: "DELETE", url: "https://api.example.test/users/1", bodyType: domain.BodyNone},
		{name: "inline long flag", command: "curl --request=PATCH --url=https://api.example.test/a", method: "PATCH", url: "https://api.example.test/a", bodyType: domain.BodyNone},
		{name: "data is a form", command: "curl -d 'a=1&b=two%20words' https://api.example.test/form", method: "POST", url: "https://api.example.test/form", bodyType: domain.BodyFormURLEncoded, form: []string{"a=1", "b=two words"}},
		{name: "several data parts", command: "curl -d a=1 --data b=2 https://api.example.test/form", method: "POST", url: "https://api.example.test/form", bodyType: domain.BodyFormURLEncoded, form: []string{"a=1", "b=2"}},
		{name: "json flag", command: `curl --json '{"x":1}' https://api.example.test/x`, method: "POST", url: "https://api.example.test/x", bodyType: domain.BodyJSON, bodyText: `{"x":1}`, headers: map[string]string{"Content-Type": "application/json"}},
		{name: "xml", command: `curl -H 'Content-Type: application/xml' --data-raw '<a/>' https://api.example.test/x`, method: "POST", url: "https://api.example.test/x", bodyType: domain.BodyXML, bodyText: "<a/>"},
		{name: "binary text", command: `curl --data-binary 'just text' https://api.example.test/x`, method: "POST", url: "https://api.example.test/x", bodyType: domain.BodyText, bodyText: "just text"},
		{name: "get with data", command: `curl -G -d q=go --data-urlencode 'lang=en us' 'https://api.example.test/search?x=1'`, method: "GET", url: "https://api.example.test/search?x=1&q=go&lang=en+us", bodyType: domain.BodyNone},
		{name: "head", command: "curl -I https://api.example.test/", method: "HEAD", url: "https://api.example.test/", bodyType: domain.BodyNone},
		{name: "connection flags and values", command: "curl -k -L --compressed -s -o out.txt -m 5 https://api.example.test/file", method: "GET", url: "https://api.example.test/file", bodyType: domain.BodyNone},
		{name: "cookie, agent and referer", command: "curl -b 'session=abc' -A 'Rivet/1' -e https://from.test https://api.example.test/", method: "GET", url: "https://api.example.test/", bodyType: domain.BodyNone, headers: map[string]string{"Cookie": "session=abc", "User-Agent": "Rivet/1", "Referer": "https://from.test"}},
		{name: "line continuations", command: string(readFixture(t, "curl_command.txt")), method: "POST", url: "https://api.example.test/v1/orders?expand=lines", bodyType: domain.BodyJSON, bodyText: `{"product": "book", "quantity": 2}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := parseCurl(t, testCase.command)
			if request.Type != domain.RequestHTTP || request.Method != testCase.method || request.URL != testCase.url {
				t.Errorf("got %s %s %s, want %s %s", request.Type, request.Method, request.URL, testCase.method, testCase.url)
			}
			if request.Body.Type != testCase.bodyType || request.Body.Text != testCase.bodyText {
				t.Errorf("body %s %q, want %s %q", request.Body.Type, request.Body.Text, testCase.bodyType, testCase.bodyText)
			}
			if testCase.form != nil {
				sameStrings(t, "form", formSummary(request.Body.Form), testCase.form)
				if _, found := header(request, "Content-Type"); found {
					t.Errorf("the form content type should come from the body, not a header")
				}
			}
			for name, value := range testCase.headers {
				if got, _ := header(request, name); got != value {
					t.Errorf("header %s = %q, want %q", name, got, value)
				}
			}
		})
	}

	request := parseCurl(t, `curl -G -d q=go --data-urlencode 'lang=en us' 'https://api.example.test/search?x=1'`)
	sameStrings(t, "parameters", parameterSummary(request.Parameters), []string{"query:x=1", "query:q=go", "query:lang=en us"})
	if request.Name != "search" {
		t.Errorf("name %q, want search", request.Name)
	}

	for _, command := range []string{"curl -X POST -H 'A: b'", "wget https://example.test", "", "curl 'open"} {
		if _, err := ParseCurlCommand(command); err == nil {
			t.Errorf("%q should not parse", command)
		}
	}
	service := NewService(Dependencies{})
	if _, err := service.ParseCurl("curl -X GET"); failureKind(err) != failures.KindImportUnrecognised {
		t.Errorf("want an unrecognised import failure, got %v", err)
	}
}

func TestCurlFormAndAuth(t *testing.T) {
	request := parseCurl(t, `curl https://api.example.test/upload -H 'Content-Type: multipart/form-data' -F 'name=Ron' -F 'avatar=@/tmp/me.png;type=image/png' --form-string 'note=@not a file'`)
	if request.Method != "POST" || request.Body.Type != domain.BodyMultipartForm {
		t.Fatalf("got %s %s, want POST multipart", request.Method, request.Body.Type)
	}
	sameStrings(t, "multipart fields", formSummary(request.Body.Form), []string{"name=Ron", "avatar=@/tmp/me.png", "note=@not a file"})
	if request.Body.Form[1].ContentType != "image/png" {
		t.Errorf("file content type %q, want image/png", request.Body.Form[1].ContentType)
	}
	if _, found := header(request, "Content-Type"); found {
		t.Errorf("the multipart boundary header must not be kept")
	}

	request = parseCurl(t, `curl --data-urlencode 'message=hello world' --data-urlencode novalue https://api.example.test/form`)
	if request.Body.Type != domain.BodyFormURLEncoded {
		t.Fatalf("body %s, want urlencoded", request.Body.Type)
	}
	sameStrings(t, "urlencoded fields", formSummary(request.Body.Form), []string{"message=hello world", "=novalue"})

	authCases := []struct {
		name    string
		command string
		want    domain.Auth
	}{
		{"no auth inherits", "curl https://api.example.test", domain.Auth{Mode: domain.AuthInherit}},
		{"user flag", "curl -u ron:secret https://api.example.test", domain.Auth{Mode: domain.AuthBasic, Basic: &domain.BasicAuth{Username: "ron", Password: "secret"}}},
		{"bearer header", "curl -H 'Authorization: Bearer abc.def' https://api.example.test", domain.Auth{Mode: domain.AuthBearer, Bearer: &domain.BearerAuth{Token: "abc.def"}}},
		{"basic header", "curl -H 'Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("ron:p:w")) + "' https://api.example.test", domain.Auth{Mode: domain.AuthBasic, Basic: &domain.BasicAuth{Username: "ron", Password: "p:w"}}},
	}
	for _, testCase := range authCases {
		t.Run(testCase.name, func(t *testing.T) {
			request := parseCurl(t, testCase.command)
			if !reflect.DeepEqual(request.Auth, testCase.want) {
				t.Errorf("auth %+v, want %+v", request.Auth, testCase.want)
			}
			if _, found := header(request, "Authorization"); found {
				t.Errorf("the Authorization header should become the auth")
			}
		})
	}

	request = parseCurl(t, "curl -H 'Authorization: Digest abc' https://api.example.test")
	if value, _ := header(request, "Authorization"); value != "Digest abc" || request.Auth.Mode != domain.AuthInherit {
		t.Errorf("an unknown scheme stays a header, got %q %+v", value, request.Auth)
	}
}

func TestCurlShellVariables(t *testing.T) {
	request := parseCurl(t, `curl "$BASE_URL/users/${USER_ID}?expand=$FIELDS" -H "X-Tenant: $TENANT" -H "Authorization: Bearer $API_TOKEN" -d '{"name":"$NAME"}' -H 'Content-Type: application/json'`)
	if request.URL != "{{BASE_URL}}/users/{{USER_ID}}?expand={{FIELDS}}" {
		t.Errorf("URL %q", request.URL)
	}
	if value, _ := header(request, "X-Tenant"); value != "{{TENANT}}" {
		t.Errorf("header %q, want {{TENANT}}", value)
	}
	if request.Body.Text != `{"name":"{{NAME}}"}` {
		t.Errorf("body %q", request.Body.Text)
	}
	if request.Auth.Mode != domain.AuthBearer || request.Auth.Bearer.Token != "{{API_TOKEN}}" {
		t.Errorf("bearer token %+v, want {{API_TOKEN}}", request.Auth.Bearer)
	}
	sameStrings(t, "parameters", parameterSummary(request.Parameters), []string{"query:expand={{FIELDS}}"})
	if request.Name != "{{USER_ID}}" && request.Name != "users" {
		t.Errorf("name %q should skip the variable segment", request.Name)
	}

	request = parseCurl(t, `curl -u "$USER:$PASSWORD" -d "name=$NAME" https://api.example.test/form`)
	if request.Auth.Basic == nil || request.Auth.Basic.Username != "{{USER}}" || request.Auth.Basic.Password != "{{PASSWORD}}" {
		t.Errorf("basic credentials %+v, want variables", request.Auth.Basic)
	}
	sameStrings(t, "form", formSummary(request.Body.Form), []string{"name={{NAME}}"})

	if got := shellVariables("$1 costs $ 5 and ${A_1}"); got != "$1 costs $ 5 and {{A_1}}" {
		t.Errorf("shellVariables = %q", got)
	}
}

func TestShellWords(t *testing.T) {
	cases := []struct {
		name    string
		command string
		want    []string
	}{
		{"spaces and tabs", "curl  -s\thttps://a.test", []string{"curl", "-s", "https://a.test"}},
		{"single quotes keep everything", `curl -d '{"a": "$b \n"}'`, []string{"curl", "-d", `{"a": "$b \n"}`}},
		{"double quotes with escapes", `curl -H "X: \"quoted\" \\ \$HOME \n"`, []string{"curl", "-H", `X: "quoted" \ $HOME \n`}},
		{"ANSI-C quoting", `curl -d $'line\nnext\t\'q\''`, []string{"curl", "-d", "line\nnext\t'q'"}},
		{"backslash escapes", `curl a\ b`, []string{"curl", "a b"}},
		{"joined quotes", `curl 'a'"b"c`, []string{"curl", "abc"}},
		{"empty quotes are a word", `curl '' ""`, []string{"curl", "", ""}},
		{"line continuations", "curl \\\n  -s \\\r\n  https://a.test\n", []string{"curl", "-s", "https://a.test"}},
		{"empty", "   ", []string{}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			words, err := shellWords(testCase.command)
			if err != nil {
				t.Fatalf("shellWords: %v", err)
			}
			if !reflect.DeepEqual(words, testCase.want) {
				t.Errorf("got %q, want %q", words, testCase.want)
			}
		})
	}
	for _, command := range []string{`curl 'open`, `curl "open`, `curl "escaped end\"`} {
		if _, err := shellWords(command); err == nil {
			t.Errorf("%q should fail with an unclosed quote", command)
		}
	}
}

// findItem returns the item at a slash-separated path of names.
func findItem(t *testing.T, items []ImportedItem, path string) ImportedItem {
	t.Helper()
	names := strings.Split(path, "/")
	for _, item := range items {
		if item.Name != names[0] {
			continue
		}
		if len(names) == 1 {
			return item
		}
		return findItem(t, item.Items, strings.Join(names[1:], "/"))
	}
	t.Fatalf("no item %q", path)
	return ImportedItem{}
}

func itemNames(items []ImportedItem) []string {
	names := []string{}
	for _, item := range items {
		names = append(names, item.Name)
	}
	return names
}

func TestPostmanCollection(t *testing.T) {
	imported, err := ParsePostman(readFixture(t, "postman_collection.json"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if imported.Format != FormatPostman || imported.Name != "Shop API" {
		t.Errorf("format %q name %q", imported.Format, imported.Name)
	}
	requests, folders := count(imported.Items)
	if requests != 7 || folders != 1 {
		t.Errorf("%d requests and %d folders, want 7 and 1", requests, folders)
	}
	sameStrings(t, "top level", itemNames(imported.Items), []string{"Users", "Upload avatar", "Sign in", "Search", "Health"})

	collection := imported.Collection
	if collection.Auth.Mode != domain.AuthBearer || collection.Auth.Bearer.Token != "{{token}}" {
		t.Errorf("collection auth %+v", collection.Auth)
	}
	if collection.Docs != "Orders and users of the shop." {
		t.Errorf("collection docs %q", collection.Docs)
	}
	if collection.Scripts.BeforeRequest != `bru.setEnvVar("startedAt", Date.now());` {
		t.Errorf("collection script %q", collection.Scripts.BeforeRequest)
	}
	variables := collection.Variables.BeforeRequest
	if len(variables) != 2 || variables[0].Name != "baseUrl" || variables[0].Value != "https://shop.example.test" || !variables[1].Disabled {
		t.Errorf("collection variables %+v", variables)
	}

	users := findItem(t, imported.Items, "Users")
	if !users.Folder || users.Defaults.Auth.Mode != domain.AuthNone || users.Defaults.Docs != "Everything about users." {
		t.Errorf("folder %+v", users)
	}
	if len(users.Defaults.Variables.BeforeRequest) != 1 || users.Defaults.Variables.BeforeRequest[0].Name != "page" {
		t.Errorf("folder variables %+v", users.Defaults.Variables.BeforeRequest)
	}
	if !strings.Contains(users.Defaults.Scripts.Tests, "expect(res.getResponseTime()).to.be.below(500)") {
		t.Errorf("folder tests %q", users.Defaults.Scripts.Tests)
	}

	list := *findItem(t, imported.Items, "Users/List users").Request
	if list.Method != "GET" || list.URL != "{{baseUrl}}/users?page={{page}}" || list.Auth.Mode != domain.AuthInherit {
		t.Errorf("list users %s %s %s", list.Method, list.URL, list.Auth.Mode)
	}
	sameStrings(t, "list parameters", parameterSummary(list.Parameters), []string{"query:page={{page}}", "query:limit=10 (disabled)"})
	if len(list.Headers) != 2 || list.Headers[0].Name != "Accept" || !list.Headers[1].Disabled {
		t.Errorf("headers %+v", list.Headers)
	}
	for _, expected := range []string{`test("Status is 200"`, "expect(res.getStatus()).to.equal(200)", "const users = res.getBody();", "// Not supported in Rivet (pm.visualizer.set): pm.visualizer.set(template, users);"} {
		if !strings.Contains(list.Scripts.Tests, expected) {
			t.Errorf("tests script lacks %q:\n%s", expected, list.Scripts.Tests)
		}
	}

	get := *findItem(t, imported.Items, "Users/Get user").Request
	if get.Method != "GET" || get.Docs != "Reads one user." {
		t.Errorf("get user %s docs %q", get.Method, get.Docs)
	}
	sameStrings(t, "path parameters", parameterSummary(get.Parameters), []string{"path:id=42"})

	create := *findItem(t, imported.Items, "Users/Create user").Request
	if create.Body.Type != domain.BodyJSON || create.Body.Text != `{"name": "Ron"}` {
		t.Errorf("create body %+v", create.Body)
	}
	if create.Auth.Mode != domain.AuthBasic || create.Auth.Basic.Username != "admin" || create.Auth.Basic.Password != "{{password}}" {
		t.Errorf("create auth %+v", create.Auth)
	}
	if create.Scripts.BeforeRequest != "const body = bru.interpolate('{{name}}');" {
		t.Errorf("create script %q", create.Scripts.BeforeRequest)
	}

	upload := *findItem(t, imported.Items, "Upload avatar").Request
	if upload.Body.Type != domain.BodyMultipartForm {
		t.Errorf("upload body %s", upload.Body.Type)
	}
	sameStrings(t, "upload form", formSummary(upload.Body.Form), []string{"caption=Me", "image=@/tmp/avatar.png"})
	if upload.Body.Form[1].ContentType != "image/png" {
		t.Errorf("upload content type %q", upload.Body.Form[1].ContentType)
	}

	signIn := *findItem(t, imported.Items, "Sign in").Request
	if signIn.Body.Type != domain.BodyFormURLEncoded {
		t.Errorf("sign in body %s", signIn.Body.Type)
	}
	sameStrings(t, "sign in form", formSummary(signIn.Body.Form), []string{"user=ron", "remember=true (disabled)"})

	search := *findItem(t, imported.Items, "Search").Request
	if search.Type != domain.RequestGraphQL || search.Body.Type != domain.BodyGraphQL || search.Body.Query != "{ products { id } }" {
		t.Errorf("search %s %+v", search.Type, search.Body)
	}

	health := *findItem(t, imported.Items, "Health").Request
	if health.Method != "GET" || health.URL != "{{baseUrl}}/health" {
		t.Errorf("health %s %s", health.Method, health.URL)
	}

	if imported.Translated != 8 {
		t.Errorf("translated %d calls, want 8", imported.Translated)
	}
	sameStrings(t, "notes", imported.Notes, []string{
		"Not imported yet: 1 saved response (examples come in version 1.1).",
		"1 script line uses pm.visualizer.set, which is not supported and is commented out.",
	})

	if _, err := ParsePostman([]byte("{not json")); err == nil {
		t.Error("broken JSON should fail")
	}
}

func TestPostmanAuthModes(t *testing.T) {
	cases := []struct {
		name  string
		json  string
		check func(t *testing.T, auth domain.Auth)
	}{
		{"missing inherits", ``, func(t *testing.T, auth domain.Auth) { expectMode(t, auth, domain.AuthInherit) }},
		{"inherit", `{"type":"inherit"}`, func(t *testing.T, auth domain.Auth) { expectMode(t, auth, domain.AuthInherit) }},
		{"noauth", `{"type":"noauth"}`, func(t *testing.T, auth domain.Auth) { expectMode(t, auth, domain.AuthNone) }},
		{"unknown falls back", `{"type":"hawk","hawk":[]}`, func(t *testing.T, auth domain.Auth) { expectMode(t, auth, domain.AuthInherit) }},
		{"basic v2.1 list", `{"type":"basic","basic":[{"key":"username","value":"ron"},{"key":"password","value":"pw"}]}`, func(t *testing.T, auth domain.Auth) {
			expectMode(t, auth, domain.AuthBasic)
			if auth.Basic.Username != "ron" || auth.Basic.Password != "pw" {
				t.Errorf("basic %+v", auth.Basic)
			}
		}},
		{"basic v2.0 object", `{"type":"basic","basic":{"username":"ron","password":"pw"}}`, func(t *testing.T, auth domain.Auth) {
			expectMode(t, auth, domain.AuthBasic)
			if auth.Basic.Username != "ron" || auth.Basic.Password != "pw" {
				t.Errorf("basic %+v", auth.Basic)
			}
		}},
		{"digest", `{"type":"digest","digest":[{"key":"username","value":"d"},{"key":"password","value":"p"}]}`, func(t *testing.T, auth domain.Auth) {
			expectMode(t, auth, domain.AuthDigest)
			if auth.Digest.Username != "d" || auth.Digest.Password != "p" {
				t.Errorf("digest %+v", auth.Digest)
			}
		}},
		{"bearer", `{"type":"bearer","bearer":[{"key":"token","value":"{{token}}"}]}`, func(t *testing.T, auth domain.Auth) {
			expectMode(t, auth, domain.AuthBearer)
			if auth.Bearer.Token != "{{token}}" {
				t.Errorf("bearer %+v", auth.Bearer)
			}
		}},
		{"api key in query", `{"type":"apikey","apikey":[{"key":"key","value":"api_key"},{"key":"value","value":"k1"},{"key":"in","value":"query"}]}`, func(t *testing.T, auth domain.Auth) {
			expectMode(t, auth, domain.AuthAPIKey)
			if auth.APIKey.Key != "api_key" || auth.APIKey.Value != "k1" || auth.APIKey.Placement != domain.PlacementQuery {
				t.Errorf("api key %+v", auth.APIKey)
			}
		}},
		{"api key in header", `{"type":"apikey","apikey":[{"key":"key","value":"X-Key"},{"key":"value","value":"k1"}]}`, func(t *testing.T, auth domain.Auth) {
			if auth.APIKey == nil || auth.APIKey.Placement != domain.PlacementHeader {
				t.Errorf("api key %+v", auth.APIKey)
			}
		}},
		{"aws", `{"type":"awsv4","awsv4":[{"key":"accessKey","value":"AK"},{"key":"secretKey","value":"SK"},{"key":"region","value":"eu-west-1"},{"key":"service","value":"s3"},{"key":"sessionToken","value":"ST"}]}`, func(t *testing.T, auth domain.Auth) {
			expectMode(t, auth, domain.AuthAWS)
			want := domain.AWSAuth{AccessKeyID: "AK", SecretAccessKey: "SK", SessionToken: "ST", Service: "s3", Region: "eu-west-1"}
			if *auth.AWS != want {
				t.Errorf("aws %+v", auth.AWS)
			}
		}},
		{"ntlm", `{"type":"ntlm","ntlm":[{"key":"username","value":"u"},{"key":"password","value":"p"},{"key":"domain","value":"CORP"}]}`, func(t *testing.T, auth domain.Auth) {
			expectMode(t, auth, domain.AuthNTLM)
			if auth.NTLM.Username != "u" || auth.NTLM.Password != "p" || auth.NTLM.Domain != "CORP" {
				t.Errorf("ntlm %+v", auth.NTLM)
			}
		}},
		{"oauth2 authorization code with PKCE", `{"type":"oauth2","oauth2":[
			{"key":"grant_type","value":"authorization_code_with_pkce"},{"key":"authUrl","value":"https://id.test/authorize"},
			{"key":"accessTokenUrl","value":"https://id.test/token"},{"key":"clientId","value":"client"},{"key":"clientSecret","value":"secret"},
			{"key":"scope","value":"read write"},{"key":"redirect_uri","value":"https://app.test/callback"},{"key":"addTokenTo","value":"queryParams"},
			{"key":"client_authentication","value":"header"},{"key":"tokenName","value":"mine"}]}`, func(t *testing.T, auth domain.Auth) {
			expectMode(t, auth, domain.AuthOAuth2)
			oauth := auth.OAuth2
			if oauth.GrantType != domain.GrantAuthorizationCode || !oauth.UsePKCE || oauth.AuthorizationURL != "https://id.test/authorize" || oauth.AccessTokenURL != "https://id.test/token" {
				t.Errorf("oauth grant %+v", oauth)
			}
			if oauth.ClientID != "client" || oauth.ClientSecret != "secret" || oauth.Scope != "read write" || oauth.CallbackURL != "https://app.test/callback" {
				t.Errorf("oauth client %+v", oauth)
			}
			if oauth.TokenPlacement != "url" || oauth.CredentialsPlacement != "basic_auth_header" || oauth.TokenIdentifier != "mine" || oauth.TokenHeaderPrefix != "Bearer" {
				t.Errorf("oauth placement %+v", oauth)
			}
		}},
		{"oauth2 password", `{"type":"oauth2","oauth2":{"grant_type":"password_credentials","username":"u","password":"p","headerPrefix":"Token"}}`, func(t *testing.T, auth domain.Auth) {
			oauth := auth.OAuth2
			if oauth == nil || oauth.GrantType != domain.GrantPassword || oauth.Username != "u" || oauth.Password != "p" || oauth.UsePKCE {
				t.Fatalf("oauth %+v", oauth)
			}
			if oauth.TokenPlacement != "header" || oauth.CredentialsPlacement != "body" || oauth.TokenIdentifier != "credentials" || oauth.TokenHeaderPrefix != "Token" {
				t.Errorf("oauth defaults %+v", oauth)
			}
		}},
		{"oauth2 client credentials by default", `{"type":"oauth2","oauth2":[]}`, func(t *testing.T, auth domain.Auth) {
			if auth.OAuth2 == nil || auth.OAuth2.GrantType != domain.GrantClientCredentials {
				t.Errorf("oauth %+v", auth.OAuth2)
			}
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var auth *postmanAuth
			if testCase.json != "" {
				auth = &postmanAuth{}
				if err := json.Unmarshal([]byte(testCase.json), auth); err != nil {
					t.Fatalf("unmarshal: %v", err)
				}
			}
			testCase.check(t, postmanAuthToDomain(auth, domain.AuthInherit))
		})
	}

	// A request with an auth block uses it, through the whole parser.
	collection := `{"info":{"name":"A","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
		"item":[{"name":"R","request":{"method":"GET","url":"https://a.test","auth":{"type":"bearer","bearer":[{"key":"token","value":"t"}]}}}]}`
	imported, err := ParsePostman([]byte(collection))
	if err != nil {
		t.Fatal(err)
	}
	if imported.Collection.Auth.Mode != domain.AuthNone {
		t.Errorf("a collection without auth has none, got %s", imported.Collection.Auth.Mode)
	}
	if auth := imported.Items[0].Request.Auth; auth.Mode != domain.AuthBearer || auth.Bearer.Token != "t" {
		t.Errorf("request auth %+v", auth)
	}
}

func expectMode(t *testing.T, auth domain.Auth, mode domain.AuthMode) {
	t.Helper()
	if auth.Mode != mode {
		t.Fatalf("mode %s, want %s", auth.Mode, mode)
	}
}

func TestTranslateScript(t *testing.T) {
	cases := []struct {
		name        string
		script      string
		want        string
		translated  int
		unsupported map[string]int
	}{
		{"empty", "  \n", "", 0, map[string]int{}},
		{"environment", `pm.environment.set("a", pm.environment.get("b")); pm.environment.unset("c");`, `bru.setEnvVar("a", bru.getEnvVar("b")); bru.deleteEnvVar("c");`, 3, map[string]int{}},
		{"variables", `pm.collectionVariables.set("x", pm.variables.replaceIn("{{y}}"));`, `bru.setVar("x", bru.interpolate("{{y}}"));`, 2, map[string]int{}},
		{"globals", `pm.globals.get("g")`, `bru.getGlobalEnvVar("g")`, 1, map[string]int{}},
		{"tests and status", "pm.test(\"ok\", function () {\n  pm.response.to.have.status(201);\n  pm.expect(pm.response.json().id).to.exist;\n});",
			"test(\"ok\", function () {\n  expect(res.getStatus()).to.equal(201);\n  expect(res.getBody().id).to.exist;\n});", 4, map[string]int{}},
		{"response details", `const code = pm.response.code; const t = pm.response.responseTime; const h = pm.response.headers.get("X");`,
			`const code = res.getStatus(); const t = res.getResponseTime(); const h = res.getHeader("X");`, 3, map[string]int{}},
		{"flow control", "pm.setNextRequest(null);\npostman.setNextRequest(\"Login\");\npm.execution.skipRequest();",
			"bru.runner.stopExecution();\nbru.runner.setNextRequest(\"Login\");\nbru.runner.skipRequest();", 3, map[string]int{}},
		{"iteration", `const index = pm.info.iteration; const total = pm.info.iterationCount; const row = pm.iterationData.get("id");`,
			`const index = bru.runner.iterationIndex; const total = bru.runner.totalIterations; const row = bru.runner.iterationData.get("id");`, 3, map[string]int{}},
		{"request", `pm.request.headers.add({key: "A", value: "b"}); const u = pm.request.url.toString(); const m = pm.request.method;`,
			`req.headerList.add({key: "A", value: "b"}); const u = req.getUrl(); const m = req.getMethod();`, 3, map[string]int{}},
		{"legacy tests", `tests["Status is 200"] = responseCode.code === 200;`,
			`test("Status is 200", function () { expect(Boolean(res.getStatus() === 200)).to.equal(true); });`, 2, map[string]int{}},
		{"legacy postman", `postman.setEnvironmentVariable("a", JSON.parse(responseBody).id);`, `bru.setEnvVar("a", JSON.parse(JSON.stringify(res.getBody())).id);`, 2, map[string]int{}},
		{"unsupported is commented out", "pm.visualizer.set(template, data);\nconst lib = pm.require('npm:lodash');\n// pm.vault.get('kept as a comment')",
			"// Not supported in Rivet (pm.visualizer.set): pm.visualizer.set(template, data);\n// Not supported in Rivet (pm.require): const lib = pm.require('npm:lodash');\n// pm.vault.get('kept as a comment')",
			0, map[string]int{"pm.visualizer.set": 1, "pm.require": 1}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, translated, unsupported := TranslateScript(testCase.script)
			if got != testCase.want {
				t.Errorf("script\n got %s\nwant %s", got, testCase.want)
			}
			if translated != testCase.translated {
				t.Errorf("translated %d, want %d", translated, testCase.translated)
			}
			if !reflect.DeepEqual(unsupported, testCase.unsupported) {
				t.Errorf("unsupported %v, want %v", unsupported, testCase.unsupported)
			}
		})
	}

	sameStrings(t, "notes", describeUnsupported(map[string]int{"pm.vault.get": 2, "pm.require": 1}), []string{
		"1 script line uses pm.require, which is not supported and is commented out.",
		"2 script lines use pm.vault.get, which is not supported and are commented out.",
	})
}

func parseDocument(t *testing.T, name string) Imported {
	t.Helper()
	service := NewService(Dependencies{})
	imported, err := service.parse(Input{Path: fixture(name)})
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	return imported
}

func environmentSummary(environments []ImportedEnvironment) []string {
	summary := []string{}
	for _, environment := range environments {
		entry := environment.Name
		for _, variable := range environment.Variables {
			entry += " " + variable.Name + "=" + variable.Value
		}
		summary = append(summary, entry)
	}
	return summary
}

func TestOpenAPI3(t *testing.T) {
	imported := parseDocument(t, "openapi3.yaml")
	if imported.Format != FormatOpenAPI3 || imported.Name != "Orders API" || imported.Collection.Docs != "Places and tracks orders." {
		t.Errorf("format %q name %q docs %q", imported.Format, imported.Name, imported.Collection.Docs)
	}
	sameStrings(t, "environments", environmentSummary(imported.Environments), []string{
		"Production baseUrl=https://eu.orders.example.test/v1",
		"Server 2 baseUrl=http://localhost:8080",
	})
	if auth := imported.Collection.Auth; auth.Mode != domain.AuthBearer || auth.Bearer.Token != "{{token}}" {
		t.Errorf("collection auth %+v", auth)
	}

	sameStrings(t, "top level", itemNames(imported.Items), []string{"orders", "Health check", "Sign in"})
	orders := findItem(t, imported.Items, "orders")
	if !orders.Folder || orders.Defaults.Docs != "Order operations" {
		t.Errorf("orders folder %+v", orders)
	}
	sameStrings(t, "orders", itemNames(orders.Items), []string{"List orders", "createOrder", "Get an order"})

	list := *findItem(t, imported.Items, "orders/List orders").Request
	if list.Method != "GET" || list.URL != "{{baseUrl}}/orders?status=open" || list.Auth.Mode != domain.AuthInherit {
		t.Errorf("list %s %s %s", list.Method, list.URL, list.Auth.Mode)
	}
	sameStrings(t, "list parameters", parameterSummary(list.Parameters), []string{"query:status=open", "query:limit=20 (disabled)"})
	if value, _ := header(list, "X-Request-ID"); value != "abc-123" || list.Headers[0].Disabled {
		t.Errorf("referenced header parameter %+v", list.Headers)
	}

	create := *findItem(t, imported.Items, "orders/createOrder").Request
	if create.Method != "POST" || create.Docs != "Creates an order." || create.Body.Type != domain.BodyJSON {
		t.Errorf("create %s %q %s", create.Method, create.Docs, create.Body.Type)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(create.Body.Text), &body); err != nil {
		t.Fatalf("example body is not JSON: %v\n%s", err, create.Body.Text)
	}
	want := map[string]any{
		"identifier": "3fa85f64-5717-4562-b3fc-2c963f66afa6", "quantity": float64(0), "placedAt": "2026-01-01T00:00:00Z",
		"lines": []any{map[string]any{"product": "book"}},
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("example body %v, want %v", body, want)
	}

	get := *findItem(t, imported.Items, "orders/Get an order").Request
	if get.URL != "{{baseUrl}}/orders/:orderId" {
		t.Errorf("path template %q", get.URL)
	}
	sameStrings(t, "path parameters", parameterSummary(get.Parameters), []string{"path:orderId="})
	if get.Auth.Mode != domain.AuthAPIKey || get.Auth.APIKey.Key != "api_key" || get.Auth.APIKey.Placement != domain.PlacementQuery || get.Auth.APIKey.Value != "{{apiKey}}" {
		t.Errorf("operation auth %+v", get.Auth)
	}

	health := *findItem(t, imported.Items, "Health check").Request
	if health.Auth.Mode != domain.AuthNone {
		t.Errorf("an empty security list means no auth, got %s", health.Auth.Mode)
	}

	signIn := *findItem(t, imported.Items, "Sign in").Request
	if signIn.Body.Type != domain.BodyFormURLEncoded {
		t.Errorf("sign in body %s", signIn.Body.Type)
	}
	sameStrings(t, "sign in form", formSummary(signIn.Body.Form), []string{"password=string", "username=ron"})

	// Without servers, the collection gets an empty baseUrl and a note.
	bare, err := ParseOpenAPI(map[string]any{"openapi": "3.1.0", "paths": map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(bare.Environments) != 0 || len(bare.Collection.Variables.BeforeRequest) != 1 || bare.Collection.Variables.BeforeRequest[0].Name != "baseUrl" || len(bare.Notes) != 1 {
		t.Errorf("bare document %+v", bare)
	}
	if bare.Name != "Imported API" {
		t.Errorf("default name %q", bare.Name)
	}
}

func TestSwagger2(t *testing.T) {
	imported := parseDocument(t, "swagger2.json")
	if imported.Format != FormatSwagger2 || imported.Name != "Pet Store" {
		t.Errorf("format %q name %q", imported.Format, imported.Name)
	}
	sameStrings(t, "environments", environmentSummary(imported.Environments), []string{
		"HTTP baseUrl=http://pets.example.test/api",
		"HTTPS baseUrl=https://pets.example.test/api",
	})
	if auth := imported.Collection.Auth; auth.Mode != domain.AuthBasic || auth.Basic.Username != "{{username}}" || auth.Basic.Password != "{{password}}" {
		t.Errorf("collection auth %+v", auth)
	}
	// Without tags, paths with several segments are grouped by the first one.
	sameStrings(t, "top level", itemNames(imported.Items), []string{"pets", "List pets", "Add a pet", "status"})
	sameStrings(t, "pets folder", itemNames(findItem(t, imported.Items, "pets").Items), []string{"Upload a photo"})

	list := *findItem(t, imported.Items, "List pets").Request
	if list.URL != "{{baseUrl}}/pets?kind=cat" {
		t.Errorf("list URL %q", list.URL)
	}

	add := *findItem(t, imported.Items, "Add a pet").Request
	var body map[string]any
	if err := json.Unmarshal([]byte(add.Body.Text), &body); err != nil || add.Body.Type != domain.BodyJSON {
		t.Fatalf("body parameter %s %q: %v", add.Body.Type, add.Body.Text, err)
	}
	if !reflect.DeepEqual(body, map[string]any{"name": "Rex", "age": float64(0), "vaccinated": true}) {
		t.Errorf("example body %v", body)
	}

	upload := *findItem(t, imported.Items, "pets/Upload a photo").Request
	if upload.Method != "PUT" || upload.URL != "{{baseUrl}}/pets/:petId/photo" || upload.Body.Type != domain.BodyMultipartForm {
		t.Errorf("upload %s %s %s", upload.Method, upload.URL, upload.Body.Type)
	}
	sameStrings(t, "upload form", formSummary(upload.Body.Form), []string{"caption=Sleeping", "file=@"})
	oauth := upload.Auth.OAuth2
	if upload.Auth.Mode != domain.AuthOAuth2 || oauth.GrantType != domain.GrantAuthorizationCode || !oauth.UsePKCE || oauth.Scope != "read" ||
		oauth.AuthorizationURL != "https://pets.example.test/authorize" || oauth.AccessTokenURL != "https://pets.example.test/token" {
		t.Errorf("operation oauth %+v %+v", upload.Auth, oauth)
	}
}

// parseEnvironmentFile stands in for the environments feature: it reads
// Postman ("values") and Bruno ("variables") environment exports.
func parseEnvironmentFile(path string) (domain.Environment, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return domain.Environment{}, err
	}
	var document struct {
		Name   string `json:"name"`
		Values []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
			Type  string `json:"type"`
		} `json:"values"`
		Variables []struct {
			Name   string `json:"name"`
			Value  string `json:"value"`
			Secret bool   `json:"secret"`
		} `json:"variables"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return domain.Environment{}, err
	}
	environment := domain.Environment{Name: document.Name}
	for _, value := range document.Values {
		environment.Variables = append(environment.Variables, domain.EnvironmentVariable{Name: value.Key, Value: value.Value, Type: domain.ValueString, Secret: value.Type == "secret"})
	}
	for _, variable := range document.Variables {
		environment.Variables = append(environment.Variables, domain.EnvironmentVariable{Name: variable.Name, Value: variable.Value, Type: domain.ValueString, Secret: variable.Secret})
	}
	return environment, nil
}

func TestDetectFormats(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/openapi.yaml" {
			http.NotFound(writer, request)
			return
		}
		writer.Write(readFixture(t, "openapi3.yaml"))
	}))
	defer server.Close()
	service := NewService(Dependencies{ParseEnvironment: parseEnvironmentFile})

	cases := []struct {
		name         string
		input        Input
		format       string
		previewName  string
		requests     int
		folders      int
		environments int
		summary      string
	}{
		{"cURL text", Input{Text: "  curl https://api.example.test/users -u a:b"}, FormatCurl, "users", 1, 0, 0, "Import 1 request"},
		{"Postman file", Input{Path: fixture("postman_collection.json")}, FormatPostman, "Shop API", 7, 1, 0, "Import 7 requests"},
		{"Postman environment", Input{Path: fixture("postman_environment.json")}, FormatPostmanEnvironment, "Staging", 0, 0, 1, "Import 1 environment"},
		{"Bruno environment", Input{Text: string(readFixture(t, "bruno_environment.json"))}, FormatBrunoEnvironment, "Local", 0, 0, 1, "Import 1 environment"},
		{"OpenAPI by URL", Input{URL: server.URL + "/openapi.yaml"}, FormatOpenAPI3, "Orders API", 5, 1, 2, "Import 5 requests and 2 environments"},
		{"Swagger file", Input{Path: fixture("swagger2.json")}, FormatSwagger2, "Pet Store", 4, 1, 2, "Import 4 requests and 2 environments"},
		{"empty Postman collection", Input{Text: `{"info":{"name":"Empty","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},"item":[]}`}, FormatPostman, "Empty", 0, 0, 0, "Nothing to import"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			preview, err := service.Detect(testCase.input)
			if err != nil {
				t.Fatalf("detect: %v", err)
			}
			if preview.Format != testCase.format || preview.Name != testCase.previewName {
				t.Errorf("format %q name %q, want %q %q", preview.Format, preview.Name, testCase.format, testCase.previewName)
			}
			if preview.Requests != testCase.requests || preview.Folders != testCase.folders || preview.Environments != testCase.environments {
				t.Errorf("counts %d/%d/%d, want %d/%d/%d", preview.Requests, preview.Folders, preview.Environments, testCase.requests, testCase.folders, testCase.environments)
			}
			if preview.Summary != testCase.summary {
				t.Errorf("summary %q, want %q", preview.Summary, testCase.summary)
			}
			if preview.Notes == nil {
				t.Error("notes must be a list, not null")
			}
			if (testCase.format == FormatCurl) != (preview.Request != nil) {
				t.Errorf("only a cURL preview carries its request, got %v", preview.Request)
			}
		})
	}

	failing := []struct {
		name  string
		input Input
		kind  failures.Kind
	}{
		{"nothing given", Input{Text: "   "}, failures.KindInvalidInput},
		{"missing file", Input{Path: filepath.Join(t.TempDir(), "missing.json")}, failures.KindFileNotFound},
		{"address not found", Input{URL: server.URL + "/missing"}, failures.KindNetwork},
		{"broken cURL", Input{Text: "curl -X POST"}, failures.KindImportUnrecognised},
		{"plain text", Input{Text: "hello there"}, failures.KindImportUnrecognised},
		{"unknown JSON", Input{Text: `{"hello": "there"}`}, failures.KindImportUnrecognised},
		{"Insomnia", Input{Text: `{"_type":"export","__export_format":4,"resources":[]}`}, failures.KindNotSupported},
		{"HAR", Input{Text: `{"log":{"version":"1.2","entries":[]}}`}, failures.KindNotSupported},
		{"OpenCollection", Input{Text: "opencollection: 1.0.0\ninfo:\n  name: Mine\n"}, failures.KindInvalidInput},
	}
	for _, testCase := range failing {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := service.Detect(testCase.input)
			if kind := failureKind(err); kind != testCase.kind {
				t.Errorf("kind %q, want %q (%v)", kind, testCase.kind, err)
			}
		})
	}

	// A file named after its environment falls back to the file name.
	folder := t.TempDir()
	unnamed := filepath.Join(folder, "Production.json")
	if err := os.WriteFile(unnamed, []byte(`{"values":[{"key":"a","value":"b"}],"_postman_variable_scope":"environment"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := service.Detect(Input{Path: unnamed})
	if err != nil || preview.Name != "Production" {
		t.Errorf("unnamed environment %q %v, want Production", preview.Name, err)
	}
}

// fakeCollections records what an import writes.
type fakeCollections struct {
	operations []string
	defaults   map[string]domain.Defaults
	requests   map[string]domain.Request
	failFolder bool
}

func newFakeCollections() *fakeCollections {
	return &fakeCollections{defaults: map[string]domain.Defaults{}, requests: map[string]domain.Request{}}
}

func (collections *fakeCollections) CreateCollection(name string, parent string) (string, error) {
	collections.operations = append(collections.operations, "collection "+name+" in "+parent)
	return "new-collection", nil
}

func (collections *fakeCollections) CollectionName(identifier string) string {
	return "Name of " + identifier
}

func (collections *fakeCollections) SaveCollectionDefaults(identifier string, defaults domain.Defaults) error {
	collections.operations = append(collections.operations, "defaults "+identifier)
	collections.defaults[identifier] = defaults
	return nil
}

func (collections *fakeCollections) CreateFolder(identifier string, parentPath string, name string, defaults domain.Defaults) (string, error) {
	if collections.failFolder {
		return "", errors.New("disk full")
	}
	path := strings.TrimPrefix(parentPath+"/"+name, "/")
	collections.operations = append(collections.operations, "folder "+identifier+":"+path)
	collections.defaults[identifier+":"+path] = defaults
	return path, nil
}

func (collections *fakeCollections) CreateRequest(identifier string, folderPath string, request domain.Request) (string, error) {
	path := strings.TrimPrefix(folderPath+"/"+request.Name+".yml", "/")
	collections.operations = append(collections.operations, "request "+identifier+":"+path)
	collections.requests[path] = request
	return path, nil
}

type fakeEnvironments struct {
	saved []string
	fail  string
}

func (environments *fakeEnvironments) Save(collectionIdentifier string, originalName string, environment domain.Environment) error {
	if environment.Name == environments.fail {
		return failures.New(failures.KindConflict, "An environment with this name exists.")
	}
	environments.saved = append(environments.saved, collectionIdentifier+":"+environment.Name)
	return nil
}

func TestImportIntoNewCollection(t *testing.T) {
	collections := newFakeCollections()
	environments := &fakeEnvironments{}
	service := NewService(Dependencies{Collections: collections, Environments: environments, ParseEnvironment: parseEnvironmentFile})

	report, err := service.Import(Input{Path: fixture("postman_collection.json")}, Target{Mode: "new", ParentFolder: "/work/apis", CollectionIdentifier: "ignored", FolderPath: "ignored"})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	sameStrings(t, "operations", collections.operations, []string{
		"collection Shop API in /work/apis",
		"defaults new-collection",
		"folder new-collection:Users",
		"request new-collection:Users/List users.yml",
		"request new-collection:Users/Get user.yml",
		"request new-collection:Users/Create user.yml",
		"request new-collection:Upload avatar.yml",
		"request new-collection:Sign in.yml",
		"request new-collection:Search.yml",
		"request new-collection:Health.yml",
	})
	if defaults := collections.defaults["new-collection"]; defaults.Auth.Mode != domain.AuthBearer {
		t.Errorf("collection defaults %+v", defaults)
	}
	if defaults := collections.defaults["new-collection:Users"]; defaults.Auth.Mode != domain.AuthNone || defaults.Docs == "" {
		t.Errorf("folder defaults %+v", defaults)
	}
	if report.CollectionIdentifier != "new-collection" || report.CollectionName != "Name of new-collection" {
		t.Errorf("report collection %q %q", report.CollectionIdentifier, report.CollectionName)
	}
	if report.Requests != 7 || report.Folders != 1 || report.Translated != 8 || report.FirstRequest != "Users/List users.yml" || len(report.Notes) != 2 {
		t.Errorf("report %+v", report)
	}

	// A named new collection from OpenAPI also saves its environments; a
	// failing one becomes a note.
	collections = newFakeCollections()
	environments = &fakeEnvironments{fail: "Server 2"}
	service = NewService(Dependencies{Collections: collections, Environments: environments})
	report, err = service.Import(Input{Path: fixture("openapi3.yaml")}, Target{Mode: "new", Name: "  Orders  "})
	if err != nil {
		t.Fatalf("import OpenAPI: %v", err)
	}
	if collections.operations[0] != "collection Orders in " {
		t.Errorf("first operation %q", collections.operations[0])
	}
	sameStrings(t, "environments", environments.saved, []string{"new-collection:Production"})
	if report.Environments != 1 || report.Requests != 5 || len(report.Notes) != 1 || !strings.Contains(report.Notes[0], "Server 2") {
		t.Errorf("report %+v", report)
	}
}

func TestImportIntoExistingCollection(t *testing.T) {
	collections := newFakeCollections()
	service := NewService(Dependencies{Collections: collections, Environments: &fakeEnvironments{}})

	// A collection with defaults goes in a folder of its own.
	report, err := service.Import(Input{Path: fixture("postman_collection.json")}, Target{Mode: "existing", CollectionIdentifier: "mine", FolderPath: "imports"})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if collections.operations[0] != "folder mine:imports/Shop API" || collections.operations[1] != "folder mine:imports/Shop API/Users" {
		t.Errorf("operations %q", collections.operations[:2])
	}
	if defaults := collections.defaults["mine:imports/Shop API"]; defaults.Auth.Mode != domain.AuthBearer {
		t.Errorf("the wrapper folder should hold the collection defaults, got %+v", defaults)
	}
	if report.Folders != 2 || report.Requests != 7 || report.CollectionIdentifier != "mine" {
		t.Errorf("report %+v", report)
	}

	// A cURL command lands in the folder, under the name chosen.
	collections = newFakeCollections()
	service = NewService(Dependencies{Collections: collections, Environments: &fakeEnvironments{}})
	report, err = service.Import(Input{Text: "curl https://api.example.test/users"}, Target{Mode: "existing", CollectionIdentifier: "mine", FolderPath: "users", RequestName: "All users"})
	if err != nil {
		t.Fatalf("import cURL: %v", err)
	}
	sameStrings(t, "operations", collections.operations, []string{"request mine:users/All users.yml"})
	if report.FirstRequest != "users/All users.yml" || report.Requests != 1 || report.Folders != 0 {
		t.Errorf("report %+v", report)
	}

	// A failing write stops the import with the error.
	collections = newFakeCollections()
	collections.failFolder = true
	service = NewService(Dependencies{Collections: collections, Environments: &fakeEnvironments{}})
	if _, err := service.Import(Input{Path: fixture("postman_collection.json")}, Target{Mode: "new"}); err == nil {
		t.Error("want the folder error")
	}
}

func (collections *fakeCollections) Batch(_ string, work func() error) error { return work() }

// Some exports, such as Sage Intacct's, give the parts of a URL and no raw
// address.
func TestPostmanURLFromItsParts(t *testing.T) {
	for source, want := range map[string]string{
		`{"host":["{{baseUrl}}"],"path":["objects","vendor",":key"],"query":[],"variable":[{"key":"key","value":"49"}]}`: "{{baseUrl}}/objects/vendor/:key",
		`{"protocol":"https","host":["api","example","test"],"port":"8443","path":["v1","users"],"hash":"top"}`:          "https://api.example.test:8443/v1/users#top",
		`{"host":["{{baseUrl}}"],"path":["users"],"query":[{"key":"page","value":"1"},{"key":"flag","value":null}]}`:     "{{baseUrl}}/users?page=1&flag",
		`{"host":["{{baseUrl}}"],"path":["users"],"query":[{"key":"page","value":"1","disabled":true}]}`:                 "{{baseUrl}}/users",
		`{"protocol":"http","host":"localhost","path":"/users/1"}`:                                                       "http://localhost/users/1",
		`{"host":["{{baseUrl}}"],"path":[{"type":"string","value":"users"},"all",""]}`:                                   "{{baseUrl}}/users/all/",
		`{"raw":"{{baseUrl}}/raw?x=1","host":["ignored"],"path":["ignored"],"query":[{"key":"x","value":"1"}]}`:          "{{baseUrl}}/raw?x=1",
	} {
		collection := `{"info":{"name":"URLs","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},"item":[{"name":"One","request":{"method":"GET","url":` + source + `}}]}`
		imported, err := ParsePostman([]byte(collection))
		if err != nil {
			t.Fatal(err)
		}
		if got := imported.Items[0].Request.URL; got != want {
			t.Errorf("%s\n got %s\nwant %s", source, got, want)
		}
	}
}
