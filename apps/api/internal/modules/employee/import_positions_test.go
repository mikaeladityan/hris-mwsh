package employee_test

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbacadmin"
)

// The tests of the creation of positions and Jabatan in the publish (plan T40; README BR50, AC96 to AC98, AC122, AB29).

func (e *env) seedCreatingUploader() {
	e.t.Helper()
	e.seedUploader(rbac.EmployeeImport, rbac.SystemPositionManage, rbac.SystemRoleManage)
}

func (e *env) maxRank() int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT COALESCE(max(rank), 0)::int FROM positions WHERE NOT is_system`)
}

func (e *env) countPositions(name string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM positions WHERE lower(name) = lower($1)`, name)
}

// AC96 worker part and AC122: the new position has the last rank and is not cross-division; the Jabatan has no key;
// the account holds it; one activity line for each created object names the batch.
func TestAC96_TheWorkerCreatesThePositionAtTheLastRankAndTheJabatanWithNoKey(t *testing.T) {
	e := newEnv(t)
	e.seedCreatingUploader()
	rank := e.maxRank()
	b := e.approvedBatch(fixtureRow{newPosition: "Admin Gudang", number: "NEWPOS-1"})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if got := queryString(t, e.pool, `SELECT rank::text || '/' || is_cross_division::text FROM positions WHERE name = 'Admin Gudang'`); got != strconv.Itoa(rank+1)+"/false" {
		t.Fatalf("position rank and flag = %s, want %d/false", got, rank+1)
	}
	roleKeys := queryInt(t, e.pool, `SELECT COALESCE(cardinality(r.permissions), 0)::int FROM roles r JOIN positions p ON p.id = r.position_id WHERE p.name = 'Admin Gudang'`)
	if roleKeys != 0 {
		t.Fatalf("the new Jabatan holds %d keys, want 0", roleKeys)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts a JOIN employees x ON x.account_id = a.id JOIN roles r ON r.id = a.role_id
		JOIN positions p ON p.id = r.position_id WHERE x.employee_number = 'NEWPOS-1' AND p.name = 'Admin Gudang'`); n != 1 {
		t.Fatal("the account of the employee does not hold the new Jabatan")
	}
	lines := e.activityLinesWith(b.id)
	var position, jabatan, publish int
	for _, l := range lines {
		switch {
		case strings.Contains(l, "Posisi baru"):
			position++
			// BR41: the line names the object by its id; the position text is a cell value of the file.
			if strings.Contains(l, "Admin Gudang") {
				t.Fatalf("position line %q holds the cell value", l)
			}
		case strings.Contains(l, "Jabatan baru"):
			jabatan++
		case strings.Contains(l, "diterbitkan"):
			publish++
			if !strings.Contains(l, "1 posisi") || !strings.Contains(l, "1 jabatan") {
				t.Fatalf("publish line %q lacks the counts of the created objects", l)
			}
		}
	}
	if position != 1 || jabatan != 1 || publish != 1 {
		t.Fatalf("activity lines: %d position, %d jabatan, %d publish; want 1 each (%v)", position, jabatan, publish, lines)
	}
}

// activityLinesWith returns every activity line that holds the batch id.
func (e *env) activityLinesWith(batchID string) []string {
	e.t.Helper()
	return queryStrings(e.t, e, `SELECT description FROM logging_activities WHERE description LIKE '%`+batchID+`%' ORDER BY id`)
}

// A row that needs only a Jabatan (the position exists, the pair has none) gets the Jabatan and no new position.
func TestAC96_ARowThatNeedsOnlyAJabatanGetsItAndNoNewPosition(t *testing.T) {
	e := newEnv(t)
	e.seedCreatingUploader()
	dbtest.SeedPosition(t, e.pool, "pos-bare", nil, false)
	before := queryInt(t, e.pool, `SELECT count(*)::int FROM positions`)
	b := e.approvedBatch(fixtureRow{position: "pos-bare", newJabatan: true, number: "BARE-1"})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if after := queryInt(t, e.pool, `SELECT count(*)::int FROM positions`); after != before {
		t.Fatalf("%d positions, want %d (no new position)", after, before)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM roles WHERE position_id = 'pos-bare' AND division_id = $1 AND cardinality(permissions) = 0`, e.division); n != 1 {
		t.Fatalf("%d keyless Jabatan for the pair, want 1", n)
	}
}

// AC98: two rows with the same new name make one position; `Staff` matches the existing `STAFF`.
func TestAC98_TheSameNewNameMakesOnePositionAndACaseMatchReusesTheExistingOne(t *testing.T) {
	e := newEnv(t)
	e.seedCreatingUploader()
	mustExec(t, e.pool, `INSERT INTO positions (id, name, slug, rank, updated_at) VALUES ('pos-staff', 'STAFF', 'staff', 50, now())`)
	b := e.approvedBatch(fixtureRow{newPosition: "Kepala Gudang"}, fixtureRow{newPosition: "Kepala Gudang"}, fixtureRow{newPosition: "Staff"})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if n := e.countPositions("Kepala Gudang"); n != 1 {
		t.Fatalf("%d positions named Kepala Gudang, want 1", n)
	}
	if n := e.countPositions("Staff"); n != 1 {
		t.Fatalf("%d positions named Staff, want 1 (the existing STAFF is reused)", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM roles WHERE position_id = 'pos-staff' AND division_id = $1`, e.division); n != 1 {
		t.Fatalf("%d Jabatan for STAFF, want 1", n)
	}
}

// AC98: a failed publish leaves no position and no Jabatan.
func TestAC98_AFailedPublishLeavesNoPositionAndNoJabatan(t *testing.T) {
	e := newEnv(t)
	e.seedCreatingUploader()
	b := e.approvedBatch(fixtureRow{newPosition: "Posisi Gagal"}, fixtureRow{}, fixtureRow{})
	mustExec(t, e.pool, `UPDATE employee_import_rows SET location_id = 'gone' WHERE batch_id = $1 AND row_number = 4`, b.id) // the 3rd data row, source line 4 (BR68)
	roles := queryInt(t, e.pool, `SELECT count(*)::int FROM roles`)
	before := e.rows()

	wantCancel(t, e.runPublish(e.publishWorker(), b.id, 1))

	if got := e.batchState(b.id); got.status != "FAILED" || got.failedCode != "LOCATION_INVALID" {
		t.Fatalf("batch = %+v, want FAILED, LOCATION_INVALID", got)
	}
	if n := e.countPositions("Posisi Gagal"); n != 0 {
		t.Fatalf("%d positions after a failed publish, want 0", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM roles`); n != roles {
		t.Fatalf("%d roles, want %d", n, roles)
	}
	e.wantNothingCreated(before, map[string]int{})
}

// AC97 worker part: the uploader lost a key after the approve; a hidden division fails with ROW_INVALID.
func TestAC97_AnUploaderWhoLostAKeyFailsTheBatchWithJabatanCreateForbidden(t *testing.T) {
	for name, keep := range map[string][]string{
		"no role key":     {rbac.EmployeeImport, rbac.SystemPositionManage},
		"no position key": {rbac.EmployeeImport, rbac.SystemRoleManage},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.seedCreatingUploader()
			b := e.approvedBatch(fixtureRow{}, fixtureRow{newPosition: "Posisi Terlarang"})
			mustExec(t, e.pool, `UPDATE roles SET permissions = $1::text[] WHERE id = 'role-upl'`, keep)
			before := e.rows()

			wantCancel(t, e.runPublish(e.publishWorker(), b.id, 1))

			if got := e.batchState(b.id); got.status != "FAILED" || got.failedCode != "JABATAN_CREATE_FORBIDDEN" || got.failedRow != 3 {
				t.Fatalf("batch = %+v, want FAILED, JABATAN_CREATE_FORBIDDEN, line 3", got)
			}
			if n := e.countPositions("Posisi Terlarang"); n != 0 {
				t.Fatalf("%d positions created, want 0", n)
			}
			e.wantNothingCreated(before, map[string]int{})
		})
	}
}

func TestAC97_ADivisionThatIsHiddenAfterTheApproveFailsTheBatchWithRowInvalid(t *testing.T) {
	e := newEnv(t)
	e.seedCreatingUploader()
	b := e.approvedBatch(fixtureRow{newPosition: "Posisi Divisi Hilang"})
	mustExec(t, e.pool, `UPDATE divisions SET deleted_at = now() WHERE id = $1`, e.division)
	before := e.rows()

	wantCancel(t, e.runPublish(e.publishWorker(), b.id, 1))

	if got := e.batchState(b.id); got.status != "FAILED" || got.failedCode != "ROW_INVALID" || got.failedRow != 2 {
		t.Fatalf("batch = %+v, want FAILED, ROW_INVALID, line 2", got)
	}
	if n := e.countPositions("Posisi Divisi Hilang"); n != 0 {
		t.Fatalf("%d positions created, want 0", n)
	}
	e.wantNothingCreated(before, map[string]int{})
}

// AC122: a position that another admin made between the approve and the publish is reused; two batches that need a
// creation run one after the other and the second reuses what the first made.
func TestAC122_APositionOfAnotherAdminIsReusedAndASecondBatchReusesTheFirst(t *testing.T) {
	e := newEnv(t)
	e.seedCreatingUploader()
	b1 := e.approvedBatch(fixtureRow{newPosition: "Admin Gudang"})
	b2 := e.approvedBatch(fixtureRow{newPosition: "Admin Lain"})
	b3 := e.approvedBatch(fixtureRow{newPosition: "admin lain"})
	ctx := context.Background()
	if err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := rbacadmin.LockPositionOrder(ctx, tx); err != nil {
			return err
		}
		_, err := rbacadmin.CreatePosition(ctx, tx, "Admin Gudang", false)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	for _, b := range []importBatch{b1, b2, b3} {
		if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
			t.Fatalf("publish: %v", err)
		}
	}

	if n := e.countPositions("Admin Gudang"); n != 1 {
		t.Fatalf("%d positions named Admin Gudang, want 1 (the one of the other admin is reused)", n)
	}
	if n := e.countPositions("Admin Lain"); n != 1 {
		t.Fatalf("%d positions named Admin Lain, want 1 (the second batch reuses the first)", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM roles r JOIN positions p ON p.id = r.position_id WHERE p.name IN ('Admin Gudang', 'Admin Lain')`); n != 2 {
		t.Fatalf("%d Jabatan, want 2", n)
	}
}

// AC182 (employee BR74): the shared create refuses a tidy name that a stored name with two spaces has the key of,
// although SQL lower sees two different texts. The publish reuses a position by SQL lower only, so it meets this 409.
func TestAC182_TheSharedPositionCreateAnswers409ForAStoredNameWithTwoSpaces(t *testing.T) {
	e := newEnv(t)
	mustExec(t, e.pool, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at)
		VALUES (gen_random_uuid()::text, 'Admin  Spasi', 'admin-spasi', 900, false, now() AT TIME ZONE 'UTC')`)
	ctx := context.Background()

	err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := rbacadmin.LockPositionOrder(ctx, tx); err != nil {
			return err
		}
		_, err := rbacadmin.CreatePosition(ctx, tx, "Admin Spasi", false)
		return err
	})

	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != http.StatusConflict {
		t.Fatalf("error = %v, want a 409", err)
	}
	if n := e.countPositions("Admin Spasi"); n != 0 {
		t.Fatalf("%d positions named Admin Spasi, want 0", n)
	}
}

// L381: a held POSITION_ORDER lock makes the publish wait, and then it goes on.
func TestAC122_AHeldPositionOrderLockMakesThePublishWaitAndThenItProceeds(t *testing.T) {
	e := newEnv(t)
	e.seedCreatingUploader()
	b := e.approvedBatch(fixtureRow{newPosition: "Posisi Menunggu"})
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if err := rbacadmin.LockPositionOrder(ctx, holder); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- e.runPublish(e.publishWorker(), b.id, 1) }()
	select {
	case err := <-done:
		t.Fatalf("the publish ended (%v) while POSITION_ORDER was held, want it to wait", err)
	case <-time.After(800 * time.Millisecond):
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("publish after the release: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the publish did not finish after the lock was released")
	}
	if n := e.countPositions("Posisi Menunggu"); n != 1 {
		t.Fatalf("%d positions, want 1", n)
	}
}
