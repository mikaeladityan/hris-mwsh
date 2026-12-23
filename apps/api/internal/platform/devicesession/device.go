package devicesession

import (
	"net/http"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// MaxUserAgent is the longest user agent that a session stores (the column check of auth_sessions).
const MaxUserAgent = 500

// Device is what the request tells about the caller.
type Device struct {
	IP        string
	UserAgent string
}

// DeviceFrom reads the caller from the request. The client IP is the one that the BFF saw (middleware.ClientIP). The
// user agent is the browser's, forwarded by the BFF in X-Client-User-Agent (OI3): the BFF credential middleware runs
// first in every chain, so only the BFF can send it. Without it the header User-Agent of the HTTP client is used.
func DeviceFrom(r *http.Request) Device {
	ip := middleware.ClientIPFrom(r.Context())
	if ip == "" {
		ip = "127.0.0.1"
	}
	ua := strings.TrimSpace(r.Header.Get(middleware.HeaderClientUserAgent))
	if ua == "" {
		ua = r.Header.Get("User-Agent")
	}
	if ua == "" {
		ua = "unknown"
	}
	if runes := []rune(ua); len(runes) > MaxUserAgent {
		ua = string(runes[:MaxUserAgent])
	}
	return Device{IP: ip, UserAgent: ua}
}
