// Package cookies keeps the cookie jar: one jar for the app, in the
// database. Set-Cookie responses are stored and matching cookies are sent,
// following the domain, path, Secure and expiry rules.
package cookies

import (
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"

	"rivet/src/domain"
	"rivet/src/shared/database"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/preferences"
)

// Setting keys.
const (
	storeKey       = "cookies.store"
	sendKey        = "cookies.send"
	clearOnExitKey = "cookies.clear_on_exit"
)

// Settings are the cookie preferences.
type Settings struct {
	Store       bool `json:"store"`
	Send        bool `json:"send"`
	ClearOnExit bool `json:"clearOnExit"`
}

// Service is bound to the frontend as Cookies.
type Service struct {
	database  *sql.DB
	settings  preferences.Store
	publisher eventbus.Publisher
	mutex     sync.Mutex
	now       func() time.Time
}

// NewService returns the cookie service.
func NewService(connection *sql.DB, settings preferences.Store, publisher eventbus.Publisher) *Service {
	return &Service{database: connection, settings: settings, publisher: publisher, now: time.Now}
}

// Settings returns the cookie preferences.
func (service *Service) Settings() Settings {
	return Settings{
		Store:       preferences.Bool(service.settings, storeKey, true),
		Send:        preferences.Bool(service.settings, sendKey, true),
		ClearOnExit: preferences.Bool(service.settings, clearOnExitKey, false),
	}
}

// SaveSettings stores the cookie preferences.
func (service *Service) SaveSettings(settings Settings) error {
	for key, value := range map[string]bool{storeKey: settings.Store, sendKey: settings.Send, clearOnExitKey: settings.ClearOnExit} {
		if err := preferences.SetBool(service.settings, key, value); err != nil {
			return err
		}
	}
	service.publisher.Publish(domain.EventSettingsChanged, domain.SettingsChangedEvent{Feature: "cookies"})
	return nil
}

// DomainSummary is a domain of the jar with its cookie count.
type DomainSummary struct {
	Domain string `json:"domain"`
	Count  int    `json:"count"`
}

// Domains lists the domains of the jar.
func (service *Service) Domains() ([]DomainSummary, error) {
	service.purgeExpired()
	rows, err := service.database.Query(`SELECT domain, COUNT(*) FROM cookies GROUP BY domain ORDER BY domain`)
	if err != nil {
		return nil, fmt.Errorf("reading the cookies: %w", err)
	}
	defer rows.Close()
	summaries := []DomainSummary{}
	for rows.Next() {
		var summary DomainSummary
		if err := rows.Scan(&summary.Domain, &summary.Count); err != nil {
			return nil, err
		}
		summaries = append(summaries, summary)
	}
	return summaries, rows.Err()
}

// ForDomain lists the cookies of a domain.
func (service *Service) ForDomain(cookieDomain string) ([]domain.Cookie, error) {
	return service.query(`WHERE domain = ? ORDER BY path, name`, cookieDomain)
}

// All lists every cookie.
func (service *Service) All() ([]domain.Cookie, error) {
	return service.query(`ORDER BY domain, path, name`)
}

func (service *Service) query(condition string, arguments ...any) ([]domain.Cookie, error) {
	rows, err := service.database.Query(`SELECT domain, host_only, path, name, value, expires_at, secure, http_only, same_site, created_at FROM cookies `+condition, arguments...)
	if err != nil {
		return nil, fmt.Errorf("reading the cookies: %w", err)
	}
	defer rows.Close()
	cookies := []domain.Cookie{}
	for rows.Next() {
		var cookie domain.Cookie
		var expires, sameSite sql.NullString
		var created string
		if err := rows.Scan(&cookie.Domain, &cookie.HostOnly, &cookie.Path, &cookie.Name, &cookie.Value, &expires, &cookie.Secure, &cookie.HTTPOnly, &sameSite, &created); err != nil {
			return nil, err
		}
		if expires.Valid && expires.String != "" {
			parsed := database.ParseTime(expires.String)
			cookie.ExpiresAt = &parsed
		}
		cookie.SameSite = sameSite.String
		cookie.CreatedAt = database.ParseTime(created)
		cookies = append(cookies, cookie)
	}
	return cookies, rows.Err()
}

// Save adds or replaces a cookie, from the cookies dialog or a script.
func (service *Service) Save(cookie domain.Cookie) error {
	cookie.Domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(cookie.Domain)), ".")
	if cookie.Domain == "" || strings.TrimSpace(cookie.Name) == "" {
		return failures.New(failures.KindInvalidInput, "A cookie needs a domain and a name.")
	}
	if cookie.Path == "" {
		cookie.Path = "/"
	}
	if cookie.CreatedAt.IsZero() {
		cookie.CreatedAt = service.now()
	}
	if err := service.upsert(cookie); err != nil {
		return err
	}
	service.changed(cookie.Domain)
	return nil
}

func (service *Service) upsert(cookie domain.Cookie) error {
	var expires any
	if cookie.ExpiresAt != nil {
		expires = database.FormatTime(*cookie.ExpiresAt)
	}
	_, err := service.database.Exec(`INSERT INTO cookies (domain, host_only, path, name, value, expires_at, secure, http_only, same_site, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (domain, path, name) DO UPDATE SET host_only = excluded.host_only, value = excluded.value, expires_at = excluded.expires_at,
		secure = excluded.secure, http_only = excluded.http_only, same_site = excluded.same_site`,
		cookie.Domain, cookie.HostOnly, cookie.Path, cookie.Name, cookie.Value, expires, cookie.Secure, cookie.HTTPOnly, cookie.SameSite, database.FormatTime(cookie.CreatedAt))
	if err != nil {
		return fmt.Errorf("saving the cookie: %w", err)
	}
	return nil
}

// Delete removes one cookie.
func (service *Service) Delete(cookieDomain string, cookiePath string, name string) error {
	if _, err := service.database.Exec(`DELETE FROM cookies WHERE domain = ? AND path = ? AND name = ?`, cookieDomain, cookiePath, name); err != nil {
		return err
	}
	service.changed(cookieDomain)
	return nil
}

// DeleteDomain removes every cookie of a domain.
func (service *Service) DeleteDomain(cookieDomain string) error {
	if _, err := service.database.Exec(`DELETE FROM cookies WHERE domain = ?`, cookieDomain); err != nil {
		return err
	}
	service.changed(cookieDomain)
	return nil
}

// Clear empties the jar.
func (service *Service) Clear() error {
	if _, err := service.database.Exec(`DELETE FROM cookies`); err != nil {
		return err
	}
	service.changed()
	return nil
}

// CountFor counts the cookies that would be sent to an address.
func (service *Service) CountFor(address string) int {
	target, err := url.Parse(address)
	if err != nil || target.Host == "" {
		return 0
	}
	return len(service.matching(target))
}

// ForURL returns the cookies that would be sent to an address.
//
//wails:ignore
func (service *Service) ForURL(address string) []domain.Cookie {
	target, err := url.Parse(address)
	if err != nil || target.Host == "" {
		return []domain.Cookie{}
	}
	return service.matching(target)
}

// ClearOnExit empties the jar when the setting asks for it.
//
//wails:ignore
func (service *Service) ClearOnExit() {
	if service.Settings().ClearOnExit {
		_ = service.Clear()
	}
}

func (service *Service) changed(domains ...string) {
	if domains == nil {
		domains = []string{}
	}
	service.publisher.Publish(domain.EventCookiesChanged, domain.CookiesChangedEvent{Domains: domains})
}

func (service *Service) purgeExpired() {
	_, _ = service.database.Exec(`DELETE FROM cookies WHERE expires_at IS NOT NULL AND expires_at != '' AND expires_at < ?`, database.FormatTime(service.now()))
}

// Jar is the http.CookieJar of a send, honouring the store and send
// settings.
//
//wails:ignore
func (service *Service) Jar() http.CookieJar {
	settings := service.Settings()
	if !settings.Store && !settings.Send {
		return nil
	}
	return &jar{service: service, store: settings.Store, send: settings.Send}
}

type jar struct {
	service *Service
	store   bool
	send    bool
}

// SetCookies stores the cookies of a response.
func (jar *jar) SetCookies(target *url.URL, cookies []*http.Cookie) {
	if !jar.store || len(cookies) == 0 {
		return
	}
	jar.service.SetFromResponse(target, cookies)
}

// Cookies returns the cookies to send.
func (jar *jar) Cookies(target *url.URL) []*http.Cookie {
	if !jar.send {
		return nil
	}
	matched := jar.service.matching(target)
	result := make([]*http.Cookie, 0, len(matched))
	for _, cookie := range matched {
		result = append(result, &http.Cookie{Name: cookie.Name, Value: cookie.Value})
	}
	return result
}

// SetFromResponse applies Set-Cookie headers received from target.
//
//wails:ignore
func (service *Service) SetFromResponse(target *url.URL, cookies []*http.Cookie) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	host := hostname(target)
	changedDomains := map[string]bool{}
	now := service.now()
	for _, received := range cookies {
		cookie := domain.Cookie{Name: received.Name, Value: received.Value, Secure: received.Secure, HTTPOnly: received.HttpOnly, CreatedAt: now}
		cookie.SameSite = sameSiteName(received.SameSite)
		if received.Domain == "" {
			cookie.Domain, cookie.HostOnly = host, true
		} else {
			cookieDomain := strings.TrimPrefix(strings.ToLower(received.Domain), ".")
			if !domainMatches(host, cookieDomain) {
				continue
			}
			// A cookie for a public suffix (".com") is refused unless the
			// host is that suffix itself.
			if suffix, _ := publicsuffix.PublicSuffix(cookieDomain); suffix == cookieDomain && cookieDomain != host {
				continue
			}
			cookie.Domain = cookieDomain
		}
		cookie.Path = received.Path
		if cookie.Path == "" || !strings.HasPrefix(cookie.Path, "/") {
			cookie.Path = defaultPath(target.Path)
		}
		switch {
		case received.MaxAge < 0:
			_, _ = service.database.Exec(`DELETE FROM cookies WHERE domain = ? AND path = ? AND name = ?`, cookie.Domain, cookie.Path, cookie.Name)
			changedDomains[cookie.Domain] = true
			continue
		case received.MaxAge > 0:
			expires := now.Add(time.Duration(received.MaxAge) * time.Second)
			cookie.ExpiresAt = &expires
		case !received.Expires.IsZero():
			expires := received.Expires
			if !expires.After(now) {
				_, _ = service.database.Exec(`DELETE FROM cookies WHERE domain = ? AND path = ? AND name = ?`, cookie.Domain, cookie.Path, cookie.Name)
				changedDomains[cookie.Domain] = true
				continue
			}
			cookie.ExpiresAt = &expires
		}
		if err := service.upsert(cookie); err == nil {
			changedDomains[cookie.Domain] = true
		}
	}
	if len(changedDomains) > 0 {
		names := []string{}
		for name := range changedDomains {
			names = append(names, name)
		}
		sort.Strings(names)
		service.changed(names...)
	}
}

// matching returns the cookies of the jar for a URL, longest path first.
func (service *Service) matching(target *url.URL) []domain.Cookie {
	host := hostname(target)
	secure := target.Scheme == "https" || target.Scheme == "wss" || host == "localhost" || host == "127.0.0.1"
	requestPath := target.Path
	if requestPath == "" {
		requestPath = "/"
	}
	candidates, err := service.query(`WHERE domain = ? OR ? LIKE '%.' || domain`, host, host)
	if err != nil {
		return []domain.Cookie{}
	}
	now := service.now()
	matched := []domain.Cookie{}
	for _, cookie := range candidates {
		if cookie.HostOnly && cookie.Domain != host {
			continue
		}
		if !cookie.HostOnly && !domainMatches(host, cookie.Domain) {
			continue
		}
		if cookie.Secure && !secure {
			continue
		}
		if cookie.ExpiresAt != nil && !cookie.ExpiresAt.After(now) {
			continue
		}
		if !pathMatches(requestPath, cookie.Path) {
			continue
		}
		matched = append(matched, cookie)
	}
	sort.SliceStable(matched, func(left, right int) bool {
		if len(matched[left].Path) != len(matched[right].Path) {
			return len(matched[left].Path) > len(matched[right].Path)
		}
		return matched[left].CreatedAt.Before(matched[right].CreatedAt)
	})
	return matched
}

func hostname(target *url.URL) string {
	host := strings.ToLower(target.Hostname())
	return strings.TrimSuffix(host, ".")
}

// domainMatches follows RFC 6265 5.1.3.
func domainMatches(host string, cookieDomain string) bool {
	if host == cookieDomain {
		return true
	}
	if net.ParseIP(host) != nil {
		return false
	}
	return strings.HasSuffix(host, "."+cookieDomain)
}

// pathMatches follows RFC 6265 5.1.4.
func pathMatches(requestPath string, cookiePath string) bool {
	if requestPath == cookiePath {
		return true
	}
	if strings.HasPrefix(requestPath, cookiePath) {
		return strings.HasSuffix(cookiePath, "/") || requestPath[len(cookiePath)] == '/'
	}
	return false
}

// defaultPath follows RFC 6265 5.1.4.
func defaultPath(requestPath string) string {
	if requestPath == "" || requestPath[0] != '/' {
		return "/"
	}
	directory := path.Dir(requestPath)
	if directory == "." || directory == "" {
		return "/"
	}
	if strings.Count(requestPath, "/") == 1 {
		return "/"
	}
	return directory
}

func sameSiteName(mode http.SameSite) string {
	switch mode {
	case http.SameSiteLaxMode:
		return "Lax"
	case http.SameSiteStrictMode:
		return "Strict"
	case http.SameSiteNoneMode:
		return "None"
	}
	return ""
}
