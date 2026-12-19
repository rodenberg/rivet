// Package transport sends HTTP requests with Go's net/http and records what
// went on the wire: every exchange with its timing, connection and TLS
// details. Redirects are followed by hand so each hop is an exchange, bodies
// are decoded here so both sizes are known, and the body is streamed to a
// file as it arrives.
package transport

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Proxy modes.
const (
	ProxyOff    = "off"
	ProxySystem = "system"
	ProxyManual = "manual"
)

// HTTP versions.
const (
	HTTPVersionAutomatic = "auto"
	HTTPVersion1         = "1.1"
	HTTPVersion2         = "2"
)

// ProxySettings choose how requests reach the network.
type ProxySettings struct {
	Mode     string
	Protocol string // http, https, socks4, socks5
	Host     string
	Port     int
	Username string
	Password string
	Bypass   string // comma-separated hosts, wildcards allowed
}

// Address is host:port of a manual proxy.
func (settings ProxySettings) Address() string {
	return fmt.Sprintf("%s:%d", settings.Host, settings.Port)
}

// ClientCertificate is a certificate to present, already resolved.
type ClientCertificate struct {
	Identifier      string
	HostPattern     string
	Kind            string // pem or pfx
	CertificatePath string
	KeyPath         string
	PFXPath         string
	Passphrase      string
}

// Configuration is the connection settings of one send.
type Configuration struct {
	VerifyTLS           bool
	CustomAuthorityPath string
	KeepSystemRoots     bool
	ClientCertificates  []ClientCertificate
	Proxy               ProxySettings
	HTTPVersion         string
	// TrustedFingerprint returns the pinned SHA-256 fingerprint of a host's
	// certificate, from the exceptions the user made.
	TrustedFingerprint func(host string) string
}

// transportKey identifies the http.Transport a configuration needs, so
// connections stay warm across sends with the same settings.
func (configuration Configuration) transportKey(certificate *ClientCertificate) string {
	certificateKey := ""
	if certificate != nil {
		certificateKey = certificate.Identifier + "|" + certificate.CertificatePath + "|" + certificate.PFXPath
	}
	proxy := configuration.Proxy
	return strings.Join([]string{
		fmt.Sprint(configuration.VerifyTLS), configuration.CustomAuthorityPath, fmt.Sprint(configuration.KeepSystemRoots),
		configuration.HTTPVersion, proxy.Mode, proxy.Protocol, proxy.Host, fmt.Sprint(proxy.Port), proxy.Username, proxy.Password, proxy.Bypass,
		certificateKey,
	}, "\x00")
}

// Client keeps one http.Transport per distinct configuration.
type Client struct {
	mutex      sync.Mutex
	transports map[string]*preparedTransport
	userAgent  string
}

type preparedTransport struct {
	transport   *http.Transport
	roots       *x509.CertPool
	certificate *ClientCertificate
	proxyLabel  func(host string) string
}

// NewClient returns a client.
func NewClient() *Client {
	return &Client{transports: map[string]*preparedTransport{}}
}

// idleTimeout closes idle connections after this long.
const idleTimeout = 90 * time.Second

// CloseIdle closes idle connections, as after a settings change.
func (client *Client) CloseIdle() {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	for key, prepared := range client.transports {
		prepared.transport.CloseIdleConnections()
		delete(client.transports, key)
	}
}

// transportFor returns the transport for a configuration and host.
func (client *Client) transportFor(configuration Configuration, host string) (*preparedTransport, error) {
	certificate := MatchClientCertificate(configuration.ClientCertificates, host)
	// Go sends no server name for an IP address, so the handshake does not
	// say which address to verify: such a host gets its own transport.
	addressHost := ipHost(host)
	key := configuration.transportKey(certificate) + "\x00" + addressHost
	client.mutex.Lock()
	defer client.mutex.Unlock()
	if prepared, found := client.transports[key]; found {
		return prepared, nil
	}
	prepared, err := buildTransport(configuration, certificate, addressHost)
	if err != nil {
		return nil, err
	}
	client.transports[key] = prepared
	return prepared, nil
}

// ipHost returns the host of host:port when it is an IP address, else "".
func ipHost(host string) string {
	hostname := host
	if split, _, err := net.SplitHostPort(host); err == nil {
		hostname = split
	}
	hostname = strings.Trim(hostname, "[]")
	if net.ParseIP(hostname) == nil {
		return ""
	}
	return hostname
}

func buildTransport(configuration Configuration, certificate *ClientCertificate, addressHost string) (*preparedTransport, error) {
	roots, err := rootPool(configuration)
	if err != nil {
		return nil, err
	}
	tlsConfiguration := &tls.Config{
		// Verification is done by hand in VerifyConnection, so an exception
		// pinned to a fingerprint can be honoured per host.
		InsecureSkipVerify: true, //nolint:gosec // verified in verifyConnection
		VerifyConnection:   verifyConnection(configuration, roots, addressHost),
		MinVersion:         tls.VersionTLS10,
	}
	if certificate != nil {
		loaded, err := loadClientCertificate(*certificate)
		if err != nil {
			return nil, err
		}
		tlsConfiguration.Certificates = []tls.Certificate{loaded}
	}
	transport := &http.Transport{
		TLSClientConfig:       tlsConfiguration,
		DisableCompression:    true,
		IdleConnTimeout:       idleTimeout,
		MaxIdleConnsPerHost:   8,
		ExpectContinueTimeout: time.Second,
		ForceAttemptHTTP2:     configuration.HTTPVersion != HTTPVersion1,
	}
	if configuration.HTTPVersion == HTTPVersion1 {
		tlsConfiguration.NextProtos = []string{"http/1.1"}
		transport.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	}
	proxyLabel, err := configureProxy(transport, configuration.Proxy)
	if err != nil {
		return nil, err
	}
	return &preparedTransport{transport: transport, roots: roots, certificate: certificate, proxyLabel: proxyLabel}, nil
}

// rootPool is the system roots, the custom authority, or both.
func rootPool(configuration Configuration) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	if configuration.KeepSystemRoots || configuration.CustomAuthorityPath == "" {
		system, err := x509.SystemCertPool()
		if err == nil && system != nil {
			pool = system
		}
	}
	if configuration.CustomAuthorityPath != "" {
		data, err := os.ReadFile(configuration.CustomAuthorityPath)
		if err != nil {
			return nil, fmt.Errorf("reading the custom certificate authority %s: %w", configuration.CustomAuthorityPath, err)
		}
		if !pool.AppendCertsFromPEM(data) {
			return nil, fmt.Errorf("the custom certificate authority %s holds no PEM certificate", configuration.CustomAuthorityPath)
		}
	}
	return pool, nil
}
