package network

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/failures"
	"rivet/src/shared/preferences"
	"rivet/src/shared/secrets"
	"rivet/src/shared/transport"
)

// recordingPublisher keeps the names of the events a service published.
type recordingPublisher struct {
	mutex  sync.Mutex
	events []string
}

func (publisher *recordingPublisher) Publish(name string, _ any) {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	publisher.events = append(publisher.events, name)
}

func (publisher *recordingPublisher) count() int {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	return len(publisher.events)
}

type testEnvironment struct {
	service   *Service
	settings  preferences.Memory
	secrets   *secrets.MemoryStore
	publisher *recordingPublisher
}

func newTestEnvironment(t *testing.T) testEnvironment {
	t.Helper()
	connection, err := database.OpenInMemory()
	if err != nil {
		t.Fatalf("opening the database: %v", err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	settings := preferences.Memory{}
	secretStore := secrets.NewMemoryStore()
	publisher := &recordingPublisher{}
	service := NewService(connection, settings, secretStore, publisher, transport.NewClient())
	return testEnvironment{service: service, settings: settings, secrets: secretStore, publisher: publisher}
}

// writeCertificate writes a self-signed PEM certificate and returns its path.
func writeCertificate(t *testing.T, commonName string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generating a key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("creating a certificate: %v", err)
	}
	path := filepath.Join(t.TempDir(), "authority.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatalf("writing the certificate: %v", err)
	}
	return path
}

func TestRequestSettingsDefaults(t *testing.T) {
	environment := newTestEnvironment(t)
	settings := environment.service.RequestSettings()
	expected := RequestSettings{
		TimeoutMilliseconds:  defaultTimeout,
		FollowRedirects:      true,
		MaximumRedirects:     defaultMaximumRedirects,
		ForwardAuthorization: false,
		VerifyTLS:            true,
		EncodeURL:            true,
		HTTPVersion:          transport.HTTPVersionAutomatic,
		UserAgent:            "",
		SendNoCache:          false,
		DisplayLimitBytes:    defaultDisplayLimit,
		BodyLimitBytes:       0,
		OAuthSystemBrowser:   false,
	}
	if settings != expected {
		t.Fatalf("defaults = %+v, want %+v", settings, expected)
	}
	scripts := environment.service.ScriptSettings()
	if scripts.TimeoutMilliseconds != defaultScriptTimeout || !scripts.AllowRequests {
		t.Fatalf("script defaults = %+v", scripts)
	}
	certificates := environment.service.CertificateSettings()
	if certificates.CustomAuthorityPath != "" || !certificates.KeepSystemRoots {
		t.Fatalf("certificate defaults = %+v", certificates)
	}

	changed := expected
	changed.TimeoutMilliseconds = 1500
	changed.FollowRedirects = false
	changed.VerifyTLS = false
	changed.HTTPVersion = ""
	changed.UserAgent = "Rivet-Test"
	if err := environment.service.SaveRequestSettings(changed); err != nil {
		t.Fatalf("saving: %v", err)
	}
	if environment.publisher.count() == 0 {
		t.Fatalf("saving published no settings event")
	}
	reloaded := environment.service.RequestSettings()
	changed.HTTPVersion = transport.HTTPVersionAutomatic
	if reloaded != changed {
		t.Fatalf("reloaded = %+v, want %+v", reloaded, changed)
	}

	// Out-of-range and unknown values fall back or clamp.
	_ = environment.settings.Set(timeoutKey, "-5")
	_ = environment.settings.Set(httpVersionKey, "3")
	_ = environment.settings.Set(followRedirectsKey, "maybe")
	clamped := environment.service.RequestSettings()
	if clamped.TimeoutMilliseconds != 0 || clamped.HTTPVersion != transport.HTTPVersionAutomatic || !clamped.FollowRedirects {
		t.Fatalf("clamped = %+v", clamped)
	}
}

func TestManualProxyNeedsHostAndPort(t *testing.T) {
	environment := newTestEnvironment(t)
	invalid := []ProxySettings{
		{Mode: transport.ProxyManual, Protocol: "http", Host: "  ", Port: 8080},
		{Mode: transport.ProxyManual, Protocol: "http", Host: "proxy.local", Port: 0},
		{Mode: transport.ProxyManual, Protocol: "http", Host: "proxy.local", Port: maximumPort + 1},
	}
	for _, settings := range invalid {
		err := environment.service.SaveProxySettings(settings, nil)
		if !failures.Is(err, failures.KindInvalidInput) {
			t.Fatalf("saving %+v: error = %v, want invalid input", settings, err)
		}
	}
	if _, found, _ := environment.settings.Get(proxyModeKey); found {
		t.Fatalf("an invalid proxy was stored")
	}

	valid := ProxySettings{Mode: transport.ProxyManual, Protocol: "socks5", Host: " proxy.local ", Port: 1080, Username: "user", Bypass: "localhost,*.internal"}
	if err := environment.service.SaveProxySettings(valid, nil); err != nil {
		t.Fatalf("saving a valid proxy: %v", err)
	}
	stored := environment.service.ProxySettings()
	if stored.Mode != transport.ProxyManual || stored.Protocol != "socks5" || stored.Host != "proxy.local" || stored.Port != 1080 ||
		stored.Username != "user" || stored.Bypass != "localhost,*.internal" {
		t.Fatalf("stored proxy = %+v", stored)
	}
	if stored.Description != "Proxy: proxy.local:1080" {
		t.Fatalf("description = %q", stored.Description)
	}

	// Off needs no host.
	if err := environment.service.SaveProxySettings(ProxySettings{Mode: transport.ProxyOff}, nil); err != nil {
		t.Fatalf("saving an off proxy: %v", err)
	}
	if description := environment.service.ProxySettings().Description; description != "No proxy" {
		t.Fatalf("off description = %q", description)
	}
}

func TestProxyPasswordStaysInKeychain(t *testing.T) {
	environment := newTestEnvironment(t)
	password := "proxy-secret-value"
	settings := ProxySettings{Mode: transport.ProxyManual, Protocol: "http", Host: "proxy.local", Port: 3128, Username: "user"}
	if err := environment.service.SaveProxySettings(settings, &password); err != nil {
		t.Fatalf("saving: %v", err)
	}
	for key, value := range environment.settings {
		if strings.Contains(value, password) {
			t.Fatalf("setting %s holds the proxy password", key)
		}
	}
	if stored, found, _ := environment.secrets.Get(proxyPasswordSecret); !found || stored != password {
		t.Fatalf("keychain password = %q, %v", stored, found)
	}
	if !environment.service.ProxySettings().PasswordSet {
		t.Fatalf("PasswordSet is false after saving a password")
	}
	if configuration := environment.service.Configuration(nil, nil); configuration.Proxy.Password != password {
		t.Fatalf("configuration password = %q", configuration.Proxy.Password)
	}

	// A nil password keeps the saved one.
	if err := environment.service.SaveProxySettings(settings, nil); err != nil {
		t.Fatalf("saving without password: %v", err)
	}
	if _, found, _ := environment.secrets.Get(proxyPasswordSecret); !found {
		t.Fatalf("a nil password removed the saved one")
	}

	// An empty password removes it.
	empty := ""
	if err := environment.service.SaveProxySettings(settings, &empty); err != nil {
		t.Fatalf("saving an empty password: %v", err)
	}
	if _, found, _ := environment.secrets.Get(proxyPasswordSecret); found {
		t.Fatalf("an empty password kept the saved one")
	}
	if environment.service.ProxySettings().PasswordSet {
		t.Fatalf("PasswordSet is true after removing the password")
	}

	// Collection proxy passwords live in the Keychain too.
	if err := environment.service.SaveCollectionProxyPassword("collection-1", "collection-secret"); err != nil {
		t.Fatalf("saving the collection password: %v", err)
	}
	if got := environment.service.CollectionProxyPassword("collection-1"); got != "collection-secret" {
		t.Fatalf("collection password = %q", got)
	}
	if err := environment.service.SaveCollectionProxyPassword("collection-1", ""); err != nil {
		t.Fatalf("removing the collection password: %v", err)
	}
	if got := environment.service.CollectionProxyPassword("collection-1"); got != "" {
		t.Fatalf("collection password after removal = %q", got)
	}
}

func TestCollectionProxyOverridesAppProxy(t *testing.T) {
	environment := newTestEnvironment(t)
	appPassword := "app-password"
	if err := environment.service.SaveProxySettings(ProxySettings{Mode: transport.ProxyManual, Protocol: "http", Host: "app.proxy", Port: 8080, Username: "app"}, &appPassword); err != nil {
		t.Fatalf("saving the app proxy: %v", err)
	}

	inherit := &domain.Collection{Identifier: "inherit", Proxy: &domain.ProxyOverride{Mode: "inherit"}}
	configuration := environment.service.Configuration(inherit, nil)
	if configuration.Proxy.Host != "app.proxy" || configuration.Proxy.Password != appPassword {
		t.Fatalf("inherited proxy = %+v", configuration.Proxy)
	}
	if configuration := environment.service.Configuration(&domain.Collection{Identifier: "none"}, nil); configuration.Proxy.Host != "app.proxy" {
		t.Fatalf("collection without override = %+v", configuration.Proxy)
	}

	off := &domain.Collection{Identifier: "off", Proxy: &domain.ProxyOverride{Mode: transport.ProxyOff}}
	if configuration := environment.service.Configuration(off, nil); configuration.Proxy != (transport.ProxySettings{Mode: transport.ProxyOff}) {
		t.Fatalf("off override = %+v", configuration.Proxy)
	}

	if err := environment.service.SaveCollectionProxyPassword("manual", "collection-password"); err != nil {
		t.Fatalf("saving the collection password: %v", err)
	}
	manual := &domain.Collection{Identifier: "manual", Proxy: &domain.ProxyOverride{
		Mode: transport.ProxyManual, Protocol: "https", Host: "collection.proxy", Port: 9443, Username: "collection", Bypass: "*.local",
	}}
	configuration = environment.service.Configuration(manual, environment.service.CollectionProxyPassword)
	expected := transport.ProxySettings{
		Mode: transport.ProxyManual, Protocol: "https", Host: "collection.proxy", Port: 9443,
		Username: "collection", Password: "collection-password", Bypass: "*.local",
	}
	if configuration.Proxy != expected {
		t.Fatalf("manual override = %+v, want %+v", configuration.Proxy, expected)
	}
	if configuration := environment.service.Configuration(manual, nil); configuration.Proxy.Password != "" || configuration.Proxy.Host != "collection.proxy" {
		t.Fatalf("manual override without password lookup = %+v", configuration.Proxy)
	}
}

func TestClientCertificatesAndExceptions(t *testing.T) {
	environment := newTestEnvironment(t)
	service := environment.service

	if _, err := service.SaveClientCertificate(domain.ClientCertificate{HostPattern: " "}, nil); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("a certificate without host: error = %v", err)
	}

	passphrase := "certificate-passphrase"
	first, err := service.SaveClientCertificate(domain.ClientCertificate{HostPattern: "*.example.test", Kind: "other", CertificatePath: "/certs/a.pem", KeyPath: "/certs/a.key", Enabled: true}, &passphrase)
	if err != nil {
		t.Fatalf("saving the first certificate: %v", err)
	}
	second, err := service.SaveClientCertificate(domain.ClientCertificate{HostPattern: "api.test", Kind: "pfx", PFXPath: "/certs/b.pfx", Enabled: false}, nil)
	if err != nil {
		t.Fatalf("saving the second certificate: %v", err)
	}
	certificates, err := service.ClientCertificates()
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	if len(certificates) != 2 || certificates[0].Identifier != first || certificates[1].Identifier != second {
		t.Fatalf("certificates = %+v", certificates)
	}
	if certificates[0].Kind != "pem" || !certificates[0].PassphraseSet || certificates[1].PassphraseSet {
		t.Fatalf("certificate kinds or passphrases = %+v", certificates)
	}

	// Updating keeps the identifier and the position.
	if _, err := service.SaveClientCertificate(domain.ClientCertificate{Identifier: first, HostPattern: "*.example.test", Kind: "pem", CertificatePath: "/certs/c.pem", Enabled: true}, nil); err != nil {
		t.Fatalf("updating: %v", err)
	}
	certificates, _ = service.ClientCertificates()
	if len(certificates) != 2 || certificates[0].CertificatePath != "/certs/c.pem" || !certificates[0].PassphraseSet {
		t.Fatalf("after update = %+v", certificates)
	}

	// Collection certificates come first, relative paths resolve against
	// the collection, and disabled certificates are left out.
	if err := environment.secrets.Set("rivet.certificate.collection-1.local.test.passphrase", "collection-passphrase"); err != nil {
		t.Fatalf("seeding a passphrase: %v", err)
	}
	collection := &domain.Collection{Identifier: "collection-1", Path: "/collections/one", ClientCertificates: []domain.ClientCertificate{
		{Identifier: "c1", HostPattern: "local.test", Kind: "pem", CertificatePath: "certs/client.pem", KeyPath: "/absolute/client.key", Enabled: true},
		{Identifier: "c2", HostPattern: "skipped.test", Kind: "pem", CertificatePath: "x.pem", Enabled: false},
	}}
	configuration := service.Configuration(collection, nil)
	if len(configuration.ClientCertificates) != 2 {
		t.Fatalf("configuration certificates = %+v", configuration.ClientCertificates)
	}
	collectionCertificate := configuration.ClientCertificates[0]
	if collectionCertificate.CertificatePath != "/collections/one/certs/client.pem" || collectionCertificate.KeyPath != "/absolute/client.key" ||
		collectionCertificate.Passphrase != "collection-passphrase" {
		t.Fatalf("collection certificate = %+v", collectionCertificate)
	}
	if appCertificate := configuration.ClientCertificates[1]; appCertificate.Identifier != first || appCertificate.Passphrase != passphrase {
		t.Fatalf("app certificate = %+v", appCertificate)
	}

	if err := service.DeleteClientCertificate(first); err != nil {
		t.Fatalf("deleting: %v", err)
	}
	if _, found, _ := environment.secrets.Get(passphraseSecret(first)); found {
		t.Fatalf("deleting kept the passphrase")
	}
	certificates, _ = service.ClientCertificates()
	if len(certificates) != 1 || certificates[0].Identifier != second {
		t.Fatalf("after delete = %+v", certificates)
	}

	// Exceptions pin a fingerprint per host, case-insensitively.
	if err := service.Trust("Self-Signed.TEST", 8443, "AB:CD", "CN=self-signed"); err != nil {
		t.Fatalf("trusting: %v", err)
	}
	if err := service.Trust("self-signed.test", 8443, "EF:01", "CN=self-signed"); err != nil {
		t.Fatalf("trusting again: %v", err)
	}
	exceptions, err := service.Exceptions()
	if err != nil {
		t.Fatalf("listing exceptions: %v", err)
	}
	if len(exceptions) != 1 || exceptions[0].Host != "self-signed.test" || exceptions[0].Port != 8443 || exceptions[0].Fingerprint != "EF:01" || exceptions[0].TrustedAt.IsZero() {
		t.Fatalf("exceptions = %+v", exceptions)
	}
	configuration = service.Configuration(nil, nil)
	if fingerprint := configuration.TrustedFingerprint("SELF-SIGNED.test"); fingerprint != "EF:01" {
		t.Fatalf("trusted fingerprint = %q", fingerprint)
	}
	if fingerprint := configuration.TrustedFingerprint("other.test"); fingerprint != "" {
		t.Fatalf("untrusted host fingerprint = %q", fingerprint)
	}
	if err := service.DeleteException("self-signed.test", 8443); err != nil {
		t.Fatalf("deleting the exception: %v", err)
	}
	if exceptions, _ := service.Exceptions(); len(exceptions) != 0 {
		t.Fatalf("exceptions after delete = %+v", exceptions)
	}

	// A custom authority must be a readable certificate.
	missing := filepath.Join(t.TempDir(), "missing.pem")
	if err := service.SaveCertificateSettings(CertificateSettings{CustomAuthorityPath: missing}); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("a missing authority: error = %v", err)
	}
	authority := writeCertificate(t, "Rivet Test Authority")
	if err := service.SaveCertificateSettings(CertificateSettings{CustomAuthorityPath: authority, KeepSystemRoots: false}); err != nil {
		t.Fatalf("saving the authority: %v", err)
	}
	if settings := service.CertificateSettings(); settings.CustomAuthorityPath != authority || settings.KeepSystemRoots {
		t.Fatalf("certificate settings = %+v", settings)
	}
	information, err := service.Inspect(authority, "")
	if err != nil || len(information) != 1 {
		t.Fatalf("inspecting = %+v, %v", information, err)
	}
}
