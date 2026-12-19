// Package signing implements the protocol side of the auth modes: Basic,
// Bearer, API key, Digest (RFC 7616), AWS Signature version 4, NTLM and
// WSSE. Which mode applies, and inheritance, are the send pipeline's job.
package signing

import (
	"bufio"
	"context"
	"crypto/md5" //nolint:gosec // Digest auth requires MD5
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // WSSE requires SHA-1
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Azure/go-ntlmssp"
	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"

	"rivet/src/domain"
)

// Basic returns the Authorization header of Basic auth.
func Basic(username string, password string) domain.Header {
	return domain.Header{Name: "Authorization", Value: "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))}
}

// Bearer returns the Authorization header of a bearer token.
func Bearer(token string) domain.Header {
	return domain.Header{Name: "Authorization", Value: "Bearer " + token}
}

// AddQuery appends a query parameter to a URL, keeping what is there.
func AddQuery(address string, name string, value string) string {
	separator := "?"
	if strings.Contains(address, "?") {
		separator = "&"
	}
	fragment := ""
	if index := strings.Index(address, "#"); index >= 0 {
		address, fragment = address[:index], address[index:]
		if strings.Contains(address, "?") {
			separator = "&"
		} else {
			separator = "?"
		}
	}
	return address + separator + url.QueryEscape(name) + "=" + url.QueryEscape(value) + fragment
}

// WSSE returns the X-WSSE header with a fresh nonce.
func WSSE(username string, password string, now time.Time) domain.Header {
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	created := now.UTC().Format(time.RFC3339)
	return WSSEWithNonce(username, password, nonce, created)
}

// WSSEWithNonce computes the header for a given nonce, for tests.
func WSSEWithNonce(username string, password string, nonce []byte, created string) domain.Header {
	digest := sha1.Sum(append(append(append([]byte{}, nonce...), created...), password...)) //nolint:gosec // WSSE requires SHA-1
	value := fmt.Sprintf(`UsernameToken Username="%s", PasswordDigest="%s", Nonce="%s", Created="%s"`,
		username, base64.StdEncoding.EncodeToString(digest[:]), base64.StdEncoding.EncodeToString(nonce), created)
	return domain.Header{Name: "X-WSSE", Value: value}
}

// DigestChallenge is a parsed WWW-Authenticate: Digest header.
type DigestChallenge struct {
	Realm     string
	Nonce     string
	Opaque    string
	Algorithm string
	QOP       string
}

// ParseDigestChallenge reads the Digest challenge of a 401 response.
func ParseDigestChallenge(header string) (DigestChallenge, bool) {
	trimmed := strings.TrimSpace(header)
	if len(trimmed) < len("Digest ") || !strings.EqualFold(trimmed[:len("Digest ")], "Digest ") {
		return DigestChallenge{}, false
	}
	parameters := parseParameters(trimmed[len("Digest "):])
	return DigestChallenge{
		Realm: parameters["realm"], Nonce: parameters["nonce"], Opaque: parameters["opaque"],
		Algorithm: parameters["algorithm"], QOP: parameters["qop"],
	}, true
}

// parseParameters reads key="value" pairs separated by commas.
func parseParameters(text string) map[string]string {
	parameters := map[string]string{}
	for len(text) > 0 {
		text = strings.TrimLeft(text, " ,")
		equals := strings.Index(text, "=")
		if equals < 0 {
			break
		}
		key := strings.ToLower(strings.TrimSpace(text[:equals]))
		text = text[equals+1:]
		var value string
		if strings.HasPrefix(text, `"`) {
			end := strings.Index(text[1:], `"`)
			if end < 0 {
				value, text = text[1:], ""
			} else {
				value, text = text[1:end+1], text[end+2:]
			}
		} else {
			end := strings.Index(text, ",")
			if end < 0 {
				value, text = text, ""
			} else {
				value, text = text[:end], text[end+1:]
			}
		}
		parameters[key] = strings.TrimSpace(value)
	}
	return parameters
}

// DigestAuthorization answers a Digest challenge for a request.
func DigestAuthorization(challenge DigestChallenge, username string, password string, method string, uri string, clientNonce string, count int) domain.Header {
	algorithm := strings.ToUpper(challenge.Algorithm)
	if algorithm == "" {
		algorithm = "MD5"
	}
	newHash := func() hash.Hash { return md5.New() } //nolint:gosec // Digest auth requires MD5
	if strings.HasPrefix(algorithm, "SHA-256") {
		newHash = sha256.New
	}
	digest := func(text string) string {
		hasher := newHash()
		hasher.Write([]byte(text))
		return hex.EncodeToString(hasher.Sum(nil))
	}
	first := digest(username + ":" + challenge.Realm + ":" + password)
	if strings.HasSuffix(algorithm, "-SESS") {
		first = digest(first + ":" + challenge.Nonce + ":" + clientNonce)
	}
	second := digest(method + ":" + uri)
	qop := ""
	for _, offered := range strings.Split(challenge.QOP, ",") {
		if strings.TrimSpace(offered) == "auth" {
			qop = "auth"
		}
	}
	nonceCount := fmt.Sprintf("%08x", count)
	var response string
	if qop != "" {
		response = digest(strings.Join([]string{first, challenge.Nonce, nonceCount, clientNonce, qop, second}, ":"))
	} else {
		response = digest(first + ":" + challenge.Nonce + ":" + second)
	}
	parts := []string{
		fmt.Sprintf(`username="%s"`, username), fmt.Sprintf(`realm="%s"`, challenge.Realm),
		fmt.Sprintf(`nonce="%s"`, challenge.Nonce), fmt.Sprintf(`uri="%s"`, uri),
		fmt.Sprintf(`algorithm=%s`, algorithm), fmt.Sprintf(`response="%s"`, response),
	}
	if qop != "" {
		parts = append(parts, "qop="+qop, "nc="+nonceCount, fmt.Sprintf(`cnonce="%s"`, clientNonce))
	}
	if challenge.Opaque != "" {
		parts = append(parts, fmt.Sprintf(`opaque="%s"`, challenge.Opaque))
	}
	return domain.Header{Name: "Authorization", Value: "Digest " + strings.Join(parts, ", ")}
}

// ClientNonce returns a random client nonce for Digest.
func ClientNonce() string {
	nonce := make([]byte, 8)
	_, _ = rand.Read(nonce)
	return hex.EncodeToString(nonce)
}

// NTLMNegotiate is the first header of the NTLM handshake.
func NTLMNegotiate(domainName string) (domain.Header, error) {
	message, err := ntlmssp.NewNegotiateMessage(domainName, "")
	if err != nil {
		return domain.Header{}, fmt.Errorf("preparing the NTLM handshake: %w", err)
	}
	return domain.Header{Name: "Authorization", Value: "NTLM " + base64.StdEncoding.EncodeToString(message)}, nil
}

// NTLMAuthenticate answers the server's NTLM challenge.
func NTLMAuthenticate(challengeHeader string, username string, password string, domainName string) (domain.Header, bool, error) {
	for _, value := range strings.Split(challengeHeader, ",") {
		value = strings.TrimSpace(value)
		if !strings.HasPrefix(value, "NTLM ") {
			continue
		}
		challenge, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, "NTLM "))
		if err != nil {
			return domain.Header{}, false, fmt.Errorf("reading the NTLM challenge: %w", err)
		}
		user := username
		if domainName != "" {
			user = domainName + `\` + username
		}
		message, err := ntlmssp.ProcessChallenge(challenge, user, password, domainName != "")
		if err != nil {
			return domain.Header{}, false, fmt.Errorf("answering the NTLM challenge: %w", err)
		}
		return domain.Header{Name: "Authorization", Value: "NTLM " + base64.StdEncoding.EncodeToString(message)}, true, nil
	}
	return domain.Header{}, false, nil
}

// AWSCredentials are what Signature version 4 needs.
type AWSCredentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
}

// AWSProfile reads a profile from ~/.aws/credentials.
func AWSProfile(home string, profile string) (AWSCredentials, error) {
	file, err := os.Open(filepath.Join(home, ".aws", "credentials"))
	if err != nil {
		return AWSCredentials{}, fmt.Errorf("reading ~/.aws/credentials: %w", err)
	}
	defer file.Close()
	credentials := AWSCredentials{}
	inProfile := false
	found := false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inProfile = strings.TrimSpace(line[1:len(line)-1]) == profile
			found = found || inProfile
			continue
		}
		if !inProfile {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "aws_access_key_id":
			credentials.AccessKeyID = strings.TrimSpace(value)
		case "aws_secret_access_key":
			credentials.SecretAccessKey = strings.TrimSpace(value)
		case "aws_session_token":
			credentials.SessionToken = strings.TrimSpace(value)
		}
	}
	if !found {
		return AWSCredentials{}, fmt.Errorf("the profile %s is not in ~/.aws/credentials", profile)
	}
	return credentials, nil
}

// AWSSign signs a request and returns the headers to add.
func AWSSign(method string, address string, headers []domain.Header, body []byte, credentials AWSCredentials, service string, region string, now time.Time) ([]domain.Header, error) {
	request, err := http.NewRequest(method, address, io.NopCloser(strings.NewReader(string(body))))
	if err != nil {
		return nil, fmt.Errorf("signing the request: %w", err)
	}
	for _, header := range headers {
		request.Header.Add(header.Name, header.Value)
	}
	sum := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(sum[:])
	// S3 needs the payload hash in a header, and every x-amz-* header sent
	// must be signed: set it before signing, as the AWS SDK does. Other
	// services do not use it.
	signsPayloadHeader := strings.EqualFold(service, "s3")
	if signsPayloadHeader {
		request.Header.Set("X-Amz-Content-Sha256", payloadHash)
	}
	signer := v4.NewSigner()
	awsCredentials := aws.Credentials{AccessKeyID: credentials.AccessKeyID, SecretAccessKey: credentials.SecretAccessKey, SessionToken: credentials.SessionToken}
	if err := signer.SignHTTP(context.Background(), awsCredentials, request, payloadHash, service, region, now); err != nil {
		return nil, fmt.Errorf("signing the request: %w", err)
	}
	added := []domain.Header{}
	for _, name := range []string{"Authorization", "X-Amz-Date", "X-Amz-Security-Token", "X-Amz-Content-Sha256"} {
		if value := request.Header.Get(name); value != "" {
			added = append(added, domain.Header{Name: name, Value: value})
		}
	}
	return added, nil
}
