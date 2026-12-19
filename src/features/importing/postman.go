package importing

import (
	"encoding/json"
	"fmt"
	"strings"

	"rivet/src/domain"
	"rivet/src/shared/interpolation"
)

// postmanCollection is the part of a Postman collection v2.0 or v2.1 that
// Rivet reads.
type postmanCollection struct {
	Info struct {
		Name        string          `json:"name"`
		Description json.RawMessage `json:"description"`
		Schema      string          `json:"schema"`
	} `json:"info"`
	Item     []postmanItem     `json:"item"`
	Auth     *postmanAuth      `json:"auth"`
	Event    []postmanEvent    `json:"event"`
	Variable []postmanVariable `json:"variable"`
}

type postmanItem struct {
	Name        string            `json:"name"`
	Description json.RawMessage   `json:"description"`
	Item        []postmanItem     `json:"item"`
	Request     json.RawMessage   `json:"request"`
	Event       []postmanEvent    `json:"event"`
	Auth        *postmanAuth      `json:"auth"`
	Variable    []postmanVariable `json:"variable"`
	Response    []json.RawMessage `json:"response"`
}

type postmanRequest struct {
	Method      string            `json:"method"`
	Header      []postmanKeyValue `json:"header"`
	URL         json.RawMessage   `json:"url"`
	Body        *postmanBody      `json:"body"`
	Auth        *postmanAuth      `json:"auth"`
	Description json.RawMessage   `json:"description"`
}

type postmanKeyValue struct {
	Key         string          `json:"key"`
	Value       json.RawMessage `json:"value"`
	Disabled    bool            `json:"disabled"`
	Description json.RawMessage `json:"description"`
	Type        string          `json:"type"`
	Src         json.RawMessage `json:"src"`
	ContentType string          `json:"contentType"`
}

type postmanURL struct {
	Raw string `json:"raw"`
	// The parts, which an export may hold without the raw address.
	Protocol string            `json:"protocol"`
	Host     json.RawMessage   `json:"host"`
	Port     string            `json:"port"`
	Path     json.RawMessage   `json:"path"`
	Hash     string            `json:"hash"`
	Query    []postmanKeyValue `json:"query"`
	Variable []postmanKeyValue `json:"variable"`
}

type postmanBody struct {
	Mode       string            `json:"mode"`
	Raw        string            `json:"raw"`
	URLEncoded []postmanKeyValue `json:"urlencoded"`
	FormData   []postmanKeyValue `json:"formdata"`
	File       *struct {
		Src string `json:"src"`
	} `json:"file"`
	GraphQL *struct {
		Query     string `json:"query"`
		Variables string `json:"variables"`
	} `json:"graphql"`
	Options struct {
		Raw struct {
			Language string `json:"language"`
		} `json:"raw"`
	} `json:"options"`
	Disabled bool `json:"disabled"`
}

type postmanAuth struct {
	Type string `json:"type"`
	raw  map[string]json.RawMessage
}

func (auth *postmanAuth) UnmarshalJSON(data []byte) error {
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	auth.raw = raw
	_ = json.Unmarshal(raw["type"], &auth.Type)
	return nil
}

// field reads a parameter of an auth type: v2.1 keeps them as a list of
// key and value, v2.0 as an object.
func (auth *postmanAuth) field(name string) string {
	section := auth.raw[auth.Type]
	if len(section) == 0 {
		return ""
	}
	list := []postmanKeyValue{}
	if json.Unmarshal(section, &list) == nil {
		for _, item := range list {
			if item.Key == name {
				return rawText(item.Value)
			}
		}
		return ""
	}
	object := map[string]json.RawMessage{}
	if json.Unmarshal(section, &object) == nil {
		return rawText(object[name])
	}
	return ""
}

type postmanEvent struct {
	Listen string `json:"listen"`
	Script struct {
		Exec json.RawMessage `json:"exec"`
	} `json:"script"`
	Disabled bool `json:"disabled"`
}

type postmanVariable struct {
	Key      string          `json:"key"`
	Value    json.RawMessage `json:"value"`
	Disabled bool            `json:"disabled"`
	Type     string          `json:"type"`
}

// rawText reads a JSON value as text: strings as they are, others as JSON.
func rawText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var lines []string
	if json.Unmarshal(raw, &lines) == nil {
		return strings.Join(lines, "\n")
	}
	var value any
	if json.Unmarshal(raw, &value) == nil {
		if object, ok := value.(map[string]any); ok {
			if content, ok := object["content"].(string); ok {
				return content
			}
		}
		return interpolation.Stringify(value)
	}
	return string(raw)
}

// isPostman tells whether a document is a Postman collection.
func isPostman(document map[string]any) bool {
	info, ok := document["info"].(map[string]any)
	if !ok {
		return false
	}
	schema, _ := info["schema"].(string)
	_, hasItems := document["item"]
	return strings.Contains(schema, "getpostman.com") || strings.Contains(schema, "schema.postman.com") || (hasItems && info["_postman_id"] != nil)
}

// ParsePostman reads a Postman collection v2.0 or v2.1.
func ParsePostman(data []byte) (Imported, error) {
	collection := postmanCollection{}
	if err := json.Unmarshal(data, &collection); err != nil {
		return Imported{}, fmt.Errorf("the Postman collection could not be read: %w", err)
	}
	imported := Imported{Format: "Postman collection", Name: collection.Info.Name, Unsupported: map[string]int{}, Notes: []string{}}
	if imported.Name == "" {
		imported.Name = "Imported collection"
	}
	imported.Collection = domain.Defaults{
		Auth: postmanAuthToDomain(collection.Auth, domain.AuthNone),
		Docs: rawText(collection.Info.Description),
	}
	imported.Collection.Scripts = imported.scripts(collection.Event)
	for _, variable := range collection.Variable {
		imported.Collection.Variables.BeforeRequest = append(imported.Collection.Variables.BeforeRequest, domain.Variable{
			Name: variable.Key, Value: rawText(variable.Value), Type: domain.ValueString, Disabled: variable.Disabled,
		})
	}
	imported.Items = imported.items(collection.Item)
	examples := 0
	countExamples(collection.Item, &examples)
	if examples > 0 {
		imported.Notes = append(imported.Notes, "Not imported yet: "+pluralize(examples, "saved response")+" (examples come in version 1.1).")
	}
	imported.Notes = append(imported.Notes, describeUnsupported(imported.Unsupported)...)
	return imported, nil
}

func countExamples(items []postmanItem, total *int) {
	for _, item := range items {
		*total += len(item.Response)
		countExamples(item.Item, total)
	}
}

func (imported *Imported) items(source []postmanItem) []ImportedItem {
	items := []ImportedItem{}
	for _, item := range source {
		if item.Item != nil || len(item.Request) == 0 {
			folder := ImportedItem{Folder: true, Name: item.Name, Defaults: domain.Defaults{
				Auth: postmanAuthToDomain(item.Auth, domain.AuthInherit), Docs: rawText(item.Description), Scripts: imported.scripts(item.Event),
			}}
			for _, variable := range item.Variable {
				folder.Defaults.Variables.BeforeRequest = append(folder.Defaults.Variables.BeforeRequest, domain.Variable{Name: variable.Key, Value: rawText(variable.Value), Type: domain.ValueString, Disabled: variable.Disabled})
			}
			folder.Items = imported.items(item.Item)
			items = append(items, folder)
			continue
		}
		request := imported.request(item)
		items = append(items, ImportedItem{Name: item.Name, Request: &request})
	}
	return items
}

func (imported *Imported) scripts(events []postmanEvent) domain.Scripts {
	scripts := domain.Scripts{}
	for _, event := range events {
		if event.Disabled {
			continue
		}
		code := rawText(event.Script.Exec)
		translated, count, unsupported := TranslateScript(code)
		imported.Translated += count
		for name, number := range unsupported {
			imported.Unsupported[name] += number
		}
		switch event.Listen {
		case "prerequest":
			scripts.BeforeRequest = translated
		case "test":
			// Postman's test scripts hold both tests and post-response
			// code; Bruno puts them in the tests script.
			scripts.Tests = translated
		}
	}
	return scripts
}

func (imported *Imported) request(item postmanItem) domain.Request {
	source := postmanRequest{}
	var plainURL string
	if json.Unmarshal(item.Request, &plainURL) == nil {
		source.URL = item.Request
		source.Method = "GET"
	} else {
		_ = json.Unmarshal(item.Request, &source)
	}
	request := domain.Request{
		Name: item.Name, Type: domain.RequestHTTP, Method: strings.ToUpper(defaultText(source.Method, "GET")),
		Parameters: []domain.Parameter{}, Headers: []domain.KeyValue{}, Body: domain.Body{Type: domain.BodyNone},
		Auth: postmanAuthToDomain(source.Auth, domain.AuthInherit), Docs: rawText(source.Description), Scripts: imported.scripts(item.Event),
	}
	if request.Docs == "" {
		request.Docs = rawText(item.Description)
	}
	url := postmanURL{}
	var rawURL string
	if json.Unmarshal(source.URL, &rawURL) == nil {
		url.Raw = rawURL
	} else {
		_ = json.Unmarshal(source.URL, &url)
	}
	request.URL = url.address()
	if len(url.Query) > 0 {
		for _, parameter := range url.Query {
			request.Parameters = append(request.Parameters, domain.Parameter{KeyValue: domain.KeyValue{Name: parameter.Key, Value: rawText(parameter.Value), Disabled: parameter.Disabled, Description: rawText(parameter.Description)}, Kind: domain.ParameterQuery})
		}
	} else {
		request.Parameters = append(request.Parameters, queryParameters(url.Raw)...)
	}
	// Disabled query parameters are not part of the URL.
	request.URL = urlWithoutDisabled(request.URL, request.Parameters)
	for _, variable := range url.Variable {
		request.Parameters = append(request.Parameters, domain.Parameter{KeyValue: domain.KeyValue{Name: variable.Key, Value: rawText(variable.Value), Description: rawText(variable.Description)}, Kind: domain.ParameterPath})
	}
	for _, header := range source.Header {
		request.Headers = append(request.Headers, domain.KeyValue{Name: header.Key, Value: rawText(header.Value), Disabled: header.Disabled, Description: rawText(header.Description)})
	}
	if body := source.Body; body != nil && !body.Disabled {
		switch body.Mode {
		case "raw":
			bodyType := domain.BodyText
			switch strings.ToLower(body.Options.Raw.Language) {
			case "json":
				bodyType = domain.BodyJSON
			case "xml":
				bodyType = domain.BodyXML
			}
			if bodyType == domain.BodyText && strings.Contains(strings.ToLower(headerValue(request.Headers, "Content-Type")), "json") {
				bodyType = domain.BodyJSON
			}
			request.Body = domain.Body{Type: bodyType, Text: body.Raw}
		case "urlencoded":
			request.Body = domain.Body{Type: domain.BodyFormURLEncoded}
			for _, field := range body.URLEncoded {
				request.Body.Form = append(request.Body.Form, domain.FormField{KeyValue: domain.KeyValue{Name: field.Key, Value: rawText(field.Value), Disabled: field.Disabled}, Kind: domain.FieldText})
			}
		case "formdata":
			request.Body = domain.Body{Type: domain.BodyMultipartForm}
			for _, field := range body.FormData {
				formField := domain.FormField{KeyValue: domain.KeyValue{Name: field.Key, Disabled: field.Disabled}, Kind: domain.FieldText, ContentType: field.ContentType}
				if field.Type == "file" {
					formField.Kind = domain.FieldFile
					var sources []string
					if json.Unmarshal(field.Src, &sources) != nil {
						if single := rawText(field.Src); single != "" {
							sources = []string{single}
						}
					}
					formField.Files = sources
				} else {
					formField.Value = rawText(field.Value)
				}
				request.Body.Form = append(request.Body.Form, formField)
			}
		case "file":
			path := ""
			if body.File != nil {
				path = body.File.Src
			}
			request.Body = domain.Body{Type: domain.BodyBinaryFile, File: &domain.BodyFile{Path: path}}
		case "graphql":
			request.Type = domain.RequestGraphQL
			if body.GraphQL != nil {
				request.Body = domain.Body{Type: domain.BodyGraphQL, Query: body.GraphQL.Query, Variables: body.GraphQL.Variables}
			}
		}
	}
	return request
}

// address is the raw address or, in an export without one, its parts put
// together: "{{baseUrl}}/users/:id?page=1".
func (url postmanURL) address() string {
	if url.Raw != "" {
		return url.Raw
	}
	address := urlParts(url.Host, ".")
	if address != "" && url.Protocol != "" {
		address = strings.TrimSuffix(url.Protocol, "://") + "://" + address
	}
	if url.Port != "" {
		address += ":" + url.Port
	}
	if path := strings.TrimPrefix(urlParts(url.Path, "/"), "/"); path != "" {
		address += "/" + path
	}
	query := []string{}
	for _, parameter := range url.Query {
		if len(parameter.Value) == 0 || string(parameter.Value) == "null" {
			query = append(query, parameter.Key)
		} else {
			query = append(query, parameter.Key+"="+rawText(parameter.Value))
		}
	}
	if len(query) > 0 {
		address += "?" + strings.Join(query, "&")
	}
	if url.Hash != "" {
		address += "#" + url.Hash
	}
	return address
}

// urlParts joins a host or a path, given as text, as a list of texts, or as
// a list of objects with a value.
func urlParts(source json.RawMessage, separator string) string {
	var text string
	if json.Unmarshal(source, &text) == nil {
		return text
	}
	var list []json.RawMessage
	if json.Unmarshal(source, &list) != nil {
		return ""
	}
	parts := []string{}
	for _, item := range list {
		var segment struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(item, &text) == nil {
			parts = append(parts, text)
		} else if json.Unmarshal(item, &segment) == nil {
			parts = append(parts, segment.Value)
		}
	}
	return strings.Join(parts, separator)
}

// urlWithoutDisabled drops disabled query parameters from a URL.
func urlWithoutDisabled(address string, parameters []domain.Parameter) string {
	base, query, found := strings.Cut(address, "?")
	if !found {
		return address
	}
	fragment := ""
	if index := strings.Index(query, "#"); index >= 0 {
		query, fragment = query[:index], query[index:]
	}
	kept := []string{}
	for _, parameter := range parameters {
		if parameter.Kind == domain.ParameterQuery && !parameter.Disabled {
			if parameter.Value == "" && !strings.Contains(query, parameter.Name+"=") {
				kept = append(kept, parameter.Name)
			} else {
				kept = append(kept, parameter.Name+"="+parameter.Value)
			}
		}
	}
	if len(kept) == 0 {
		return base + fragment
	}
	return base + "?" + strings.Join(kept, "&") + fragment
}

func defaultText(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// postmanAuthToDomain maps a Postman auth; no auth block means inherit.
func postmanAuthToDomain(auth *postmanAuth, fallback domain.AuthMode) domain.Auth {
	if auth == nil || auth.Type == "" {
		return domain.Auth{Mode: fallback}
	}
	switch auth.Type {
	case "noauth":
		return domain.Auth{Mode: domain.AuthNone}
	case "basic":
		return domain.Auth{Mode: domain.AuthBasic, Basic: &domain.BasicAuth{Username: auth.field("username"), Password: auth.field("password")}}
	case "digest":
		return domain.Auth{Mode: domain.AuthDigest, Digest: &domain.BasicAuth{Username: auth.field("username"), Password: auth.field("password")}}
	case "bearer":
		return domain.Auth{Mode: domain.AuthBearer, Bearer: &domain.BearerAuth{Token: auth.field("token")}}
	case "apikey":
		placement := domain.PlacementHeader
		if auth.field("in") == "query" {
			placement = domain.PlacementQuery
		}
		return domain.Auth{Mode: domain.AuthAPIKey, APIKey: &domain.APIKeyAuth{Key: auth.field("key"), Value: auth.field("value"), Placement: placement}}
	case "awsv4":
		return domain.Auth{Mode: domain.AuthAWS, AWS: &domain.AWSAuth{
			AccessKeyID: auth.field("accessKey"), SecretAccessKey: auth.field("secretKey"), SessionToken: auth.field("sessionToken"),
			Service: auth.field("service"), Region: auth.field("region"),
		}}
	case "ntlm":
		return domain.Auth{Mode: domain.AuthNTLM, NTLM: &domain.NTLMAuth{Username: auth.field("username"), Password: auth.field("password"), Domain: auth.field("domain")}}
	case "oauth2":
		grant := domain.GrantClientCredentials
		switch auth.field("grant_type") {
		case "authorization_code", "authorization_code_with_pkce":
			grant = domain.GrantAuthorizationCode
		case "password_credentials":
			grant = domain.GrantPassword
		}
		placement := "header"
		if auth.field("addTokenTo") == "queryParams" {
			placement = "url"
		}
		credentials := "body"
		if auth.field("client_authentication") == "header" {
			credentials = "basic_auth_header"
		}
		prefix := auth.field("headerPrefix")
		if prefix == "" {
			prefix = "Bearer"
		}
		return domain.Auth{Mode: domain.AuthOAuth2, OAuth2: &domain.OAuth2Auth{
			GrantType: grant, AuthorizationURL: auth.field("authUrl"), AccessTokenURL: auth.field("accessTokenUrl"),
			CallbackURL: auth.field("redirect_uri"), ClientID: auth.field("clientId"), ClientSecret: auth.field("clientSecret"),
			Scope: auth.field("scope"), State: auth.field("state"), Username: auth.field("username"), Password: auth.field("password"),
			UsePKCE: auth.field("grant_type") == "authorization_code_with_pkce", CredentialsPlacement: credentials,
			TokenIdentifier: defaultText(auth.field("tokenName"), "credentials"), TokenSource: "access_token",
			TokenPlacement: placement, TokenHeaderPrefix: prefix, TokenQueryKey: "access_token", AutoFetch: true,
		}}
	case "inherit":
		return domain.Auth{Mode: domain.AuthInherit}
	}
	return domain.Auth{Mode: fallback}
}
