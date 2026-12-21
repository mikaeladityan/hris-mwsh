package auth_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"
)

// Ported from auth.login-limiter.test.ts (issue #340): every login counter carries a TTL after each
// attempt, so a lockout always ends. The Redis keys match the TypeScript API.
const windowSec = 900

func sha(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func pairKey(email, ip string) string { return "login_attempts:" + sha(email+"\x00"+ip) }
func ipKey(ip string) string          { return "login_attempts:ip:" + sha(ip) }

func (e *env) wantWindowTTL(key string) {
	e.t.Helper()
	ttl, err := e.rdb.TTL(context.Background(), key).Result()
	if err != nil {
		e.t.Fatal(err)
	}
	if ttl <= 0 || ttl > windowSec*time.Second {
		e.t.Fatalf("TTL of %s = %s, want 0 < ttl <= %ds", key, ttl, windowSec)
	}
}

func (e *env) wantCounter(key, want string) {
	e.t.Helper()
	got, err := e.rdb.Get(context.Background(), key).Result()
	if err != nil || got != want {
		e.t.Fatalf("%s = %q (%v), want %q", key, got, err, want)
	}
}

func (e *env) wrongLogin(email, ip string) {
	e.t.Helper()
	rec := e.post("/api/auth/login", map[string]string{"email": email, "password": "WrongPass2@"}, withIP(ip))
	wantError(e.t, rec, 401, "UnauthorizedError", "", "Invalid credentials")
}

func TestANewAttemptGivesBothCountersATTL(t *testing.T) {
	e := newEnv(t)
	email, ip := "nobody@example.test", "10.34.0.1"

	e.wrongLogin(email, ip)

	e.wantWindowTTL(pairKey(email, ip))
	e.wantWindowTTL(ipKey(ip))
}

func TestACounterWithoutATTLGetsOneOnTheNextAttempt(t *testing.T) {
	cases := map[string]func(email, ip string) string{
		"account and IP counter": pairKey,
		"IP counter":             func(_, ip string) string { return ipKey(ip) },
	}
	for name, keyOf := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			email, ip := "nobody@example.test", "10.34.0.2"
			key := keyOf(email, ip)
			if err := e.rdb.Set(context.Background(), key, "3", 0).Err(); err != nil {
				t.Fatal(err)
			}
			if ttl := e.rdb.TTL(context.Background(), key).Val(); ttl != -1 {
				t.Fatalf("setup TTL = %v, want -1 (no expiry)", ttl)
			}

			e.wrongLogin(email, ip)

			e.wantCounter(key, "4")
			e.wantWindowTTL(key)
		})
	}
}

func TestACounterOverTheLimitAnswers429AndNowExpires(t *testing.T) {
	e := newEnv(t)
	email, ip := "nobody@example.test", "10.34.0.3"
	key := pairKey(email, ip)
	if err := e.rdb.Set(context.Background(), key, "10", 0).Err(); err != nil {
		t.Fatal(err)
	}

	rec := e.post("/api/auth/login", map[string]string{"email": email, "password": password}, withIP(ip))

	wantError(t, rec, 429, "TooManyRequestsError", "TOO_MANY_REQUESTS", "Too many login attempts. Try again later.")
	e.wantWindowTTL(key)
}

func TestTheIPCounterOverItsLimitRefusesEveryEmail(t *testing.T) {
	e := newEnv(t)
	ip := "10.34.0.4"
	if err := e.rdb.Set(context.Background(), ipKey(ip), "30", 0).Err(); err != nil {
		t.Fatal(err)
	}
	rec := e.post("/api/auth/login", map[string]string{"email": "other@example.test", "password": password}, withIP(ip))
	wantError(t, rec, 429, "TooManyRequestsError", "", "")
}

// Failed attempts from one IP must not block the same email from another IP.
func TestFailedAttemptsOfOneIPDoNotBlockAnotherIP(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	for range 10 {
		e.wrongLogin(email, "198.51.100.10")
	}

	rec := e.post("/api/auth/login", map[string]string{"email": email, "password": password}, withIP("198.51.100.11"))

	if rec.Code != 200 {
		t.Fatalf("login from another IP = %d: %s", rec.Code, rec.Body.String())
	}
}

// Only a login that produced a session resets the pair counter.
func TestASuccessfulLoginResetsThePairCounter(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	ip := "10.34.0.5"
	e.wrongLogin(email, ip)
	e.wantCounter(pairKey(email, ip), "1")

	e.login(email, withIP(ip))

	if n := e.rdb.Exists(context.Background(), pairKey(email, ip)).Val(); n != 0 {
		t.Fatalf("pair counter still exists: %s", fmt.Sprint(n))
	}
	e.wantWindowTTL(ipKey(ip)) // the IP counter is not reset
}
