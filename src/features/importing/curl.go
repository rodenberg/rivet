package importing

import (
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"rivet/src/domain"
)

// ParseCurlCommand reads a cURL command into a request: method, URL,
// headers, body (-d, --data-raw, --data-binary, --data-urlencode, -F,
// --json), basic auth (-u), cookies (-b), -k, -L and --compressed. Shell
// variables become {{variables}}.
func ParseCurlCommand(command string) (domain.Request, error) {
	words, err := shellWords(command)
	if err != nil {
		return domain.Request{}, err
	}
	if len(words) == 0 || !strings.HasSuffix(strings.ToLower(words[0]), "curl") {
		return domain.Request{}, errors.New("this is not a cURL command")
	}
	request := domain.Request{Type: domain.RequestHTTP, Headers: []domain.KeyValue{}, Parameters: []domain.Parameter{}, Auth: domain.Auth{Mode: domain.AuthInherit}, Body: domain.Body{Type: domain.BodyNone}}
	method := ""
	dataParts := []string{}
	urlEncoded := []domain.FormField{}
	formFields := []domain.FormField{}
	getWithData := false
	isJSON := false
	takeValue := func(index *int) string {
		*index++
		if *index < len(words) {
			return words[*index]
		}
		return ""
	}
	for index := 1; index < len(words); index++ {
		word := words[index]
		name, inlineValue, hasInline := strings.Cut(word, "=")
		if !strings.HasPrefix(word, "--") || !hasInline {
			name, inlineValue, hasInline = word, "", false
		}
		value := func() string {
			if hasInline {
				return inlineValue
			}
			return takeValue(&index)
		}
		switch {
		case name == "-X" || name == "--request":
			method = strings.ToUpper(value())
		case strings.HasPrefix(word, "-X") && len(word) > 2:
			method = strings.ToUpper(word[2:])
		case name == "-H" || name == "--header":
			header := value()
			headerName, headerValue, _ := strings.Cut(header, ":")
			request.Headers = append(request.Headers, domain.KeyValue{Name: strings.TrimSpace(headerName), Value: strings.TrimSpace(headerValue)})
		case name == "-d" || name == "--data" || name == "--data-raw" || name == "--data-binary" || name == "--data-ascii":
			dataParts = append(dataParts, value())
		case name == "--data-urlencode":
			pair := value()
			fieldName, fieldValue, found := strings.Cut(pair, "=")
			if !found {
				fieldName, fieldValue = "", pair
			}
			urlEncoded = append(urlEncoded, domain.FormField{KeyValue: domain.KeyValue{Name: fieldName, Value: fieldValue}, Kind: domain.FieldText})
		case name == "--json":
			dataParts = append(dataParts, value())
			isJSON = true
		case name == "-F" || name == "--form" || name == "--form-string":
			pair := value()
			fieldName, fieldValue, _ := strings.Cut(pair, "=")
			field := domain.FormField{KeyValue: domain.KeyValue{Name: fieldName}, Kind: domain.FieldText}
			if strings.HasPrefix(fieldValue, "@") && name != "--form-string" {
				path := strings.TrimPrefix(fieldValue, "@")
				if before, after, found := strings.Cut(path, ";type="); found {
					path, field.ContentType = before, after
				}
				field.Kind = domain.FieldFile
				field.Files = []string{path}
			} else {
				field.Value = fieldValue
			}
			formFields = append(formFields, field)
		case name == "-u" || name == "--user":
			credentials := value()
			username, password, _ := strings.Cut(credentials, ":")
			request.Auth = domain.Auth{Mode: domain.AuthBasic, Basic: &domain.BasicAuth{Username: username, Password: password}}
		case name == "-b" || name == "--cookie":
			request.Headers = append(request.Headers, domain.KeyValue{Name: "Cookie", Value: value()})
		case name == "-A" || name == "--user-agent":
			request.Headers = append(request.Headers, domain.KeyValue{Name: "User-Agent", Value: value()})
		case name == "-e" || name == "--referer":
			request.Headers = append(request.Headers, domain.KeyValue{Name: "Referer", Value: value()})
		case name == "-G" || name == "--get":
			getWithData = true
		case name == "-I" || name == "--head":
			method = "HEAD"
		case name == "--url":
			request.URL = value()
		case name == "-k" || name == "--insecure" || name == "-L" || name == "--location" || name == "--compressed" || name == "-s" || name == "--silent" || name == "-v" || name == "--verbose" || name == "-i" || name == "--include" || name == "-S" || name == "--show-error" || name == "-f" || name == "--fail":
			// Connection flags: Rivet's own settings decide.
		case name == "-o" || name == "--output" || name == "-m" || name == "--max-time" || name == "--connect-timeout" || name == "-w" || name == "--write-out" || name == "--retry" || name == "-x" || name == "--proxy" || name == "--cacert" || name == "--cert" || name == "--key":
			value()
		case strings.HasPrefix(word, "-"):
			// An unknown flag; its value, if any, is taken as the URL only
			// when nothing else claims it.
		default:
			if request.URL == "" {
				request.URL = word
			}
		}
	}
	if request.URL == "" {
		return domain.Request{}, errors.New("the cURL command has no URL")
	}
	contentType := headerValue(request.Headers, "Content-Type")
	switch {
	case len(formFields) > 0:
		request.Body = domain.Body{Type: domain.BodyMultipartForm, Form: formFields}
		request.Headers = withoutHeader(request.Headers, "Content-Type")
	case getWithData && (len(dataParts) > 0 || len(urlEncoded) > 0):
		query := strings.Join(dataParts, "&")
		for _, field := range urlEncoded {
			if query != "" {
				query += "&"
			}
			query += url.QueryEscape(field.Name) + "=" + url.QueryEscape(field.Value)
		}
		separator := "?"
		if strings.Contains(request.URL, "?") {
			separator = "&"
		}
		request.URL += separator + query
	case len(urlEncoded) > 0 && len(dataParts) == 0:
		request.Body = domain.Body{Type: domain.BodyFormURLEncoded, Form: urlEncoded}
		request.Headers = withoutHeader(request.Headers, "Content-Type")
	case len(dataParts) > 0:
		data := strings.Join(dataParts, "&")
		switch {
		case isJSON || strings.Contains(contentType, "json"):
			request.Body = domain.Body{Type: domain.BodyJSON, Text: data}
			if isJSON && contentType == "" {
				request.Headers = append(request.Headers, domain.KeyValue{Name: "Content-Type", Value: "application/json"})
			}
		case strings.Contains(contentType, "xml"):
			request.Body = domain.Body{Type: domain.BodyXML, Text: data}
		case contentType == "" || strings.Contains(contentType, "x-www-form-urlencoded"):
			if fields, ok := formFieldsOf(data); ok {
				request.Body = domain.Body{Type: domain.BodyFormURLEncoded, Form: fields}
				request.Headers = withoutHeader(request.Headers, "Content-Type")
			} else {
				request.Body = domain.Body{Type: domain.BodyText, Text: data}
			}
		default:
			request.Body = domain.Body{Type: domain.BodyText, Text: data}
		}
	}
	if method == "" {
		method = "GET"
		if request.Body.Type != domain.BodyNone {
			method = "POST"
		}
	}
	request.Method = method
	if authorization := headerValue(request.Headers, "Authorization"); authorization != "" {
		if token, found := strings.CutPrefix(authorization, "Bearer "); found {
			request.Auth = domain.Auth{Mode: domain.AuthBearer, Bearer: &domain.BearerAuth{Token: token}}
			request.Headers = withoutHeader(request.Headers, "Authorization")
		} else if encoded, found := strings.CutPrefix(authorization, "Basic "); found {
			if decoded, err := base64.StdEncoding.DecodeString(encoded); err == nil {
				username, password, _ := strings.Cut(string(decoded), ":")
				request.Auth = domain.Auth{Mode: domain.AuthBasic, Basic: &domain.BasicAuth{Username: username, Password: password}}
				request.Headers = withoutHeader(request.Headers, "Authorization")
			}
		}
	}
	request.URL = shellVariables(request.URL)
	for index := range request.Headers {
		request.Headers[index].Value = shellVariables(request.Headers[index].Value)
	}
	request.Body.Text = shellVariables(request.Body.Text)
	for index := range request.Body.Form {
		request.Body.Form[index].Value = shellVariables(request.Body.Form[index].Value)
	}
	if request.Auth.Basic != nil {
		request.Auth.Basic.Username = shellVariables(request.Auth.Basic.Username)
		request.Auth.Basic.Password = shellVariables(request.Auth.Basic.Password)
	}
	if request.Auth.Bearer != nil {
		request.Auth.Bearer.Token = shellVariables(request.Auth.Bearer.Token)
	}
	request.Parameters = queryParameters(request.URL)
	request.Name = nameFromURL(request.URL)
	return request, nil
}

var shellVariablePattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// shellVariables turns $NAME and ${NAME} into {{NAME}}.
func shellVariables(text string) string {
	return shellVariablePattern.ReplaceAllStringFunc(text, func(match string) string {
		name := strings.Trim(strings.TrimPrefix(match, "$"), "{}")
		return "{{" + name + "}}"
	})
}

func headerValue(headers []domain.KeyValue, name string) string {
	for _, header := range headers {
		if strings.EqualFold(header.Name, name) {
			return header.Value
		}
	}
	return ""
}

func withoutHeader(headers []domain.KeyValue, name string) []domain.KeyValue {
	kept := []domain.KeyValue{}
	for _, header := range headers {
		if !strings.EqualFold(header.Name, name) {
			kept = append(kept, header)
		}
	}
	return kept
}

func formFieldsOf(data string) ([]domain.FormField, bool) {
	if strings.ContainsAny(data, "{}[]\n") || !strings.Contains(data, "=") {
		return nil, false
	}
	fields := []domain.FormField{}
	for _, pair := range strings.Split(data, "&") {
		name, value, _ := strings.Cut(pair, "=")
		decodedName, errName := url.QueryUnescape(name)
		decodedValue, errValue := url.QueryUnescape(value)
		if errName != nil || errValue != nil {
			return nil, false
		}
		fields = append(fields, domain.FormField{KeyValue: domain.KeyValue{Name: decodedName, Value: decodedValue}, Kind: domain.FieldText})
	}
	return fields, true
}

// queryParameters lists the query string of a URL as parameter rows.
func queryParameters(address string) []domain.Parameter {
	parameters := []domain.Parameter{}
	_, query, found := strings.Cut(address, "?")
	if !found {
		return parameters
	}
	if index := strings.Index(query, "#"); index >= 0 {
		query = query[:index]
	}
	for _, pair := range strings.Split(query, "&") {
		if pair == "" {
			continue
		}
		name, value, _ := strings.Cut(pair, "=")
		if decoded, err := url.QueryUnescape(name); err == nil {
			name = decoded
		}
		if decoded, err := url.QueryUnescape(value); err == nil {
			value = decoded
		}
		parameters = append(parameters, domain.Parameter{KeyValue: domain.KeyValue{Name: name, Value: value}, Kind: domain.ParameterQuery})
	}
	return parameters
}

// nameFromURL names a request after the last part of its path.
func nameFromURL(address string) string {
	path := address
	if index := strings.Index(path, "://"); index >= 0 {
		path = path[index+3:]
	}
	if index := strings.IndexAny(path, "?#"); index >= 0 {
		path = path[:index]
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for index := len(parts) - 1; index >= 0; index-- {
		if parts[index] != "" && !strings.HasPrefix(parts[index], "{{") {
			return parts[index]
		}
	}
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}
	return "New request"
}

// shellWords splits a command the way a POSIX shell would: quotes,
// escapes and line continuations.
func shellWords(command string) ([]string, error) {
	command = strings.ReplaceAll(command, "\\\r\n", " ")
	command = strings.ReplaceAll(command, "\\\n", " ")
	words := []string{}
	var builder strings.Builder
	inWord := false
	for index := 0; index < len(command); index++ {
		character := command[index]
		switch {
		case character == '\'':
			end := strings.IndexByte(command[index+1:], '\'')
			if end < 0 {
				return nil, errors.New("a quote is not closed")
			}
			builder.WriteString(command[index+1 : index+1+end])
			index += end + 1
			inWord = true
		case character == '$' && index+1 < len(command) && command[index+1] == '\'':
			// ANSI-C quoting: $'...' with backslash escapes.
			index += 2
			for ; index < len(command) && command[index] != '\''; index++ {
				if command[index] == '\\' && index+1 < len(command) {
					index++
					switch command[index] {
					case 'n':
						builder.WriteByte('\n')
					case 't':
						builder.WriteByte('\t')
					case 'r':
						builder.WriteByte('\r')
					default:
						builder.WriteByte(command[index])
					}
					continue
				}
				builder.WriteByte(command[index])
			}
			inWord = true
		case character == '"':
			index++
			for ; index < len(command) && command[index] != '"'; index++ {
				if command[index] == '\\' && index+1 < len(command) && strings.IndexByte("\"\\$`", command[index+1]) >= 0 {
					index++
				}
				builder.WriteByte(command[index])
			}
			if index >= len(command) {
				return nil, errors.New("a quote is not closed")
			}
			inWord = true
		case character == '\\' && index+1 < len(command):
			index++
			builder.WriteByte(command[index])
			inWord = true
		case character == ' ' || character == '\t' || character == '\n' || character == '\r':
			if inWord {
				words = append(words, builder.String())
				builder.Reset()
				inWord = false
			}
		default:
			builder.WriteByte(character)
			inWord = true
		}
	}
	if inWord {
		words = append(words, builder.String())
	}
	return words, nil
}
