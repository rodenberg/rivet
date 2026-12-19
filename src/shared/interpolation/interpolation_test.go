package interpolation

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// layer builds a layer of plain values.
func layer(scope string, values map[string]string) Layer {
	stored := map[string]Value{}
	for name, raw := range values {
		stored[name] = Value{Raw: raw}
	}
	return Layer{Scope: scope, Label: scope, Values: stored}
}

func TestPrecedenceFollowsLayerOrder(t *testing.T) {
	scopes := []string{ScopeData, ScopeRuntime, ScopeRequest, ScopeFolder, ScopeEnvironment, ScopeCollection, ScopeGlobal}
	for winner := range scopes {
		layers := []Layer{}
		for position, scope := range scopes {
			// Every scope from the winner down defines "name"; the ones
			// above it do not, so the winner must be the first that does.
			if position >= winner {
				layers = append(layers, layer(scope, map[string]string{"name": scope}))
			} else {
				layers = append(layers, layer(scope, map[string]string{"other": scope}))
			}
		}
		context := &Context{Layers: layers}
		if got := context.FillText("{{name}}"); got != scopes[winner] {
			t.Errorf("with %s the first defining scope: got %q, want %q", scopes[winner], got, scopes[winner])
		}
		value, found, ok := context.Lookup("name")
		if !ok || value.Raw != scopes[winner] || found.Scope != scopes[winner] {
			t.Errorf("Lookup with %s first: got %+v from %q (%v)", scopes[winner], value, found.Scope, ok)
		}
	}
}

func TestNestedVariables(t *testing.T) {
	context := &Context{Layers: []Layer{
		layer(ScopeRequest, map[string]string{"path": "{{version}}/orders"}),
		layer(ScopeEnvironment, map[string]string{"baseUrl": "https://{{host}}:{{port}}", "host": "api.example.test", "version": "v{{major}}"}),
		layer(ScopeCollection, map[string]string{"port": "8443", "major": "2"}),
	}}
	result := context.Fill("{{baseUrl}}/{{path}}")
	if want := "https://api.example.test:8443/v2/orders"; result.Text != want {
		t.Fatalf("got %q, want %q", result.Text, want)
	}
	if len(result.Unresolved) != 0 || len(result.Cycles) != 0 {
		t.Errorf("unexpected report: unresolved %v, cycles %v", result.Unresolved, result.Cycles)
	}

	// Text without variables comes back unchanged.
	if got := context.FillText("plain { text }"); got != "plain { text }" {
		t.Errorf("plain text changed: %q", got)
	}
	// Spaces inside the braces are allowed.
	if got := context.FillText("{{ host }}"); got != "api.example.test" {
		t.Errorf("spaced variable: got %q", got)
	}
}

func TestCycleIsLeftAsWritten(t *testing.T) {
	cases := []struct {
		name   string
		values map[string]string
		text   string
		want   string
	}{
		{"self", map[string]string{"a": "{{a}}"}, "x {{a}} y", "x {{a}} y"},
		{"pair", map[string]string{"a": "{{b}}", "b": "{{a}}"}, "{{a}}", "{{a}}"},
		{"three", map[string]string{"a": "1{{b}}", "b": "2{{c}}", "c": "3{{a}}"}, "{{a}}", "123{{a}}"},
		{"object path back to itself", map[string]string{"user": `{"name":"{{user.name}}"}`}, "{{user.name}}", "{{user.name}}"},
		{"object path through another variable", map[string]string{"a": "{{user.a}}", "user": `{"a":"{{a}}"}`}, "{{a}}", "{{a}}"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			context := &Context{Layers: []Layer{layer(ScopeEnvironment, testCase.values)}}
			result := context.Fill(testCase.text)
			if result.Text != testCase.want {
				t.Errorf("got %q, want %q", result.Text, testCase.want)
			}
			if len(result.Cycles) == 0 {
				t.Errorf("no cycle reported")
			}
		})
	}
}

func TestUndefinedVariableIsLeftAsWritten(t *testing.T) {
	context := &Context{Layers: []Layer{layer(ScopeEnvironment, map[string]string{"known": "yes"})}}
	result := context.Fill("{{known}} {{missing}} {{ missing }} {{$notADynamicVariable}} {{process.env.NOPE}} {{$oauth2.x.access_token}}")
	want := "yes {{missing}} {{ missing }} {{$notADynamicVariable}} {{process.env.NOPE}} {{$oauth2.x.access_token}}"
	if result.Text != want {
		t.Errorf("got %q, want %q", result.Text, want)
	}
	wantUnresolved := []string{"missing", "$notADynamicVariable", "process.env.NOPE", "$oauth2.x.access_token"}
	if !reflect.DeepEqual(result.Unresolved, wantUnresolved) {
		t.Errorf("unresolved: got %v, want %v (each once)", result.Unresolved, wantUnresolved)
	}
	// A nested value with an undefined variable keeps that part as written.
	context.Layers[0].Values["outer"] = Value{Raw: "a-{{inner}}"}
	if got := context.FillText("{{outer}}"); got != "a-{{inner}}" {
		t.Errorf("nested undefined: got %q", got)
	}
}

func TestObjectPaths(t *testing.T) {
	user := `{"name":"Ada","tags":["math","code"],"address":{"city":"London"},"full name":"Ada Lovelace","age":36,"admin":true,"spouse":null}`
	servers := `[{"host":"one.test","port":8080},{"host":"{{secondHost}}","port":8081}]`
	context := &Context{Layers: []Layer{
		{Scope: ScopeEnvironment, Values: map[string]Value{
			"user":       {Raw: user, Type: "object"},
			"servers":    {Raw: servers, Type: "object"},
			"secondHost": {Raw: "two.test"},
			"dotted.key": {Raw: "literal wins"},
			"notJSON":    {Raw: "plain"},
		}},
	}}
	cases := map[string]string{
		"{{user.name}}":            "Ada",
		"{{user.tags[1]}}":         "code",
		"{{user.address.city}}":    "London",
		"{{user['full name']}}":    "Ada Lovelace",
		`{{user["full name"]}}`:    "Ada Lovelace",
		"{{user.age}}":             "36",
		"{{user.admin}}":           "true",
		"{{user.spouse}}":          "null",
		"{{user.tags}}":            `["math","code"]`,
		"{{user.address}}":         `{"city":"London"}`,
		"{{servers[0].port}}":      "8080",
		"{{servers[1].host}}":      "two.test",
		"{{dotted.key}}":           "literal wins",
		"{{user.missing}}":         "{{user.missing}}",
		"{{user.tags[5]}}":         "{{user.tags[5]}}",
		"{{servers[x].host}}":      "{{servers[x].host}}",
		"{{notJSON.field}}":        "{{notJSON.field}}",
		"{{unknownBase.field}}":    "{{unknownBase.field}}",
		"{{user.name.deeper}}":     "{{user.name.deeper}}",
		"{{servers[0].port}}:path": "8080:path",
	}
	for text, want := range cases {
		if got := context.FillText(text); got != want {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}

	if got, ok := SelectPath(`{"a":[1.5,2]}`, ".a[0]"); !ok || got != "1.5" {
		t.Errorf("SelectPath: got %q (%v)", got, ok)
	}
	if _, ok := SelectPath("not json", ".a"); ok {
		t.Errorf("SelectPath on text should fail")
	}
}

func TestProcessEnvironment(t *testing.T) {
	context := &Context{ProcessEnvironment: map[string]string{"API_KEY": "secret-from-dotenv", "EMPTY": ""}}
	result := context.Fill("key={{process.env.API_KEY}} empty=[{{process.env.EMPTY}}] missing={{process.env.MISSING}}")
	if want := "key=secret-from-dotenv empty=[] missing={{process.env.MISSING}}"; result.Text != want {
		t.Errorf("got %q, want %q", result.Text, want)
	}
	if !reflect.DeepEqual(result.Unresolved, []string{"process.env.MISSING"}) {
		t.Errorf("unresolved: %v", result.Unresolved)
	}
	// A layer variable named like the process one does not shadow it.
	context.Layers = []Layer{layer(ScopeRuntime, map[string]string{"process.env.API_KEY": "layer"})}
	if got := context.FillText("{{process.env.API_KEY}}"); got != "secret-from-dotenv" {
		t.Errorf("process variable: got %q", got)
	}
}

func TestPromptVariables(t *testing.T) {
	texts := []string{"{{?Order number}}/items", "{{ ?Order number }} and {{?Reason}}", "{{plain}}"}
	if got := PromptQuestions(texts...); !reflect.DeepEqual(got, []string{"Order number", "Reason"}) {
		t.Errorf("PromptQuestions: got %v", got)
	}
	if got := PromptQuestion("? Why "); got != "Why" {
		t.Errorf("PromptQuestion: got %q", got)
	}
	if got := References("{{a}} {{ a }} {{b}} {{?c}}"); !reflect.DeepEqual(got, []string{"a", "b", "?c"}) {
		t.Errorf("References: got %v", got)
	}

	context := &Context{PromptAnswers: map[string]string{"Order number": "42"}}
	result := context.Fill("/orders/{{?Order number}}/{{ ? Order number }}?reason={{?Reason}}")
	if want := "/orders/42/42?reason={{?Reason}}"; result.Text != want {
		t.Errorf("got %q, want %q", result.Text, want)
	}
	if !reflect.DeepEqual(result.Unresolved, []string{"?Reason"}) {
		t.Errorf("unresolved: %v", result.Unresolved)
	}
}

// dynamicCount is about how many dynamic variables Bruno lists.
const dynamicCount = 100

func TestEveryDynamicVariable(t *testing.T) {
	names := DynamicNames()
	if len(names) < dynamicCount {
		t.Errorf("only %d dynamic variables, expected about 120", len(names))
	}
	for _, required := range []string{"guid", "timestamp", "isoTimestamp", "randomUUID", "randomInt", "randomEmail", "randomFirstName", "randomLoremParagraph"} {
		if _, ok := Dynamic(required); !ok {
			t.Errorf("missing dynamic variable %s", required)
		}
	}
	for _, name := range names {
		value, ok := Dynamic(name)
		if !ok {
			t.Errorf("%s is listed but not found", name)
			continue
		}
		if strings.TrimSpace(value) == "" {
			t.Errorf("%s gave an empty value", name)
		}
		filled := (&Context{}).Fill("{{$" + name + "}}")
		if strings.Contains(filled.Text, "{{") || len(filled.Unresolved) != 0 {
			t.Errorf("{{$%s}} was not filled: %q", name, filled.Text)
		}
	}
	if _, ok := Dynamic("nope"); ok {
		t.Errorf("an unknown dynamic variable was found")
	}

	// Formats of the variables scripts depend on.
	guid, _ := Dynamic("guid")
	if _, err := uuid.Parse(guid); err != nil {
		t.Errorf("guid %q is not a UUID: %v", guid, err)
	}
	timestamp, _ := Dynamic("timestamp")
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || time.Since(time.Unix(seconds, 0)).Abs() > time.Minute {
		t.Errorf("timestamp %q is not the current Unix time", timestamp)
	}
	iso, _ := Dynamic("isoTimestamp")
	if _, err := time.Parse("2006-01-02T15:04:05.000Z", iso); err != nil {
		t.Errorf("isoTimestamp %q: %v", iso, err)
	}
	integer, _ := Dynamic("randomInt")
	if number, err := strconv.Atoi(integer); err != nil || number < 0 || number > 1000 {
		t.Errorf("randomInt %q is not in 0..1000", integer)
	}
	boolean, _ := Dynamic("randomBoolean")
	if _, err := strconv.ParseBool(boolean); err != nil {
		t.Errorf("randomBoolean %q", boolean)
	}
	nano, _ := Dynamic("randomNanoId")
	if len(nano) != 21 || strings.Trim(nano, nanoIDAlphabet) != "" {
		t.Errorf("randomNanoId %q", nano)
	}
	if got := NanoID(5); len(got) != 5 {
		t.Errorf("NanoID(5) = %q", got)
	}
	dataURI, _ := Dynamic("randomImageDataUri")
	if !strings.HasPrefix(dataURI, "data:image/png;base64,") {
		t.Errorf("randomImageDataUri %q", dataURI)
	}

	// A new value each time one is used, even twice in one text.
	twice := (&Context{}).FillText("{{$guid}} {{$guid}}")
	parts := strings.Fields(twice)
	if len(parts) != 2 || parts[0] == parts[1] {
		t.Errorf("two uses gave the same value: %q", twice)
	}
}

func TestSecretsAreReported(t *testing.T) {
	context := &Context{
		Layers: []Layer{{Scope: ScopeEnvironment, Values: map[string]Value{
			"password":    {Raw: "hunter2", Secret: true},
			"emptySecret": {Raw: "", Secret: true},
			"credentials": {Raw: `{"token":"abc123"}`, Secret: true},
			"wrapper":     {Raw: "pw={{password}}"},
			"public":      {Raw: "visible"},
		}}},
		OAuth: func(reference string) (string, bool) {
			if reference == "$oauth2.credentials.access_token" {
				return "oauth-token", true
			}
			return "", false
		},
	}
	result := context.Fill("{{public}} {{password}} {{emptySecret}} {{credentials.token}} {{wrapper}} {{$oauth2.credentials.access_token}} {{$oauth2.other.access_token}}")
	if want := "visible hunter2  abc123 pw=hunter2 oauth-token {{$oauth2.other.access_token}}"; result.Text != want {
		t.Errorf("got %q, want %q", result.Text, want)
	}
	wantSecrets := []string{"hunter2", "abc123", "hunter2", "oauth-token"}
	if !reflect.DeepEqual(result.Secrets, wantSecrets) {
		t.Errorf("secrets: got %v, want %v", result.Secrets, wantSecrets)
	}
	for _, secret := range result.Secrets {
		if secret == "visible" {
			t.Errorf("a public value was reported as a secret")
		}
	}
}

func TestEntriesMarkOverridden(t *testing.T) {
	context := &Context{Layers: []Layer{
		{Scope: ScopeRuntime, Label: "runtime", Values: map[string]Value{"token": {Raw: "fresh"}}},
		{Scope: ScopeEnvironment, Label: "Staging", Values: map[string]Value{"token": {Raw: "stale", Secret: true}, "baseUrl": {Raw: "https://staging.test"}}},
		{Scope: ScopeGlobal, Label: "Globals", Values: map[string]Value{"baseUrl": {Raw: "https://global.test"}, "zeta": {Raw: "z"}}},
	}}
	want := []Entry{
		{Name: "token", Value: "fresh", Scope: ScopeRuntime, Label: "runtime"},
		{Name: "baseUrl", Value: "https://staging.test", Scope: ScopeEnvironment, Label: "Staging"},
		{Name: "token", Value: "stale", Scope: ScopeEnvironment, Label: "Staging", Secret: true, Overridden: true},
		{Name: "baseUrl", Value: "https://global.test", Scope: ScopeGlobal, Label: "Globals", Overridden: true},
		{Name: "zeta", Value: "z", Scope: ScopeGlobal, Label: "Globals"},
	}
	if got := context.Entries(); !reflect.DeepEqual(got, want) {
		t.Errorf("entries:\n got %+v\nwant %+v", got, want)
	}
}

func TestValidName(t *testing.T) {
	for _, name := range []string{"baseUrl", "base_url", "base-url", "user.name", "v2"} {
		if !ValidName(name) {
			t.Errorf("%q should be valid", name)
		}
	}
	for _, name := range []string{"", "has space", "a{b", "a}b", "$dollar"} {
		if ValidName(name) {
			t.Errorf("%q should be invalid", name)
		}
	}
}
