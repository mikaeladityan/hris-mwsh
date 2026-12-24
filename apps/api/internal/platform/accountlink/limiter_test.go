package accountlink_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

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
	}
	wantApp(t, l.Issue(ctx, "actor-1"), 429, "")
	if err := l.Issue(ctx, "actor-2"); err != nil {
		t.Fatalf("another actor: %v", err)
	}
	if accountlink.IssueLimit != 60 || accountlink.WindowSeconds != 900 {
		t.Fatalf("limit = %d per %d s, want 60 per 900 s", accountlink.IssueLimit, accountlink.WindowSeconds)
	}
	ttl, err := rdb.TTL(ctx, "link_issue:acct:actor-1").Result()
	if err != nil || ttl <= 0 || ttl > 900*time.Second {
		t.Fatalf("ttl = %v (%v), want a window of at most 900 s", ttl, err)
	}
}

// AA-AC11: 20 redeems per client IP in 900 s pass; the 21st answers 429. The key holds the hash of the IP, no raw IP.
func TestRedeemLimiterAllows20Per900SecondsAndKeepsNoRawIP(t *testing.T) {
	ctx := context.Background()
	rdb := dbtest.Redis(t, redisSlot)
	l := accountlink.NewLimiter(rdb)

	const ip = "203.0.113.7"
	for i := 1; i <= accountlink.RedeemLimit; i++ {
		if err := l.Redeem(ctx, ip); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	wantApp(t, l.Redeem(ctx, ip), 429, "")
	if err := l.Redeem(ctx, "203.0.113.8"); err != nil {
		t.Fatalf("another IP: %v", err)
	}
	keys, err := rdb.Keys(ctx, "*").Result()
	if err != nil || len(keys) != 2 {
		t.Fatalf("keys = %v (%v), want 2", keys, err)
	}
	for _, k := range keys {
		if !strings.HasPrefix(k, "link_redeem:ip:") || strings.Contains(k, "203.0.113") {
			t.Fatalf("key %q must start with link_redeem:ip: and hold no raw IP", k)
		}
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
