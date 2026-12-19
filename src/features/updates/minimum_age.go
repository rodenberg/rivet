package updates

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// minimumAgeSettingKey stores how many days a release must have been
// published before it is offered.
const minimumAgeSettingKey = "updates.minimumAgeDays"

// minimumAgeChoices are the days a release can be asked to wait: none, a
// day, three days or a week.
var minimumAgeChoices = []int{0, 1, 3, 7}

// releasesPageSize is how many recent releases are read to find one old
// enough, which covers weeks of releases.
const releasesPageSize = 30

// MinimumReleaseAge returns the days a release must have been published
// before it is offered; none until the user chooses otherwise.
func (service *Service) MinimumReleaseAge() int {
	service.mutex.RLock()
	settings := service.settings
	service.mutex.RUnlock()

	if settings == nil {
		return 0
	}
	value, found, err := settings.Get(minimumAgeSettingKey)
	if err != nil || !found {
		return 0
	}
	days, err := strconv.Atoi(value)
	if err != nil || !slices.Contains(minimumAgeChoices, days) {
		return 0
	}
	return days
}

// SetMinimumReleaseAge sets the days a release must have been published
// before it is offered: 0, 1, 3 or 7.
func (service *Service) SetMinimumReleaseAge(days int) error {
	if !slices.Contains(minimumAgeChoices, days) {
		return fmt.Errorf("a release can wait 0, 1, 3 or 7 days, not %d", days)
	}
	service.mutex.RLock()
	settings := service.settings
	service.mutex.RUnlock()

	if settings == nil {
		return ErrNotConfigured
	}
	return settings.Set(minimumAgeSettingKey, strconv.Itoa(days))
}

// MinimumAgeOf is the time a release must have been published before it is
// offered. It is a package function so it does not cross the Wails bridge.
func MinimumAgeOf(service *Service) time.Duration {
	return time.Duration(service.MinimumReleaseAge()) * 24 * time.Hour
}

// agedReleaseTransport answers the request for the latest release with the
// newest release published long enough ago, so the GitHub provider of the
// updater offers it instead. Without a minimum age, requests pass unchanged.
type agedReleaseTransport struct {
	base       http.RoundTripper
	minimumAge func() time.Duration
	now        func() time.Time
}

func (transport agedReleaseTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	minimumAge := transport.minimumAge()
	if minimumAge <= 0 || !strings.HasSuffix(request.URL.Path, "/releases/latest") {
		return transport.base.RoundTrip(request)
	}

	listRequest := request.Clone(request.Context())
	listRequest.URL.Path = strings.TrimSuffix(request.URL.Path, "/latest")
	listRequest.URL.RawPath = ""
	listRequest.URL.RawQuery = "per_page=" + strconv.Itoa(releasesPageSize)
	response, err := transport.base.RoundTrip(listRequest)
	if err != nil || response.StatusCode != http.StatusOK {
		return response, err
	}
	defer func() { _ = response.Body.Close() }()

	release, err := newestReleaseOlderThan(response.Body, transport.now().Add(-minimumAge))
	if err != nil {
		return nil, err
	}
	answer := &http.Response{
		Status:     "200 OK",
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(release)),
		Request:    request,
	}
	if release == nil {
		// The provider reads a missing release as up to date.
		answer.Status, answer.StatusCode = "404 Not Found", http.StatusNotFound
		answer.Body = io.NopCloser(bytes.NewReader(nil))
	}
	return answer, nil
}

// newestReleaseOlderThan finds, in a list of releases from newest to oldest,
// the first published release that is not a prerelease, published before a
// moment. It returns it as GitHub described it, or nil when none is.
func newestReleaseOlderThan(list io.Reader, moment time.Time) ([]byte, error) {
	var releases []json.RawMessage
	if err := json.NewDecoder(list).Decode(&releases); err != nil {
		return nil, fmt.Errorf("github: decode releases list: %w", err)
	}
	for _, raw := range releases {
		var release struct {
			Draft       bool      `json:"draft"`
			Prerelease  bool      `json:"prerelease"`
			PublishedAt time.Time `json:"published_at"`
		}
		if err := json.Unmarshal(raw, &release); err != nil {
			return nil, errors.New("github: decode a release of the list")
		}
		if !release.Draft && !release.Prerelease && !release.PublishedAt.IsZero() && !release.PublishedAt.After(moment) {
			return raw, nil
		}
	}
	return nil, nil
}
