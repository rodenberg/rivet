package scripting

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"
)

// jsonWebToken is a small "jsonwebtoken": sign, verify and decode with the
// HS and RS algorithms.
func (session *Session) jsonWebToken() goja.Value {
	return session.vm.ToValue(map[string]any{
		"sign": func(payload goja.Value, secret string, options goja.Value) (string, error) {
			claims, _ := exportValue(payload).(map[string]any)
			if claims == nil {
				return "", errors.New("jsonwebtoken.sign needs an object payload")
			}
			settings, _ := exportValue(options).(map[string]any)
			return signToken(claims, secret, settings, time.Now())
		},
		"verify": func(token string, secret string, options goja.Value) (goja.Value, error) {
			settings, _ := exportValue(options).(map[string]any)
			claims, err := verifyToken(token, secret, settings, time.Now())
			if err != nil {
				return nil, err
			}
			return session.fromJSON(claims), nil
		},
		"decode": func(token string, options goja.Value) goja.Value {
			settings, _ := exportValue(options).(map[string]any)
			header, claims, signature, err := splitToken(token)
			if err != nil {
				return goja.Null()
			}
			if complete, _ := settings["complete"].(bool); complete {
				return session.fromJSON(map[string]any{"header": header, "payload": claims, "signature": signature})
			}
			return session.fromJSON(claims)
		},
	})
}

func signToken(claims map[string]any, secret string, options map[string]any, now time.Time) (string, error) {
	algorithm, _ := options["algorithm"].(string)
	if algorithm == "" {
		algorithm = "HS256"
	}
	header := map[string]any{"alg": algorithm, "typ": "JWT"}
	if extra, ok := options["header"].(map[string]any); ok {
		for key, value := range extra {
			header[key] = value
		}
	}
	payload := map[string]any{}
	for key, value := range claims {
		payload[key] = value
	}
	if noTimestamp, _ := options["noTimestamp"].(bool); !noTimestamp {
		if _, set := payload["iat"]; !set {
			payload["iat"] = now.Unix()
		}
	}
	for option, claim := range map[string]string{"expiresIn": "exp", "notBefore": "nbf"} {
		if value, set := options[option]; set {
			seconds, err := timespan(value)
			if err != nil {
				return "", err
			}
			payload[claim] = now.Unix() + seconds
		}
	}
	for option, claim := range map[string]string{"audience": "aud", "issuer": "iss", "subject": "sub", "jwtid": "jti"} {
		if value, set := options[option]; set {
			payload[claim] = value
		}
	}
	encodedHeader, err := encodeSegment(header)
	if err != nil {
		return "", err
	}
	encodedPayload, err := encodeSegment(payload)
	if err != nil {
		return "", err
	}
	signingInput := encodedHeader + "." + encodedPayload
	signature, err := signature(algorithm, signingInput, secret)
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// timespan reads 60, "60", "2h", "7d" or "30m" as seconds.
func timespan(value any) (int64, error) {
	switch typed := value.(type) {
	case float64:
		return int64(typed), nil
	case int64:
		return typed, nil
	case string:
		trimmed := strings.TrimSpace(typed)
		if seconds, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return seconds, nil
		}
		units := map[string]int64{"s": 1, "m": 60, "h": 3600, "d": 86400, "w": 604800, "y": 31557600}
		for suffix, size := range units {
			if strings.HasSuffix(trimmed, suffix) {
				amount, err := strconv.ParseFloat(strings.TrimSuffix(trimmed, suffix), 64)
				if err == nil {
					return int64(amount * float64(size)), nil
				}
			}
		}
	}
	return 0, fmt.Errorf("jsonwebtoken: %v is not a time span", value)
}

func encodeSegment(value map[string]any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func hashFor(algorithm string) (func() hash.Hash, crypto.Hash, error) {
	switch algorithm[2:] {
	case "256":
		return sha256.New, crypto.SHA256, nil
	case "384":
		return sha512.New384, crypto.SHA384, nil
	case "512":
		return sha512.New, crypto.SHA512, nil
	}
	return nil, 0, fmt.Errorf("jsonwebtoken: the algorithm %s is not supported", algorithm)
}

func signature(algorithm string, input string, secret string) ([]byte, error) {
	if len(algorithm) != 5 {
		return nil, fmt.Errorf("jsonwebtoken: the algorithm %s is not supported", algorithm)
	}
	newHash, cryptoHash, err := hashFor(algorithm)
	if err != nil {
		return nil, err
	}
	switch algorithm[:2] {
	case "HS":
		mac := hmac.New(newHash, []byte(secret))
		mac.Write([]byte(input))
		return mac.Sum(nil), nil
	case "RS":
		key, err := privateKey(secret)
		if err != nil {
			return nil, err
		}
		hasher := cryptoHash.New()
		hasher.Write([]byte(input))
		return rsa.SignPKCS1v15(rand.Reader, key, cryptoHash, hasher.Sum(nil))
	}
	return nil, fmt.Errorf("jsonwebtoken: the algorithm %s is not supported", algorithm)
}

func privateKey(text string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, errors.New("jsonwebtoken: the RSA key is not PEM")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("jsonwebtoken: reading the RSA key: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("jsonwebtoken: the key is not an RSA key")
	}
	return key, nil
}

func publicKey(text string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, errors.New("jsonwebtoken: the RSA key is not PEM")
	}
	if certificate, err := x509.ParseCertificate(block.Bytes); err == nil {
		if key, ok := certificate.PublicKey.(*rsa.PublicKey); ok {
			return key, nil
		}
	}
	if key, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("jsonwebtoken: reading the RSA key: %w", err)
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("jsonwebtoken: the key is not an RSA key")
	}
	return key, nil
}

func splitToken(token string) (map[string]any, map[string]any, string, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil, nil, "", errors.New("jwt malformed")
	}
	header := map[string]any{}
	claims := map[string]any{}
	for index, target := range []map[string]any{header, claims} {
		decoded, err := base64.RawURLEncoding.DecodeString(parts[index])
		if err != nil {
			return nil, nil, "", errors.New("jwt malformed")
		}
		if err := json.Unmarshal(decoded, &target); err != nil {
			return nil, nil, "", errors.New("jwt malformed")
		}
	}
	return header, claims, parts[2], nil
}

func verifyToken(token string, secret string, options map[string]any, now time.Time) (map[string]any, error) {
	header, claims, encodedSignature, err := splitToken(token)
	if err != nil {
		return nil, err
	}
	algorithm, _ := header["alg"].(string)
	if allowed, ok := options["algorithms"].([]any); ok && len(allowed) > 0 {
		permitted := false
		for _, candidate := range allowed {
			permitted = permitted || candidate == algorithm
		}
		if !permitted {
			return nil, errors.New("invalid algorithm")
		}
	}
	parts := strings.Split(token, ".")
	input := parts[0] + "." + parts[1]
	actual, err := base64.RawURLEncoding.DecodeString(encodedSignature)
	if err != nil {
		return nil, errors.New("invalid signature")
	}
	if strings.HasPrefix(algorithm, "RS") && len(algorithm) == 5 {
		key, err := publicKey(secret)
		if err != nil {
			return nil, err
		}
		_, cryptoHash, err := hashFor(algorithm)
		if err != nil {
			return nil, err
		}
		hasher := cryptoHash.New()
		hasher.Write([]byte(input))
		if rsa.VerifyPKCS1v15(key, cryptoHash, hasher.Sum(nil), actual) != nil {
			return nil, errors.New("invalid signature")
		}
	} else {
		expected, err := signature(algorithm, input, secret)
		if err != nil {
			return nil, err
		}
		if !hmac.Equal(expected, actual) {
			return nil, errors.New("invalid signature")
		}
	}
	if expiry, ok := claims["exp"].(float64); ok {
		if ignore, _ := options["ignoreExpiration"].(bool); !ignore && float64(now.Unix()) >= expiry {
			return nil, errors.New("jwt expired")
		}
	}
	if notBefore, ok := claims["nbf"].(float64); ok && float64(now.Unix()) < notBefore {
		return nil, errors.New("jwt not active")
	}
	return claims, nil
}
