// Package network owns how requests reach the network: the request
// defaults (timeout, redirects, TLS verification, HTTP version), the proxy,
// the certificate authority, client certificates and the per-host
// certificate exceptions. It builds the transport configuration of a send.
package network

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/preferences"
	"rivet/src/shared/secrets"
	"rivet/src/shared/transport"
)

// Setting keys.
const (
	timeoutKey              = "requests.timeout_milliseconds"
	followRedirectsKey      = "requests.follow_redirects"
	maximumRedirectsKey     = "requests.maximum_redirects"
	forwardAuthorizationKey = "requests.forward_authorization"
	verifyTLSKey            = "requests.verify_tls"
	encodeURLKey            = "requests.encode_url"
	httpVersionKey          = "requests.http_version"
	userAgentKey            = "requests.user_agent"
	sendNoCacheKey          = "requests.send_no_cache"
	displayLimitKey         = "requests.display_limit_bytes"
	bodyLimitKey            = "requests.body_limit_bytes"
	proxyModeKey            = "proxy.mode"
	proxyProtocolKey        = "proxy.protocol"
	proxyHostKey            = "proxy.host"
	proxyPortKey            = "proxy.port"
	proxyUsernameKey        = "proxy.username"
	proxyBypassKey          = "proxy.bypass"
	customAuthorityKey      = "certificates.custom_authority_path"
	keepSystemRootsKey      = "certificates.keep_system_roots"
	scriptTimeoutKey        = "scripts.timeout_milliseconds"
	scriptRequestsKey       = "scripts.allow_requests"
	systemBrowserKey        = "oauth.use_system_browser"
)

// Defaults chosen from the research (plan, section 3.8).
const (
	defaultTimeout          = 30000
	defaultMaximumRedirects = 5
	defaultDisplayLimit     = 10 * 1024 * 1024
	defaultScriptTimeout    = 10000
	maximumTimeout          = 24 * 60 * 60 * 1000
	maximumPort             = 65535
)

// proxyPasswordSecret is the Keychain name of the manual proxy password.
const proxyPasswordSecret = "rivet.proxy.password"

// RequestSettings are the defaults of every request.
type RequestSettings struct {
	TimeoutMilliseconds  int    `json:"timeoutMilliseconds"`
	FollowRedirects      bool   `json:"followRedirects"`
	MaximumRedirects     int    `json:"maximumRedirects"`
	ForwardAuthorization bool   `json:"forwardAuthorization"`
	VerifyTLS            bool   `json:"verifyTls"`
	EncodeURL            bool   `json:"encodeUrl"`
	HTTPVersion          string `json:"httpVersion"`
	UserAgent            string `json:"userAgent"`
	SendNoCache          bool   `json:"sendNoCache"`
	DisplayLimitBytes    int64  `json:"displayLimitBytes"`
	BodyLimitBytes       int64  `json:"bodyLimitBytes"`
	OAuthSystemBrowser   bool   `json:"oauthSystemBrowser"`
}

// ProxySettings are the app-wide proxy.
type ProxySettings struct {
	Mode        string `json:"mode"`
	Protocol    string `json:"protocol"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Bypass      string `json:"bypass"`
	PasswordSet bool   `json:"passwordSet"`
	// Description names the proxy for the status bar.
	Description string `json:"description"`
}

// CertificateSettings are the certificate authority choices.
type CertificateSettings struct {
	CustomAuthorityPath string `json:"customAuthorityPath"`
	KeepSystemRoots     bool   `json:"keepSystemRoots"`
}

// ScriptSettings limit what scripts may do.
type ScriptSettings struct {
	TimeoutMilliseconds int  `json:"timeoutMilliseconds"`
	AllowRequests       bool `json:"allowRequests"`
}

// Exception is a certificate the user trusted for a host.
type Exception struct {
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	Fingerprint string    `json:"fingerprint"`
	Subject     string    `json:"subject"`
	TrustedAt   time.Time `json:"trustedAt"`
}

// Service is bound to the frontend as Network.
type Service struct {
	database  *sql.DB
	settings  preferences.Store
	secrets   secrets.Store
	publisher eventbus.Publisher
	client    *transport.Client
}

// NewService returns the network service.
func NewService(connection *sql.DB, settings preferences.Store, secretStore secrets.Store, publisher eventbus.Publisher, client *transport.Client) *Service {
	return &Service{database: connection, settings: settings, secrets: secretStore, publisher: publisher, client: client}
}

// RequestSettings returns the request defaults.
func (service *Service) RequestSettings() RequestSettings {
	store := service.settings
	return RequestSettings{
		TimeoutMilliseconds:  preferences.Int(store, timeoutKey, defaultTimeout, 0, maximumTimeout),
		FollowRedirects:      preferences.Bool(store, followRedirectsKey, true),
		MaximumRedirects:     preferences.Int(store, maximumRedirectsKey, defaultMaximumRedirects, 0, 100),
		ForwardAuthorization: preferences.Bool(store, forwardAuthorizationKey, false),
		VerifyTLS:            preferences.Bool(store, verifyTLSKey, true),
		EncodeURL:            preferences.Bool(store, encodeURLKey, true),
		HTTPVersion:          preferences.Text(store, httpVersionKey, transport.HTTPVersionAutomatic, transport.HTTPVersionAutomatic, transport.HTTPVersion1, transport.HTTPVersion2),
		UserAgent:            preferences.Text(store, userAgentKey, ""),
		SendNoCache:          preferences.Bool(store, sendNoCacheKey, false),
		DisplayLimitBytes:    int64(preferences.Int(store, displayLimitKey, defaultDisplayLimit, 1024, 1<<31-1)),
		BodyLimitBytes:       int64(preferences.Int(store, bodyLimitKey, 0, 0, 1<<31-1)),
		OAuthSystemBrowser:   preferences.Bool(store, systemBrowserKey, false),
	}
}

// SaveRequestSettings stores the request defaults.
func (service *Service) SaveRequestSettings(settings RequestSettings) error {
	store := service.settings
	if settings.HTTPVersion == "" {
		settings.HTTPVersion = transport.HTTPVersionAutomatic
	}
	steps := []error{
		preferences.SetInt(store, timeoutKey, settings.TimeoutMilliseconds),
		preferences.SetBool(store, followRedirectsKey, settings.FollowRedirects),
		preferences.SetInt(store, maximumRedirectsKey, settings.MaximumRedirects),
		preferences.SetBool(store, forwardAuthorizationKey, settings.ForwardAuthorization),
		preferences.SetBool(store, verifyTLSKey, settings.VerifyTLS),
		preferences.SetBool(store, encodeURLKey, settings.EncodeURL),
		store.Set(httpVersionKey, settings.HTTPVersion),
		store.Set(userAgentKey, settings.UserAgent),
		preferences.SetBool(store, sendNoCacheKey, settings.SendNoCache),
		preferences.SetInt(store, displayLimitKey, int(settings.DisplayLimitBytes)),
		preferences.SetInt(store, bodyLimitKey, int(settings.BodyLimitBytes)),
		preferences.SetBool(store, systemBrowserKey, settings.OAuthSystemBrowser),
	}
	for _, err := range steps {
		if err != nil {
			return err
		}
	}
	return service.settingsChanged()
}

func (service *Service) settingsChanged() error {
	service.client.CloseIdle()
	service.publisher.Publish(domain.EventSettingsChanged, domain.SettingsChangedEvent{Feature: "network"})
	return nil
}

// ProxySettings returns the app-wide proxy.
func (service *Service) ProxySettings() ProxySettings {
	store := service.settings
	settings := ProxySettings{
		Mode:     preferences.Text(store, proxyModeKey, transport.ProxySystem, transport.ProxyOff, transport.ProxySystem, transport.ProxyManual),
		Protocol: preferences.Text(store, proxyProtocolKey, "http", "http", "https", "socks4", "socks5"),
		Host:     preferences.Text(store, proxyHostKey, ""),
		Port:     preferences.Int(store, proxyPortKey, 0, 0, maximumPort),
		Username: preferences.Text(store, proxyUsernameKey, ""),
		Bypass:   preferences.Text(store, proxyBypassKey, ""),
	}
	_, settings.PasswordSet, _ = service.secrets.Get(proxyPasswordSecret)
	switch settings.Mode {
	case transport.ProxyOff:
		settings.Description = "No proxy"
	case transport.ProxyManual:
		settings.Description = fmt.Sprintf("Proxy: %s:%d", settings.Host, settings.Port)
	default:
		if system := transport.SystemProxyDescription(); system != "" {
			settings.Description = "System proxy: " + system
		} else {
			settings.Description = "System proxy"
		}
	}
	return settings
}

// SaveProxySettings stores the proxy. A nil password keeps the saved one;
// an empty one removes it.
func (service *Service) SaveProxySettings(settings ProxySettings, password *string) error {
	if settings.Mode == transport.ProxyManual && (strings.TrimSpace(settings.Host) == "" || settings.Port <= 0 || settings.Port > maximumPort) {
		return failures.New(failures.KindInvalidInput, "A manual proxy needs a host and a port between 1 and 65535.")
	}
	store := service.settings
	for key, value := range map[string]string{proxyModeKey: settings.Mode, proxyProtocolKey: settings.Protocol, proxyHostKey: strings.TrimSpace(settings.Host), proxyUsernameKey: settings.Username, proxyBypassKey: settings.Bypass} {
		if err := store.Set(key, value); err != nil {
			return err
		}
	}
	if err := preferences.SetInt(store, proxyPortKey, settings.Port); err != nil {
		return err
	}
	if password != nil {
		if *password == "" {
			_ = service.secrets.Delete(proxyPasswordSecret)
		} else if err := service.secrets.Set(proxyPasswordSecret, *password); err != nil {
			return fmt.Errorf("saving the proxy password in the Keychain: %w", err)
		}
	}
	return service.settingsChanged()
}

// CertificateSettings returns the certificate authority choices.
func (service *Service) CertificateSettings() CertificateSettings {
	return CertificateSettings{
		CustomAuthorityPath: preferences.Text(service.settings, customAuthorityKey, ""),
		KeepSystemRoots:     preferences.Bool(service.settings, keepSystemRootsKey, true),
	}
}

// SaveCertificateSettings stores the certificate authority choices.
func (service *Service) SaveCertificateSettings(settings CertificateSettings) error {
	if settings.CustomAuthorityPath != "" {
		if _, err := transport.InspectCertificate(settings.CustomAuthorityPath, ""); err != nil {
			return failures.Wrap(failures.KindInvalidInput, err.Error(), err)
		}
	}
	if err := service.settings.Set(customAuthorityKey, settings.CustomAuthorityPath); err != nil {
		return err
	}
	if err := preferences.SetBool(service.settings, keepSystemRootsKey, settings.KeepSystemRoots); err != nil {
		return err
	}
	return service.settingsChanged()
}

// ScriptSettings returns the script limits.
func (service *Service) ScriptSettings() ScriptSettings {
	return ScriptSettings{
		TimeoutMilliseconds: preferences.Int(service.settings, scriptTimeoutKey, defaultScriptTimeout, 100, maximumTimeout),
		AllowRequests:       preferences.Bool(service.settings, scriptRequestsKey, true),
	}
}

// SaveScriptSettings stores the script limits.
func (service *Service) SaveScriptSettings(settings ScriptSettings) error {
	if err := preferences.SetInt(service.settings, scriptTimeoutKey, settings.TimeoutMilliseconds); err != nil {
		return err
	}
	if err := preferences.SetBool(service.settings, scriptRequestsKey, settings.AllowRequests); err != nil {
		return err
	}
	service.publisher.Publish(domain.EventSettingsChanged, domain.SettingsChangedEvent{Feature: "scripts"})
	return nil
}

// ClientCertificate is an app-wide client certificate.
type ClientCertificate struct {
	domain.ClientCertificate
	PassphraseSet bool `json:"passphraseSet"`
}

// ClientCertificates lists the app-wide client certificates.
func (service *Service) ClientCertificates() ([]ClientCertificate, error) {
	rows, err := service.database.Query(`SELECT identifier, host_pattern, kind, COALESCE(certificate_path, ''), COALESCE(key_path, ''), COALESCE(pfx_path, ''), enabled FROM client_certificates ORDER BY position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	certificates := []ClientCertificate{}
	for rows.Next() {
		var certificate ClientCertificate
		if err := rows.Scan(&certificate.Identifier, &certificate.HostPattern, &certificate.Kind, &certificate.CertificatePath, &certificate.KeyPath, &certificate.PFXPath, &certificate.Enabled); err != nil {
			return nil, err
		}
		_, certificate.PassphraseSet, _ = service.secrets.Get(passphraseSecret(certificate.Identifier))
		certificates = append(certificates, certificate)
	}
	return certificates, rows.Err()
}

func passphraseSecret(identifier string) string {
	return "rivet.certificate." + identifier + ".passphrase"
}

// SaveClientCertificate adds or updates a client certificate. A nil
// passphrase keeps the saved one.
func (service *Service) SaveClientCertificate(certificate domain.ClientCertificate, passphrase *string) (string, error) {
	if strings.TrimSpace(certificate.HostPattern) == "" {
		return "", failures.New(failures.KindInvalidInput, "A client certificate needs a host.")
	}
	if certificate.Kind != "pfx" {
		certificate.Kind = "pem"
	}
	if certificate.Identifier == "" {
		certificate.Identifier = domain.NewIdentifier()
	}
	var position int
	_ = service.database.QueryRow(`SELECT COALESCE(MAX(position), -1) + 1 FROM client_certificates`).Scan(&position)
	_, err := service.database.Exec(`INSERT INTO client_certificates (identifier, host_pattern, kind, certificate_path, key_path, pfx_path, enabled, position)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (identifier) DO UPDATE SET host_pattern = excluded.host_pattern, kind = excluded.kind,
		certificate_path = excluded.certificate_path, key_path = excluded.key_path, pfx_path = excluded.pfx_path, enabled = excluded.enabled`,
		certificate.Identifier, certificate.HostPattern, certificate.Kind, certificate.CertificatePath, certificate.KeyPath, certificate.PFXPath, certificate.Enabled, position)
	if err != nil {
		return "", fmt.Errorf("saving the client certificate: %w", err)
	}
	if passphrase != nil {
		if *passphrase == "" {
			_ = service.secrets.Delete(passphraseSecret(certificate.Identifier))
		} else if err := service.secrets.Set(passphraseSecret(certificate.Identifier), *passphrase); err != nil {
			return "", err
		}
	}
	return certificate.Identifier, service.settingsChanged()
}

// DeleteClientCertificate removes a client certificate and its passphrase.
func (service *Service) DeleteClientCertificate(identifier string) error {
	if _, err := service.database.Exec(`DELETE FROM client_certificates WHERE identifier = ?`, identifier); err != nil {
		return err
	}
	_ = service.secrets.Delete(passphraseSecret(identifier))
	return service.settingsChanged()
}

// Inspect describes a certificate file.
func (service *Service) Inspect(path string, passphrase string) ([]domain.CertificateInfo, error) {
	information, err := transport.InspectCertificate(path, passphrase)
	if err != nil {
		return nil, failures.Wrap(failures.KindInvalidInput, err.Error(), err)
	}
	return information, nil
}

// Exceptions lists the certificates trusted for a host.
func (service *Service) Exceptions() ([]Exception, error) {
	rows, err := service.database.Query(`SELECT host, port, fingerprint_sha256, subject, trusted_at FROM certificate_exceptions ORDER BY host`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	exceptions := []Exception{}
	for rows.Next() {
		var exception Exception
		var trustedAt string
		if err := rows.Scan(&exception.Host, &exception.Port, &exception.Fingerprint, &exception.Subject, &trustedAt); err != nil {
			return nil, err
		}
		exception.TrustedAt = database.ParseTime(trustedAt)
		exceptions = append(exceptions, exception)
	}
	return exceptions, rows.Err()
}

// DeleteException stops trusting a host's certificate.
func (service *Service) DeleteException(host string, port int) error {
	if _, err := service.database.Exec(`DELETE FROM certificate_exceptions WHERE host = ? AND port = ?`, host, port); err != nil {
		return err
	}
	return service.settingsChanged()
}

// Trust records an exception for a host, pinned to a fingerprint.
//
//wails:ignore
func (service *Service) Trust(host string, port int, fingerprint string, subject string) error {
	_, err := service.database.Exec(`INSERT INTO certificate_exceptions (host, port, fingerprint_sha256, subject, trusted_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (host, port) DO UPDATE SET fingerprint_sha256 = excluded.fingerprint_sha256, subject = excluded.subject, trusted_at = excluded.trusted_at`,
		strings.ToLower(host), port, fingerprint, subject, database.FormatTime(time.Now()))
	if err != nil {
		return err
	}
	return service.settingsChanged()
}

func (service *Service) trustedFingerprint(host string) string {
	var fingerprint string
	_ = service.database.QueryRow(`SELECT fingerprint_sha256 FROM certificate_exceptions WHERE host = ? ORDER BY trusted_at DESC LIMIT 1`, strings.ToLower(host)).Scan(&fingerprint)
	return fingerprint
}

// Configuration builds the transport configuration of a send: the app
// settings, with the collection's proxy and client certificates on top.
//
//wails:ignore
func (service *Service) Configuration(collection *domain.Collection, collectionPassword func(identifier string) string) transport.Configuration {
	requests := service.RequestSettings()
	proxy := service.ProxySettings()
	certificates := service.CertificateSettings()
	password, _, _ := service.secrets.Get(proxyPasswordSecret)
	configuration := transport.Configuration{
		VerifyTLS:           requests.VerifyTLS,
		CustomAuthorityPath: certificates.CustomAuthorityPath,
		KeepSystemRoots:     certificates.KeepSystemRoots,
		HTTPVersion:         requests.HTTPVersion,
		Proxy: transport.ProxySettings{
			Mode: proxy.Mode, Protocol: proxy.Protocol, Host: proxy.Host, Port: proxy.Port,
			Username: proxy.Username, Password: password, Bypass: proxy.Bypass,
		},
		TrustedFingerprint: service.trustedFingerprint,
	}
	if collection != nil {
		if override := collection.Proxy; override != nil {
			switch override.Mode {
			case transport.ProxyOff:
				configuration.Proxy = transport.ProxySettings{Mode: transport.ProxyOff}
			case transport.ProxyManual:
				collectionProxyPassword := ""
				if collectionPassword != nil {
					collectionProxyPassword = collectionPassword(collection.Identifier)
				}
				configuration.Proxy = transport.ProxySettings{
					Mode: transport.ProxyManual, Protocol: override.Protocol, Host: override.Host, Port: override.Port,
					Username: override.Username, Password: collectionProxyPassword, Bypass: override.Bypass,
				}
			}
		}
		for _, certificate := range collection.ClientCertificates {
			if !certificate.Enabled {
				continue
			}
			configuration.ClientCertificates = append(configuration.ClientCertificates, service.resolveCertificate(certificate, collection.Path, "rivet.certificate."+collection.Identifier+"."+certificate.HostPattern+".passphrase"))
		}
	}
	appCertificates, _ := service.ClientCertificates()
	for _, certificate := range appCertificates {
		if certificate.Enabled {
			configuration.ClientCertificates = append(configuration.ClientCertificates, service.resolveCertificate(certificate.ClientCertificate, "", passphraseSecret(certificate.Identifier)))
		}
	}
	return configuration
}

func (service *Service) resolveCertificate(certificate domain.ClientCertificate, base string, secretName string) transport.ClientCertificate {
	passphrase, _, _ := service.secrets.Get(secretName)
	resolve := func(path string) string {
		if path == "" || base == "" || strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~") {
			return path
		}
		return base + "/" + path
	}
	return transport.ClientCertificate{
		Identifier: certificate.Identifier, HostPattern: certificate.HostPattern, Kind: certificate.Kind,
		CertificatePath: resolve(certificate.CertificatePath), KeyPath: resolve(certificate.KeyPath), PFXPath: resolve(certificate.PFXPath),
		Passphrase: passphrase,
	}
}

// CollectionProxyPassword returns a collection's proxy password.
//
//wails:ignore
func (service *Service) CollectionProxyPassword(collectionIdentifier string) string {
	password, _, _ := service.secrets.Get("rivet.proxy." + collectionIdentifier + ".password")
	return password
}

// SaveCollectionProxyPassword stores a collection's proxy password.
func (service *Service) SaveCollectionProxyPassword(collectionIdentifier string, password string) error {
	name := "rivet.proxy." + collectionIdentifier + ".password"
	if password == "" {
		return service.secrets.Delete(name)
	}
	return service.secrets.Set(name, password)
}
