package transport

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/failures"
)

// Exchange labels.
const (
	LabelMain      = "main"
	LabelRedirect  = "redirect"
	LabelHandshake = "handshake"
)

// requestBodyPreviewLimit is how much of a request body the Timeline keeps.
const requestBodyPreviewLimit = 64 * 1024

// progressInterval limits progress events to ten a second.
const progressInterval = 100 * time.Millisecond

// BodySource opens the request body. It is called again for a redirect or
// a handshake that sends the body once more.
type BodySource func() (io.ReadCloser, int64, error)

// TextBody is a body source over text.
func TextBody(text string) BodySource {
	return func() (io.ReadCloser, int64, error) {
		return io.NopCloser(strings.NewReader(text)), int64(len(text)), nil
	}
}

// Request is one send to put on the wire.
type Request struct {
	Label                string
	Method               string
	URL                  string
	Headers              []domain.Header
	Body                 BodySource
	BodyPreview          string
	Timeout              time.Duration
	FollowRedirects      bool
	MaximumRedirects     int
	ForwardAuthorization bool
	// ResponseFile receives the decoded body. Empty keeps it in memory.
	ResponseFile  string
	BodyLimit     int64
	Jar           http.CookieJar
	OnProgress    func(received int64)
	OnStreamEvent func(domain.StreamEvent)
	// Handshake is asked after a 401: it returns the headers to replace for
	// a second try (Digest, NTLM), or false to keep the 401.
	Handshake func(response *http.Response, body []byte) ([]domain.Header, bool, error)
}

// Outcome is what a send produced on the wire.
type Outcome struct {
	Response  *domain.Response
	Exchanges []domain.Exchange
	// Body holds the decoded body when no ResponseFile was given.
	Body []byte
}

// Do sends a request, follows redirects by hand and reads the body.
func (client *Client) Do(ctx context.Context, configuration Configuration, request Request) (Outcome, error) {
	if request.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, request.Timeout)
		defer cancel()
	}
	outcome := Outcome{}
	started := time.Now()
	current := request
	label := request.Label
	if label == "" {
		label = LabelMain
	}
	redirects := 0
	handshakes := 0
	const maximumHandshakes = 2
	for {
		target, err := url.Parse(current.URL)
		if err != nil || target.Host == "" {
			return outcome, failures.New(failures.KindInvalidInput, "The URL "+current.URL+" is not valid.")
		}
		prepared, err := client.transportFor(configuration, target.Host)
		if err != nil {
			return outcome, failures.Wrap(failures.KindTLSHandshake, err.Error(), err)
		}
		httpRequest, err := client.build(ctx, current, target)
		if err != nil {
			return outcome, err
		}
		exchange, response, err := client.roundTrip(prepared, httpRequest, current)
		exchange.Label = label
		if err != nil {
			failure := Classify(err, request.Timeout, exchange.Proxy)
			exchange.Failure = &domain.Failure{Kind: string(failure.Kind), Message: failure.Message}
			outcome.Exchanges = append(outcome.Exchanges, exchange)
			return outcome, failure
		}
		if request.Jar != nil {
			request.Jar.SetCookies(target, response.Cookies())
		}

		if response.StatusCode == http.StatusUnauthorized && request.Handshake != nil && handshakes < maximumHandshakes {
			body, _ := io.ReadAll(io.LimitReader(response.Body, requestBodyPreviewLimit))
			response.Body.Close()
			headers, retry, err := request.Handshake(response, body)
			if err != nil {
				outcome.Exchanges = append(outcome.Exchanges, exchange)
				return outcome, failures.Wrap(failures.KindAuthFailed, err.Error(), err)
			}
			if retry {
				exchange.Label = LabelHandshake
				outcome.Exchanges = append(outcome.Exchanges, exchange)
				current.Headers = replaceHeaders(current.Headers, headers)
				handshakes++
				continue
			}
			// Keep the 401 as the final response.
			response.Body = io.NopCloser(strings.NewReader(string(body)))
		}

		if location := response.Header.Get("Location"); isRedirect(response.StatusCode) && location != "" && current.FollowRedirects {
			drain(response)
			exchange.Label = label
			outcome.Exchanges = append(outcome.Exchanges, exchange)
			redirects++
			if redirects > current.MaximumRedirects {
				return outcome, failures.New(failures.KindTooManyRedirects, fmt.Sprintf("Stopped after %d redirects.", current.MaximumRedirects))
			}
			next, err := target.Parse(location)
			if err != nil {
				return outcome, failures.New(failures.KindInvalidInput, "The redirect to "+location+" is not a valid URL.")
			}
			current = redirectRequest(current, response.StatusCode, target, next)
			label = LabelRedirect
			continue
		}

		final, body, err := client.receive(ctx, response, current, &exchange)
		outcome.Exchanges = append(outcome.Exchanges, exchange)
		outcome.Body = body
		if final != nil {
			final.Redirects = redirects
			final.DurationMs = milliseconds(time.Since(started))
			final.URL = current.URL
			final.Timing = exchange.Timing
			outcome.Response = final
		}
		if err != nil {
			return outcome, Classify(err, request.Timeout, exchange.Proxy)
		}
		return outcome, nil
	}
}

func isRedirect(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// redirectRequest prepares the next hop: 301, 302 and 303 become a GET
// without a body; the Authorization header is dropped on another host.
func redirectRequest(current Request, status int, from *url.URL, to *url.URL) Request {
	next := current
	next.URL = to.String()
	if status == http.StatusSeeOther || ((status == http.StatusMovedPermanently || status == http.StatusFound) && current.Method != http.MethodGet && current.Method != http.MethodHead) {
		next.Method = http.MethodGet
		next.Body = nil
		next.BodyPreview = ""
		next.Headers = withoutHeaders(next.Headers, "Content-Type", "Content-Length")
	}
	if !strings.EqualFold(from.Hostname(), to.Hostname()) && !current.ForwardAuthorization {
		next.Headers = withoutHeaders(next.Headers, "Authorization")
	}
	// Cookies of the old host are not carried; the jar adds the new ones.
	next.Headers = withoutHeaders(next.Headers, "Cookie")
	return next
}

func withoutHeaders(headers []domain.Header, names ...string) []domain.Header {
	kept := []domain.Header{}
	for _, header := range headers {
		drop := false
		for _, name := range names {
			if strings.EqualFold(header.Name, name) {
				drop = true
			}
		}
		if !drop {
			kept = append(kept, header)
		}
	}
	return kept
}

// replaceHeaders replaces headers by name, appending the new ones.
func replaceHeaders(headers []domain.Header, replacements []domain.Header) []domain.Header {
	names := make([]string, 0, len(replacements))
	for _, replacement := range replacements {
		names = append(names, replacement.Name)
	}
	return append(withoutHeaders(headers, names...), replacements...)
}

func drain(response *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, requestBodyPreviewLimit))
	response.Body.Close()
}

// build makes the http.Request, keeping header names as typed.
func (client *Client) build(ctx context.Context, request Request, target *url.URL) (*http.Request, error) {
	var body io.ReadCloser
	length := int64(0)
	if request.Body != nil {
		opened, size, err := request.Body()
		if err != nil {
			return nil, failures.Wrap(failures.KindFileNotFound, err.Error(), err)
		}
		body, length = opened, size
	}
	httpRequest, err := http.NewRequestWithContext(ctx, request.Method, target.String(), body)
	if err != nil {
		return nil, failures.Wrap(failures.KindInvalidInput, "The request could not be built: "+err.Error(), err)
	}
	// Keep the URL exactly as given (encoding is the caller's choice).
	httpRequest.URL = target
	if target.RawPath == "" && target.Opaque == "" {
		if index := strings.Index(request.URL, target.Host); index >= 0 {
			rest := request.URL[index+len(target.Host):]
			if cut := strings.IndexAny(rest, "?#"); cut >= 0 {
				rest = rest[:cut]
			}
			if rest != "" && rest != target.EscapedPath() {
				httpRequest.URL.Opaque = "//" + target.Host + rest
			}
		}
	}
	httpRequest.ContentLength = length
	if request.Body != nil {
		httpRequest.GetBody = func() (io.ReadCloser, error) {
			opened, _, err := request.Body()
			return opened, err
		}
	}
	httpRequest.Header = http.Header{}
	for _, header := range request.Headers {
		if strings.EqualFold(header.Name, "Host") {
			httpRequest.Host = header.Value
			continue
		}
		if strings.EqualFold(header.Name, "Content-Length") {
			continue
		}
		httpRequest.Header[header.Name] = append(httpRequest.Header[header.Name], header.Value)
	}
	if httpRequest.Header.Get("User-Agent") == "" && len(httpRequest.Header["User-Agent"]) == 0 {
		// Go would add its own; an empty value sends none.
		httpRequest.Header["User-Agent"] = []string{""}
	}
	if request.Jar != nil {
		cookies := request.Jar.Cookies(target)
		if len(cookies) > 0 {
			parts := []string{}
			if existing := cookieHeader(httpRequest.Header); existing != "" {
				parts = append(parts, existing)
			}
			for _, cookie := range cookies {
				parts = append(parts, cookie.Name+"="+cookie.Value)
			}
			deleteHeader(httpRequest.Header, "Cookie")
			httpRequest.Header["Cookie"] = []string{strings.Join(parts, "; ")}
		}
	}
	return httpRequest, nil
}

func cookieHeader(header http.Header) string {
	for name, values := range header {
		if strings.EqualFold(name, "Cookie") {
			return strings.Join(values, "; ")
		}
	}
	return ""
}

func deleteHeader(header http.Header, wanted string) {
	for name := range header {
		if strings.EqualFold(name, wanted) {
			delete(header, name)
		}
	}
}

// roundTrip sends one request and records the exchange up to the headers.
func (client *Client) roundTrip(prepared *preparedTransport, httpRequest *http.Request, request Request) (domain.Exchange, *http.Response, error) {
	exchange := domain.Exchange{Method: httpRequest.Method, URL: httpRequest.URL.String(), RequestBody: truncate(request.BodyPreview, requestBodyPreviewLimit)}
	exchange.Proxy = prepared.proxyLabel(httpRequest.URL.Host)
	if prepared.certificate != nil {
		exchange.ClientCertificate = prepared.certificate.HostPattern
	}
	var dnsStart, dnsDone, connectStart, connectDone, tlsStart, tlsDone, gotConnection, wroteRequest, firstByte time.Time
	var connectionReused bool
	var remoteAddress string
	// The trace callbacks run on the transport's goroutines (HTTP/2 writes
	// the request on its own), so the values they record are guarded.
	var traceMutex sync.Mutex
	record := func(target *time.Time) {
		traceMutex.Lock()
		*target = time.Now()
		traceMutex.Unlock()
	}
	start := time.Now()
	trace := &httptrace.ClientTrace{
		DNSStart:          func(httptrace.DNSStartInfo) { record(&dnsStart) },
		DNSDone:           func(httptrace.DNSDoneInfo) { record(&dnsDone) },
		ConnectStart:      func(string, string) { record(&connectStart) },
		ConnectDone:       func(string, string, error) { record(&connectDone) },
		TLSHandshakeStart: func() { record(&tlsStart) },
		TLSHandshakeDone:  func(tls.ConnectionState, error) { record(&tlsDone) },
		GotConn: func(info httptrace.GotConnInfo) {
			traceMutex.Lock()
			defer traceMutex.Unlock()
			gotConnection = time.Now()
			connectionReused = info.Reused
			if info.Conn != nil {
				remoteAddress = info.Conn.RemoteAddr().String()
			}
		},
		WroteRequest:         func(httptrace.WroteRequestInfo) { record(&wroteRequest) },
		GotFirstResponseByte: func() { record(&firstByte) },
	}
	httpRequest = httpRequest.WithContext(httptrace.WithClientTrace(httpRequest.Context(), trace))
	exchange.RequestHeaders = sentHeaders(httpRequest)
	response, err := prepared.transport.RoundTrip(httpRequest)
	traceMutex.Lock()
	exchange.RemoteAddress = remoteAddress
	exchange.Timing = domain.Timing{
		DNSLookup:        span(dnsStart, dnsDone),
		Connection:       span(connectStart, connectDone),
		TLSHandshake:     span(tlsStart, tlsDone),
		ConnectionReused: connectionReused,
	}
	if !wroteRequest.IsZero() {
		reference := gotConnection
		if reference.IsZero() {
			reference = start
		}
		exchange.Timing.RequestSent = span(reference, wroteRequest)
		exchange.Timing.Waiting = span(wroteRequest, firstByte)
	}
	traceMutex.Unlock()
	exchange.Timing.Total = milliseconds(time.Since(start))
	if err != nil {
		return exchange, nil, err
	}
	exchange.Protocol = response.Proto
	exchange.Status = response.StatusCode
	exchange.StatusText = statusText(response)
	exchange.Headers = responseHeaders(response)
	exchange.TLS = tlsDetails(response.TLS)
	return exchange, response, nil
}

// sentHeaders lists the request headers as they go on the wire: Host,
// then the headers as set, then Content-Length.
func sentHeaders(httpRequest *http.Request) []domain.Header {
	host := httpRequest.Host
	if host == "" {
		host = httpRequest.URL.Host
	}
	headers := []domain.Header{{Name: "Host", Value: host}}
	names := make([]string, 0, len(httpRequest.Header))
	for name := range httpRequest.Header {
		names = append(names, name)
	}
	sortHeaderNames(names)
	for _, name := range names {
		for _, value := range httpRequest.Header[name] {
			if value == "" && strings.EqualFold(name, "User-Agent") {
				continue
			}
			headers = append(headers, domain.Header{Name: name, Value: value})
		}
	}
	if httpRequest.ContentLength > 0 {
		headers = append(headers, domain.Header{Name: "Content-Length", Value: strconv.FormatInt(httpRequest.ContentLength, 10)})
	}
	return headers
}

func responseHeaders(response *http.Response) []domain.Header {
	headers := []domain.Header{}
	names := make([]string, 0, len(response.Header))
	for name := range response.Header {
		names = append(names, name)
	}
	sortHeaderNames(names)
	for _, name := range names {
		for _, value := range response.Header[name] {
			headers = append(headers, domain.Header{Name: strings.ToLower(name), Value: value})
		}
	}
	return headers
}

func statusText(response *http.Response) string {
	text := strings.TrimSpace(strings.TrimPrefix(response.Status, strconv.Itoa(response.StatusCode)))
	if text == "" {
		text = http.StatusText(response.StatusCode)
	}
	return text
}

// receive reads the body of the final response into the file, decoding it,
// and publishes server-sent events as they complete.
func (client *Client) receive(ctx context.Context, response *http.Response, request Request, exchange *domain.Exchange) (*domain.Response, []byte, error) {
	defer response.Body.Close()
	downloadStart := time.Now()
	contentType := response.Header.Get("Content-Type")
	mediaType, parameters, _ := mime.ParseMediaType(contentType)
	result := &domain.Response{
		Status:      response.StatusCode,
		StatusText:  statusText(response),
		Protocol:    response.Proto,
		Headers:     exchange.Headers,
		ContentType: mediaType,
		Charset:     strings.ToLower(parameters["charset"]),
		BodyFile:    request.ResponseFile,
		HeadersSize: headersSize(response),
	}
	counter := &countingReader{reader: response.Body}
	decoded, err := decodedReader(response.Header.Get("Content-Encoding"), counter)
	if err != nil {
		return result, nil, err
	}
	var sink io.Writer
	var memory *strings.Builder
	var file *os.File
	if request.ResponseFile != "" {
		file, err = os.Create(request.ResponseFile)
		if err != nil {
			return result, nil, fmt.Errorf("saving the response body: %w", err)
		}
		sink = file
	} else {
		memory = &strings.Builder{}
		sink = memory
	}
	var source io.Reader = decoded
	if request.BodyLimit > 0 {
		source = io.LimitReader(decoded, request.BodyLimit+1)
	}
	var stream *streamParser
	if mediaType == "text/event-stream" && request.OnStreamEvent != nil {
		stream = newStreamParser(request.OnStreamEvent)
		sink = io.MultiWriter(sink, stream)
	}
	progress := &progressWriter{report: request.OnProgress}
	written, copyErr := io.Copy(io.MultiWriter(sink, progress), source)
	if stream != nil {
		stream.flush()
	}
	if file != nil {
		if closeErr := file.Close(); copyErr == nil {
			copyErr = closeErr
		}
		if copyErr != nil && ctx.Err() == nil && isDiskFull(copyErr) {
			os.Remove(request.ResponseFile)
		}
	}
	if request.BodyLimit > 0 && written > request.BodyLimit {
		written = request.BodyLimit
		result.Truncated = true
		if file != nil {
			_ = os.Truncate(request.ResponseFile, request.BodyLimit)
		}
	}
	result.BodySize = written
	result.EncodedBodySize = counter.count
	if result.Charset == "" {
		result.Charset = sniffCharset(request.ResponseFile, memory)
	}
	exchange.Timing.Download = milliseconds(time.Since(downloadStart))
	exchange.Timing.Total += exchange.Timing.Download
	var body []byte
	if memory != nil {
		body = []byte(memory.String())
		if result.Truncated && int64(len(body)) > request.BodyLimit {
			// One byte past the limit is read to tell a truncated body.
			body = body[:request.BodyLimit]
		}
	}
	if copyErr != nil && !result.Truncated {
		return result, body, copyErr
	}
	return result, body, nil
}

func headersSize(response *http.Response) int64 {
	size := int64(len(response.Proto) + len(response.Status) + 4)
	for name, values := range response.Header {
		for _, value := range values {
			size += int64(len(name) + len(value) + 4)
		}
	}
	return size + 2
}

func isDiskFull(err error) bool {
	return strings.Contains(err.Error(), "no space left")
}

type countingReader struct {
	reader io.Reader
	count  int64
}

func (counter *countingReader) Read(buffer []byte) (int, error) {
	read, err := counter.reader.Read(buffer)
	counter.count += int64(read)
	return read, err
}

type progressWriter struct {
	report   func(int64)
	total    int64
	reported time.Time
}

func (progress *progressWriter) Write(buffer []byte) (int, error) {
	progress.total += int64(len(buffer))
	if progress.report != nil && time.Since(progress.reported) >= progressInterval {
		progress.reported = time.Now()
		progress.report(progress.total)
	}
	return len(buffer), nil
}

func span(start time.Time, end time.Time) float64 {
	if start.IsZero() || end.IsZero() || end.Before(start) {
		return 0
	}
	return milliseconds(end.Sub(start))
}

func milliseconds(duration time.Duration) float64 {
	return float64(duration.Microseconds()) / 1000
}

func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:limit]
}
