package sending

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/failures"
	"rivet/src/shared/signing"
	"rivet/src/shared/transport"
)

// effectiveAuth resolves "inherit": the nearest folder that sets auth, then
// the collection, else none. It returns where the auth comes from.
func effectiveAuth(request domain.Request, context RequestContext) (domain.Auth, string) {
	if request.Auth.Mode != "" && request.Auth.Mode != domain.AuthInherit {
		return request.Auth, "request"
	}
	for index := len(context.Folders) - 1; index >= 0; index-- {
		folder := context.Folders[index]
		if folder.Defaults.Auth.Mode != "" && folder.Defaults.Auth.Mode != domain.AuthInherit {
			return folder.Defaults.Auth, "folder " + folder.Name
		}
	}
	if mode := context.Collection.Defaults.Auth.Mode; mode != "" && mode != domain.AuthInherit {
		return context.Collection.Defaults.Auth, "collection " + context.Collection.Name
	}
	return domain.Auth{Mode: domain.AuthNone}, ""
}

// InheritedAuth tells the Auth tab what "Inherit" would use.
type InheritedAuth struct {
	Mode   domain.AuthMode `json:"mode"`
	Source string          `json:"source"`
}

// fillAuth fills the variables of every auth field.
func fillAuth(auth domain.Auth, fill func(string) string) domain.Auth {
	filled := auth
	fillPair := func(credentials *domain.BasicAuth) *domain.BasicAuth {
		if credentials == nil {
			return &domain.BasicAuth{}
		}
		return &domain.BasicAuth{Username: fill(credentials.Username), Password: fill(credentials.Password)}
	}
	switch auth.Mode {
	case domain.AuthBasic:
		filled.Basic = fillPair(auth.Basic)
	case domain.AuthDigest:
		filled.Digest = fillPair(auth.Digest)
	case domain.AuthWSSE:
		filled.WSSE = fillPair(auth.WSSE)
	case domain.AuthBearer:
		token := ""
		if auth.Bearer != nil {
			token = auth.Bearer.Token
		}
		filled.Bearer = &domain.BearerAuth{Token: fill(token)}
	case domain.AuthAPIKey:
		apiKey := domain.APIKeyAuth{Placement: domain.PlacementHeader}
		if auth.APIKey != nil {
			apiKey = *auth.APIKey
		}
		apiKey.Key, apiKey.Value = fill(apiKey.Key), fill(apiKey.Value)
		filled.APIKey = &apiKey
	case domain.AuthAWS:
		aws := domain.AWSAuth{}
		if auth.AWS != nil {
			aws = *auth.AWS
		}
		aws.AccessKeyID, aws.SecretAccessKey, aws.SessionToken = fill(aws.AccessKeyID), fill(aws.SecretAccessKey), fill(aws.SessionToken)
		aws.Service, aws.Region, aws.ProfileName = fill(aws.Service), fill(aws.Region), fill(aws.ProfileName)
		filled.AWS = &aws
	case domain.AuthNTLM:
		ntlm := domain.NTLMAuth{}
		if auth.NTLM != nil {
			ntlm = *auth.NTLM
		}
		ntlm.Username, ntlm.Password, ntlm.Domain = fill(ntlm.Username), fill(ntlm.Password), fill(ntlm.Domain)
		filled.NTLM = &ntlm
	case domain.AuthOAuth2:
		if auth.OAuth2 != nil {
			oauth := *auth.OAuth2
			for _, field := range []*string{&oauth.CallbackURL, &oauth.AuthorizationURL, &oauth.AccessTokenURL, &oauth.RefreshTokenURL,
				&oauth.ClientID, &oauth.ClientSecret, &oauth.Scope, &oauth.State, &oauth.Username, &oauth.Password, &oauth.TokenHeaderPrefix, &oauth.TokenQueryKey} {
				*field = fill(*field)
			}
			oauth.AdditionalParameters = domain.OAuth2Parameters{
				Authorization: fillParameters(oauth.AdditionalParameters.Authorization, fill),
				Token:         fillParameters(oauth.AdditionalParameters.Token, fill),
				Refresh:       fillParameters(oauth.AdditionalParameters.Refresh, fill),
			}
			filled.OAuth2 = &oauth
		}
	}
	return filled
}

func fillParameters(parameters []domain.OAuth2Parameter, fill func(string) string) []domain.OAuth2Parameter {
	filled := make([]domain.OAuth2Parameter, len(parameters))
	for index, parameter := range parameters {
		parameter.Name, parameter.Value = fill(parameter.Name), fill(parameter.Value)
		filled[index] = parameter
	}
	return filled
}

// appliedAuth is what an auth mode adds to a request.
type appliedAuth struct {
	headers   []SourcedHeader
	url       string
	handshake func(response *http.Response, body []byte) ([]domain.Header, bool, error)
	exchanges []domain.Exchange
	// sign runs last, once the body and headers are final (AWS).
	sign func(method string, address string, headers []domain.Header, body []byte) ([]domain.Header, error)
}

// applyAuth applies an auth mode whose fields are filled.
func (service *Service) applyAuth(ctx context.Context, execution Execution, auth domain.Auth, address string, method string, configuration transport.Configuration) (appliedAuth, error) {
	applied := appliedAuth{url: address}
	add := func(header domain.Header) {
		applied.headers = append(applied.headers, SourcedHeader{Name: header.Name, Value: header.Value, Source: sourceAuth})
	}
	switch auth.Mode {
	case domain.AuthBasic:
		add(signing.Basic(auth.Basic.Username, auth.Basic.Password))
	case domain.AuthBearer:
		if auth.Bearer.Token != "" {
			add(signing.Bearer(auth.Bearer.Token))
		}
	case domain.AuthAPIKey:
		if auth.APIKey.Key == "" {
			break
		}
		if auth.APIKey.Placement == domain.PlacementQuery {
			applied.url = signing.AddQuery(address, auth.APIKey.Key, auth.APIKey.Value)
		} else {
			add(domain.Header{Name: auth.APIKey.Key, Value: auth.APIKey.Value})
		}
	case domain.AuthWSSE:
		add(signing.WSSE(auth.WSSE.Username, auth.WSSE.Password, time.Now()))
	case domain.AuthDigest:
		credentials := *auth.Digest
		count := 0
		applied.handshake = func(response *http.Response, _ []byte) ([]domain.Header, bool, error) {
			challenge, ok := signing.ParseDigestChallenge(response.Header.Get("WWW-Authenticate"))
			if !ok {
				return nil, false, nil
			}
			count++
			uri := response.Request.URL.RequestURI()
			return []domain.Header{signing.DigestAuthorization(challenge, credentials.Username, credentials.Password, method, uri, signing.ClientNonce(), count)}, true, nil
		}
	case domain.AuthNTLM:
		credentials := *auth.NTLM
		negotiate, err := signing.NTLMNegotiate(credentials.Domain)
		if err != nil {
			return applied, failures.Wrap(failures.KindAuthFailed, err.Error(), err)
		}
		add(negotiate)
		applied.handshake = func(response *http.Response, _ []byte) ([]domain.Header, bool, error) {
			header, ok, err := signing.NTLMAuthenticate(strings.Join(response.Header.Values("WWW-Authenticate"), ", "), credentials.Username, credentials.Password, credentials.Domain)
			if err != nil || !ok {
				return nil, false, err
			}
			return []domain.Header{header}, true, nil
		}
	case domain.AuthAWS:
		aws := *auth.AWS
		credentials := signing.AWSCredentials{AccessKeyID: aws.AccessKeyID, SecretAccessKey: aws.SecretAccessKey, SessionToken: aws.SessionToken}
		if aws.ProfileName != "" && aws.AccessKeyID == "" {
			profile, err := signing.AWSProfile(service.dependencies.Home, aws.ProfileName)
			if err != nil {
				return applied, failures.Wrap(failures.KindAuthFailed, err.Error(), err)
			}
			credentials = profile
		}
		applied.sign = func(method string, address string, headers []domain.Header, body []byte) ([]domain.Header, error) {
			return signing.AWSSign(method, address, headers, body, credentials, aws.Service, aws.Region, time.Now())
		}
	case domain.AuthOAuth2:
		if auth.OAuth2 == nil {
			break
		}
		oauth := *auth.OAuth2
		do := func(ctx context.Context, request transport.Request) (transport.Outcome, error) {
			return service.dependencies.Client.Do(ctx, configuration, request)
		}
		var ask func(context.Context, string, string) (string, error)
		if execution.Interactive {
			ask = service.askText
		}
		token, exchanges, err := service.dependencies.OAuth.Obtain(ctx, execution.CollectionIdentifier, oauth, do, ask, false)
		applied.exchanges = exchanges
		if err != nil {
			return applied, err
		}
		if token == "" {
			break
		}
		if oauth.TokenPlacement == "url" {
			key := oauth.TokenQueryKey
			if key == "" {
				key = "access_token"
			}
			applied.url = signing.AddQuery(address, key, token)
		} else {
			value := token
			if prefix := strings.TrimSpace(oauth.TokenHeaderPrefix); prefix != "" {
				value = prefix + " " + token
			}
			add(domain.Header{Name: "Authorization", Value: value})
		}
	}
	return applied, nil
}

// askText asks the user for one line of text, such as the address an
// OAuth provider sent them to.
func (service *Service) askText(ctx context.Context, title string, message string) (string, error) {
	answer, err := service.dependencies.Prompts.Ask(ctx, domain.PromptRequestedEvent{Kind: "text", Title: title, Message: message, Questions: []string{"Address"}})
	if err != nil {
		return "", err
	}
	return answer.Values["Address"], nil
}

// readAll reads a body source, for signing.
func readAll(source transport.BodySource) ([]byte, error) {
	if source == nil {
		return nil, nil
	}
	reader, _, err := source()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

func hostAndPort(address string) (string, int) {
	parsed, err := url.Parse(address)
	if err != nil {
		return "", 0
	}
	port := 443
	if parsed.Scheme == "http" {
		port = 80
	}
	if parsed.Port() != "" {
		port = atoi(parsed.Port())
	}
	return parsed.Hostname(), port
}
