package rbac_test

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Ported from apps/api/src/test/rbac/account.route.test.ts.

const accountBase = "/api/app/rbac/accounts"

// accountSetup is the actor of the assignment tests: an account whose Role holds system:account:assign
// and activity_log:read, plus the Roles that the tests assign.
type accountSetup struct {
	e                                          *env
	assign                                     string // token of the actor (claims: system:account:assign only)
	actorID, actorRoleID                       string
	start, plain, rich, system, hidden         fixture
	counter                                    int
	noPerm, roleManager, superToken, selfToken string
}

func newAccountSetup(t *testing.T) *accountSetup {
	t.Helper()
	e := newEnv(t)
	s := &accountSetup{e: e}
	// The default actor holds the all-companies key, so the tests written before the company scope keep their
	// all-accounts view (T14). A scoped actor comes from scopeWorld.
	actorRole := e.fixture("actor", fixtureOptions{perms: []string{rbac.SystemAccountAssign, rbac.ActivityLogRead, rbac.CompanyAccessAll}})
	s.actorRoleID = actorRole.RoleID
	s.actorID = e.account("actor@test.local", "ACTIVE", actorRole.RoleID, "Actor")
	s.start = e.fixture("start", fixtureOptions{})
	s.plain = e.fixture("plain", fixtureOptions{perms: []string{rbac.ActivityLogRead}})
	s.rich = e.fixture("rich", fixtureOptions{perms: []string{rbac.ActivityLogRead, rbac.MasterUserRead}})
	s.system = e.fixture("system", fixtureOptions{system: true})
	s.hidden = e.fixture("hidden", fixtureOptions{hidden: true})
	s.assign = e.token(s.actorID, []string{rbac.SystemAccountAssign, rbac.CompanyAccessAll}, false)
	s.selfToken = s.assign
	s.superToken = e.superToken
	s.noPerm = e.staff()
	s.roleManager = e.staff(rbac.SystemRoleManage)
	return s
}

func (s *accountSetup) target(roleID string) string {
	s.counter++
	return s.e.account("target-"+itoa(int64(s.counter))+"@test.local", "ACTIVE", roleID, "Target")
}

func (s *accountSetup) roleOf(accountID string) string {
	return queryString(s.e.t, s.e.pool, `SELECT role_id FROM accounts WHERE id = $1`, accountID)
}

func (s *accountSetup) patch(token, accountID string, body any) int {
	return s.e.do("PATCH", accountBase+"/"+accountID+"/role", token, body).Code
}

func TestAccountListAuth(t *testing.T) {
	s := newAccountSetup(t)
	wantError(t, s.e.do("GET", accountBase, "", nil), 401, "UnauthorizedError", "UNAUTHORIZED")
	// role:manage does not open the Account list.
	wantError(t, s.e.do("GET", accountBase, s.roleManager, nil), 403, "ForbiddenError", "FORBIDDEN")
	wantError(t, s.e.do("GET", accountBase, s.noPerm, nil), 403, "ForbiddenError", "FORBIDDEN")
}

func TestAccountListFiltersAndFields(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.plain.RoleID)
	rec := s.e.do("GET", accountBase+"?role_id="+s.plain.RoleID, s.assign, nil)
	wantStatus(t, rec, 200)
	var list contract.ResponseRbacAccountList
	strictData(t, rec, &list)
	if len(list.Items) != 1 || list.Items[0].Id != id || list.Items[0].Role.Id != s.plain.RoleID || list.Total != 1 {
		t.Fatalf("list = %+v", list)
	}
	if list.Query["role_id"] != s.plain.RoleID || list.Page != 1 || list.Take != 20 {
		t.Fatalf("meta = %+v", list)
	}
	// Only non-sensitive fields.
	raw := items(t, rec)[0]
	keys := keysOf(raw)
	if keys != "company_access,email,first_name,id,last_name,role" {
		t.Fatalf("account keys = %s", keys)
	}
	if got := keysOf(raw["role"].(map[string]any)); got != "id,is_system,name,slug" {
		t.Fatalf("role keys = %s", got)
	}
	if raw["last_name"] != nil || raw["first_name"] != "Target" {
		t.Fatalf("names = %v", raw)
	}
	if raw["role"].(map[string]any)["name"] != "plain Divisi · plain Posisi" {
		t.Fatalf("role name = %v", raw["role"])
	}
}

func keysOf(m map[string]any) string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += ","
		}
		out += k
	}
	return out
}

func TestAccountListSearchMatchesEmailAndName(t *testing.T) {
	s := newAccountSetup(t)
	rec := s.e.do("GET", accountBase+"?search=actor@test", s.assign, nil)
	got := items(t, rec)
	if len(got) != 1 || str(got[0], "id") != s.actorID {
		t.Fatalf("email search = %v", got)
	}
	rec = s.e.do("GET", accountBase+"?search=ACTOR", s.assign, nil)
	if got := items(t, rec); len(got) != 1 {
		t.Fatalf("name search = %v", got)
	}
	wantStatus(t, s.e.do("GET", accountBase+"?take=101", s.assign, nil), 422)
}

func TestAccountAssignValidationAndNotFound(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.start.RoleID)
	body := map[string]any{"role_id": s.plain.RoleID}
	if got := s.patch("", id, body); got != 401 {
		t.Fatalf("no token = %d", got)
	}
	wantError(t, s.e.do("PATCH", accountBase+"/"+id+"/role", s.noPerm, body), 403, "ForbiddenError", "FORBIDDEN")
	if got := s.patch(s.assign, "not-a-guid", body); got != 422 {
		t.Fatalf("bad id = %d", got)
	}
	if got := s.patch(s.assign, id, map[string]any{"role_id": "not-a-guid"}); got != 422 {
		t.Fatalf("bad role_id = %d", got)
	}
	if got := s.patch(s.assign, id, map[string]any{}); got != 422 {
		t.Fatalf("no role_id = %d", got)
	}
	wantError(t, s.e.do("PATCH", accountBase+"/"+id+"/role", s.assign, map[string]any{"role_id": missingID}), 404, "NotFoundError", "NOT_FOUND")
	rec := s.e.do("PATCH", accountBase+"/"+missingID+"/role", s.assign, body)
	wantMessageContains(t, wantError(t, rec, 404, "NotFoundError", "NOT_FOUND"), "Akun tidak ditemukan")
}

// SP-AC12, SP-BR12, SP-AB15: a Role assignment keeps the session. The refresh row stays live and the session row keeps
// `ended_at` null, so the person stays signed in. Only the access tokens end (the stamp): the next request answers 401,
// the BFF refreshes once, and the new token carries the new Role.
func TestAccountAssignAssignsRoleAndKeepsTheSession(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.start.RoleID)
	dbtest.SeedRefreshToken(t, s.e.pool, "rt-target", id, "fam-target", time.Hour, false)
	mustExec(t, s.e.pool, `INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label)
		VALUES ('s-target', $1, 'fam-target', now(), now(), now() + interval '90 days', 'Perangkat uji')`, id)

	rec := s.e.do("PATCH", accountBase+"/"+id+"/role", s.assign, map[string]any{"role_id": s.plain.RoleID})
	wantStatus(t, rec, 200)
	var out contract.ResponseRbacAccount
	strictData(t, rec, &out)
	if out.Role.Id != s.plain.RoleID || out.Id != id || out.Email != "target-1@test.local" {
		t.Fatalf("account = %+v", out)
	}
	if got := s.roleOf(id); got != s.plain.RoleID {
		t.Fatalf("role = %s", got)
	}
	if got := queryInt(t, s.e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = $1 AND revoked_at IS NULL`, id); got != 1 {
		t.Fatalf("%d refresh tokens are live, want 1: a Role assignment keeps the session", got)
	}
	if got := queryInt(t, s.e.pool, `SELECT count(*)::int FROM auth_sessions WHERE family_id = 'fam-target' AND ended_at IS NULL AND end_reason IS NULL`); got != 1 {
		t.Fatal("the session row ended on a Role assignment")
	}
	// BR3: the revocation time is stamped in the same transaction.
	if got := queryInt(t, s.e.pool, `SELECT count(*)::int FROM accounts WHERE id = $1 AND sessions_revoked_at IS NOT NULL`, id); got != 1 {
		t.Fatal("sessions_revoked_at is not set")
	}
	if got := s.e.lastActivity(); got.Activity != "UPDATE" || got.Email != "actor@test.local" ||
		got.Description != `Akun target-1@test.local ditetapkan ke jabatan "plain Divisi · plain Posisi"` {
		t.Fatalf("activity = %+v", got)
	}
}

func TestAccountAssignHiddenDivision(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.start.RoleID)
	rec := s.e.do("PATCH", accountBase+"/"+id+"/role", s.assign, map[string]any{"role_id": s.hidden.RoleID})
	wantError(t, rec, 409, "ConflictError", "ROLE_DIVISION_HIDDEN")
}

func TestAccountAssignProtection(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.start.RoleID)
	// A system Role goes only to a system actor.
	if got := s.patch(s.assign, id, map[string]any{"role_id": s.system.RoleID}); got != 403 {
		t.Fatalf("system Role = %d", got)
	}
	if got := s.roleOf(id); got != s.start.RoleID {
		t.Fatal("the Role changed")
	}
	// A protected target stays protected.
	protected := s.target(s.system.RoleID)
	if got := s.patch(s.assign, protected, map[string]any{"role_id": s.plain.RoleID}); got != 403 {
		t.Fatalf("protected target = %d", got)
	}
	// Rule 1: no change to the own account.
	if got := s.patch(s.selfToken, s.actorID, map[string]any{"role_id": s.plain.RoleID}); got != 403 {
		t.Fatalf("own account = %d", got)
	}
	// A system actor may assign a system Role.
	if got := s.patch(s.superToken, id, map[string]any{"role_id": s.system.RoleID}); got != 200 {
		t.Fatalf("system actor = %d", got)
	}
}

func TestAccountAssignDelegation(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.start.RoleID)
	rec := s.e.do("PATCH", accountBase+"/"+id+"/role", s.assign, map[string]any{"role_id": s.rich.RoleID})
	wantMessageContains(t, wantError(t, rec, 403, "ForbiddenError", "FORBIDDEN"), "master:user:read")
	if got := s.patch(s.superToken, id, map[string]any{"role_id": s.rich.RoleID}); got != 200 {
		t.Fatalf("system actor = %d", got)
	}
}

func TestAccountAssignStaleToken(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.start.RoleID)
	// The key goes from the actor's Role in the database; the token claim stays.
	mustExec(t, s.e.pool, `UPDATE roles SET permissions = ARRAY['system:account:assign'] WHERE id = $1`, s.actorRoleID)
	if got := s.patch(s.assign, id, map[string]any{"role_id": s.plain.RoleID}); got != 403 {
		t.Fatalf("stale token = %d, want 403", got)
	}
}

func TestAccountAssignInactiveActorIsForbidden(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.start.RoleID)
	// Authenticate and requireActive read the status first: a suspended actor never reaches the service.
	mustExec(t, s.e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1`, s.actorID)
	if got := s.patch(s.assign, id, map[string]any{"role_id": s.plain.RoleID}); got != 403 {
		t.Fatalf("suspended actor = %d, want 403", got)
	}
}

// Row lock: a system Role committed on the target while the request waits gives 403.
func TestAccountAssignWaitsOnTargetRow(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.plain.RoleID)
	release := s.e.holdTx(func(exec func(string, ...any)) {
		exec(`UPDATE accounts SET role_id = $2 WHERE id = $1`, id, s.system.RoleID)
	})
	pending := s.e.sendAsync("PATCH", accountBase+"/"+id+"/role", s.assign, map[string]any{"role_id": s.plain.RoleID})
	wantPending(t, pending)
	release()
	wantStatus(t, await(t, pending), 403)
	if got := s.roleOf(id); got != s.system.RoleID {
		t.Fatalf("role = %s, want the system Role", got)
	}
}

// RBAC_GRANT: an assign that waits behind a permission change sees the new key and gets 403.
func TestAccountAssignWaitsOnRbacGrant(t *testing.T) {
	s := newAccountSetup(t)
	grant := s.e.fixture("grant", fixtureOptions{perms: []string{rbac.ActivityLogRead}})
	id := s.target(s.start.RoleID)
	release := s.e.holdTx(func(exec func(string, ...any)) {
		exec(`SELECT pg_advisory_xact_lock($1::bigint)`, lockRbacGrant)
		exec(`UPDATE roles SET permissions = ARRAY['activity_log:read', 'master:user:read'] WHERE id = $1`, grant.RoleID)
	})
	pending := s.e.sendAsync("PATCH", accountBase+"/"+id+"/role", s.assign, map[string]any{"role_id": grant.RoleID})
	wantPending(t, pending)
	release()
	wantStatus(t, await(t, pending), 403)
	if got := s.roleOf(id); got != s.start.RoleID {
		t.Fatal("the Role changed")
	}
}

// hide ‖ assign: an assign that waits behind a Division hide gets 409 ROLE_DIVISION_HIDDEN.
func TestAccountAssignWaitsBehindDivisionHide(t *testing.T) {
	s := newAccountSetup(t)
	hide := s.e.fixture("hide-race", fixtureOptions{})
	id := s.target(s.start.RoleID)
	release := s.e.holdTx(func(exec func(string, ...any)) {
		exec(`SELECT pg_advisory_xact_lock($1::bigint)`, lockDivisionTree)
		exec(`SELECT pg_advisory_xact_lock($1::bigint)`, lockRbacGrant)
		exec(`UPDATE divisions SET deleted_at = now() AT TIME ZONE 'UTC' WHERE id = $1`, hide.DivisionID)
	})
	pending := s.e.sendAsync("PATCH", accountBase+"/"+id+"/role", s.assign, map[string]any{"role_id": hide.RoleID})
	wantPending(t, pending)
	release()
	wantError(t, await(t, pending), 409, "ConflictError", "ROLE_DIVISION_HIDDEN")
	if got := queryInt(t, s.e.pool, `SELECT count(*)::int FROM accounts a JOIN roles r ON r.id = a.role_id WHERE r.division_id = $1`, hide.DivisionID); got != 0 {
		t.Fatalf("%d accounts joined the hidden Division", got)
	}
}

// Two parallel assigns of one account: both answer 200, the last commit wins, and no row is half-written.
func TestAccountParallelAssignsStayConsistent(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.start.RoleID)
	other := s.e.fixture("other", fixtureOptions{perms: []string{rbac.ActivityLogRead}})
	a := s.e.sendAsync("PATCH", accountBase+"/"+id+"/role", s.assign, map[string]any{"role_id": s.plain.RoleID})
	b := s.e.sendAsync("PATCH", accountBase+"/"+id+"/role", s.assign, map[string]any{"role_id": other.RoleID})
	wantStatus(t, await(t, a), 200)
	wantStatus(t, await(t, b), 200)
	if got := s.roleOf(id); got != s.plain.RoleID && got != other.RoleID {
		t.Fatalf("role = %s", got)
	}
}

func TestAccountOldPositionPathIsGone(t *testing.T) {
	s := newAccountSetup(t)
	id := s.target(s.start.RoleID)
	rec := s.e.do("PATCH", accountBase+"/"+id+"/position", s.assign, map[string]any{"position_id": s.plain.RoleID})
	wantError(t, rec, 404, "Not Found", "NOT_FOUND")
}

// S2-F1: in an act-as session the token subject is the target. The real actor must not change its own
// Role through the keys of the target. accReal (rank 1, with a grant) acts as the assigner `actorID`.
func TestAssignRoleRefusesTheRealActorOfAnActAsSession(t *testing.T) {
	s := newAccountSetup(t)
	top := s.e.position("Top", "top", ptr(1), false)
	// The real actor holds the all-companies scope, so the company predicate of act-as keeps the session (T11).
	realRole := s.e.role(s.start.DivisionID, top, "real-top", []string{rbac.CompanyAccessAll})
	realID := s.e.account("real@test.local", "ACTIVE", realRole, "Real")
	dbtest.SeedActAsGrant(t, s.e.pool, realID, s.actorRoleDivision())
	session, _, err := rbac.NewActAsStore(dbtest.Redis(t, redisSlot)).Start(context.Background(), realID, s.actorID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.e.tokens.EncryptAccess(auth.AccessClaims{
		Sub: s.actorID, Role: "r", Email: "actor@test.local",
		Act: &auth.ActClaim{Sub: realID, Email: "real@test.local", SID: session.SID},
	}, auth.IssueOptions{ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}

	rec := s.e.do("PATCH", accountBase+"/"+realID+"/role", tok, map[string]any{"role_id": s.plain.RoleID})

	wantMessageContains(t, wantError(t, rec, 403, "ForbiddenError", "FORBIDDEN"), "Tidak dapat mengubah jabatan akun sendiri")
	if got := s.roleOf(realID); got != realRole {
		t.Fatalf("the real actor Role = %q, nothing may change", got)
	}
	// The same token still assigns another account.
	other := s.target(s.start.RoleID)
	if code := s.patch(tok, other, map[string]any{"role_id": s.plain.RoleID}); code != 200 {
		t.Fatalf("another account = %d", code)
	}
}

func (s *accountSetup) actorRoleDivision() string {
	return queryString(s.e.t, s.e.pool, `SELECT division_id FROM roles WHERE id = $1`, s.actorRoleID)
}

func ptr[T any](v T) *T { return &v }

// S2-F2 (user decision 2026-12-21): a non-system actor changes the Role of an account only when the
// actor holds every key of the current Role of that account. This differs from the TypeScript API on purpose.
func TestAssignRoleRefusesATargetWhoseCurrentKeysTheActorLacks(t *testing.T) {
	s := newAccountSetup(t)
	richTarget := s.target(s.rich.RoleID) // activity_log:read + master:user:read; the actor lacks the second

	rec := s.e.do("PATCH", accountBase+"/"+richTarget+"/role", s.assign, map[string]any{"role_id": s.plain.RoleID})

	wantMessageContains(t, wantError(t, rec, 403, "ForbiddenError", "FORBIDDEN"), rbac.MasterUserRead)
	if got := s.roleOf(richTarget); got != s.rich.RoleID {
		t.Fatalf("target Role = %q, nothing may change", got)
	}
	// A system actor is free, and a target inside the actor keys stays assignable.
	if code := s.patch(s.superToken, richTarget, map[string]any{"role_id": s.plain.RoleID}); code != 200 {
		t.Fatalf("system actor = %d", code)
	}
	if code := s.patch(s.assign, richTarget, map[string]any{"role_id": s.plain.RoleID}); code != 200 {
		t.Fatalf("target inside the actor keys = %d", code)
	}
}
