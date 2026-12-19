package domain

import "time"

// Header is a name and value as sent or received.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Failure is a failure kind and its message, carried in results.
type Failure struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Action  string `json:"action"`
}

// SendResult is what one send produced.
type SendResult struct {
	Identifier    string           `json:"identifier"`
	TabIdentifier string           `json:"tabIdentifier"`
	SentAt        time.Time        `json:"sentAt"`
	Request       ResolvedRequest  `json:"request"`
	Response      *Response        `json:"response"`
	Failure       *Failure         `json:"failure"`
	Exchanges     []Exchange       `json:"exchanges"`
	Tests         []TestResult     `json:"tests"`
	VariablesSet  []VariableChange `json:"variablesSet"`
	ScriptErrors  []ScriptError    `json:"scriptErrors"`
	Unresolved    []string         `json:"unresolved"`
	Skipped       bool             `json:"skipped"`
	StreamEvents  []StreamEvent    `json:"streamEvents"`
	GraphQLErrors bool             `json:"graphqlErrors"`
	NextRequest   *string          `json:"nextRequest"`
	StopRun       bool             `json:"stopRun"`
}

// TestsPassed counts the passed assertions and tests.
func (result SendResult) TestsPassed() int {
	count := 0
	for _, test := range result.Tests {
		if test.Passed {
			count++
		}
	}
	return count
}

// TestsFailed counts the failed assertions and tests.
func (result SendResult) TestsFailed() int {
	return len(result.Tests) - result.TestsPassed()
}

// ResolvedRequest is a request with inheritance, variables and auth applied:
// what a send would put on the wire. Code generation and cURL use it.
type ResolvedRequest struct {
	Name     string     `json:"name"`
	Method   string     `json:"method"`
	URL      string     `json:"url"`
	Headers  []Header   `json:"headers"`
	BodyType BodyType   `json:"bodyType"`
	Body     string     `json:"body"`
	Form     []FormPart `json:"form"`
	BodyFile string     `json:"bodyFile"`
	MimeType string     `json:"mimeType"`
}

// FormPart is a resolved form field.
type FormPart struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	File        string `json:"file"`
	ContentType string `json:"contentType"`
}

// Response is the final response of a send.
type Response struct {
	Status          int      `json:"status"`
	StatusText      string   `json:"statusText"`
	Protocol        string   `json:"protocol"`
	Headers         []Header `json:"headers"`
	ContentType     string   `json:"contentType"`
	Charset         string   `json:"charset"`
	BodyFile        string   `json:"bodyFile"`
	BodySize        int64    `json:"bodySize"`
	EncodedBodySize int64    `json:"encodedBodySize"`
	HeadersSize     int64    `json:"headersSize"`
	DurationMs      float64  `json:"durationMs"`
	Redirects       int      `json:"redirects"`
	Truncated       bool     `json:"truncated"`
	URL             string   `json:"url"`
	Timing          Timing   `json:"timing"`
}

// Exchange is one request and response on the wire.
type Exchange struct {
	Label             string      `json:"label"` // main, redirect, oauth-token, oauth-refresh, handshake, script
	Method            string      `json:"method"`
	URL               string      `json:"url"`
	Protocol          string      `json:"protocol"`
	RequestHeaders    []Header    `json:"requestHeaders"`
	RequestBody       string      `json:"requestBody"`
	Status            int         `json:"status"`
	StatusText        string      `json:"statusText"`
	Headers           []Header    `json:"headers"`
	RemoteAddress     string      `json:"remoteAddress"`
	Proxy             string      `json:"proxy"`
	TLS               *TLSDetails `json:"tls"`
	Timing            Timing      `json:"timing"`
	Failure           *Failure    `json:"failure"`
	ClientCertificate string      `json:"clientCertificate"`
}

// TLSDetails describe a TLS connection.
type TLSDetails struct {
	Version      string            `json:"version"`
	CipherSuite  string            `json:"cipherSuite"`
	ServerName   string            `json:"serverName"`
	Certificates []CertificateInfo `json:"certificates"`
}

// CertificateInfo describes one certificate of a chain.
type CertificateInfo struct {
	Subject     string    `json:"subject"`
	Issuer      string    `json:"issuer"`
	NotBefore   time.Time `json:"notBefore"`
	NotAfter    time.Time `json:"notAfter"`
	Fingerprint string    `json:"fingerprint"`
}

// Timing is the duration of each phase of an exchange, in milliseconds.
type Timing struct {
	DNSLookup        float64 `json:"dnsLookup"`
	Connection       float64 `json:"connection"`
	TLSHandshake     float64 `json:"tlsHandshake"`
	RequestSent      float64 `json:"requestSent"`
	Waiting          float64 `json:"waiting"`
	Download         float64 `json:"download"`
	Total            float64 `json:"total"`
	ConnectionReused bool    `json:"connectionReused"`
}

// Test result kinds.
const (
	TestKindAssertion = "assertion"
	TestKindTest      = "test"
)

// TestResult is the outcome of one assertion or test.
type TestResult struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Actual  string `json:"actual"`
	Message string `json:"message"`
	Source  string `json:"source"`
}

// VariableChange is a variable a send set, and where it went.
type VariableChange struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Scope string `json:"scope"`
}

// ScriptError is an exception thrown by a script.
type ScriptError struct {
	Phase   string `json:"phase"`  // before-request, after-response, tests
	Source  string `json:"source"` // request, a folder path, or collection
	Message string `json:"message"`
	Line    int    `json:"line"`
	Excerpt string `json:"excerpt"`
	Stack   string `json:"stack"`
}

// StreamEvent is one server-sent event.
type StreamEvent struct {
	Event      string    `json:"event"`
	ID         string    `json:"id"`
	Data       string    `json:"data"`
	ReceivedAt time.Time `json:"receivedAt"`
}

// ConsoleEntry is one line of the console.
type ConsoleEntry struct {
	Level          string    `json:"level"` // log, info, warn, error, request, test
	Text           string    `json:"text"`
	Source         string    `json:"source"`
	SendIdentifier string    `json:"sendIdentifier"`
	At             time.Time `json:"at"`
	Method         string    `json:"method"`
	URL            string    `json:"url"`
	Status         int       `json:"status"`
	DurationMs     float64   `json:"durationMs"`
	Size           int64     `json:"size"`
	Label          string    `json:"label"`
}
