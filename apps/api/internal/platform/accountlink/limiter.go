package accountlink

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The limits are code invariants: each one is a security control, so no business user may change it (data.md → Settings keys).
const (
	// WindowSeconds is the fixed window of both limits.
	WindowSeconds = 900
	// RedeemLimit is the redeems per client IP in one window (AA-BR6).
	RedeemLimit = 20
	// IssueLimit is the issue and void calls per actor account in one window (AA-BR6). One bulk call counts 1.
	IssueLimit = 60
)

// CodeUnavailable is the 503 code when the limiter cannot count (Redis is down). The limiter fails closed.
const CodeUnavailable = "SERVICE_UNAVAILABLE"

// retryAfterSeconds is the Retry-After of the 503 of a dead limiter.
const retryAfterSeconds = 5

// countScript counts one hit of a key in a fixed window. INCR and EXPIRE run in one script, so a crash never leaves
// a counter without a TTL, and a later call never extends the window. It is the pattern of `modules/auth`.
var countScript = goredis.NewScript(`
local count = redis.call('INCR', KEYS[1])
local ttl = redis.call('TTL', KEYS[1])
if ttl < 0 then
  redis.call('EXPIRE', KEYS[1], ARGV[1])
  ttl = tonumber(ARGV[1])
end
return { count, ttl }
`)

// Limiter counts redeems per IP and issues per actor in Redis.
type Limiter struct {
	rdb *goredis.Client
}

// NewLimiter returns a limiter on the Redis client.
func NewLimiter(rdb *goredis.Client) *Limiter { return &Limiter{rdb: rdb} }

// Redeem counts one redeem of the client IP. Over the limit: 429. Redis down: 503, the redeem does not run (fail closed).
// There is no per-token key: a per-token counter would leak which tokens exist (data.md → Rate limit, redeem).
func (l *Limiter) Redeem(ctx context.Context, clientIP string) error {
	return l.hit(ctx, "link_redeem:ip:"+hashKeyPart(clientIP), RedeemLimit,
		"Too many attempts. Try again later.")
}

// Issue counts one issue, void, or bulk call of the actor. The check runs before the transaction, so a 429 or a 503
// makes no link.
func (l *Limiter) Issue(ctx context.Context, actorAccountID string) error {
	return l.hit(ctx, "link_issue:acct:"+actorAccountID, IssueLimit,
		"Too many link requests. Try again later.")
}

func (l *Limiter) hit(ctx context.Context, key string, limit int64, tooMany string) error {
	res, err := countScript.Run(ctx, l.rdb, []string{key}, WindowSeconds).Slice()
	if err != nil {
		return unavailable(fmt.Errorf("accountlink: counter: %w", err))
	}
	count, ok := res[0].(int64)
	if !ok {
		return unavailable(fmt.Errorf("accountlink: counter answered %T", res[0]))
	}
	if count > limit {
		return httpx.TooManyRequests(tooMany, "")
	}
	return nil
}

// unavailable hides the cause from the caller (the response says only 503) and keeps it in the error chain for the log.
func unavailable(cause error) error {
	app := httpx.ServiceUnavailable("Service temporarily unavailable", CodeUnavailable, retryAfterSeconds)
	return fmt.Errorf("%w: %w", app, cause)
}

func hashKeyPart(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
