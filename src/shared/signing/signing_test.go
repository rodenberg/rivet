package signing

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"  //nolint:gosec // the Digest vectors use MD5
	"crypto/sha1" //nolint:gosec // WSSE uses SHA-1
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"rivet/src/domain"
)

func TestBasicAndBearer(t *testing.T) {
	// The example of RFC 7617 section 2.
	if got := Basic("Aladdin", "open sesame"); got != (domain.Header{Name: "Authorization", Value: "Basic QWxhZGRpbjpvcGVuIHNlc2FtZQ=="}) {
		t.Errorf("Basic: got %+v", got)
	}
	// RFC 7617 section 2.1: user-ids and passwords are sent as UTF-8.
	if got := Basic("test", "123£"); got.Value != "Basic dGVzdDoxMjPCow==" {
		t.Errorf("Basic UTF-8: got %q", got.Value)
	}
	if got := Basic("", ""); got.Value != "Basic Og==" {
		t.Errorf("Basic empty: got %q", got.Value)
	}
	if got := Bearer("mF_9.B5f-4.1JqM"); got != (domain.Header{Name: "Authorization", Value: "Bearer mF_9.B5f-4.1JqM"}) {
		t.Errorf("Bearer: got %+v", got)
	}
}

func TestAddQueryKeepsFragment(t *testing.T) {
	cases := []struct{ address, name, value, want string }{
		{"https://api.example.test/items", "api_key", "abc", "https://api.example.test/items?api_key=abc"},
		{"https://api.example.test/items?page=2", "api_key", "abc", "https://api.example.test/items?page=2&api_key=abc"},
		{"https://api.example.test/items#section", "api_key", "abc", "https://api.example.test/items?api_key=abc#section"},
		{"https://api.example.test/items?page=2#section", "api_key", "abc", "https://api.example.test/items?page=2&api_key=abc#section"},
		// A "?" only in the fragment is not a query.
		{"https://api.example.test/items#a?b", "api_key", "abc", "https://api.example.test/items?api_key=abc#a?b"},
		{"https://api.example.test/items", "my key", "a&b=c d", "https://api.example.test/items?my+key=a%26b%3Dc+d"},
	}
	for _, testCase := range cases {
		if got := AddQuery(testCase.address, testCase.name, testCase.value); got != testCase.want {
			t.Errorf("AddQuery(%q): got %q, want %q", testCase.address, got, testCase.want)
		}
	}
}

// digestParameters reads the parameters of an Authorization: Digest header.
func digestParameters(t *testing.T, header domain.Header) map[string]string {
	t.Helper()
	if header.Name != "Authorization" || !strings.HasPrefix(header.Value, "Digest ") {
		t.Fatalf("not a Digest header: %+v", header)
	}
	return parseParameters(strings.TrimPrefix(header.Value, "Digest "))
}

func TestDigestRFC7616Example(t *testing.T) {
	// RFC 7616 section 3.9.1: the same challenge answered with MD5 and
	// SHA-256, for user Mufasa with password "Circle of Life".
	const (
		realm       = "http-auth@example.org"
		nonce       = "7ypf/xlj9XXwfDPEoM4URrv/xwf94BcCAzFZH4GiTo0v"
		opaque      = "FQhe/qaU925kfnzjCev0ciny7QMkPqMAFRtzCUYo5tdS"
		clientNonce = "f2/wE4q74E6zIJEtWaHKaf5wv/H5QzzpXusqGemxURZJ"
		uri         = "/dir/index.html"
	)
	vectors := []struct{ algorithm, response string }{
		{"MD5", "8ca523f5e9506fed4657c9700eebdbec"},
		{"SHA-256", "753927fa0e85d155564e2e272a28d1802ca10daf4496794697cf8db5856cb6c1"},
	}
	for _, vector := range vectors {
		challenge := DigestChallenge{Realm: realm, Nonce: nonce, Opaque: opaque, Algorithm: vector.algorithm, QOP: "auth, auth-int"}
		parameters := digestParameters(t, DigestAuthorization(challenge, "Mufasa", "Circle of Life", "GET", uri, clientNonce, 1))
		want := map[string]string{
			"username": "Mufasa", "realm": realm, "uri": uri, "algorithm": vector.algorithm, "nonce": nonce,
			"nc": "00000001", "cnonce": clientNonce, "qop": "auth", "response": vector.response, "opaque": opaque,
		}
		for key, value := range want {
			if parameters[key] != value {
				t.Errorf("%s: %s = %q, want %q", vector.algorithm, key, parameters[key], value)
			}
		}
	}

	// RFC 2617 section 3.5, the older example (MD5, qop=auth, lowercase
	// algorithm missing from the challenge).
	challenge := DigestChallenge{Realm: "testrealm@host.com", Nonce: "dcd98b7102dd2f0e8b11d0f600bfb0c093", Opaque: "5ccc069c403ebaf9f0171e9517f40e41", QOP: "auth,auth-int"}
	parameters := digestParameters(t, DigestAuthorization(challenge, "Mufasa", "Circle Of Life", "GET", "/dir/index.html", "0a4f113b", 1))
	if parameters["response"] != "6629fae49393a05397450978507c4ef1" || parameters["algorithm"] != "MD5" {
		t.Errorf("RFC 2617 example: got %v", parameters)
	}

	// Without qop (RFC 2069): response = H(HA1:nonce:HA2), no nc or cnonce.
	legacy := DigestChallenge{Realm: "r", Nonce: "n"}
	parameters = digestParameters(t, DigestAuthorization(legacy, "u", "p", "GET", "/", "c", 1))
	md5Hex := func(text string) string {
		sum := md5.Sum([]byte(text)) //nolint:gosec // Digest auth requires MD5
		return hex.EncodeToString(sum[:])
	}
	if want := md5Hex(md5Hex("u:r:p") + ":n:" + md5Hex("GET:/")); parameters["response"] != want {
		t.Errorf("no qop: response %q, want %q", parameters["response"], want)
	}
	if _, found := parameters["nc"]; found {
		t.Errorf("no qop: nc should be absent")
	}
	if _, found := parameters["opaque"]; found {
		t.Errorf("no opaque in the challenge: opaque should be absent")
	}

	// MD5-sess (RFC 7616 section 3.4.2): HA1 = H(H(user:realm:pass):nonce:cnonce).
	session := DigestChallenge{Realm: "r", Nonce: "n", Algorithm: "MD5-sess", QOP: "auth"}
	parameters = digestParameters(t, DigestAuthorization(session, "u", "p", "POST", "/x", "c", 2))
	ha1 := md5Hex(md5Hex("u:r:p") + ":n:c")
	if want := md5Hex(ha1 + ":n:00000002:c:auth:" + md5Hex("POST:/x")); parameters["response"] != want || parameters["nc"] != "00000002" || parameters["algorithm"] != "MD5-SESS" {
		t.Errorf("MD5-sess: got %v, want response %s", parameters, want)
	}

	if first, second := ClientNonce(), ClientNonce(); len(first) != 16 || first == second {
		t.Errorf("ClientNonce: %q and %q", first, second)
	}
}

func TestParseDigestChallenge(t *testing.T) {
	// The SHA-256 challenge of RFC 7616 section 3.9.1.
	header := `Digest
       realm="http-auth@example.org",
       qop="auth, auth-int",
       algorithm=SHA-256,
       nonce="7ypf/xlj9XXwfDPEoM4URrv/xwf94BcCAzFZH4GiTo0v",
       opaque="FQhe/qaU925kfnzjCev0ciny7QMkPqMAFRtzCUYo5tdS"`
	challenge, ok := ParseDigestChallenge(strings.ReplaceAll(header, "\n", " "))
	if !ok {
		t.Fatalf("not recognised")
	}
	want := DigestChallenge{
		Realm: "http-auth@example.org", QOP: "auth, auth-int", Algorithm: "SHA-256",
		Nonce: "7ypf/xlj9XXwfDPEoM4URrv/xwf94BcCAzFZH4GiTo0v", Opaque: "FQhe/qaU925kfnzjCev0ciny7QMkPqMAFRtzCUYo5tdS",
	}
	if challenge != want {
		t.Errorf("got %+v, want %+v", challenge, want)
	}

	// The scheme is case-insensitive, keys too; values may be unquoted.
	challenge, ok = ParseDigestChallenge(`  digest Realm="a, b", NONCE=abc, stale=false`)
	if !ok || challenge.Realm != "a, b" || challenge.Nonce != "abc" {
		t.Errorf("lowercase scheme: got %+v (%v)", challenge, ok)
	}

	for _, other := range []string{"", "Basic realm=\"x\"", "Digest", "Bearer"} {
		if _, ok := ParseDigestChallenge(other); ok {
			t.Errorf("%q should not parse as Digest", other)
		}
	}
}

func TestAWSSignatureVersion4TestSuite(t *testing.T) {
	// Values from the AWS Signature Version 4 test suite (aws-sig-v4-test-suite,
	// published by AWS with the SigV4 documentation): credentials AKIDEXAMPLE,
	// region us-east-1, service "service", time 2015-08-30T12:36:00Z.
	credentials := AWSCredentials{AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"}
	now := time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)
	const credentialScope = "AKIDEXAMPLE/20150830/us-east-1/service/aws4_request"
	cases := []struct {
		name          string
		method        string
		address       string
		headers       []domain.Header
		signedHeaders string
		signature     string
	}{
		{"get-vanilla", "GET", "https://example.amazonaws.com/", nil, "host;x-amz-date", "5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31"},
		{"post-vanilla", "POST", "https://example.amazonaws.com/", nil, "host;x-amz-date", "5da7c1a2acd57cee7505fc6676e4e544621c30862966e37dddb68e92efbe5d6b"},
		{"get-vanilla-query-order-key-case", "GET", "https://example.amazonaws.com/?Param2=value2&Param1=value1", nil, "host;x-amz-date", "b97d918cfa904a5beff61c982a1b6f458b799221646efd99d3219ec94cdf2500"},
		{"post-header-key-sort", "POST", "https://example.amazonaws.com/", []domain.Header{{Name: "My-Header1", Value: "value1"}}, "host;my-header1;x-amz-date", "c5410059b04c1ee005303aed430f6e6645f61f4dc9e1461ec8f8916fdf18852c"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			headers, err := AWSSign(testCase.method, testCase.address, testCase.headers, nil, credentials, "service", "us-east-1", now)
			if err != nil {
				t.Fatalf("AWSSign: %v", err)
			}
			values := map[string]string{}
			for _, header := range headers {
				values[header.Name] = header.Value
			}
			want := "AWS4-HMAC-SHA256 Credential=" + credentialScope + ", SignedHeaders=" + testCase.signedHeaders + ", Signature=" + testCase.signature
			if values["Authorization"] != want {
				t.Errorf("Authorization:\n got %s\nwant %s", values["Authorization"], want)
			}
			if values["X-Amz-Date"] != "20150830T123600Z" {
				t.Errorf("X-Amz-Date: %q", values["X-Amz-Date"])
			}
			// Only S3 uses the payload hash header.
			if _, found := values["X-Amz-Content-Sha256"]; found {
				t.Errorf("X-Amz-Content-Sha256 sent to a service that does not use it")
			}
			if _, found := values["X-Amz-Security-Token"]; found {
				t.Errorf("no session token was given, but the header is there")
			}
		})
	}

	// A session token is sent and signed.
	withToken := credentials
	withToken.SessionToken = "session-token-example"
	headers, err := AWSSign("GET", "https://example.amazonaws.com/", nil, []byte("body"), withToken, "service", "us-east-1", now)
	if err != nil {
		t.Fatalf("AWSSign with a token: %v", err)
	}
	values := map[string]string{}
	for _, header := range headers {
		values[header.Name] = header.Value
	}
	if values["X-Amz-Security-Token"] != "session-token-example" || !strings.Contains(values["Authorization"], "x-amz-security-token") {
		t.Errorf("session token not sent or not signed: %v", values)
	}

	// For S3 the payload hash is sent and signed, or S3 refuses the request.
	s3Headers, err := AWSSign("PUT", "https://bucket.s3.amazonaws.com/key", nil, []byte("body"), credentials, "s3", "us-east-1", now)
	if err != nil {
		t.Fatalf("AWSSign for S3: %v", err)
	}
	s3Values := map[string]string{}
	for _, header := range s3Headers {
		s3Values[header.Name] = header.Value
	}
	if s3Values["X-Amz-Content-Sha256"] != "230d8358dc8e8890b4c58deeb62912ee2f20357ae92a5cc861b98e68fe31acb5" {
		t.Errorf("payload hash of \"body\": %q", s3Values["X-Amz-Content-Sha256"])
	}
	if !strings.Contains(s3Values["Authorization"], "x-amz-content-sha256") {
		t.Errorf("the payload hash header is not signed: %s", s3Values["Authorization"])
	}

	if _, err := AWSSign("GET", "://bad", nil, nil, credentials, "service", "us-east-1", now); err == nil {
		t.Errorf("a bad URL should fail")
	}
}

func TestAWSProfile(t *testing.T) {
	home := t.TempDir()
	if _, err := AWSProfile(home, "default"); err == nil {
		t.Errorf("a missing credentials file should fail")
	}
	if err := os.MkdirAll(filepath.Join(home, ".aws"), 0o700); err != nil {
		t.Fatal(err)
	}
	content := `# a comment
[default]
aws_access_key_id = AKIDDEFAULT
aws_secret_access_key=defaultSecret

[ work ]
aws_access_key_id = AKIDWORK
aws_secret_access_key = work/Secret+Key=
aws_session_token = workToken
region = eu-west-1

[empty]
`
	if err := os.WriteFile(filepath.Join(home, ".aws", "credentials"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]AWSCredentials{
		"default": {AccessKeyID: "AKIDDEFAULT", SecretAccessKey: "defaultSecret"},
		"work":    {AccessKeyID: "AKIDWORK", SecretAccessKey: "work/Secret+Key=", SessionToken: "workToken"},
		"empty":   {},
	}
	for profile, want := range cases {
		got, err := AWSProfile(home, profile)
		if err != nil || got != want {
			t.Errorf("profile %s: got %+v (%v), want %+v", profile, got, err, want)
		}
	}
	if _, err := AWSProfile(home, "missing"); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("a missing profile should fail naming it, got %v", err)
	}
}

func TestWSSEDigest(t *testing.T) {
	// PasswordDigest = Base64(SHA-1(nonce + created + password)), as the
	// WS-Security UsernameToken profile defines it; computed here on its own.
	nonce := []byte("0123456789abcdef")
	created := "2026-12-18T10:00:00Z"
	header := WSSEWithNonce("bob", "taadtaadpstcsm", nonce, created)
	sum := sha1.Sum([]byte(string(nonce) + created + "taadtaadpstcsm")) //nolint:gosec // WSSE requires SHA-1
	want := `UsernameToken Username="bob", PasswordDigest="` + base64.StdEncoding.EncodeToString(sum[:]) +
		`", Nonce="MDEyMzQ1Njc4OWFiY2RlZg==", Created="2026-12-18T10:00:00Z"`
	if header.Name != "X-WSSE" || header.Value != want {
		t.Errorf("got %+v\nwant %s", header, want)
	}

	// WSSE makes a fresh 16-byte nonce and uses UTC time.
	now := time.Date(2026, 12, 18, 11, 0, 0, 0, time.FixedZone("CET", 3600))
	first, second := WSSE("bob", "pw", now), WSSE("bob", "pw", now)
	if first.Value == second.Value {
		t.Errorf("two headers share a nonce")
	}
	parameters := parseParameters(strings.TrimPrefix(first.Value, "UsernameToken "))
	if parameters["created"] != "2026-12-18T10:00:00Z" {
		t.Errorf("Created: %q", parameters["created"])
	}
	decoded, err := base64.StdEncoding.DecodeString(parameters["nonce"])
	if err != nil || len(decoded) != 16 {
		t.Fatalf("nonce %q: %v", parameters["nonce"], err)
	}
	if again := WSSEWithNonce("bob", "pw", decoded, parameters["created"]); again.Value != first.Value {
		t.Errorf("the digest does not match its nonce")
	}
}

// NTLM flags used to build a server challenge (MS-NLMP section 2.2.2.5).
const (
	ntlmNegotiateUnicode                 = 1 << 0
	ntlmNegotiateNTLM                    = 1 << 9
	ntlmNegotiateExtendedSessionSecurity = 1 << 19
	ntlmNegotiateTargetInfo              = 1 << 23
)

// ntlmChallenge builds a CHALLENGE_MESSAGE (MS-NLMP section 2.2.1.2) with an
// empty target name and a target info holding only MsvAvEOL.
func ntlmChallenge(serverChallenge []byte) []byte {
	const headerLength = 48
	message := make([]byte, headerLength, headerLength+4)
	copy(message, "NTLMSSP\x00")
	binary.LittleEndian.PutUint32(message[8:], 2)
	binary.LittleEndian.PutUint32(message[16:], headerLength) // empty target name
	binary.LittleEndian.PutUint32(message[20:], ntlmNegotiateUnicode|ntlmNegotiateNTLM|ntlmNegotiateExtendedSessionSecurity|ntlmNegotiateTargetInfo)
	copy(message[24:32], serverChallenge)
	binary.LittleEndian.PutUint16(message[40:], 4)
	binary.LittleEndian.PutUint16(message[42:], 4)
	binary.LittleEndian.PutUint32(message[44:], headerLength)
	return append(message, 0, 0, 0, 0)
}

// ntlmField reads a security buffer of an AUTHENTICATE_MESSAGE.
func ntlmField(message []byte, offset int) []byte {
	length := int(binary.LittleEndian.Uint16(message[offset:]))
	start := int(binary.LittleEndian.Uint32(message[offset+4:]))
	return message[start : start+length]
}

func utf16Text(data []byte) string {
	units := make([]uint16, len(data)/2)
	for index := range units {
		units[index] = binary.LittleEndian.Uint16(data[index*2:])
	}
	return string(utf16.Decode(units))
}

func TestNTLMHandshake(t *testing.T) {
	negotiate, err := NTLMNegotiate("Domain")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(negotiate.Value, "NTLM "))
	if negotiate.Name != "Authorization" || err != nil || !bytes.HasPrefix(raw, []byte("NTLMSSP\x00")) || binary.LittleEndian.Uint32(raw[8:]) != 1 {
		t.Fatalf("not a NEGOTIATE_MESSAGE: %+v (%v)", negotiate, err)
	}

	serverChallenge := []byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef}
	challengeHeader := "Negotiate, NTLM " + base64.StdEncoding.EncodeToString(ntlmChallenge(serverChallenge))
	authenticate, answered, err := NTLMAuthenticate(challengeHeader, "User", "Password", "Domain")
	if err != nil || !answered {
		t.Fatalf("NTLMAuthenticate: %v (%v)", err, answered)
	}
	message, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(authenticate.Value, "NTLM "))
	if err != nil || !bytes.HasPrefix(message, []byte("NTLMSSP\x00")) || binary.LittleEndian.Uint32(message[8:]) != 3 {
		t.Fatalf("not an AUTHENTICATE_MESSAGE: %v", err)
	}
	if domainName := utf16Text(ntlmField(message, 28)); domainName != "Domain" {
		t.Errorf("domain: %q", domainName)
	}
	if user := utf16Text(ntlmField(message, 36)); user != "User" {
		t.Errorf("user: %q", user)
	}

	// Check the NTLMv2 proof against the password (MS-NLMP section 3.3.2):
	// NTProofStr = HMAC-MD5(ResponseKeyNT, ServerChallenge || temp). For
	// User / Domain / Password, ResponseKeyNT is the NTOWFv2 value of the
	// MS-NLMP example in section 4.2.4.1.1.
	responseKey, _ := hex.DecodeString("0c868a403bfd7a93a3001ef22ef02e3f")
	ntResponse := ntlmField(message, 20)
	if len(ntResponse) <= md5.Size {
		t.Fatalf("NTLMv2 response too short: %d bytes", len(ntResponse))
	}
	proof, temp := ntResponse[:md5.Size], ntResponse[md5.Size:]
	mac := hmac.New(md5.New, responseKey)
	mac.Write(serverChallenge)
	mac.Write(temp)
	if !hmac.Equal(proof, mac.Sum(nil)) {
		t.Errorf("the NTLMv2 proof does not match the password")
	}

	// Without a domain the user name is sent alone.
	authenticate, _, err = NTLMAuthenticate("NTLM "+base64.StdEncoding.EncodeToString(ntlmChallenge(serverChallenge)), "User", "Password", "")
	if err != nil {
		t.Fatal(err)
	}
	message, _ = base64.StdEncoding.DecodeString(strings.TrimPrefix(authenticate.Value, "NTLM "))
	if user, domainName := utf16Text(ntlmField(message, 36)), utf16Text(ntlmField(message, 28)); user != "User" || domainName != "" {
		t.Errorf("no domain: user %q, domain %q", user, domainName)
	}

	// No NTLM challenge in the header: nothing to answer.
	if _, answered, err := NTLMAuthenticate("Basic realm=\"x\", Negotiate", "User", "Password", ""); answered || err != nil {
		t.Errorf("no challenge: answered %v, err %v", answered, err)
	}
	// A challenge that is not base64 is an error.
	if _, _, err := NTLMAuthenticate("NTLM ***", "User", "Password", ""); err == nil {
		t.Errorf("bad base64 should fail")
	}
	// A message that is not a challenge is an error.
	if _, _, err := NTLMAuthenticate("NTLM "+base64.StdEncoding.EncodeToString([]byte("garbage")), "User", "Password", ""); err == nil {
		t.Errorf("a malformed challenge should fail")
	}
}
