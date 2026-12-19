package sending

import (
	"context"
	"strconv"
	"strings"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/failures"
	"rivet/src/shared/interpolation"
	"rivet/src/shared/signing"
	"rivet/src/shared/transport"
)

// ResolveOptions choose how a request is resolved for code.
type ResolveOptions struct {
	FillVariables bool `json:"fillVariables"`
	ShowSecrets   bool `json:"showSecrets"`
}

// Resolved returns the request the way a send would build it, without
// running scripts or sending anything. Code generation and cURL use it.
// Secrets stay as placeholders unless ShowSecrets is on.
func (service *Service) Resolved(input SendInput, options ResolveOptions) (domain.ResolvedRequest, error) {
	request := input.Request
	context, err := service.requestContext(input.CollectionIdentifier, input.RelativePath)
	if err != nil {
		return domain.ResolvedRequest{}, err
	}
	scopes, err := service.buildScopes(Execution{CollectionIdentifier: input.CollectionIdentifier}, context, request)
	if err != nil {
		return domain.ResolvedRequest{}, err
	}
	if !options.ShowSecrets {
		hideSecrets(scopes)
	}
	interpolationContext := scopes.context()
	fill := func(text string) string {
		if !options.FillVariables {
			return text
		}
		return interpolationContext.FillText(text)
	}
	settings := service.dependencies.Network.Settings()
	headers := assembleHeaders(append(defaultHeaders(settings, service.dependencies.Version), inheritedHeaders(context)...), request.Headers)
	for index := range headers {
		headers[index].Name, headers[index].Value = fill(headers[index].Name), fill(headers[index].Value)
	}
	filled := request
	if options.FillVariables {
		filled, _, _ = fillRequest(request, interpolationContext)
	}
	encode := settings.EncodeURL && options.FillVariables
	if filled.Settings.EncodeURL != nil {
		encode = *filled.Settings.EncodeURL && options.FillVariables
	}
	// Code and cURL are shown even when a variable has no value: the URL
	// then keeps its {{name}} as written rather than failing.
	address, err := buildURL(filled.URL, filled.Parameters, encode)
	if err != nil {
		address = filled.URL
	}
	body, err := buildBody(filled.Body, filled.Type, context.Collection.Path)
	if err != nil && failures.KindOf(err) != failures.KindFileNotFound {
		return domain.ResolvedRequest{}, err
	}
	if body.contentType != "" && !hasHeader(headers, "Content-Type") {
		headers = append(headers, SourcedHeader{Name: "Content-Type", Value: body.contentType, Source: sourceBody})
	}
	method := strings.ToUpper(filled.Method)
	if filled.Type == domain.RequestGraphQL && (method == "" || method == "GET") {
		method = "POST"
	}
	auth, _ := effectiveAuth(request, context)
	auth = fillAuth(auth, fill)
	address, headers = service.staticAuth(input.CollectionIdentifier, auth, address, headers, options)
	resolved := domain.ResolvedRequest{
		Name: request.Name, Method: method, URL: address, Headers: plainHeaders(headers), BodyType: filled.Body.Type,
		Body: body.text, Form: body.form, MimeType: body.contentType,
	}
	if resolved.Form == nil {
		resolved.Form = []domain.FormPart{}
	}
	if filled.Body.Type == domain.BodyBinaryFile && filled.Body.File != nil {
		resolved.BodyFile = resolveFile(filled.Body.File.Path, context.Collection.Path)
	}
	if auth.Mode == domain.AuthAWS && options.FillVariables && options.ShowSecrets && auth.AWS != nil && auth.AWS.AccessKeyID != "" {
		signed, err := signing.AWSSign(method, address, resolved.Headers, []byte(body.text), signing.AWSCredentials{AccessKeyID: auth.AWS.AccessKeyID, SecretAccessKey: auth.AWS.SecretAccessKey, SessionToken: auth.AWS.SessionToken}, auth.AWS.Service, auth.AWS.Region, time.Now())
		if err == nil {
			for _, header := range signed {
				resolved.Headers = replaceHeader(resolved.Headers, header)
			}
		}
	}
	return resolved, nil
}

// staticAuth applies the auth modes that need no exchange, for code.
// OAuth 2.0 uses the cached token, or a placeholder.
func (service *Service) staticAuth(collection string, auth domain.Auth, address string, headers []SourcedHeader, options ResolveOptions) (string, []SourcedHeader) {
	add := func(header domain.Header) {
		headers = setHeader(headers, SourcedHeader{Name: header.Name, Value: header.Value, Source: sourceAuth})
	}
	switch auth.Mode {
	case domain.AuthBasic:
		add(signing.Basic(auth.Basic.Username, auth.Basic.Password))
	case domain.AuthBearer:
		add(signing.Bearer(auth.Bearer.Token))
	case domain.AuthAPIKey:
		if auth.APIKey.Placement == domain.PlacementQuery {
			address = signing.AddQuery(address, auth.APIKey.Key, auth.APIKey.Value)
		} else if auth.APIKey.Key != "" {
			add(domain.Header{Name: auth.APIKey.Key, Value: auth.APIKey.Value})
		}
	case domain.AuthWSSE:
		add(signing.WSSE(auth.WSSE.Username, auth.WSSE.Password, time.Now()))
	case domain.AuthOAuth2:
		if auth.OAuth2 == nil {
			break
		}
		identifier := auth.OAuth2.TokenIdentifier
		if identifier == "" {
			identifier = "credentials"
		}
		reference := "$oauth2." + identifier + ".access_token"
		token := "{{" + reference + "}}"
		if options.ShowSecrets {
			if value, found := service.dependencies.OAuth.Credential(collection, reference); found {
				token = value
			}
		}
		if auth.OAuth2.TokenPlacement == "url" {
			address = signing.AddQuery(address, defaultText(auth.OAuth2.TokenQueryKey, "access_token"), token)
		} else {
			prefix := strings.TrimSpace(auth.OAuth2.TokenHeaderPrefix)
			value := token
			if prefix != "" {
				value = prefix + " " + token
			}
			add(domain.Header{Name: "Authorization", Value: value})
		}
	}
	return address, headers
}

// HeaderPreview lists the headers Rivet adds and those the request
// inherits, with where each comes from, for the Headers tab.
type HeaderPreview struct {
	Added     []SourcedHeader `json:"added"`
	Inherited []SourcedHeader `json:"inherited"`
	Cookies   []string        `json:"cookies"`
}

// PreviewHeaders returns the computed and inherited headers of a request.
func (service *Service) PreviewHeaders(input SendInput) (HeaderPreview, error) {
	context, err := service.requestContext(input.CollectionIdentifier, input.RelativePath)
	if err != nil {
		return HeaderPreview{}, err
	}
	settings := service.dependencies.Network.Settings()
	added := []SourcedHeader{{Name: "Host", Value: hostOf(input.Request.URL), Source: sourceDefault}}
	added = append(added, defaultHeaders(settings, service.dependencies.Version)...)
	if input.Request.Body.Type != "" && input.Request.Body.Type != domain.BodyNone || input.Request.Type == domain.RequestGraphQL {
		added = append(added, SourcedHeader{Name: "Content-Length", Value: "computed when sent", Source: sourceDefault})
		contentType := contentTypes[input.Request.Body.Type]
		if input.Request.Type == domain.RequestGraphQL {
			contentType = "application/json"
		}
		if input.Request.Body.Type == domain.BodyMultipartForm {
			contentType = "multipart/form-data; boundary=…"
		}
		if contentType != "" {
			added = append(added, SourcedHeader{Name: "Content-Type", Value: contentType, Source: sourceBody})
		}
	}
	auth, source := effectiveAuth(input.Request, context)
	switch auth.Mode {
	case domain.AuthBasic, domain.AuthBearer, domain.AuthDigest, domain.AuthOAuth2, domain.AuthNTLM, domain.AuthAWS:
		label := "auth"
		if source != "request" && source != "" {
			label = "auth from the " + source
		}
		added = append(added, SourcedHeader{Name: "Authorization", Value: string(auth.Mode), Source: label})
	case domain.AuthAPIKey:
		if auth.APIKey != nil && auth.APIKey.Placement != domain.PlacementQuery && auth.APIKey.Key != "" {
			added = append(added, SourcedHeader{Name: auth.APIKey.Key, Value: "API key", Source: "auth"})
		}
	case domain.AuthWSSE:
		added = append(added, SourcedHeader{Name: "X-WSSE", Value: "WSSE", Source: "auth"})
	}
	preview := HeaderPreview{Added: added, Inherited: inheritedHeaders(context), Cookies: []string{}}
	if address, err := buildURL(input.Request.URL, nil, false); err == nil {
		for _, cookie := range service.dependencies.Cookies.ForURL(address) {
			preview.Cookies = append(preview.Cookies, cookie.Name)
		}
	}
	return preview, nil
}

func hostOf(address string) string {
	built, err := buildURL(address, nil, false)
	if err != nil {
		return ""
	}
	rest := built[strings.Index(built, "://")+3:]
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

// InheritedAuth tells what "Inherit" means for a request or folder.
func (service *Service) InheritedAuth(collectionIdentifier string, relativePath string) (InheritedAuth, error) {
	context, err := service.requestContext(collectionIdentifier, relativePath)
	if err != nil {
		return InheritedAuth{}, err
	}
	auth, source := effectiveAuth(domain.Request{Auth: domain.Auth{Mode: domain.AuthInherit}}, context)
	return InheritedAuth{Mode: auth.Mode, Source: source}, nil
}

// TokenOutcome is what "Get a new token" did.
type TokenOutcome struct {
	Exchanges []domain.Exchange `json:"exchanges"`
}

// FetchToken gets a new OAuth 2.0 token now, for the token box. The auth is
// the form as shown; its variables are filled for the request at
// relativePath (a request, folder or "" for the collection).
func (service *Service) FetchToken(collectionIdentifier string, relativePath string, auth domain.Auth) (TokenOutcome, error) {
	if auth.Mode != domain.AuthOAuth2 || auth.OAuth2 == nil {
		return TokenOutcome{}, failures.New(failures.KindInvalidInput, "This auth is not OAuth 2.0.")
	}
	requestContext, err := service.requestContext(collectionIdentifier, relativePath)
	if err != nil {
		return TokenOutcome{}, err
	}
	scopes, err := service.buildScopes(Execution{CollectionIdentifier: collectionIdentifier}, requestContext, domain.Request{})
	if err != nil {
		return TokenOutcome{}, err
	}
	interpolationContext := scopes.context()
	filled := fillAuth(auth, interpolationContext.FillText)
	configuration := service.dependencies.Network.Configuration(&requestContext.Collection)
	_, exchanges, err := service.dependencies.OAuth.Obtain(context.Background(), collectionIdentifier, *filled.OAuth2,
		func(ctx context.Context, request transport.Request) (transport.Outcome, error) {
			return service.dependencies.Client.Do(ctx, configuration, request)
		}, service.askText, true)
	result := domain.SendResult{Exchanges: exchanges}
	mask(&result, scopes.secretValues())
	for _, exchange := range result.Exchanges {
		service.console(domain.ConsoleEntry{Level: "request", Method: exchange.Method, URL: exchange.URL, Status: exchange.Status, DurationMs: exchange.Timing.Total, Label: exchange.Label, Text: strconv.Itoa(exchange.Status) + " " + exchange.StatusText, Source: "OAuth 2.0"})
	}
	return TokenOutcome{Exchanges: result.Exchanges}, err
}

// PathParameters lists the ":name" segments of a URL.
func (service *Service) PathParameters(address string) []string {
	return PathParameterNames(address)
}

// References lists the variables a text uses, for the warning note.
func (service *Service) References(texts []string) []string {
	return interpolation.References(texts...)
}
