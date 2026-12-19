package sending

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"rivet/src/domain"
	"rivet/src/features/scripting"
	"rivet/src/shared/interpolation"
	"rivet/src/shared/transport"
)

// scriptHost gives the scripts of one send their reach.
func (current *send) scriptHost(ctx context.Context) scripting.Host {
	service := current.service
	collection := current.execution.CollectionIdentifier
	host := scripting.Host{
		GetVariable: func(scope string, name string) (any, bool) {
			switch scope {
			case interpolation.ScopeRuntime:
				return service.runtime.get(collection, name)
			case interpolation.ScopeEnvironment, interpolation.ScopeGlobal:
				return lookup(current.scopes.environment, name)
			case interpolation.ScopeCollection:
				return lookup(current.scopes.collection, name)
			case interpolation.ScopeRequest:
				return lookup(current.scopes.request, name)
			case interpolation.ScopeFolder:
				for _, layer := range current.scopes.folders {
					if value, found := layer.Values[name]; found {
						return typedValue(value), true
					}
				}
			}
			return nil, false
		},
		SetVariable: func(scope string, name string, value any) error {
			if err := service.setVariable(collection, current.scopes.reference, scope, name, value); err != nil {
				return err
			}
			converted := toValue(value)
			current.mutex.Lock()
			current.result.VariablesSet = append(current.result.VariablesSet, domain.VariableChange{Name: name, Value: converted.Raw, Scope: scope})
			current.mutex.Unlock()
			// Later scripts of this send see the new value.
			switch scope {
			case interpolation.ScopeEnvironment, interpolation.ScopeGlobal:
				current.scopes.environment[name] = converted
			case interpolation.ScopeCollection:
				current.scopes.collection[name] = converted
			}
			return nil
		},
		DeleteVariable: func(scope string, name string) {
			switch scope {
			case interpolation.ScopeRuntime:
				service.runtime.remove(collection, name)
			case interpolation.ScopeEnvironment, interpolation.ScopeGlobal:
				_ = service.dependencies.Environments.DeleteVariable(current.scopes.reference, name)
				delete(current.scopes.environment, name)
			case interpolation.ScopeCollection:
				_ = service.dependencies.Collections.SaveCollectionVariable(collection, name, "", true)
				delete(current.scopes.collection, name)
			}
		},
		AllVariables: func(scope string) map[string]any {
			switch scope {
			case interpolation.ScopeRuntime:
				return service.runtime.all(collection)
			case interpolation.ScopeEnvironment, interpolation.ScopeGlobal:
				return typedValues(current.scopes.environment)
			case interpolation.ScopeCollection:
				return typedValues(current.scopes.collection)
			}
			return map[string]any{}
		},
		DeleteAllVariables: func(scope string) {
			switch scope {
			case interpolation.ScopeRuntime:
				service.runtime.clear(collection)
			case interpolation.ScopeEnvironment, interpolation.ScopeGlobal:
				_ = service.dependencies.Environments.DeleteAllVariables(current.scopes.reference)
				current.scopes.environment = map[string]interpolation.Value{}
			}
		},
		EnvironmentName:    func() string { return current.scopes.reference.Name },
		CollectionName:     func() string { return current.context.Collection.Name },
		CollectionPath:     func() string { return current.context.Collection.Path },
		ProcessEnvironment: func(name string) string { return current.scopes.process[name] },
		Interpolate:        func(text string) string { return current.scopes.context().FillText(text) },
		OAuthCredential: func(reference string) string {
			value, _ := service.dependencies.OAuth.Credential(collection, reference)
			return value
		},
		ResetOAuth: func(identifier string) { service.dependencies.OAuth.ResetToken(collection, identifier) },
		Cookies: func(address string) []map[string]any {
			if address == "" {
				address = current.result.Request.URL
			}
			cookies := []map[string]any{}
			for _, cookie := range service.dependencies.Cookies.ForURL(address) {
				cookies = append(cookies, cookieObject(cookie))
			}
			return cookies
		},
		SetCookie: func(address string, cookie map[string]any) error {
			parsed, err := url.Parse(address)
			if err != nil || parsed.Hostname() == "" {
				return fmt.Errorf("the cookie URL %q is not valid", address)
			}
			return service.dependencies.Cookies.Save(cookieFromObject(parsed, cookie))
		},
		DeleteCookie: func(address string, name string) {
			if parsed, err := url.Parse(address); err == nil {
				for _, cookie := range service.dependencies.Cookies.ForURL(address) {
					if cookie.Name == name {
						_ = service.dependencies.Cookies.Delete(cookie.Domain, cookie.Path, name)
					}
				}
				_ = parsed
			}
		},
		ClearCookies: func(address string) {
			if address == "" {
				_ = service.dependencies.Cookies.Clear()
				return
			}
			if parsed, err := url.Parse(address); err == nil && parsed.Hostname() != "" {
				_ = service.dependencies.Cookies.DeleteDomain(parsed.Hostname())
			}
		},
		Log: func(level string, text string, source string) {
			service.console(domain.ConsoleEntry{Level: level, Text: text, Source: source, SendIdentifier: current.result.Identifier})
		},
		ReadModule: func(path string) (string, error) {
			if collection == "" {
				return "", errors.New("a scratch request has no collection files to require")
			}
			return service.dependencies.Collections.ReadModule(collection, path)
		},
	}
	if current.settings.ScriptRequests {
		host.SendRequest = func(ctx context.Context, options map[string]any) (map[string]any, error) {
			return current.scriptSendRequest(ctx, options)
		}
		host.RunRequest = func(ctx context.Context, reference string) (map[string]any, error) {
			return current.scriptRunRequest(ctx, reference)
		}
	}
	_ = ctx
	return host
}

func lookup(values map[string]interpolation.Value, name string) (any, bool) {
	value, found := values[name]
	if !found {
		return nil, false
	}
	return typedValue(value), true
}

func typedValues(values map[string]interpolation.Value) map[string]any {
	result := map[string]any{}
	for name, value := range values {
		result[name] = typedValue(value)
	}
	return result
}

func cookieObject(cookie domain.Cookie) map[string]any {
	object := map[string]any{
		"name": cookie.Name, "value": cookie.Value, "domain": cookie.Domain, "path": cookie.Path,
		"secure": cookie.Secure, "httpOnly": cookie.HTTPOnly, "hostOnly": cookie.HostOnly, "sameSite": cookie.SameSite,
	}
	if cookie.ExpiresAt != nil {
		object["expires"] = cookie.ExpiresAt.Format(time.RFC3339)
	}
	return object
}

func cookieFromObject(target *url.URL, object map[string]any) domain.Cookie {
	text := func(key string) string {
		value, _ := object[key].(string)
		return value
	}
	flag := func(key string) bool {
		value, _ := object[key].(bool)
		return value
	}
	cookie := domain.Cookie{
		Name: text("name"), Value: fmt.Sprint(object["value"]), Domain: text("domain"), Path: text("path"),
		Secure: flag("secure"), HTTPOnly: flag("httpOnly"), SameSite: text("sameSite"), CreatedAt: time.Now(),
	}
	if object["value"] == nil {
		cookie.Value = ""
	}
	if cookie.Domain == "" {
		cookie.Domain = target.Hostname()
		cookie.HostOnly = true
	}
	if cookie.Path == "" {
		cookie.Path = "/"
	}
	if expires := text("expires"); expires != "" {
		if parsed, err := time.Parse(time.RFC3339, expires); err == nil {
			cookie.ExpiresAt = &parsed
		}
	}
	if maximumAge, ok := object["maxAge"].(float64); ok {
		expires := time.Now().Add(time.Duration(maximumAge) * time.Second)
		cookie.ExpiresAt = &expires
	}
	return cookie
}

// scriptSendRequest is bru.sendRequest: one request through the app's
// transport, shown in the Timeline as a script exchange.
func (current *send) scriptSendRequest(ctx context.Context, options map[string]any) (map[string]any, error) {
	service := current.service
	address, _ := options["url"].(string)
	if address == "" {
		return nil, errors.New("bru.sendRequest needs a url")
	}
	method, _ := options["method"].(string)
	if method == "" {
		method = "GET"
	}
	headers := []domain.Header{}
	if values, ok := options["headers"].(map[string]any); ok {
		for name, value := range values {
			headers = append(headers, domain.Header{Name: name, Value: fmt.Sprint(value)})
		}
	}
	body := ""
	switch data := options["data"].(type) {
	case nil:
	case string:
		body = data
	default:
		encoded, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		body = string(encoded)
		if !hasPlainHeader(headers, "Content-Type") {
			headers = append(headers, domain.Header{Name: "Content-Type", Value: "application/json"})
		}
	}
	if !hasPlainHeader(headers, "User-Agent") {
		headers = append(headers, domain.Header{Name: "User-Agent", Value: "rivet/" + service.dependencies.Version})
	}
	timeout := time.Duration(current.settings.TimeoutMilliseconds) * time.Millisecond
	if value, ok := options["timeout"].(float64); ok && value > 0 {
		timeout = time.Duration(value) * time.Millisecond
	}
	request := transport.Request{
		Label: "script", Method: strings.ToUpper(method), URL: address, Headers: headers, Timeout: timeout,
		FollowRedirects: current.settings.FollowRedirects, MaximumRedirects: current.settings.MaximumRedirects,
		Jar: service.dependencies.Cookies.Jar(),
	}
	if body != "" {
		request.Body = transport.TextBody(body)
		request.BodyPreview = body
	}
	configuration := service.dependencies.Network.Configuration(&current.context.Collection)
	outcome, err := service.dependencies.Client.Do(ctx, configuration, request)
	for index := range outcome.Exchanges {
		outcome.Exchanges[index].Label = "script"
	}
	current.mutex.Lock()
	current.result.Exchanges = append(current.result.Exchanges, outcome.Exchanges...)
	current.mutex.Unlock()
	if err != nil {
		return nil, err
	}
	return responseObject(outcome.Response, string(outcome.Body)), nil
}

func hasPlainHeader(headers []domain.Header, name string) bool {
	for _, header := range headers {
		if strings.EqualFold(header.Name, name) {
			return true
		}
	}
	return false
}

// responseObject is the axios-like response scripts get.
func responseObject(response *domain.Response, text string) map[string]any {
	object := map[string]any{"status": 0, "statusText": "", "headers": map[string]any{}, "data": nil}
	if response == nil {
		return object
	}
	headers := map[string]any{}
	for _, header := range response.Headers {
		name := strings.ToLower(header.Name)
		if existing, found := headers[name]; found {
			headers[name] = fmt.Sprint(existing) + ", " + header.Value
		} else {
			headers[name] = header.Value
		}
	}
	var data any = text
	if looksLikeJSON(response.ContentType, text) {
		var parsed any
		if json.Unmarshal([]byte(text), &parsed) == nil {
			data = parsed
		}
	}
	object["status"] = response.Status
	object["statusText"] = response.StatusText
	object["headers"] = headers
	object["data"] = data
	object["duration"] = response.DurationMs
	object["responseTime"] = response.DurationMs
	return object
}

// scriptRunRequest is bru.runRequest: another request of the collection,
// through the whole pipeline.
func (current *send) scriptRunRequest(ctx context.Context, reference string) (map[string]any, error) {
	service := current.service
	collection := current.execution.CollectionIdentifier
	if collection == "" {
		return nil, errors.New("bru.runRequest needs a request in a collection")
	}
	if current.execution.Depth+1 > maximumRunRequestDepth {
		return nil, fmt.Errorf("bru.runRequest went deeper than %d requests", maximumRunRequestDepth)
	}
	relativePath, found := service.dependencies.Collections.FindRequest(collection, reference)
	if !found {
		return nil, fmt.Errorf("the request %q is not in the collection", reference)
	}
	request, err := service.dependencies.Collections.ReadRequest(collection, relativePath)
	if err != nil {
		return nil, err
	}
	result, _ := service.Execute(ctx, Execution{
		CollectionIdentifier: collection, RelativePath: relativePath, Request: request, Interactive: current.execution.Interactive,
		KeepBody: true, Environment: current.execution.Environment, Depth: current.execution.Depth + 1,
		IterationData: current.execution.IterationData, RunIdentifier: current.execution.RunIdentifier,
	})
	for index := range result.Exchanges {
		result.Exchanges[index].Label = "script"
	}
	current.mutex.Lock()
	current.result.Exchanges = append(current.result.Exchanges, result.Exchanges...)
	current.mutex.Unlock()
	if result.Failure != nil && result.Response == nil {
		return nil, errors.New(result.Failure.Message)
	}
	text, _ := service.bodyText(result.Identifier, scriptBodyLimit)
	return responseObject(result.Response, text), nil
}

// shortenedLength is how much of a secret stays visible.
const shortenedLength = 6

// sensitiveHeaders are shortened wherever they are shown.
var sensitiveHeaders = map[string]bool{
	"authorization": true, "proxy-authorization": true, "cookie": true, "set-cookie": true, "x-api-key": true,
	"api-key": true, "x-auth-token": true, "x-amz-security-token": true, "x-wsse": true, "x-access-token": true,
}

// shorten keeps the start of a secret.
func shorten(value string) string {
	if len(value) <= shortenedLength {
		return "•••"
	}
	return value[:shortenedLength] + "…"
}

// mask shortens secret values and sensitive headers in a result, so it can
// be shown and recorded without leaking them.
func mask(result *domain.SendResult, secrets []string) {
	replacer := secretReplacer(secrets)
	maskHeaders := func(headers []domain.Header) {
		for index, header := range headers {
			if sensitiveHeaders[strings.ToLower(header.Name)] {
				headers[index].Value = maskHeaderValue(header.Value)
			} else {
				headers[index].Value = replacer(header.Value)
			}
		}
	}
	result.Request.URL = replacer(result.Request.URL)
	result.Request.Body = replacer(result.Request.Body)
	if result.Response != nil {
		result.Response.URL = replacer(result.Response.URL)
	}
	maskHeaders(result.Request.Headers)
	for index := range result.Request.Form {
		result.Request.Form[index].Value = replacer(result.Request.Form[index].Value)
	}
	for index := range result.Exchanges {
		exchange := &result.Exchanges[index]
		exchange.URL = replacer(exchange.URL)
		exchange.RequestBody = replacer(exchange.RequestBody)
		maskHeaders(exchange.RequestHeaders)
		for position, header := range exchange.Headers {
			if strings.EqualFold(header.Name, "set-cookie") {
				exchange.Headers[position].Value = maskCookie(header.Value)
			}
		}
	}
	for index := range result.VariablesSet {
		result.VariablesSet[index].Value = replacer(result.VariablesSet[index].Value)
	}
}

// maskHeaderValue keeps the scheme of an Authorization value.
func maskHeaderValue(value string) string {
	if scheme, rest, found := strings.Cut(value, " "); found && len(scheme) < 12 && !strings.Contains(scheme, "=") {
		return scheme + " " + shorten(rest)
	}
	return shorten(value)
}

// maskCookie keeps the cookie name and attributes, not its value.
func maskCookie(value string) string {
	pair, attributes, _ := strings.Cut(value, ";")
	name, cookieValue, found := strings.Cut(pair, "=")
	if !found {
		return value
	}
	masked := name + "=" + shorten(cookieValue)
	if attributes != "" {
		masked += ";" + attributes
	}
	return masked
}

func secretReplacer(secrets []string) func(string) string {
	pairs := []string{}
	seen := map[string]bool{}
	for _, secret := range secrets {
		if len(secret) < 4 || seen[secret] {
			continue
		}
		seen[secret] = true
		pairs = append(pairs, secret, shorten(secret))
		if escaped := url.QueryEscape(secret); escaped != secret {
			pairs = append(pairs, escaped, shorten(secret))
		}
	}
	if len(pairs) == 0 {
		return func(text string) string { return text }
	}
	replacer := strings.NewReplacer(pairs...)
	return replacer.Replace
}
