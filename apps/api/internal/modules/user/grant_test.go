package user_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The act-as grant (BR1, BR2, BR14; AC1 to AC4; D13). Port of act-as-grant.route.test.ts and act-as-grant.service.test.ts.

var (
	grantD1, grantD2, grantD3, grantHidden = gid(301), gid(302), gid(303), gid(304)
	grantBudi, grantSys                    = gid(311), gid(312)
	roleGrantStaff, roleGrantSys           = gid(321), gid(322)
)

func (e *env) seedGrantWorld() {
	e.t.Helper()
	e.seedWorld()
	for id, name := range map[string]string{grantD1: "gd1", grantD2: "gd2", grantD3: "gd3", grantHidden: "ghidden"} {
		e.exec(`INSERT INTO divisions (id, name, slug, updated_at) VALUES ($1::text, $2::text, $1::text, now())`, id, name)
	}
	e.exec(`UPDATE divisions SET deleted_at = now() WHERE id = $1`, grantHidden)
	dbtest.SeedRole(e.t, e.pool, roleGrantStaff, grantD1, posReg, nil)
	dbtest.SeedRole(e.t, e.pool, roleGrantSys, grantD1, posSys, nil)
	dbtest.SeedAccount(e.t, e.pool, grantBudi, "ACTIVE", roleGrantStaff)
	dbtest.SeedAccount(e.t, e.pool, grantSys, "ACTIVE", roleGrantSys)
	e.profile(grantBudi, "Budi", "Grantee")
	e.profile(grantSys, "Sys", "Grantee")
}

func grantPath(id string) string { return base + "/" + id + "/act-as-grant" }

func (e *env) grantRows() []string {
	e.t.Helper()
	ctx, cancel := contextTimeout()
	defer cancel()
	rows, err := e.pool.Query(ctx, `SELECT division_id FROM act_as_grant_divisions WHERE account_id = $1 ORDER BY division_id`, grantBudi)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

func (e *env) seedGrant(divisionID string) {
	e.t.Helper()
	e.exec(`INSERT INTO act_as_grant_divisions (account_id, division_id, granted_by) VALUES ($1, $2, 'x')`, grantBudi, divisionID)
}

func TestGrantRequiresASystemAccount(t *testing.T) {
	e := newEnv(t)
	e.seedGrantWorld()
	put := map[string]any{"division_ids": []string{grantD1}}
	update := e.token(accStaff, false, rbac.UserRead, rbac.UserUpdate, "system:role:manage")
	read := e.token(accStaff, false, rbac.UserRead)

	t.Run("401 without a token", func(t *testing.T) {
		wantStatus(t, e.do(http.MethodGet, grantPath(grantBudi), "", nil), 401)
		wantStatus(t, e.do(http.MethodPut, grantPath(grantBudi), "", put), 401)
		wantStatus(t, e.do(http.MethodDelete, grantPath(grantBudi), "", nil), 401)
	})
	t.Run("403 without a key", func(t *testing.T) {
		wantError(t, e.do(http.MethodGet, grantPath(grantBudi), e.noPermToken(), nil), 403, "ForbiddenError", "FORBIDDEN", "")
		wantError(t, e.do(http.MethodPut, grantPath(grantBudi), e.noPermToken(), put), 403, "ForbiddenError", "FORBIDDEN", "")
		wantError(t, e.do(http.MethodDelete, grantPath(grantBudi), e.noPermToken(), nil), 403, "ForbiddenError", "FORBIDDEN", "")
	})
	t.Run("user:update and system:role:manage do not make a grant (AB2)", func(t *testing.T) {
		wantError(t, e.do(http.MethodPut, grantPath(grantBudi), update, put), 403, "ForbiddenError", "FORBIDDEN", "")
		if len(e.grantRows()) != 0 {
			t.Fatal("a non-system caller wrote a grant")
		}
	})
	t.Run("user:read does not read a grant, user:update does not revoke it", func(t *testing.T) {
		e.seedGrant(grantD1)
		wantStatus(t, e.do(http.MethodGet, grantPath(grantBudi), read, nil), 403)
		wantStatus(t, e.do(http.MethodDelete, grantPath(grantBudi), update, nil), 403)
		if len(e.grantRows()) != 1 {
			t.Fatal("the grant changed")
		}
	})
}

// F3, S05: a demoted system account keeps its token but loses the right. The service reads the Position in the database.
func TestGrantCallerIsReReadInTheDatabase(t *testing.T) {
	e := newEnv(t)
	e.seedGrantWorld()
	devToken := e.token(accSuper, true)
	e.seedGrant(grantD1)
	e.exec(`UPDATE accounts SET role_id = $1 WHERE id = $2`, roleOther, accSuper) // a plain Role

	t.Run("GET, PUT, DELETE answer 403 FORBIDDEN and change nothing", func(t *testing.T) {
		wantError(t, e.do(http.MethodGet, grantPath(grantBudi), devToken, nil), 403, "ForbiddenError", "FORBIDDEN", "")
		wantError(t, e.do(http.MethodPut, grantPath(grantBudi), devToken, map[string]any{"division_ids": []string{grantD2}}), 403, "ForbiddenError", "FORBIDDEN", "")
		wantError(t, e.do(http.MethodDelete, grantPath(grantBudi), devToken, nil), 403, "ForbiddenError", "FORBIDDEN", "")
		if got := e.grantRows(); !slices.Equal(got, []string{grantD1}) {
			t.Fatalf("grant rows = %v", got)
		}
	})
}

func TestGrantSetReadRevoke(t *testing.T) {
	e := newEnv(t)
	e.seedGrantWorld()
	dev := e.token(accSuper, true)
	ids := func(d map[string]any) []string {
		var out []string
		for _, v := range d["division_ids"].([]any) {
			out = append(out, v.(string))
		}
		slices.Sort(out)
		return out
	}

	t.Run("one grant covers several Divisions, saved by the system account (AC1, AC3)", func(t *testing.T) {
		d := data(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD1, grantD2}}), 200)
		if !slices.Equal(ids(d), []string{grantD1, grantD2}) || d["account_id"] != grantBudi || d["granted_by"] != email(accSuper) {
			t.Fatalf("grant = %v", d)
		}
		for _, key := range []string{"divisions", "created_at"} {
			if _, ok := d[key]; !ok {
				t.Fatalf("grant has no %q", key)
			}
		}
		if len(e.grantRows()) != 2 {
			t.Fatalf("rows = %v", e.grantRows())
		}
		read := data(t, e.do(http.MethodGet, grantPath(grantBudi), dev, nil), 200)
		if len(read["division_ids"].([]any)) != 2 {
			t.Fatalf("read = %v", read)
		}
		wantStatus(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD2}}), 200)
		if len(e.grantRows()) != 1 {
			t.Fatalf("a second save must replace the set: %v", e.grantRows())
		}
		d = data(t, e.do(http.MethodDelete, grantPath(grantBudi), dev, nil), 200)
		if d["message"] != "Act-as grant dicabut" || len(e.grantRows()) != 0 {
			t.Fatalf("revoke = %v, rows %v", d, e.grantRows())
		}
	})
	t.Run("404: unknown account, and no grant on GET or DELETE, also on a repeat", func(t *testing.T) {
		wantError(t, e.do(http.MethodPut, grantPath(missing), dev, map[string]any{"division_ids": []string{grantD1}}), 404, "NotFoundError", "NOT_FOUND", "User tidak ditemukan")
		wantError(t, e.do(http.MethodGet, grantPath(grantBudi), dev, nil), 404, "NotFoundError", "NOT_FOUND", "Act-as grant tidak ditemukan")
		wantError(t, e.do(http.MethodGet, grantPath(missing), dev, nil), 404, "NotFoundError", "NOT_FOUND", "User tidak ditemukan")
		wantError(t, e.do(http.MethodDelete, grantPath(grantBudi), dev, nil), 404, "NotFoundError", "NOT_FOUND", "Act-as grant tidak ditemukan")
		wantStatus(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD1}}), 200)
		wantStatus(t, e.do(http.MethodDelete, grantPath(grantBudi), dev, nil), 200)
		wantStatus(t, e.do(http.MethodDelete, grantPath(grantBudi), dev, nil), 404)
	})
	t.Run("409 for a system grantee (AC4)", func(t *testing.T) {
		wantError(t, e.do(http.MethodPut, grantPath(grantSys), dev, map[string]any{"division_ids": []string{grantD1}}), 409, "ConflictError", "ACT_AS_GRANTEE_SYSTEM", "")
		if n := queryOne[int](e, `SELECT count(*)::int FROM act_as_grant_divisions WHERE account_id = $1`, grantSys); n != 0 {
			t.Fatalf("grant rows of a system grantee = %d", n)
		}
	})
	t.Run("409 DIVISION_HIDDEN for a hidden Division; an existing hidden Division stays (A4)", func(t *testing.T) {
		wantStatus(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD1}}), 200)
		wantError(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD1, grantHidden}}), 409, "ConflictError", "DIVISION_HIDDEN", "")
		if got := e.grantRows(); !slices.Equal(got, []string{grantD1}) {
			t.Fatalf("rows = %v", got)
		}
		e.exec(`DELETE FROM act_as_grant_divisions WHERE account_id = $1`, grantBudi)
		e.seedGrant(grantHidden)
		d := data(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantHidden, grantD2}}), 200)
		if !slices.Equal(ids(d), []string{grantD2, grantHidden}) {
			t.Fatalf("grant = %v", d)
		}
		e.exec(`DELETE FROM act_as_grant_divisions WHERE account_id = $1`, grantBudi)
	})
	t.Run("422 for empty, duplicate, unknown, too many ids, and a malformed account id", func(t *testing.T) {
		put := func(ids []string) int {
			return e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": ids}).Code
		}
		if put(nil) != 422 || put([]string{}) != 422 || put([]string{grantD1, grantD1}) != 422 {
			t.Fatal("empty and duplicate sets must be 422")
		}
		rec := e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD1, missing}})
		wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "")
		many := make([]string, 101)
		for i := range many {
			many[i] = fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
		}
		if put(many) != 422 {
			t.Fatal("101 ids must be 422")
		}
		wantStatus(t, e.do(http.MethodPut, grantPath("not-a-uuid"), dev, map[string]any{"division_ids": []string{grantD1}}), 422)
		if len(e.grantRows()) != 0 {
			t.Fatalf("a refused save wrote %v", e.grantRows())
		}
	})
	t.Run("the activity log holds the Division set before and after, and the revoked set (S14)", func(t *testing.T) {
		e.exec(`TRUNCATE logging_activities`)
		wantStatus(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD1}}), 200)
		wantStatus(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD2}}), 200)
		wantStatus(t, e.do(http.MethodDelete, grantPath(grantBudi), dev, nil), 200)
		text := strings.Join(e.activityRows(), "\n")
		for _, want := range []string{
			"|UPDATE|Act-as grant diatur: " + email(grantBudi) + " sebelum: -",
			"Act-as grant diatur: " + email(grantBudi) + " sesudah: gd1",
			"Act-as grant diatur: " + email(grantBudi) + " sebelum: gd1",
			"Act-as grant diatur: " + email(grantBudi) + " sesudah: gd2",
			"Act-as grant dicabut: " + email(grantBudi) + " sebelum: gd2",
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("activity log lacks %q:\n%s", want, text)
			}
		}
		for _, row := range e.activityRows() {
			if !strings.HasPrefix(row, email(accSuper)+"|UPDATE|") {
				t.Fatalf("row %q: wrong identity or activity", row)
			}
		}
	})
}

// D13: two parallel saves end with one complete set.
func TestGrantParallelSavesEndWithOneSet(t *testing.T) {
	e := newEnv(t)
	e.seedGrantWorld()
	dev := e.token(accSuper, true)
	first, second := []string{grantD1, grantD2}, []string{grantD2, grantD3}
	done := make(chan int, 2)
	for _, set := range [][]string{first, second} {
		go func() {
			done <- e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": set}).Code
		}()
	}
	if a, b := <-done, <-done; a != 200 || b != 200 {
		t.Fatalf("statuses = %d, %d", a, b)
	}
	final := e.grantRows()
	slices.Sort(first)
	slices.Sort(second)
	if !slices.Equal(final, first) && !slices.Equal(final, second) {
		t.Fatalf("final set %v is neither %v nor %v", final, first, second)
	}
}

// D13: a save waits for a held lock on the grantee account row.
func TestGrantSaveWaitsForTheRowLock(t *testing.T) {
	e := newEnv(t)
	e.seedGrantWorld()
	dev := e.token(accSuper, true)
	ctx, cancel := contextTimeout()
	defer cancel()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM accounts WHERE id = $1 FOR UPDATE`, grantBudi); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		done <- e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD1}}).Code
	}()
	select {
	case code := <-done:
		_ = tx.Rollback(ctx)
		t.Fatalf("the save answered %d while the row lock was held", code)
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if code := <-done; code != 200 {
		t.Fatalf("status = %d after the lock was released", code)
	}
}

// F3: a suspended system caller gets 403 (requireActive answers first), and an unknown caller gets 401.
func TestGrantSuspendedCallerIsRefused(t *testing.T) {
	e := newEnv(t)
	e.seedGrantWorld()
	dev := e.token(accSuper, true)
	e.seedGrant(grantD1)
	e.exec(`UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1`, accSuper)

	wantStatus(t, e.do(http.MethodPut, grantPath(grantBudi), dev, map[string]any{"division_ids": []string{grantD2}}), 403)
	wantStatus(t, e.do(http.MethodDelete, grantPath(grantBudi), dev, nil), 403)
	if got := e.grantRows(); !slices.Equal(got, []string{grantD1}) {
		t.Fatalf("rows = %v", got)
	}
}
