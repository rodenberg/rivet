package scripting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"

	"rivet/src/domain"
)

// Script phases.
const (
	PhaseBeforeRequest = "before-request"
	PhaseAfterResponse = "after-response"
	PhaseTests         = "tests"
)

// Host is what scripts can reach. The send pipeline provides it.
type Host struct {
	GetVariable        func(scope string, name string) (any, bool)
	SetVariable        func(scope string, name string, value any) error
	DeleteVariable     func(scope string, name string)
	AllVariables       func(scope string) map[string]any
	DeleteAllVariables func(scope string)
	EnvironmentName    func() string
	CollectionName     func() string
	CollectionPath     func() string
	ProcessEnvironment func(name string) string
	Interpolate        func(text string) string
	SendRequest        func(ctx context.Context, options map[string]any) (map[string]any, error)
	RunRequest         func(ctx context.Context, path string) (map[string]any, error)
	OAuthCredential    func(reference string) string
	ResetOAuth         func(identifier string)
	Cookies            func(address string) []map[string]any
	SetCookie          func(address string, cookie map[string]any) error
	DeleteCookie       func(address string, name string)
	ClearCookies       func(address string)
	Log                func(level string, text string, source string)
	ReadModule         func(path string) (string, error)
}

// FormValue is a resolved form field as scripts see it.
type FormValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// RequestData is the request a pre-request script may change.
type RequestData struct {
	Name              string            `json:"name"`
	URL               string            `json:"url"`
	Method            string            `json:"method"`
	Headers           []domain.Header   `json:"headers"`
	BodyType          string            `json:"bodyType"`
	Body              string            `json:"body"`
	Form              []FormValue       `json:"form"`
	PathParams        []domain.KeyValue `json:"pathParams"`
	Timeout           int               `json:"timeout"`
	MaxRedirects      int               `json:"maxRedirects"`
	AuthMode          string            `json:"authMode"`
	Tags              []string          `json:"tags"`
	ExecutionMode     string            `json:"executionMode"`
	ParseResponseJSON bool              `json:"parseResponseJson"`
}

// ResponseData is the response scripts read.
type ResponseData struct {
	Status       int             `json:"status"`
	StatusText   string          `json:"statusText"`
	Headers      []domain.Header `json:"headers"`
	Text         string          `json:"text"`
	JSON         any             `json:"json,omitempty"`
	ResponseTime float64         `json:"responseTime"`
	URL          string          `json:"url"`
	HeadersSize  int64           `json:"headersSize"`
	BodySize     int64           `json:"bodySize"`
}

// RunnerData is the runner's state for one request.
type RunnerData struct {
	IterationData   map[string]any `json:"iterationData"`
	IterationIndex  int            `json:"iterationIndex"`
	TotalIterations int            `json:"totalIterations"`
}

// Flow is what scripts asked of the runner.
type Flow struct {
	NextRequestSet bool
	NextRequest    *string
	Skip           bool
	Stop           bool
}

// Session is one runtime, shared by every script of one send.
type Session struct {
	engine  *Engine
	vm      *goja.Runtime
	ctx     context.Context
	host    Host
	timeout time.Duration

	jobs    chan func()
	pending int
	modules map[string]goja.Value

	source string
	phase  string
	tests  []domain.TestResult
	flow   Flow
}

// jobQueueSize bounds asynchronous completions waiting for the runtime.
const jobQueueSize = 64

// NewSession prepares a runtime for one send.
func (engine *Engine) NewSession(ctx context.Context, host Host, request RequestData, runner RunnerData, timeout time.Duration) (*Session, error) {
	session := &Session{
		engine: engine, vm: goja.New(), ctx: ctx, host: host, timeout: timeout,
		jobs: make(chan func(), jobQueueSize), modules: map[string]goja.Value{},
	}
	session.vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
	if runner.IterationData == nil {
		runner.IterationData = map[string]any{}
	}
	if err := session.vm.Set("__host", session.nativeHost(request, runner)); err != nil {
		return nil, err
	}
	for name, function := range session.globals() {
		if err := session.vm.Set(name, function); err != nil {
			return nil, err
		}
	}
	prelude, err := engine.program("prelude.js", false)
	if err != nil {
		return nil, err
	}
	if _, err := session.vm.RunProgram(prelude); err != nil {
		return nil, fmt.Errorf("starting the script engine: %w", err)
	}
	return session, nil
}

// globals are require, atob and btoa.
func (session *Session) globals() map[string]any {
	return map[string]any{
		"require": session.require,
		"atob": func(text string) (string, error) {
			decoded, err := decodeBase64(text)
			if err != nil {
				return "", errors.New("atob: the text is not valid base64")
			}
			return string(decoded), nil
		},
		"btoa": func(text string) string { return encodeBase64([]byte(text)) },
	}
}

// Run runs one script. An exception stops that script only and is
// returned; later phases still run.
func (session *Session) Run(phase string, source string, code string) *domain.ScriptError {
	if strings.TrimSpace(code) == "" {
		return nil
	}
	session.phase, session.source = phase, source
	name := scriptName(phase, source)
	program, err := goja.Compile(name, "(async function () {"+code+"\n})()", false)
	if err != nil {
		return session.scriptError(err, code)
	}
	result, err := session.guard(func() (goja.Value, error) { return session.vm.RunProgram(program) })
	if err != nil {
		return session.scriptError(err, code)
	}
	if err := session.await(result); err != nil {
		return session.scriptError(err, code)
	}
	return nil
}

func scriptName(phase string, source string) string {
	return "script:" + phase + ":" + source
}

// guard runs JavaScript under the time limit and the send's cancellation.
func (session *Session) guard(run func() (goja.Value, error)) (goja.Value, error) {
	timer := time.AfterFunc(session.timeout, func() { session.vm.Interrupt(errTimeout) })
	stop := context.AfterFunc(session.ctx, func() { session.vm.Interrupt(context.Canceled) })
	defer func() {
		timer.Stop()
		stop()
		session.vm.ClearInterrupt()
	}()
	return run()
}

var errTimeout = errors.New("script timeout")

// await runs the asynchronous work of a script until its promise settles.
func (session *Session) await(value goja.Value) error {
	deadline := time.NewTimer(session.timeout)
	defer deadline.Stop()
	for {
		if promise, ok := value.Export().(*goja.Promise); ok && promise.State() != goja.PromiseStatePending && session.pending == 0 {
			if promise.State() == goja.PromiseStateRejected {
				return rejection(promise.Result())
			}
			return nil
		}
		if session.pending == 0 {
			if promise, ok := value.Export().(*goja.Promise); ok && promise.State() == goja.PromiseStatePending {
				return errors.New("the script is waiting for something that never happens")
			}
			return nil
		}
		select {
		case job := <-session.jobs:
			session.pending--
			if _, err := session.guard(func() (goja.Value, error) {
				job()
				// Running anything flushes the promise reactions.
				return session.vm.RunString("void 0")
			}); err != nil {
				return err
			}
		case <-deadline.C:
			return errTimeout
		case <-session.ctx.Done():
			return context.Canceled
		}
	}
}

// rejectionError keeps the JavaScript error of a rejected promise.
type rejectionError struct {
	message string
	stack   string
}

func (rejected *rejectionError) Error() string { return rejected.message }

func rejection(reason goja.Value) error {
	if reason == nil || goja.IsUndefined(reason) || goja.IsNull(reason) {
		return &rejectionError{message: "The script failed."}
	}
	if object, ok := reason.(*goja.Object); ok {
		message := object.Get("message")
		stack := object.Get("stack")
		name := object.Get("name")
		text := reason.String()
		if message != nil && !goja.IsUndefined(message) {
			text = message.String()
			if name != nil && !goja.IsUndefined(name) && name.String() != "Error" && name.String() != "AssertionError" {
				text = name.String() + ": " + text
			}
		}
		stackText := ""
		if stack != nil && !goja.IsUndefined(stack) {
			stackText = stack.String()
		}
		return &rejectionError{message: text, stack: stackText}
	}
	return &rejectionError{message: reason.String()}
}

var linePattern = regexp.MustCompile(`script:[a-z-]+:[^:]*:(\d+):(\d+)`)

// scriptError describes an exception for the card above the response.
func (session *Session) scriptError(err error, code string) *domain.ScriptError {
	scriptError := &domain.ScriptError{Phase: session.phase, Source: session.source}
	var interrupted *goja.InterruptedError
	switch {
	case errors.Is(err, errTimeout) || (errors.As(err, &interrupted) && interrupted.Value() == errTimeout):
		scriptError.Message = fmt.Sprintf("The %s script ran longer than %s.", phaseLabel(session.phase), describeDuration(session.timeout))
		return scriptError
	case errors.Is(err, context.Canceled) || (errors.As(err, &interrupted) && interrupted.Value() == context.Canceled):
		scriptError.Message = "Cancelled."
		return scriptError
	}
	var exception *goja.Exception
	var rejected *rejectionError
	switch {
	case errors.As(err, &exception):
		scriptError.Message = exceptionMessage(exception)
		scriptError.Stack = exception.String()
	case errors.As(err, &rejected):
		scriptError.Message = rejected.message
		scriptError.Stack = rejected.stack
	default:
		scriptError.Message = strings.TrimSpace(err.Error())
		scriptError.Stack = err.Error()
	}
	if match := linePattern.FindStringSubmatch(scriptError.Stack); match != nil {
		scriptError.Line, _ = strconv.Atoi(match[1])
	} else if match := regexp.MustCompile(`Line (\d+):`).FindStringSubmatch(scriptError.Message); match != nil {
		scriptError.Line, _ = strconv.Atoi(match[1])
	}
	scriptError.Excerpt = excerpt(code, scriptError.Line)
	return scriptError
}

func exceptionMessage(exception *goja.Exception) string {
	value := exception.Value()
	if object, ok := value.(*goja.Object); ok {
		if rejected, ok := rejection(object).(*rejectionError); ok {
			return rejected.message
		}
	}
	return strings.TrimSpace(strings.Split(exception.Error(), " at ")[0])
}

// excerptRadius is how many lines around the failing one are shown.
const excerptRadius = 2

func excerpt(code string, line int) string {
	if line <= 0 {
		return ""
	}
	lines := strings.Split(code, "\n")
	start := max(1, line-excerptRadius)
	end := min(len(lines), line+excerptRadius)
	parts := []string{}
	for number := start; number <= end; number++ {
		marker := "  "
		if number == line {
			marker = "> "
		}
		parts = append(parts, fmt.Sprintf("%s%d | %s", marker, number, lines[number-1]))
	}
	return strings.Join(parts, "\n")
}

func phaseLabel(phase string) string {
	switch phase {
	case PhaseBeforeRequest:
		return "pre-request"
	case PhaseAfterResponse:
		return "post-response"
	}
	return "test"
}

func describeDuration(duration time.Duration) string {
	if duration%time.Second == 0 {
		return fmt.Sprintf("%d s", int(duration.Seconds()))
	}
	return duration.String()
}

// Request returns the request after the pre-request scripts.
func (session *Session) Request() (RequestData, error) {
	value, err := session.vm.RunString("JSON.stringify(__rivet.requestData())")
	if err != nil {
		return RequestData{}, err
	}
	request := RequestData{}
	if err := json.Unmarshal([]byte(value.String()), &request); err != nil {
		return RequestData{}, fmt.Errorf("reading the request back from the scripts: %w", err)
	}
	return request, nil
}

// SetResponse gives the response to the post-response scripts and tests.
func (session *Session) SetResponse(response ResponseData) error {
	encoded, err := json.Marshal(response)
	if err != nil {
		return err
	}
	_, err = session.guard(func() (goja.Value, error) {
		return session.vm.RunString("__rivet.setResponse(" + string(encoded) + ")")
	})
	return err
}

// Assert evaluates one assertion against the response.
func (session *Session) Assert(assertion domain.Assertion, source string) domain.TestResult {
	result := domain.TestResult{Kind: domain.TestKindAssertion, Source: source, Name: strings.TrimSpace(assertion.Expression + " " + assertion.Operator + " " + assertion.Value)}
	assert, ok := goja.AssertFunction(session.vm.Get("__rivet").ToObject(session.vm).Get("assert"))
	if !ok {
		result.Message = "The assertion engine is not ready."
		return result
	}
	value, err := session.guard(func() (goja.Value, error) {
		return assert(goja.Undefined(), session.vm.ToValue(assertion.Expression), session.vm.ToValue(assertion.Operator), session.vm.ToValue(assertion.Value))
	})
	if err != nil {
		result.Message = err.Error()
		return result
	}
	outcome := value.ToObject(session.vm)
	result.Passed = outcome.Get("passed").ToBoolean()
	result.Actual = outcome.Get("actual").String()
	result.Message = outcome.Get("message").String()
	return result
}

// Evaluate reads an expression such as res.body.id, for the "from the
// response" variables.
func (session *Session) Evaluate(expression string) (any, error) {
	evaluate, ok := goja.AssertFunction(session.vm.Get("__rivet").ToObject(session.vm).Get("evaluate"))
	if !ok {
		return nil, errors.New("the script engine is not ready")
	}
	value, err := session.guard(func() (goja.Value, error) {
		return evaluate(goja.Undefined(), session.vm.ToValue(expression))
	})
	if err != nil {
		var exception *goja.Exception
		if errors.As(err, &exception) {
			return nil, errors.New(exceptionMessage(exception))
		}
		return nil, err
	}
	if value == nil || goja.IsUndefined(value) {
		return nil, nil
	}
	return value.Export(), nil
}

// Tests returns the results of test() calls so far.
func (session *Session) Tests() []domain.TestResult {
	return append([]domain.TestResult{}, session.tests...)
}

// Flow returns what the scripts asked of the runner.
func (session *Session) Flow() Flow {
	return session.flow
}
