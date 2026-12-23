package middleware_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"aidanwoods.dev/go-paseto"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

type logEntry struct{ Email, Activity, Description string }

type fakeLog struct {
	mu      sync.Mutex
	entries []logEntry
}

func (f *fakeLog) LogFor(_ context.Context, email, activity, description string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append(f.entries, logEntry{email, activity, description})
	return nil
}

func (f *fakeLog) all() []logEntry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]logEntry(nil), f.entries...)
}

type fixture struct {
	guard  *middleware.Guard
	tokens *auth.Tokens
	actAs  *rbac.ActAsStore
	log    *fakeLog
}

// newFixture seeds this org and returns a Guard on the clone and on Redis slot 4:
//
//	Divisions: root > child, other. Positions: sys (system), boss (rank 1), mid (rank 5).
//	Accounts:  sysacc (system), boss (boss in root, grant on root), mid (mid in child, perms user:read, user:update),
//	           other (mid in other), susp (SUSPENDED, mid in child).
//	Each of sysacc, boss, mid, other has a live refresh family "fam-<id>".
func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	one, five := 1, 5
	dbtest.SeedDivision(t, pool, "root", "")
	dbtest.SeedDivision(t, pool, "child", "root")
	dbtest.SeedDivision(t, pool, "other", "")
	dbtest.SeedPosition(t, pool, "sys", nil, true)
	dbtest.SeedPosition(t, pool, "boss", &one, false)
	dbtest.SeedPosition(t, pool, "mid", &five, false)
	dbtest.SeedRole(t, pool, "r-sys", "root", "sys", nil)
	// boss holds the all-companies scope, so the company predicate of act-as lets it pass (T11); the tests of
	// the company scope narrow it in the test.
	dbtest.SeedRole(t, pool, "r-boss", "root", "boss", []string{rbac.UserRead, rbac.CompanyAccessAll})
	dbtest.SeedRole(t, pool, "r-mid", "child", "mid", []string{rbac.UserRead, rbac.UserUpdate})
	dbtest.SeedRole(t, pool, "r-other", "other", "mid", nil)
	dbtest.SeedAccount(t, pool, "sysacc", "ACTIVE", "r-sys")
	dbtest.SeedAccount(t, pool, "bossacc", "ACTIVE", "r-boss")
	dbtest.SeedAccount(t, pool, "midacc", "ACTIVE", "r-mid")
	dbtest.SeedAccount(t, pool, "otheracc", "ACTIVE", "r-other")
	dbtest.SeedAccount(t, pool, "suspacc", "SUSPENDED", "r-mid")
	dbtest.SeedActAsGrant(t, pool, "bossacc", "root")
	for _, id := range []string{"sysacc", "bossacc", "midacc", "otheracc", "suspacc"} {
		dbtest.SeedRefreshToken(t, pool, "rt-"+id, id, "fam-"+id, time.Hour, false)
	}

	tk := newTokens(t)
	actAs := rbac.NewActAsStore(dbtest.Redis(t, redisSlot))
	log := &fakeLog{}
	return &fixture{
		guard: middleware.NewGuard(middleware.GuardOptions{
			DB: pool, Tokens: tk, ActAs: actAs, Activity: log,
		}),
		tokens: tk, actAs: actAs, log: log,
	}
}

// access issues a token for an account with the family of the fixture.
func (f *fixture) access(t *testing.T, id string, mutate ...func(*auth.AccessClaims)) string {
	t.Helper()
	claims := auth.AccessClaims{Sub: id, Role: "r", Email: id + "@example.test", Fid: "fam-" + id, Perms: []string{rbac.UserRead}}
	for _, m := range mutate {
		m(&claims)
	}
	tok, err := f.tokens.EncryptAccess(claims, auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func bearer(tok string) []string { return []string{"Authorization", "Bearer " + tok} }

// whoami answers the user of the context.
func whoami() http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		u, found := auth.UserFrom(r.Context())
		if !found {
			return httpx.Unauthorized("", "")
		}
		out := map[string]any{"id": u.ID, "perms": strings.Join(u.Perms, ","), "system": u.IsSystem, "email": u.Email, "role": u.Role}
		if u.Act != nil {
			out["act"] = u.Act.ID
			out["actEmail"] = u.Act.Email
			out["sid"] = u.Act.SID
		}
		httpx.WriteSuccess(w, 200, out)
		return nil
	})
}

func (f *fixture) authed() http.Handler { return httpx.Chain(whoami(), f.guard.Authenticate) }

func data(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	d, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("no data in %v", body)
	}
	return d
}

func TestAuthenticateNeedsABearerToken(t *testing.T) {
	f := newFixture(t)
	h := f.authed()
	wantError(t, serve(h, get("/x")), 401, "UnauthorizedError", "UNAUTHORIZED", "Bearer token required")
	wantError(t, serve(h, get("/x", "Authorization", "Basic abc")), 401, "UnauthorizedError", "UNAUTHORIZED", "Bearer token required")
	wantError(t, serve(h, get("/x", "Authorization", "bearer abc")), 401, "UnauthorizedError", "UNAUTHORIZED", "Bearer token required")
	wantError(t, serve(h, get("/x", "Authorization", "Bearer ")), 401, "UnauthorizedError", "UNAUTHORIZED", "Empty bearer token")
	wantError(t, serve(h, get("/x", "Authorization", "Bearer garbage")), 401, "UnauthorizedError", "UNAUTHORIZED", "Invalid or expired access token")
}

func TestAuthenticatePutsTheTokenUserInTheContext(t *testing.T) {
	f := newFixture(t)
	rec := serve(f.authed(), get("/x", bearer(f.access(t, "midacc", func(c *auth.AccessClaims) { c.Role = "mid-role" }))...))
	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	d := data(t, decode(t, rec))
	if d["id"] != "midacc" || d["perms"] != "user:read" || d["role"] != "mid-role" || d["email"] != "midacc@example.test" {
		t.Fatalf("user = %v", d)
	}
}

func TestAuthenticateRefusesATokenFromAnotherKey(t *testing.T) {
	f := newFixture(t)
	other, err := auth.NewTokens(strings.Repeat("ab", 32), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := other.EncryptAccess(auth.AccessClaims{Sub: "midacc", Fid: "fam-midacc"}, auth.IssueOptions{})
	wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "UNAUTHORIZED", "Invalid or expired access token")
}

// ADR 0010: a revoked or expired family, a foreign family, or an unknown account answers 401.
func TestAuthenticateRefusesADeadFamily(t *testing.T) {
	f := newFixture(t)
	pool := dbtest.Pool(t)
	dbtest.SeedRefreshToken(t, pool, "rt-revoked", "midacc", "fam-revoked", time.Hour, true)
	dbtest.SeedRefreshToken(t, pool, "rt-expired", "midacc", "fam-expired", -time.Hour, false)
	dbtest.SeedRefreshToken(t, pool, "rt-foreign", "otheracc", "fam-foreign", time.Hour, false)

	cases := map[string]func(*auth.AccessClaims){
		"revoked family":              func(c *auth.AccessClaims) { c.Fid = "fam-revoked" },
		"expired family":              func(c *auth.AccessClaims) { c.Fid = "fam-expired" },
		"family of another account":   func(c *auth.AccessClaims) { c.Fid = "fam-foreign" },
		"family that does not exist":  func(c *auth.AccessClaims) { c.Fid = "fam-none" },
		"account that does not exist": func(c *auth.AccessClaims) { c.Sub = "ghost"; c.Fid = "fam-midacc" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			wantError(t, serve(f.authed(), get("/x", bearer(f.access(t, "midacc", mutate))...)), 401, "UnauthorizedError", "UNAUTHORIZED", "Invalid or expired access token")
		})
	}
	// A family of the same account that is live still passes, and so does a token with no family.
	if rec := serve(f.authed(), get("/x", bearer(f.access(t, "midacc"))...)); rec.Code != 200 {
		t.Fatalf("live family: %d", rec.Code)
	}
	if rec := serve(f.authed(), get("/x", bearer(f.access(t, "midacc", func(c *auth.AccessClaims) { c.Fid = "" }))...)); rec.Code != 200 {
		t.Fatalf("no family: %d", rec.Code)
	}
}

// SP-BR13, SP-AC15: RequireRecentAuth passes only for a device session with a password entry in the last 5 minutes,
// inclusive. Every other case fails closed with 403 REAUTH_REQUIRED, before the handler runs.
func TestRequireRecentAuth(t *testing.T) {
	f := newFixture(t)
	pool := dbtest.Pool(t)
	at := time.Now().UTC().Truncate(time.Millisecond)
	clock := at
	guard := middleware.NewGuard(middleware.GuardOptions{DB: pool, Tokens: f.tokens, ActAs: f.actAs, Now: func() time.Time { return clock }})
	h := httpx.Chain(whoami(), guard.Authenticate, guard.RequireRecentAuth)
	session := func(family, account string, reauth *time.Time, ended bool) {
		t.Helper()
		var endedAt, reason any
		if ended {
			endedAt, reason = at, "REMOTE"
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label, reauth_at, ended_at, end_reason)
			VALUES (gen_random_uuid()::text, $1, $2, now(), now(), now() + interval '90 days', 'Perangkat uji', $3, $4, $5)`, account, family, reauth, endedAt, reason); err != nil {
			t.Fatal(err)
		}
	}
	session("fam-midacc", "midacc", &at, false)
	dbtest.SeedRefreshToken(t, pool, "rt-null", "midacc", "fam-null", time.Hour, false)
	session("fam-null", "midacc", nil, false)
	dbtest.SeedRefreshToken(t, pool, "rt-ended", "midacc", "fam-ended", time.Hour, false)
	session("fam-ended", "midacc", &at, true)
	dbtest.SeedRefreshToken(t, pool, "rt-norow", "midacc", "fam-norow", time.Hour, false)
	family := func(fam string) func(*auth.AccessClaims) { return func(c *auth.AccessClaims) { c.Fid = fam } }

	for name, c := range map[string]struct {
		mutate func(*auth.AccessClaims)
		after  time.Duration
		want   int
	}{
		"inside the window":                      {family("fam-midacc"), 4*time.Minute + 59*time.Second, 200},
		"at exactly 5 minutes":                   {family("fam-midacc"), 5 * time.Minute, 200},
		"1 ms past the window":                   {family("fam-midacc"), 5*time.Minute + time.Millisecond, 403},
		"never entered":                          {family("fam-null"), 0, 403},
		"session ended":                          {family("fam-ended"), 0, 403},
		"family with no session row":             {family("fam-norow"), 0, 403},
		"token with no family":                   {family(""), 0, 403},
		"entry of the family of another account": {family("fam-otheracc"), 0, 401},
	} {
		t.Run(name, func(t *testing.T) {
			clock = at.Add(c.after)
			rec := serve(h, get("/x", bearer(f.access(t, "midacc", c.mutate))...))
			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, c.want, rec.Body.String())
			}
			if c.want == 403 {
				wantError(t, rec, 403, "ForbiddenError", "REAUTH_REQUIRED", "")
			}
		})
	}
}

func TestAuthenticateRefusesATokenIssuedBeforeTheAccountRevocation(t *testing.T) {
	f := newFixture(t)
	pool := dbtest.Pool(t)
	revokedAt := time.Now().Add(-30 * time.Second).UTC()
	dbtest.SetSessionsRevokedAt(t, pool, "midacc", revokedAt)

	before, _ := f.tokens.EncryptAccess(auth.AccessClaims{Sub: "midacc", Fid: "fam-midacc"}, auth.IssueOptions{IssuedAt: revokedAt.Add(-time.Second)})
	at, _ := f.tokens.EncryptAccess(auth.AccessClaims{Sub: "midacc", Fid: "fam-midacc"}, auth.IssueOptions{IssuedAt: revokedAt.Truncate(time.Millisecond)})
	after, _ := f.tokens.EncryptAccess(auth.AccessClaims{Sub: "midacc", Fid: "fam-midacc"}, auth.IssueOptions{IssuedAt: revokedAt.Add(time.Second)})

	wantError(t, serve(f.authed(), get("/x", bearer(before)...)), 401, "UnauthorizedError", "UNAUTHORIZED", "")
	wantError(t, serve(f.authed(), get("/x", bearer(at)...)), 401, "UnauthorizedError", "UNAUTHORIZED", "") // at or before
	if rec := serve(f.authed(), get("/x", bearer(after)...)); rec.Code != 200 {
		t.Fatalf("a token issued after the revocation: %d", rec.Code)
	}
	// BR4: a token with no `iat` counts as issued at the epoch, so a revocation ends it.
	if rec := serve(f.authed(), get("/x", bearer(rawToken(t, map[string]any{"sub": "midacc", "fid": "fam-midacc"}))...)); rec.Code != 401 {
		t.Fatalf("a token without iat: %d, want 401", rec.Code)
	}
}

func TestAuthenticateRefusesAnIatThatIsNotATimestamp(t *testing.T) {
	f := newFixture(t)
	tok := rawToken(t, map[string]any{"sub": "midacc", "fid": "fam-midacc", "iat": "yesterday-ish"})
	wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "UNAUTHORIZED", "")
}

// rawToken encrypts the claims as a valid access token with the test key, so a test can leave `iat` out or break it.
func rawToken(t *testing.T, claims map[string]any) string {
	t.Helper()
	tok := paseto.NewToken()
	for k, v := range claims {
		if err := tok.Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	tok.SetString("type", "access")
	tok.SetString("exp", time.Now().Add(time.Hour).UTC().Format("2006-01-02T15:04:05.000Z"))
	key, err := paseto.V3SymmetricKeyFromHex(testKeyHex)
	if err != nil {
		t.Fatal(err)
	}
	return tok.V3Encrypt(key, nil)
}

func TestRequireActive(t *testing.T) {
	f := newFixture(t)
	h := httpx.Chain(whoami(), f.guard.Authenticate, f.guard.RequireActive)
	if rec := serve(h, get("/x", bearer(f.access(t, "midacc"))...)); rec.Code != 200 {
		t.Fatalf("active: %d", rec.Code)
	}
	wantError(t, serve(h, get("/x", bearer(f.access(t, "suspacc"))...)), 403, "ForbiddenError", "FORBIDDEN", "Account is not active")
	// Authenticate alone lets a suspended account through; RequireActive is the gate.
	if rec := serve(f.authed(), get("/x", bearer(f.access(t, "suspacc"))...)); rec.Code != 200 {
		t.Fatalf("authenticate alone: %d", rec.Code)
	}
}

func TestRequireActiveWithoutAuthenticate(t *testing.T) {
	f := newFixture(t)
	h := httpx.Chain(whoami(), f.guard.RequireActive)
	wantError(t, serve(h, get("/x")), 401, "UnauthorizedError", "UNAUTHORIZED", "")
}

func (f *fixture) startActAs(t *testing.T, actor, target string) *rbac.ActAsSession {
	t.Helper()
	s, _, err := f.actAs.Start(context.Background(), actor, target, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// actAsToken is a token of the target that names the actor. The claims on purpose hold more than the target may do.
func (f *fixture) actAsToken(t *testing.T, actor, target, sid string, opts auth.IssueOptions) string {
	t.Helper()
	tok, err := f.tokens.EncryptAccess(auth.AccessClaims{
		Sub: target, Role: "forged", Perms: []string{rbac.SettingsRead}, IsSystem: true, Email: target + "@example.test",
		Fid: "fam-" + actor, Act: &auth.ActClaim{Sub: actor, Email: actor + "@example.test", SID: sid},
	}, opts)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestAuthenticateResolvesAnActAsToken(t *testing.T) {
	f := newFixture(t)
	s := f.startActAs(t, "bossacc", "midacc")
	tok := f.actAsToken(t, "bossacc", "midacc", s.SID, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})

	rec := serve(httpx.Chain(whoami(), f.guard.Authenticate, f.guard.RequireActive), get("/x", bearer(tok)...))
	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	d := data(t, decode(t, rec))
	// The target's keys come from the database. The token's own perms and is_system are never used (S05).
	if d["id"] != "midacc" || d["perms"] != "user:read,user:update" || d["system"] != false || d["role"] != "r-mid" || d["email"] != "midacc@example.test" {
		t.Fatalf("user = %v", d)
	}
	if d["act"] != "bossacc" || d["actEmail"] != "bossacc@example.test" || d["sid"] != s.SID {
		t.Fatalf("actor = %v", d)
	}
}

func TestAuthenticateActAsEndsWith401(t *testing.T) {
	f := newFixture(t)
	good := f.startActAs(t, "bossacc", "midacc")
	exp := auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)}
	h := f.authed()

	t.Run("no session", func(t *testing.T) {
		tok := f.actAsToken(t, "sysacc", "midacc", "nosid", exp)
		wantError(t, serve(h, get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "Sesi act-as telah berakhir")
	})
	t.Run("another sid", func(t *testing.T) {
		tok := f.actAsToken(t, "bossacc", "midacc", "0000", exp)
		wantError(t, serve(h, get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
	})
	t.Run("session names another target", func(t *testing.T) {
		tok := f.actAsToken(t, "bossacc", "otheracc", good.SID, exp)
		wantError(t, serve(h, get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
	})
	t.Run("session past expires_at keeps its key", func(t *testing.T) {
		old, _, err := f.actAs.Start(context.Background(), "sysacc", "midacc", time.Now().Add(-2*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		tok := f.actAsToken(t, "sysacc", "midacc", old.SID, exp)
		wantError(t, serve(h, get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
		if s, _ := f.actAs.Read(context.Background(), "sysacc"); s == nil {
			t.Fatal("the key was deleted: the web app ends it and writes the end entry (BR11)")
		}
		if n := len(f.log.all()); n != 0 {
			t.Fatalf("%d log entries, want 0", n)
		}
	})
}

// BR4, BR5: the actor loses its grant while the session runs. The check fails, the session ends, one entry is logged.
func TestAuthenticateActAsEndsWhenTheActorIsNoLongerEligible(t *testing.T) {
	f := newFixture(t)
	s := f.startActAs(t, "bossacc", "otheracc") // otheracc is in "other", outside the grant on root
	tok := f.actAsToken(t, "bossacc", "otheracc", s.SID, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})

	wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
	if got, _ := f.actAs.Read(context.Background(), "bossacc"); got != nil {
		t.Fatal("the session is still stored")
	}
	entries := f.log.all()
	if len(entries) != 1 || entries[0].Email != "bossacc@example.test" || entries[0].Activity != "LOGOUT" ||
		entries[0].Description != "Selesai act-as sebagai otheracc@example.test (tidak berhak lagi)" {
		t.Fatalf("log = %+v", entries)
	}
	// A second call finds no session and logs nothing more.
	serve(f.authed(), get("/x", bearer(tok)...))
	if n := len(f.log.all()); n != 1 {
		t.Fatalf("%d log entries after a second call, want 1", n)
	}
}

func TestAuthenticateActAsRefusesASuspendedTarget(t *testing.T) {
	f := newFixture(t)
	s := f.startActAs(t, "bossacc", "suspacc")
	tok := f.actAsToken(t, "bossacc", "suspacc", s.SID, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})
	wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
}

// The act-as token is checked against the real actor: the actor's revocation ends it too.
func TestAuthenticateActAsFollowsTheActorRevocation(t *testing.T) {
	f := newFixture(t)
	s := f.startActAs(t, "bossacc", "midacc")
	tok := f.actAsToken(t, "bossacc", "midacc", s.SID, auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute), ExpiresAt: time.Now().Add(time.Hour)})
	dbtest.SetSessionsRevokedAt(t, dbtest.Pool(t), "bossacc", time.Now().Add(-time.Second))
	wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "UNAUTHORIZED", "Invalid or expired access token")
}

func TestAuthenticateActAsFailsClosedWhenRedisIsDown(t *testing.T) {
	pool := dbtest.Pool(t)
	f := newFixture(t)
	s := f.startActAs(t, "bossacc", "midacc")
	tok := f.actAsToken(t, "bossacc", "midacc", s.SID, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})

	dead := dbtest.Redis(t, redisSlot)
	_ = dead.Close()
	guard := middleware.NewGuard(middleware.GuardOptions{DB: pool, Tokens: f.tokens, ActAs: rbac.NewActAsStore(dead), Activity: f.log})
	wantError(t, serve(httpx.Chain(whoami(), guard.Authenticate), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
}

// BR9, BR11: an act-as token past its exp ends its own session. Only the call that deletes the key writes the entry.
func TestAuthenticateExpiredActAsTokenEndsItsSession(t *testing.T) {
	f := newFixture(t)
	s := f.startActAs(t, "bossacc", "midacc")
	tok := f.actAsToken(t, "bossacc", "midacc", s.SID, auth.IssueOptions{IssuedAt: time.Now().Add(-2 * time.Hour), ExpiresAt: time.Now().Add(-time.Hour)})

	wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
	if got, _ := f.actAs.Read(context.Background(), "bossacc"); got != nil {
		t.Fatal("the session is still stored")
	}
	wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")

	entries := f.log.all()
	if len(entries) != 1 || entries[0].Email != "bossacc@example.test" || entries[0].Activity != "LOGOUT" ||
		entries[0].Description != "Selesai act-as sebagai midacc@example.test (waktu habis)" {
		t.Fatalf("log = %+v", entries)
	}
}

func TestAuthenticateExpiredPlainTokenIsAnOrdinary401(t *testing.T) {
	f := newFixture(t)
	tok, _ := f.tokens.EncryptAccess(auth.AccessClaims{Sub: "midacc", Fid: "fam-midacc"}, auth.IssueOptions{IssuedAt: time.Now().Add(-2 * time.Hour), ExpiresAt: time.Now().Add(-time.Hour)})
	wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "UNAUTHORIZED", "Invalid or expired access token")
	if n := len(f.log.all()); n != 0 {
		t.Fatalf("%d log entries", n)
	}
}

func TestRequirePerm(t *testing.T) {
	f := newFixture(t)
	withPerm := func(key string) http.Handler {
		return httpx.Chain(whoami(), f.guard.Authenticate, middleware.RequirePerm(key))
	}
	plain := bearer(f.access(t, "midacc")) // perms: user:read
	if rec := serve(withPerm(rbac.UserRead), get("/x", plain...)); rec.Code != 200 {
		t.Fatalf("held key: %d", rec.Code)
	}
	wantError(t, serve(withPerm(rbac.UserCreate), get("/x", plain...)), 403, "ForbiddenError", "FORBIDDEN", "Permission required: user:create")

	system := bearer(f.access(t, "sysacc", func(c *auth.AccessClaims) { c.IsSystem = true; c.Perms = nil }))
	if rec := serve(withPerm(rbac.UserCreate), get("/x", system...)); rec.Code != 200 {
		t.Fatalf("system bypass: %d", rec.Code)
	}
	// 401 comes before 403.
	wantError(t, serve(withPerm(rbac.UserCreate), get("/x")), 401, "UnauthorizedError", "UNAUTHORIZED", "")
}

func TestRequireAnyPerm(t *testing.T) {
	f := newFixture(t)
	h := httpx.Chain(whoami(), f.guard.Authenticate, middleware.RequireAnyPerm(rbac.UserCreate, rbac.UserRead))
	if rec := serve(h, get("/x", bearer(f.access(t, "midacc"))...)); rec.Code != 200 {
		t.Fatalf("one held key: %d", rec.Code)
	}
	deny := httpx.Chain(whoami(), f.guard.Authenticate, middleware.RequireAnyPerm(rbac.UserCreate, rbac.UserDelete))
	wantError(t, serve(deny, get("/x", bearer(f.access(t, "midacc"))...)), 403, "ForbiddenError", "FORBIDDEN", "One permission required: user:create, user:delete")
}

func TestRequirePermWithoutAUserIsForbidden(t *testing.T) {
	// The TypeScript check reads `user?.perms`, so a missing user is 403, not a crash.
	wantError(t, serve(httpx.Chain(whoami(), middleware.RequirePerm(rbac.UserRead)), get("/x")), 403, "ForbiddenError", "FORBIDDEN", "")
}

func TestForbidActAsAndRequireSystem(t *testing.T) {
	f := newFixture(t)
	s := f.startActAs(t, "bossacc", "midacc")
	actTok := f.actAsToken(t, "bossacc", "midacc", s.SID, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})

	forbid := httpx.Chain(whoami(), f.guard.Authenticate, middleware.ForbidActAs)
	wantError(t, serve(forbid, get("/x", bearer(actTok)...)), 403, "ForbiddenError", "ACT_AS_BLOCKED", "Aksi ini tidak tersedia saat act-as")
	if rec := serve(forbid, get("/x", bearer(f.access(t, "midacc"))...)); rec.Code != 200 {
		t.Fatalf("no act-as: %d", rec.Code)
	}

	system := httpx.Chain(whoami(), f.guard.Authenticate, middleware.RequireSystem)
	wantError(t, serve(system, get("/x", bearer(f.access(t, "midacc"))...)), 403, "ForbiddenError", "FORBIDDEN", "Akses terbatas untuk Developer atau System position")
	if rec := serve(system, get("/x", bearer(f.access(t, "sysacc", func(c *auth.AccessClaims) { c.IsSystem = true }))...)); rec.Code != 200 {
		t.Fatalf("system: %d", rec.Code)
	}
}

func TestRequireActAsCapability(t *testing.T) {
	f := newFixture(t)
	h := httpx.Chain(whoami(), f.guard.Authenticate, f.guard.RequireActAsCapability)
	for _, id := range []string{"sysacc", "bossacc"} {
		if rec := serve(h, get("/x", bearer(f.access(t, id))...)); rec.Code != 200 {
			t.Fatalf("%s: %d", id, rec.Code)
		}
	}
	// No grant: the database decides, not the token.
	wantError(t, serve(h, get("/x", bearer(f.access(t, "midacc", func(c *auth.AccessClaims) { c.IsSystem = true }))...)), 403, "ForbiddenError", "ACT_AS_NOT_ELIGIBLE", "Akun Anda tidak memiliki izin act-as")

	// No nesting: an act-as token never starts act-as.
	s := f.startActAs(t, "bossacc", "midacc")
	actTok := f.actAsToken(t, "bossacc", "midacc", s.SID, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})
	wantError(t, serve(h, get("/x", bearer(actTok)...)), 403, "ForbiddenError", "ACT_AS_BLOCKED", "Act-as tidak dapat dimulai dari sesi act-as")
}

// ── BR23: the flag "must change password" ────────────────────────────────────

// mustChangeMux mounts every pattern behind Authenticate and RequireActive, as a module route does. The mux
// sets r.Pattern, which RequireActive matches against the allowlist.
func (f *fixture) mustChangeMux(patterns ...string) http.Handler {
	mux := http.NewServeMux()
	for _, p := range patterns {
		mux.Handle(p, httpx.Chain(whoami(), f.guard.Authenticate, f.guard.RequireActive))
	}
	return mux
}

func setMustChange(t *testing.T, id string, flag bool) {
	t.Helper()
	if _, err := dbtest.Pool(t).Exec(context.Background(), `UPDATE accounts SET must_change_password = $2 WHERE id = $1`, id, flag); err != nil {
		t.Fatal(err)
	}
}

func call(h http.Handler, method, path, token string) int {
	return serve(h, request(method, path, "", bearer(token)...)).Code
}

// E-AC41 (BR23): an account with the flag that holds the key still gets 403 PASSWORD_CHANGE_REQUIRED on every
// mutation route outside the allowlist, and the handler never runs.
func TestE_AC41_FlaggedAccountIsRefusedOnEveryRouteOutsideTheAllowlist(t *testing.T) {
	f := newFixture(t)
	setMustChange(t, "midacc", true)
	tok := f.access(t, "midacc")
	routes := []struct{ pattern, method, path string }{
		{"POST /api/app/employee/employees", http.MethodPost, "/api/app/employee/employees"},
		{"POST /api/app/employee/employees/{id}/status", http.MethodPost, "/api/app/employee/employees/e1/status"},
		{"PATCH /api/app/users/{id}/status", http.MethodPatch, "/api/app/users/u1/status"},
		{"POST /api/app/me/addresses", http.MethodPost, "/api/app/me/addresses"},
		{"GET /api/app/employee/employees", http.MethodGet, "/api/app/employee/employees"},
		{"PATCH /api/app/me", http.MethodPatch, "/api/app/me"},
	}
	patterns := make([]string, len(routes))
	for i, r := range routes {
		patterns[i] = r.pattern
	}
	h := f.mustChangeMux(patterns...)
	for _, r := range routes {
		rec := serve(h, request(r.method, r.path, "", bearer(tok)...))
		wantError(t, rec, 403, "ForbiddenError", "PASSWORD_CHANGE_REQUIRED", "")
	}
}

// E-AC42 (BR23): the routes of the allowlist answer for a flagged account. The same account is refused on a
// route that is not on the list, so the pass is the allowlist and not a missing check.
func TestE_AC42_AllowlistRoutesPassForAFlaggedAccount(t *testing.T) {
	f := newFixture(t)
	setMustChange(t, "midacc", true)
	tok := f.access(t, "midacc")
	h := f.mustChangeMux("PATCH /api/app/me/password", "GET /api/app/me", "GET /api/app/me/addresses")

	if code := call(h, http.MethodPatch, "/api/app/me/password", tok); code != 200 {
		t.Fatalf("PATCH /api/app/me/password = %d", code)
	}
	if code := call(h, http.MethodGet, "/api/app/me", tok); code != 200 {
		t.Fatalf("GET /api/app/me = %d", code)
	}
	if code := call(h, http.MethodGet, "/api/app/me/addresses", tok); code != 403 {
		t.Fatalf("GET /api/app/me/addresses = %d, want 403 (not on the list)", code)
	}
	// The list holds exactly the two /api/app routes of employee/api.md; the three others never reach RequireActive.
	want := []string{"PATCH /api/app/me/password", "GET /api/app/me"}
	if got := middleware.MustChangeAllowlist; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("MustChangeAllowlist = %v, want %v", got, want)
	}
}

// An account without the flag passes every route: the flag is the only reason for the refusal (E-AC36 control).
func TestE_AC36_AccountWithoutTheFlagIsNotRefused(t *testing.T) {
	f := newFixture(t)
	tok := f.access(t, "midacc")
	h := f.mustChangeMux("GET /api/app/employee/employees")
	if code := call(h, http.MethodGet, "/api/app/employee/employees", tok); code != 200 {
		t.Fatalf("status = %d, want 200", code)
	}
	setMustChange(t, "midacc", true)
	if code := call(h, http.MethodGet, "/api/app/employee/employees", tok); code != 403 {
		t.Fatalf("flagged status = %d, want 403", code)
	}
	setMustChange(t, "midacc", false)
	if code := call(h, http.MethodGet, "/api/app/employee/employees", tok); code != 200 {
		t.Fatalf("cleared status = %d, want 200", code)
	}
}

// AC112, AB33, L381: a flag set after the token was issued refuses the next call, once the update commits. The
// guard reads the flag from the database on each request: a transaction that holds the account row with an
// uncommitted flag does not change the answer, and the commit does.
func TestAC112_AFlagSetAfterTheTokenRefusesTheNextCall(t *testing.T) {
	f := newFixture(t)
	tok := f.access(t, "midacc")
	h := f.mustChangeMux("GET /api/app/employee/employees")
	if code := call(h, http.MethodGet, "/api/app/employee/employees", tok); code != 200 {
		t.Fatalf("before the flag = %d, want 200", code)
	}

	tx, err := dbtest.Pool(t).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), `UPDATE accounts SET must_change_password = true WHERE id = 'midacc'`); err != nil {
		t.Fatal(err)
	}
	// The account row is locked by the open transaction. The read of the guard is not blocked and sees the committed value.
	if code := call(h, http.MethodGet, "/api/app/employee/employees", tok); code != 200 {
		t.Fatalf("with an uncommitted flag = %d, want 200", code)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantError(t, serve(h, request(http.MethodGet, "/api/app/employee/employees", "", bearer(tok)...)), 403, "ForbiddenError", "PASSWORD_CHANGE_REQUIRED", "")
}

// seedGuardCompanies adds companies CA and CB to the fixture and links accounts to them.
// companies is not in ResetAccessData, so the helper empties it first (account_companies goes with accounts).
func seedGuardCompanies(t *testing.T, links map[string][]string) {
	t.Helper()
	pool := dbtest.Pool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM companies`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"CA", "CB"} {
		if _, err := pool.Exec(ctx, `INSERT INTO companies (id, code, legal_name, updated_at) VALUES ($1::text, $1::text, $1::text, now())`, id); err != nil {
			t.Fatal(err)
		}
	}
	for account, companies := range links {
		for _, company := range companies {
			if _, err := pool.Exec(ctx, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, account, company); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// scopeOfRequest answers the company scope that rbac.CompanyScope reads for the user of the request.
func scopeOfRequest(t *testing.T) http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		u, found := auth.UserFrom(r.Context())
		if !found {
			return httpx.Unauthorized("", "")
		}
		scope, err := rbac.CompanyScope(r.Context(), dbtest.Pool(t), u)
		if err != nil {
			return err
		}
		ids := scope.IDs
		if ids == nil {
			ids = []string{}
		}
		httpx.WriteSuccess(w, 200, map[string]any{"id": u.ID, "all": scope.All, "ids": ids})
		return nil
	})
}

// AC15 and AC-L7 (act-as part): Given an all-scope actor in an act-as session as `u-a` {CA}, when the next request reads the
// scope, then it is the scope of the target: {CA}, not the all scope of the actor.
func TestAC15_AnActAsSessionReadsTheTargetCompanyScope(t *testing.T) {
	f := newFixture(t) // bossacc holds company:access:all
	seedGuardCompanies(t, map[string][]string{"midacc": {"CA"}})
	s := f.startActAs(t, "bossacc", "midacc")
	tok := f.actAsToken(t, "bossacc", "midacc", s.SID, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})

	rec := serve(httpx.Chain(scopeOfRequest(t), f.guard.Authenticate, f.guard.RequireActive), get("/x", bearer(tok)...))

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	d := data(t, decode(t, rec))
	ids, _ := d["ids"].([]any)
	if d["id"] != "midacc" || d["all"] != false || len(ids) != 1 || ids[0] != "CA" {
		t.Fatalf("scope = %v, want the target midacc with {CA} and no all scope", d)
	}
}

// Act-as BR10 re-check (user BR5, BR6): a session stays valid while the actor scope holds every
// company of the target list, and ends on the next request after the actor scope drops one.
func TestAuthenticateActAsEndsWhenTheActorScopeNoLongerHoldsTheTargetCompanies(t *testing.T) {
	narrow := func(t *testing.T) *fixture {
		t.Helper()
		f := newFixture(t)
		// bossacc loses the all-companies key: the company predicate now applies to it.
		if _, err := dbtest.Pool(t).Exec(context.Background(), `UPDATE roles SET permissions = ARRAY['user:read']::text[] WHERE id = 'r-boss'`); err != nil {
			t.Fatal(err)
		}
		return f
	}
	exp := auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)}

	t.Run("the session works while the target list is inside the actor scope", func(t *testing.T) {
		f := narrow(t)
		seedGuardCompanies(t, map[string][]string{"bossacc": {"CA"}, "midacc": {"CA"}})
		s := f.startActAs(t, "bossacc", "midacc")
		tok := f.actAsToken(t, "bossacc", "midacc", s.SID, exp)

		if rec := serve(f.authed(), get("/x", bearer(tok)...)); rec.Code != 200 {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
		if got, _ := f.actAs.Read(context.Background(), "bossacc"); got == nil {
			t.Fatal("the session was removed although the target is in scope")
		}
	})

	t.Run("the actor drops the company of the target", func(t *testing.T) {
		f := narrow(t)
		seedGuardCompanies(t, map[string][]string{"bossacc": {"CA"}, "midacc": {"CA"}})
		s := f.startActAs(t, "bossacc", "midacc")
		tok := f.actAsToken(t, "bossacc", "midacc", s.SID, exp)
		if rec := serve(f.authed(), get("/x", bearer(tok)...)); rec.Code != 200 {
			t.Fatalf("before the change: status = %d", rec.Code)
		}

		pool := dbtest.Pool(t)
		if _, err := pool.Exec(context.Background(), `DELETE FROM account_companies WHERE account_id = 'bossacc'`); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(context.Background(), `INSERT INTO account_companies (account_id, company_id) VALUES ('bossacc', 'CB')`); err != nil {
			t.Fatal(err)
		}

		wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
		if got, _ := f.actAs.Read(context.Background(), "bossacc"); got != nil {
			t.Fatal("the session is still stored")
		}
	})

	t.Run("the target gains a company outside the actor scope", func(t *testing.T) {
		f := narrow(t)
		seedGuardCompanies(t, map[string][]string{"bossacc": {"CA"}, "midacc": {"CA"}})
		s := f.startActAs(t, "bossacc", "midacc")
		tok := f.actAsToken(t, "bossacc", "midacc", s.SID, exp)

		if _, err := dbtest.Pool(t).Exec(context.Background(), `INSERT INTO account_companies (account_id, company_id) VALUES ('midacc', 'CB')`); err != nil {
			t.Fatal(err)
		}

		wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
	})

	t.Run("a target with an empty list is refused for an actor without the all scope", func(t *testing.T) {
		f := narrow(t)
		seedGuardCompanies(t, map[string][]string{"bossacc": {"CA"}})
		s := f.startActAs(t, "bossacc", "midacc")
		tok := f.actAsToken(t, "bossacc", "midacc", s.SID, exp)

		wantError(t, serve(f.authed(), get("/x", bearer(tok)...)), 401, "UnauthorizedError", "ACT_AS_ENDED", "")
	})
}

// The flag of the target counts in an act-as session: the user of the request is the target.
func TestRequireActiveAppliesTheFlagOfTheActAsTarget(t *testing.T) {
	f := newFixture(t)
	setMustChange(t, "midacc", true)
	s := f.startActAs(t, "bossacc", "midacc")
	tok := f.actAsToken(t, "bossacc", "midacc", s.SID, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})
	h := f.mustChangeMux("GET /api/app/employee/employees", "GET /api/app/me")
	wantError(t, serve(h, request(http.MethodGet, "/api/app/employee/employees", "", bearer(tok)...)), 403, "ForbiddenError", "PASSWORD_CHANGE_REQUIRED", "")
	if code := call(h, http.MethodGet, "/api/app/me", tok); code != 200 {
		t.Fatalf("allowlist route = %d, want 200", code)
	}
}
