package user_test

import (
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The world of the route tests. Every id is a GUID (gid), so the path and body validators accept it.
var (
	divFin, divOther, divRich, divHidden = gid(1), gid(2), gid(3), gid(4)
	divProt, divDev, divSys, divActor    = gid(5), gid(6), gid(7), gid(8)
	posReg, posSys                       = gid(11), gid(12)

	roleRegular, roleOther, roleRich, roleHidden = gid(21), gid(22), gid(23), gid(24)
	roleProtected, roleDeveloper, roleSuper      = gid(25), gid(26), gid(27)
	roleActor                                    = gid(28)

	accSuper, accStaff, accActor = gid(31), gid(32), gid(33)
)

// Display names of the Roles: "<Division name> · <Position name>" (spec §3 rule 3).
const (
	nameRegular = "Finance · Reguler"
)

type roleSeed struct {
	id, slug, division, position string
	perms                        []string
}

// seedWorld resets the access data and inserts the Roles and accounts that most tests need:
//
//	accSuper  system Position (the superadmin of the TS tests)
//	accStaff  plain Role, no key
//	accActor  non-system actor: keys user:read, user:create, user:update, activity_log:read
func (e *env) seedWorld() {
	e.t.Helper()
	dbtest.ResetAccessData(e.t, e.pool)
	dbtest.SeedNameTidyRules(e.t, e.pool) // the reset removed the catalog seed; a create and a profile update read it
	e.exec(`TRUNCATE logging_activities`)
	rank := 10
	dbtest.SeedPosition(e.t, e.pool, posReg, &rank, false)
	e.exec(`UPDATE positions SET name = 'Reguler' WHERE id = $1`, posReg)
	dbtest.SeedPosition(e.t, e.pool, posSys, nil, true)
	for id, name := range map[string]string{
		divFin: "Finance", divOther: "Other", divRich: "Rich", divHidden: "Hidden", divProt: "Prot",
		divDev: "Dev", divSys: "Sys", divActor: "Actor",
	} {
		e.exec(`INSERT INTO divisions (id, name, slug, updated_at) VALUES ($1::text, $2::text, $1::text, now())`, id, name)
	}
	e.exec(`UPDATE divisions SET deleted_at = now() WHERE id = $1`, divHidden)

	roles := []roleSeed{
		{roleRegular, roleRegular, divFin, posReg, []string{rbac.ActivityLogRead}},
		{roleOther, roleOther, divOther, posReg, []string{rbac.ActivityLogRead}},
		{roleRich, roleRich, divRich, posReg, []string{rbac.ActivityLogRead, rbac.MasterUserRead}},
		{roleHidden, roleHidden, divHidden, posReg, nil},
		{roleProtected, roleProtected, divProt, posSys, nil},
		{roleDeveloper, "developer", divDev, posReg, nil},
		{roleSuper, roleSuper, divSys, posSys, nil},
		{roleActor, roleActor, divActor, posReg, []string{rbac.UserRead, rbac.UserCreate, rbac.UserUpdate, rbac.ActivityLogRead}},
	}
	for _, r := range roles {
		perms := r.perms
		if perms == nil {
			perms = []string{}
		}
		e.exec(`INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at) VALUES ($1, $2, $3, $4, $5::text[], now())`,
			r.id, r.slug, r.division, r.position, perms)
	}
	dbtest.SeedAccount(e.t, e.pool, accSuper, "ACTIVE", roleSuper)
	dbtest.SeedAccount(e.t, e.pool, accStaff, "ACTIVE", roleRegular)
	dbtest.SeedAccount(e.t, e.pool, accActor, "ACTIVE", roleActor)
	e.profile(accSuper, "Super", "Admin")
	e.profile(accStaff, "Staff", "Member")
	e.profile(accActor, "Actor", "Person")
}

// profile inserts the users row of an account.
func (e *env) profile(accountID, first, last string) {
	e.t.Helper()
	e.exec(`INSERT INTO users (id, account_id, first_name, last_name, updated_at) VALUES (gen_random_uuid()::text, $1, $2, $3, now())`,
		accountID, first, last)
}

// account inserts an account with a profile, in the given status and Role.
func (e *env) account(n int, status, roleID, first string) string {
	e.t.Helper()
	id := gid(100 + n)
	dbtest.SeedAccount(e.t, e.pool, id, status, roleID)
	e.profile(id, first, "User")
	return id
}

func (e *env) refreshToken(accountID, family string) {
	e.t.Helper()
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+accountID, accountID, family, 24*time.Hour, false)
}

// deviceSession makes one live device session: a live refresh row and its auth_sessions row (the family is the key).
func (e *env) deviceSession(accountID, family string) {
	e.t.Helper()
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+family, accountID, family, 24*time.Hour, false)
	e.exec(`INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label)
		VALUES ('s-' || $2::text, $1, $2, now(), now(), now() + interval '90 days', 'Perangkat uji')`, accountID, family)
}

func (e *env) liveTokens(accountID string) int {
	e.t.Helper()
	return queryOne[int](e, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = $1 AND revoked_at IS NULL`, accountID)
}

func (e *env) superToken() string {
	return e.token(accSuper, true, rbac.UserRead, rbac.UserCreate, rbac.UserUpdate, rbac.UserDelete)
}
func (e *env) noPermToken() string { return e.token(accStaff, false) }
func (e *env) actorToken() string {
	return e.token(accActor, false, rbac.UserRead, rbac.UserCreate, rbac.UserUpdate)
}

func (e *env) activityRows() []string {
	e.t.Helper()
	ctx, cancel := contextTimeout()
	defer cancel()
	rows, err := e.pool.Query(ctx, `SELECT email || '|' || activity || '|' || description FROM logging_activities ORDER BY id`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}
