package importing

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"rivet/src/domain"
	"rivet/src/shared/interpolation"
)

// httpMethods are the operations of an OpenAPI path item, in display order.
var httpMethods = []string{"get", "post", "put", "patch", "delete", "head", "options", "trace"}

// exampleDepth bounds the example generator on recursive schemas.
const exampleDepth = 8

// openAPI is a parsed OpenAPI 3 or Swagger 2 document.
type openAPI struct {
	document map[string]any
	version3 bool
}

func isOpenAPI(document map[string]any) bool {
	_, three := document["openapi"]
	_, two := document["swagger"]
	_, paths := document["paths"]
	return (three || two) && paths
}

func object(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

func list(value any) []any {
	result, _ := value.([]any)
	return result
}

func text(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	default:
		return interpolation.Stringify(typed)
	}
}

// resolve follows a local "$ref" ("#/components/schemas/Order").
func (api *openAPI) resolve(value any) map[string]any {
	node := object(value)
	for depth := 0; depth < exampleDepth && node != nil; depth++ {
		reference, ok := node["$ref"].(string)
		if !ok {
			return node
		}
		if !strings.HasPrefix(reference, "#/") {
			return map[string]any{}
		}
		var current any = api.document
		for _, part := range strings.Split(strings.TrimPrefix(reference, "#/"), "/") {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			current = object(current)[part]
		}
		node = object(current)
	}
	return node
}

// ParseOpenAPI reads an OpenAPI 3.0 or 3.1, or Swagger 2.0, document.
func ParseOpenAPI(document map[string]any) (Imported, error) {
	api := &openAPI{document: document}
	_, api.version3 = document["openapi"]
	info := object(document["info"])
	imported := Imported{Format: "OpenAPI 3", Name: defaultText(text(info["title"]), "Imported API"), Unsupported: map[string]int{}, Notes: []string{}}
	if !api.version3 {
		imported.Format = "Swagger 2.0"
	}
	imported.Collection.Docs = text(info["description"])
	imported.Collection.Auth = api.globalAuth()
	imported.Environments = api.environments()
	if len(imported.Environments) == 0 {
		imported.Notes = append(imported.Notes, "The document names no server: set baseUrl in an environment.")
		imported.Collection.Variables.BeforeRequest = []domain.Variable{{Name: "baseUrl", Value: "", Type: domain.ValueString}}
	}

	folders := map[string]*ImportedItem{}
	folderOrder := []string{}
	root := []ImportedItem{}
	paths := object(document["paths"])
	pathNames := make([]string, 0, len(paths))
	for path := range paths {
		pathNames = append(pathNames, path)
	}
	sort.Strings(pathNames)
	hasTags := api.usesTags(paths)
	for _, path := range pathNames {
		pathItem := api.resolve(paths[path])
		for _, method := range httpMethods {
			operation := object(pathItem[method])
			if operation == nil {
				continue
			}
			request := api.request(path, method, pathItem, operation)
			group := ""
			if tags := list(operation["tags"]); len(tags) > 0 {
				group = text(tags[0])
			} else if !hasTags {
				segments := strings.Split(strings.Trim(path, "/"), "/")
				if len(segments) > 1 && segments[0] != "" && !strings.HasPrefix(segments[0], "{") {
					group = segments[0]
				}
			}
			item := ImportedItem{Name: request.Name, Request: &request}
			if group == "" {
				root = append(root, item)
				continue
			}
			folder, found := folders[group]
			if !found {
				folder = &ImportedItem{Folder: true, Name: group, Defaults: domain.Defaults{Auth: domain.Auth{Mode: domain.AuthInherit}, Docs: api.tagDescription(group)}}
				folders[group] = folder
				folderOrder = append(folderOrder, group)
			}
			folder.Items = append(folder.Items, item)
		}
	}
	for _, name := range folderOrder {
		imported.Items = append(imported.Items, *folders[name])
	}
	imported.Items = append(imported.Items, root...)
	return imported, nil
}

func (api *openAPI) usesTags(paths map[string]any) bool {
	for _, pathItem := range paths {
		for _, method := range httpMethods {
			if operation := object(object(pathItem)[method]); operation != nil && len(list(operation["tags"])) > 0 {
				return true
			}
		}
	}
	return false
}

func (api *openAPI) tagDescription(name string) string {
	for _, tag := range list(api.document["tags"]) {
		if text(object(tag)["name"]) == name {
			return text(object(tag)["description"])
		}
	}
	return ""
}

var serverVariablePattern = regexp.MustCompile(`\{([^}]+)\}`)

// environments makes one environment per server, each with a baseUrl.
func (api *openAPI) environments() []ImportedEnvironment {
	environments := []ImportedEnvironment{}
	if api.version3 {
		for index, server := range list(api.document["servers"]) {
			entry := object(server)
			address := text(entry["url"])
			variables := object(entry["variables"])
			address = serverVariablePattern.ReplaceAllStringFunc(address, func(match string) string {
				return text(object(variables[strings.Trim(match, "{}")])["default"])
			})
			name := text(entry["description"])
			if name == "" {
				name = fmt.Sprintf("Server %d", index+1)
			}
			if len(name) > 40 {
				name = name[:40]
			}
			environments = append(environments, domain.Environment{Name: name, Variables: []domain.EnvironmentVariable{{Name: "baseUrl", Value: strings.TrimRight(address, "/"), Type: domain.ValueString}}})
		}
		return environments
	}
	host := text(api.document["host"])
	if host == "" {
		return environments
	}
	schemes := list(api.document["schemes"])
	if len(schemes) == 0 {
		schemes = []any{"https"}
	}
	basePath := strings.TrimRight(text(api.document["basePath"]), "/")
	for _, scheme := range schemes {
		environments = append(environments, domain.Environment{Name: strings.ToUpper(text(scheme)), Variables: []domain.EnvironmentVariable{{Name: "baseUrl", Value: text(scheme) + "://" + host + basePath, Type: domain.ValueString}}})
	}
	return environments
}

// securitySchemes returns the schemes by name.
func (api *openAPI) securitySchemes() map[string]any {
	if api.version3 {
		return object(object(api.document["components"])["securitySchemes"])
	}
	return object(api.document["securityDefinitions"])
}

// globalAuth maps the document's first security requirement to the
// collection's auth.
func (api *openAPI) globalAuth() domain.Auth {
	requirements := list(api.document["security"])
	if len(requirements) == 0 {
		return domain.Auth{Mode: domain.AuthNone}
	}
	return api.authFor(object(requirements[0]))
}

func (api *openAPI) authFor(requirement map[string]any) domain.Auth {
	for name, scopes := range requirement {
		scheme := api.resolve(api.securitySchemes()[name])
		if scheme == nil {
			continue
		}
		schemeType := strings.ToLower(text(scheme["type"]))
		switch {
		case schemeType == "http" && strings.EqualFold(text(scheme["scheme"]), "bearer"):
			return domain.Auth{Mode: domain.AuthBearer, Bearer: &domain.BearerAuth{Token: "{{token}}"}}
		case schemeType == "http" && strings.EqualFold(text(scheme["scheme"]), "basic"), schemeType == "basic":
			return domain.Auth{Mode: domain.AuthBasic, Basic: &domain.BasicAuth{Username: "{{username}}", Password: "{{password}}"}}
		case schemeType == "http" && strings.EqualFold(text(scheme["scheme"]), "digest"):
			return domain.Auth{Mode: domain.AuthDigest, Digest: &domain.BasicAuth{Username: "{{username}}", Password: "{{password}}"}}
		case schemeType == "apikey":
			placement := domain.PlacementHeader
			if text(scheme["in"]) == "query" {
				placement = domain.PlacementQuery
			}
			return domain.Auth{Mode: domain.AuthAPIKey, APIKey: &domain.APIKeyAuth{Key: text(scheme["name"]), Value: "{{apiKey}}", Placement: placement}}
		case schemeType == "oauth2":
			return domain.Auth{Mode: domain.AuthOAuth2, OAuth2: api.oauth(scheme, scopes)}
		}
	}
	return domain.Auth{Mode: domain.AuthNone}
}

func (api *openAPI) oauth(scheme map[string]any, scopes any) *domain.OAuth2Auth {
	oauth := &domain.OAuth2Auth{
		GrantType: domain.GrantClientCredentials, ClientID: "{{clientId}}", ClientSecret: "{{clientSecret}}", CredentialsPlacement: "body",
		TokenIdentifier: "credentials", TokenSource: "access_token", TokenPlacement: "header", TokenHeaderPrefix: "Bearer",
		TokenQueryKey: "access_token", AutoFetch: true,
	}
	names := []string{}
	for _, scope := range list(scopes) {
		names = append(names, text(scope))
	}
	oauth.Scope = strings.Join(names, " ")
	if api.version3 {
		flows := object(scheme["flows"])
		switch {
		case flows["clientCredentials"] != nil:
			oauth.AccessTokenURL = text(object(flows["clientCredentials"])["tokenUrl"])
		case flows["authorizationCode"] != nil:
			flow := object(flows["authorizationCode"])
			oauth.GrantType = domain.GrantAuthorizationCode
			oauth.AuthorizationURL, oauth.AccessTokenURL, oauth.UsePKCE = text(flow["authorizationUrl"]), text(flow["tokenUrl"]), true
		case flows["password"] != nil:
			oauth.GrantType = domain.GrantPassword
			oauth.AccessTokenURL = text(object(flows["password"])["tokenUrl"])
			oauth.Username, oauth.Password = "{{username}}", "{{password}}"
		}
		return oauth
	}
	switch text(scheme["flow"]) {
	case "accessCode":
		oauth.GrantType = domain.GrantAuthorizationCode
		oauth.AuthorizationURL, oauth.UsePKCE = text(scheme["authorizationUrl"]), true
	case "password":
		oauth.GrantType = domain.GrantPassword
		oauth.Username, oauth.Password = "{{username}}", "{{password}}"
	}
	oauth.AccessTokenURL = text(scheme["tokenUrl"])
	return oauth
}

var pathTemplatePattern = regexp.MustCompile(`\{([^}]+)\}`)

// request builds one request from an operation.
func (api *openAPI) request(path string, method string, pathItem map[string]any, operation map[string]any) domain.Request {
	name := text(operation["summary"])
	if name == "" {
		name = text(operation["operationId"])
	}
	if name == "" {
		name = strings.ToUpper(method) + " " + path
	}
	request := domain.Request{
		Name: strings.TrimSpace(name), Type: domain.RequestHTTP, Method: strings.ToUpper(method),
		URL: "{{baseUrl}}" + pathTemplatePattern.ReplaceAllString(path, ":$1"), Parameters: []domain.Parameter{},
		Headers: []domain.KeyValue{}, Body: domain.Body{Type: domain.BodyNone}, Auth: domain.Auth{Mode: domain.AuthInherit},
		Docs: text(operation["description"]),
	}
	if requirements, found := operation["security"]; found {
		if entries := list(requirements); len(entries) == 0 {
			request.Auth = domain.Auth{Mode: domain.AuthNone}
		} else if auth := api.authFor(object(entries[0])); auth.Mode != api.globalAuth().Mode {
			request.Auth = auth
		}
	}
	parameters := append(append([]any{}, list(pathItem["parameters"])...), list(operation["parameters"])...)
	query := []string{}
	formFields := []domain.FormField{}
	for _, raw := range parameters {
		parameter := api.resolve(raw)
		parameterName := text(parameter["name"])
		value := api.parameterExample(parameter)
		description := text(parameter["description"])
		switch text(parameter["in"]) {
		case "query":
			request.Parameters = append(request.Parameters, domain.Parameter{KeyValue: domain.KeyValue{Name: parameterName, Value: value, Description: description, Disabled: parameter["required"] != true}, Kind: domain.ParameterQuery})
			if parameter["required"] == true {
				query = append(query, parameterName+"="+value)
			}
		case "path":
			request.Parameters = append(request.Parameters, domain.Parameter{KeyValue: domain.KeyValue{Name: parameterName, Value: value, Description: description}, Kind: domain.ParameterPath})
		case "header":
			request.Headers = append(request.Headers, domain.KeyValue{Name: parameterName, Value: value, Description: description, Disabled: parameter["required"] != true})
		case "body":
			example := api.example(parameter["schema"], 0)
			encoded, _ := json.MarshalIndent(example, "", "  ")
			request.Body = domain.Body{Type: domain.BodyJSON, Text: string(encoded)}
		case "formData":
			field := domain.FormField{KeyValue: domain.KeyValue{Name: parameterName, Value: value, Description: description}, Kind: domain.FieldText}
			if text(parameter["type"]) == "file" {
				field.Kind = domain.FieldFile
				field.Value = ""
			}
			formFields = append(formFields, field)
		}
	}
	if len(query) > 0 {
		request.URL += "?" + strings.Join(query, "&")
	}
	if len(formFields) > 0 {
		bodyType := domain.BodyFormURLEncoded
		for _, field := range formFields {
			if field.Kind == domain.FieldFile {
				bodyType = domain.BodyMultipartForm
			}
		}
		request.Body = domain.Body{Type: bodyType, Form: formFields}
	}
	if body := api.resolve(operation["requestBody"]); body != nil {
		request.Body = api.requestBody(object(body["content"]))
	}
	return request
}

func (api *openAPI) parameterExample(parameter map[string]any) string {
	if example, found := parameter["example"]; found {
		return text(example)
	}
	schema := api.resolve(parameter["schema"])
	if schema == nil {
		schema = parameter
	}
	if example, found := schema["example"]; found {
		return text(example)
	}
	if fallback, found := schema["default"]; found {
		return text(fallback)
	}
	if values := list(schema["enum"]); len(values) > 0 {
		return text(values[0])
	}
	return ""
}

// requestBody picks the best media type of a v3 request body.
func (api *openAPI) requestBody(content map[string]any) domain.Body {
	for _, mediaType := range []string{"application/json", "application/x-www-form-urlencoded", "multipart/form-data", "application/xml", "text/xml", "text/plain"} {
		media := object(content[mediaType])
		if media == nil {
			for name, candidate := range content {
				if strings.HasPrefix(name, mediaType) || (mediaType == "application/json" && strings.HasSuffix(name, "+json")) {
					media = object(candidate)
				}
			}
		}
		if media == nil {
			continue
		}
		var example any
		if value, found := media["example"]; found {
			example = value
		} else if examples := object(media["examples"]); len(examples) > 0 {
			for _, entry := range examples {
				example = api.resolve(entry)["value"]
				break
			}
		} else {
			example = api.example(media["schema"], 0)
		}
		switch mediaType {
		case "application/json":
			encoded, _ := json.MarshalIndent(example, "", "  ")
			return domain.Body{Type: domain.BodyJSON, Text: string(encoded)}
		case "application/x-www-form-urlencoded", "multipart/form-data":
			bodyType := domain.BodyFormURLEncoded
			if mediaType == "multipart/form-data" {
				bodyType = domain.BodyMultipartForm
			}
			body := domain.Body{Type: bodyType}
			schema := api.resolve(media["schema"])
			names := []string{}
			for name := range object(schema["properties"]) {
				names = append(names, name)
			}
			sort.Strings(names)
			values := object(example)
			for _, name := range names {
				property := api.resolve(object(schema["properties"])[name])
				field := domain.FormField{KeyValue: domain.KeyValue{Name: name, Value: text(values[name])}, Kind: domain.FieldText}
				if text(property["format"]) == "binary" {
					field.Kind = domain.FieldFile
					field.Value = ""
				}
				body.Form = append(body.Form, field)
			}
			return body
		case "application/xml", "text/xml":
			if textExample, ok := example.(string); ok {
				return domain.Body{Type: domain.BodyXML, Text: textExample}
			}
			return domain.Body{Type: domain.BodyXML, Text: "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"}
		default:
			return domain.Body{Type: domain.BodyText, Text: text(example)}
		}
	}
	return domain.Body{Type: domain.BodyNone}
}

// example builds an example value from a schema.
func (api *openAPI) example(value any, depth int) any {
	schema := api.resolve(value)
	if schema == nil || depth > exampleDepth {
		return nil
	}
	if example, found := schema["example"]; found {
		return example
	}
	if fallback, found := schema["default"]; found {
		return fallback
	}
	if values := list(schema["enum"]); len(values) > 0 {
		return values[0]
	}
	if parts := list(schema["allOf"]); len(parts) > 0 {
		merged := map[string]any{}
		for _, part := range parts {
			if values, ok := api.example(part, depth+1).(map[string]any); ok {
				for key, item := range values {
					merged[key] = item
				}
			}
		}
		return merged
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		if parts := list(schema[key]); len(parts) > 0 {
			return api.example(parts[0], depth+1)
		}
	}
	schemaType := text(schema["type"])
	if types := list(schema["type"]); len(types) > 0 {
		schemaType = text(types[0])
	}
	if schemaType == "" && schema["properties"] != nil {
		schemaType = "object"
	}
	switch schemaType {
	case "object":
		result := map[string]any{}
		for name, property := range object(schema["properties"]) {
			result[name] = api.example(property, depth+1)
		}
		return result
	case "array":
		return []any{api.example(schema["items"], depth+1)}
	case "integer":
		return 0
	case "number":
		return 0
	case "boolean":
		return true
	case "string":
		switch text(schema["format"]) {
		case "date-time":
			return "2026-01-01T00:00:00Z"
		case "date":
			return "2026-01-01"
		case "email":
			return "user@example.com"
		case "uuid":
			return "3fa85f64-5717-4562-b3fc-2c963f66afa6"
		case "uri", "url":
			return "https://example.com"
		}
		return "string"
	}
	return nil
}
