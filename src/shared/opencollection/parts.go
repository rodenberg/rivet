package opencollection

import (
	"strings"

	"go.yaml.in/yaml/v3"

	"rivet/src/domain"
)

// Script types used in the files.
const (
	scriptBeforeRequest = "before-request"
	scriptAfterResponse = "after-response"
	scriptTests         = "tests"
)

func readKeyValues(mapping *yaml.Node, key string) []domain.KeyValue {
	rows := []domain.KeyValue{}
	for _, item := range items(mapping, key) {
		rows = append(rows, readKeyValue(item))
	}
	return rows
}

func readKeyValue(item *yaml.Node) domain.KeyValue {
	return domain.KeyValue{
		Name:        textAt(item, "name"),
		Value:       textAt(item, "value"),
		Description: textAt(item, "description"),
		Disabled:    readDisabled(item),
	}
}

// readDisabled accepts both "disabled: true" and Bruno's older "enabled: false".
func readDisabled(item *yaml.Node) bool {
	if get(item, "disabled") != nil {
		return boolAt(item, "disabled", false)
	}
	return !boolAt(item, "enabled", true)
}

func writeKeyValue(item *yaml.Node, row domain.KeyValue) {
	set(item, "name", stringNode(row.Name))
	set(item, "value", stringNode(row.Value))
	setText(item, "description", row.Description)
	remove(item, "enabled")
	setBool(item, "disabled", row.Disabled, false)
}

func nameOf(node *yaml.Node) string {
	return textAt(node, "name")
}

func writeKeyValues(mapping *yaml.Node, key string, rows []domain.KeyValue) {
	setItems(mapping, key, len(rows), func(index int) string { return rows[index].Name }, nameOf, func(index int, item *yaml.Node) {
		writeKeyValue(item, rows[index])
	})
}

func readParameters(mapping *yaml.Node) []domain.Parameter {
	parameters := []domain.Parameter{}
	for _, item := range items(mapping, "params") {
		kind := domain.ParameterKind(textAt(item, "type"))
		if kind != domain.ParameterPath {
			kind = domain.ParameterQuery
		}
		parameters = append(parameters, domain.Parameter{KeyValue: readKeyValue(item), Kind: kind})
	}
	return parameters
}

func writeParameters(mapping *yaml.Node, parameters []domain.Parameter) {
	identity := func(index int) string { return string(parameters[index].Kind) + ":" + parameters[index].Name }
	oldIdentity := func(node *yaml.Node) string {
		kind := textAt(node, "type")
		if kind == "" {
			kind = string(domain.ParameterQuery)
		}
		return kind + ":" + nameOf(node)
	}
	setItems(mapping, "params", len(parameters), identity, oldIdentity, func(index int, item *yaml.Node) {
		parameter := parameters[index]
		set(item, "name", stringNode(parameter.Name))
		set(item, "value", stringNode(parameter.Value))
		set(item, "type", stringNode(string(parameter.Kind)))
		setText(item, "description", parameter.Description)
		remove(item, "enabled")
		setBool(item, "disabled", parameter.Disabled, false)
	})
}

// readAuth reads "auth: inherit" or an auth object.
func readAuth(node *yaml.Node) domain.Auth {
	if node == nil {
		return domain.Auth{Mode: domain.AuthInherit}
	}
	if node.Kind == yaml.ScalarNode {
		mode := domain.AuthMode(strings.TrimSpace(node.Value))
		if mode == "" {
			mode = domain.AuthInherit
		}
		return domain.Auth{Mode: mode}
	}
	mode := domain.AuthMode(textAt(node, "type"))
	auth := domain.Auth{Mode: mode}
	switch mode {
	case domain.AuthBasic:
		auth.Basic = &domain.BasicAuth{Username: textAt(node, "username"), Password: textAt(node, "password")}
	case domain.AuthDigest:
		auth.Digest = &domain.BasicAuth{Username: textAt(node, "username"), Password: textAt(node, "password")}
	case domain.AuthWSSE:
		auth.WSSE = &domain.BasicAuth{Username: textAt(node, "username"), Password: textAt(node, "password")}
	case domain.AuthBearer:
		auth.Bearer = &domain.BearerAuth{Token: textAt(node, "token")}
	case domain.AuthAPIKey:
		placement := textAt(node, "placement")
		if placement != domain.PlacementQuery {
			placement = domain.PlacementHeader
		}
		auth.APIKey = &domain.APIKeyAuth{Key: textAt(node, "key"), Value: textAt(node, "value"), Placement: placement}
	case domain.AuthAWS:
		auth.AWS = &domain.AWSAuth{
			AccessKeyID: textAt(node, "accessKeyId"), SecretAccessKey: textAt(node, "secretAccessKey"),
			SessionToken: textAt(node, "sessionToken"), Service: textAt(node, "service"),
			Region: textAt(node, "region"), ProfileName: textAt(node, "profileName"),
		}
	case domain.AuthNTLM:
		auth.NTLM = &domain.NTLMAuth{Username: textAt(node, "username"), Password: textAt(node, "password"), Domain: textAt(node, "domain")}
	case domain.AuthOAuth2:
		auth.OAuth2 = readOAuth2(node)
	case "":
		auth.Mode = domain.AuthInherit
	}
	return auth
}

func readOAuth2(node *yaml.Node) *domain.OAuth2Auth {
	grant := textAt(node, "flow")
	if grant == "" {
		grant = textAt(node, "grantType")
	}
	if grant == "" {
		grant = domain.GrantClientCredentials
	}
	oauth := &domain.OAuth2Auth{
		GrantType:            grant,
		CallbackURL:          textAt(node, "callbackUrl"),
		AuthorizationURL:     textAt(node, "authorizationUrl"),
		AccessTokenURL:       textAt(node, "accessTokenUrl"),
		RefreshTokenURL:      textAt(node, "refreshTokenUrl"),
		ClientID:             textAt(node, "clientId"),
		ClientSecret:         textAt(node, "clientSecret"),
		Scope:                textAt(node, "scope"),
		State:                textAt(node, "state"),
		UsePKCE:              boolAt(node, "pkce", false),
		Username:             textAt(node, "username"),
		Password:             textAt(node, "password"),
		CredentialsPlacement: defaultText(textAt(node, "credentialsPlacement"), "body"),
		TokenIdentifier:      defaultText(textAt(node, "tokenId"), "credentials"),
		TokenSource:          defaultText(textAt(node, "tokenSource"), "access_token"),
		TokenPlacement:       defaultText(textAt(node, "tokenPlacement"), "header"),
		TokenHeaderPrefix:    textAt(node, "tokenHeaderPrefix"),
		TokenQueryKey:        defaultText(textAt(node, "tokenQueryKey"), "access_token"),
		AutoFetch:            boolAt(node, "autoFetchToken", true),
		AutoRefresh:          boolAt(node, "autoRefreshToken", false),
	}
	if get(node, "tokenHeaderPrefix") == nil {
		oauth.TokenHeaderPrefix = "Bearer"
	}
	parameters := get(node, "additionalParameters")
	oauth.AdditionalParameters = domain.OAuth2Parameters{
		Authorization: readOAuth2Parameters(parameters, "authorization"),
		Token:         readOAuth2Parameters(parameters, "token"),
		Refresh:       readOAuth2Parameters(parameters, "refresh"),
	}
	return oauth
}

func readOAuth2Parameters(mapping *yaml.Node, key string) []domain.OAuth2Parameter {
	parameters := []domain.OAuth2Parameter{}
	for _, item := range items(mapping, key) {
		parameters = append(parameters, domain.OAuth2Parameter{
			Name: textAt(item, "name"), Value: textAt(item, "value"),
			SendIn: defaultText(textAt(item, "sendIn"), "body"), Disabled: readDisabled(item),
		})
	}
	return parameters
}

func defaultText(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// writeAuth writes the auth under key: the word inherit, or an object.
func writeAuth(mapping *yaml.Node, key string, auth domain.Auth) {
	if auth.Mode == "" || auth.Mode == domain.AuthInherit {
		set(mapping, key, stringNode(string(domain.AuthInherit)))
		return
	}
	node := get(mapping, key)
	if node == nil || node.Kind != yaml.MappingNode || textAt(node, "type") != string(auth.Mode) {
		node = newMapping()
	}
	set(node, "type", stringNode(string(auth.Mode)))
	switch auth.Mode {
	case domain.AuthBasic:
		writeCredentials(node, auth.Basic)
	case domain.AuthDigest:
		writeCredentials(node, auth.Digest)
	case domain.AuthWSSE:
		writeCredentials(node, auth.WSSE)
	case domain.AuthBearer:
		token := ""
		if auth.Bearer != nil {
			token = auth.Bearer.Token
		}
		set(node, "token", stringNode(token))
	case domain.AuthAPIKey:
		apiKey := auth.APIKey
		if apiKey == nil {
			apiKey = &domain.APIKeyAuth{Placement: domain.PlacementHeader}
		}
		set(node, "key", stringNode(apiKey.Key))
		set(node, "value", stringNode(apiKey.Value))
		set(node, "placement", stringNode(defaultText(apiKey.Placement, domain.PlacementHeader)))
	case domain.AuthAWS:
		aws := auth.AWS
		if aws == nil {
			aws = &domain.AWSAuth{}
		}
		set(node, "accessKeyId", stringNode(aws.AccessKeyID))
		set(node, "secretAccessKey", stringNode(aws.SecretAccessKey))
		setText(node, "sessionToken", aws.SessionToken)
		set(node, "service", stringNode(aws.Service))
		set(node, "region", stringNode(aws.Region))
		setText(node, "profileName", aws.ProfileName)
	case domain.AuthNTLM:
		ntlm := auth.NTLM
		if ntlm == nil {
			ntlm = &domain.NTLMAuth{}
		}
		set(node, "username", stringNode(ntlm.Username))
		set(node, "password", stringNode(ntlm.Password))
		setText(node, "domain", ntlm.Domain)
	case domain.AuthOAuth2:
		writeOAuth2(node, auth.OAuth2)
	}
	set(mapping, key, node)
}

func writeCredentials(node *yaml.Node, credentials *domain.BasicAuth) {
	if credentials == nil {
		credentials = &domain.BasicAuth{}
	}
	set(node, "username", stringNode(credentials.Username))
	set(node, "password", stringNode(credentials.Password))
}

func writeOAuth2(node *yaml.Node, oauth *domain.OAuth2Auth) {
	if oauth == nil {
		oauth = &domain.OAuth2Auth{GrantType: domain.GrantClientCredentials}
	}
	remove(node, "grantType")
	set(node, "flow", stringNode(oauth.GrantType))
	setText(node, "authorizationUrl", oauth.AuthorizationURL)
	setText(node, "callbackUrl", oauth.CallbackURL)
	set(node, "accessTokenUrl", stringNode(oauth.AccessTokenURL))
	setText(node, "refreshTokenUrl", oauth.RefreshTokenURL)
	set(node, "clientId", stringNode(oauth.ClientID))
	setText(node, "clientSecret", oauth.ClientSecret)
	setText(node, "scope", oauth.Scope)
	setText(node, "state", oauth.State)
	setBool(node, "pkce", oauth.UsePKCE, false)
	setText(node, "username", oauth.Username)
	setText(node, "password", oauth.Password)
	setDefaultText(node, "credentialsPlacement", oauth.CredentialsPlacement, "body")
	setDefaultText(node, "tokenId", oauth.TokenIdentifier, "credentials")
	setDefaultText(node, "tokenSource", oauth.TokenSource, "access_token")
	setDefaultText(node, "tokenPlacement", oauth.TokenPlacement, "header")
	if oauth.TokenHeaderPrefix == "Bearer" {
		remove(node, "tokenHeaderPrefix")
	} else {
		set(node, "tokenHeaderPrefix", stringNode(oauth.TokenHeaderPrefix))
	}
	setDefaultText(node, "tokenQueryKey", oauth.TokenQueryKey, "access_token")
	setBool(node, "autoFetchToken", oauth.AutoFetch, true)
	setBool(node, "autoRefreshToken", oauth.AutoRefresh, false)
	parameters := child(node, "additionalParameters")
	writeOAuth2Parameters(parameters, "authorization", oauth.AdditionalParameters.Authorization)
	writeOAuth2Parameters(parameters, "token", oauth.AdditionalParameters.Token)
	writeOAuth2Parameters(parameters, "refresh", oauth.AdditionalParameters.Refresh)
	pruneEmpty(node, "additionalParameters")
}

func setDefaultText(node *yaml.Node, key string, value string, fallback string) {
	if value == "" || value == fallback {
		remove(node, key)
		return
	}
	set(node, key, stringNode(value))
}

func writeOAuth2Parameters(mapping *yaml.Node, key string, parameters []domain.OAuth2Parameter) {
	setItems(mapping, key, len(parameters), func(index int) string { return parameters[index].Name }, nameOf, func(index int, item *yaml.Node) {
		parameter := parameters[index]
		set(item, "name", stringNode(parameter.Name))
		set(item, "value", stringNode(parameter.Value))
		set(item, "sendIn", stringNode(defaultText(parameter.SendIn, "body")))
		setBool(item, "disabled", parameter.Disabled, false)
	})
}

// readRuntime reads variables, scripts and assertions from a "runtime"
// block, the place both requests and folders keep them.
func readRuntime(runtime *yaml.Node) (domain.Variables, domain.Scripts, []domain.Assertion) {
	variables := domain.Variables{BeforeRequest: []domain.Variable{}, FromResponse: []domain.Variable{}}
	for _, item := range items(runtime, "variables") {
		variables.BeforeRequest = append(variables.BeforeRequest, readVariable(item, textAt(item, "value")))
	}
	for _, item := range items(runtime, "actions") {
		if textAt(item, "type") != "set-variable" {
			continue
		}
		variable := get(item, "variable")
		expression := textAt(get(item, "selector"), "expression")
		row := readVariable(variable, expression)
		row.Disabled = readDisabled(item)
		row.Local = textAt(variable, "scope") == "request"
		variables.FromResponse = append(variables.FromResponse, row)
	}
	scripts := domain.Scripts{}
	for _, item := range items(runtime, "scripts") {
		switch textAt(item, "type") {
		case scriptBeforeRequest:
			scripts.BeforeRequest = textAt(item, "code")
		case scriptAfterResponse:
			scripts.AfterResponse = textAt(item, "code")
		case scriptTests:
			scripts.Tests = textAt(item, "code")
		}
	}
	assertions := []domain.Assertion{}
	for _, item := range items(runtime, "assertions") {
		assertions = append(assertions, domain.Assertion{
			Expression: textAt(item, "expression"), Operator: textAt(item, "operator"),
			Value: textAt(item, "value"), Disabled: readDisabled(item),
		})
	}
	return variables, scripts, assertions
}

func readVariable(item *yaml.Node, value string) domain.Variable {
	valueType := domain.ValueType(textAt(item, "type"))
	if valueType == "" {
		valueType = domain.ValueString
	}
	return domain.Variable{Name: textAt(item, "name"), Value: value, Type: valueType, Disabled: readDisabled(item), Local: boolAt(item, "local", false)}
}

// writeRuntime writes variables, scripts and assertions into a "runtime"
// block, and removes the block when it ends up empty.
func writeRuntime(mapping *yaml.Node, variables domain.Variables, scripts domain.Scripts, assertions []domain.Assertion) {
	runtime := child(mapping, "runtime")
	before := variables.BeforeRequest
	setItems(runtime, "variables", len(before), func(index int) string { return before[index].Name }, nameOf, func(index int, item *yaml.Node) {
		variable := before[index]
		set(item, "name", stringNode(variable.Name))
		set(item, "value", stringNode(variable.Value))
		if variable.Type == "" || variable.Type == domain.ValueString {
			remove(item, "type")
		} else {
			set(item, "type", stringNode(string(variable.Type)))
		}
		setBool(item, "local", variable.Local, false)
		remove(item, "enabled")
		setBool(item, "disabled", variable.Disabled, false)
	})
	writeActions(runtime, variables.FromResponse)
	writeScripts(runtime, scripts)
	setItems(runtime, "assertions", len(assertions), func(index int) string { return assertions[index].Expression }, func(node *yaml.Node) string { return textAt(node, "expression") }, func(index int, item *yaml.Node) {
		assertion := assertions[index]
		set(item, "expression", stringNode(assertion.Expression))
		set(item, "operator", stringNode(assertion.Operator))
		setText(item, "value", assertion.Value)
		remove(item, "enabled")
		setBool(item, "disabled", assertion.Disabled, false)
	})
	pruneEmpty(mapping, "runtime")
}

// writeActions keeps actions other than set-variable untouched.
func writeActions(runtime *yaml.Node, fromResponse []domain.Variable) {
	others := []*yaml.Node{}
	old := []*yaml.Node{}
	for _, item := range items(runtime, "actions") {
		if textAt(item, "type") == "set-variable" {
			old = append(old, item)
		} else {
			others = append(others, item)
		}
	}
	sequence := newSequence()
	sequence.Content = append(sequence.Content, others...)
	used := make([]bool, len(old))
	oldIdentity := func(node *yaml.Node) string { return textAt(get(node, "variable"), "name") }
	for index, variable := range fromResponse {
		item := reuse(old, used, index, variable.Name, oldIdentity)
		set(item, "type", stringNode("set-variable"))
		set(item, "phase", stringNode(scriptAfterResponse))
		selector := child(item, "selector")
		set(selector, "expression", stringNode(variable.Value))
		if get(selector, "method") == nil {
			set(selector, "method", stringNode("jsonq"))
		}
		target := child(item, "variable")
		set(target, "name", stringNode(variable.Name))
		scope := "runtime"
		if variable.Local {
			scope = "request"
		}
		set(target, "scope", stringNode(scope))
		remove(item, "enabled")
		setBool(item, "disabled", variable.Disabled, false)
		sequence.Content = append(sequence.Content, item)
	}
	if len(sequence.Content) == 0 {
		remove(runtime, "actions")
		return
	}
	set(runtime, "actions", sequence)
}

func writeScripts(runtime *yaml.Node, scripts domain.Scripts) {
	type entry struct{ kind, code string }
	entries := []entry{}
	for _, candidate := range []entry{{scriptBeforeRequest, scripts.BeforeRequest}, {scriptAfterResponse, scripts.AfterResponse}, {scriptTests, scripts.Tests}} {
		if strings.TrimSpace(candidate.code) != "" {
			entries = append(entries, candidate)
		}
	}
	setItems(runtime, "scripts", len(entries), func(index int) string { return entries[index].kind }, func(node *yaml.Node) string { return textAt(node, "type") }, func(index int, item *yaml.Node) {
		set(item, "type", stringNode(entries[index].kind))
		set(item, "code", stringNode(entries[index].code))
	})
}
