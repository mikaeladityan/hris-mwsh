package middleware

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// slideScript is the atomic sliding-window check and increment of the TypeScript limiter.
// It returns 1 when the call is allowed and 0 when the window is full.
var slideScript = goredis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local max = tonumber(ARGV[3])
local member = ARGV[4]

redis.call('ZREMRANGEBYSCORE', key, 0, now - window)
local count = redis.call('ZCARD', key)

if count >= max then
  return 0
end

redis.call('ZADD', key, now, member)
redis.call('PEXPIRE', key, window)
return 1
`)

// RateLimitOptions set one limiter. The Redis keys match the TypeScript API:
// `ratelimit:req:<namespace>:<identity>` and `ratelimit:block:<namespace>:<identity>`.
type RateLimitOptions struct {
	Redis  *goredis.Client
	Tokens *auth.Tokens
	// Namespace separates the buckets of one limiter from another.
	Namespace     string
	MaxRequests   int
	Window        time.Duration
	BlockDuration time.Duration
	// Enabled false makes the limiter pass every call. The TypeScript API turned it off in test.
	Enabled bool
	// EnableBlocking blocks an identity for BlockDuration after one excess.
	EnableBlocking bool
	// EnableLogging writes a warning for each excess. It logs the identity, never a token.
	EnableLogging bool
	// SkipPaths are not counted. A blocked identity is still refused on them.
	SkipPaths []string
	// Identify may claim a request: it returns the identity and true. Else the default identity applies.
	// Refresh and logout use it to bucket by the account of their refresh token (the auth module wires it).
	Identify func(r *http.Request) (identity string, ok bool)
}

// GlobalRateLimitOptions returns the global limiter of the TypeScript API for an environment
// (development, test, or production). The caller sets Redis and Tokens.
func GlobalRateLimitOptions(env string) RateLimitOptions {
	relaxed := env != "production"
	o := RateLimitOptions{
		Namespace:      "global",
		MaxRequests:    100,
		Window:         15 * time.Second,
		BlockDuration:  300 * time.Second,
		Enabled:        env != "test",
		EnableBlocking: env == "production",
		EnableLogging:  env == "production",
		SkipPaths:      []string{"/health"},
	}
	if relaxed {
		o.MaxRequests = 10000
		o.Window = 300 * time.Second
		o.BlockDuration = 60 * time.Second
	}
	return o
}

func rateRequestKey(namespace, identity string) string {
	return "ratelimit:req:" + namespace + ":" + identity
}

func rateBlockKey(namespace, identity string) string {
	return "ratelimit:block:" + namespace + ":" + identity
}

// defaultIdentity is the account of a valid access token, else the client IP. A bad or expired
// token cannot choose its own bucket.
func (o RateLimitOptions) defaultIdentity(r *http.Request) string {
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") && o.Tokens != nil {
		if claims, err := o.Tokens.DecryptAccess(strings.TrimSpace(header[7:])); err == nil && claims.Sub != "" {
			return "account:" + claims.Sub
		}
	}
	return identityIP(r)
}

func tooMany(message, code string, retryAfterSec int) *httpx.AppError {
	return &httpx.AppError{Status: http.StatusTooManyRequests, Class: "AppError", Code: code, Message: message, RetryAfterSec: retryAfterSec}
}

// RateLimit counts calls per identity in a sliding window (S19, X4). A Redis failure fails closed:
// the error goes to the error handler (500), as in the TypeScript API.
func RateLimit(o RateLimitOptions) httpx.Middleware {
	windowMs := o.Window.Milliseconds()
	windowSec := int(o.Window / time.Second)
	blockSec := int(o.BlockDuration / time.Second)
	return func(next http.Handler) http.Handler {
		return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			if !o.Enabled {
				next.ServeHTTP(w, r)
				return nil
			}
			ctx := r.Context()
			identity, claimed := "", false
			if o.Identify != nil {
				identity, claimed = o.Identify(r)
			}
			if !claimed {
				identity = o.defaultIdentity(r)
			}

			// The block check runs before SkipPaths, so a blocked identity cannot get around it through /health.
			if o.EnableBlocking {
				key := rateBlockKey(o.Namespace, identity)
				_, err := o.Redis.Get(ctx, key).Result()
				if err != nil && !errors.Is(err, goredis.Nil) {
					return fmt.Errorf("rate limit: block check: %w", err)
				}
				if err == nil {
					remaining, ttlErr := o.Redis.TTL(ctx, key).Result()
					if ttlErr != nil {
						return fmt.Errorf("rate limit: block ttl: %w", ttlErr)
					}
					retry := int(remaining / time.Second)
					if retry <= 0 {
						retry = blockSec
					}
					return tooMany("Too many requests — temporarily blocked", "RATE_LIMIT_BLOCKED", retry)
				}
			}

			if slices.Contains(o.SkipPaths, r.URL.Path) {
				next.ServeHTTP(w, r)
				return nil
			}

			now := time.Now().UnixMilli()
			member := strconv.FormatInt(now, 10) + "-" + auth.NewFamilyID()
			allowed, err := slideScript.Run(ctx, o.Redis, []string{rateRequestKey(o.Namespace, identity)}, now, windowMs, o.MaxRequests, member).Int()
			if err != nil {
				return fmt.Errorf("rate limit: count: %w", err)
			}
			if allowed == 0 {
				if o.EnableBlocking {
					if err := o.Redis.Set(ctx, rateBlockKey(o.Namespace, identity), "1", o.BlockDuration).Err(); err != nil {
						return fmt.Errorf("rate limit: set block: %w", err)
					}
				}
				if o.EnableLogging {
					slog.WarnContext(ctx, "rate limit exceeded", "identity", identity, "namespace", o.Namespace, "maxRequests", o.MaxRequests)
				}
				return tooMany("Too many requests", "RATE_LIMIT_EXCEEDED", windowSec)
			}
			next.ServeHTTP(w, r)
			return nil
		})
	}
}

// limitedBody turns the net/http size error into the 413 body, so a handler that reads the body
// returns it unchanged and the error handler answers.
type limitedBody struct {
	rc      io.ReadCloser
	message string
}

func (b *limitedBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return n, httpx.PayloadTooLarge(b.message, "")
	}
	return n, err
}

func (b *limitedBody) Close() error { return b.rc.Close() }

// DefaultBodyLimit is the cap for every route that sets no limit of its own (S1-F3). An outer cap cannot be
// raised by an inner BodyLimit, so a route with a larger own limit (the two uploads) is named in exemptPaths
// and skipped. A route with a smaller own limit needs no entry: the smaller cap answers first.
func DefaultBodyLimit(maxBytes int64, message string, exemptPaths ...string) httpx.Middleware {
	limit := BodyLimit(maxBytes, message)
	return func(next http.Handler) http.Handler {
		capped := limit(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if slices.Contains(exemptPaths, r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			capped.ServeHTTP(w, r)
		})
	}
}

// Timeout gives each request a deadline (S1-F11). The context ends at d, so a query or a Redis call that
// takes the request context stops. It does not write a response itself: the handler that sees the context
// error returns it to the error handler.
func Timeout(d time.Duration) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// BodyLimit caps the request body at maxBytes. A declared length over the cap is refused before any
// read. A body that grows past the cap while it streams fails the read with the same 413, whatever
// Content-Length said.
func BodyLimit(maxBytes int64, message string) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > maxBytes {
				httpx.WriteError(w, r, httpx.PayloadTooLarge(message, ""))
				return
			}
			if r.Body != nil && r.Body != http.NoBody {
				r.Body = &limitedBody{rc: http.MaxBytesReader(w, r.Body, maxBytes), message: message}
			}
			next.ServeHTTP(w, r)
		})
	}
}
