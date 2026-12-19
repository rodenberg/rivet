package sending

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/antchfx/xmlquery"
	"github.com/theory/jsonpath"
	"golang.org/x/text/encoding/htmlindex"

	"rivet/src/domain"
	"rivet/src/shared/failures"
)

// rememberBody notes where a send's body is, for the viewer.
func (service *Service) rememberBody(sendIdentifier string, response *domain.Response) {
	if response == nil || response.BodyFile == "" {
		return
	}
	service.mutex.Lock()
	defer service.mutex.Unlock()
	service.bodies[sendIdentifier] = bodyRecord{file: response.BodyFile, contentType: response.ContentType, charset: response.Charset, size: response.BodySize}
}

// body finds the body of a send: a recent one, or one in the history.
func (service *Service) body(sendIdentifier string) (bodyRecord, error) {
	service.mutex.Lock()
	record, found := service.bodies[sendIdentifier]
	service.mutex.Unlock()
	if !found && service.dependencies.History != nil {
		if file := service.dependencies.History.StoredBodyFile(sendIdentifier); file != "" {
			if info, err := os.Stat(file); err == nil {
				record = bodyRecord{file: file, size: info.Size()}
				found = true
			}
		}
	}
	if !found {
		return record, failures.New(failures.KindNotFound, "The body of this response is not kept.")
	}
	if _, err := os.Stat(record.file); err != nil {
		return record, failures.New(failures.KindNotFound, "The body of this response is not kept.")
	}
	return record, nil
}

// bodyText reads up to limit bytes of a body as text.
func (service *Service) bodyText(sendIdentifier string, limit int64) (string, error) {
	record, err := service.body(sendIdentifier)
	if err != nil {
		return "", err
	}
	data, _, err := readPart(record.file, 0, limit)
	if err != nil {
		return "", err
	}
	return decodeText(data, record.charset), nil
}

func readPart(file string, offset int64, limit int64) ([]byte, int64, error) {
	handle, err := os.Open(file)
	if err != nil {
		return nil, 0, err
	}
	defer handle.Close()
	info, err := handle.Stat()
	if err != nil {
		return nil, 0, err
	}
	if offset > 0 {
		if _, err := handle.Seek(offset, io.SeekStart); err != nil {
			return nil, 0, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(handle, limit))
	return data, info.Size(), err
}

// decodeText turns bytes in a character set into UTF-8. Invalid bytes
// become replacement characters.
func decodeText(data []byte, charset string) string {
	charset = strings.ToLower(strings.TrimSpace(charset))
	if charset != "" && charset != "utf-8" && charset != "utf8" && charset != "us-ascii" {
		if encoding, err := htmlindex.Get(charset); err == nil {
			if decoded, err := encoding.NewDecoder().Bytes(data); err == nil {
				return string(decoded)
			}
		}
	}
	if utf8.Valid(data) {
		return string(data)
	}
	return strings.ToValidUTF8(string(data), "\uFFFD")
}

// Body views.
const (
	ViewText   = "text"
	ViewPretty = "pretty"
	ViewHex    = "hex"
	ViewBase64 = "base64"
)

// hexLineWidth is the bytes shown on one hex line.
const hexLineWidth = 16

// BodyPage is a part of a body for the viewer.
type BodyPage struct {
	Text      string `json:"text"`
	Offset    int64  `json:"offset"`
	Length    int64  `json:"length"`
	TotalSize int64  `json:"totalSize"`
	Truncated bool   `json:"truncated"`
	Binary    bool   `json:"binary"`
	Invalid   bool   `json:"invalid"`
}

// ResponseBody returns a page of a body in a view: text, pretty (JSON or
// XML formatted), hex or base64. Bodies past the limit are cut, with
// Truncated set.
func (service *Service) ResponseBody(sendIdentifier string, view string, offset int64, limit int64) (BodyPage, error) {
	record, err := service.body(sendIdentifier)
	if err != nil {
		return BodyPage{}, err
	}
	data, total, err := readPart(record.file, offset, limit)
	if err != nil {
		return BodyPage{}, err
	}
	page := BodyPage{Offset: offset, Length: int64(len(data)), TotalSize: total, Truncated: offset+int64(len(data)) < total}
	sample := data
	if len(sample) > 1024 {
		sample = sample[:1024]
	}
	page.Binary = isBinary(sample)
	switch view {
	case ViewHex:
		page.Text = hexDump(data, offset)
	case ViewBase64:
		page.Text = base64.StdEncoding.EncodeToString(data)
	case ViewPretty:
		text := decodeText(data, record.charset)
		page.Invalid = !utf8.Valid(data) && record.charset == ""
		if pretty, ok := prettyPrint(text, record.contentType); ok && !page.Truncated {
			page.Text = pretty
		} else {
			page.Text = text
		}
	default:
		page.Text = decodeText(data, record.charset)
		page.Invalid = !utf8.Valid(data) && (record.charset == "" || record.charset == "utf-8")
	}
	return page, nil
}

func isBinary(sample []byte) bool {
	if len(sample) == 0 {
		return false
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	contentType := http.DetectContentType(sample)
	return !strings.HasPrefix(contentType, "text/") && !strings.Contains(contentType, "json") && !strings.Contains(contentType, "xml") && !utf8.Valid(sample)
}

func hexDump(data []byte, offset int64) string {
	var builder strings.Builder
	for start := 0; start < len(data); start += hexLineWidth {
		end := min(start+hexLineWidth, len(data))
		line := data[start:end]
		builder.WriteString(fmt.Sprintf("%08x  ", offset+int64(start)))
		encoded := hex.EncodeToString(line)
		for index := 0; index < hexLineWidth; index++ {
			if index < len(line) {
				builder.WriteString(encoded[index*2 : index*2+2])
			} else {
				builder.WriteString("  ")
			}
			builder.WriteString(" ")
			if index == hexLineWidth/2-1 {
				builder.WriteString(" ")
			}
		}
		builder.WriteString(" |")
		for _, character := range line {
			if character >= 32 && character < 127 {
				builder.WriteByte(character)
			} else {
				builder.WriteByte('.')
			}
		}
		builder.WriteString("|\n")
	}
	return builder.String()
}

// prettyPrint formats JSON or XML for display only.
func prettyPrint(text string, contentType string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if strings.Contains(contentType, "json") || strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var buffer bytes.Buffer
		if err := json.Indent(&buffer, []byte(trimmed), "", "  "); err == nil {
			return buffer.String(), true
		}
	}
	if strings.Contains(contentType, "xml") || strings.HasPrefix(trimmed, "<?xml") || (strings.HasPrefix(trimmed, "<") && !strings.Contains(contentType, "html")) {
		if formatted, err := indentXML(trimmed); err == nil {
			return formatted, true
		}
	}
	return text, false
}

// indentXML re-indents XML token by token, keeping the content.
func indentXML(text string) (string, error) {
	decoder := xml.NewDecoder(strings.NewReader(text))
	decoder.Strict = false
	var buffer bytes.Buffer
	encoder := xml.NewEncoder(&buffer)
	encoder.Indent("", "  ")
	for {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		if characters, ok := token.(xml.CharData); ok && strings.TrimSpace(string(characters)) == "" {
			continue
		}
		if err := encoder.EncodeToken(xml.CopyToken(token)); err != nil {
			return "", err
		}
	}
	if err := encoder.Flush(); err != nil {
		return "", err
	}
	return buffer.String(), nil
}

// FilterResult is the result of a JSONPath or XPath filter.
type FilterResult struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
	Error string `json:"error"`
}

// filterLimit is the largest body a filter reads.
const filterLimit = 512 * 1024 * 1024

// FilterBody evaluates a JSONPath (RFC 9535) or XPath 1.0 expression
// against the whole body.
func (service *Service) FilterBody(sendIdentifier string, language string, expression string) (FilterResult, error) {
	record, err := service.body(sendIdentifier)
	if err != nil {
		return FilterResult{}, err
	}
	data, _, err := readPart(record.file, 0, filterLimit)
	if err != nil {
		return FilterResult{}, err
	}
	if language == "xpath" {
		return filterXML(data, expression), nil
	}
	return filterJSON(data, expression), nil
}

func filterJSON(data []byte, expression string) FilterResult {
	path, err := jsonpath.Parse(strings.TrimSpace(expression))
	if err != nil {
		return FilterResult{Error: strings.TrimPrefix(err.Error(), "jsonpath: ")}
	}
	var document any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&document); err != nil {
		return FilterResult{Error: "The body is not valid JSON: " + err.Error()}
	}
	nodes := path.Select(document)
	encoded, err := json.MarshalIndent(nodes, "", "  ")
	if err != nil {
		return FilterResult{Error: err.Error()}
	}
	return FilterResult{Text: string(encoded), Count: len(nodes)}
}

func filterXML(data []byte, expression string) FilterResult {
	document, err := xmlquery.Parse(bytes.NewReader(data))
	if err != nil {
		return FilterResult{Error: "The body is not valid XML: " + err.Error()}
	}
	nodes, err := xmlquery.QueryAll(document, strings.TrimSpace(expression))
	if err != nil {
		return FilterResult{Error: err.Error()}
	}
	parts := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node.Type == xmlquery.AttributeNode || node.Type == xmlquery.TextNode {
			parts = append(parts, node.InnerText())
			continue
		}
		parts = append(parts, node.OutputXML(true))
	}
	return FilterResult{Text: strings.Join(parts, "\n"), Count: len(nodes)}
}

// SaveBody saves the full body to a file the user chooses. It returns the
// path, or "" when the user cancelled.
func (service *Service) SaveBody(sendIdentifier string, suggestedName string) (string, error) {
	record, err := service.body(sendIdentifier)
	if err != nil {
		return "", err
	}
	if service.dependencies.ChooseSave == nil {
		return "", failures.New(failures.KindNotSupported, "Saving is not available.")
	}
	target, err := service.dependencies.ChooseSave("Save the response body", suggestedName)
	if err != nil || target == "" {
		return "", err
	}
	source, err := os.Open(record.file)
	if err != nil {
		return "", err
	}
	defer source.Close()
	output, err := os.Create(target)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(output, source); err != nil {
		output.Close()
		return "", err
	}
	return target, output.Close()
}

// mediaPrefix is the local route for previews of images, PDF, audio and
// video, so large bodies never pass through the bindings.
const mediaPrefix = "/rivet-response/"

// MediaMiddleware serves response bodies to the window by send identifier.
//
//wails:ignore
func (service *Service) MediaMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.HasPrefix(request.URL.Path, mediaPrefix) {
			next.ServeHTTP(writer, request)
			return
		}
		identifier := strings.TrimPrefix(request.URL.Path, mediaPrefix)
		if strings.ContainsAny(identifier, `/\`) {
			http.NotFound(writer, request)
			return
		}
		record, err := service.body(identifier)
		if err != nil {
			http.NotFound(writer, request)
			return
		}
		if record.contentType != "" {
			writer.Header().Set("Content-Type", record.contentType)
		}
		writer.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self' data:; media-src 'self'; style-src 'unsafe-inline'")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(writer, request, filepath.Clean(record.file))
	})
}

// jsonLooksValid tells whether text parses as JSON.
func jsonLooksValid(text string) bool {
	return json.Valid([]byte(text))
}

// compactJSON removes the whitespace of JSON text, or returns it as is.
func compactJSON(text string) string {
	var buffer bytes.Buffer
	if err := json.Compact(&buffer, []byte(text)); err != nil {
		return text
	}
	return buffer.String()
}
