package transport

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	"software.sslmate.com/src/go-pkcs12"

	"rivet/src/domain"
	"rivet/src/shared/failures"
)

// plain is the configuration of a send without proxy or TLS options.
var plain = Configuration{VerifyTLS: true, Proxy: ProxySettings{Mode: ProxyOff}}

// testTimeout keeps a broken test from hanging.
const testTimeout = 10 * time.Second

func send(t *testing.T, client *Client, configuration Configuration, request Request) (Outcome, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	if request.Method == "" {
		request.Method = http.MethodGet
	}
	return client.Do(ctx, configuration, request)
}

func mustSend(t *testing.T, client *Client, configuration Configuration, request Request) Outcome {
	t.Helper()
	outcome, err := send(t, client, configuration, request)
	if err != nil {
		t.Fatalf("Do %s: %v", request.URL, err)
	}
	return outcome
}

func headerValue(headers []domain.Header, name string) (string, bool) {
	for _, header := range headers {
		if strings.EqualFold(header.Name, name) {
			return header.Value, true
		}
	}
	return "", false
}

func labels(exchanges []domain.Exchange) []string {
	result := []string{}
	for _, exchange := range exchanges {
		result = append(result, exchange.Label)
	}
	return result
}

func TestRecordsTimingAndExchange(t *testing.T) {
	var mutex sync.Mutex
	seen := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		mutex.Lock()
		seen["user-agent"] = request.UserAgent()
		seen["x-custom"] = request.Header.Get("X-Custom")
		seen["body"] = string(body)
		seen["length"] = strconv.FormatInt(request.ContentLength, 10)
		mutex.Unlock()
		writer.Header().Set("Content-Type", "application/json")
		writer.Header().Add("X-Multi", "one")
		writer.Header().Add("X-Multi", "two")
		writer.WriteHeader(http.StatusCreated)
		_, _ = writer.Write([]byte(`{"name":"café"}`))
	}))
	defer server.Close()

	client := NewClient()
	outcome := mustSend(t, client, plain, Request{
		Method: http.MethodPost, URL: server.URL + "/orders?draft=1",
		Headers:     []domain.Header{{Name: "x-custom", Value: "as typed"}, {Name: "Content-Length", Value: "999"}},
		Body:        TextBody("payload"),
		BodyPreview: "payload",
	})
	response := outcome.Response
	if response == nil {
		t.Fatal("no response")
	}
	if response.Status != http.StatusCreated || response.StatusText != "Created" || response.Protocol != "HTTP/1.1" {
		t.Errorf("status line: %d %q %q", response.Status, response.StatusText, response.Protocol)
	}
	if response.ContentType != "application/json" || response.Charset != "utf-8" {
		t.Errorf("content type %q, charset %q (sniffed)", response.ContentType, response.Charset)
	}
	if string(outcome.Body) != `{"name":"café"}` || response.BodySize != int64(len(outcome.Body)) || response.EncodedBodySize != response.BodySize {
		t.Errorf("body %q, size %d, encoded %d", outcome.Body, response.BodySize, response.EncodedBodySize)
	}
	if response.URL != server.URL+"/orders?draft=1" || response.Redirects != 0 || response.HeadersSize <= 0 {
		t.Errorf("response: %+v", response)
	}
	if value, _ := headerValue(response.Headers, "x-multi"); value != "one" {
		t.Errorf("response headers: %+v", response.Headers)
	}
	for _, header := range response.Headers {
		if header.Name != strings.ToLower(header.Name) {
			t.Errorf("response header %q is not lower case", header.Name)
		}
	}

	mutex.Lock()
	if seen["user-agent"] != "" {
		t.Errorf("Go's User-Agent was sent: %q", seen["user-agent"])
	}
	if seen["x-custom"] != "as typed" || seen["body"] != "payload" || seen["length"] != "7" {
		t.Errorf("server saw %v", seen)
	}
	mutex.Unlock()

	if len(outcome.Exchanges) != 1 {
		t.Fatalf("exchanges: %d", len(outcome.Exchanges))
	}
	exchange := outcome.Exchanges[0]
	if exchange.Label != LabelMain || exchange.Method != http.MethodPost || exchange.Status != http.StatusCreated || exchange.RequestBody != "payload" {
		t.Errorf("exchange: %+v", exchange)
	}
	if exchange.RemoteAddress != server.Listener.Addr().String() {
		t.Errorf("remote address %q, want %q", exchange.RemoteAddress, server.Listener.Addr().String())
	}
	if len(exchange.RequestHeaders) == 0 || exchange.RequestHeaders[0] != (domain.Header{Name: "Host", Value: strings.TrimPrefix(server.URL, "http://")}) {
		t.Errorf("Host is not the first header sent: %+v", exchange.RequestHeaders)
	}
	if value, _ := headerValue(exchange.RequestHeaders, "x-custom"); value != "as typed" {
		t.Errorf("sent headers: %+v", exchange.RequestHeaders)
	}
	if value, _ := headerValue(exchange.RequestHeaders, "Content-Length"); value != "7" {
		t.Errorf("Content-Length sent should be the real one: %q", value)
	}
	if _, found := headerValue(exchange.RequestHeaders, "User-Agent"); found {
		t.Errorf("an empty User-Agent is listed: %+v", exchange.RequestHeaders)
	}
	timing := exchange.Timing
	if timing.Total <= 0 || timing.Connection <= 0 || timing.ConnectionReused || timing.TLSHandshake != 0 {
		t.Errorf("timing of a new connection: %+v", timing)
	}
	if sum := timing.Connection + timing.RequestSent + timing.Waiting + timing.Download; sum > timing.Total+1 {
		t.Errorf("phases (%.3f) exceed the total (%.3f)", sum, timing.Total)
	}
	if response.Timing != timing || response.DurationMs <= 0 {
		t.Errorf("response timing %+v, duration %f", response.Timing, response.DurationMs)
	}

	// The next send on the same settings reuses the connection.
	second := mustSend(t, client, plain, Request{URL: server.URL})
	if reused := second.Exchanges[0].Timing; !reused.ConnectionReused || reused.Connection != 0 {
		t.Errorf("the connection was not reused: %+v", reused)
	}

	// A response file receives the body instead of memory.
	responseFile := filepath.Join(t.TempDir(), "body")
	saved := mustSend(t, client, plain, Request{URL: server.URL, ResponseFile: responseFile})
	data, err := os.ReadFile(responseFile)
	if err != nil || string(data) != `{"name":"café"}` || saved.Body != nil || saved.Response.BodyFile != responseFile || saved.Response.Charset != "utf-8" {
		t.Errorf("response file: %q (%v), memory %q, %+v", data, err, saved.Body, saved.Response)
	}

	// Progress is reported.
	var progress []int64
	mustSend(t, client, plain, Request{URL: server.URL, OnProgress: func(received int64) { progress = append(progress, received) }})
	if len(progress) == 0 || progress[0] <= 0 {
		t.Errorf("no progress reported: %v", progress)
	}

	// A URL without a host is refused before anything is sent.
	if _, err := send(t, client, plain, Request{URL: "/relative"}); failures.KindOf(err) != failures.KindInvalidInput {
		t.Errorf("relative URL: %v", err)
	}
}

func TestFollowsRedirectsByHand(t *testing.T) {
	type hop struct{ method, body, contentType, cookie string }
	var mutex sync.Mutex
	hops := map[string]hop{}
	record := func(request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		mutex.Lock()
		hops[request.URL.Path] = hop{request.Method, string(body), request.Header.Get("Content-Type"), request.Header.Get("Cookie")}
		mutex.Unlock()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(writer http.ResponseWriter, request *http.Request) {
		record(request)
		http.SetCookie(writer, &http.Cookie{Name: "session", Value: "abc", Path: "/"})
		writer.Header().Set("Location", "/keep")
		writer.WriteHeader(http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/keep", func(writer http.ResponseWriter, request *http.Request) {
		record(request)
		writer.Header().Set("Location", "final?step=3")
		writer.WriteHeader(http.StatusSeeOther)
	})
	mux.HandleFunc("/final", func(writer http.ResponseWriter, request *http.Request) {
		record(request)
		_, _ = writer.Write([]byte("done"))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	jar, _ := cookiejar.New(nil)
	request := Request{
		Method: http.MethodPost, URL: server.URL + "/start",
		Headers:         []domain.Header{{Name: "Content-Type", Value: "text/plain"}, {Name: "Cookie", Value: "typed=1"}},
		Body:            TextBody("payload"),
		BodyPreview:     "payload",
		FollowRedirects: true, MaximumRedirects: 5, Jar: jar,
	}
	outcome := mustSend(t, NewClient(), plain, request)
	if string(outcome.Body) != "done" || outcome.Response.Redirects != 2 || outcome.Response.URL != server.URL+"/final?step=3" {
		t.Errorf("final: %q, %+v", outcome.Body, outcome.Response)
	}
	if got := labels(outcome.Exchanges); strings.Join(got, ",") != "main,redirect,redirect" {
		t.Errorf("labels: %v", got)
	}
	statuses := []int{}
	for _, exchange := range outcome.Exchanges {
		statuses = append(statuses, exchange.Status)
	}
	if fmt.Sprint(statuses) != "[307 303 200]" {
		t.Errorf("statuses: %v", statuses)
	}
	mutex.Lock()
	if hops["/start"] != (hop{"POST", "payload", "text/plain", "typed=1"}) {
		t.Errorf("start: %+v", hops["/start"])
	}
	// 307 keeps the method and body; the typed cookie is not carried over,
	// the jar's is.
	if hops["/keep"] != (hop{"POST", "payload", "text/plain", "session=abc"}) {
		t.Errorf("307 hop: %+v", hops["/keep"])
	}
	// 303 turns into a GET without a body or its Content-Type.
	if hops["/final"] != (hop{"GET", "", "", "session=abc"}) {
		t.Errorf("303 hop: %+v", hops["/final"])
	}
	if outcome.Exchanges[2].RequestBody != "" || outcome.Exchanges[1].RequestBody != "payload" {
		t.Errorf("request bodies recorded: %q, %q", outcome.Exchanges[1].RequestBody, outcome.Exchanges[2].RequestBody)
	}
	mutex.Unlock()

	// 302 after a POST becomes a GET too; after a PUT as well.
	redirectServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/found" {
			http.Redirect(writer, request, "/target", http.StatusFound)
			return
		}
		_, _ = writer.Write([]byte(request.Method))
	}))
	defer redirectServer.Close()
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		found := mustSend(t, NewClient(), plain, Request{Method: method, URL: redirectServer.URL + "/found", Body: TextBody("x"), FollowRedirects: true, MaximumRedirects: 5})
		if string(found.Body) != "GET" {
			t.Errorf("302 after %s: the next hop was %s", method, found.Body)
		}
	}

	// Without following, the redirect is the response.
	notFollowed := mustSend(t, NewClient(), plain, Request{Method: http.MethodPost, URL: server.URL + "/start", Body: TextBody("payload")})
	if location, _ := headerValue(notFollowed.Response.Headers, "location"); notFollowed.Response.Status != http.StatusTemporaryRedirect || location != "/keep" || len(notFollowed.Exchanges) != 1 {
		t.Errorf("not followed: %+v", notFollowed.Response)
	}
}

func TestStopsAtMaximumRedirects(t *testing.T) {
	var count int
	var mutex sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mutex.Lock()
		count++
		next := count
		mutex.Unlock()
		http.Redirect(writer, request, "/loop/"+strconv.Itoa(next), http.StatusFound)
	}))
	defer server.Close()

	outcome, err := send(t, NewClient(), plain, Request{URL: server.URL + "/loop", FollowRedirects: true, MaximumRedirects: 3})
	if failures.KindOf(err) != failures.KindTooManyRedirects || !strings.Contains(failures.MessageOf(err), "3 redirects") {
		t.Fatalf("got %v", err)
	}
	if len(outcome.Exchanges) != 4 || outcome.Response != nil {
		t.Errorf("exchanges %d (want the original and three redirects), response %+v", len(outcome.Exchanges), outcome.Response)
	}
	mutex.Lock()
	if count != 4 {
		t.Errorf("the server was asked %d times", count)
	}
	mutex.Unlock()

	// Within the limit it succeeds.
	limited := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		step, _ := strconv.Atoi(request.URL.Query().Get("step"))
		if step < 3 {
			http.Redirect(writer, request, "/?step="+strconv.Itoa(step+1), http.StatusMovedPermanently)
			return
		}
		_, _ = writer.Write([]byte("arrived"))
	}))
	defer limited.Close()
	arrived := mustSend(t, NewClient(), plain, Request{URL: limited.URL + "/?step=0", FollowRedirects: true, MaximumRedirects: 3})
	if string(arrived.Body) != "arrived" || arrived.Response.Redirects != 3 {
		t.Errorf("three redirects allowed: %q, %+v", arrived.Body, arrived.Response)
	}
}

func TestDropsAuthorizationOnAnotherHost(t *testing.T) {
	var mutex sync.Mutex
	received := map[string]string{}
	other := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mutex.Lock()
		received["other"] = request.Header.Get("Authorization")
		mutex.Unlock()
		_, _ = writer.Write([]byte("other"))
	}))
	defer other.Close()
	_, otherPort, _ := net.SplitHostPort(other.Listener.Addr().String())
	// The same server under another name: localhost instead of 127.0.0.1.
	otherURL := "http://localhost:" + otherPort + "/check"

	origin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/away":
			http.Redirect(writer, request, otherURL, http.StatusFound)
		case "/same":
			http.Redirect(writer, request, "/check", http.StatusFound)
		default:
			mutex.Lock()
			received["same"] = request.Header.Get("Authorization")
			mutex.Unlock()
			_, _ = writer.Write([]byte("same"))
		}
	}))
	defer origin.Close()

	authorization := []domain.Header{{Name: "authorization", Value: "Bearer secret"}}
	client := NewClient()
	mustSend(t, client, plain, Request{URL: origin.URL + "/same", Headers: authorization, FollowRedirects: true, MaximumRedirects: 5})
	mustSend(t, client, plain, Request{URL: origin.URL + "/away", Headers: authorization, FollowRedirects: true, MaximumRedirects: 5})
	mutex.Lock()
	if received["same"] != "Bearer secret" {
		t.Errorf("Authorization dropped on the same host: %q", received["same"])
	}
	if received["other"] != "" {
		t.Errorf("Authorization sent to another host: %q", received["other"])
	}
	mutex.Unlock()

	mustSend(t, client, plain, Request{URL: origin.URL + "/away", Headers: authorization, FollowRedirects: true, MaximumRedirects: 5, ForwardAuthorization: true})
	mutex.Lock()
	if received["other"] != "Bearer secret" {
		t.Errorf("ForwardAuthorization did not forward: %q", received["other"])
	}
	mutex.Unlock()
}

func TestDecodesCompressedBodies(t *testing.T) {
	text := strings.Repeat("Rivet decodes what the server compressed. ", 50)
	compress := func(name string, data []byte) []byte {
		var buffer bytes.Buffer
		var writer io.WriteCloser
		switch name {
		case "gzip":
			writer = gzip.NewWriter(&buffer)
		case "zlib":
			writer = zlib.NewWriter(&buffer)
		case "flate":
			writer, _ = flate.NewWriter(&buffer, flate.DefaultCompression)
		case "br":
			writer = brotli.NewWriter(&buffer)
		case "zstd":
			writer, _ = zstd.NewWriter(&buffer)
		}
		_, _ = writer.Write(data)
		_ = writer.Close()
		return buffer.Bytes()
	}
	cases := []struct {
		name     string
		encoding string
		encoded  []byte
		want     string
	}{
		{"gzip", "gzip", compress("gzip", []byte(text)), text},
		{"x-gzip", "x-gzip", compress("gzip", []byte(text)), text},
		{"deflate as zlib", "deflate", compress("zlib", []byte(text)), text},
		{"raw deflate", "deflate", compress("flate", []byte(text)), text},
		{"brotli", "br", compress("br", []byte(text)), text},
		{"zstd", "zstd", compress("zstd", []byte(text)), text},
		{"two encodings, last applied first", "deflate, GZIP", compress("gzip", compress("zlib", []byte(text))), text},
		{"identity", "identity", []byte(text), text},
		{"unknown is shown as received", "compress", []byte("\x1f\x9draw"), "\x1f\x9draw"},
		{"empty gzip body", "gzip", nil, ""},
		{"empty deflate body", "deflate", nil, ""},
	}
	var current []byte
	var encoding string
	var mutex sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mutex.Lock()
		defer mutex.Unlock()
		if request.Header.Get("Accept-Encoding") != "" {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		writer.Header().Set("Content-Encoding", encoding)
		writer.Header().Set("Content-Type", "text/plain")
		_, _ = writer.Write(current)
	}))
	defer server.Close()
	client := NewClient()
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			mutex.Lock()
			current, encoding = testCase.encoded, testCase.encoding
			mutex.Unlock()
			outcome := mustSend(t, client, plain, Request{URL: server.URL})
			if outcome.Response.Status != http.StatusOK {
				t.Fatalf("status %d (Go added Accept-Encoding?)", outcome.Response.Status)
			}
			if string(outcome.Body) != testCase.want {
				t.Errorf("body: got %d bytes, want %d", len(outcome.Body), len(testCase.want))
			}
			if outcome.Response.BodySize != int64(len(testCase.want)) || outcome.Response.EncodedBodySize != int64(len(testCase.encoded)) {
				t.Errorf("sizes: decoded %d (want %d), encoded %d (want %d)", outcome.Response.BodySize, len(testCase.want), outcome.Response.EncodedBodySize, len(testCase.encoded))
			}
		})
	}

	// A body that claims gzip but is not fails.
	mutex.Lock()
	current, encoding = []byte("not gzip at all"), "gzip"
	mutex.Unlock()
	if _, err := send(t, client, plain, Request{URL: server.URL}); err == nil {
		t.Errorf("a broken gzip body should fail")
	}
}

func TestTimeout(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/slow-body" {
			writer.WriteHeader(http.StatusOK)
			_, _ = writer.Write([]byte("first part"))
			writer.(http.Flusher).Flush()
		}
		select {
		case <-request.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	client := NewClient()

	started := time.Now()
	outcome, err := send(t, client, plain, Request{URL: server.URL + "/slow-headers", Timeout: 100 * time.Millisecond})
	if failures.KindOf(err) != failures.KindTimeout || failures.MessageOf(err) != "No response after 100ms." {
		t.Fatalf("got %v", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("the timeout took %s", elapsed)
	}
	if len(outcome.Exchanges) != 1 || outcome.Exchanges[0].Failure == nil || outcome.Exchanges[0].Failure.Kind != string(failures.KindTimeout) {
		t.Errorf("the failed exchange is not recorded: %+v", outcome.Exchanges)
	}

	// The timeout covers the body too.
	outcome, err = send(t, client, plain, Request{URL: server.URL + "/slow-body", Timeout: 300 * time.Millisecond})
	if failures.KindOf(err) != failures.KindTimeout || failures.MessageOf(err) != "No response after 300ms." {
		t.Fatalf("slow body: got %v", err)
	}
	if outcome.Response == nil || string(outcome.Body) != "first part" {
		t.Errorf("the part received is kept: %+v %q", outcome.Response, outcome.Body)
	}

	// Cancelling is not a timeout.
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	if _, err := client.Do(ctx, plain, Request{Method: http.MethodGet, URL: server.URL + "/slow-headers"}); failures.KindOf(err) != failures.KindCancelled {
		t.Errorf("cancel: got %v", err)
	}
}

// tlsServer starts an HTTPS server with a certificate and options.
func tlsServer(t *testing.T, certificate tls.Certificate, http2 bool, configure func(*tls.Config), handler http.Handler) *httptest.Server {
	t.Helper()
	if handler == nil {
		handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			_, _ = writer.Write([]byte("secure " + request.Proto))
		})
	}
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = http2
	server.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}}
	if configure != nil {
		configure(server.TLS)
	}
	// The handshake failures the tests cause are expected; keep them quiet.
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

func TestCustomAuthorityAndUntrustedCertificate(t *testing.T) {
	directory := t.TempDir()
	authority := newAuthority(t, "Rivet Test Authority")
	leaf := authority.issue(t, "rivet.test", x509.ExtKeyUsageServerAuth, "localhost", "127.0.0.1")
	authorityFile := writeFile(t, directory, "authority.pem", certificatePEM(authority.certificate))
	server := tlsServer(t, leaf.pair, true, nil, nil)
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())

	trusted := Configuration{VerifyTLS: true, CustomAuthorityPath: authorityFile}
	client := NewClient()
	for _, address := range []string{server.URL, "https://localhost:" + port} {
		outcome := mustSend(t, client, trusted, Request{URL: address})
		if string(outcome.Body) != "secure HTTP/2.0" || outcome.Response.Protocol != "HTTP/2.0" {
			t.Errorf("%s: body %q, protocol %q", address, outcome.Body, outcome.Response.Protocol)
		}
		details := outcome.Exchanges[0].TLS
		if details == nil || details.Version != "TLS 1.3" || details.CipherSuite == "" || len(details.Certificates) != 2 {
			t.Fatalf("%s: TLS details %+v", address, details)
		}
		if details.Certificates[0].Fingerprint != Fingerprint(leaf.certificate) || !strings.Contains(details.Certificates[0].Subject, "rivet.test") ||
			!strings.Contains(details.Certificates[0].Issuer, "Rivet Test Authority") {
			t.Errorf("%s: certificate %+v", address, details.Certificates[0])
		}
		if outcome.Exchanges[0].Timing.TLSHandshake <= 0 {
			t.Errorf("%s: no TLS handshake time", address)
		}
	}
	// System roots kept beside the custom authority still trust it.
	mustSend(t, client, Configuration{VerifyTLS: true, CustomAuthorityPath: authorityFile, KeepSystemRoots: true}, Request{URL: server.URL})
	// HTTP/1.1 can be forced.
	if outcome := mustSend(t, client, Configuration{VerifyTLS: true, CustomAuthorityPath: authorityFile, HTTPVersion: HTTPVersion1}, Request{URL: server.URL}); outcome.Response.Protocol != "HTTP/1.1" {
		t.Errorf("forced HTTP/1.1: %q", outcome.Response.Protocol)
	}

	// Without the authority the certificate is untrusted, and the error
	// carries the chain so the user can decide.
	for _, address := range []string{server.URL, "https://localhost:" + port} {
		outcome, err := send(t, client, plain, Request{URL: address})
		if failures.KindOf(err) != failures.KindTLSUntrusted {
			t.Fatalf("%s: got %v", address, err)
		}
		untrusted, ok := UntrustedCertificates(err)
		wantHost, _, _ := net.SplitHostPort(strings.TrimPrefix(address, "https://"))
		if !ok || untrusted.Host != wantHost || len(untrusted.Certificates) != 2 || untrusted.Certificates[0].Fingerprint != Fingerprint(leaf.certificate) {
			t.Errorf("%s: untrusted error %+v", address, untrusted)
		}
		if len(outcome.Exchanges) != 1 || outcome.Exchanges[0].Failure == nil {
			t.Errorf("%s: failed exchange not recorded", address)
		}
	}

	// A trusted certificate for another name is refused, for a name and for
	// an IP address alike.
	wrongName := authority.issue(t, "wrong.test", x509.ExtKeyUsageServerAuth, "wrong.test")
	mismatched := tlsServer(t, wrongName.pair, false, nil, nil)
	_, mismatchedPort, _ := net.SplitHostPort(mismatched.Listener.Addr().String())
	for _, address := range []string{mismatched.URL, "https://localhost:" + mismatchedPort} {
		if _, err := send(t, client, trusted, Request{URL: address}); failures.KindOf(err) != failures.KindTLSUntrusted {
			t.Errorf("%s with a certificate for wrong.test: got %v", address, err)
		}
	}

	// Verification off accepts anything.
	if outcome := mustSend(t, client, Configuration{VerifyTLS: false}, Request{URL: mismatched.URL}); outcome.Response.Status != http.StatusOK {
		t.Errorf("verification off: %+v", outcome.Response)
	}

	// A missing or empty authority file is reported.
	for _, broken := range []string{filepath.Join(directory, "missing.pem"), writeFile(t, directory, "empty.pem", []byte("no certificate here"))} {
		if _, err := send(t, NewClient(), Configuration{VerifyTLS: true, CustomAuthorityPath: broken}, Request{URL: server.URL}); err == nil {
			t.Errorf("authority %s should fail", broken)
		}
	}
}

func TestPinnedExceptionIsTrusted(t *testing.T) {
	authority := newAuthority(t, "Unknown Authority")
	leaf := authority.issue(t, "self.test", x509.ExtKeyUsageServerAuth, "127.0.0.1", "localhost")
	server := tlsServer(t, leaf.pair, false, nil, nil)
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())

	var mutex sync.Mutex
	exceptions := map[string]string{}
	asked := []string{}
	configuration := Configuration{VerifyTLS: true, TrustedFingerprint: func(host string) string {
		mutex.Lock()
		defer mutex.Unlock()
		asked = append(asked, host)
		return exceptions[host]
	}}
	client := NewClient()
	_, err := send(t, client, configuration, Request{URL: server.URL})
	untrusted, ok := UntrustedCertificates(err)
	if !ok {
		t.Fatalf("expected an untrusted certificate, got %v", err)
	}

	// The user trusts this certificate for 127.0.0.1 only.
	mutex.Lock()
	exceptions["127.0.0.1"] = untrusted.Certificates[0].Fingerprint
	mutex.Unlock()
	if outcome := mustSend(t, client, configuration, Request{URL: server.URL}); string(outcome.Body) != "secure HTTP/1.1" {
		t.Errorf("pinned: %q", outcome.Body)
	}
	mutex.Lock()
	if len(asked) == 0 || asked[len(asked)-1] != "127.0.0.1" {
		t.Errorf("the exception was looked up for %v", asked)
	}
	mutex.Unlock()
	// Another host name is not covered by the exception.
	if _, err := send(t, client, configuration, Request{URL: "https://localhost:" + port}); failures.KindOf(err) != failures.KindTLSUntrusted {
		t.Errorf("exception used for another host: %v", err)
	}
	// A different certificate on the pinned host is not trusted (on a new
	// connection: the trusted one is still open).
	client.CloseIdle()
	mutex.Lock()
	exceptions["127.0.0.1"] = strings.Repeat("AB:", 31) + "AB"
	mutex.Unlock()
	if _, err := send(t, client, configuration, Request{URL: server.URL}); failures.KindOf(err) != failures.KindTLSUntrusted {
		t.Errorf("wrong fingerprint accepted: %v", err)
	}

	if fingerprint := Fingerprint(leaf.certificate); len(fingerprint) != 32*3-1 || strings.ToUpper(fingerprint) != fingerprint {
		t.Errorf("fingerprint format: %q", fingerprint)
	}
}

func TestClientCertificateMatching(t *testing.T) {
	certificates := []ClientCertificate{
		{Identifier: "empty", HostPattern: "  "},
		{Identifier: "wildcard", HostPattern: "*.example.test"},
		{Identifier: "port", HostPattern: "https://api.other.test:8443"},
		{Identifier: "exact", HostPattern: "API.Other.Test"},
	}
	cases := map[string]string{
		"api.example.test":      "wildcard",
		"api.example.test:443":  "wildcard",
		"example.test":          "",
		"deep.api.example.test": "wildcard",
		"api.other.test:8443":   "port",
		"api.other.test":        "exact",
		"api.other.test:9443":   "exact",
		"unrelated.test":        "",
		"API.EXAMPLE.TEST":      "wildcard",
		"api.example.test.evil": "",
		"other.test":            "",
	}
	for host, want := range cases {
		got := MatchClientCertificate(certificates, host)
		name := ""
		if got != nil {
			name = got.Identifier
		}
		if name != want {
			t.Errorf("%s: got %q, want %q", host, name, want)
		}
	}

	// End to end: a server that requires a client certificate.
	directory := t.TempDir()
	authority := newAuthority(t, "Client Authority")
	serverLeaf := authority.issue(t, "server", x509.ExtKeyUsageServerAuth, "127.0.0.1")
	clientLeaf := authority.issue(t, "rivet-client", x509.ExtKeyUsageClientAuth)
	var mutex sync.Mutex
	var presented string
	server := tlsServer(t, serverLeaf.pair, false, func(configuration *tls.Config) {
		configuration.ClientAuth = tls.RequireAndVerifyClientCert
		configuration.ClientCAs = authority.pool()
	}, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mutex.Lock()
		presented = request.TLS.PeerCertificates[0].Subject.CommonName
		mutex.Unlock()
		_, _ = writer.Write([]byte("hello client"))
	}))
	authorityFile := writeFile(t, directory, "authority.pem", certificatePEM(authority.certificate))
	certificateFile := writeFile(t, directory, "client.pem", certificatePEM(clientLeaf.certificate, authority.certificate))
	keyFile := writeFile(t, directory, "client-key.pem", keyPEM(t, clientLeaf.key))
	pfxData, err := pkcs12.Modern.Encode(clientLeaf.key, clientLeaf.certificate, []*x509.Certificate{authority.certificate}, "pfx-pass")
	if err != nil {
		t.Fatal(err)
	}
	pfxFile := writeFile(t, directory, "client.pfx", pfxData)

	base := Configuration{VerifyTLS: true, CustomAuthorityPath: authorityFile}
	pemConfiguration := base
	pemConfiguration.ClientCertificates = []ClientCertificate{
		{Identifier: "elsewhere", HostPattern: "elsewhere.test", Kind: "pem", CertificatePath: filepath.Join(directory, "missing.pem")},
		{Identifier: "local", HostPattern: "127.0.0.1:*", Kind: "pem", CertificatePath: certificateFile, KeyPath: keyFile},
	}
	outcome := mustSend(t, NewClient(), pemConfiguration, Request{URL: server.URL})
	if string(outcome.Body) != "hello client" || outcome.Exchanges[0].ClientCertificate != "127.0.0.1:*" {
		t.Errorf("PEM: body %q, certificate %q", outcome.Body, outcome.Exchanges[0].ClientCertificate)
	}
	mutex.Lock()
	if presented != "rivet-client" {
		t.Errorf("the server saw %q", presented)
	}
	presented = ""
	mutex.Unlock()

	pfxConfiguration := base
	pfxConfiguration.ClientCertificates = []ClientCertificate{{Identifier: "pfx", HostPattern: "127.0.0.1", Kind: "pfx", PFXPath: pfxFile, Passphrase: "pfx-pass"}}
	if outcome := mustSend(t, NewClient(), pfxConfiguration, Request{URL: server.URL}); string(outcome.Body) != "hello client" {
		t.Errorf("PFX: %q", outcome.Body)
	}

	// No certificate for this host: the handshake fails and says why.
	_, err = send(t, NewClient(), base, Request{URL: server.URL})
	if failures.KindOf(err) != failures.KindTLSHandshake || !strings.Contains(failures.MessageOf(err), "client certificate") {
		t.Errorf("no client certificate: %v", err)
	}
	// A wrong passphrase is reported before anything is sent.
	wrong := base
	wrong.ClientCertificates = []ClientCertificate{{Identifier: "pfx", HostPattern: "127.0.0.1", Kind: "pfx", PFXPath: pfxFile, Passphrase: "nope"}}
	if _, err := send(t, NewClient(), wrong, Request{URL: server.URL}); err == nil {
		t.Errorf("a wrong passphrase should fail")
	}

	// The settings can describe both kinds of file.
	described, err := InspectCertificate(certificateFile, "")
	if err != nil || len(described) != 2 || !strings.Contains(described[0].Subject, "rivet-client") {
		t.Errorf("PEM inspection: %+v (%v)", described, err)
	}
	described, err = InspectCertificate(pfxFile, "pfx-pass")
	if err != nil || len(described) != 2 || described[0].Fingerprint != Fingerprint(clientLeaf.certificate) {
		t.Errorf("PFX inspection: %+v (%v)", described, err)
	}
	if _, err := InspectCertificate(keyFile, ""); err == nil {
		t.Errorf("a key file holds no certificate")
	}
}

func TestServerSentEvents(t *testing.T) {
	firstSeen := make(chan struct{})
	var streamed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		flusher := writer.(http.Flusher)
		_, _ = io.WriteString(writer, "event: greeting\nid: 1\ndata: hello\ndata: world\n\n")
		flusher.Flush()
		// The rest is sent only once the client has seen the first event,
		// which proves events are published as they arrive.
		select {
		case <-firstSeen:
			streamed.Store(true)
		case <-time.After(3 * time.Second):
		}
		_, _ = io.WriteString(writer, ": a comment\r\n\r\ndata:no space\r\n\r\nid: 7\r\ndata: tail without blank line")
	}))
	defer server.Close()

	events := []domain.StreamEvent{}
	var once sync.Once
	outcome := mustSend(t, NewClient(), plain, Request{URL: server.URL, OnStreamEvent: func(event domain.StreamEvent) {
		events = append(events, event)
		once.Do(func() { close(firstSeen) })
	}})
	if !streamed.Load() {
		t.Errorf("the first event was not published before the body ended")
	}
	want := []domain.StreamEvent{
		{Event: "greeting", ID: "1", Data: "hello\nworld"},
		{Event: "message", Data: "no space"},
		{Event: "message", ID: "7", Data: "tail without blank line"},
	}
	if len(events) != len(want) {
		t.Fatalf("events: %+v", events)
	}
	for index, event := range events {
		if event.ReceivedAt.IsZero() {
			t.Errorf("event %d has no time", index)
		}
		event.ReceivedAt = time.Time{}
		if event != want[index] {
			t.Errorf("event %d: got %+v, want %+v", index, event, want[index])
		}
	}
	if outcome.Response.ContentType != "text/event-stream" || !strings.Contains(string(outcome.Body), "tail without blank line") {
		t.Errorf("the stream body is kept too: %+v", outcome.Response)
	}
}

func TestBodyLimitTruncates(t *testing.T) {
	const size = 10000
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write(bytes.Repeat([]byte("x"), size))
	}))
	defer server.Close()
	client := NewClient()

	limited := mustSend(t, client, plain, Request{URL: server.URL, BodyLimit: 1000})
	if !limited.Response.Truncated || limited.Response.BodySize != 1000 || len(limited.Body) != 1000 {
		t.Errorf("in memory: truncated %v, size %d, body %d", limited.Response.Truncated, limited.Response.BodySize, len(limited.Body))
	}
	responseFile := filepath.Join(t.TempDir(), "body")
	saved := mustSend(t, client, plain, Request{URL: server.URL, BodyLimit: 1000, ResponseFile: responseFile})
	info, err := os.Stat(responseFile)
	if err != nil || info.Size() != 1000 || !saved.Response.Truncated {
		t.Errorf("file: %v, %v, truncated %v", info, err, saved.Response.Truncated)
	}
	for _, limit := range []int64{0, size, size + 1} {
		whole := mustSend(t, client, plain, Request{URL: server.URL, BodyLimit: limit})
		if whole.Response.Truncated || whole.Response.BodySize != size || len(whole.Body) != size {
			t.Errorf("limit %d: truncated %v, size %d", limit, whole.Response.Truncated, whole.Response.BodySize)
		}
	}
}

func TestHandshakeRetries(t *testing.T) {
	var mutex sync.Mutex
	attempts := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		mutex.Lock()
		attempts = append(attempts, strings.Join(request.Header.Values("Authorization"), "|")+" "+string(body))
		mutex.Unlock()
		if request.Header.Get("Authorization") == "Token good" {
			_, _ = writer.Write([]byte("welcome"))
			return
		}
		writer.Header().Set("WWW-Authenticate", `Token realm="test"`)
		writer.WriteHeader(http.StatusUnauthorized)
		_, _ = writer.Write([]byte("denied"))
	}))
	defer server.Close()
	client := NewClient()
	request := Request{
		Method: http.MethodPost, URL: server.URL, Body: TextBody("data"),
		Headers: []domain.Header{{Name: "Authorization", Value: "Token first"}, {Name: "X-Other", Value: "kept"}},
	}

	request.Handshake = func(response *http.Response, body []byte) ([]domain.Header, bool, error) {
		if response.Header.Get("WWW-Authenticate") != `Token realm="test"` || string(body) != "denied" {
			return nil, false, errors.New("unexpected challenge")
		}
		return []domain.Header{{Name: "Authorization", Value: "Token good"}}, true, nil
	}
	outcome := mustSend(t, client, plain, request)
	if string(outcome.Body) != "welcome" || strings.Join(labels(outcome.Exchanges), ",") != "handshake,main" || outcome.Exchanges[0].Status != http.StatusUnauthorized {
		t.Errorf("handshake: %q, %v", outcome.Body, labels(outcome.Exchanges))
	}
	mutex.Lock()
	if strings.Join(attempts, ";") != "Token first data;Token good data" {
		t.Errorf("attempts: %q (the body is sent again and the header replaced)", attempts)
	}
	attempts = nil
	mutex.Unlock()

	// A handshake that gives up keeps the 401 and its body.
	request.Handshake = func(*http.Response, []byte) ([]domain.Header, bool, error) { return nil, false, nil }
	outcome = mustSend(t, client, plain, request)
	if outcome.Response.Status != http.StatusUnauthorized || string(outcome.Body) != "denied" || len(outcome.Exchanges) != 1 {
		t.Errorf("gave up: %d %q %v", outcome.Response.Status, outcome.Body, labels(outcome.Exchanges))
	}

	// A handshake error is an auth failure.
	request.Handshake = func(*http.Response, []byte) ([]domain.Header, bool, error) {
		return nil, false, errors.New("bad challenge")
	}
	if _, err := send(t, client, plain, request); failures.KindOf(err) != failures.KindAuthFailed {
		t.Errorf("handshake error: %v", err)
	}

	// Retries stop after two tries.
	request.Handshake = func(*http.Response, []byte) ([]domain.Header, bool, error) {
		return []domain.Header{{Name: "Authorization", Value: "Token still-bad"}}, true, nil
	}
	outcome = mustSend(t, client, plain, request)
	if outcome.Response.Status != http.StatusUnauthorized || strings.Join(labels(outcome.Exchanges), ",") != "handshake,handshake,main" {
		t.Errorf("endless handshake: %d %v", outcome.Response.Status, labels(outcome.Exchanges))
	}
}

// fakeSOCKS4 is a SOCKS4a proxy that sends every connection to target.
func fakeSOCKS4(t *testing.T, target string) (string, *[]string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	var mutex sync.Mutex
	requested := []string{}
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer connection.Close()
				header := make([]byte, 8)
				if _, err := io.ReadFull(connection, header); err != nil {
					return
				}
				readText := func() string {
					text := []byte{}
					one := make([]byte, 1)
					for {
						if _, err := connection.Read(one); err != nil || one[0] == 0 {
							return string(text)
						}
						text = append(text, one[0])
					}
				}
				user := readText()
				host := net.IP(header[4:8]).String()
				if header[4] == 0 && header[5] == 0 && header[6] == 0 && header[7] != 0 {
					host = readText()
				}
				port := int(header[2])<<8 | int(header[3])
				mutex.Lock()
				requested = append(requested, user+"@"+host+":"+strconv.Itoa(port))
				mutex.Unlock()
				upstream, err := net.Dial("tcp", target)
				if err != nil {
					_, _ = connection.Write([]byte{0, 0x5b, 0, 0, 0, 0, 0, 0})
					return
				}
				defer upstream.Close()
				_, _ = connection.Write([]byte{0, 0x5a, 0, 0, 0, 0, 0, 0})
				go func() { _, _ = io.Copy(upstream, connection) }()
				_, _ = io.Copy(connection, upstream)
			}()
		}
	}()
	return listener.Addr().String(), &requested
}

func TestManualProxyAndBypass(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte("direct " + request.Host))
	}))
	defer origin.Close()
	var mutex sync.Mutex
	proxyAuthorization := ""
	proxyServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mutex.Lock()
		proxyAuthorization = request.Header.Get("Proxy-Authorization")
		mutex.Unlock()
		_, _ = writer.Write([]byte("via proxy for " + request.URL.String()))
	}))
	defer proxyServer.Close()
	proxyHost, proxyPortText, _ := net.SplitHostPort(proxyServer.Listener.Addr().String())
	proxyPort, _ := strconv.Atoi(proxyPortText)

	configuration := Configuration{VerifyTLS: true, Proxy: ProxySettings{
		Mode: ProxyManual, Protocol: "http", Host: proxyHost, Port: proxyPort,
		Username: "me", Password: "pa ss", Bypass: "*.internal.test; 127.0.0.1",
	}}
	client := NewClient()
	// example.test is never resolved: the proxy answers for it.
	outcome := mustSend(t, client, configuration, Request{URL: "http://example.test/path?q=1"})
	if string(outcome.Body) != "via proxy for http://example.test/path?q=1" {
		t.Errorf("through the proxy: %q", outcome.Body)
	}
	if want := "http://" + proxyHost + ":" + proxyPortText; outcome.Exchanges[0].Proxy != want {
		t.Errorf("proxy label %q, want %q", outcome.Exchanges[0].Proxy, want)
	}
	mutex.Lock()
	if want := "Basic " + base64.StdEncoding.EncodeToString([]byte("me:pa ss")); proxyAuthorization != want {
		t.Errorf("Proxy-Authorization %q, want %q", proxyAuthorization, want)
	}
	mutex.Unlock()

	// A bypassed host goes direct.
	direct := mustSend(t, client, configuration, Request{URL: origin.URL})
	if !strings.HasPrefix(string(direct.Body), "direct ") || direct.Exchanges[0].Proxy != "" {
		t.Errorf("bypass: %q, label %q", direct.Body, direct.Exchanges[0].Proxy)
	}

	// SOCKS4a: the proxy resolves the name.
	_, originPort, _ := net.SplitHostPort(origin.Listener.Addr().String())
	socksAddress, requested := fakeSOCKS4(t, origin.Listener.Addr().String())
	socksHost, socksPortText, _ := net.SplitHostPort(socksAddress)
	socksPort, _ := strconv.Atoi(socksPortText)
	socks := Configuration{VerifyTLS: true, Proxy: ProxySettings{Mode: ProxyManual, Protocol: "socks4", Host: socksHost, Port: socksPort, Username: "rivet"}}
	viaSocks := mustSend(t, NewClient(), socks, Request{URL: "http://named.test:" + originPort + "/"})
	if string(viaSocks.Body) != "direct named.test:"+originPort || viaSocks.Exchanges[0].Proxy != "socks4://"+socksAddress {
		t.Errorf("SOCKS4: %q, label %q", viaSocks.Body, viaSocks.Exchanges[0].Proxy)
	}
	if len(*requested) != 1 || (*requested)[0] != "rivet@named.test:"+originPort {
		t.Errorf("SOCKS4 request: %v", *requested)
	}

	// A proxy that is not there is a proxy failure.
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	closedPort := closed.Addr().(*net.TCPAddr).Port
	closed.Close()
	down := Configuration{VerifyTLS: true, Proxy: ProxySettings{Mode: ProxyManual, Protocol: "http", Host: "127.0.0.1", Port: closedPort}}
	if _, err := send(t, NewClient(), down, Request{URL: "http://example.test/"}); failures.KindOf(err) != failures.KindProxyFailed {
		t.Errorf("proxy down: %v", err)
	}

	// Settings errors.
	if _, err := send(t, NewClient(), Configuration{Proxy: ProxySettings{Mode: ProxyManual}}, Request{URL: origin.URL}); err == nil {
		t.Errorf("a manual proxy without host should fail")
	}
	if _, err := send(t, NewClient(), Configuration{Proxy: ProxySettings{Mode: "carrier-pigeon"}}, Request{URL: origin.URL}); err == nil {
		t.Errorf("an unknown proxy mode should fail")
	}

	// The bypass patterns.
	bypass := parseBypass("*.internal.test, .corp.test;localhost <local> 10.0.0.*")
	matches := map[string]bool{
		"api.internal.test":     true,
		"internal.test":         true,
		"api.internal.test:443": true,
		"corp.test":             true,
		"a.b.corp.test":         true,
		"b.corp.test":           true,
		"LOCALHOST:8080":        true,
		"intranet":              true,
		"10.0.0.7":              true,
		"10.0.1.7":              false,
		"example.test":          false,
	}
	for host, want := range matches {
		if got := bypass.matches(host); got != want {
			t.Errorf("bypass %q: got %v, want %v", host, got, want)
		}
	}
}

func TestParseScutilOutput(t *testing.T) {
	output := `<dictionary> {
  ExceptionsList : <array> {
    0 : *.local
    1 : 169.254.*
    2 : intranet.corp.test
  }
  ExcludeSimpleHostnames : 1
  FTPPassive : 1
  HTTPEnable : 1
  HTTPPort : 8080
  HTTPProxy : proxy.corp.test
  HTTPSEnable : 1
  HTTPSProxy : secure.corp.test
  ProxyAutoConfigEnable : 0
}
`
	proxies := &systemProxies{bypass: parseBypass("localhost,127.0.0.1,::1")}
	parseScutil(output, proxies)
	if proxies.http == nil || proxies.http.String() != "http://proxy.corp.test:8080" {
		t.Errorf("HTTP proxy: %v", proxies.http)
	}
	if proxies.https == nil || proxies.https.String() != "http://secure.corp.test:443" {
		t.Errorf("HTTPS proxy (default port): %v", proxies.https)
	}
	cases := map[string]string{
		"https://api.example.test/":    "secure.corp.test:443",
		"http://api.example.test/":     "proxy.corp.test:8080",
		"http://printer.local/":        "",
		"http://169.254.1.1/":          "",
		"https://intranet.corp.test/":  "",
		"http://intranet/":             "",
		"http://localhost:4200/":       "",
		"https://other.corp.test:8443": "secure.corp.test:443",
	}
	for address, want := range cases {
		target, _ := url.Parse(address)
		chosen, err := proxies.forRequest(target)
		got := ""
		if chosen != nil {
			got = chosen.Host
		}
		if err != nil || got != want {
			t.Errorf("%s: got %q (%v), want %q", address, got, err, want)
		}
	}

	// Disabled proxies are ignored.
	disabled := &systemProxies{}
	parseScutil("<dictionary> {\n  HTTPEnable : 0\n  HTTPProxy : off.test\n  HTTPSEnable : 1\n}\n", disabled)
	if disabled.http != nil || disabled.https != nil || len(disabled.bypass) != 0 {
		t.Errorf("disabled: %+v", disabled)
	}

	// The environment is the fallback elsewhere.
	t.Setenv("HTTPS_PROXY", "env.proxy.test:3128")
	if parsed := environmentProxy("HTTPS_PROXY", "https_proxy"); parsed == nil || parsed.String() != "http://env.proxy.test:3128" {
		t.Errorf("environment proxy: %v", parsed)
	}
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("https_proxy", "")
	if parsed := environmentProxy("HTTPS_PROXY", "https_proxy"); parsed != nil {
		t.Errorf("no environment proxy: %v", parsed)
	}
}

// timeoutError is a net.Error that timed out.
type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func TestClassifyFailures(t *testing.T) {
	refused := &net.OpError{Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9}, Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
	cases := []struct {
		name    string
		err     error
		timeout time.Duration
		kind    failures.Kind
		message string
	}{
		{"failure passes through", failures.New(failures.KindInvalidInput, "Bad."), 0, failures.KindInvalidInput, "Bad."},
		{"untrusted", fmt.Errorf("handshake: %w", &UntrustedError{Host: "a.test", Reason: "unknown authority"}), 0, failures.KindTLSUntrusted, "The server's certificate is not trusted."},
		{"cancelled", fmt.Errorf("get: %w", context.Canceled), 0, failures.KindCancelled, "Cancelled."},
		{"deadline with timeout", fmt.Errorf("get: %w", context.DeadlineExceeded), 30 * time.Second, failures.KindTimeout, "No response after 30 s."},
		{"deadline without timeout", context.DeadlineExceeded, 0, failures.KindTimeout, "No response in time."},
		{"network timeout", &net.OpError{Op: "read", Err: timeoutError{}}, 1500 * time.Millisecond, failures.KindTimeout, "No response after 1.5s."},
		{"proxy", errors.New("proxyconnect tcp: dial tcp 127.0.0.1:3128: connect: connection refused"), 0, failures.KindProxyFailed, "The proxy http://p:1 refused the connection: connection refused"},
		{"dns", &net.DNSError{Err: "no such host", Name: "nowhere.test", IsNotFound: true}, 0, failures.KindDNSFailed, "Could not resolve nowhere.test."},
		{"refused", refused, 0, failures.KindConnectionRefused, "Nothing is listening on 127.0.0.1:9."},
		{"reset", &net.OpError{Op: "read", Err: os.NewSyscallError("read", syscall.ECONNRESET)}, 0, failures.KindConnectionReset, "The server closed the connection."},
		{"unexpected EOF", fmt.Errorf("reading: %w", io.ErrUnexpectedEOF), 0, failures.KindConnectionReset, "The server closed the connection."},
		{"tls alert", tls.AlertError(40), 0, failures.KindTLSHandshake, "The TLS handshake failed: handshake failure"},
		{"client certificate wanted", errors.New("remote error: tls: certificate required"), 0, failures.KindTLSHandshake, "The TLS handshake failed: the server wants a client certificate."},
		{"disk full", errors.New("write body: no space left on device"), 0, failures.KindNoSpace, "The disk is full."},
		{"anything else", errors.New("net/http: something odd: very odd"), 0, failures.KindNetwork, "very odd"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			failure := Classify(testCase.err, testCase.timeout, "http://p:1")
			if failure.Kind != testCase.kind || failure.Message != testCase.message {
				t.Errorf("got %s %q, want %s %q", failure.Kind, failure.Message, testCase.kind, testCase.message)
			}
			if testCase.kind != failures.KindInvalidInput && !errors.Is(failure, testCase.err) {
				t.Errorf("the cause is not kept")
			}
		})
	}

	// A real refused connection.
	listener, _ := net.Listen("tcp", "127.0.0.1:0")
	address := listener.Addr().String()
	listener.Close()
	outcome, err := send(t, NewClient(), plain, Request{URL: "http://" + address + "/"})
	if failures.KindOf(err) != failures.KindConnectionRefused || !strings.Contains(failures.MessageOf(err), address) {
		t.Errorf("refused: %v", err)
	}
	if len(outcome.Exchanges) != 1 || outcome.Exchanges[0].Failure == nil || outcome.Exchanges[0].Failure.Kind != string(failures.KindConnectionRefused) {
		t.Errorf("the failed exchange: %+v", outcome.Exchanges)
	}
}
