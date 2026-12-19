package transport

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"strings"

	"software.sslmate.com/src/go-pkcs12"

	"rivet/src/domain"
)

// UntrustedError is a server certificate that does not verify and has no
// exception. It carries the chain so the user can decide.
type UntrustedError struct {
	Host         string
	Reason       string
	Certificates []domain.CertificateInfo
}

func (untrusted *UntrustedError) Error() string {
	return "the certificate of " + untrusted.Host + " is not trusted: " + untrusted.Reason
}

// Fingerprint is the SHA-256 fingerprint of a certificate, as hex pairs.
func Fingerprint(certificate *x509.Certificate) string {
	sum := sha256.Sum256(certificate.Raw)
	encoded := strings.ToUpper(hex.EncodeToString(sum[:]))
	pairs := make([]string, 0, len(encoded)/2)
	for index := 0; index+1 < len(encoded); index += 2 {
		pairs = append(pairs, encoded[index:index+2])
	}
	return strings.Join(pairs, ":")
}

func describeCertificates(certificates []*x509.Certificate) []domain.CertificateInfo {
	described := make([]domain.CertificateInfo, 0, len(certificates))
	for _, certificate := range certificates {
		described = append(described, domain.CertificateInfo{
			Subject: certificate.Subject.String(), Issuer: certificate.Issuer.String(),
			NotBefore: certificate.NotBefore, NotAfter: certificate.NotAfter, Fingerprint: Fingerprint(certificate),
		})
	}
	return described
}

// verifyConnection checks the chain against the roots, then a pinned
// exception for the host. addressHost is the IP address dialled, if any:
// the handshake carries no server name for one.
func verifyConnection(configuration Configuration, roots *x509.CertPool, addressHost string) func(tls.ConnectionState) error {
	return func(state tls.ConnectionState) error {
		if !configuration.VerifyTLS || len(state.PeerCertificates) == 0 {
			return nil
		}
		serverName := state.ServerName
		if serverName == "" {
			serverName = addressHost
		}
		intermediates := x509.NewCertPool()
		for _, certificate := range state.PeerCertificates[1:] {
			intermediates.AddCert(certificate)
		}
		_, err := state.PeerCertificates[0].Verify(x509.VerifyOptions{DNSName: serverName, Roots: roots, Intermediates: intermediates})
		if err == nil {
			return nil
		}
		if configuration.TrustedFingerprint != nil {
			if pinned := configuration.TrustedFingerprint(serverName); pinned != "" && pinned == Fingerprint(state.PeerCertificates[0]) {
				return nil
			}
		}
		return &UntrustedError{Host: serverName, Reason: err.Error(), Certificates: describeCertificates(state.PeerCertificates)}
	}
}

// tlsDetails describes a finished handshake.
func tlsDetails(state *tls.ConnectionState) *domain.TLSDetails {
	if state == nil {
		return nil
	}
	return &domain.TLSDetails{
		Version:      tlsVersionName(state.Version),
		CipherSuite:  tls.CipherSuiteName(state.CipherSuite),
		ServerName:   state.ServerName,
		Certificates: describeCertificates(state.PeerCertificates),
	}
}

func tlsVersionName(version uint16) string {
	switch version {
	case tls.VersionTLS10:
		return "TLS 1.0"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS13:
		return "TLS 1.3"
	}
	return fmt.Sprintf("TLS 0x%04x", version)
}

// MatchClientCertificate returns the first certificate whose pattern
// matches host or host:port. Patterns may use "*" wildcards.
func MatchClientCertificate(certificates []ClientCertificate, host string) *ClientCertificate {
	hostname := host
	if index := strings.LastIndex(host, ":"); index > 0 && !strings.Contains(host[index:], "]") {
		hostname = host[:index]
	}
	for index := range certificates {
		pattern := strings.ToLower(strings.TrimSpace(certificates[index].HostPattern))
		pattern = strings.TrimPrefix(strings.TrimPrefix(pattern, "https://"), "http://")
		if pattern == "" {
			continue
		}
		target := strings.ToLower(hostname)
		if strings.Contains(pattern, ":") {
			target = strings.ToLower(host)
		}
		if matched, _ := path.Match(pattern, target); matched {
			return &certificates[index]
		}
	}
	return nil
}

// loadClientCertificate reads a PEM pair or a PFX file.
func loadClientCertificate(certificate ClientCertificate) (tls.Certificate, error) {
	if certificate.Kind == "pfx" {
		data, err := os.ReadFile(certificate.PFXPath)
		if err != nil {
			return tls.Certificate{}, fmt.Errorf("reading the client certificate %s: %w", certificate.PFXPath, err)
		}
		key, leaf, chain, err := pkcs12.DecodeChain(data, certificate.Passphrase)
		if err != nil {
			return tls.Certificate{}, fmt.Errorf("reading the client certificate %s: %w", certificate.PFXPath, err)
		}
		loaded := tls.Certificate{PrivateKey: key, Leaf: leaf, Certificate: [][]byte{leaf.Raw}}
		for _, item := range chain {
			loaded.Certificate = append(loaded.Certificate, item.Raw)
		}
		return loaded, nil
	}
	loaded, err := tls.LoadX509KeyPair(certificate.CertificatePath, certificate.KeyPath)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("reading the client certificate %s: %w", certificate.CertificatePath, err)
	}
	return loaded, nil
}

// InspectCertificate describes a certificate file for the settings.
func InspectCertificate(filePath string, passphrase string) ([]domain.CertificateInfo, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", filePath, err)
	}
	if strings.HasSuffix(strings.ToLower(filePath), ".pfx") || strings.HasSuffix(strings.ToLower(filePath), ".p12") {
		_, leaf, chain, err := pkcs12.DecodeChain(data, passphrase)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", filePath, err)
		}
		return describeCertificates(append([]*x509.Certificate{leaf}, chain...)), nil
	}
	certificates := []*x509.Certificate{}
	for len(data) > 0 {
		block, rest := pemDecode(data)
		if block == nil {
			break
		}
		if parsed, err := x509.ParseCertificate(block); err == nil {
			certificates = append(certificates, parsed)
		}
		data = rest
	}
	if len(certificates) == 0 {
		return nil, fmt.Errorf("%s holds no certificate", filePath)
	}
	return describeCertificates(certificates), nil
}
