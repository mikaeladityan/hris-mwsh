package privacynotice_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
)

// hashOfNo is the content hash that publish gives version number `no`.
func hashOfNo(no int) string { return fmt.Sprintf("%064x", no) }

func (e *env) acknowledgeVia(employeeID, versionID, hash, date string) (privacynotice.Ack, bool, error) {
	e.t.Helper()
	account := text(e.t, e.pool, `SELECT account_id FROM employees WHERE id = $1`, employeeID)
	return e.reader.Acknowledge(context.Background(), e.pool, employeeID, account, versionID, hash, day(date))
}

func (e *env) ackRows(employeeID string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*)::int FROM privacy_notice_acknowledgements WHERE employee_id = $1`, employeeID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func wantNotCurrent(t *testing.T, err error, currentVersionID string) {
	t.Helper()
	var notCurrent *privacynotice.NotCurrentError
	if !errors.As(err, &notCurrent) {
		t.Fatalf("error = %v, want *NotCurrentError", err)
	}
	got := ""
	if notCurrent.Current != nil {
		got = notCurrent.Current.VersionID
	}
	if got != currentVersionID {
		t.Fatalf("current version in the error = %q, want %q", got, currentVersionID)
	}
}

// P-AC20 (service part): an account with no employee has none to acknowledge for.
func TestEmployeeOfAccountIsEmptyForAnAccountWithNoEmployee_PAC20(t *testing.T) {
	e := newEnv(t)
	employee := e.employee(e.companyA, e.locA, e.typeFT)
	account := text(t, e.pool, `SELECT account_id FROM employees WHERE id = $1`, employee)

	got, found, err := e.reader.EmployeeOfAccount(context.Background(), e.pool, account)
	if err != nil || !found || got.ID != employee || !strings.HasPrefix(got.Number, "EMP2026") {
		t.Fatalf("employee of the account = %+v, %v, %v", got, found, err)
	}
	if _, found, err := e.reader.EmployeeOfAccount(context.Background(), e.pool, "no-such-account"); err != nil || found {
		t.Fatalf("an unknown account: found = %v, err = %v; want not found", found, err)
	}
}

// P-AC21: the current version is 4 and the employee never acknowledged version 3, so version 3 is refused and the
// error names version 4. P-AC22: the right id with a wrong hash is refused. Neither writes a row.
func TestAcknowledgeRefusesAStaleVersionAndAWrongHash_PAC21_PAC22(t *testing.T) {
	e := newEnv(t)
	v3 := e.publish(version{no: 3, material: true, publishedAt: "2027-02-01T09:00:00+07:00", companies: []string{e.companyA}})
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	employee := e.employee(e.companyA, e.locA, e.typeFT)

	_, _, err := e.acknowledgeVia(employee, v3, hashOfNo(3), "2027-03-02")
	wantNotCurrent(t, err, v4)

	_, _, err = e.acknowledgeVia(employee, v4, hashOfNo(5), "2027-03-02")
	wantNotCurrent(t, err, v4)

	if n := e.ackRows(employee); n != 0 {
		t.Fatalf("acknowledgement rows = %d, want 0", n)
	}
}

// P-AC23, P-AC37: the first acknowledgement creates the row; the same request again returns the same row and the
// count stays 1. The reader then answers compliant.
func TestAcknowledgeTwiceReturnsTheSameRow_PAC23_PAC37(t *testing.T) {
	e := newEnv(t)
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	employee := e.employee(e.companyA, e.locA, e.typeFT)
	wantStatus(t, e.status(employee, "2027-03-02"), true, false, v4)

	first, created, err := e.acknowledgeVia(employee, v4, hashOfNo(4), "2027-03-02")
	if err != nil || !created || first.VersionID != v4 || first.ContentHash != hashOfNo(4) || first.VersionNo != 4 {
		t.Fatalf("first = %+v, created %v, err %v; want a new row of version 4", first, created, err)
	}
	again, created, err := e.acknowledgeVia(employee, v4, hashOfNo(4), "2027-03-02")
	if err != nil || created || again.ID != first.ID || !again.AcknowledgedAt.Equal(first.AcknowledgedAt) {
		t.Fatalf("again = %+v, created %v, err %v; want the first row", again, created, err)
	}
	if n := e.ackRows(employee); n != 1 {
		t.Fatalf("acknowledgement rows = %d, want 1", n)
	}
	wantStatus(t, e.status(employee, "2027-03-02"), true, true, v4)
}

// P-AC37: version 4 is material and required, version 5 (minor) is the latest published version, and the employee
// acknowledged version 2. The page asks for 4 and shows 5; acknowledging 5 is a new row and meets the requirement.
func TestPageShowsTheLatestVersionWhileTheRequiredOneIsOlder_PAC37(t *testing.T) {
	e := newEnv(t)
	v2 := e.publish(version{no: 2, material: true, publishedAt: "2027-01-01T09:00:00+07:00", companies: []string{e.companyA}})
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	v5 := e.publish(version{no: 5, material: false, publishedAt: "2027-03-05T09:00:00+07:00", companies: []string{e.companyA}})
	employee := e.employee(e.companyA, e.locA, e.typeFT)
	e.acknowledge(employee, v2)

	page, err := e.reader.Page(context.Background(), e.pool, employee, day("2027-03-06"))
	if err != nil {
		t.Fatal(err)
	}
	if page.Status.RequiredVersionID != v4 || page.Status.Compliant || page.Current == nil || page.Current.VersionID != v5 ||
		page.Current.VersionNo != 5 || page.Current.Title != "Aviso" || page.Current.Body != "Isi aviso" || page.AcknowledgedAt != nil {
		t.Fatalf("page = %+v, current %+v", page, page.Current)
	}

	ack, created, err := e.acknowledgeVia(employee, v5, hashOfNo(5), "2027-03-06")
	if err != nil || !created || ack.VersionID != v5 {
		t.Fatalf("ack = %+v, created %v, err %v", ack, created, err)
	}
	wantStatus(t, e.status(employee, "2027-03-06"), true, true, v4)
	page, err = e.reader.Page(context.Background(), e.pool, employee, day("2027-03-06"))
	if err != nil || page.AcknowledgedAt == nil || !page.AcknowledgedAt.Equal(ack.AcknowledgedAt) {
		t.Fatalf("page after the acknowledgement = %+v, err %v", page, err)
	}
}

// P-AC35: the employee acknowledged version 4 and version 5 (minor) was published later. The same request for
// version 4 with the right hash returns the existing row: no 409 and no new row. P-AC36: version 4 with a wrong hash
// is refused and the error names version 5, and so is version 3 that the employee never acknowledged.
func TestRetryBeforeTheNotCurrentCheck_PAC35_PAC36(t *testing.T) {
	e := newEnv(t)
	v3 := e.publish(version{no: 3, material: true, publishedAt: "2027-02-01T09:00:00+07:00", companies: []string{e.companyA}})
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	employee := e.employee(e.companyA, e.locA, e.typeFT)
	first, _, err := e.acknowledgeVia(employee, v4, hashOfNo(4), "2027-03-02")
	if err != nil {
		t.Fatal(err)
	}
	v5 := e.publish(version{no: 5, material: false, publishedAt: "2027-03-05T09:00:00+07:00", companies: []string{e.companyA}})

	again, created, err := e.acknowledgeVia(employee, v4, hashOfNo(4), "2027-03-06")
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("retry = %+v, created %v, err %v; want the row of the first request", again, created, err)
	}

	_, _, err = e.acknowledgeVia(employee, v4, hashOfNo(9), "2027-03-06")
	wantNotCurrent(t, err, v5)
	_, _, err = e.acknowledgeVia(employee, v3, hashOfNo(3), "2027-03-06")
	wantNotCurrent(t, err, v5)
	if n := e.ackRows(employee); n != 1 {
		t.Fatalf("acknowledgement rows = %d, want 1", n)
	}
}

// BR13: the current version follows the audience and the business date. A Kontrak employee is not bound by a version
// for Tetap only, and a version published after the date is not current yet. The error names no version then.
func TestCurrentVersionFollowsTheAudienceAndTheDate_BR13(t *testing.T) {
	e := newEnv(t)
	forTetap := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}, types: []string{e.typeFT}})
	contract := e.employee(e.companyA, e.locA, e.typePT)
	permanent := e.employee(e.companyA, e.locA, e.typeFT)

	page, err := e.reader.Page(context.Background(), e.pool, contract, day("2027-03-02"))
	if err != nil || page.Current != nil {
		t.Fatalf("the Kontrak page = %+v, err %v; want no current version", page, err)
	}
	_, _, err = e.acknowledgeVia(contract, forTetap, hashOfNo(4), "2027-03-02")
	wantNotCurrent(t, err, "")

	_, _, err = e.acknowledgeVia(permanent, forTetap, hashOfNo(4), "2027-02-28")
	wantNotCurrent(t, err, "")
	if _, created, err := e.acknowledgeVia(permanent, forTetap, hashOfNo(4), "2027-03-01"); err != nil || !created {
		t.Fatalf("on the day of publication: created %v, err %v", created, err)
	}
}

// BR14 (P-AC24): the database refuses an update and a delete of an acknowledgement row.
func TestAcknowledgementRowsAreAppendOnly_PAC24(t *testing.T) {
	e := newEnv(t)
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	employee := e.employee(e.companyA, e.locA, e.typeFT)
	if _, _, err := e.acknowledgeVia(employee, v4, hashOfNo(4), "2027-03-02"); err != nil {
		t.Fatal(err)
	}

	for _, statement := range []string{
		`UPDATE privacy_notice_acknowledgements SET content_hash = repeat('b', 64)`,
		`UPDATE privacy_notice_acknowledgements SET acknowledged_at = now()`,
		`DELETE FROM privacy_notice_acknowledgements`,
	} {
		_, err := e.pool.Exec(context.Background(), statement)
		if err == nil || db.ErrorCode(err) != "23001" {
			t.Fatalf("%s: error = %v (code %q), want restrict_violation 23001", statement, err, db.ErrorCode(err))
		}
	}
	if n := e.ackRows(employee); n != 1 {
		t.Fatalf("acknowledgement rows = %d, want 1", n)
	}
}

// D14: two parallel requests of one employee for one version give one row. One is created, the other returns the
// row of the winner.
func TestParallelAcknowledgementsGiveOneRow_AB9(t *testing.T) {
	e := newEnv(t)
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	employee := e.employee(e.companyA, e.locA, e.typeFT)

	const n = 6
	var wg sync.WaitGroup
	acks := make([]privacynotice.Ack, n)
	created := make([]bool, n)
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			acks[i], created[i], errs[i] = e.reader.Acknowledge(context.Background(), e.pool, employee, "acc", v4, hashOfNo(4), day("2027-03-02"))
		}()
	}
	wg.Wait()

	news := 0
	for i := range acks {
		if errs[i] != nil {
			t.Fatalf("request %d: %v", i, errs[i])
		}
		if acks[i].ID != acks[0].ID {
			t.Fatalf("request %d returned row %s, want %s", i, acks[i].ID, acks[0].ID)
		}
		if created[i] {
			news++
		}
	}
	if news != 1 || e.ackRows(employee) != 1 {
		t.Fatalf("created = %d, rows = %d; want one of each", news, e.ackRows(employee))
	}
}

// BR13, D03, D14 (review qc07-F1): a publication in flight holds the publish lock (7_308_005, exclusive) until it
// commits. The acknowledgement takes the same lock shared before it reads the current version, so it waits, then
// sees the new version and answers not current. Without the lock it would insert a row for the older version after
// the newer one was published.
func TestAcknowledgeWaitsForAPublicationInFlight_BR13(t *testing.T) {
	e := newEnv(t)
	v3 := e.publish(version{no: 3, material: true, publishedAt: "2027-02-01T09:00:00+07:00", companies: []string{e.companyA}})
	employee := e.employee(e.companyA, e.locA, e.typeFT)
	account := text(t, e.pool, `SELECT account_id FROM employees WHERE id = $1`, employee)
	ctx := context.Background()

	publication, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = publication.Rollback(ctx) }()
	if _, err := publication.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, 0)`, int32(privacynotice.PublishLockNamespace)); err != nil {
		t.Fatal(err)
	}

	type result struct {
		created bool
		err     error
	}
	done := make(chan result, 1)
	go func() {
		var res result
		res.err = db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
			var err error
			_, res.created, err = e.reader.Acknowledge(ctx, tx, employee, account, v3, hashOfNo(3), day("2027-03-02"))
			return err
		})
		done <- res
	}()

	select {
	case res := <-done:
		t.Fatalf("the acknowledgement finished (created %v, err %v) while a publication held the lock", res.created, res.err)
	case <-time.After(300 * time.Millisecond):
	}

	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	if err := publication.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case res := <-done:
		wantNotCurrent(t, res.err, v4)
	case <-time.After(5 * time.Second):
		t.Fatal("the acknowledgement did not finish after the publication committed")
	}
	if n := e.ackRows(employee); n != 0 {
		t.Fatalf("acknowledgement rows = %d, want 0", n)
	}
}
