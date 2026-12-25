package employee_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The tests of the cleanup job (plan T17; AC75, AC116 job part, AC82 expire line, AB23; BR36, BR55). The clock is
// fixed; the batch rows carry the times of the scenario.

// cleanupBatch makes a batch in the state with the staged rows and the last update at the WIB time.
func (e *env) cleanupBatch(state, updatedWIB string) string {
	e.t.Helper()
	b := e.approvedBatch(fixtureRow{}, fixtureRow{})
	mustExec(e.t, e.pool, `UPDATE employee_import_batches SET status = $2::employee_import_status, decided_at = NULL,
			decided_by_account_id = NULL, decided_by_name = NULL, approved_content_hash = NULL,
			updated_at = $3::timestamptz WHERE id = $1`, b.id, state, updatedWIB)
	return b.id
}

func (e *env) runCleanup(now func() time.Time) error {
	e.t.Helper()
	worker := employee.NewImportCleanupWorker(e.startService(now, &bytes.Buffer{}))
	return worker.Work(context.Background(), &river.Job[employee.ImportCleanupArgs]{JobRow: &rivertype.JobRow{ID: 1}})
}

// AC75, AB23: a batch last updated 2026-12-22 10:00 WIB stays on the run of 2026-12-29 00:20 WIB and expires on the
// run of 2026-12-30 00:20 WIB. Its rows go in the same run; a second run changes nothing.
func TestAC75_ABatchExpiresOnTheFirstRunAfterTheExpiryDays(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	staged := e.cleanupBatch("STAGED", "2026-12-22T10:00:00+07:00")
	submitted := e.cleanupBatch("SUBMITTED", "2026-12-22T10:00:00+07:00")
	published := e.cleanupBatch("PUBLISHED", "2026-12-01T10:00:00+07:00") // BR36: a final batch is never purged

	if err := e.runCleanup(atUTC(2026, 12, 28, 17, 20)); err != nil { // 2026-12-29 00:20 WIB
		t.Fatal(err)
	}
	for _, id := range []string{staged, submitted} {
		if got := e.batchState(id); got.status == "EXPIRED" {
			t.Fatalf("batch %s expired on day 7 at 00:20, want it to stay until 2026-12-30", id)
		}
	}

	if err := e.runCleanup(atUTC(2026, 12, 29, 17, 20)); err != nil { // 2026-12-30 00:20 WIB
		t.Fatal(err)
	}
	for _, id := range []string{staged, submitted} {
		got := e.batchState(id)
		if got.status != "EXPIRED" || !got.purged {
			t.Fatalf("batch = %+v, want EXPIRED with rows_purged_at set", got)
		}
		if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_rows WHERE batch_id = $1`, id); n != 0 {
			t.Fatalf("%d staged rows remain on %s, want 0", n, id)
		}
	}
	if got := e.batchState(published); got.status != "PUBLISHED" {
		t.Fatalf("a PUBLISHED batch = %+v, want it untouched (BR36)", got)
	}
	// AC82: one expire line for each batch: the batch id and the count of rows; no value.
	lines := e.activityLinesWith(staged)
	if len(lines) != 1 || !strings.Contains(lines[0], "kedaluwarsa") || !strings.Contains(lines[0], "2 baris") {
		t.Fatalf("activity lines = %q, want one expire line with the batch id and 2 rows", lines)
	}

	before := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities`)
	if err := e.runCleanup(atUTC(2026, 12, 29, 17, 30)); err != nil {
		t.Fatal(err)
	}
	if after := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities`); after != before {
		t.Fatalf("a second run wrote %d activity lines, want 0", after-before)
	}
}

// AC116 job part: an undownloaded credential file goes 24 hours after the publish; the accounts and the batch stay.
func TestAC116_AnUndownloadedCredentialFileIsDeletedAfterTheTTL(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{})
	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatal(err)
	}
	e.seedCredentialFile(b.id, 1) // a file of a batch published before the release (EA-AC3)
	mustExec(t, e.pool, `UPDATE employee_import_credentials SET created_at = '2026-12-22T10:00:00+07:00' WHERE batch_id = $1`, b.id)
	employees := queryInt(t, e.pool, `SELECT count(*)::int FROM employees`)

	if err := e.runCleanup(atUTC(2026, 12, 23, 2, 59)); err != nil { // 09:59 WIB of 12-23: 23 h 59 m old
		t.Fatal(err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_credentials WHERE batch_id = $1`, b.id); n != 1 {
		t.Fatalf("%d credential rows before the TTL, want 1", n)
	}
	if err := e.runCleanup(atUTC(2026, 12, 23, 3, 0)); err != nil { // exactly 24 h
		t.Fatal(err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_credentials WHERE batch_id = $1`, b.id); n != 0 {
		t.Fatalf("%d credential rows after the TTL, want 0", n)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM employees`); got != employees {
		t.Fatalf("employees = %d, want %d: the accounts stay", got, employees)
	}
	if got := e.batchState(b.id); got.status != "PUBLISHED" {
		t.Fatalf("batch = %+v, want PUBLISHED", got)
	}
}

// J09: the schedule fires every day at 00:20 WIB.
func TestImportCleanupScheduleFiresAt0020WIB(t *testing.T) {
	next := employee.ImportCleanupSchedule().Next
	for _, tc := range []struct{ from, want string }{
		{"2026-12-28T10:00:00Z", "2026-12-28T17:20:00Z"},
		{"2026-12-28T17:20:00Z", "2026-12-29T17:20:00Z"},
		{"2026-12-28T17:19:59Z", "2026-12-28T17:20:00Z"},
	} {
		from, _ := time.Parse(time.RFC3339, tc.from)
		want, _ := time.Parse(time.RFC3339, tc.want)
		if got := next(from); !got.Equal(want) {
			t.Fatalf("Next(%s) = %s, want %s", tc.from, got, want)
		}
	}
}
