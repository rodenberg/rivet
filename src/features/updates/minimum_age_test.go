package updates

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMinimumReleaseAgeKeepsTheChoices(t *testing.T) {
	service := NewService(memorySettings{}, "0.8.0")
	if days := service.MinimumReleaseAge(); days != 0 {
		t.Fatalf("minimum age = %d; want none until chosen", days)
	}
	if err := service.SetMinimumReleaseAge(3); err != nil {
		t.Fatal(err)
	}
	if days, age := service.MinimumReleaseAge(), MinimumAgeOf(service); days != 3 || age != 72*time.Hour {
		t.Fatalf("minimum age = %d days, %s", days, age)
	}
	if err := service.SetMinimumReleaseAge(2); err == nil {
		t.Fatal("two days should be refused")
	}
}

// releasesServer lists, from newest to oldest, a draft, a prerelease and
// releases published two days, four days and two weeks before now.
func releasesServer(t *testing.T, now time.Time, requested *[]string) *httptest.Server {
	t.Helper()
	day := 24 * time.Hour
	at := func(age time.Duration) string { return now.Add(-age).Format(time.RFC3339) }
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		*requested = append(*requested, request.URL.RequestURI())
		if request.URL.Path == "/repos/acme/app/releases/latest" {
			_, _ = io.WriteString(writer, `{"tag_name":"v1.4.0"}`)
			return
		}
		_, _ = io.WriteString(writer, `[
			{"tag_name":"v1.5.0","draft":true},
			{"tag_name":"v1.5.0-rc.1","prerelease":true,"published_at":"`+at(10*day)+`"},
			{"tag_name":"v1.4.0","published_at":"`+at(2*day)+`"},
			{"tag_name":"v1.3.0","published_at":"`+at(4*day)+`"},
			{"tag_name":"v1.2.0","published_at":"`+at(14*day)+`"}
		]`)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestAgedReleaseTransportOffersTheNewestReleaseOldEnough(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		days   int
		status int
		tag    string
	}{
		{0, http.StatusOK, "v1.4.0"},
		{1, http.StatusOK, "v1.4.0"},
		{3, http.StatusOK, "v1.3.0"},
		{7, http.StatusOK, "v1.2.0"},
		{30, http.StatusNotFound, ""},
	} {
		var requested []string
		server := releasesServer(t, now, &requested)
		client := &http.Client{Transport: agedReleaseTransport{
			base:       http.DefaultTransport,
			minimumAge: func() time.Duration { return time.Duration(test.days) * 24 * time.Hour },
			now:        func() time.Time { return now },
		}}
		response, err := client.Get(server.URL + "/repos/acme/app/releases/latest")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode != test.status || (test.tag != "" && !strings.Contains(string(body), `"tag_name":"`+test.tag+`"`)) {
			t.Errorf("%d days: status %d, body %s; want %d with %s", test.days, response.StatusCode, body, test.status, test.tag)
		}
		if test.days > 0 && requested[0] != "/repos/acme/app/releases?per_page=30" {
			t.Errorf("%d days: requested %v", test.days, requested)
		}
	}
}
