package opencollection

import (
	"strings"

	"go.yaml.in/yaml/v3"

	"rivet/src/domain"
)

// ReadRequest maps a request file onto the model. relativePath is the
// file's path inside its collection.
func ReadRequest(parsed *Document, relativePath string) domain.Request {
	root := parsed.mapping()
	info := get(root, "info")
	requestType := domain.RequestType(textAt(info, "type"))
	if requestType == "" {
		requestType = domain.RequestHTTP
	}
	block := get(root, string(requestType))
	if block == nil && requestType == domain.RequestHTTP {
		block = get(root, "request")
	}
	request := domain.Request{
		RelativePath: relativePath,
		Name:         textAt(info, "name"),
		Type:         requestType,
		Sequence:     intAt(info, "seq", 0),
		Tags:         stringsAt(info, "tags"),
		Method:       strings.ToUpper(textAt(block, "method")),
		URL:          textAt(block, "url"),
		Parameters:   readParameters(block),
		Headers:      readKeyValues(block, "headers"),
		Body:         readBody(get(block, "body"), requestType),
		Auth:         readAuth(get(block, "auth")),
		Docs:         textAt(root, "docs"),
	}
	if request.Name == "" {
		request.Name = nameFromPath(relativePath)
	}
	if request.Method == "" {
		request.Method = "GET"
		if requestType == domain.RequestGraphQL {
			request.Method = "POST"
		}
	}
	request.Variables, request.Scripts, request.Assertions = readRuntime(get(root, "runtime"))
	request.Settings = readSettings(get(root, "settings"))
	return request
}

// nameFromPath is the file name without its folder and extension.
func nameFromPath(relativePath string) string {
	name := relativePath
	if index := strings.LastIndex(name, "/"); index >= 0 {
		name = name[index+1:]
	}
	return strings.TrimSuffix(strings.TrimSuffix(name, ".yml"), ".yaml")
}

func readBody(node *yaml.Node, requestType domain.RequestType) domain.Body {
	if requestType == domain.RequestGraphQL {
		return domain.Body{Type: domain.BodyGraphQL, Query: textAt(node, "query"), Variables: textAt(node, "variables")}
	}
	if node == nil {
		return domain.Body{Type: domain.BodyNone}
	}
	bodyType := domain.BodyType(textAt(node, "type"))
	body := domain.Body{Type: bodyType}
	data := get(node, "data")
	switch bodyType {
	case domain.BodyJSON, domain.BodyText, domain.BodyXML, domain.BodySPARQL:
		body.Text = text(data)
	case domain.BodyFormURLEncoded, domain.BodyMultipartForm:
		body.Form = readForm(data)
	case domain.BodyBinaryFile:
		body.File = readBodyFile(data)
	case domain.BodyGraphQL:
		body.Query = textAt(node, "query")
		body.Variables = textAt(node, "variables")
	default:
		body.Type = domain.BodyNone
	}
	return body
}

func readForm(data *yaml.Node) []domain.FormField {
	fields := []domain.FormField{}
	if data == nil || data.Kind != yaml.SequenceNode {
		return fields
	}
	for _, item := range data.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		field := domain.FormField{KeyValue: readKeyValue(item), Kind: domain.FieldText, ContentType: textAt(item, "contentType")}
		if textAt(item, "type") == string(domain.FieldFile) {
			field.Kind = domain.FieldFile
			value := get(item, "value")
			if value != nil && value.Kind == yaml.SequenceNode {
				field.Files = stringsAt(item, "value")
			} else if field.Value != "" {
				field.Files = []string{field.Value}
			}
			field.Value = ""
		}
		fields = append(fields, field)
	}
	return fields
}

func readBodyFile(data *yaml.Node) *domain.BodyFile {
	if data == nil {
		return nil
	}
	if data.Kind == yaml.MappingNode {
		return &domain.BodyFile{Path: textAt(data, "filePath"), ContentType: textAt(data, "contentType")}
	}
	if data.Kind == yaml.SequenceNode {
		var chosen *yaml.Node
		for _, item := range data.Content {
			if chosen == nil || boolAt(item, "selected", false) {
				chosen = item
			}
		}
		if chosen != nil {
			return &domain.BodyFile{Path: textAt(chosen, "filePath"), ContentType: textAt(chosen, "contentType")}
		}
	}
	return nil
}

func readSettings(node *yaml.Node) domain.RequestSettings {
	settings := domain.RequestSettings{
		EncodeURL:            optionalBoolAt(node, "encodeUrl"),
		FollowRedirects:      optionalBoolAt(node, "followRedirects"),
		MaximumRedirects:     optionalIntAt(node, "maxRedirects"),
		TimeoutMilliseconds:  optionalIntAt(node, "timeout"),
		ForwardAuthorization: optionalBoolAt(node, "forwardAuthorization"),
	}
	// A timeout of 0 in the file means inherit, as in Bruno's samples.
	if settings.TimeoutMilliseconds != nil && *settings.TimeoutMilliseconds == 0 {
		settings.TimeoutMilliseconds = nil
	}
	return settings
}

// EncodeRequest writes a request into a document, updating only the keys
// Rivet knows, and returns the file content. The document is left as it
// was; a fresh document is used when original is nil.
func EncodeRequest(request domain.Request, original *Document) ([]byte, error) {
	parsed := NewDocument()
	if original != nil {
		parsed = original.clone()
	}
	root := parsed.mapping()
	info := child(root, "info")
	set(info, "name", stringNode(request.Name))
	requestType := request.Type
	if requestType == "" {
		requestType = domain.RequestHTTP
	}
	set(info, "type", stringNode(string(requestType)))
	set(info, "seq", integerNode(request.Sequence))
	setStrings(info, "tags", request.Tags)

	block := child(root, string(requestType))
	if requestType == domain.RequestHTTP {
		remove(root, "request")
	}
	method := strings.ToUpper(strings.TrimSpace(request.Method))
	if method == "" {
		method = "GET"
	}
	if requestType == domain.RequestGraphQL && method == "POST" {
		remove(block, "method")
	} else {
		set(block, "method", stringNode(method))
	}
	set(block, "url", stringNode(request.URL))
	writeParameters(block, request.Parameters)
	writeKeyValues(block, "headers", request.Headers)
	writeBody(block, request.Body, requestType)
	writeAuth(block, "auth", request.Auth)

	writeRuntime(root, request.Variables, request.Scripts, request.Assertions)
	writeSettings(root, request.Settings)
	setText(root, "docs", request.Docs)
	return parsed.bytes()
}

func writeBody(block *yaml.Node, body domain.Body, requestType domain.RequestType) {
	if requestType == domain.RequestGraphQL {
		node := child(block, "body")
		remove(node, "type")
		set(node, "query", stringNode(body.Query))
		setText(node, "variables", body.Variables)
		return
	}
	if body.Type == "" || body.Type == domain.BodyNone {
		remove(block, "body")
		return
	}
	node := get(block, "body")
	if node == nil || node.Kind != yaml.MappingNode || textAt(node, "type") != string(body.Type) {
		node = newMapping()
	}
	set(node, "type", stringNode(string(body.Type)))
	switch body.Type {
	case domain.BodyJSON, domain.BodyText, domain.BodyXML, domain.BodySPARQL:
		set(node, "data", stringNode(body.Text))
	case domain.BodyFormURLEncoded, domain.BodyMultipartForm:
		writeForm(node, body)
	case domain.BodyBinaryFile:
		file := body.File
		if file == nil {
			file = &domain.BodyFile{}
		}
		data := newSequence()
		entry := newMapping()
		set(entry, "filePath", stringNode(file.Path))
		setText(entry, "contentType", file.ContentType)
		set(entry, "selected", booleanNode(true))
		data.Content = append(data.Content, entry)
		set(node, "data", data)
	}
	set(block, "body", node)
}

func writeForm(node *yaml.Node, body domain.Body) {
	fields := body.Form
	multipart := body.Type == domain.BodyMultipartForm
	if len(fields) == 0 {
		set(node, "data", newSequence())
		return
	}
	setItems(node, "data", len(fields), func(index int) string { return fields[index].Name }, nameOf, func(index int, item *yaml.Node) {
		field := fields[index]
		set(item, "name", stringNode(field.Name))
		if multipart {
			kind := field.Kind
			if kind == "" {
				kind = domain.FieldText
			}
			set(item, "type", stringNode(string(kind)))
		} else {
			remove(item, "type")
		}
		if multipart && field.Kind == domain.FieldFile {
			if len(field.Files) == 1 {
				set(item, "value", stringNode(field.Files[0]))
			} else {
				setStrings(item, "value", field.Files)
				if len(field.Files) == 0 {
					set(item, "value", stringNode(""))
				}
			}
		} else {
			set(item, "value", stringNode(field.Value))
		}
		setText(item, "contentType", field.ContentType)
		setText(item, "description", field.Description)
		remove(item, "enabled")
		setBool(item, "disabled", field.Disabled, false)
	})
}

func writeSettings(root *yaml.Node, settings domain.RequestSettings) {
	node := child(root, "settings")
	setOptionalBool(node, "encodeUrl", settings.EncodeURL)
	setOptionalBool(node, "followRedirects", settings.FollowRedirects)
	setOptionalInt(node, "maxRedirects", settings.MaximumRedirects)
	if settings.TimeoutMilliseconds == nil {
		// Keep "timeout: 0", which also means inherit, when the file had it.
		if intAt(node, "timeout", -1) != 0 {
			remove(node, "timeout")
		}
	} else {
		set(node, "timeout", integerNode(*settings.TimeoutMilliseconds))
	}
	setOptionalBool(node, "forwardAuthorization", settings.ForwardAuthorization)
	pruneEmpty(root, "settings")
}

func setOptionalBool(node *yaml.Node, key string, value *bool) {
	if value == nil {
		remove(node, key)
		return
	}
	set(node, key, booleanNode(*value))
}

func setOptionalInt(node *yaml.Node, key string, value *int) {
	if value == nil {
		remove(node, key)
		return
	}
	set(node, key, integerNode(*value))
}

// Header is what the index keeps of a file: enough to draw the tree.
type Header struct {
	Name     string
	Type     domain.RequestType
	Method   string
	Sequence int
	Tags     []string
}

// ReadHeader reads the info block and the method of a request file.
func ReadHeader(parsed *Document, relativePath string) Header {
	request := ReadRequest(parsed, relativePath)
	return Header{Name: request.Name, Type: request.Type, Method: request.Method, Sequence: request.Sequence, Tags: request.Tags}
}
