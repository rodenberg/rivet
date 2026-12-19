package sending

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"rivet/src/domain"
	"rivet/src/features/scripting"
	"rivet/src/shared/failures"
	"rivet/src/shared/interpolation"
	"rivet/src/shared/transport"
)

// Limits of one send.
const (
	maximumRunRequestDepth = 10
	scriptBodyLimit        = 32 * 1024 * 1024
	streamEventsKept       = 1000
)

// Execution is one run of the pipeline, from a tab or from the runner.
type Execution struct {
	TabIdentifier        string
	CollectionIdentifier string
	RelativePath         string
	Request              domain.Request
	// Interactive lets the send ask the user (prompt variables, an
	// untrusted certificate). The runner never asks.
	Interactive bool
	KeepBody    bool
	// Environment is the one to use; nil uses the one in use in the app.
	Environment     *domain.EnvironmentReference
	IterationData   map[string]any
	IterationIndex  int
	TotalIterations int
	RunIdentifier   string
	PromptAnswers   map[string]string
	Depth           int
	SkipHistory     bool
}

// send is the state of one execution.
type send struct {
	service   *Service
	execution Execution
	result    domain.SendResult
	context   RequestContext
	scopes    *scopes
	session   *scripting.Session
	settings  NetworkSettings
	request   domain.Request
	secrets   []string
	mutex     sync.Mutex
}

// Execute runs the pipeline and returns the result and what the scripts
// asked of the runner.
//
//wails:ignore
func (service *Service) Execute(ctx context.Context, execution Execution) (domain.SendResult, scripting.Flow) {
	current := &send{service: service, execution: execution, settings: service.dependencies.Network.Settings()}
	current.result = domain.SendResult{
		Identifier: domain.NewIdentifier(), TabIdentifier: execution.TabIdentifier, SentAt: time.Now(),
		Exchanges: []domain.Exchange{}, Tests: []domain.TestResult{}, VariablesSet: []domain.VariableChange{},
		ScriptErrors: []domain.ScriptError{}, Unresolved: []string{}, StreamEvents: []domain.StreamEvent{},
	}
	if execution.PromptAnswers == nil {
		current.execution.PromptAnswers = map[string]string{}
	}
	if execution.Depth == 0 && execution.TabIdentifier != "" {
		service.publish(domain.EventSendStarted, domain.SendStartedEvent{TabIdentifier: execution.TabIdentifier, SendIdentifier: current.result.Identifier})
	}
	flow := current.run(ctx)
	current.finish()
	return current.result, flow
}

func (current *send) run(ctx context.Context) scripting.Flow {
	service := current.service
	execution := current.execution
	request := execution.Request
	if request.Name == "" {
		request.Name = "Untitled"
	}
	if request.Method == "" {
		request.Method = "GET"
	}
	request.Method = strings.ToUpper(strings.TrimSpace(request.Method))
	current.result.Request = domain.ResolvedRequest{Name: request.Name, Method: request.Method, URL: request.URL}

	context, err := service.requestContext(execution.CollectionIdentifier, execution.RelativePath)
	if err != nil {
		current.fail(err)
		return scripting.Flow{}
	}
	current.context = context
	scopes, err := service.buildScopes(execution, context, request)
	if err != nil {
		current.fail(err)
		return scripting.Flow{}
	}
	current.scopes = scopes
	current.secrets = scopes.secretValues()

	// Scripts see the request before variables are filled, with every
	// header that will be sent.
	baseHeaders := append(defaultHeaders(current.settings, service.dependencies.Version), inheritedHeaders(context)...)
	headers := assembleHeaders(baseHeaders, request.Headers)
	scriptTimeout := current.settings.ScriptTimeout
	if scriptTimeout <= 0 {
		scriptTimeout = 10 * time.Second
	}
	original := current.scriptRequest(request, headers)
	session, err := service.dependencies.Engine.NewSession(ctx, current.scriptHost(ctx), original, scripting.RunnerData{
		IterationData: execution.IterationData, IterationIndex: execution.IterationIndex, TotalIterations: execution.TotalIterations,
	}, scriptTimeout)
	if err != nil {
		current.fail(err)
		return scripting.Flow{}
	}
	current.session = session
	scriptsAllowed := context.ScriptsAllowed

	if scriptsAllowed {
		for _, source := range current.scriptOrder(scripting.PhaseBeforeRequest) {
			current.runScript(scripting.PhaseBeforeRequest, source.label, source.scripts.BeforeRequest)
		}
		if flow := session.Flow(); flow.Skip || flow.Stop {
			current.result.Skipped = flow.Skip
			current.result.StopRun = flow.Stop
			return flow
		}
		edited, err := session.Request()
		if err == nil {
			request, headers = applyScriptRequest(request, original, edited)
		}
	}
	if ctx.Err() != nil {
		current.fail(failures.New(failures.KindCancelled, "Cancelled."))
		return session.Flow()
	}

	// Prompt variables are asked once per question.
	texts := []string{request.URL, request.Body.Text, request.Body.Query, request.Body.Variables}
	for _, header := range headers {
		texts = append(texts, header.Name, header.Value)
	}
	for _, field := range request.Body.Form {
		texts = append(texts, field.Value)
	}
	if questions := interpolation.PromptQuestions(texts...); len(questions) > 0 {
		if !execution.Interactive {
			current.result.Skipped = true
			current.fail(failures.New(failures.KindNotSupported, "This request uses a prompt variable, which the runner cannot answer."))
			return session.Flow()
		}
		answers, err := service.dependencies.Prompts.Ask(ctx, domain.PromptRequestedEvent{
			Kind: "variable", Title: "This request needs a value", Message: "The answers are used for this send only.", Questions: questions,
		})
		if err != nil {
			current.fail(err)
			return session.Flow()
		}
		for question, answer := range answers.Values {
			scopes.prompts[question] = answer
		}
	}

	// Fill every variable.
	interpolationContext := scopes.context()
	filled, unresolved, usedSecrets := fillRequest(request, interpolationContext)
	current.secrets = append(current.secrets, usedSecrets...)
	filledHeaders := make([]SourcedHeader, len(headers))
	for index, header := range headers {
		header.Name = interpolationContext.FillText(header.Name)
		valueResult := interpolationContext.Fill(header.Value)
		header.Value = valueResult.Text
		current.secrets = append(current.secrets, valueResult.Secrets...)
		unresolved = append(unresolved, valueResult.Unresolved...)
		filledHeaders[index] = header
	}
	current.result.Unresolved = dedupe(unresolved)
	for _, name := range current.result.Unresolved {
		service.console(domain.ConsoleEntry{Level: "warn", Text: "The variable {{" + name + "}} has no value; it is sent as written.", Source: request.Name, SendIdentifier: current.result.Identifier})
	}
	current.request = filled

	// Build the URL and the body.
	encode := current.settings.EncodeURL
	if filled.Settings.EncodeURL != nil {
		encode = *filled.Settings.EncodeURL
	}
	address, err := buildURL(filled.URL, filled.Parameters, encode)
	current.result.Request.URL = address
	if err != nil {
		current.fail(err)
		return session.Flow()
	}
	body, err := buildBody(filled.Body, filled.Type, context.Collection.Path)
	if err != nil {
		current.fail(err)
		return session.Flow()
	}
	if err := current.confirmOutsideFiles(ctx, body.files); err != nil {
		current.fail(err)
		return session.Flow()
	}
	if filled.Type == domain.RequestGraphQL {
		request.Method = strings.ToUpper(filled.Method)
		if request.Method == "" || request.Method == "GET" {
			request.Method = "POST"
		}
	}
	if body.contentType != "" && !hasHeader(filledHeaders, "Content-Type") {
		filledHeaders = append(filledHeaders, SourcedHeader{Name: "Content-Type", Value: body.contentType, Source: sourceBody})
	}

	// Auth.
	configuration := service.dependencies.Network.Configuration(&context.Collection)
	baseTrust := configuration.TrustedFingerprint
	configuration.TrustedFingerprint = func(host string) string {
		if fingerprint := service.onceTrusted(host); fingerprint != "" {
			return fingerprint
		}
		if baseTrust != nil {
			return baseTrust(host)
		}
		return ""
	}
	auth, _ := effectiveAuth(request, context)
	auth = fillAuth(auth, func(text string) string {
		result := interpolationContext.Fill(text)
		current.secrets = append(current.secrets, result.Secrets...)
		return result.Text
	})
	applied, err := service.applyAuth(ctx, execution, auth, address, request.Method, configuration)
	current.result.Exchanges = append(current.result.Exchanges, applied.exchanges...)
	if err != nil {
		current.fail(err)
		return session.Flow()
	}
	address = applied.url
	for _, header := range applied.headers {
		current.secrets = append(current.secrets, header.Value)
		filledHeaders = setHeader(filledHeaders, header)
	}
	plain := plainHeaders(filledHeaders)
	if applied.sign != nil {
		bodyBytes, err := readAll(body.source)
		if err != nil {
			current.fail(err)
			return session.Flow()
		}
		signed, err := applied.sign(request.Method, address, plain, bodyBytes)
		if err != nil {
			current.fail(failures.Wrap(failures.KindAuthFailed, err.Error(), err))
			return session.Flow()
		}
		for _, header := range signed {
			plain = replaceHeader(plain, header)
		}
	}
	current.result.Request = domain.ResolvedRequest{
		Name: request.Name, Method: request.Method, URL: address, Headers: plain, BodyType: filled.Body.Type,
		Body: body.text, Form: body.form, MimeType: body.contentType,
	}
	if len(body.files) == 1 && filled.Body.Type == domain.BodyBinaryFile {
		current.result.Request.BodyFile = body.files[0]
	}

	// Send.
	timeout := time.Duration(current.settings.TimeoutMilliseconds) * time.Millisecond
	if filled.Settings.TimeoutMilliseconds != nil && *filled.Settings.TimeoutMilliseconds > 0 {
		timeout = time.Duration(*filled.Settings.TimeoutMilliseconds) * time.Millisecond
	}
	followRedirects := current.settings.FollowRedirects
	if filled.Settings.FollowRedirects != nil {
		followRedirects = *filled.Settings.FollowRedirects
	}
	maximumRedirects := current.settings.MaximumRedirects
	if filled.Settings.MaximumRedirects != nil {
		maximumRedirects = *filled.Settings.MaximumRedirects
	}
	// A limit of 0 (req.setMaxRedirects(0)) means do not follow: the 3xx
	// response is the result.
	if maximumRedirects <= 0 {
		followRedirects = false
	}
	forward := current.settings.ForwardAuthorization
	if filled.Settings.ForwardAuthorization != nil {
		forward = *filled.Settings.ForwardAuthorization
	}
	bodyFile := ""
	if service.dependencies.History != nil {
		bodyFile, err = service.dependencies.History.BodyFile(current.result.Identifier, current.result.SentAt)
		if err != nil {
			current.fail(err)
			return session.Flow()
		}
	}
	outgoing := transport.Request{
		Method: request.Method, URL: address, Headers: plain, Body: body.source, BodyPreview: body.preview,
		Timeout: timeout, FollowRedirects: followRedirects, MaximumRedirects: maximumRedirects, ForwardAuthorization: forward,
		ResponseFile: bodyFile, BodyLimit: current.settings.BodyLimitBytes, Jar: service.dependencies.Cookies.Jar(),
		Handshake: applied.handshake,
		OnProgress: func(received int64) {
			if execution.TabIdentifier != "" && execution.Depth == 0 {
				service.publish(domain.EventSendProgress, domain.SendProgressEvent{TabIdentifier: execution.TabIdentifier, SendIdentifier: current.result.Identifier, Phase: "download", BytesReceived: received})
			}
		},
		OnStreamEvent: func(event domain.StreamEvent) {
			current.mutex.Lock()
			if len(current.result.StreamEvents) < streamEventsKept {
				current.result.StreamEvents = append(current.result.StreamEvents, event)
			}
			current.mutex.Unlock()
			if execution.TabIdentifier != "" {
				service.publish(domain.EventStreamEvent, domain.StreamEventEvent{TabIdentifier: execution.TabIdentifier, SendIdentifier: current.result.Identifier, Event: event})
			}
		},
	}
	outcome, err := service.dependencies.Client.Do(ctx, configuration, outgoing)
	if untrusted, ok := transport.UntrustedCertificates(err); ok && execution.Interactive {
		retry, promptErr := current.askAboutCertificate(ctx, address, untrusted)
		if promptErr == nil && retry {
			current.result.Exchanges = append(current.result.Exchanges, outcome.Exchanges...)
			outcome, err = service.dependencies.Client.Do(ctx, configuration, outgoing)
		}
	}
	current.result.Exchanges = append(current.result.Exchanges, outcome.Exchanges...)
	if outcome.Response != nil {
		current.result.Response = outcome.Response
		current.service.rememberBody(current.result.Identifier, outcome.Response)
	}
	if err != nil {
		current.fail(err)
		if outcome.Response == nil {
			return session.Flow()
		}
	}
	current.logRequest()

	// Post-response: scripts, variables, assertions and tests.
	response := current.scriptResponse(outcome)
	if err := session.SetResponse(response); err != nil {
		current.fail(err)
		return session.Flow()
	}
	if scriptsAllowed {
		for _, source := range current.scriptOrder(scripting.PhaseAfterResponse) {
			current.runScript(scripting.PhaseAfterResponse, source.label, source.scripts.AfterResponse)
		}
	}
	current.fromResponseVariables()
	current.assertions(interpolationContext)
	if scriptsAllowed {
		for _, source := range current.scriptOrder(scripting.PhaseTests) {
			current.runScript(scripting.PhaseTests, source.label, source.scripts.Tests)
		}
		current.result.Tests = append(current.result.Tests, session.Tests()...)
	}
	if current.result.Response != nil && isJSON(response) {
		if body, ok := response.JSON.(map[string]any); ok {
			if errorsField, found := body["errors"]; found && errorsField != nil && filled.Type == domain.RequestGraphQL {
				current.result.GraphQLErrors = true
			}
		}
	}
	if len(current.result.Tests) > 0 {
		passed := current.result.TestsPassed()
		service.console(domain.ConsoleEntry{Level: "test", Text: strconv.Itoa(passed) + " of " + strconv.Itoa(len(current.result.Tests)) + " tests passed", Source: request.Name, SendIdentifier: current.result.Identifier})
	}
	if !execution.KeepBody && current.result.Response != nil && current.result.Response.BodyFile != "" {
		_ = os.Remove(current.result.Response.BodyFile)
		current.result.Response.BodyFile = ""
	}
	return session.Flow()
}

// applyScriptRequest takes back what the pre-request scripts changed.
// Timeout and redirect limits count as changed only when they differ from
// what the script was given, so a script may set either to 0.
func applyScriptRequest(request domain.Request, original, edited scripting.RequestData) (domain.Request, []SourcedHeader) {
	request.URL = edited.URL
	if edited.Method != "" {
		request.Method = strings.ToUpper(edited.Method)
	}
	switch request.Body.Type {
	case domain.BodyFormURLEncoded, domain.BodyMultipartForm:
		fields := []domain.FormField{}
		included := map[int]bool{}
		for _, value := range edited.Form {
			kept := domain.FormField{KeyValue: domain.KeyValue{Name: value.Name, Value: value.Value}, Kind: domain.FieldText}
			for index, original := range request.Body.Form {
				if original.Name == value.Name && original.Kind == domain.FieldFile && !original.Disabled {
					kept = original
					included[index] = true
				}
			}
			fields = append(fields, kept)
		}
		// Scripts see only the text fields, so the file fields are kept.
		for index, original := range request.Body.Form {
			if original.Kind == domain.FieldFile && !original.Disabled && !included[index] {
				fields = append(fields, original)
			}
		}
		request.Body.Form = fields
	default:
		if edited.BodyType != "" && edited.BodyType != string(request.Body.Type) && request.Body.Type == domain.BodyNone {
			request.Body.Type = domain.BodyType(edited.BodyType)
		}
		if request.Type == domain.RequestGraphQL {
			var payload struct {
				Query     string          `json:"query"`
				Variables json.RawMessage `json:"variables"`
			}
			if edited.Body != "" && json.Unmarshal([]byte(edited.Body), &payload) == nil && payload.Query != "" {
				request.Body.Query = payload.Query
				request.Body.Variables = string(payload.Variables)
			}
		} else {
			request.Body.Text = edited.Body
		}
	}
	if edited.Timeout != original.Timeout && edited.Timeout >= 0 {
		timeout := edited.Timeout
		request.Settings.TimeoutMilliseconds = &timeout
	}
	if edited.MaxRedirects != original.MaxRedirects && edited.MaxRedirects >= 0 {
		redirects := edited.MaxRedirects
		request.Settings.MaximumRedirects = &redirects
	}
	headers := make([]SourcedHeader, 0, len(edited.Headers))
	for _, header := range edited.Headers {
		headers = append(headers, SourcedHeader{Name: header.Name, Value: header.Value, Source: sourceRequest})
	}
	return request, headers
}

// scriptRequest is the request as pre-request scripts see it.
func (current *send) scriptRequest(request domain.Request, headers []SourcedHeader) scripting.RequestData {
	data := scripting.RequestData{
		Name: request.Name, URL: request.URL, Method: request.Method, Headers: plainHeaders(headers),
		BodyType: string(request.Body.Type), Body: request.Body.Text, Form: []scripting.FormValue{}, PathParams: []domain.KeyValue{},
		AuthMode: string(request.Auth.Mode), Tags: append([]string{}, request.Tags...), ParseResponseJSON: true,
		ExecutionMode: "standalone",
	}
	if current.execution.RunIdentifier != "" {
		data.ExecutionMode = "runner"
	}
	if request.Type == domain.RequestGraphQL {
		data.BodyType = "graphql"
		data.Body = `{"query":` + strconv.Quote(request.Body.Query) + `,"variables":` + defaultText(strings.TrimSpace(request.Body.Variables), "{}") + `}`
	}
	for _, field := range request.Body.Form {
		if !field.Disabled && field.Kind != domain.FieldFile {
			data.Form = append(data.Form, scripting.FormValue{Name: field.Name, Value: field.Value})
		}
	}
	for _, parameter := range request.Parameters {
		if parameter.Kind == domain.ParameterPath {
			data.PathParams = append(data.PathParams, parameter.KeyValue)
		}
	}
	if request.Settings.TimeoutMilliseconds != nil {
		data.Timeout = *request.Settings.TimeoutMilliseconds
	} else {
		data.Timeout = current.settings.TimeoutMilliseconds
	}
	if request.Settings.MaximumRedirects != nil {
		data.MaxRedirects = *request.Settings.MaximumRedirects
	} else {
		data.MaxRedirects = current.settings.MaximumRedirects
	}
	return data
}

// scriptResponse is the response as scripts see it.
func (current *send) scriptResponse(outcome transport.Outcome) scripting.ResponseData {
	response := scripting.ResponseData{Headers: []domain.Header{}}
	if outcome.Response == nil {
		return response
	}
	response.Status = outcome.Response.Status
	response.StatusText = outcome.Response.StatusText
	response.Headers = outcome.Response.Headers
	response.ResponseTime = outcome.Response.DurationMs
	response.URL = outcome.Response.URL
	response.HeadersSize = outcome.Response.HeadersSize
	response.BodySize = outcome.Response.BodySize
	text := ""
	if outcome.Body != nil {
		text = string(outcome.Body)
	} else if outcome.Response.BodyFile != "" {
		if file, err := os.Open(outcome.Response.BodyFile); err == nil {
			buffer := make([]byte, min(outcome.Response.BodySize, scriptBodyLimit))
			read, _ := file.Read(buffer)
			for read < len(buffer) {
				more, err := file.Read(buffer[read:])
				if more == 0 || err != nil {
					break
				}
				read += more
			}
			file.Close()
			text = string(buffer[:read])
		}
	}
	response.Text = decodeText([]byte(text), outcome.Response.Charset)
	if looksLikeJSON(outcome.Response.ContentType, response.Text) {
		var parsed any
		if json.Unmarshal([]byte(response.Text), &parsed) == nil {
			response.JSON = parsed
		}
	}
	return response
}

func isJSON(response scripting.ResponseData) bool {
	return response.JSON != nil
}

func looksLikeJSON(contentType string, text string) bool {
	if strings.Contains(contentType, "json") {
		return true
	}
	trimmed := strings.TrimSpace(text)
	return strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")
}

// scriptSource is one level's scripts.
type scriptSource struct {
	label   string
	scripts domain.Scripts
}

// scriptOrder lists the scripts of a phase in the collection's order:
// sandwich (the default) or sequential.
func (current *send) scriptOrder(phase string) []scriptSource {
	outward := []scriptSource{}
	if current.execution.CollectionIdentifier != "" {
		outward = append(outward, scriptSource{label: "collection", scripts: current.context.Collection.Defaults.Scripts})
	}
	for _, folder := range current.context.Folders {
		outward = append(outward, scriptSource{label: folder.RelativePath, scripts: folder.Defaults.Scripts})
	}
	outward = append(outward, scriptSource{label: "request", scripts: current.request.Scripts})
	if phase == scripting.PhaseBeforeRequest {
		outward[len(outward)-1].scripts = current.execution.Request.Scripts
	}
	if phase == scripting.PhaseBeforeRequest || current.context.Collection.ScriptFlow == domain.ScriptFlowSequential {
		return outward
	}
	inward := make([]scriptSource, len(outward))
	for index, source := range outward {
		inward[len(outward)-1-index] = source
	}
	return inward
}

func (current *send) runScript(phase string, source string, code string) {
	if strings.TrimSpace(code) == "" {
		return
	}
	if scriptError := current.session.Run(phase, source, code); scriptError != nil {
		current.result.ScriptErrors = append(current.result.ScriptErrors, *scriptError)
		text := scriptError.Message
		if scriptError.Line > 0 {
			text += ", " + phaseName(phase) + " line " + strconv.Itoa(scriptError.Line)
		}
		current.service.console(domain.ConsoleEntry{Level: "error", Text: text, Source: source, SendIdentifier: current.result.Identifier})
	}
}

func phaseName(phase string) string {
	switch phase {
	case scripting.PhaseBeforeRequest:
		return "pre-request"
	case scripting.PhaseAfterResponse:
		return "post-response"
	}
	return "tests"
}

// fromResponseVariables evaluates the "from the response" rows of the
// collection, folders and request, and stores them.
func (current *send) fromResponseVariables() {
	rows := []domain.Variable{}
	if current.execution.CollectionIdentifier != "" {
		rows = append(rows, current.context.Collection.Defaults.Variables.FromResponse...)
	}
	for _, folder := range current.context.Folders {
		rows = append(rows, folder.Defaults.Variables.FromResponse...)
	}
	rows = append(rows, current.execution.Request.Variables.FromResponse...)
	for _, row := range rows {
		if row.Disabled || row.Name == "" || strings.TrimSpace(row.Value) == "" {
			continue
		}
		value, err := current.session.Evaluate(row.Value)
		if err != nil {
			current.service.console(domain.ConsoleEntry{Level: "warn", Text: "The variable " + row.Name + " could not be read from the response: " + err.Error(), Source: current.request.Name, SendIdentifier: current.result.Identifier})
			continue
		}
		scope := interpolation.ScopeRuntime
		if row.Local {
			scope = interpolation.ScopeRequest
		} else {
			current.service.runtime.set(current.execution.CollectionIdentifier, row.Name, value)
		}
		current.result.VariablesSet = append(current.result.VariablesSet, domain.VariableChange{Name: row.Name, Value: toValue(value).Raw, Scope: scope})
	}
}

// assertions checks the assertion rows, the request's first.
func (current *send) assertions(context *interpolation.Context) {
	type sourced struct {
		assertion domain.Assertion
		source    string
	}
	rows := []sourced{}
	for _, assertion := range current.execution.Request.Assertions {
		rows = append(rows, sourced{assertion, "request"})
	}
	for index := len(current.context.Folders) - 1; index >= 0; index-- {
		folder := current.context.Folders[index]
		for _, assertion := range folder.Defaults.Assertions {
			rows = append(rows, sourced{assertion, folder.RelativePath})
		}
	}
	if current.execution.CollectionIdentifier != "" {
		for _, assertion := range current.context.Collection.Defaults.Assertions {
			rows = append(rows, sourced{assertion, "collection"})
		}
	}
	for _, row := range rows {
		if row.assertion.Disabled || strings.TrimSpace(row.assertion.Expression) == "" {
			continue
		}
		assertion := row.assertion
		assertion.Value = context.FillText(assertion.Value)
		current.result.Tests = append(current.result.Tests, current.session.Assert(assertion, row.source))
	}
}

// fail records the first failure of the send.
func (current *send) fail(err error) {
	if current.result.Failure != nil || err == nil {
		return
	}
	current.result.Failure = failureOf(err)
	level := "error"
	if current.result.Failure.Kind == string(failures.KindCancelled) {
		level = "warn"
	}
	current.service.console(domain.ConsoleEntry{Level: level, Text: current.result.Failure.Message, Source: current.result.Request.Name, SendIdentifier: current.result.Identifier,
		Method: current.result.Request.Method, URL: current.result.Request.URL})
}

func (current *send) logRequest() {
	entry := domain.ConsoleEntry{Level: "request", Source: current.result.Request.Name, SendIdentifier: current.result.Identifier,
		Method: current.result.Request.Method, URL: current.result.Request.URL, Label: "main"}
	if response := current.result.Response; response != nil {
		entry.Status = response.Status
		entry.DurationMs = response.DurationMs
		entry.Size = response.BodySize
		entry.Text = strconv.Itoa(response.Status) + " " + response.StatusText
	}
	current.service.console(entry)
}

// finish masks secrets, records the send and tells the window.
func (current *send) finish() {
	service := current.service
	mask(&current.result, current.secrets)
	if current.execution.Depth == 0 && !current.execution.SkipHistory && service.dependencies.History != nil &&
		(current.execution.RunIdentifier != "" || !current.context.HistoryExcluded) {
		environment := ""
		if current.scopes != nil {
			environment = current.scopes.reference.Name
		}
		requestType := current.execution.Request.Type
		if requestType == "" {
			requestType = domain.RequestHTTP
		}
		record := HistoryRecord{
			Result: current.result, CollectionIdentifier: current.execution.CollectionIdentifier, CollectionName: current.context.Collection.Name,
			RelativePath: current.execution.RelativePath, RequestName: current.result.Request.Name, EnvironmentName: environment,
			RequestType: requestType, RunIdentifier: current.execution.RunIdentifier,
		}
		if err := service.dependencies.History.Add(record); err != nil {
			service.console(domain.ConsoleEntry{Level: "warn", Text: "The send could not be recorded in the history: " + err.Error()})
		}
	}
	if current.execution.Depth == 0 && current.execution.TabIdentifier != "" {
		service.publish(domain.EventSendFinished, domain.SendFinishedEvent{TabIdentifier: current.execution.TabIdentifier, Result: current.result})
	}
}

// confirmOutsideFiles asks before a body reads a file outside its
// collection, so an imported collection cannot quietly upload a key.
func (current *send) confirmOutsideFiles(ctx context.Context, files []string) error {
	collectionPath := current.context.Collection.Path
	if collectionPath == "" || len(files) == 0 {
		return nil
	}
	service := current.service
	for _, file := range files {
		absolute, _ := filepath.Abs(file)
		relative, err := filepath.Rel(collectionPath, absolute)
		if err == nil && !strings.HasPrefix(relative, "..") {
			continue
		}
		service.mutex.Lock()
		approved := service.approvedFiles[absolute]
		service.mutex.Unlock()
		if approved {
			continue
		}
		if !current.execution.Interactive {
			return failures.New(failures.KindDenied, "The body reads "+absolute+", outside the collection. Send it once from its tab to allow it.")
		}
		answer, err := service.dependencies.Prompts.Ask(ctx, domain.PromptRequestedEvent{
			Kind: "outsideFile", Title: "Send a file from outside the collection?",
			Message: "This request uploads " + absolute + ", which is not inside the collection folder.",
			Choices: []string{domain.ChoiceCancel, domain.ChoiceOnce}, Details: map[string]string{"file": absolute},
		})
		if err != nil {
			return err
		}
		if answer.Choice != domain.ChoiceOnce && answer.Choice != domain.ChoiceTrust {
			return failures.New(failures.KindCancelled, "Cancelled.")
		}
		service.mutex.Lock()
		service.approvedFiles[absolute] = true
		service.mutex.Unlock()
	}
	return nil
}

// askAboutCertificate shows the untrusted certificate prompt and returns
// whether to send again.
func (current *send) askAboutCertificate(ctx context.Context, address string, untrusted *transport.UntrustedError) (bool, error) {
	service := current.service
	host, port := hostAndPort(address)
	details := map[string]string{"host": host, "port": strconv.Itoa(port), "reason": untrusted.Reason}
	if len(untrusted.Certificates) > 0 {
		leaf := untrusted.Certificates[0]
		details["subject"] = leaf.Subject
		details["issuer"] = leaf.Issuer
		details["notBefore"] = leaf.NotBefore.Format(time.RFC3339)
		details["notAfter"] = leaf.NotAfter.Format(time.RFC3339)
		details["fingerprint"] = leaf.Fingerprint
	}
	answer, err := service.dependencies.Prompts.Ask(ctx, domain.PromptRequestedEvent{
		Kind: "certificate", Title: "The server's certificate is not trusted",
		Message: "The certificate of " + host + " could not be verified: " + untrusted.Reason,
		Details: details, Choices: []string{domain.ChoiceCancel, domain.ChoiceOnce, domain.ChoiceTrust},
	})
	if err != nil {
		return false, err
	}
	switch answer.Choice {
	case domain.ChoiceTrust:
		if err := service.dependencies.Network.Trust(host, port, details["fingerprint"], details["subject"]); err != nil {
			return false, err
		}
		return true, nil
	case domain.ChoiceOnce:
		service.trustOnce(host, details["fingerprint"])
		return true, nil
	}
	return false, nil
}

var (
	onceMutex   sync.Mutex
	onceTrusted = map[string]string{}
)

// trustOnce lets a host's certificate through for the next minutes only.
func (service *Service) trustOnce(host string, fingerprint string) {
	onceMutex.Lock()
	onceTrusted[strings.ToLower(host)] = fingerprint
	onceMutex.Unlock()
	time.AfterFunc(5*time.Minute, func() {
		onceMutex.Lock()
		delete(onceTrusted, strings.ToLower(host))
		onceMutex.Unlock()
	})
}

func (service *Service) onceTrusted(host string) string {
	onceMutex.Lock()
	defer onceMutex.Unlock()
	return onceTrusted[strings.ToLower(host)]
}

func dedupe(values []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func replaceHeader(headers []domain.Header, header domain.Header) []domain.Header {
	for index := range headers {
		if strings.EqualFold(headers[index].Name, header.Name) {
			headers[index] = header
			return headers
		}
	}
	return append(headers, header)
}

func defaultText(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func itoa(value int) string {
	return strconv.Itoa(value)
}

func atoi(text string) int {
	value, _ := strconv.Atoi(text)
	return value
}
