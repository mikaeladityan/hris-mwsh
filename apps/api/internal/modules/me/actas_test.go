package me

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Ported from src/test/me/act-as/act-as.route.test.ts, act-as.service.test.ts, and act-as.fixtures.ts
// (BR4, BR5, BR9, BR11, BR13; AC5 to AC12, AC23, AC25, AC29; AB1, AB6, AB8, AB9, AB10; ADR 0007), from the
// act-as cases of src/test/middleware/forbid-act-as.routes.test.ts, and from the notification AC45 case.
// Not ported here: the calls of the act-as token to /api/app/users and /api/app/activity-logs. They cross
// into other modules and belong to the integration test of T14.

const actAsPath = "/api/app/me/act-as"

// Data of docs/modules/act-as/README.md → Acceptance criteria. Divisions: ops with sub-Division keuangan, and
// purch. Ranks: manager 2, head 3, staff 4.
var actAsAccounts = map[string]string{
	"budi": "00000000-0000-4000-8000-000000000001",
	"andi": "00000000-0000-4000-8000-000000000002",
	"sari": "00000000-0000-4000-8000-000000000003",
	"rina": "00000000-0000-4000-8000-000000000004",
	"tono": "00000000-0000-4000-8000-000000000005",
	"off":  "00000000-0000-4000-8000-000000000006",
	"dev":  "00000000-0000-4000-8000-000000000007",
	"dev2": "00000000-0000-4000-8000-000000000008",
}

func aid(key string) string    { return actAsAccounts[key] }
func aemail(key string) string { return aid(key) + "@example.test" }

// actAsFixture seeds the accounts. Budi holds grant G1 on ops.
func actAsFixture(e *env) {
	e.t.Helper()
	dbtest.SeedDivision(e.t, e.pool, "ops", "")
	dbtest.SeedDivision(e.t, e.pool, "keuangan", "ops")
	dbtest.SeedDivision(e.t, e.pool, "purch", "")
	for _, p := range []struct {
		id     string
		rank   int
		system bool
	}{{"manager", 2, false}, {"head", 3, false}, {"staff2", 4, false}, {"sys", 0, true}} {
		rank := p.rank
		if p.system {
			dbtest.SeedPosition(e.t, e.pool, p.id, nil, true)
			continue
		}
		dbtest.SeedPosition(e.t, e.pool, p.id, &rank, false)
	}
	role := func(division, position string) string {
		id := division + "-" + position
		dbtest.SeedRole(e.t, e.pool, id, division, position, []string{"user:read"})
		return id
	}
	roles := map[string]string{
		"ops-manager": role("ops", "manager"), "ops-head": role("ops", "head"), "keuangan-staff2": role("keuangan", "staff2"),
		"keuangan-manager": role("keuangan", "manager"), "purch-staff2": role("purch", "staff2"), "ops-sys": role("ops", "sys"),
		"purch-sys": role("purch", "sys"),
	}
	account := func(key, roleKey, first, status string) {
		dbtest.SeedAccount(e.t, e.pool, aid(key), status, roles[roleKey])
		mustExec(e.t, e.pool, `INSERT INTO users (id, account_id, first_name, last_name, updated_at) VALUES ($1, $2, $3, 'Test', now())`, "u-"+key, aid(key), first)
	}
	account("budi", "ops-manager", "Budi", "ACTIVE")
	account("andi", "ops-head", "Andi", "ACTIVE")
	account("sari", "keuangan-staff2", "Sari", "ACTIVE")
	account("rina", "keuangan-manager", "Rina", "ACTIVE")
	account("tono", "purch-staff2", "Tono", "ACTIVE")
	account("off", "keuangan-staff2", "Off", "SUSPENDED")
	account("dev", "ops-sys", "Dev", "ACTIVE")
	account("dev2", "purch-sys", "Dev2", "ACTIVE")
	dbtest.SeedActAsGrant(e.t, e.pool, aid("budi"), "ops")
	// Budi holds the all-companies scope, so the company predicate of act-as lets every target pass (T11).
	// The company tests narrow it with narrowBudi.
	mustExec(e.t, e.pool, `UPDATE roles SET permissions = permissions || ARRAY['company:access:all']::text[] WHERE id = $1`, roles["ops-manager"])
}

func (e *env) tokenOf(key string) string { return e.token(aid(key)) }

// recentAuthTokenOf is the token of a device session whose password was entered just now (step-up, SP-BR13): starting
// act-as needs it. The session rows are written once for each account (the call may repeat).
func (e *env) recentAuthTokenOf(key string, issued ...time.Time) string {
	e.t.Helper()
	family := "fam-" + key
	mustExec(e.t, e.pool, `INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at)
		VALUES ('rt-' || $2::text, 'rt-' || $2::text, $2, $1, (now() AT TIME ZONE 'UTC') + interval '1 day') ON CONFLICT DO NOTHING`, aid(key), family)
	mustExec(e.t, e.pool, `INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label, reauth_at)
		VALUES ('s-' || $2::text, $1, $2, now(), now(), now() + interval '90 days', 'Perangkat uji', now())
		ON CONFLICT (family_id) DO UPDATE SET reauth_at = now()`, aid(key), family)
	opt := platformauth.IssueOptions{}
	if len(issued) > 0 {
		opt.IssuedAt = issued[0]
	}
	tok, err := e.tokens.EncryptAccess(platformauth.AccessClaims{Sub: aid(key), Role: "staffrole", Email: aemail(key), Fid: family}, opt)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

func (e *env) callAs(key, method, path string, body any) *httptest.ResponseRecorder {
	// The start route needs a step-up; the other routes take the plain token of the account.
	if method == http.MethodPost && path == "/session" {
		return e.as(e.recentAuthTokenOf(key), method, actAsPath+path, body)
	}
	return e.as(e.tokenOf(key), method, actAsPath+path, body)
}

func (e *env) startAs(key, target string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.callAs(key, http.MethodPost, "/session", map[string]any{"target_account_id": aid(target)})
}

// actAsTokenOf returns the act-as access token of a started session.
func actAsTokenOf(t testing.TB, rec *httptest.ResponseRecorder) string {
	t.Helper()
	wantStatus(t, rec, 201)
	return get[string](t, get[map[string]any](t, objectOf(t, rec), "tokens"), "accessToken")
}

func (e *env) sessionOf(key string) *rbac.ActAsSession {
	e.t.Helper()
	s, err := rbac.NewActAsStore(e.rdb).Read(context.Background(), aid(key))
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) sessionKeyExists(key string) bool {
	e.t.Helper()
	n, err := e.rdb.Exists(context.Background(), "act-as:session:"+aid(key)).Result()
	if err != nil {
		e.t.Fatal(err)
	}
	return n == 1
}

// startAt stores a session that began at the time, with no request (the expiry and cleanup cases).
func (e *env) startAt(actor, target string, at time.Time) {
	e.t.Helper()
	if _, _, err := rbac.NewActAsStore(e.rdb).Start(context.Background(), aid(actor), aid(target), at); err != nil {
		e.t.Fatal(err)
	}
}

func emailsOf(t testing.TB, items any) []string {
	t.Helper()
	var out []string
	for _, item := range items.([]any) {
		out = append(out, item.(map[string]any)["email"].(string))
	}
	sort.Strings(out)
	return out
}

func TestActAsRoutesNeedAToken(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	for _, c := range []struct{ method, path string }{
		{http.MethodGet, ""},
		{http.MethodGet, "/targets"},
		{http.MethodPost, "/session"},
		{http.MethodPost, "/session/resume"},
		{http.MethodDelete, "/session"},
	} {
		wantError(t, e.do(c.method, actAsPath+c.path, nil), 401, "UnauthorizedError", "")
	}
}

// AC10, S01: an account with no grant and no system Position cannot list or start.
func TestAccountWithoutCapabilityGets403NotEligible(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	wantError(t, e.callAs("andi", http.MethodGet, "/targets", nil), 403, "ForbiddenError", "ACT_AS_NOT_ELIGIBLE")
	wantError(t, e.startAs("andi", "sari"), 403, "ForbiddenError", "ACT_AS_NOT_ELIGIBLE")

	if e.sessionKeyExists("andi") {
		t.Fatal("a refused start left a session")
	}
}

func TestResumeHasNoCapabilityGuardSoWithoutASessionItAnswers404(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	wantError(t, e.callAs("andi", http.MethodPost, "/session/resume", nil), 404, "NotFoundError", "")
}

func TestStatusStaysOpenForAnAccountThatCannotStart(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	rec := e.callAs("andi", http.MethodGet, "", nil)

	wantStatus(t, rec, 200)
	if got := objectOf(t, rec); got["can_start"] != false || got["session"] != nil {
		t.Fatalf("data = %v, want can_start false and no session", got)
	}
}

func TestStatusCanStartForAGranteeAndASystemAccountAndShowsTheSession(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	if got := objectOf(t, e.callAs("budi", http.MethodGet, "", nil)); got["can_start"] != true || got["session"] != nil {
		t.Fatalf("budi before start = %v", got)
	}
	if got := objectOf(t, e.callAs("dev", http.MethodGet, "", nil)); got["can_start"] != true {
		t.Fatalf("dev = %v", got)
	}
	actAsTokenOf(t, e.startAs("budi", "sari"))

	data := objectOf(t, e.callAs("budi", http.MethodGet, "", nil))

	session := get[map[string]any](t, data, "session")
	target := get[map[string]any](t, session, "target")
	if data["can_start"] != true || target["email"] != aemail("sari") || target["id"] != aid("sari") || target["name"] != "Sari Test" {
		t.Fatalf("data = %v", data)
	}
}

// An act-as token reads the session of its actor.
func TestStatusThroughAnActAsTokenShowsTheSessionOfTheActor(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	token := actAsTokenOf(t, e.startAs("budi", "sari"))

	data := objectOf(t, e.as(token, http.MethodGet, actAsPath, nil))

	target := get[map[string]any](t, get[map[string]any](t, data, "session"), "target")
	if target["id"] != aid("sari") {
		t.Fatalf("data = %v", data)
	}
}

func TestStatusIgnoresAnExpiredSession(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	e.startAt("budi", "sari", time.Now().Add(-2*time.Hour))

	if got := objectOf(t, e.callAs("budi", http.MethodGet, "", nil)); got["session"] != nil {
		t.Fatalf("data = %v, want no active session", got)
	}
}

// r4-f1-F3: the act-as token takes the issue time of the token that authenticated the request.
func TestStartTokenCarriesTheIssueTimeOfTheAuthenticatingToken(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	issued := time.Now().Add(-2 * time.Minute).Truncate(time.Millisecond)
	authenticating := e.recentAuthTokenOf("budi", issued)

	token := actAsTokenOf(t, e.as(authenticating, http.MethodPost, actAsPath+"/session", map[string]any{"target_account_id": aid("sari")}))

	claims, err := e.tokens.DecryptAccess(token)
	if err != nil || claims.IssuedAt == nil || !claims.IssuedAt.Equal(issued) {
		t.Fatalf("iat = %v (%v), want %v", claims.IssuedAt, err, issued)
	}
}

// AC5, AC13, BR9.
func TestGranteeStartsOnALowerRankAndGetsATokenThatWorksAsTheTarget(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	rec := e.startAs("budi", "sari")

	token := actAsTokenOf(t, rec)
	data := objectOf(t, rec)
	tokens := get[map[string]any](t, data, "tokens")
	expiresIn := get[float64](t, tokens, "accessTokenExpiresIn")
	if expiresIn <= 3590 || expiresIn > 3600 {
		t.Fatalf("accessTokenExpiresIn = %v, want 3591..3600", expiresIn)
	}
	started, _ := time.Parse(time.RFC3339, get[string](t, data, "started_at"))
	expires, _ := time.Parse(time.RFC3339, get[string](t, data, "expires_at"))
	if expires.Sub(started) != 60*time.Minute {
		t.Fatalf("session length = %v, want 60 minutes", expires.Sub(started))
	}
	claims, err := e.tokens.DecryptAccess(token)
	if err != nil {
		t.Fatal(err)
	}
	session := e.sessionOf("budi")
	if claims.Sub != aid("sari") || claims.Email != aemail("sari") || claims.IsSystem || claims.Act == nil ||
		claims.Act.Sub != aid("budi") || claims.Act.Email != aemail("budi") || claims.Act.SID != session.SID {
		t.Fatalf("claims = %+v act=%+v, session %+v", claims, claims.Act, session)
	}
	if target := get[map[string]any](t, data, "target"); target["id"] != aid("sari") || target["email"] != aemail("sari") || target["name"] != "Sari Test" {
		t.Fatalf("target = %v", target)
	}

	me := objectOf(t, e.as(token, http.MethodGet, "/api/app/me", nil))
	if get[map[string]any](t, me, "account")["email"] != aemail("sari") {
		t.Fatalf("/me as the token = %v, want sari", me)
	}
	// AC6: a grantee also starts on the same Division.
	wantStatus(t, e.startAs("budi", "andi"), 201)
}

// AC7, AC8, AC9, AB1, AB9.
func TestStartRefusesSameRankOutsideScopeSuspendedAndSystemTargets(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	for _, target := range []string{"rina", "tono", "off", "dev"} {
		wantError(t, e.startAs("budi", target), 403, "ForbiddenError", "ACT_AS_NOT_ELIGIBLE")
	}

	if e.sessionKeyExists("budi") || len(e.activities()) != 0 {
		t.Fatal("a refused start left a session or an entry")
	}
}

// AC11, AC12, AB9.
func TestSystemAccountStartsOnAnyActiveNonSystemAccountButNotOnASystemAccountOrItself(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	wantStatus(t, e.startAs("dev", "tono"), 201)
	wantError(t, e.startAs("dev", "dev2"), 403, "ForbiddenError", "ACT_AS_NOT_ELIGIBLE")
	wantError(t, e.startAs("dev", "dev"), 403, "ForbiddenError", "ACT_AS_NOT_ELIGIBLE")
}

func TestStartRefusesAnUnknownAccountWith404AndABadBodyWith422(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	wantError(t, e.callAs("budi", http.MethodPost, "/session", map[string]any{"target_account_id": "00000000-0000-4000-8000-0000000000ff"}), 404, "NotFoundError", "")
	for _, body := range []map[string]any{
		{"target_account_id": "nope"},
		{"target_account_id": aid("sari"), "extra": 1},
		{},
	} {
		wantError(t, e.callAs("budi", http.MethodPost, "/session", body), 422, "ValidationError", "VALIDATION_ERROR")
	}
}

// AB8: no nesting. An act-as token cannot start, resume, or list.
func TestAnActAsTokenCannotStartResumeOrList(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	token := actAsTokenOf(t, e.startAs("budi", "andi"))

	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/session", map[string]any{"target_account_id": aid("sari")}},
		{http.MethodPost, "/session/resume", nil},
		{http.MethodGet, "/targets", nil},
	} {
		wantError(t, e.as(token, c.method, actAsPath+c.path, c.body), 403, "ForbiddenError", "ACT_AS_BLOCKED")
	}
}

// BR8; AB3, AB4, AB5: the routes marked forbid-act-as refuse an act-as token with 403 ACT_AS_BLOCKED, and the
// reads answer for the target (AC45: the notification read state never changes).
func TestForbidActAsRoutesRefuseAnActAsTokenAndReadsAnswerForTheTarget(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	mustExec(t, e.pool, `INSERT INTO notifications (id, slug, account_id, title, message) VALUES ('n1', 'sn1', $1, 'T', 'M')`, aid("sari"))
	token := actAsTokenOf(t, e.startAs("budi", "sari"))

	for _, c := range []struct{ method, path string }{
		{http.MethodPatch, "/api/app/me"},
		{http.MethodPost, "/api/app/me/photo"},
		{http.MethodDelete, "/api/app/me/photo"},
		{http.MethodPatch, "/api/app/me/password"},
		{http.MethodPost, "/api/app/me/act-as/session/resume"},
		{http.MethodPost, "/api/app/me/addresses"},
		{http.MethodPatch, "/api/app/me/addresses/x"},
		{http.MethodDelete, "/api/app/me/addresses/x"},
		{http.MethodPatch, "/api/app/me/addresses/x/default"},
		{http.MethodPost, "/api/app/me/notifications/sn1/read"},
		{http.MethodPost, "/api/app/me/signature"},
		{http.MethodDelete, "/api/app/me/signature"},
	} {
		wantError(t, e.as(token, c.method, c.path, nil), 403, "ForbiddenError", "ACT_AS_BLOCKED")
	}
	if readAtOf(e, "sn1") != nil {
		t.Fatal("an act-as token changed the read state of the target")
	}

	for _, path := range []string{"/api/app/me", "/api/app/me/addresses", "/api/app/me/notifications", "/api/app/me/signature"} {
		wantStatus(t, e.as(token, http.MethodGet, path, nil), 200)
	}
	if got := objectOf(t, e.as(token, http.MethodGet, "/api/app/me/notifications", nil))["total"]; got != float64(1) {
		t.Fatalf("notifications total = %v, want the 1 row of the target", got)
	}
}

// BR11: the entries name the actor, not the target.
func TestStartAndEndWriteTwoEntriesWithTheActorEmailNamingTheTarget(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	e.startAs("budi", "sari")

	ended := e.callAs("budi", http.MethodDelete, "/session", nil)

	wantStatus(t, ended, 200)
	if objectOf(t, ended)["ended"] != true {
		t.Fatalf("data = %v", objectOf(t, ended))
	}
	rows := e.activities()
	if len(rows) != 2 || rows[0].Email != aemail("budi") || rows[0].Activity != "LOGIN" || rows[1] != (logged{aemail("budi"), "LOGOUT", "Selesai act-as sebagai " + aemail("sari")}) {
		t.Fatalf("rows = %+v", rows)
	}
	if !regexp.MustCompile(`^Mulai act-as sebagai ` + regexp.QuoteMeta(aemail("sari")) + ` sampai \d{2}:\d{2}$`).MatchString(rows[0].Description) {
		t.Fatalf("start description = %q", rows[0].Description)
	}
}

// AC29, Q20.
func TestANewStartEndsTheOldSessionAsDiganti(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	e.startAs("budi", "sari")
	e.startAs("budi", "andi")

	rows := e.activities()

	if len(rows) != 3 || rows[1].Description != "Selesai act-as sebagai "+aemail("sari")+" (diganti)" ||
		!regexp.MustCompile(`^Mulai act-as sebagai `+regexp.QuoteMeta(aemail("andi"))).MatchString(rows[2].Description) {
		t.Fatalf("rows = %+v", rows)
	}
	if e.sessionOf("budi").TargetAccountID != aid("andi") {
		t.Fatal("the session does not name the new target")
	}
}

func TestParallelStartsOfOneActorEndWithOneSession(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, target := range []string{"sari", "andi"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.startAs("budi", target).Code
		}()
	}
	wg.Wait()

	if codes[0] != 201 || codes[1] != 201 {
		t.Fatalf("codes = %v, want 201 for both", codes)
	}
	keys, err := e.rdb.Keys(context.Background(), "act-as:session:"+aid("budi")).Result()
	if err != nil || len(keys) != 1 {
		t.Fatalf("keys = %v (%v), want one", keys, err)
	}
	replaced := 0
	for _, r := range e.activities() {
		if r.Activity == "LOGOUT" {
			replaced++
		}
	}
	if replaced != 1 {
		t.Fatalf("diganti entries = %d, want 1", replaced)
	}
}

// AB6: the act-as token ends its own session and is then refused.
func TestTheActAsTokenEndsItsOwnSessionAndIsThenRefused(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	token := actAsTokenOf(t, e.startAs("budi", "sari"))

	res := e.as(token, http.MethodDelete, actAsPath+"/session", nil)

	wantStatus(t, res, 200)
	if objectOf(t, res)["ended"] != true {
		t.Fatalf("data = %v", objectOf(t, res))
	}
	wantError(t, e.as(token, http.MethodGet, "/api/app/me", nil), 401, "UnauthorizedError", "ACT_AS_ENDED")
	var logouts []logged
	for _, r := range e.activities() {
		if r.Activity == "LOGOUT" {
			logouts = append(logouts, r)
		}
	}
	if len(logouts) != 1 || logouts[0].Email != aemail("budi") {
		t.Fatalf("logouts = %+v, want one, with the email of the actor", logouts)
	}
}

func TestTwoParallelEndsWriteOneEndEntry(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	e.startAs("budi", "sari")
	mustExec(t, e.pool, `TRUNCATE logging_activities`)

	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, 2)
	for i := range recs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recs[i] = e.callAs("budi", http.MethodDelete, "/session", nil)
		}()
	}
	wg.Wait()

	ended := 0
	for _, rec := range recs {
		wantStatus(t, rec, 200)
		if objectOf(t, rec)["ended"] == true {
			ended++
		}
	}
	if ended != 1 || len(e.activities()) != 1 {
		t.Fatalf("ended = %d, entries = %+v, want one of each", ended, e.activities())
	}
}

func TestAnEndAfterExpiresAtButBeforeTheKeyTTLWritesOneEntryWaktuHabis(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	e.startAt("budi", "sari", time.Now().Add(-2*time.Hour))

	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, 2)
	for i := range recs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recs[i] = e.callAs("budi", http.MethodDelete, "/session", nil)
		}()
	}
	wg.Wait()

	for _, rec := range recs {
		wantStatus(t, rec, 200)
	}
	e.wantActivity(aemail("budi"), "LOGOUT", "Selesai act-as sebagai "+aemail("sari")+" (waktu habis)")
}

// Q21: with no key (never started, ended, or past the cleanup TTL) the end answers ended false and writes nothing.
func TestAnEndWithNoSessionAnswersEndedFalseAndWritesNoEntry(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	for range 2 {
		rec := e.callAs("budi", http.MethodDelete, "/session", nil)
		wantStatus(t, rec, 200)
		if objectOf(t, rec)["ended"] != false {
			t.Fatalf("data = %v", objectOf(t, rec))
		}
	}
	if len(e.activities()) != 0 {
		t.Fatal("an end with no session wrote an entry")
	}
}

// An act-as token ends only the session of its own sid; the own token ends the current one.
func TestAnEndWithTheSidOfAnOlderSessionLeavesTheNewerSessionAlone(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	e.startAs("budi", "sari")
	older := e.sessionOf("budi")
	e.startAs("budi", "andi")
	newer := e.sessionOf("budi")
	svc := newService(e.d)

	stale, err := svc.endActAs(context.Background(), aid("budi"), older.SID)

	if err != nil || stale.Ended {
		t.Fatalf("stale end = %+v, %v, want ended false", stale, err)
	}
	if got := e.sessionOf("budi"); got == nil || *got != *newer {
		t.Fatalf("session = %+v, want the newer one %+v", got, newer)
	}
	current, err := svc.endActAs(context.Background(), aid("budi"), newer.SID)
	if err != nil || !current.Ended {
		t.Fatalf("end with the current sid = %+v, %v", current, err)
	}
}

func TestResumeIssuesANewTokenForTheSameSession(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	started := objectOf(t, e.startAs("budi", "sari"))

	rec := e.callAs("budi", http.MethodPost, "/session/resume", nil)

	wantStatus(t, rec, 200)
	data := objectOf(t, rec)
	token := get[string](t, get[map[string]any](t, data, "tokens"), "accessToken")
	claims, err := e.tokens.DecryptAccess(token)
	if err != nil || claims.Act == nil || claims.Act.SID != e.sessionOf("budi").SID {
		t.Fatalf("claims = %+v (%v), want the sid of the session", claims, err)
	}
	if data["started_at"] != started["started_at"] || data["expires_at"] != started["expires_at"] || get[map[string]any](t, data, "target")["id"] != aid("sari") {
		t.Fatalf("resume = %v, started = %v", data, started)
	}
	if me := objectOf(t, e.as(token, http.MethodGet, "/api/app/me", nil)); get[map[string]any](t, me, "account")["email"] != aemail("sari") {
		t.Fatalf("/me as the resumed token = %v", me)
	}
	rows := e.activities()
	last := rows[len(rows)-1]
	if last.Email != aemail("budi") || last.Activity != "LOGIN" ||
		!regexp.MustCompile(`^Lanjut act-as sebagai `+regexp.QuoteMeta(aemail("sari"))+` sampai \d{2}:\d{2}$`).MatchString(last.Description) {
		t.Fatalf("newest entry = %+v, want the LOGIN entry of the resume", last)
	}
}

func TestResumeWithoutASessionOrAfterExpiresAtIs404(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	wantError(t, e.callAs("budi", http.MethodPost, "/session/resume", nil), 404, "NotFoundError", "")
	e.startAt("budi", "sari", time.Now().Add(-2*time.Hour))
	wantError(t, e.callAs("budi", http.MethodPost, "/session/resume", nil), 404, "NotFoundError", "")
}

// BR10, BR11: a resume after the grant is gone ends the session, writes one entry, and answers 403.
func TestResumeAfterTheGrantIsRevokedAnswers403EndsTheSessionAndWritesOneEntry(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	e.startAs("budi", "sari")
	mustExec(t, e.pool, `TRUNCATE logging_activities`)
	mustExec(t, e.pool, `DELETE FROM act_as_grant_divisions WHERE account_id = $1`, aid("budi"))

	rec := e.callAs("budi", http.MethodPost, "/session/resume", nil)

	wantError(t, rec, 403, "ForbiddenError", "ACT_AS_NOT_ELIGIBLE")
	if e.sessionKeyExists("budi") {
		t.Fatal("the session is still there")
	}
	e.wantActivity(aemail("budi"), "LOGOUT", "Selesai act-as sebagai "+aemail("sari")+" (tidak berhak lagi)")
	// A repeat: the session is gone, so it is 404 and writes no second entry.
	wantError(t, e.callAs("budi", http.MethodPost, "/session/resume", nil), 404, "NotFoundError", "")
	if len(e.activities()) != 1 {
		t.Fatal("a repeat wrote a second end entry")
	}
}

func TestTwoParallelFailingResumesWriteOneEntry(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	// The actor keeps the grant for the capability guard but the target leaves the scope: the grant moves to purch.
	e.startAs("budi", "sari")
	mustExec(t, e.pool, `TRUNCATE logging_activities`)
	mustExec(t, e.pool, `UPDATE act_as_grant_divisions SET division_id = 'purch' WHERE account_id = $1`, aid("budi"))

	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, 2)
	for i := range recs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recs[i] = e.callAs("budi", http.MethodPost, "/session/resume", nil)
		}()
	}
	wg.Wait()

	for _, rec := range recs {
		if rec.Code != 403 && rec.Code != 404 {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
	}
	if n := len(e.activities()); n != 1 {
		t.Fatalf("entries = %+v, want exactly one: the delete that loses writes none", e.activities())
	}
}

// r4-f1-F3, L168: a token issued before an account revocation gets an act-as token that ends with it.
func TestStartAndResumeWithATokenIssuedBeforeARevocationGiveATokenThatEndsWithIt(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	svc := newService(e.d)
	actor := actAsActor{ID: aid("budi"), Email: aemail("budi")}
	issuedAt := time.Now().Add(-2 * time.Second).Truncate(time.Millisecond)

	t.Run("start", func(t *testing.T) {
		dbtest.SetSessionsRevokedAt(t, e.pool, aid("budi"), time.Now().Add(-time.Second))

		started, err := svc.startActAs(context.Background(), actor, aid("sari"), &issuedAt)
		if err != nil {
			t.Fatal(err)
		}
		token := started.Session.Tokens.AccessToken
		if claims, err := e.tokens.DecryptAccess(token); err != nil || !claims.IssuedAt.Equal(issuedAt) {
			t.Fatalf("iat = %v (%v), want %v", claims.IssuedAt, err, issuedAt)
		}
		wantStatus(t, e.as(token, http.MethodGet, "/api/app/me", nil), 401)
	})
	t.Run("resume", func(t *testing.T) {
		resumed, err := svc.resumeActAs(context.Background(), actor, &issuedAt)
		if err != nil {
			t.Fatal(err)
		}
		wantStatus(t, e.as(resumed.Session.Tokens.AccessToken, http.MethodGet, "/api/app/me", nil), 401)
	})
}

func TestStartWithoutAPriorRevocationGivesAWorkingTokenThatKeepsTheSessionExpiry(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	svc := newService(e.d)
	issuedAt := time.Now().Add(-5 * time.Minute).Truncate(time.Millisecond)

	started, err := svc.startActAs(context.Background(), actAsActor{ID: aid("budi"), Email: aemail("budi")}, aid("sari"), &issuedAt)
	if err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.as(started.Session.Tokens.AccessToken, http.MethodGet, "/api/app/me", nil), 200)
	if in := started.Session.Tokens.AccessTokenExpiresIn; in <= 3590 || in > 3600 {
		t.Fatalf("accessTokenExpiresIn = %d, want the session expiry (3591..3600), not the issue time", in)
	}
}

// companyWorld narrows Budi to a plain company administrator and links accounts to companies CA and CB.
// links maps an account key of actAsFixture to its company list. The fixture ranks stay: Budi (manager, rank 2) has
// a grant on ops and keuangan; Andi (head, ops) and Sari (staff2, keuangan) are lower; Rina (manager, keuangan) has
// the same rank as Budi.
func companyWorld(e *env, links map[string][]string) {
	e.t.Helper()
	actAsFixture(e)
	mustExec(e.t, e.pool, `DELETE FROM account_companies`)
	mustExec(e.t, e.pool, `DELETE FROM companies`)
	for _, id := range []string{"CA", "CB"} {
		mustExec(e.t, e.pool, `INSERT INTO companies (id, code, legal_name, updated_at) VALUES ($1::text, $1::text, $1::text, now())`, id)
	}
	// Budi loses the all-companies key that actAsFixture gave it.
	mustExec(e.t, e.pool, `UPDATE roles SET permissions = ARRAY['user:read']::text[] WHERE slug = 'ops-manager'`)
	for key, companies := range links {
		for _, company := range companies {
			mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, aid(key), company)
		}
	}
}

// messageOf returns the message of an error body.
func messageOf(t testing.TB, rec *httptest.ResponseRecorder) string {
	t.Helper()
	msg, _ := decode(t, rec)["message"].(string)
	return msg
}

// AC11: Given `hr-a` (Budi, {A}) holds a grant for the division of `u-a` (Andi {A}), `u-b` (Sari {B}), and an
// account that holds the all-companies key, and rank allows all three, when it starts act-as for `u-a`, then it
// succeeds; for `u-b` and `u-all`, then 404 and no session.
func TestAC11_StartAnswers404ForATargetOutsideTheActorCompanyScope(t *testing.T) {
	e := newEnv(t)
	companyWorld(e, map[string][]string{"budi": {"CA"}, "andi": {"CA"}, "sari": {"CB"}, "off": {"CA"}})

	// u-b: the list {B} is outside the actor scope {A}.
	wantError(t, e.startAs("budi", "sari"), 404, "NotFoundError", "")
	// u-all: a Role with the all-companies key is a target of an all-companies actor only, whatever its list.
	mustExec(t, e.pool, `UPDATE roles SET permissions = ARRAY['user:read','company:access:all']::text[] WHERE slug = 'keuangan-staff2'`)
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, 'CA') ON CONFLICT DO NOTHING`, aid("sari"))
	wantError(t, e.startAs("budi", "sari"), 404, "NotFoundError", "")
	if e.sessionKeyExists("budi") || len(e.activities()) != 0 {
		t.Fatal("a refused start left a session or an entry")
	}

	wantStatus(t, e.startAs("budi", "andi"), 201)
	if !e.sessionKeyExists("budi") {
		t.Fatal("the start for u-a left no session")
	}
}

// AC11 (BR2): an account with an empty list and an unknown account give the same 404 text.
func TestAC11_ATargetWithAnEmptyListAnswersLikeAMissingAccount(t *testing.T) {
	e := newEnv(t)
	companyWorld(e, map[string][]string{"budi": {"CA"}}) // andi and sari have no list

	out := e.startAs("budi", "andi")
	missing := e.callAs("budi", http.MethodPost, "/session", map[string]any{"target_account_id": "00000000-0000-4000-8000-0000000000ff"})

	wantError(t, out, 404, "NotFoundError", "")
	wantError(t, missing, 404, "NotFoundError", "")
	if messageOf(t, out) != messageOf(t, missing) {
		t.Fatalf("messages differ: %q and %q", messageOf(t, out), messageOf(t, missing))
	}
}

// AC11: the company refusal comes first. A target outside the company scope answers 404 even when rank also
// refuses; a target inside the scope with the same rank keeps the 403 of BR4.
func TestAC11_TheCompanyRefusalComesBeforeTheRankRefusal(t *testing.T) {
	e := newEnv(t)
	companyWorld(e, map[string][]string{"budi": {"CA"}})
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, 'CA')`, aid("rina"))

	wantError(t, e.startAs("budi", "rina"), 403, "ForbiddenError", "ACT_AS_NOT_ELIGIBLE") // same rank, inside the scope

	mustExec(t, e.pool, `DELETE FROM account_companies WHERE account_id = $1`, aid("rina"))
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, 'CB')`, aid("rina"))

	wantError(t, e.startAs("budi", "rina"), 404, "NotFoundError", "") // same rank, outside the scope
}

// AC12: Given `hr-ab` (Budi, {A, B}), when it starts act-as for `u-ab` (Sari, {A, B}), then it succeeds; the target
// of the session is the account whose list is {A, B}.
func TestAC12_StartSucceedsForATargetWhoseListIsInsideTheActorScope(t *testing.T) {
	e := newEnv(t)
	companyWorld(e, map[string][]string{"budi": {"CA", "CB"}, "andi": {"CA"}, "sari": {"CA", "CB"}})

	rec := e.startAs("budi", "sari")

	wantStatus(t, rec, 201)
	if target := get[map[string]any](t, objectOf(t, rec), "target"); target["id"] != aid("sari") {
		t.Fatalf("target = %v, want sari", target)
	}
	// hr-a ({A} only) cannot act as the same account: its list holds B.
	mustExec(t, e.pool, `DELETE FROM account_companies WHERE account_id = $1`, aid("budi"))
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, 'CA')`, aid("budi"))
	wantError(t, e.startAs("budi", "sari"), 404, "NotFoundError", "")
}

// BR5: the target list (the picker) follows the same rule as the start.
func TestTargetListFollowsTheCompanyScopeOfTheStart(t *testing.T) {
	e := newEnv(t)
	companyWorld(e, map[string][]string{"budi": {"CA"}, "andi": {"CA"}, "sari": {"CB"}})

	rec := e.callAs("budi", http.MethodGet, "/targets", nil)

	wantStatus(t, rec, 200)
	data := objectOf(t, rec)
	if got := emailsOf(t, data["items"]); !equalStrings(got, []string{aemail("andi")}) || data["total"] != float64(1) {
		t.Fatalf("data = %v, want andi only", data)
	}
}

// BR5, act-as BR10: a resume checks the company scope again. The actor list drops the company of the target:
// the session ends, one entry is written, and the answer is 404.
func TestResumeAfterTheActorLosesTheCompanyOfTheTargetEndsTheSession(t *testing.T) {
	e := newEnv(t)
	companyWorld(e, map[string][]string{"budi": {"CA"}, "andi": {"CA"}})
	wantStatus(t, e.startAs("budi", "andi"), 201)
	mustExec(t, e.pool, `DELETE FROM account_companies WHERE account_id = $1`, aid("budi"))
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, 'CB')`, aid("budi"))

	wantError(t, e.callAs("budi", http.MethodPost, "/session/resume", nil), 404, "NotFoundError", "")

	if e.sessionKeyExists("budi") {
		t.Fatal("the session is still stored")
	}
}

// BR4, BR5, BR13, AC25.
func TestGranteeListsItsEligibleTargetsOnly(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	rec := e.callAs("budi", http.MethodGet, "/targets", nil)

	wantStatus(t, rec, 200)
	data := objectOf(t, rec)
	if got := emailsOf(t, data["items"]); !equalStrings(got, []string{aemail("andi"), aemail("sari")}) || data["total"] != float64(2) {
		t.Fatalf("data = %v", data)
	}
	for _, item := range data["items"].([]any) {
		row := item.(map[string]any)
		if row["id"] == aid("sari") && (row["name"] != "Sari Test" || row["division_name"] != "keuangan" || row["role_name"] != "keuangan · staff2") {
			t.Fatalf("sari row = %v", row)
		}
	}
	query := get[map[string]any](t, data, "query")
	if query["page"] != float64(1) || query["take"] != float64(25) {
		t.Fatalf("query echo = %v", query)
	}
}

func TestTargetsPageAndSearchByNameAndEmail(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	first := objectOf(t, e.callAs("budi", http.MethodGet, "/targets?page=1&take=1", nil))
	second := objectOf(t, e.callAs("budi", http.MethodGet, "/targets?page=2&take=1", nil))
	byName := objectOf(t, e.callAs("budi", http.MethodGet, "/targets?search=Sari", nil))
	byEmail := objectOf(t, e.callAs("budi", http.MethodGet, "/targets?search="+aid("andi")[:12], nil))

	if len(first["items"].([]any)) != 1 || len(second["items"].([]any)) != 1 ||
		first["items"].([]any)[0].(map[string]any)["id"] == second["items"].([]any)[0].(map[string]any)["id"] || first["total"] != float64(2) {
		t.Fatalf("first = %v, second = %v", first, second)
	}
	if got := emailsOf(t, byName["items"]); !equalStrings(got, []string{aemail("sari")}) {
		t.Fatalf("by name = %v", got)
	}
	if got := emailsOf(t, byEmail["items"]); !equalStrings(got, []string{aemail("andi"), aemail("sari")}) {
		t.Fatalf("by email (a shared prefix) = %v", got)
	}
}

// A search for an account outside the scope finds nothing (AB10); % and _ are not wildcards.
func TestTargetSearchOutsideTheScopeFindsNothingAndWildcardsAreLiteral(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	for _, search := range []string{"Tono", "%25", "_"} {
		data := objectOf(t, e.callAs("budi", http.MethodGet, "/targets?search="+search, nil))
		if items := data["items"].([]any); len(items) != 0 {
			t.Fatalf("search %q found %v", search, items)
		}
	}
}

func TestSystemAccountListsEveryActiveNonSystemAccount(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	data := objectOf(t, e.callAs("dev", http.MethodGet, "/targets?take=50", nil))

	want := []string{aemail("andi"), aemail("budi"), aemail("rina"), aemail("sari"), aemail("tono")}
	sort.Strings(want)
	if got := emailsOf(t, data["items"]); !equalStrings(got, want) {
		t.Fatalf("emails = %v, want %v", got, want)
	}
}

// ADR 0026: take 500 is accepted, 501 is 422, and no take answers 25.
func TestTargetsTakeLimits(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	if got := objectOf(t, e.callAs("budi", http.MethodGet, "/targets?take=500", nil))["take"]; got != float64(500) {
		t.Fatalf("take = %v, want 500", got)
	}
	wantError(t, e.callAs("budi", http.MethodGet, "/targets?take=501", nil), 422, "ValidationError", "VALIDATION_ERROR")
	wantError(t, e.callAs("budi", http.MethodGet, "/targets?take=0", nil), 422, "ValidationError", "VALIDATION_ERROR")
	wantError(t, e.callAs("budi", http.MethodGet, "/targets?page=0", nil), 422, "ValidationError", "VALIDATION_ERROR")
	if got := objectOf(t, e.callAs("budi", http.MethodGet, "/targets", nil))["take"]; got != float64(25) {
		t.Fatalf("default take = %v, want 25", got)
	}
}

// countTracer counts the statements that a pool sends.
type countTracer struct{ n atomic.Int64 }

func (c *countTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}
func (c *countTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// D09: the number of statements does not grow with the page size.
func TestTargetListStatementCountDoesNotGrowWithThePageSize(t *testing.T) {
	cfg, err := pgxpool.ParseConfig(dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	tracer := &countTracer{}
	cfg.ConnConfig.Tracer = tracer
	counted, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(counted.Close)
	e := newEnv(t, counted)
	actAsFixture(e)
	token := e.tokenOf("dev")
	e.as(token, http.MethodGet, actAsPath+"/targets?take=1", nil) // warm the connection

	tracer.n.Store(0)
	wantStatus(t, e.as(token, http.MethodGet, actAsPath+"/targets?take=1", nil), 200)
	one := tracer.n.Load()
	tracer.n.Store(0)
	wantStatus(t, e.as(token, http.MethodGet, actAsPath+"/targets?take=50", nil), 200)

	if many := tracer.n.Load(); many != one {
		t.Fatalf("statements: take=1 sent %d, take=50 sent %d", one, many)
	}
}

// S2-F4: page × take past the list window is a 422 on the act-as target list too.
func TestActAsTargetsRefusesAPageBeyondTheListWindow(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)

	wantError(t, e.callAs("budi", http.MethodGet, "/targets?page=2147483647&take=500", nil), 422, "ValidationError", "VALIDATION_ERROR")
	wantError(t, e.callAs("budi", http.MethodGet, "/targets?page=21&take=500", nil), 422, "ValidationError", "VALIDATION_ERROR")
	wantStatus(t, e.callAs("budi", http.MethodGet, "/targets?page=20&take=500", nil), 200)
}
