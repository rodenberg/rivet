package transport

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"os"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"

	"rivet/src/domain"
	"rivet/src/shared/failures"
)

// decodedReader undoes the content encodings, last applied first.
func decodedReader(contentEncoding string, raw io.Reader) (io.Reader, error) {
	encodings := strings.Split(contentEncoding, ",")
	reader := raw
	for index := len(encodings) - 1; index >= 0; index-- {
		encoding := strings.ToLower(strings.TrimSpace(encodings[index]))
		var err error
		switch encoding {
		case "", "identity":
			continue
		case "gzip", "x-gzip":
			reader, err = lazyGzip(reader)
		case "deflate":
			reader, err = deflateReader(reader)
		case "br":
			reader = brotli.NewReader(reader)
		case "zstd":
			decoder, zstdErr := zstd.NewReader(reader)
			if zstdErr != nil {
				return nil, fmt.Errorf("decoding zstd: %w", zstdErr)
			}
			reader = decoder.IOReadCloser()
		default:
			// An unknown encoding is shown as received.
			continue
		}
		if err != nil {
			return nil, err
		}
	}
	return reader, nil
}

// lazyGzip tolerates an empty body announced as gzip.
func lazyGzip(reader io.Reader) (io.Reader, error) {
	buffered := bufio.NewReader(reader)
	if _, err := buffered.Peek(1); err == io.EOF {
		return buffered, nil
	}
	decoder, err := gzip.NewReader(buffered)
	if err != nil {
		return nil, fmt.Errorf("decoding gzip: %w", err)
	}
	return decoder, nil
}

// deflateReader reads zlib-wrapped deflate, or raw deflate as some servers
// send.
func deflateReader(reader io.Reader) (io.Reader, error) {
	buffered := bufio.NewReader(reader)
	header, err := buffered.Peek(2)
	if err == io.EOF || len(header) == 0 {
		return buffered, nil
	}
	const zlibMethod = 0x08
	if len(header) == 2 && header[0]&0x0f == zlibMethod && (uint16(header[0])<<8|uint16(header[1]))%31 == 0 {
		decoder, err := zlib.NewReader(buffered)
		if err != nil {
			return nil, fmt.Errorf("decoding deflate: %w", err)
		}
		return decoder, nil
	}
	return flate.NewReader(buffered), nil
}

// sniffLength is how much of a body is read to guess its character set.
const sniffLength = 4096

func sniffCharset(filePath string, memory *strings.Builder) string {
	var sample []byte
	if memory != nil {
		sample = []byte(memory.String())
	} else if filePath != "" {
		file, err := os.Open(filePath)
		if err != nil {
			return ""
		}
		defer file.Close()
		sample = make([]byte, sniffLength)
		read, _ := io.ReadFull(file, sample)
		sample = sample[:read]
	}
	if len(sample) > sniffLength {
		sample = sample[:sniffLength]
	}
	// Cut a rune split by the sample's end.
	for len(sample) > 0 && !utf8.Valid(sample) && len(sample) > sniffLength-utf8.UTFMax {
		sample = sample[:len(sample)-1]
	}
	if utf8.Valid(sample) {
		return "utf-8"
	}
	return ""
}

// sortHeaderNames sorts header names case-insensitively, as Go writes them.
func sortHeaderNames(names []string) {
	sort.Slice(names, func(left, right int) bool {
		leftName := textproto.CanonicalMIMEHeaderKey(names[left])
		rightName := textproto.CanonicalMIMEHeaderKey(names[right])
		if leftName == "User-Agent" {
			return rightName != "User-Agent"
		}
		if rightName == "User-Agent" {
			return false
		}
		return leftName < rightName
	})
}

// streamParser splits a server-sent event stream into events.
type streamParser struct {
	emit    func(domain.StreamEvent)
	pending bytes.Buffer
	event   domain.StreamEvent
	data    []string
}

func newStreamParser(emit func(domain.StreamEvent)) *streamParser {
	return &streamParser{emit: emit}
}

func (parser *streamParser) Write(buffer []byte) (int, error) {
	parser.pending.Write(buffer)
	for {
		line, err := parser.pending.ReadString('\n')
		if err != nil {
			// Keep the partial line for the next write.
			parser.pending.Reset()
			parser.pending.WriteString(line)
			return len(buffer), nil
		}
		parser.line(strings.TrimRight(line, "\r\n"))
	}
}

func (parser *streamParser) line(line string) {
	if line == "" {
		parser.dispatch()
		return
	}
	if strings.HasPrefix(line, ":") {
		return
	}
	field, value, _ := strings.Cut(line, ":")
	value = strings.TrimPrefix(value, " ")
	switch field {
	case "event":
		parser.event.Event = value
	case "id":
		parser.event.ID = value
	case "data":
		parser.data = append(parser.data, value)
	}
}

func (parser *streamParser) dispatch() {
	if len(parser.data) == 0 && parser.event.Event == "" {
		return
	}
	event := parser.event
	if event.Event == "" {
		event.Event = "message"
	}
	event.Data = strings.Join(parser.data, "\n")
	event.ReceivedAt = time.Now()
	parser.emit(event)
	parser.event = domain.StreamEvent{}
	parser.data = nil
}

// flush emits an event left without its blank line at the end.
func (parser *streamParser) flush() {
	if parser.pending.Len() > 0 {
		parser.line(strings.TrimRight(parser.pending.String(), "\r\n"))
		parser.pending.Reset()
	}
	parser.dispatch()
}

// Classify turns a transport error into a failure the user can act on.
func Classify(err error, timeout time.Duration, proxyLabel string) *failures.Failure {
	var failure *failures.Failure
	if errors.As(err, &failure) {
		return failure
	}
	var untrusted *UntrustedError
	if errors.As(err, &untrusted) {
		return failures.Wrap(failures.KindTLSUntrusted, "The server's certificate is not trusted.", err)
	}
	if errors.Is(err, context.Canceled) {
		return failures.Wrap(failures.KindCancelled, "Cancelled.", err)
	}
	if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
		message := "No response in time."
		if timeout > 0 {
			message = fmt.Sprintf("No response after %s.", describeDuration(timeout))
		}
		return failures.Wrap(failures.KindTimeout, message, err)
	}
	text := err.Error()
	if strings.Contains(text, "proxyconnect") {
		return failures.Wrap(failures.KindProxyFailed, "The proxy "+proxyLabel+" refused the connection: "+lastPart(text), err)
	}
	var dnsError *net.DNSError
	if errors.As(err, &dnsError) {
		return failures.Wrap(failures.KindDNSFailed, "Could not resolve "+dnsError.Name+".", err)
	}
	var operationError *net.OpError
	if errors.Is(err, syscall.ECONNREFUSED) {
		address := ""
		if errors.As(err, &operationError) && operationError.Addr != nil {
			address = operationError.Addr.String()
		}
		return failures.Wrap(failures.KindConnectionRefused, strings.TrimSpace("Nothing is listening on "+address)+".", err)
	}
	if errors.Is(err, syscall.ECONNRESET) || strings.Contains(text, "connection reset") || errors.Is(err, io.ErrUnexpectedEOF) || strings.Contains(text, "EOF") {
		return failures.Wrap(failures.KindConnectionReset, "The server closed the connection.", err)
	}
	var alert tls.AlertError
	var recordError tls.RecordHeaderError
	if errors.As(err, &alert) || errors.As(err, &recordError) || strings.Contains(text, "tls:") {
		message := "The TLS handshake failed: " + lastPart(text)
		if strings.Contains(text, "certificate required") || strings.Contains(text, "bad certificate") {
			message = "The TLS handshake failed: the server wants a client certificate."
		}
		return failures.Wrap(failures.KindTLSHandshake, message, err)
	}
	if strings.Contains(text, "no space left") {
		return failures.Wrap(failures.KindNoSpace, "The disk is full.", err)
	}
	return failures.Wrap(failures.KindNetwork, lastPart(text), err)
}

func isTimeout(err error) bool {
	var networkError net.Error
	return errors.As(err, &networkError) && networkError.Timeout()
}

func lastPart(text string) string {
	if index := strings.LastIndex(text, ": "); index >= 0 && index+2 < len(text) {
		return text[index+2:]
	}
	return text
}

func describeDuration(duration time.Duration) string {
	if duration%time.Second == 0 {
		return fmt.Sprintf("%d s", int(duration.Seconds()))
	}
	return duration.String()
}

// UntrustedCertificates returns the chain of an untrusted certificate
// error, for the prompt.
func UntrustedCertificates(err error) (*UntrustedError, bool) {
	var untrusted *UntrustedError
	if errors.As(err, &untrusted) {
		return untrusted, true
	}
	return nil, false
}
