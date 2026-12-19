package transport

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/proxy"
)

// dialTimeout bounds opening a TCP connection.
const dialTimeout = 30 * time.Second

func pemDecode(data []byte) ([]byte, []byte) {
	for {
		block, rest := pem.Decode(data)
		if block == nil {
			return nil, nil
		}
		if block.Type == "CERTIFICATE" {
			return block.Bytes, rest
		}
		data = rest
	}
}

// configureProxy sets the transport's proxy and dialer, and returns how to
// name the proxy used for a host in the Timeline.
func configureProxy(transport *http.Transport, settings ProxySettings) (func(host string) string, error) {
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}
	transport.DialContext = dialer.DialContext
	none := func(string) string { return "" }
	switch settings.Mode {
	case ProxyOff, "":
		transport.Proxy = nil
		return none, nil
	case ProxySystem:
		transport.Proxy = func(request *http.Request) (*url.URL, error) {
			return systemProxy().forRequest(request.URL)
		}
		return func(host string) string {
			address, _ := systemProxy().forRequest(&url.URL{Scheme: "https", Host: host})
			if address == nil {
				return ""
			}
			return address.Host
		}, nil
	case ProxyManual:
		if settings.Host == "" || settings.Port == 0 {
			return nil, errors.New("the manual proxy has no host or port")
		}
		bypass := parseBypass(settings.Bypass)
		label := func(host string) string {
			if bypass.matches(host) {
				return ""
			}
			return settings.Protocol + "://" + settings.Address()
		}
		switch settings.Protocol {
		case "socks5":
			var authentication *proxy.Auth
			if settings.Username != "" {
				authentication = &proxy.Auth{User: settings.Username, Password: settings.Password}
			}
			socks, err := proxy.SOCKS5("tcp", settings.Address(), authentication, dialer)
			if err != nil {
				return nil, fmt.Errorf("preparing the SOCKS5 proxy: %w", err)
			}
			contextDialer, _ := socks.(proxy.ContextDialer)
			transport.DialContext = func(ctx context.Context, network string, address string) (net.Conn, error) {
				if bypass.matches(address) || contextDialer == nil {
					return dialer.DialContext(ctx, network, address)
				}
				return contextDialer.DialContext(ctx, network, address)
			}
		case "socks4":
			transport.DialContext = func(ctx context.Context, network string, address string) (net.Conn, error) {
				if bypass.matches(address) {
					return dialer.DialContext(ctx, network, address)
				}
				return dialSOCKS4(ctx, dialer, settings, address)
			}
		default:
			proxyURL := &url.URL{Scheme: settings.Protocol, Host: settings.Address()}
			if proxyURL.Scheme != "https" {
				proxyURL.Scheme = "http"
			}
			if settings.Username != "" {
				proxyURL.User = url.UserPassword(settings.Username, settings.Password)
			}
			transport.Proxy = func(request *http.Request) (*url.URL, error) {
				if bypass.matches(request.URL.Host) {
					return nil, nil
				}
				return proxyURL, nil
			}
		}
		return label, nil
	}
	return nil, fmt.Errorf("unknown proxy mode %q", settings.Mode)
}

// bypassList holds host patterns that skip the proxy.
type bypassList []string

func parseBypass(text string) bypassList {
	patterns := bypassList{}
	for _, part := range strings.FieldsFunc(text, func(character rune) bool { return character == ',' || character == ';' || character == ' ' }) {
		if trimmed := strings.ToLower(strings.TrimSpace(part)); trimmed != "" {
			patterns = append(patterns, trimmed)
		}
	}
	return patterns
}

func (patterns bypassList) matches(hostAndPort string) bool {
	host := strings.ToLower(hostAndPort)
	if splitHost, _, err := net.SplitHostPort(host); err == nil {
		host = splitHost
	}
	for _, pattern := range patterns {
		if pattern == "<local>" && !strings.Contains(host, ".") {
			return true
		}
		if strings.HasPrefix(pattern, ".") {
			pattern = "*" + pattern
		}
		if matched, _ := path.Match(pattern, host); matched {
			return true
		}
		if strings.HasPrefix(pattern, "*.") && host == strings.TrimPrefix(pattern, "*.") {
			return true
		}
	}
	return false
}

// dialSOCKS4 opens a connection through a SOCKS4a proxy.
func dialSOCKS4(ctx context.Context, dialer *net.Dialer, settings ProxySettings, address string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return nil, err
	}
	connection, err := dialer.DialContext(ctx, "tcp", settings.Address())
	if err != nil {
		return nil, err
	}
	request := []byte{4, 1, 0, 0}
	binary.BigEndian.PutUint16(request[2:], uint16(port))
	if ip := net.ParseIP(host).To4(); ip != nil {
		request = append(request, ip...)
		request = append(request, []byte(settings.Username)...)
		request = append(request, 0)
	} else {
		// SOCKS4a: an invalid address asks the proxy to resolve the name.
		request = append(request, 0, 0, 0, 1)
		request = append(request, []byte(settings.Username)...)
		request = append(request, 0)
		request = append(request, []byte(host)...)
		request = append(request, 0)
	}
	if _, err := connection.Write(request); err != nil {
		connection.Close()
		return nil, err
	}
	reply := make([]byte, 8)
	if _, err := io.ReadFull(connection, reply); err != nil {
		connection.Close()
		return nil, err
	}
	const granted = 0x5a
	if reply[1] != granted {
		connection.Close()
		return nil, fmt.Errorf("the SOCKS4 proxy refused the connection (code %d)", reply[1])
	}
	return connection, nil
}

// systemProxies caches the system settings for a short while.
type systemProxies struct {
	http   *url.URL
	https  *url.URL
	bypass bypassList
	readAt time.Time
}

var (
	systemProxyMutex sync.Mutex
	systemProxyCache *systemProxies
)

// systemProxyLifetime is how long the system settings are reused.
const systemProxyLifetime = 30 * time.Second

func systemProxy() *systemProxies {
	systemProxyMutex.Lock()
	defer systemProxyMutex.Unlock()
	if systemProxyCache != nil && time.Since(systemProxyCache.readAt) < systemProxyLifetime {
		return systemProxyCache
	}
	systemProxyCache = readSystemProxy()
	systemProxyCache.readAt = time.Now()
	return systemProxyCache
}

func (proxies *systemProxies) forRequest(target *url.URL) (*url.URL, error) {
	if proxies.bypass.matches(target.Host) {
		return nil, nil
	}
	if target.Scheme == "https" && proxies.https != nil {
		return proxies.https, nil
	}
	if target.Scheme == "http" && proxies.http != nil {
		return proxies.http, nil
	}
	return nil, nil
}

// readSystemProxy reads macOS's settings through scutil, which needs no
// cgo, and the usual environment variables elsewhere or as a fallback.
func readSystemProxy() *systemProxies {
	proxies := &systemProxies{bypass: parseBypass("localhost,127.0.0.1,::1")}
	if runtime.GOOS == "darwin" {
		if output, err := exec.Command("/usr/sbin/scutil", "--proxy").Output(); err == nil {
			parseScutil(string(output), proxies)
		}
	}
	if proxies.http == nil {
		proxies.http = environmentProxy("HTTP_PROXY", "http_proxy")
	}
	if proxies.https == nil {
		proxies.https = environmentProxy("HTTPS_PROXY", "https_proxy")
	}
	if noProxy := firstEnvironment("NO_PROXY", "no_proxy"); noProxy != "" {
		proxies.bypass = append(proxies.bypass, parseBypass(noProxy)...)
	}
	return proxies
}

func firstEnvironment(names ...string) string {
	for _, name := range names {
		if value := os.Getenv(name); value != "" {
			return value
		}
	}
	return ""
}

func environmentProxy(names ...string) *url.URL {
	value := firstEnvironment(names...)
	if value == "" {
		return nil
	}
	if !strings.Contains(value, "://") {
		value = "http://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return nil
	}
	return parsed
}

// parseScutil reads the dictionary printed by "scutil --proxy".
func parseScutil(output string, proxies *systemProxies) {
	values := map[string]string{}
	exceptions := []string{}
	inExceptions := false
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "ExceptionsList") {
			inExceptions = true
			continue
		}
		if inExceptions {
			if line == "}" {
				inExceptions = false
				continue
			}
			if _, value, found := strings.Cut(line, " : "); found {
				exceptions = append(exceptions, strings.TrimSpace(value))
			}
			continue
		}
		if key, value, found := strings.Cut(line, " : "); found {
			values[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	if values["HTTPEnable"] == "1" && values["HTTPProxy"] != "" {
		proxies.http = &url.URL{Scheme: "http", Host: net.JoinHostPort(values["HTTPProxy"], defaultText(values["HTTPPort"], "80"))}
	}
	if values["HTTPSEnable"] == "1" && values["HTTPSProxy"] != "" {
		proxies.https = &url.URL{Scheme: "http", Host: net.JoinHostPort(values["HTTPSProxy"], defaultText(values["HTTPSPort"], "443"))}
	}
	proxies.bypass = append(proxies.bypass, parseBypass(strings.Join(exceptions, ","))...)
	if values["ExcludeSimpleHostnames"] == "1" {
		proxies.bypass = append(proxies.bypass, "<local>")
	}
}

func defaultText(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// SystemProxyDescription names the system proxy for the status bar.
func SystemProxyDescription() string {
	proxies := systemProxy()
	if proxies.https != nil {
		return proxies.https.Host
	}
	if proxies.http != nil {
		return proxies.http.Host
	}
	return ""
}
