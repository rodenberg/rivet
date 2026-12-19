// Package oauth runs the OAuth 2.0 flows (client credentials, password,
// authorization code with PKCE) and keeps the tokens: the tokens in the
// Keychain, what is known about them in the database. Token requests go
// through the same transport as everything else, so they appear in the
// Timeline.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/secrets"
	"rivet/src/shared/signing"
	"rivet/src/shared/transport"
)

// Exchange labels of token requests in the Timeline.
const (
	LabelToken   = "oauth-token"
	LabelRefresh = "oauth-refresh"
)

// expirySlack refreshes a token a little before it really expires.
const expirySlack = 10 * time.Second

// Token is a cached token.
type Token struct {
	AccessToken  string         `json:"access_token"`
	RefreshToken string         `json:"refresh_token,omitempty"`
	IDToken      string         `json:"id_token,omitempty"`
	TokenType    string         `json:"token_type,omitempty"`
	Scope        string         `json:"scope,omitempty"`
	ExpiresAt    time.Time      `json:"expires_at,omitzero"`
	ObtainedAt   time.Time      `json:"obtained_at"`
	Raw          map[string]any `json:"raw,omitempty"`
}

// Expired tells whether the token needs a refresh.
func (token Token) Expired(now time.Time) bool {
	return !token.ExpiresAt.IsZero() && now.Add(expirySlack).After(token.ExpiresAt)
}

// TokenInfo describes a cached token for the token box, shortened.
type TokenInfo struct {
	Present         bool       `json:"present"`
	Preview         string     `json:"preview"`
	ExpiresAt       *time.Time `json:"expiresAt"`
	Expired         bool       `json:"expired"`
	HasRefreshToken bool       `json:"hasRefreshToken"`
	Scope           string     `json:"scope"`
	ObtainedAt      *time.Time `json:"obtainedAt"`
}

// Do sends a token request through the app's transport.
type Do func(ctx context.Context, request transport.Request) (transport.Outcome, error)

// Browser opens an address in the default browser.
type Browser func(address string) error

// Asker asks the user to paste the address the provider sent them to.
type Asker func(ctx context.Context, title string, message string) (string, error)

// Service is bound to the frontend as OAuth.
type Service struct {
	database  *sql.DB
	secrets   secrets.Store
	publisher eventbus.Publisher
	browser   Browser
	now       func() time.Time

	mutex sync.Mutex
	// fetching serialises fetches of one token, so parallel sends share it.
	fetching map[string]*sync.Mutex
}

// NewService returns the OAuth service.
func NewService(connection *sql.DB, secretStore secrets.Store, publisher eventbus.Publisher, browser Browser) *Service {
	return &Service{database: connection, secrets: secretStore, publisher: publisher, browser: browser, now: time.Now, fetching: map[string]*sync.Mutex{}}
}

func secretName(collectionIdentifier string, tokenIdentifier string) string {
	return "rivet.oauth." + collectionIdentifier + "." + tokenIdentifier
}

func tokenIdentifier(configuration *domain.OAuth2Auth) string {
	if configuration == nil || configuration.TokenIdentifier == "" {
		return "credentials"
	}
	return configuration.TokenIdentifier
}

// cached reads a token from the Keychain.
func (service *Service) cached(collectionIdentifier string, identifier string) (Token, bool) {
	value, found, err := service.secrets.Get(secretName(collectionIdentifier, identifier))
	if err != nil || !found {
		return Token{}, false
	}
	token := Token{}
	if err := json.Unmarshal([]byte(value), &token); err != nil || token.AccessToken == "" {
		return Token{}, false
	}
	return token, true
}

func (service *Service) store(collectionIdentifier string, identifier string, token Token) error {
	encoded, err := json.Marshal(token)
	if err != nil {
		return err
	}
	if err := service.secrets.Set(secretName(collectionIdentifier, identifier), string(encoded)); err != nil {
		return fmt.Errorf("saving the token in the Keychain: %w", err)
	}
	var expires any
	if !token.ExpiresAt.IsZero() {
		expires = database.FormatTime(token.ExpiresAt)
	}
	_, err = service.database.Exec(`INSERT INTO oauth_tokens (collection_identifier, token_identifier, token_type, scope, obtained_at, expires_at, has_refresh_token)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (collection_identifier, token_identifier) DO UPDATE SET token_type = excluded.token_type,
		scope = excluded.scope, obtained_at = excluded.obtained_at, expires_at = excluded.expires_at, has_refresh_token = excluded.has_refresh_token`,
		collectionIdentifier, identifier, token.TokenType, token.Scope, database.FormatTime(token.ObtainedAt), expires, token.RefreshToken != "")
	if err != nil {
		return err
	}
	service.publisher.Publish(domain.EventOAuthTokenChanged, domain.OAuthTokenChangedEvent{CollectionIdentifier: collectionIdentifier, TokenIdentifier: identifier})
	return nil
}

// Info describes a cached token, shortened.
func (service *Service) Info(collectionIdentifier string, identifier string) TokenInfo {
	token, found := service.cached(collectionIdentifier, identifier)
	if !found {
		return TokenInfo{}
	}
	info := TokenInfo{Present: true, Preview: shorten(token.AccessToken), HasRefreshToken: token.RefreshToken != "", Scope: token.Scope, Expired: token.Expired(service.now())}
	if !token.ExpiresAt.IsZero() {
		expires := token.ExpiresAt
		info.ExpiresAt = &expires
	}
	if !token.ObtainedAt.IsZero() {
		obtained := token.ObtainedAt
		info.ObtainedAt = &obtained
	}
	return info
}

// shortPreview is how much of a token the window shows.
const shortPreview = 20

func shorten(token string) string {
	if len(token) <= shortPreview {
		return token
	}
	return token[:shortPreview] + "…"
}

// Clear forgets a cached token.
func (service *Service) Clear(collectionIdentifier string, identifier string) error {
	_ = service.secrets.Delete(secretName(collectionIdentifier, identifier))
	if _, err := service.database.Exec(`DELETE FROM oauth_tokens WHERE collection_identifier = ? AND token_identifier = ?`, collectionIdentifier, identifier); err != nil {
		return err
	}
	service.publisher.Publish(domain.EventOAuthTokenChanged, domain.OAuthTokenChangedEvent{CollectionIdentifier: collectionIdentifier, TokenIdentifier: identifier})
	return nil
}

// CopyToken returns the cached access token, for the copy button.
func (service *Service) CopyToken(collectionIdentifier string, identifier string) string {
	token, _ := service.cached(collectionIdentifier, identifier)
	return token.AccessToken
}

// Credential reads "$oauth2.<id>.access_token" (or refresh_token,
// id_token, token_type, expires_at) for variables and scripts.
//
//wails:ignore
func (service *Service) Credential(collectionIdentifier string, reference string) (string, bool) {
	parts := strings.Split(strings.TrimPrefix(reference, "$oauth2."), ".")
	if len(parts) < 2 {
		return "", false
	}
	field := parts[len(parts)-1]
	identifier := strings.Join(parts[:len(parts)-1], ".")
	token, found := service.cached(collectionIdentifier, identifier)
	if !found {
		return "", false
	}
	switch field {
	case "access_token":
		return token.AccessToken, true
	case "refresh_token":
		return token.RefreshToken, token.RefreshToken != ""
	case "id_token":
		return token.IDToken, token.IDToken != ""
	case "token_type":
		return token.TokenType, true
	case "expires_at":
		return token.ExpiresAt.Format(time.RFC3339), !token.ExpiresAt.IsZero()
	}
	if value, ok := token.Raw[field]; ok {
		return fmt.Sprint(value), true
	}
	return "", false
}

// Result is a token for a send, and the exchanges obtaining it made.
type Result struct {
	Value     string
	Exchanges []domain.Exchange
}

// Obtain returns the token a request should carry: the cached one, a
// refreshed one, or a new one, as the configuration allows. The
// configuration's fields are already filled in.
//
//wails:ignore
func (service *Service) Obtain(ctx context.Context, collectionIdentifier string, configuration domain.OAuth2Auth, do Do, ask Asker, forceNew bool) (Result, error) {
	identifier := tokenIdentifier(&configuration)
	lock := service.lockFor(collectionIdentifier + "\x00" + identifier)
	lock.Lock()
	defer lock.Unlock()
	result := Result{}
	token, found := service.cached(collectionIdentifier, identifier)
	now := service.now()
	if found && !forceNew && !token.Expired(now) {
		result.Value = pick(token, configuration)
		return result, nil
	}
	if found && !forceNew && token.Expired(now) && configuration.AutoRefresh && token.RefreshToken != "" {
		refreshed, exchanges, err := service.refresh(ctx, configuration, token, do)
		result.Exchanges = append(result.Exchanges, exchanges...)
		if err == nil {
			if err := service.store(collectionIdentifier, identifier, refreshed); err != nil {
				return result, err
			}
			result.Value = pick(refreshed, configuration)
			return result, nil
		}
		if !configuration.AutoFetch {
			return result, err
		}
	}
	if found && !forceNew && !configuration.AutoFetch {
		// An expired token is still sent when fetching is off, as in Bruno.
		result.Value = pick(token, configuration)
		return result, nil
	}
	if !found && !forceNew && !configuration.AutoFetch {
		return result, nil
	}
	fetched, exchanges, err := service.fetch(ctx, configuration, do, ask)
	result.Exchanges = append(result.Exchanges, exchanges...)
	if err != nil {
		return result, err
	}
	if err := service.store(collectionIdentifier, identifier, fetched); err != nil {
		return result, err
	}
	result.Value = pick(fetched, configuration)
	return result, nil
}

// ResetToken forgets a token, for bru.resetOauth2Credential.
//
//wails:ignore
func (service *Service) ResetToken(collectionIdentifier string, identifier string) {
	_ = service.Clear(collectionIdentifier, identifier)
}

func (service *Service) lockFor(key string) *sync.Mutex {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	lock, found := service.fetching[key]
	if !found {
		lock = &sync.Mutex{}
		service.fetching[key] = lock
	}
	return lock
}

func pick(token Token, configuration domain.OAuth2Auth) string {
	if configuration.TokenSource == "id_token" && token.IDToken != "" {
		return token.IDToken
	}
	return token.AccessToken
}

// fetch runs the configured grant.
func (service *Service) fetch(ctx context.Context, configuration domain.OAuth2Auth, do Do, ask Asker) (Token, []domain.Exchange, error) {
	if strings.TrimSpace(configuration.AccessTokenURL) == "" {
		return Token{}, nil, failures.New(failures.KindAuthFailed, "The OAuth 2.0 settings have no access token URL.")
	}
	form := url.Values{}
	switch configuration.GrantType {
	case domain.GrantClientCredentials, "":
		form.Set("grant_type", "client_credentials")
	case domain.GrantPassword:
		form.Set("grant_type", "password")
		form.Set("username", configuration.Username)
		form.Set("password", configuration.Password)
	case domain.GrantAuthorizationCode:
		code, verifier, redirect, err := service.authorize(ctx, configuration, ask)
		if err != nil {
			return Token{}, nil, err
		}
		form.Set("grant_type", "authorization_code")
		form.Set("code", code)
		form.Set("redirect_uri", redirect)
		if verifier != "" {
			form.Set("code_verifier", verifier)
		}
	default:
		return Token{}, nil, failures.New(failures.KindNotSupported, "The grant type "+configuration.GrantType+" is not supported yet.")
	}
	if configuration.Scope != "" && configuration.GrantType != domain.GrantAuthorizationCode {
		form.Set("scope", configuration.Scope)
	}
	return service.tokenRequest(ctx, configuration, configuration.AccessTokenURL, form, configuration.AdditionalParameters.Token, LabelToken, do)
}

func (service *Service) refresh(ctx context.Context, configuration domain.OAuth2Auth, token Token, do Do) (Token, []domain.Exchange, error) {
	address := configuration.RefreshTokenURL
	if address == "" {
		address = configuration.AccessTokenURL
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", token.RefreshToken)
	refreshed, exchanges, err := service.tokenRequest(ctx, configuration, address, form, configuration.AdditionalParameters.Refresh, LabelRefresh, do)
	if err == nil && refreshed.RefreshToken == "" {
		refreshed.RefreshToken = token.RefreshToken
	}
	return refreshed, exchanges, err
}

// tokenRequest posts a form to the token endpoint and reads the token.
func (service *Service) tokenRequest(ctx context.Context, configuration domain.OAuth2Auth, address string, form url.Values, extra []domain.OAuth2Parameter, label string, do Do) (Token, []domain.Exchange, error) {
	headers := []domain.Header{{Name: "Content-Type", Value: "application/x-www-form-urlencoded"}, {Name: "Accept", Value: "application/json"}}
	if configuration.CredentialsPlacement == "basic_auth_header" {
		headers = append(headers, signing.Basic(url.QueryEscape(configuration.ClientID), url.QueryEscape(configuration.ClientSecret)))
	} else {
		form.Set("client_id", configuration.ClientID)
		if configuration.ClientSecret != "" {
			form.Set("client_secret", configuration.ClientSecret)
		}
	}
	for _, parameter := range extra {
		if parameter.Disabled || parameter.Name == "" {
			continue
		}
		switch parameter.SendIn {
		case "headers":
			headers = append(headers, domain.Header{Name: parameter.Name, Value: parameter.Value})
		case "queryparams":
			address = signing.AddQuery(address, parameter.Name, parameter.Value)
		default:
			form.Set(parameter.Name, parameter.Value)
		}
	}
	body := form.Encode()
	outcome, err := do(ctx, transport.Request{Label: label, Method: "POST", URL: address, Headers: headers, Body: transport.TextBody(body), BodyPreview: body})
	if err != nil {
		return Token{}, outcome.Exchanges, err
	}
	response := outcome.Response
	if response == nil {
		return Token{}, outcome.Exchanges, failures.New(failures.KindAuthFailed, "The token request got no answer.")
	}
	decoded := map[string]any{}
	parseErr := json.Unmarshal(outcome.Body, &decoded)
	if parseErr != nil {
		// Some servers answer with a form.
		if values, err := url.ParseQuery(string(outcome.Body)); err == nil && values.Get("access_token") != "" {
			for key := range values {
				decoded[key] = values.Get(key)
			}
			parseErr = nil
		}
	}
	if response.Status >= 400 || parseErr != nil {
		reason := strings.TrimSpace(string(outcome.Body))
		if message, ok := decoded["error"].(string); ok {
			reason = message
			if description, ok := decoded["error_description"].(string); ok && description != "" {
				reason += ": " + description
			}
		}
		if len(reason) > 200 {
			reason = reason[:200] + "…"
		}
		return Token{}, outcome.Exchanges, failures.New(failures.KindAuthFailed, fmt.Sprintf("The token request returned %d: %s", response.Status, reason))
	}
	token := Token{Raw: decoded, ObtainedAt: service.now()}
	token.AccessToken, _ = decoded["access_token"].(string)
	token.RefreshToken, _ = decoded["refresh_token"].(string)
	token.IDToken, _ = decoded["id_token"].(string)
	token.TokenType, _ = decoded["token_type"].(string)
	token.Scope, _ = decoded["scope"].(string)
	switch expires := decoded["expires_in"].(type) {
	case float64:
		token.ExpiresAt = token.ObtainedAt.Add(time.Duration(expires) * time.Second)
	case string:
		var seconds int
		if _, err := fmt.Sscanf(expires, "%d", &seconds); err == nil {
			token.ExpiresAt = token.ObtainedAt.Add(time.Duration(seconds) * time.Second)
		}
	}
	if token.AccessToken == "" {
		return Token{}, outcome.Exchanges, failures.New(failures.KindAuthFailed, "The token response has no access_token.")
	}
	return token, outcome.Exchanges, nil
}

// randomText returns URL-safe random text, for state and PKCE.
func randomText(size int) string {
	buffer := make([]byte, size)
	_, _ = rand.Read(buffer)
	return base64.RawURLEncoding.EncodeToString(buffer)
}

// challenge is the S256 PKCE challenge of a verifier.
func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
