package devicesession_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// data.md → Device sessions: the label is made once at sign-in from the user agent, and it holds no user text.
func TestLabel(t *testing.T) {
	cases := map[string]string{
		"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Mobile Safari/537.36":                      "Chrome di Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1":    "Safari di iPhone",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/126.0.0.0 Mobile/15E148 Safari/604.1": "Chrome di iPhone",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36 Edg/126.0.0.0":              "Edge di Windows",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:127.0) Gecko/20100101 Firefox/127.0":                                                           "Firefox di Windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15":                      "Safari di Mac",
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36":                                      "Chrome di Linux",
		"go-test/1.0": devicesession.UnknownLabel,
		"":            devicesession.UnknownLabel,
		"unknown":     devicesession.UnknownLabel,
	}
	for ua, want := range cases {
		if got := devicesession.Label(ua); got != want {
			t.Errorf("Label(%q) = %q, want %q", ua, got, want)
		}
	}
}

func TestLabelNeverEchoesTheUserAgent(t *testing.T) {
	got := devicesession.Label("<script>alert(1)</script> Chrome/1 " + strings.Repeat("x", 600))
	if got != "Chrome" || len(got) > 80 {
		t.Fatalf("label = %q", got)
	}
}

// OI3: the BFF forwards the browser user agent in X-Client-User-Agent; a request without it falls back to the header.
func TestDeviceFromPrefersTheForwardedUserAgent(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Header.Set("User-Agent", "node-fetch")
	if got := devicesession.DeviceFrom(r).UserAgent; got != "node-fetch" {
		t.Fatalf("without the header: %q", got)
	}
	r.Header.Set(middleware.HeaderClientUserAgent, "Mozilla/5.0 (iPhone) Safari/604.1")
	if got := devicesession.DeviceFrom(r).UserAgent; got != "Mozilla/5.0 (iPhone) Safari/604.1" {
		t.Fatalf("with the header: %q", got)
	}
	r.Header.Set(middleware.HeaderClientUserAgent, strings.Repeat("a", 600))
	if got := devicesession.DeviceFrom(r).UserAgent; len(got) != devicesession.MaxUserAgent {
		t.Fatalf("length = %d, want %d", len(got), devicesession.MaxUserAgent)
	}
}
