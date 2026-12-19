package oauth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/failures"
	"rivet/src/shared/signing"
)

// signInDeadline is how long the user has to sign in.
const signInDeadline = 5 * time.Minute

// defaultCallback is used when the configuration names none.
const defaultCallback = "http://127.0.0.1:53682/callback"

// authorize runs the browser part of the authorization code grant and
// returns the code, the PKCE verifier and the redirect URI.
//
// The sign-in opens in the default browser. When the callback URL is on
// this computer (localhost or 127.0.0.1), a listener receives the redirect;
// otherwise the user pastes the address the provider sent them to.
func (service *Service) authorize(ctx context.Context, configuration domain.OAuth2Auth, ask Asker) (string, string, string, error) {
	if strings.TrimSpace(configuration.AuthorizationURL) == "" {
		return "", "", "", failures.New(failures.KindAuthFailed, "The OAuth 2.0 settings have no authorization URL.")
	}
	callback := configuration.CallbackURL
	if callback == "" {
		callback = defaultCallback
	}
	redirect, err := url.Parse(callback)
	if err != nil {
		return "", "", "", failures.New(failures.KindInvalidInput, "The callback URL "+callback+" is not valid.")
	}
	state := configuration.State
	if state == "" {
		state = randomText(16)
	}
	verifier := ""
	address := configuration.AuthorizationURL
	parameters := [][2]string{
		{"response_type", "code"}, {"client_id", configuration.ClientID}, {"redirect_uri", callback}, {"state", state},
	}
	if configuration.Scope != "" {
		parameters = append(parameters, [2]string{"scope", configuration.Scope})
	}
	if configuration.UsePKCE {
		verifier = randomText(48)
		parameters = append(parameters, [2]string{"code_challenge", challenge(verifier)}, [2]string{"code_challenge_method", "S256"})
	}
	for _, parameter := range configuration.AdditionalParameters.Authorization {
		if !parameter.Disabled && parameter.Name != "" {
			parameters = append(parameters, [2]string{parameter.Name, parameter.Value})
		}
	}
	for _, parameter := range parameters {
		address = signing.AddQuery(address, parameter[0], parameter[1])
	}

	signInContext, cancel := context.WithTimeout(ctx, signInDeadline)
	defer cancel()
	var received string
	if isLoopback(redirect) {
		received, err = service.listen(signInContext, redirect, address)
	} else {
		if service.browser != nil {
			if err := service.browser(address); err != nil {
				return "", "", "", err
			}
		}
		if ask == nil {
			return "", "", "", failures.New(failures.KindNotSupported, "This callback URL needs the sign-in to be finished by hand, which is not possible here.")
		}
		received, err = ask(signInContext, "Finish signing in", "Sign in in the browser. When it is done, the browser goes to "+callback+". Paste that address here.")
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(signInContext.Err(), context.DeadlineExceeded) {
			return "", "", "", failures.New(failures.KindOAuthCancelled, "The sign-in was not finished in time.")
		}
		if failures.KindOf(err) == failures.KindCancelled {
			return "", "", "", failures.New(failures.KindOAuthCancelled, "The sign-in was cancelled.")
		}
		return "", "", "", err
	}
	code, err := readCallback(received, state)
	return code, verifier, callback, err
}

func isLoopback(address *url.URL) bool {
	host := address.Hostname()
	return address.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")
}

// listen waits on the callback address for the provider's redirect.
func (service *Service) listen(ctx context.Context, redirect *url.URL, address string) (string, error) {
	port := redirect.Port()
	if port == "" {
		port = "80"
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(redirect.Hostname(), port))
	if err != nil {
		return "", failures.Wrap(failures.KindAuthFailed, "Could not listen on "+redirect.Host+" for the sign-in: "+err.Error(), err)
	}
	received := make(chan string, 1)
	callbackPath := redirect.Path
	if callbackPath == "" {
		callbackPath = "/"
	}
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != callbackPath {
			http.NotFound(writer, request)
			return
		}
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(writer, signedInPage)
		select {
		case received <- (&url.URL{Scheme: redirect.Scheme, Host: redirect.Host, Path: request.URL.Path, RawQuery: request.URL.RawQuery}).String():
		default:
		}
	})}
	go func() { _ = server.Serve(listener) }()
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	if service.browser != nil {
		if err := service.browser(address); err != nil {
			return "", err
		}
	}
	select {
	case value := <-received:
		return value, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

const signedInPage = `<!doctype html><meta charset="utf-8"><title>Rivet</title>
<body style="font: 15px -apple-system, sans-serif; padding: 48px; color: #333">
<h2>Signed in</h2><p>You can close this tab and go back to Rivet.</p></body>`

// readCallback takes the code out of the redirect address and checks the
// state.
func readCallback(address string, state string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return "", failures.New(failures.KindAuthFailed, "That address could not be read.")
	}
	query := parsed.Query()
	// The implicit-style answer is in the fragment; an error or a code in the
	// query wins over an empty fragment.
	if fragment, err := url.ParseQuery(parsed.Fragment); err == nil && parsed.Fragment != "" && query.Get("code") == "" && query.Get("error") == "" {
		query = fragment
	}
	if problem := query.Get("error"); problem != "" {
		description := query.Get("error_description")
		if description != "" {
			problem += ": " + description
		}
		return "", failures.New(failures.KindAuthFailed, "The sign-in failed: "+problem)
	}
	if returned := query.Get("state"); state != "" && returned != "" && returned != state {
		return "", failures.New(failures.KindAuthFailed, "The sign-in answer does not match the request (state mismatch).")
	}
	code := query.Get("code")
	if code == "" {
		return "", failures.New(failures.KindAuthFailed, "The sign-in answer has no code.")
	}
	return code, nil
}
