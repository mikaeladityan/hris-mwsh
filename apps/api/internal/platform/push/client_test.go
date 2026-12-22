package push_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/push"
)

// BR37, AC57 (client part): the dialer sees the address that the socket uses, so a name that
// resolves to a non-public address is refused too (DNS rebinding).
func TestControlPublicOnlyRefusesNonPublicAddresses(t *testing.T) {
	blocked := map[string]string{
		"IPv4 loopback":                "127.0.0.1:443",
		"IPv4 loopback, other octet":   "127.8.9.10:443",
		"IPv6 loopback":                "[::1]:443",
		"RFC 1918 10/8":                "10.0.0.1:443",
		"RFC 1918 172.16/12 start":     "172.16.0.1:443",
		"RFC 1918 172.16/12 end":       "172.31.255.254:443",
		"RFC 1918 192.168/16":          "192.168.1.1:443",
		"IPv4 link-local, metadata":    "169.254.169.254:443",
		"IPv6 link-local":              "[fe80::1]:443",
		"IPv6 unique-local fc00::/7":   "[fc00::1]:443",
		"IPv6 unique-local fd00::/8":   "[fd12:3456::1]:443",
		"IPv4 unspecified":             "0.0.0.0:443",
		"IPv6 unspecified":             "[::]:443",
		"IPv4 this-network 0/8":        "0.1.2.3:443",
		"IPv4 multicast":               "224.0.0.1:443",
		"IPv6 multicast":               "[ff02::1]:443",
		"shared address 100.64/10":     "100.64.0.1:443",
		"shared address 100.64/10 end": "100.127.255.254:443",
		"IPv4-mapped loopback":         "[::ffff:127.0.0.1]:443",
		"IPv4-mapped private":          "[::ffff:10.0.0.1]:443",

		// S21 (T17 finding 1): special-use ranges that Go does not classify as private.
		"benchmark 198.18/15 start":        "198.18.0.1:443",
		"benchmark 198.18/15 end":          "198.19.255.255:443",
		"IETF protocol 192.0.0/24":         "192.0.0.8:443",
		"reserved 240/4 start":             "240.0.0.1:443",
		"reserved 240/4 end":               "255.255.255.254:443",
		"limited broadcast":                "255.255.255.255:443",
		"IPv6 documentation 2001:db8::/32": "[2001:db8::1]:443",
		"IPv6 documentation end":           "[2001:db8:ffff::1]:443",
		"IPv4-compatible ::/96":            "[::7f00:1]:443",
		"IPv4-compatible public-looking":   "[::5db8:d822]:443",
		"NAT64 with loopback":              "[64:ff9b::7f00:1]:443",
		"NAT64 with RFC 1918":              "[64:ff9b::a00:1]:443",
		"NAT64 with metadata address":      "[64:ff9b::a9fe:a9fe]:443",
		"6to4 with loopback":               "[2002:7f00:1::1]:443",
		"6to4 with RFC 1918":               "[2002:c0a8:101::1]:443",
		"6to4 with metadata address":       "[2002:a9fe:a9fe::1]:443",
	}
	for name, address := range blocked {
		err := push.ControlPublicOnly("tcp", address, nil)
		if !errors.Is(err, push.ErrBlockedAddress) {
			t.Errorf("%s (%s): err = %v, want ErrBlockedAddress", name, address, err)
		}
	}
}

func TestControlPublicOnlyAllowsPublicAddresses(t *testing.T) {
	allowed := map[string]string{
		"public IPv4":                      "93.184.216.34:443",
		"public IPv6":                      "[2606:2800:220:1:248:1893:25c8:1946]:443",
		"just below 100.64/10":             "100.63.255.255:443",
		"just above 100.64/10":             "100.128.0.0:443",
		"just below 172.16/12":             "172.15.255.255:443",
		"just above 172.16/12":             "172.32.0.1:443",
		"just below 192.168/16":            "192.167.255.255:443",
		"just above 192.168/16":            "192.169.0.1:443",
		"IPv4-mapped public":               "[::ffff:93.184.216.34]:443",
		"public IPv6 next to unique-local": "[fe00::1]:443",

		"just below 198.18/15":         "198.17.255.255:443",
		"just above 198.18/15":         "198.20.0.0:443",
		"just below 192.0.0/24":        "191.255.255.255:443",
		"just above 192.0.0/24":        "192.0.1.1:443",
		"last public IPv4 below 240/4": "223.255.255.254:443",
		"just below 2001:db8::/32":     "[2001:db7:ffff::1]:443",
		"just above 2001:db8::/32":     "[2001:db9::1]:443",
		"NAT64 with a public IPv4":     "[64:ff9b::5db8:d822]:443",
		"6to4 with a public IPv4":      "[2002:5db8:d822::1]:443",
		"public IPv6 next to NAT64":    "[64:ff9c::1]:443",
		"public IPv6 next to 6to4":     "[2003::1]:443",
	}
	for name, address := range allowed {
		if err := push.ControlPublicOnly("tcp", address, nil); err != nil {
			t.Errorf("%s (%s): err = %v, want no error", name, address, err)
		}
	}
}

func TestControlPublicOnlyRefusesAnAddressItCannotRead(t *testing.T) {
	for _, address := range []string{"", "not-an-address", "example.com:443", "93.184.216.34"} {
		if err := push.ControlPublicOnly("tcp", address, nil); err == nil {
			t.Errorf("address %q must be refused (fail closed)", address)
		}
	}
}

// BR37: the real client reaches no loopback server, and the request never leaves the process.
func TestHTTPClientRefusesALoopbackServer(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)

	resp, err := push.NewHTTPClient().Post(srv.URL, "application/octet-stream", nil)
	if resp != nil {
		resp.Body.Close()
	}

	if !errors.Is(err, push.ErrBlockedAddress) {
		t.Fatalf("err = %v, want ErrBlockedAddress", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("the server saw %d requests, want 0", hits.Load())
	}
}

// BR37: the client follows no redirect. A redirect to a private address is the classic SSRF step.
func TestRefuseRedirectStopsEveryRedirect(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { targetHits.Add(1) }))
	t.Cleanup(target.Close)
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirector.Close)
	// A plain client reaches the loopback servers, so this test isolates the redirect rule.
	plain := &http.Client{CheckRedirect: push.RefuseRedirect}

	resp, err := plain.Post(redirector.URL, "application/octet-stream", nil)
	if resp != nil {
		resp.Body.Close()
	}

	if !errors.Is(err, push.ErrRedirectRefused) {
		t.Fatalf("err = %v, want ErrRedirectRefused", err)
	}
	if targetHits.Load() != 0 {
		t.Fatalf("the redirect target saw %d requests, want 0", targetHits.Load())
	}
}

func TestHTTPClientIsBuiltWithTheRedirectRuleAndATimeout(t *testing.T) {
	c := push.NewHTTPClient()

	if c.CheckRedirect == nil {
		t.Fatal("CheckRedirect must refuse redirects")
	}
	if err := c.CheckRedirect(&http.Request{}, []*http.Request{{}}); !errors.Is(err, push.ErrRedirectRefused) {
		t.Fatalf("CheckRedirect err = %v, want ErrRedirectRefused", err)
	}
	if c.Timeout != 10*time.Second {
		t.Fatalf("Timeout = %v, want 10s", c.Timeout)
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok || tr.Proxy != nil {
		t.Fatalf("Transport = %T with proxy set, want a *http.Transport with no proxy: a proxy would hide the real address from the dialer", c.Transport)
	}
}
