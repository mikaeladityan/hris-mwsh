package accountlink_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func wantApp(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("want *httpx.AppError status %d code %q, got %v", status, code, err)
	}
	if app.Status != status || (code != "" && app.Code != code) {
		t.Fatalf("got status %d code %q (%s), want status %d code %q", app.Status, app.Code, app.Message, status, code)
	}
}

// AA-AC37: 60 issue calls of one actor in 900 s pass; the 61st answers 429. Another actor has its own counter.
func TestIssueLimiterAllows60Per900Seconds(t *testing.T) {
	ctx := context.Background()
	rdb := dbtest.Redis(t, redisSlot)
	l := accountlink.NewLimiter(rdb)

	for i := 1; i <= accountlink.IssueLimit; i++ {
		if err := l.Issue(ctx, "actor-1"); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		switch i {
		case 1:
			wantFullWindow(t, rdb, "link_issue:acct:actor-1")
			shortenWindow(t, rdb, "link_issue:acct:actor-1")
		case 2:
			// An accepted hit keeps the window of the first hit (s5-F2).
			wantTTLAtMost(t, rdb, "link_issue:acct:actor-1", "an accepted hit")
		}
	}
	wantApp(t, l.Issue(ctx, "actor-1"), 429, "")
	wantTTLAtMost(t, rdb, "link_issue:acct:actor-1", "a refused hit (429)")
	if err := l.Issue(ctx, "actor-2"); err != nil {
		t.Fatalf("another actor: %v", err)
	}
	if accountlink.IssueLimit != 60 || accountlink.WindowSeconds != 900 {
		t.Fatalf("limit = %d per %d s, want 60 per 900 s", accountlink.IssueLimit, accountlink.WindowSeconds)
	}
}

// wantFullWindow checks the TTL of a key right after its first hit: the window of WindowSeconds, less the few seconds
// that the test took. A limiter that sets 60 s fails the lower bound (s27-F1).
func wantFullWindow(t *testing.T, rdb *goredis.Client, key string) {
	t.Helper()
	window := time.Duration(accountlink.WindowSeconds) * time.Second
	ttl, err := rdb.TTL(context.Background(), key).Result()
	if err != nil || ttl > window || ttl < window-10*time.Second {
		t.Fatalf("ttl of %s = %v (%v), want %v less at most 10 s", key, ttl, err, window)
	}
}

// shortenWindow sets the TTL of the key to 100 s through Redis. The window is fixed: a later hit must not give it back
// (s27-F1, s5-F2). Call it right after the first hit, then check with wantTTLAtMost after each kind of hit.
func shortenWindow(t *testing.T, rdb *goredis.Client, key string) {
	t.Helper()
	if err := rdb.Expire(context.Background(), key, 100*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
}

// wantTTLAtMost fails when the TTL of the key is gone or longer than the 100 s that shortenWindow set. A limiter that
// refreshes the TTL on an accepted hit, or on a refused one, fails here.
func wantTTLAtMost(t *testing.T, rdb *goredis.Client, key, after string) {
	t.Helper()
	ttl, err := rdb.TTL(context.Background(), key).Result()
	if err != nil || ttl <= 0 || ttl > 100*time.Second {
		t.Fatalf("ttl of %s after %s = %v (%v), want 1 s to 100 s: the hit gave the window back", key, after, ttl, err)
	}
}

// AA-AC11: 20 redeems per client IP in 900 s pass; the 21st answers 429. The key holds the hash of the IP, no raw IP.
func TestRedeemLimiterAllows20Per900SecondsAndKeepsNoRawIP(t *testing.T) {
	ctx := context.Background()
	rdb := dbtest.Redis(t, redisSlot)
	l := accountlink.NewLimiter(rdb)

	const ip, other = "203.0.113.7", "203.0.113.8"
	// s27-F2: the key is the prefix and the lower-case hex SHA-256 of the IP (data.md → Rate limit), computed here by hand.
	keyOf := func(value string) string {
		sum := sha256.Sum256([]byte(value))
		return "link_redeem:ip:" + hex.EncodeToString(sum[:])
	}
	for i := 1; i <= accountlink.RedeemLimit; i++ {
		if err := l.Redeem(ctx, ip); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		switch i {
		case 1:
			wantFullWindow(t, rdb, keyOf(ip))
			shortenWindow(t, rdb, keyOf(ip))
		case 2:
			wantTTLAtMost(t, rdb, keyOf(ip), "an accepted hit")
		}
	}
	wantApp(t, l.Redeem(ctx, ip), 429, "")
	wantTTLAtMost(t, rdb, keyOf(ip), "a refused hit (429)")
	if err := l.Redeem(ctx, other); err != nil {
		t.Fatalf("another IP: %v", err)
	}
	wantFullWindow(t, rdb, keyOf(other))
	keys, err := rdb.Keys(ctx, "*").Result()
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(keys)
	want := []string{keyOf(ip), keyOf(other)}
	slices.Sort(want)
	if !slices.Equal(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	if accountlink.RedeemLimit != 20 {
		t.Fatalf("redeem limit = %d, want 20", accountlink.RedeemLimit)
	}
}

// AA-AC37, AA-AC11, AA-AC31: Redis down fails closed with 503 for both limits, and the cause stays out of the answer.
func TestLimiterFailsClosedWith503WhenRedisIsDown(t *testing.T) {
	ctx := context.Background()
	dead := dbtest.Redis(t, redisSlot)
	_ = dead.Close()
	l := accountlink.NewLimiter(dead)

	for name, err := range map[string]error{
		"issue":  l.Issue(ctx, "actor-1"),
		"redeem": l.Redeem(ctx, "203.0.113.7"),
	} {
		var app *httpx.AppError
		if !errors.As(err, &app) || app.Status != 503 || app.Code != "SERVICE_UNAVAILABLE" {
			t.Fatalf("%s: err = %v, want 503 SERVICE_UNAVAILABLE", name, err)
		}
		if strings.Contains(app.Message, "redis") || strings.Contains(app.Message, "closed") {
			t.Fatalf("%s: the message %q names the cause", name, app.Message)
		}
	}
}
