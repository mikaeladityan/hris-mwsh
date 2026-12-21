package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

func limiter(t *testing.T, o middleware.RateLimitOptions) http.Handler {
	t.Helper()
	o.Redis = dbtest.Redis(t, redisSlot)
	if o.Namespace == "" {
		o.Namespace = "test"
	}
	if o.Window == 0 {
		o.Window = 10 * time.Second
	}
	if o.BlockDuration == 0 {
		o.BlockDuration = 30 * time.Second
	}
	if o.Tokens == nil {
		o.Tokens = newTokens(t)
	}
	o.Enabled = true
	return httpx.Chain(ok(), middleware.ClientIP(), middleware.RateLimit(o))
}

// fromIP builds a request that came through the BFF for a client IP.
func fromIP(ip, path string, extra ...string) *http.Request {
	return get(path, append([]string{middleware.HeaderClientIP, ip}, extra...)...)
}

// serveBFF runs the handler behind the credential check, as cmd/api does, so the client IP header counts.
func serveBFF(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	req.Header.Set(middleware.HeaderBFFSecret, testSecret)
	return serve(httpx.Chain(h, middleware.BFFCredential(testSecret)), req)
}

func TestRateLimitRefusesPastTheMaximum(t *testing.T) {
	h := limiter(t, middleware.RateLimitOptions{MaxRequests: 3})
	for i := range 3 {
		if rec := serveBFF(h, fromIP("203.0.113.1", "/x")); rec.Code != 200 {
			t.Fatalf("request %d: status = %d", i+1, rec.Code)
		}
	}
	rec := serveBFF(h, fromIP("203.0.113.1", "/x"))
	wantError(t, rec, 429, "AppError", "RATE_LIMIT_EXCEEDED", "Too many requests")
	if rec.Header().Get("Retry-After") != "10" {
		t.Fatalf("Retry-After = %q, want the window", rec.Header().Get("Retry-After"))
	}
	// Another client has its own bucket.
	if rec := serveBFF(h, fromIP("203.0.113.2", "/x")); rec.Code != 200 {
		t.Fatalf("other IP: status = %d", rec.Code)
	}
}

// X4, BR7: a spoofed X-Forwarded-For does not move the caller to a fresh bucket.
func TestRateLimitIgnoresSpoofedForwardedFor(t *testing.T) {
	h := limiter(t, middleware.RateLimitOptions{MaxRequests: 2})
	for i, spoof := range []string{"10.0.0.1", "10.0.0.2", "10.0.0.3", "10.0.0.4"} {
		rec := serveBFF(h, fromIP("203.0.113.1", "/x", "X-Forwarded-For", spoof))
		want := 429
		if i < 2 {
			want = 200
		}
		if rec.Code != want {
			t.Fatalf("request %d: status = %d, want %d", i+1, rec.Code, want)
		}
	}
}

func TestRateLimitBlocksTheIdentityAfterAnExcess(t *testing.T) {
	h := limiter(t, middleware.RateLimitOptions{MaxRequests: 1, EnableBlocking: true, BlockDuration: 60 * time.Second})
	serveBFF(h, fromIP("203.0.113.1", "/x"))
	wantError(t, serveBFF(h, fromIP("203.0.113.1", "/x")), 429, "AppError", "RATE_LIMIT_EXCEEDED", "")

	rec := serveBFF(h, fromIP("203.0.113.1", "/x"))
	wantError(t, rec, 429, "AppError", "RATE_LIMIT_BLOCKED", "Too many requests — temporarily blocked")
	if ra := rec.Header().Get("Retry-After"); ra == "" || ra == "0" {
		t.Fatalf("Retry-After = %q, want the rest of the block", ra)
	}
}

func TestRateLimitBucketsByAccountWhenTheTokenIsValid(t *testing.T) {
	tk := newTokens(t)
	h := limiter(t, middleware.RateLimitOptions{MaxRequests: 1, Tokens: tk})
	tok, err := tk.EncryptAccess(auth.AccessClaims{Sub: "acc-1"}, auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	bearer := []string{"Authorization", "Bearer " + tok}
	if rec := serveBFF(h, fromIP("203.0.113.1", "/x", bearer...)); rec.Code != 200 {
		t.Fatalf("first: %d", rec.Code)
	}
	// The same account from another IP shares the bucket.
	wantError(t, serveBFF(h, fromIP("203.0.113.9", "/x", bearer...)), 429, "AppError", "RATE_LIMIT_EXCEEDED", "")
	// A bad token cannot choose its own bucket: it falls back to the IP.
	if rec := serveBFF(h, fromIP("203.0.113.5", "/x", "Authorization", "Bearer garbage")); rec.Code != 200 {
		t.Fatalf("bad token: %d", rec.Code)
	}
}

func TestRateLimitCustomIdentity(t *testing.T) {
	h := limiter(t, middleware.RateLimitOptions{
		MaxRequests: 1,
		Identify: func(r *http.Request) (string, bool) {
			if r.URL.Path == "/auth" {
				return "custom", true
			}
			return "", false
		},
	})
	serveBFF(h, fromIP("203.0.113.1", "/auth"))
	wantError(t, serveBFF(h, fromIP("203.0.113.2", "/auth")), 429, "AppError", "RATE_LIMIT_EXCEEDED", "")
	// An unclaimed request falls back to the default identity.
	if rec := serveBFF(h, fromIP("203.0.113.3", "/other")); rec.Code != 200 {
		t.Fatalf("fallback: %d", rec.Code)
	}
}

func TestRateLimitSkipPathsAreNotCountedButBlockedIdentitiesStillRefused(t *testing.T) {
	h := limiter(t, middleware.RateLimitOptions{MaxRequests: 1, EnableBlocking: true, SkipPaths: []string{"/health"}})
	for range 5 {
		if rec := serveBFF(h, fromIP("203.0.113.1", "/health")); rec.Code != 200 {
			t.Fatalf("health: %d", rec.Code)
		}
	}
	serveBFF(h, fromIP("203.0.113.1", "/x"))
	serveBFF(h, fromIP("203.0.113.1", "/x")) // excess: blocks the identity
	wantError(t, serveBFF(h, fromIP("203.0.113.1", "/health")), 429, "AppError", "RATE_LIMIT_BLOCKED", "")
}

func TestRateLimitDisabledPassesEverything(t *testing.T) {
	o := middleware.RateLimitOptions{Redis: dbtest.Redis(t, redisSlot), Tokens: newTokens(t), Namespace: "t", MaxRequests: 1, Window: time.Second, Enabled: false}
	h := httpx.Chain(ok(), middleware.RateLimit(o))
	for range 5 {
		if rec := serve(h, get("/x")); rec.Code != 200 {
			t.Fatalf("status = %d", rec.Code)
		}
	}
}

// A Redis outage fails closed, as the TypeScript limiter does (the await throws, the errorHandler answers 500).
func TestRateLimitFailsClosedWhenRedisIsDown(t *testing.T) {
	rdb := dbtest.Redis(t, redisSlot)
	h := httpx.Chain(ok(), middleware.RateLimit(middleware.RateLimitOptions{
		Redis: rdb, Tokens: newTokens(t), Namespace: "t", MaxRequests: 5, Window: time.Second, Enabled: true,
	}))
	_ = rdb.Close()
	wantError(t, serve(h, get("/x")), 500, "InternalServerError", "INTERNAL_SERVER_ERROR", "")
}

func TestGlobalRateLimitOptionsFollowTheEnvironment(t *testing.T) {
	prod := middleware.GlobalRateLimitOptions("production")
	if !prod.Enabled || prod.MaxRequests != 100 || prod.Window != 15*time.Second || prod.BlockDuration != 300*time.Second || !prod.EnableBlocking {
		t.Fatalf("production = %+v", prod)
	}
	if !slices.Contains(prod.SkipPaths, "/health") {
		t.Fatalf("SkipPaths = %v, want /health", prod.SkipPaths)
	}
	dev := middleware.GlobalRateLimitOptions("development")
	if !dev.Enabled || dev.MaxRequests != 10000 || dev.Window != 300*time.Second || dev.BlockDuration != 60*time.Second || dev.EnableBlocking {
		t.Fatalf("development = %+v", dev)
	}
	if middleware.GlobalRateLimitOptions("test").Enabled {
		t.Fatal("the limiter must be off in test, as in the TypeScript API")
	}
}

func TestBodyLimit(t *testing.T) {
	read := httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return err
		}
		httpx.WriteSuccess(w, 200, map[string]int{"bytes": len(b)})
		return nil
	})
	h := httpx.Chain(read, middleware.BodyLimit(8, "Body exceeds 8 bytes"))

	if rec := serve(h, request(http.MethodPost, "/x", "12345678")); rec.Code != 200 {
		t.Fatalf("at the limit: %d", rec.Code)
	}
	// A declared length over the limit is refused before the handler reads.
	wantError(t, serve(h, request(http.MethodPost, "/x", "123456789")), 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE", "Body exceeds 8 bytes")

	// A misleading Content-Length does not help: the stream bytes count.
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("123456789012"))
	req.ContentLength = -1
	wantError(t, serve(h, req), 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE", "Body exceeds 8 bytes")
	req = httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("123456789012"))
	req.ContentLength = 2
	wantError(t, serve(h, req), 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE", "Body exceeds 8 bytes")
}
