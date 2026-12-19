package sending

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"rivet/src/domain"
	"rivet/src/shared/failures"
	"rivet/src/shared/interpolation"
	"rivet/src/shared/transport"
)

// Header sources, as the Headers tab names them.
const (
	sourceDefault    = "rivet"
	sourceCollection = "collection"
	sourceRequest    = "request"
	sourceAuth       = "auth"
	sourceBody       = "body"
)

// SourcedHeader is a header with where it comes from.
type SourcedHeader struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Source   string `json:"source"`
	Disabled bool   `json:"disabled"`
}

// acceptEncoding is what Rivet can decode.
const acceptEncoding = "gzip, deflate, br, zstd"

// defaultHeaders are the headers Rivet adds to every request.
func defaultHeaders(settings NetworkSettings, version string) []SourcedHeader {
	userAgent := settings.UserAgent
	if userAgent == "" {
		userAgent = "rivet/" + version
	}
	headers := []SourcedHeader{
		{Name: "User-Agent", Value: userAgent, Source: sourceDefault},
		{Name: "Accept", Value: "*/*", Source: sourceDefault},
		{Name: "Accept-Encoding", Value: acceptEncoding, Source: sourceDefault},
	}
	if settings.SendNoCache {
		headers = append(headers, SourcedHeader{Name: "Cache-Control", Value: "no-cache", Source: sourceDefault})
	}
	return headers
}

// inheritedHeaders are the collection's headers, then each folder's.
func inheritedHeaders(context RequestContext) []SourcedHeader {
	headers := []SourcedHeader{}
	for _, header := range context.Collection.Defaults.Headers {
		if !header.Disabled && header.Name != "" {
			headers = append(headers, SourcedHeader{Name: header.Name, Value: header.Value, Source: sourceCollection})
		}
	}
	for _, folder := range context.Folders {
		for _, header := range folder.Defaults.Headers {
			if !header.Disabled && header.Name != "" {
				headers = append(headers, SourcedHeader{Name: header.Name, Value: header.Value, Source: "folder " + folder.Name})
			}
		}
	}
	return headers
}

// assembleHeaders merges the default, inherited and own headers. A later
// header replaces an earlier one with the same name; an own row that is
// turned off removes it. Own rows with the same name are all sent.
func assembleHeaders(base []SourcedHeader, own []domain.KeyValue) []SourcedHeader {
	merged := []SourcedHeader{}
	indexOf := func(name string) int {
		for index, header := range merged {
			if strings.EqualFold(header.Name, name) {
				return index
			}
		}
		return -1
	}
	for _, header := range base {
		if index := indexOf(header.Name); index >= 0 {
			merged[index] = header
		} else {
			merged = append(merged, header)
		}
	}
	replaced := map[string]bool{}
	for _, row := range own {
		if strings.TrimSpace(row.Name) == "" {
			continue
		}
		key := strings.ToLower(row.Name)
		if row.Disabled {
			if index := indexOf(row.Name); index >= 0 && merged[index].Source != sourceRequest {
				merged = append(merged[:index], merged[index+1:]...)
			}
			continue
		}
		if !replaced[key] {
			replaced[key] = true
			if index := indexOf(row.Name); index >= 0 {
				merged = append(merged[:index], merged[index+1:]...)
			}
		}
		merged = append(merged, SourcedHeader{Name: row.Name, Value: row.Value, Source: sourceRequest})
	}
	return merged
}

func hasHeader(headers []SourcedHeader, name string) bool {
	for _, header := range headers {
		if strings.EqualFold(header.Name, name) {
			return true
		}
	}
	return false
}

// setHeader replaces or adds a header.
func setHeader(headers []SourcedHeader, header SourcedHeader) []SourcedHeader {
	for index := range headers {
		if strings.EqualFold(headers[index].Name, header.Name) {
			headers[index] = header
			return headers
		}
	}
	return append(headers, header)
}

func plainHeaders(headers []SourcedHeader) []domain.Header {
	result := make([]domain.Header, 0, len(headers))
	for _, header := range headers {
		result = append(result, domain.Header{Name: header.Name, Value: header.Value})
	}
	return result
}

var schemePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// pathParameterPattern finds ":name" segments of a path.
var pathParameterPattern = regexp.MustCompile(`/:([A-Za-z0-9_.\-]+)`)

// PathParameterNames lists the ":name" segments of a URL, for the Params
// table.
func PathParameterNames(address string) []string {
	path := address
	if index := strings.Index(path, "://"); index >= 0 {
		path = path[index+3:]
		if slash := strings.Index(path, "/"); slash >= 0 {
			path = path[slash:]
		} else {
			path = ""
		}
	}
	if cut := strings.IndexAny(path, "?#"); cut >= 0 {
		path = path[:cut]
	}
	names := []string{}
	for _, match := range pathParameterPattern.FindAllStringSubmatch(path, -1) {
		names = append(names, match[1])
	}
	return names
}

// buildURL adds a missing scheme, fills the path parameters and encodes the
// URL when asked.
func buildURL(raw string, parameters []domain.Parameter, encode bool) (string, error) {
	address := strings.TrimSpace(raw)
	if address == "" {
		return "", failures.New(failures.KindInvalidInput, "The URL is empty.")
	}
	if !schemePattern.MatchString(address) {
		address = "http://" + address
	}
	values := map[string]string{}
	for _, parameter := range parameters {
		if parameter.Kind == domain.ParameterPath {
			values[parameter.Name] = parameter.Value
		}
	}
	schemeEnd := strings.Index(address, "://") + 3
	rest := address[schemeEnd:]
	authorityEnd := strings.IndexAny(rest, "/?#")
	if authorityEnd < 0 {
		authorityEnd = len(rest)
	}
	authority := rest[:authorityEnd]
	remainder := rest[authorityEnd:]
	path, query, fragment := remainder, "", ""
	if index := strings.Index(path, "#"); index >= 0 {
		path, fragment = path[:index], path[index:]
	}
	if index := strings.Index(path, "?"); index >= 0 {
		path, query = path[:index], path[index:]
	}
	path = pathParameterPattern.ReplaceAllStringFunc(path, func(match string) string {
		name := match[2:]
		value, found := values[name]
		if !found || value == "" {
			return match
		}
		if encode {
			value = url.PathEscape(value)
		}
		return "/" + value
	})
	if encode {
		path = encodePart(path, pathAllowed)
		if query != "" {
			query = "?" + encodePart(query[1:], queryAllowed)
		}
		fragment = encodePart(fragment, queryAllowed+"#")
	}
	result := address[:schemeEnd] + authority + path + query + fragment
	if _, err := url.Parse(result); err != nil {
		return result, failures.New(failures.KindInvalidInput, "The URL "+result+" is not valid: "+strings.TrimPrefix(err.Error(), "parse "))
	}
	return result, nil
}

const (
	unreserved   = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"
	subDelimiter = "!$&'()*+,;="
	pathAllowed  = unreserved + subDelimiter + ":@/"
	queryAllowed = unreserved + subDelimiter + ":@/?"
)

// encodePart percent-encodes what is not allowed, leaving existing %XX
// sequences alone.
func encodePart(text string, allowed string) string {
	var builder strings.Builder
	for index := 0; index < len(text); index++ {
		character := text[index]
		if character == '%' && index+2 < len(text) && isHex(text[index+1]) && isHex(text[index+2]) {
			builder.WriteByte(character)
			continue
		}
		if strings.IndexByte(allowed, character) >= 0 {
			builder.WriteByte(character)
			continue
		}
		builder.WriteString(fmt.Sprintf("%%%02X", character))
	}
	return builder.String()
}

func isHex(character byte) bool {
	return (character >= '0' && character <= '9') || (character >= 'a' && character <= 'f') || (character >= 'A' && character <= 'F')
}

// builtBody is a request body ready for the transport.
type builtBody struct {
	source      transport.BodySource
	preview     string
	contentType string
	text        string
	files       []string
	form        []domain.FormPart
}

// contentTypes of the text body types.
var contentTypes = map[domain.BodyType]string{
	domain.BodyJSON:           "application/json",
	domain.BodyXML:            "application/xml",
	domain.BodyText:           "text/plain",
	domain.BodySPARQL:         "application/sparql-query",
	domain.BodyFormURLEncoded: "application/x-www-form-urlencoded",
	domain.BodyGraphQL:        "application/json",
}

// buildBody builds a filled body. File paths are resolved against the
// collection folder.
func buildBody(body domain.Body, requestType domain.RequestType, collectionPath string) (builtBody, error) {
	if requestType == domain.RequestGraphQL {
		return graphQLBody(body)
	}
	switch body.Type {
	case domain.BodyJSON, domain.BodyText, domain.BodyXML, domain.BodySPARQL:
		return builtBody{source: transport.TextBody(body.Text), preview: body.Text, text: body.Text, contentType: contentTypes[body.Type]}, nil
	case domain.BodyFormURLEncoded:
		pairs := []string{}
		parts := []domain.FormPart{}
		for _, field := range body.Form {
			if field.Disabled || field.Name == "" {
				continue
			}
			pairs = append(pairs, url.QueryEscape(field.Name)+"="+url.QueryEscape(field.Value))
			parts = append(parts, domain.FormPart{Name: field.Name, Value: field.Value})
		}
		encoded := strings.Join(pairs, "&")
		return builtBody{source: transport.TextBody(encoded), preview: encoded, text: encoded, contentType: contentTypes[body.Type], form: parts}, nil
	case domain.BodyMultipartForm:
		return multipartBody(body.Form, collectionPath)
	case domain.BodyBinaryFile:
		if body.File == nil || strings.TrimSpace(body.File.Path) == "" {
			return builtBody{}, failures.New(failures.KindFileNotFound, "No file is chosen for the body.")
		}
		path := resolveFile(body.File.Path, collectionPath)
		info, err := os.Stat(path)
		if err != nil {
			return builtBody{}, failures.New(failures.KindFileNotFound, "The file "+filepath.Base(path)+" used in the body does not exist.")
		}
		contentType := body.File.ContentType
		if contentType == "" {
			contentType = mime.TypeByExtension(filepath.Ext(path))
		}
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		size := info.Size()
		return builtBody{
			source: func() (io.ReadCloser, int64, error) {
				file, err := os.Open(path)
				return file, size, err
			},
			preview: fmt.Sprintf("<file %s, %d bytes>", filepath.Base(path), size), contentType: contentType, files: []string{path},
		}, nil
	}
	return builtBody{}, nil
}

// graphQLBody is {"query": ..., "variables": ...}.
func graphQLBody(body domain.Body) (builtBody, error) {
	variables := strings.TrimSpace(body.Variables)
	if variables == "" {
		variables = "{}"
	}
	payload := `{"query":` + strconv.Quote(body.Query) + `,"variables":` + variables + `}`
	if !jsonLooksValid(variables) {
		return builtBody{}, failures.New(failures.KindInvalidInput, "The GraphQL variables are not valid JSON.")
	}
	payload = compactJSON(payload)
	return builtBody{source: transport.TextBody(payload), preview: payload, text: payload, contentType: "application/json"}, nil
}

// resolveFile resolves a body file path: absolute, "~/...", or relative to
// the collection.
func resolveFile(path string, collectionPath string) string {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	if filepath.IsAbs(path) || collectionPath == "" {
		return path
	}
	return filepath.Join(collectionPath, filepath.FromSlash(path))
}

// multipartBody streams a multipart form. Its size is known in advance so
// it is not sent chunked: the parts are laid out once without the file
// contents, which are read from disk while sending.
func multipartBody(fields []domain.FormField, collectionPath string) (builtBody, error) {
	type segment struct {
		bytes []byte
		file  string
	}
	var layout bytes.Buffer
	writer := multipart.NewWriter(&layout)
	segments := []segment{}
	flush := func() {
		if layout.Len() > 0 {
			segments = append(segments, segment{bytes: append([]byte{}, layout.Bytes()...)})
			layout.Reset()
		}
	}
	size := int64(0)
	files := []string{}
	parts := []domain.FormPart{}
	previews := []string{}
	for _, field := range fields {
		if field.Disabled || field.Name == "" {
			continue
		}
		if field.Kind == domain.FieldFile {
			for _, filePath := range field.Files {
				path := resolveFile(filePath, collectionPath)
				info, err := os.Stat(path)
				if err != nil {
					return builtBody{}, failures.New(failures.KindFileNotFound, "The file "+filepath.Base(path)+" used in the body does not exist.")
				}
				contentType := field.ContentType
				if contentType == "" {
					contentType = mime.TypeByExtension(filepath.Ext(path))
				}
				if contentType == "" {
					contentType = "application/octet-stream"
				}
				header := textproto.MIMEHeader{}
				header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, escapeQuotes(field.Name), escapeQuotes(filepath.Base(path))))
				header.Set("Content-Type", contentType)
				if _, err := writer.CreatePart(header); err != nil {
					return builtBody{}, err
				}
				flush()
				segments = append(segments, segment{file: path})
				size += info.Size()
				files = append(files, path)
				parts = append(parts, domain.FormPart{Name: field.Name, File: path, ContentType: contentType})
				previews = append(previews, field.Name+"=@"+filepath.Base(path))
			}
			continue
		}
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"`, escapeQuotes(field.Name)))
		if field.ContentType != "" {
			header.Set("Content-Type", field.ContentType)
		}
		part, err := writer.CreatePart(header)
		if err != nil {
			return builtBody{}, err
		}
		if _, err := part.Write([]byte(field.Value)); err != nil {
			return builtBody{}, err
		}
		parts = append(parts, domain.FormPart{Name: field.Name, Value: field.Value, ContentType: field.ContentType})
		previews = append(previews, field.Name+"="+field.Value)
	}
	if err := writer.Close(); err != nil {
		return builtBody{}, err
	}
	flush()
	for _, item := range segments {
		size += int64(len(item.bytes))
	}
	source := func() (io.ReadCloser, int64, error) {
		readers := []io.Reader{}
		closers := []io.Closer{}
		for _, item := range segments {
			if item.file == "" {
				readers = append(readers, bytes.NewReader(item.bytes))
				continue
			}
			file, err := os.Open(item.file)
			if err != nil {
				for _, closer := range closers {
					closer.Close()
				}
				return nil, 0, err
			}
			readers = append(readers, file)
			closers = append(closers, file)
		}
		return &multiCloser{Reader: io.MultiReader(readers...), closers: closers}, size, nil
	}
	return builtBody{source: source, preview: strings.Join(previews, "\n"), contentType: writer.FormDataContentType(), files: files, form: parts}, nil
}

type multiCloser struct {
	io.Reader
	closers []io.Closer
}

func (closer *multiCloser) Close() error {
	for _, item := range closer.closers {
		item.Close()
	}
	return nil
}

func escapeQuotes(text string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(text)
}

// fillRequest fills every variable of a request and reports the ones with
// no value.
func fillRequest(request domain.Request, context *interpolation.Context) (domain.Request, []string, []string) {
	unresolved := []string{}
	secrets := []string{}
	seen := map[string]bool{}
	fill := func(text string) string {
		result := context.Fill(text)
		for _, name := range result.Unresolved {
			if !seen[name] {
				seen[name] = true
				unresolved = append(unresolved, name)
			}
		}
		secrets = append(secrets, result.Secrets...)
		return result.Text
	}
	filled := request
	filled.URL = fill(request.URL)
	filled.Parameters = make([]domain.Parameter, len(request.Parameters))
	for index, parameter := range request.Parameters {
		parameter.Name, parameter.Value = fill(parameter.Name), fill(parameter.Value)
		filled.Parameters[index] = parameter
	}
	filled.Headers = fillKeyValues(request.Headers, fill)
	filled.Body = request.Body
	filled.Body.Text = fill(request.Body.Text)
	filled.Body.Query = fill(request.Body.Query)
	filled.Body.Variables = fill(request.Body.Variables)
	filled.Body.Form = make([]domain.FormField, len(request.Body.Form))
	for index, field := range request.Body.Form {
		field.Name, field.Value = fill(field.Name), fill(field.Value)
		files := make([]string, len(field.Files))
		for position, file := range field.Files {
			files[position] = fill(file)
		}
		field.Files = files
		filled.Body.Form[index] = field
	}
	if request.Body.File != nil {
		file := *request.Body.File
		file.Path = fill(file.Path)
		filled.Body.File = &file
	}
	return filled, unresolved, secrets
}

func fillKeyValues(rows []domain.KeyValue, fill func(string) string) []domain.KeyValue {
	filled := make([]domain.KeyValue, len(rows))
	for index, row := range rows {
		row.Name, row.Value = fill(row.Name), fill(row.Value)
		filled[index] = row
	}
	return filled
}
