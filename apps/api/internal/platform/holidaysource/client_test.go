package holidaysource

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
)

// The tests use an httptest TLS server on a local address and never a real host. The default client refuses a local
// address, so a test that needs a reply injects the client of the server (newWithHTTP), and one test builds the real
// client to prove the refusal.

func testConfig(url string) Config {
	return Config{URL: url, Timeout: 2 * time.Second, MaxBytes: 1024}
}

func serverClient(srv *httptest.Server) *http.Client {
	hc := srv.Client()
	hc.CheckRedirect = push.RefuseRedirect
	hc.Timeout = 2 * time.Second
	return hc
}

func fetchFrom(t *testing.T, handler http.HandlerFunc, cfgEdit func(*Config)) ([]byte, error) {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	cfg := testConfig(srv.URL + "/public/basic.ics")
	if cfgEdit != nil {
		cfgEdit(&cfg)
	}
	c, err := newWithHTTP(cfg, serverClient(srv))
	if err != nil {
		t.Fatal(err)
	}
	return c.Fetch(context.Background())
}

// C-AC47 positive control: a good answer returns the body.
func TestFetchReturnsTheBodyOfAGoodAnswer(t *testing.T) {
	body, err := fetchFrom(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = w.Write([]byte("BEGIN:VCALENDAR\nEND:VCALENDAR\n"))
	}, nil)
	if err != nil || string(body) != "BEGIN:VCALENDAR\nEND:VCALENDAR\n" {
		t.Fatalf("body = %q, err = %v", body, err)
	}
}

// S23: the request is a plain GET with no header that holds user data.
func TestFetchSendsAPlainGetWithoutUserData(t *testing.T) {
	var (
		mu  sync.Mutex
		got http.Header
		m   string
	)
	_, err := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got, m = r.Header.Clone(), r.Method
		mu.Unlock()
		_, _ = w.Write([]byte("x"))
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if m != http.MethodGet {
		t.Fatalf("method = %s", m)
	}
	for _, name := range []string{"Cookie", "Authorization", "X-Forwarded-For", "Referer", "X-Request-Id"} {
		if got.Get(name) != "" {
			t.Errorf("header %s = %q, want none", name, got.Get(name))
		}
	}
	if got.Get("User-Agent") != "holiday-sync" || !strings.Contains(got.Get("Accept"), "text/calendar") {
		t.Errorf("User-Agent = %q, Accept = %q", got.Get("User-Agent"), got.Get("Accept"))
	}
}

// C-AC47: a redirect is not followed, even to a host of the same server.
func TestFetchRefusesARedirect(t *testing.T) {
	var hits int
	var mu sync.Mutex
	_, err := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		if r.URL.Path == "/public/basic.ics" {
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("x"))
	}, nil)
	if !errors.Is(err, ErrRedirect) {
		t.Fatalf("err = %v, want ErrRedirect", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if hits != 1 {
		t.Fatalf("server hits = %d, want 1: the redirect target is never requested", hits)
	}
}

// BR30: only a 200 answer is a file.
func TestFetchRefusesAStatusOtherThan200(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusInternalServerError, http.StatusNoContent} {
		_, err := fetchFrom(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }, nil)
		if !errors.Is(err, ErrStatus) {
			t.Errorf("status %d: err = %v, want ErrStatus", status, err)
		}
	}
}

// C-AC47, S23: the size cap holds with and without a Content-Length. A body of exactly the cap passes.
func TestFetchRefusesABodyOverTheSizeCap(t *testing.T) {
	big := strings.Repeat("a", 1025)
	exact := strings.Repeat("a", 1024)

	_, err := fetchFrom(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(big)) }, nil)
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("with Content-Length: err = %v, want ErrTooLarge", err)
	}
	_, err = fetchFrom(t, func(w http.ResponseWriter, _ *http.Request) {
		f := w.(http.Flusher)
		for i := 0; i < len(big); i += 100 {
			end := min(i+100, len(big))
			_, _ = w.Write([]byte(big[i:end]))
			f.Flush() // chunked: no Content-Length
		}
	}, nil)
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("chunked: err = %v, want ErrTooLarge", err)
	}
	body, err := fetchFrom(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(exact)) }, nil)
	if err != nil || len(body) != 1024 {
		t.Errorf("exact cap: len = %d, err = %v, want a pass", len(body), err)
	}
}

// S23: a slow source ends at the time limit.
func TestFetchStopsAtTheTimeLimit(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	t.Cleanup(srv.Close)
	hc := serverClient(srv)
	hc.Timeout = 150 * time.Millisecond
	c, err := newWithHTTP(testConfig(srv.URL), hc)
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	_, err = c.Fetch(context.Background())

	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("err = %v after %s, want a timeout error within the limit", err, time.Since(start))
	}
}

// S21, C-AC47: the real client refuses a host that resolves to a non-public address. The same server answers when a
// test injects its client, so the refusal comes from the dialer and not from the server.
func TestTheRealClientRefusesANonPublicAddress(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	t.Cleanup(srv.Close)

	control, err := newWithHTTP(testConfig(srv.URL), serverClient(srv))
	if err != nil {
		t.Fatal(err)
	}
	if body, err := control.Fetch(context.Background()); err != nil || string(body) != "ok" {
		t.Fatalf("control: body = %q, err = %v", body, err)
	}

	production, err := New(testConfig(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := production.Fetch(context.Background()); !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("err = %v, want ErrBlockedAddress", err)
	}
}

// C-AC47: an unset URL is "not configured". Only an https URL with a host and no user information is accepted.
func TestNewChecksTheURL(t *testing.T) {
	if _, err := New(Config{Timeout: time.Second, MaxBytes: 10}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("empty URL: err = %v, want ErrNotConfigured", err)
	}
	for _, bad := range []string{
		"http://calendar.example.test/a.ics", "ftp://calendar.example.test/a.ics", "//calendar.example.test/a.ics",
		"calendar.example.test/a.ics", "https:///a.ics", "https://user:pass@calendar.example.test/a.ics", "https://%zz", "file:///etc/passwd",
	} {
		if _, err := New(Config{URL: bad, Timeout: time.Second, MaxBytes: 10}); !errors.Is(err, ErrUnsafeURL) {
			t.Errorf("%q: err = %v, want ErrUnsafeURL", bad, err)
		}
	}
	c, err := New(Config{URL: "https://calendar.example.test/public/basic.ics?x=1", Timeout: time.Second, MaxBytes: 10})
	if err != nil {
		t.Fatalf("a good URL: %v", err)
	}
	if c.Host() != "calendar.example.test" {
		t.Fatalf("Host = %q, want the host name only", c.Host())
	}
	if _, err := New(Config{URL: "https://calendar.example.test/a.ics", Timeout: 0, MaxBytes: 10}); err == nil {
		t.Fatal("a zero timeout was accepted")
	}
}
