// Package middleware holds the request middleware of the API (ADR 0031 §6): the BFF credential,
// the client IP, the rate limit, the body limit, authenticate, requireActive, the permission checks,
// and the request validator that reads the OpenAPI spec.
//
// A middleware is an httpx.Middleware, so a route composes them with httpx.Chain. The order of a
// protected route is: Authenticate, RequireActive, RequirePerm, then the request validator, so an
// unauthenticated call answers 401, an unauthorized call 403, and only then a bad body 422 (plan N4).
package middleware

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Header names between the BFF and the API (decided with the web track).
const (
	// HeaderBFFSecret carries the shared secret of the BFF (BR3).
	HeaderBFFSecret = "X-BFF-Secret" //nolint:gosec // a header name, not a credential
	// HeaderClientIP carries the IP address that the BFF saw (BR7). Only an authenticated BFF may send it.
	HeaderClientIP = "X-Client-IP"
	// HeaderClientUserAgent carries the user agent of the browser that the BFF saw (session persistence OI3). The API
	// reads it only on a request that passed BFFCredential, as it does X-Client-IP. The reader is a BE task.
	HeaderClientUserAgent = "X-Client-User-Agent"
)

type trustedBFFKey struct{}
type clientIPKey struct{}

// BFFCredential refuses a call without the shared secret with 401 (BR3, AC4). The compare takes the
// same time whatever the input (constant-time on a digest). Put it first in the chain: nothing else
// may run, and no route may answer, before this check. An empty configured secret refuses every call.
func BFFCredential(secret string) httpx.Middleware {
	want := sha256.Sum256([]byte(secret))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := r.Header.Get(HeaderBFFSecret)
			digest := sha256.Sum256([]byte(got))
			if secret == "" || got == "" || subtle.ConstantTimeCompare(digest[:], want[:]) != 1 {
				httpx.WriteError(w, r, httpx.Unauthorized("BFF credential required", ""))
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), trustedBFFKey{}, true)))
		})
	}
}

// ClientIP puts the client IP in the context (BR7, AC8). The BFF credential must pass first. Then the
// IP is the value of X-Client-IP, when it is one plain IP address. Else it is the socket address.
// X-Forwarded-For, Forwarded, and X-Real-IP are never read: a browser can set them.
func ClientIP() httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := socketIP(r)
			if trusted, _ := r.Context().Value(trustedBFFKey{}).(bool); trusted {
				if addr, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(HeaderClientIP))); err == nil {
					ip = addr.WithZone("").Unmap().String()
				}
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientIPKey{}, ip)))
		})
	}
}

// ClientIPFrom returns the client IP that ClientIP stored, or "" when it did not run.
func ClientIPFrom(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey{}).(string)
	return ip
}

func socketIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().String()
	}
	return host
}

// identityIP is the IP for the rate limit bucket: the stored client IP, else the socket address.
func identityIP(r *http.Request) string {
	if ip := ClientIPFrom(r.Context()); ip != "" {
		return ip
	}
	return socketIP(r)
}
