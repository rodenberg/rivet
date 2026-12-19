package scripting

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"rivet/src/domain"
)

// sharedEngine compiles the prelude and the libraries once for every test.
var sharedEngine = NewEngine()

// testTimeout is the script time limit of a test session.
const testTimeout = 10 * time.Second

// fakeHost records what scripts do with the Host.
type fakeHost struct {
	mutex       sync.Mutex
	variables   map[string]map[string]any
	logs        []string
	cookies     map[string]map[string]string
	sent        []map[string]any
	ran         []string
	reset       []string
	modules     map[string]string
	modulesRead []string
}

func newFakeHost() *fakeHost {
	return &fakeHost{
		variables: map[string]map[string]any{},
		cookies:   map[string]map[string]string{},
		modules:   map[string]string{},
	}
}

func (fake *fakeHost) scope(name string) map[string]any {
	if fake.variables[name] == nil {
		fake.variables[name] = map[string]any{}
	}
	return fake.variables[name]
}

func (fake *fakeHost) host() Host {
	return Host{
		GetVariable: func(scope string, name string) (any, bool) {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			value, found := fake.scope(scope)[name]
			return value, found
		},
		SetVariable: func(scope string, name string, value any) error {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			fake.scope(scope)[name] = value
			return nil
		},
		DeleteVariable: func(scope string, name string) {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			delete(fake.scope(scope), name)
		},
		AllVariables: func(scope string) map[string]any {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			copied := map[string]any{}
			for key, value := range fake.scope(scope) {
				copied[key] = value
			}
			return copied
		},
		DeleteAllVariables: func(scope string) {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			fake.variables[scope] = map[string]any{}
		},
		EnvironmentName: func() string { return "Staging" },
		CollectionName:  func() string { return "Pets" },
		CollectionPath:  func() string { return "/collections/pets" },
		ProcessEnvironment: func(name string) string {
			if name == "HOME_TOKEN" {
				return "from-process"
			}
			return ""
		},
		Interpolate: func(text string) string { return strings.ReplaceAll(text, "{{host}}", "api.test") },
		SendRequest: func(_ context.Context, options map[string]any) (map[string]any, error) {
			fake.mutex.Lock()
			fake.sent = append(fake.sent, options)
			fake.mutex.Unlock()
			status := 200
			if strings.Contains(fmt.Sprint(options["url"]), "missing") {
				status = 404
			}
			return map[string]any{"status": status, "data": map[string]any{"echo": options["url"]}, "headers": map[string]any{}}, nil
		},
		RunRequest: func(_ context.Context, path string) (map[string]any, error) {
			fake.mutex.Lock()
			fake.ran = append(fake.ran, path)
			fake.mutex.Unlock()
			return map[string]any{"status": 201, "body": "ran " + path}, nil
		},
		OAuthCredential: func(reference string) string {
			if reference == "$oauth2.main.access_token" {
				return "oauth-access"
			}
			return ""
		},
		ResetOAuth: func(identifier string) {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			fake.reset = append(fake.reset, identifier)
		},
		Cookies: func(address string) []map[string]any {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			list := []map[string]any{}
			for name, value := range fake.cookies[address] {
				list = append(list, map[string]any{"name": name, "value": value})
			}
			return list
		},
		SetCookie: func(address string, cookie map[string]any) error {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			if fake.cookies[address] == nil {
				fake.cookies[address] = map[string]string{}
			}
			fake.cookies[address][fmt.Sprint(cookie["name"])] = fmt.Sprint(cookie["value"])
			return nil
		},
		DeleteCookie: func(address string, name string) {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			delete(fake.cookies[address], name)
		},
		ClearCookies: func(address string) {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			if address == "" {
				fake.cookies = map[string]map[string]string{}
				return
			}
			delete(fake.cookies, address)
		},
		Log: func(level string, text string, source string) {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			fake.logs = append(fake.logs, level+"|"+text+"|"+source)
		},
		ReadModule: func(path string) (string, error) {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			fake.modulesRead = append(fake.modulesRead, path)
			source, found := fake.modules[path]
			if !found {
				return "", errors.New("no module " + path)
			}
			return source, nil
		},
	}
}

func sampleRequest() RequestData {
	return RequestData{
		Name:              "Get pet",
		URL:               "https://api.test/pets/{id}?limit=5#top",
		Method:            "GET",
		Headers:           []domain.Header{{Name: "Accept", Value: "application/json"}, {Name: "X-Trace", Value: "abc"}},
		BodyType:          "json",
		Body:              `{"name":"Rex"}`,
		PathParams:        []domain.KeyValue{{Name: "id", Value: "42"}},
		Timeout:           1000,
		MaxRedirects:      5,
		AuthMode:          "bearer",
		Tags:              []string{"smoke"},
		ExecutionMode:     "standalone",
		ParseResponseJSON: true,
	}
}

func sampleResponse() ResponseData {
	return ResponseData{
		Status:     200,
		StatusText: "OK",
		Headers: []domain.Header{
			{Name: "Content-Type", Value: "application/json"},
			{Name: "Set-Cookie", Value: "a=1"},
			{Name: "set-cookie", Value: "b=2"},
		},
		Text: `{"id":42,"name":"Rex","tags":["good","dog"],"owner":{"name":"Ron","address":{"city":"Austin"}},` +
			`"items":[{"type":"toy","amount":3,"name":"ball"},{"type":"food","amount":7,"name":"bone"},{"type":"toy","amount":1,"name":"rope"}]}`,
		JSON: map[string]any{
			"id": 42.0, "name": "Rex", "tags": []any{"good", "dog"},
			"owner": map[string]any{"name": "Ron", "address": map[string]any{"city": "Austin"}},
			"items": []any{
				map[string]any{"type": "toy", "amount": 3.0, "name": "ball"},
				map[string]any{"type": "food", "amount": 7.0, "name": "bone"},
				map[string]any{"type": "toy", "amount": 1.0, "name": "rope"},
			},
		},
		ResponseTime: 123,
		URL:          "https://api.test/pets/42",
		HeadersSize:  100,
		BodySize:     250,
	}
}

type sessionOptions struct {
	host    Host
	request RequestData
	runner  RunnerData
	timeout time.Duration
	context context.Context
}

func newSession(t *testing.T, options sessionOptions) *Session {
	t.Helper()
	if options.timeout == 0 {
		options.timeout = testTimeout
	}
	if options.context == nil {
		options.context = context.Background()
	}
	session, err := sharedEngine.NewSession(options.context, options.host, options.request, options.runner, options.timeout)
	if err != nil {
		t.Fatalf("starting a session: %v", err)
	}
	return session
}

// mustRun runs a script and fails the test on a script error.
func mustRun(t *testing.T, session *Session, phase string, code string) {
	t.Helper()
	if scriptError := session.Run(phase, "request", code); scriptError != nil {
		t.Fatalf("script failed: %s (line %d)\n%s", scriptError.Message, scriptError.Line, scriptError.Stack)
	}
}

// evaluate reads a JavaScript expression from the session.
func evaluate(t *testing.T, session *Session, expression string) any {
	t.Helper()
	value, err := session.Evaluate(expression)
	if err != nil {
		t.Fatalf("evaluating %s: %v", expression, err)
	}
	return value
}

// expectTrue checks that each JavaScript expression is true.
func expectTrue(t *testing.T, session *Session, expressions ...string) {
	t.Helper()
	for _, expression := range expressions {
		if value := evaluate(t, session, expression); value != true {
			t.Errorf("%s = %v, want true", expression, value)
		}
	}
}

func TestRequestMethods(t *testing.T) {
	session := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest()})
	expectTrue(t, session,
		`req.getUrl() === "https://api.test/pets/{id}?limit=5#top"`,
		`req.url === req.getUrl()`,
		`req.getHost() === "api.test"`,
		`req.getPath() === "/pets/{id}"`,
		`req.getQueryString() === "limit=5"`,
		`req.getPathParams().id === "42"`,
		`req.getMethod() === "GET"`,
		`req.getName() === "Get pet"`,
		`req.getAuthMode() === "bearer"`,
		`req.getTags()[0] === "smoke"`,
		`req.getHeader("accept") === "application/json"`,
		`req.getHeaders()["X-Trace"] === "abc"`,
		`req.getBody().name === "Rex"`,
		`req.getBody({ raw: true }) === '{"name":"Rex"}'`,
		`req.getTimeout() === 1000`,
		`req.getExecutionMode() === "standalone"`,
	)
	mustRun(t, session, PhaseBeforeRequest, `
		req.setUrl("https://api.test/pets/7");
		req.method = "post";
		req.setHeader("accept", "text/plain");
		req.setHeaders({ "X-New": 1 });
		req.deleteHeader("x-trace");
		req.setBody({ name: "Fido", age: 3 });
		req.setTimeout(2500);
		req.setMaxRedirects(0);
		req.disableParsingResponseJson();
	`)
	request, err := session.Request()
	if err != nil {
		t.Fatalf("reading the request: %v", err)
	}
	if request.URL != "https://api.test/pets/7" || request.Method != "POST" || request.Timeout != 2500 || request.MaxRedirects != 0 || request.ParseResponseJSON {
		t.Fatalf("request = %+v", request)
	}
	if len(request.Headers) != 2 || request.Headers[0] != (domain.Header{Name: "Accept", Value: "text/plain"}) || request.Headers[1] != (domain.Header{Name: "X-New", Value: "1"}) {
		t.Fatalf("headers = %+v", request.Headers)
	}
	if request.Body != `{"name":"Fido","age":3}` || request.BodyType != "json" {
		t.Fatalf("body = %s (%s)", request.Body, request.BodyType)
	}

	// Form bodies read and write as objects.
	form := sampleRequest()
	form.BodyType = "form-urlencoded"
	form.Body = ""
	form.Form = []FormValue{{Name: "user", Value: "ron"}}
	formSession := newSession(t, sessionOptions{host: newFakeHost().host(), request: form})
	expectTrue(t, formSession, `req.getBody().user === "ron"`)
	mustRun(t, formSession, PhaseBeforeRequest, `req.setBody({ user: "ana", count: 2 });`)
	formRequest, _ := formSession.Request()
	if len(formRequest.Form) != 2 || formRequest.Form[0] != (FormValue{Name: "user", Value: "ana"}) || formRequest.Form[1] != (FormValue{Name: "count", Value: "2"}) {
		t.Fatalf("form = %+v", formRequest.Form)
	}

	// A request without a body becomes text or JSON.
	empty := sampleRequest()
	empty.BodyType = "none"
	empty.Body = ""
	emptySession := newSession(t, sessionOptions{host: newFakeHost().host(), request: empty})
	mustRun(t, emptySession, PhaseBeforeRequest, `req.setBody("plain text");`)
	if emptyRequest, _ := emptySession.Request(); emptyRequest.BodyType != "text" || emptyRequest.Body != "plain text" {
		t.Fatalf("text body = %+v", emptyRequest)
	}
}

func TestHeaderList(t *testing.T) {
	session := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest()})
	expectTrue(t, session,
		`req.headerList.get("ACCEPT") === "application/json"`,
		`req.headerList.one("x-trace").key === "X-Trace"`,
		`req.headerList.has("x-trace") && req.headerList.has("x-trace", "abc") && !req.headerList.has("x-trace", "nope")`,
		`req.headerList.count() === 2`,
		`req.headerList.indexOf("x-trace") === 1 && req.headerList.indexOf({ key: "Accept" }) === 0`,
		`req.headerList.toObject()["x-trace"] === "abc"`,
		`req.headerList.toString() === "Accept: application/json\nX-Trace: abc"`,
		`req.headerList.map(function (item) { return item.key; }).join() === "Accept,X-Trace"`,
		`req.headerList.find("accept").value === "application/json"`,
		`req.headerList.filter(function (item) { return item.key[0] === "X"; }).length === 1`,
		`JSON.stringify(req.headerList) === '[{"key":"Accept","value":"application/json"},{"key":"X-Trace","value":"abc"}]'`,
	)
	mustRun(t, session, PhaseBeforeRequest, `
		req.headerList.add({ key: "X-One", value: 1 });
		req.headerList.upsert({ key: "accept", value: "text/html" });
		req.headerList.upsert({ key: "X-Two", value: "2" });
		req.headerList.remove("x-trace");
		req.headerList.remove(function (item) { return item.key === "X-One"; });
		req.headerList.assimilate({ "X-Three": "3", "X-Two": "two" });
	`)
	request, _ := session.Request()
	expected := []domain.Header{{Name: "Accept", Value: "text/html"}, {Name: "X-Two", Value: "two"}, {Name: "X-Three", Value: "3"}}
	if fmt.Sprint(request.Headers) != fmt.Sprint(expected) {
		t.Fatalf("headers = %+v, want %+v", request.Headers, expected)
	}
	mustRun(t, session, PhaseBeforeRequest, `req.headerList.repopulate([{ key: "Only", value: "one" }]);`)
	if request, _ := session.Request(); len(request.Headers) != 1 || request.Headers[0].Name != "Only" {
		t.Fatalf("repopulated headers = %+v", request.Headers)
	}
	// The header list and req.setHeader share the same rows, also after a delete.
	mustRun(t, session, PhaseBeforeRequest, `req.deleteHeader("only"); req.setHeader("After", "delete");`)
	expectTrue(t, session, `req.headerList.get("after") === "delete" && req.headerList.count() === 1`)

	// The response header list is read-only.
	if err := session.SetResponse(sampleResponse()); err != nil {
		t.Fatalf("setting the response: %v", err)
	}
	expectTrue(t, session, `res.headerList.get("content-type") === "application/json"`, `res.headerList.count() === 3`)
	scriptError := session.Run(PhaseAfterResponse, "request", `res.headerList.add({ key: "X", value: "y" });`)
	if scriptError == nil || !strings.Contains(scriptError.Message, "cannot be changed") {
		t.Fatalf("changing the response headers: %+v", scriptError)
	}
}

func TestResponseMethods(t *testing.T) {
	session := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest()})
	if err := session.SetResponse(sampleResponse()); err != nil {
		t.Fatalf("setting the response: %v", err)
	}
	expectTrue(t, session,
		`res.status === 200 && res.getStatus() === 200`,
		`res.statusText === "OK" && res.getStatusText() === "OK"`,
		`res.getHeader("Content-Type") === "application/json"`,
		`res.headers["set-cookie"] === "a=1, b=2"`,
		`res.getHeaders()["content-type"] === "application/json"`,
		`res.body.name === "Rex" && res.getBody().id === 42`,
		`res.getUrl() === "https://api.test/pets/42" && res.url === res.getUrl()`,
		`res.getResponseTime() === 123 && res.responseTime === 123`,
		`res.getSize().header === 100 && res.getSize().body === 250 && res.getSize().total === 350`,
	)
	mustRun(t, session, PhaseAfterResponse, `res.setBody({ replaced: true });`)
	expectTrue(t, session, `res.getBody().replaced === true`)

	// With JSON parsing off, the body stays text.
	request := sampleRequest()
	request.ParseResponseJSON = false
	textSession := newSession(t, sessionOptions{host: newFakeHost().host(), request: request})
	if err := textSession.SetResponse(sampleResponse()); err != nil {
		t.Fatalf("setting the response: %v", err)
	}
	expectTrue(t, textSession, `typeof res.body === "string" && res.body.indexOf('"id":42') > 0`)
}

func TestResponseQuery(t *testing.T) {
	session := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest()})
	if err := session.SetResponse(sampleResponse()); err != nil {
		t.Fatalf("setting the response: %v", err)
	}
	expectTrue(t, session,
		`res("name") === "Rex"`,
		`res("owner.address.city") === "Austin"`,
		`res("tags[1]") === "dog"`,
		`res("items[-1].name") === "rope"`,
		`res("items.name").join() === "ball,bone,rope"`,
		`res("..city")[0] === "Austin"`,
		`res("..amount").join() === "3,7,1"`,
		`res("items[?]", { type: "toy" }).length === 2`,
		`res("items[?]", function (item) { return item.amount > 5; })[0].name === "bone"`,
		`res("items[*]").length === 3`,
		`res("missing") === undefined`,
		`res("owner.missing.deeper") === undefined`,
		`res() === res.body`,
	)
}

func TestVariableMethods(t *testing.T) {
	fake := newFakeHost()
	fake.scope("folder")["folderValue"] = "from-folder"
	fake.scope("request")["requestValue"] = "from-request"
	fake.scope("environment")["base"] = "https://api.test"
	session := newSession(t, sessionOptions{host: fake.host(), request: sampleRequest()})
	mustRun(t, session, PhaseBeforeRequest, `
		bru.setVar("token", "abc");
		bru.setVar("object", { nested: [1, 2] });
		bru.setVar("nothing", undefined);
		bru.setEnvVar("envValue", 5);
		bru.setGlobalEnvVar("globalValue", true);
		bru.setCollectionVar("collectionValue", "c");
		bru.deleteVar("nothing");
	`)
	if fake.scope("runtime")["token"] != "abc" || fake.scope("environment")["envValue"] != int64(5) || fake.scope("global")["globalValue"] != true ||
		fake.scope("collection")["collectionValue"] != "c" {
		t.Fatalf("variables = %+v", fake.variables)
	}
	if _, found := fake.scope("runtime")["nothing"]; found {
		t.Fatalf("deleteVar kept the variable")
	}
	expectTrue(t, session,
		`bru.getVar("token") === "abc"`,
		`bru.getVar("object").nested[1] === 2`,
		`bru.hasVar("token") && !bru.hasVar("nothing")`,
		`bru.getVar("unknown") === undefined`,
		`bru.getAllVars().token === "abc"`,
		`bru.getEnvVar("base") === "https://api.test" && bru.hasEnvVar("envValue")`,
		`bru.getAllEnvVars().envValue === 5`,
		`bru.getGlobalEnvVar("globalValue") === true && bru.hasGlobalEnvVar("globalValue")`,
		`bru.getCollectionVar("collectionValue") === "c" && bru.hasCollectionVar("collectionValue")`,
		`bru.getFolderVar("folderValue") === "from-folder"`,
		`bru.getRequestVar("requestValue") === "from-request"`,
		`bru.getEnvName() === "Staging"`,
		`bru.getCollectionName() === "Pets"`,
		`bru.cwd() === "/collections/pets"`,
		`bru.getProcessEnv("HOME_TOKEN") === "from-process" && bru.getProcessEnv("UNSET") === undefined`,
		`bru.interpolate("https://{{host}}/x") === "https://api.test/x"`,
		`bru.interpolate({ url: "{{host}}" }).url === "api.test"`,
		`bru.getOauth2CredentialVar("{{$oauth2.main.access_token}}") === "oauth-access"`,
		`bru.getOauth2CredentialVar("$oauth2.other.access_token") === undefined`,
		`bru.isSafeMode() === true`,
		`bru.getRequestName() === "Get pet"`,
	)
	mustRun(t, session, PhaseBeforeRequest, `bru.resetOauth2Credential("main"); bru.deleteAllVars(); bru.deleteEnvVar("base");`)
	if len(fake.reset) != 1 || fake.reset[0] != "main" || len(fake.scope("runtime")) != 0 {
		t.Fatalf("reset = %v, runtime = %v", fake.reset, fake.scope("runtime"))
	}
	if _, found := fake.scope("environment")["base"]; found {
		t.Fatalf("deleteEnvVar kept the variable")
	}

	scriptError := session.Run(PhaseBeforeRequest, "request", `bru.setVar("has space", 1);`)
	if scriptError == nil || !strings.Contains(scriptError.Message, "Variable names may contain only") {
		t.Fatalf("an invalid name: %+v", scriptError)
	}

	// Without host callbacks, variables read as absent.
	bare := newSession(t, sessionOptions{request: sampleRequest()})
	mustRun(t, bare, PhaseBeforeRequest, `bru.setVar("x", 1);`)
	expectTrue(t, bare, `bru.getVar("x") === undefined && !bru.hasVar("x")`, `Object.keys(bru.getAllVars()).length === 0`)
}

func TestRunnerFlowControl(t *testing.T) {
	runner := RunnerData{IterationData: map[string]any{"user": "ron", "count": 2.0}, IterationIndex: 1, TotalIterations: 3}
	session := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest(), runner: runner})
	expectTrue(t, session,
		`bru.runner.iterationIndex === 1 && bru.runner.totalIterations === 3`,
		`bru.runner.iterationData.get("user") === "ron" && bru.runner.iterationData.has("count")`,
		`bru.runner.iterationData.toObject().count === 2`,
		`JSON.parse(bru.runner.iterationData.stringify()).user === "ron"`,
	)
	mustRun(t, session, PhaseBeforeRequest, `bru.runner.iterationData.unset("user");`)
	expectTrue(t, session, `!bru.runner.iterationData.has("user")`)

	if flow := session.Flow(); flow.NextRequestSet || flow.Skip || flow.Stop {
		t.Fatalf("initial flow = %+v", flow)
	}
	mustRun(t, session, PhaseAfterResponse, `bru.setNextRequest("Login"); bru.runner.skipRequest();`)
	flow := session.Flow()
	if !flow.NextRequestSet || flow.NextRequest == nil || *flow.NextRequest != "Login" || !flow.Skip || flow.Stop {
		t.Fatalf("flow = %+v", flow)
	}
	mustRun(t, session, PhaseAfterResponse, `bru.runner.setNextRequest(null); bru.runner.stopExecution();`)
	flow = session.Flow()
	if !flow.NextRequestSet || flow.NextRequest != nil || !flow.Stop {
		t.Fatalf("flow after null = %+v", flow)
	}

	// Without runner data, iteration data is empty rather than missing.
	empty := newSession(t, sessionOptions{request: sampleRequest()})
	expectTrue(t, empty, `!bru.runner.iterationData.has("user") && bru.runner.iterationData.stringify() === "{}"`)
}

func TestSendRequestAndSleep(t *testing.T) {
	fake := newFakeHost()
	session := newSession(t, sessionOptions{host: fake.host(), request: sampleRequest()})
	started := time.Now()
	mustRun(t, session, PhaseBeforeRequest, `
		const response = await bru.sendRequest({ url: "https://api.test/one", method: "POST", data: { a: 1 } });
		bru.setVar("first", response.data.echo);
		const viaString = await bru.sendRequest("https://api.test/two");
		bru.setVar("second", viaString.status);
		await bru.sendRequest({ url: "https://api.test/three" }, function (error, answer) {
			bru.setVar("callback", error === null ? answer.data.echo : "error");
		});
		await bru.sleep(30);
		const ran = await bru.runRequest("folder/Login");
		bru.setVar("ran", ran.body);
		await new Promise(function (resolve) { setTimeout(function (value) { bru.setVar("timer", value); resolve(); }, 10, "fired"); });
		const cleared = setTimeout(function () { bru.setVar("cleared", "fired"); }, 5);
		clearTimeout(cleared);
		await bru.sleep(20);
	`)
	if elapsed := time.Since(started); elapsed < 50*time.Millisecond {
		t.Fatalf("the sleeps took %s", elapsed)
	}
	runtime := fake.scope("runtime")
	if runtime["first"] != "https://api.test/one" || runtime["second"] != int64(200) || runtime["callback"] != "https://api.test/three" ||
		runtime["ran"] != "ran folder/Login" || runtime["timer"] != "fired" {
		t.Fatalf("runtime = %+v", runtime)
	}
	if _, found := runtime["cleared"]; found {
		t.Fatalf("a cleared timer fired")
	}
	if len(fake.sent) != 3 || fake.sent[0]["method"] != "POST" || fake.sent[1]["method"] != "GET" {
		t.Fatalf("sent = %+v", fake.sent)
	}
	if data, _ := fake.sent[0]["data"].(map[string]any); data["a"] != 1.0 {
		t.Fatalf("sent data = %+v", fake.sent[0]["data"])
	}

	// axios goes through bru.sendRequest.
	mustRun(t, session, PhaseBeforeRequest, `
		const axios = require("axios");
		const client = axios.create({ baseURL: "https://api.test/v1/", headers: { "X-Client": "rivet" } });
		const answer = await client.get("/pets", { params: { q: "a b" } });
		bru.setVar("axiosEcho", answer.data.echo);
		try {
			await axios.post("https://api.test/missing", { b: 2 });
			bru.setVar("axiosError", "none");
		} catch (error) {
			bru.setVar("axiosError", error.message + " " + error.response.status);
		}
	`)
	if runtime := fake.scope("runtime"); runtime["axiosEcho"] != "https://api.test/v1/pets?q=a%20b" || runtime["axiosError"] != "Request failed with status code 404 404" {
		t.Fatalf("axios = %+v", runtime)
	}
	last := fake.sent[len(fake.sent)-2]
	if headers, _ := last["headers"].(map[string]any); headers["X-Client"] != "rivet" {
		t.Fatalf("axios headers = %+v", last)
	}

	// A failing send rejects the promise and the script sees it.
	failing := fake.host()
	failing.SendRequest = func(context.Context, map[string]any) (map[string]any, error) {
		return nil, errors.New("connection refused")
	}
	failingSession := newSession(t, sessionOptions{host: failing, request: sampleRequest()})
	mustRun(t, failingSession, PhaseBeforeRequest, `
		try { await bru.sendRequest("https://api.test/x"); } catch (error) { bru.setVar("sendError", error.message); }
	`)
	if message := fake.scope("runtime")["sendError"]; !strings.Contains(fmt.Sprint(message), "connection refused") {
		t.Fatalf("send error = %v", message)
	}
}

func TestCookies(t *testing.T) {
	fake := newFakeHost()
	fake.cookies["https://api.test/pets/{id}?limit=5#top"] = map[string]string{"session": "s1"}
	session := newSession(t, sessionOptions{host: fake.host(), request: sampleRequest()})
	expectTrue(t, session,
		`bru.cookies.get("session") === "s1"`,
		`bru.cookies.has("session") && bru.cookies.has("session", "s1") && !bru.cookies.has("session", "other")`,
		`bru.cookies.count() === 1 && bru.cookies.all()[0].name === "session"`,
		`bru.cookies.one("session").value === "s1"`,
		`bru.cookies.toObject().session === "s1"`,
		`bru.cookies.toString() === "session=s1"`,
		`bru.cookies.indexOf("session") === 0 && bru.cookies.indexOf("none") === -1`,
		`bru.cookies.find(function (cookie) { return cookie.value === "s1"; }).name === "session"`,
	)
	address := sampleRequest().URL
	mustRun(t, session, PhaseBeforeRequest, `bru.cookies.add({ name: "theme", value: "dark" }); bru.cookies.remove("session");`)
	if fake.cookies[address]["theme"] != "dark" || fake.cookies[address]["session"] != "" {
		t.Fatalf("cookies = %+v", fake.cookies)
	}
	mustRun(t, session, PhaseBeforeRequest, `
		const jar = bru.cookies.jar();
		await jar.setCookie("https://other.test", "visit", "1");
		await jar.setCookies("https://other.test", [{ name: "two", value: "2" }]);
		bru.setVar("jarHas", await jar.hasCookie("https://other.test", "visit"));
		bru.setVar("jarGet", (await jar.getCookie("https://other.test", "two")).value);
		bru.setVar("jarMissing", await jar.getCookie("https://other.test", "none"));
		await jar.deleteCookie("https://other.test", "visit");
		bru.setVar("jarCount", (await jar.getCookies("https://other.test")).length);
	`)
	runtime := fake.scope("runtime")
	if runtime["jarHas"] != true || runtime["jarGet"] != "2" || runtime["jarMissing"] != nil || runtime["jarCount"] != int64(1) {
		t.Fatalf("jar = %+v", runtime)
	}
	mustRun(t, session, PhaseBeforeRequest, `bru.cookies.clear(); await bru.cookies.jar().clear();`)
	if len(fake.cookies) != 0 {
		t.Fatalf("cookies after clear = %+v", fake.cookies)
	}
}

func TestTestsAndExpect(t *testing.T) {
	fake := newFakeHost()
	session := newSession(t, sessionOptions{host: fake.host(), request: sampleRequest()})
	if err := session.SetResponse(sampleResponse()); err != nil {
		t.Fatalf("setting the response: %v", err)
	}
	mustRun(t, session, PhaseTests, `
		test("status is 200", function () { expect(res.status).to.equal(200); });
		test("name is wrong", function () { expect(res.body.name).to.equal("Fido"); });
		test("async passes", async function () { await bru.sleep(1); expect(res.body.tags).to.include("dog"); });
		test("async rejects", function () { return Promise.reject(new Error("nope")); });
		test("throws a string", function () { throw "plain failure"; });
		test("deep equal", function () { expect(res.body.owner).to.deep.equal({ name: "Ron", address: { city: "Austin" } }); });
		test("chai chains", function () {
			expect(res.body).to.have.property("id").that.is.a("number");
			expect(res.body.items).to.have.lengthOf(3);
			expect("rivet").to.match(/^riv/);
			expect(null).to.be.null;
		});
		const summary = bru.getTestResults();
		bru.setVar("total", summary.summary.total);
		bru.setVar("failed", summary.summary.failed);
		console.log("done", { count: summary.summary.total });
	`)
	results := session.Tests()
	expected := []struct {
		name    string
		passed  bool
		message string
	}{
		{"status is 200", true, ""},
		{"name is wrong", false, "expected 'Rex' to equal 'Fido'"},
		{"async passes", true, ""},
		{"async rejects", false, "nope"},
		{"throws a string", false, "plain failure"},
		{"deep equal", true, ""},
		{"chai chains", true, ""},
	}
	if len(results) != len(expected) {
		t.Fatalf("results = %+v", results)
	}
	// Synchronous tests record at once, asynchronous ones when they settle.
	byName := map[string]domain.TestResult{}
	for _, result := range results {
		byName[result.Name] = result
	}
	for _, want := range expected {
		result, found := byName[want.name]
		if !found || result.Passed != want.passed || result.Message != want.message || result.Kind != domain.TestKindTest || result.Source != "request" {
			t.Errorf("result %q = %+v, want %+v", want.name, result, want)
		}
	}
	if results[0].Name != "status is 200" || results[1].Name != "name is wrong" {
		t.Errorf("synchronous tests are out of order: %+v", results)
	}
	if byName["name is wrong"].Actual != "Rex" {
		t.Errorf("actual of the failed test = %q", byName["name is wrong"].Actual)
	}
	// The summary is read before the async test settles, so it counts the
	// tests recorded so far.
	if total, _ := fake.scope("runtime")["total"].(int64); total < 5 {
		t.Errorf("summary total = %v", fake.scope("runtime")["total"])
	}
	if len(fake.logs) != 1 || !strings.HasPrefix(fake.logs[0], "log|done {\n  \"count\":") || !strings.HasSuffix(fake.logs[0], "|request test") {
		t.Errorf("logs = %q", fake.logs)
	}
}

func TestJSONBodyAndSchema(t *testing.T) {
	session := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest()})
	if err := session.SetResponse(sampleResponse()); err != nil {
		t.Fatalf("setting the response: %v", err)
	}
	mustRun(t, session, PhaseTests, `
		test("json body", function () { expect(res).to.have.jsonBody(); });
		test("json body path", function () { expect(res).to.have.jsonBody("owner.address.city"); });
		test("json body value", function () { expect(res).to.have.jsonBody("items[0].name", "ball"); });
		test("json body wrong value", function () { expect(res).to.have.jsonBody("items[0].name", "bone"); });
		test("json body missing", function () { expect(res).to.have.jsonBody("nothing.here"); });
		test("schema passes", function () {
			expect(res).to.have.jsonSchema({
				type: "object",
				required: ["id", "name"],
				properties: { id: { type: "integer" }, name: { type: "string" }, tags: { type: "array", items: { type: "string" } } },
			});
		});
		test("schema fails", function () {
			expect(res.getBody()).to.have.jsonSchema({ type: "object", properties: { id: { type: "string" } }, required: ["missing"] });
		});
	`)
	passed := map[string]bool{}
	messages := map[string]string{}
	for _, result := range session.Tests() {
		passed[result.Name] = result.Passed
		messages[result.Name] = result.Message
	}
	for name, want := range map[string]bool{
		"json body": true, "json body path": true, "json body value": true, "json body wrong value": false,
		"json body missing": false, "schema passes": true, "schema fails": false,
	} {
		if passed[name] != want {
			t.Errorf("%s passed = %v, want %v (%s)", name, passed[name], want, messages[name])
		}
	}
	if message := messages["schema fails"]; !strings.Contains(message, "expected the body to match the schema") || !strings.Contains(message, "/id must be string") ||
		!strings.Contains(message, "missing") {
		t.Errorf("schema message = %q", message)
	}
	if message := messages["json body missing"]; message != "expected the body to have nothing.here" {
		t.Errorf("missing message = %q", message)
	}
}

func TestEveryAssertionOperator(t *testing.T) {
	session := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest()})
	if err := session.SetResponse(sampleResponse()); err != nil {
		t.Fatalf("setting the response: %v", err)
	}
	cases := []struct {
		expression string
		operator   string
		value      string
		passed     bool
	}{
		{"res.status", "eq", "200", true},
		{"res.status", "eq", "201", false},
		{"res.body.name", "eq", `"Rex"`, true},
		{"res.body.name", "eq", "Rex", true},
		{"res.body.owner", "eq", `{"name":"Ron","address":{"city":"Austin"}}`, true},
		{"res.status", "neq", "500", true},
		{"res.status", "neq", "200", false},
		{"res.body.id", "gt", "41", true},
		{"res.body.id", "gt", "42", false},
		{"res.body.id", "gte", "42", true},
		{"res.body.id", "lt", "43", true},
		{"res.body.id", "lte", "41", false},
		{"res.status", "in", "200, 201", true},
		{"res.status", "in", "[201, 202]", false},
		{"res.status", "notIn", "500,501", true},
		{"res.body.tags", "contains", "dog", true},
		{"res.body.name", "contains", "e", true},
		{"res.body.name", "notContains", "z", true},
		{"res.body.tags", "length", "2", true},
		{"res.body.name", "length", "4", false},
		{"res.body.name", "matches", "^R.x$", true},
		{"res.body.name", "notMatches", "^F", true},
		{"res.body.name", "startsWith", "Re", true},
		{"res.body.name", "endsWith", "ex", true},
		{"res.body.name", "endsWith", "Rx", false},
		{"res.body.id", "between", "40, 45", true},
		{"res.body.id", "between", "43,45", false},
		{"res.body.missing", "isEmpty", "", true},
		{"res.body.tags", "isNotEmpty", "", true},
		{"res.body.owner.missing", "isUndefined", "", true},
		{"res.body.id", "isDefined", "", true},
		{"res.body.id", "isNull", "", false},
		{"res.body.id", "isTruthy", "", true},
		{"res.body.missing", "isFalsy", "", true},
		{"res.body.owner", "isJson", "", true},
		{"res.body.id", "isNumber", "", true},
		{"res.body.name", "isString", "", true},
		{"res.body.name", "isBoolean", "", false},
		{"res.body.tags", "isArray", "", true},
		{"res.headers.content-type", "eq", "application/json", true},
		{"res.headers['Content-Type']", "eq", "application/json", true},
		{"res.responseTime", "lt", "1000", true},
		{"res.body.items[1].amount", "eq", "7", true},
		{"res.body.items.length + 1", "eq", "4", true},
		{"res.body.name", "unknownOperator", "x", false},
	}
	for _, testCase := range cases {
		assertion := domain.Assertion{Expression: testCase.expression, Operator: testCase.operator, Value: testCase.value}
		result := session.Assert(assertion, "request")
		if result.Passed != testCase.passed {
			t.Errorf("%s %s %s: passed = %v (actual %q, %s)", testCase.expression, testCase.operator, testCase.value, result.Passed, result.Actual, result.Message)
		}
		if result.Kind != domain.TestKindAssertion || result.Source != "request" {
			t.Errorf("result kind or source = %+v", result)
		}
		if !result.Passed && result.Message == "" {
			t.Errorf("%s %s: a failed assertion has no message", testCase.expression, testCase.operator)
		}
	}
	failed := session.Assert(domain.Assertion{Expression: "res.status", Operator: "eq", Value: "201"}, "request")
	if failed.Actual != "200" || failed.Message != "expected res.status eq 201" || failed.Name != "res.status eq 201" {
		t.Fatalf("failed assertion = %+v", failed)
	}
	broken := session.Assert(domain.Assertion{Expression: "res.body.owner.missing.deeper()", Operator: "eq", Value: "1"}, "request")
	if broken.Passed || broken.Message == "" {
		t.Fatalf("a throwing expression = %+v", broken)
	}
	expectTrue(t, session, `bru.getAssertionResults().summary.total > 40`)

	// Evaluate reads values for "from the response" variables.
	if value := evaluate(t, session, "res.body.owner.name"); value != "Ron" {
		t.Fatalf("evaluate = %v", value)
	}
	if value := evaluate(t, session, "res.body.missing"); value != nil {
		t.Fatalf("evaluate of a missing value = %v", value)
	}
	if _, err := session.Evaluate("res.body.owner.missing.deeper()"); err == nil {
		t.Fatalf("evaluate of a throwing expression gave no error")
	}
}

func TestLibrariesLoad(t *testing.T) {
	fake := newFakeHost()
	session := newSession(t, sessionOptions{host: fake.host(), request: sampleRequest()})
	mustRun(t, session, PhaseBeforeRequest, `
		const _ = require("lodash");
		bru.setVar("lodash", _.sum(_.map([1, 2, 3], function (value) { return value * 2; })));
		const moment = require("moment");
		bru.setVar("moment", moment.utc("2026-01-02T03:04:05Z").add(1, "day").format("YYYY-MM-DD"));
		const CryptoJS = require("crypto-js");
		bru.setVar("hmac", CryptoJS.HmacSHA256("message", "key").toString(CryptoJS.enc.Hex));
		bru.setVar("base64", CryptoJS.enc.Base64.stringify(CryptoJS.enc.Utf8.parse("rivet")));
		const tv4 = require("tv4");
		bru.setVar("tv4", tv4.validate({ a: 1 }, { type: "object", properties: { a: { type: "number" } } }));
		const Ajv = require("ajv");
		const ajv = new (Ajv.default || Ajv)();
		bru.setVar("ajv", ajv.validate({ type: "string" }, 5));
		const { v4, validate } = require("uuid");
		bru.setVar("uuid", v4());
		bru.setVar("uuidValid", validate("not-a-uuid"));
		const { nanoid } = require("nanoid");
		bru.setVar("nanoid", nanoid());
		bru.setVar("nanoidShort", nanoid(8));
		bru.setVar("btoa", btoa("hello"));
		bru.setVar("atob", atob("aGVsbG8"));
		bru.setVar("requiredBtoa", require("btoa")("hi"));
		bru.setVar("chai", typeof require("chai").expect);
		bru.setVar("sameModule", require("lodash") === _);
	`)
	runtime := fake.scope("runtime")
	mac := hmac.New(sha256.New, []byte("key"))
	mac.Write([]byte("message"))
	checks := map[string]any{
		"lodash": int64(12), "moment": "2026-01-03", "hmac": hex.EncodeToString(mac.Sum(nil)), "base64": "cml2ZXQ=",
		"tv4": true, "ajv": false, "uuidValid": false, "btoa": "aGVsbG8=", "atob": "hello", "requiredBtoa": "aGk=",
		"chai": "function", "sameModule": true,
	}
	for name, want := range checks {
		if runtime[name] != want {
			t.Errorf("%s = %#v, want %#v", name, runtime[name], want)
		}
	}
	if _, err := uuid.Parse(fmt.Sprint(runtime["uuid"])); err != nil {
		t.Errorf("uuid = %v", runtime["uuid"])
	}
	if len(fmt.Sprint(runtime["nanoid"])) != 21 || len(fmt.Sprint(runtime["nanoidShort"])) != 8 {
		t.Errorf("nanoid = %v, %v", runtime["nanoid"], runtime["nanoidShort"])
	}

	scriptError := session.Run(PhaseBeforeRequest, "request", `atob("%%%");`)
	if scriptError == nil || !strings.Contains(scriptError.Message, "not valid base64") {
		t.Errorf("invalid atob = %+v", scriptError)
	}
}

func TestJSONWebToken(t *testing.T) {
	fake := newFakeHost()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generating a key: %v", err)
	}
	publicDER, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	fake.scope("runtime")["privateKey"] = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	fake.scope("runtime")["publicKey"] = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}))
	session := newSession(t, sessionOptions{host: fake.host(), request: sampleRequest()})
	mustRun(t, session, PhaseBeforeRequest, `
		const jwt = require("jsonwebtoken");
		const token = jwt.sign({ sub: "ron", role: "admin" }, "secret", { expiresIn: "1h", issuer: "rivet", header: { kid: "k1" } });
		bru.setVar("hsToken", token);
		const verified = jwt.verify(token, "secret", { algorithms: ["HS256"] });
		bru.setVar("verifiedRole", verified.role);
		bru.setVar("issuer", verified.iss);
		bru.setVar("lifetime", verified.exp - verified.iat);
		const complete = jwt.decode(token, { complete: true });
		bru.setVar("kid", complete.header.kid);
		bru.setVar("decodedSub", jwt.decode(token).sub);
		bru.setVar("malformed", jwt.decode("not.a-token"));
		try { jwt.verify(token, "wrong"); } catch (error) { bru.setVar("wrongSecret", error.message); }
		try { jwt.verify(token, "secret", { algorithms: ["RS256"] }); } catch (error) { bru.setVar("wrongAlgorithm", error.message); }
		const expired = jwt.sign({ sub: "old", exp: 1000 }, "secret", { noTimestamp: true });
		try { jwt.verify(expired, "secret"); } catch (error) { bru.setVar("expired", error.message); }
		bru.setVar("ignoredExpiry", jwt.verify(expired, "secret", { ignoreExpiration: true }).sub);
		const future = jwt.sign({ sub: "later" }, "secret", { notBefore: "2d" });
		try { jwt.verify(future, "secret"); } catch (error) { bru.setVar("notActive", error.message); }
		const rsToken = jwt.sign({ sub: "rsa" }, bru.getVar("privateKey"), { algorithm: "RS256" });
		bru.setVar("rsSub", jwt.verify(rsToken, bru.getVar("publicKey")).sub);
		try { jwt.sign({ a: 1 }, "secret", { algorithm: "ES256" }); } catch (error) { bru.setVar("unsupported", error.message); }
	`)
	runtime := fake.scope("runtime")
	checks := map[string]any{
		"verifiedRole": "admin", "issuer": "rivet", "lifetime": int64(3600), "kid": "k1", "decodedSub": "ron", "malformed": nil,
		"wrongSecret": "invalid signature", "wrongAlgorithm": "invalid algorithm", "expired": "jwt expired", "ignoredExpiry": "old",
		"notActive": "jwt not active", "rsSub": "rsa",
	}
	for name, want := range checks {
		if runtime[name] != want {
			t.Errorf("%s = %#v, want %#v", name, runtime[name], want)
		}
	}
	if message := fmt.Sprint(runtime["unsupported"]); !strings.Contains(message, "ES256 is not supported") {
		t.Errorf("unsupported algorithm = %q", message)
	}

	// The HS256 signature matches one computed in Go.
	token := fmt.Sprint(runtime["hsToken"])
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token = %q", token)
	}
	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if expected, err := signature("HS256", parts[0]+"."+parts[1], "secret"); err != nil || !hmac.Equal(expected, mac.Sum(nil)) {
		t.Fatalf("the HS256 signature does not match Go's HMAC")
	}
	claims, err := verifyToken(token, "secret", nil, time.Now())
	if err != nil || claims["sub"] != "ron" {
		t.Fatalf("verifying in Go = %v, %v", claims, err)
	}
	for text, seconds := range map[string]int64{"60": 60, "30m": 1800, "2h": 7200, "7d": 604800, "1w": 604800} {
		if got, err := timespan(text); err != nil || got != seconds {
			t.Errorf("timespan(%q) = %d, %v", text, got, err)
		}
	}
	if _, err := timespan("soon"); err == nil {
		t.Errorf("timespan(soon) gave no error")
	}
}

func TestCollectionModules(t *testing.T) {
	fake := newFakeHost()
	fake.modules["lib/helpers.js"] = `
		const _ = require("lodash");
		const shared = require("./lib/shared.js");
		module.exports = { double: function (value) { return value * 2; }, total: function (list) { return _.sum(list) + shared.offset; } };
	`
	fake.modules["lib/shared.js"] = `exports.offset = 100;`
	fake.modules["broken.js"] = `module.exports = {`
	session := newSession(t, sessionOptions{host: fake.host(), request: sampleRequest()})
	mustRun(t, session, PhaseBeforeRequest, `
		const helpers = require("./lib/helpers");
		bru.setVar("double", helpers.double(21));
		bru.setVar("total", helpers.total([1, 2]));
		bru.setVar("cached", require("./lib/helpers") === helpers);
		bru.setVar("escaped", require("../../lib/shared.js").offset);
	`)
	runtime := fake.scope("runtime")
	if runtime["double"] != int64(42) || runtime["total"] != int64(103) || runtime["cached"] != true || runtime["escaped"] != int64(100) {
		t.Fatalf("runtime = %+v", runtime)
	}
	for _, path := range fake.modulesRead {
		if strings.Contains(path, "..") || strings.HasPrefix(path, "/") {
			t.Fatalf("a module path escaped the collection: %q", path)
		}
	}
	if scriptError := session.Run(PhaseBeforeRequest, "request", `require("./missing");`); scriptError == nil || !strings.Contains(scriptError.Message, "no module missing.js") {
		t.Fatalf("a missing module = %+v", scriptError)
	}
	if scriptError := session.Run(PhaseBeforeRequest, "request", `require("./broken");`); scriptError == nil {
		t.Fatalf("a module with a syntax error loaded")
	}
	bare := newSession(t, sessionOptions{request: sampleRequest()})
	if scriptError := bare.Run(PhaseBeforeRequest, "request", `require("./lib/helpers");`); scriptError == nil || !strings.Contains(scriptError.Message, "cannot be read") {
		t.Fatalf("a module without a reader = %+v", scriptError)
	}
}

func TestScriptErrorLineAndExcerpt(t *testing.T) {
	fake := newFakeHost()
	session := newSession(t, sessionOptions{host: fake.host(), request: sampleRequest()})
	code := "const a = 1;\nconst b = 2;\nthrow new Error(\"broken on three\");\nconst c = 3;\nconst d = 4;\nconst e = 5;"
	scriptError := session.Run(PhaseBeforeRequest, "folder/Users", code)
	if scriptError == nil {
		t.Fatalf("no error")
	}
	if scriptError.Message != "broken on three" || scriptError.Line != 3 || scriptError.Phase != PhaseBeforeRequest || scriptError.Source != "folder/Users" {
		t.Fatalf("error = %+v", scriptError)
	}
	wantExcerpt := "  1 | const a = 1;\n  2 | const b = 2;\n> 3 | throw new Error(\"broken on three\");\n  4 | const c = 3;\n  5 | const d = 4;"
	if scriptError.Excerpt != wantExcerpt {
		t.Fatalf("excerpt =\n%s\nwant\n%s", scriptError.Excerpt, wantExcerpt)
	}

	// An error after an await keeps its line.
	scriptError = session.Run(PhaseAfterResponse, "request", "await bru.sleep(1);\nundefinedFunction();")
	if scriptError == nil || scriptError.Line != 2 || !strings.Contains(scriptError.Message, "ReferenceError") || !strings.Contains(scriptError.Message, "undefinedFunction") {
		t.Fatalf("async error = %+v", scriptError)
	}

	// A syntax error names its line.
	scriptError = session.Run(PhaseTests, "request", "const ok = 1;\nconst broken = ;\n")
	if scriptError == nil || scriptError.Line != 2 || !strings.Contains(scriptError.Excerpt, "> 2 | const broken = ;") {
		t.Fatalf("syntax error = %+v", scriptError)
	}

	// An error stops that script only; the session goes on.
	mustRun(t, session, PhaseTests, `bru.setVar("after", "ran");`)
	if fake.scope("runtime")["after"] != "ran" {
		t.Fatalf("the session did not run after an error")
	}
	if scriptError := session.Run(PhaseTests, "request", "   \n  "); scriptError != nil {
		t.Fatalf("an empty script failed: %+v", scriptError)
	}
	if scriptError := session.Run(PhaseTests, "request", `throw { custom: true };`); scriptError == nil || scriptError.Message == "" {
		t.Fatalf("throwing an object = %+v", scriptError)
	}
}

func TestScriptTimeout(t *testing.T) {
	const shortTimeout = 200 * time.Millisecond
	session := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest(), timeout: shortTimeout})
	started := time.Now()
	scriptError := session.Run(PhaseBeforeRequest, "request", `while (true) {}`)
	if scriptError == nil || scriptError.Message != "The pre-request script ran longer than 200ms." {
		t.Fatalf("busy loop = %+v", scriptError)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("the interrupt took %s", elapsed)
	}
	// The runtime is usable again after an interrupt.
	mustRun(t, session, PhaseBeforeRequest, `bru.setVar("x", 1);`)

	scriptError = session.Run(PhaseAfterResponse, "request", `await bru.sleep(60000);`)
	if scriptError == nil || scriptError.Message != "The post-response script ran longer than 200ms." {
		t.Fatalf("long sleep = %+v", scriptError)
	}

	whole := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest(), timeout: 2 * time.Second})
	scriptError = whole.Run(PhaseTests, "request", `while (true) {}`)
	if scriptError == nil || scriptError.Message != "The test script ran longer than 2 s." {
		t.Fatalf("whole seconds = %+v", scriptError)
	}

	never := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest()})
	scriptError = never.Run(PhaseTests, "request", `await new Promise(function () {});`)
	if scriptError == nil || !strings.Contains(scriptError.Message, "never happens") {
		t.Fatalf("a promise that never settles = %+v", scriptError)
	}

	operationContext, cancel := context.WithCancel(context.Background())
	cancelled := newSession(t, sessionOptions{host: newFakeHost().host(), request: sampleRequest(), context: operationContext})
	time.AfterFunc(50*time.Millisecond, cancel)
	scriptError = cancelled.Run(PhaseBeforeRequest, "request", `await bru.sleep(60000);`)
	if scriptError == nil || scriptError.Message != "Cancelled." {
		t.Fatalf("cancelled = %+v", scriptError)
	}
}

func TestUnsupportedCallsSayWhy(t *testing.T) {
	host := newFakeHost().host()
	host.SendRequest = nil
	host.RunRequest = nil
	session := newSession(t, sessionOptions{host: host, request: sampleRequest()})
	cases := []struct {
		code    string
		message string
	}{
		{`bru.getSecretVar("vault.key");`, "bru.getSecretVar is not available in Rivet: secret managers are not supported"},
		{`bru.visualize("<p>");`, "bru.visualize is not available in Rivet."},
		{`req.onFail(function () {});`, "req.onFail is not available in Rivet: it needs Developer Mode in Bruno"},
		{`await bru.sendRequest("https://api.test");`, "scripts may not send requests (see Settings, Scripts)"},
		{`await bru.runRequest("Login");`, "scripts may not send requests (see Settings, Scripts)"},
		{`require("fs");`, `the module "fs" is not available in the sandbox. Scripts can require chai, lodash`},
	}
	for _, testCase := range cases {
		scriptError := session.Run(PhaseBeforeRequest, "request", testCase.code)
		if scriptError == nil || !strings.Contains(scriptError.Message, testCase.message) {
			t.Errorf("%s = %+v, want %q", testCase.code, scriptError, testCase.message)
		}
	}
	expectTrue(t, session, `typeof process === "undefined"`, `typeof fetch === "undefined"`)
}
