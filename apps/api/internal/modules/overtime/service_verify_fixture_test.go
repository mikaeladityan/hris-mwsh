package overtime

import (
	"context"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Fixture of the verification tests (plan T58). It builds on the job fixture: Sinta and Sinta2 are the HR accounts, Reffy is
// the employee of the orders. A verification row is append-only, so the cleanup truncates the table through the dbtest
// helper (migration 00048). The package runs its tests one after another, so no other test loses a row.

type verifyEnv struct {
	*jobEnv
}

func newVerifyEnv(t *testing.T) *verifyEnv {
	t.Helper()
	e := &verifyEnv{jobEnv: newJobEnv(t)}
	// Registered after the job cleanup, so it runs first: the realization rows hold a foreign key target for the verifications.
	t.Cleanup(func() { dbtest.TruncateCascade(t, e.pool, `TRUNCATE overtime_verifications`) })
	return e
}

// sinta and sintaTwo are HR actors with the all-companies scope. They are no employee, so they own no order.
func (e *verifyEnv) sinta() Actor    { return Actor{AccountID: e.sintaAcc, Scope: rbac.Scope{All: true}} }
func (e *verifyEnv) sintaTwo() Actor { return Actor{AccountID: e.sinta2, Scope: rbac.Scope{All: true}} }

// proposed commits an ACTIVE order and its PROPOSED realization with the given minutes (the job of T57 makes the same row).
func (e *verifyEnv) proposed(date, from, to string, minutes int32) store.OvertimeRealization {
	e.t.Helper()
	o := e.activeOrder(date, from, to)
	r, err := store.New(e.pool).InsertRealization(context.Background(), store.InsertRealizationParams{
		OrderID: o.ID, ProposedMinutes: minutes, WorkedIntervals: []byte(`[]`), Now: pgTime(orderNow),
	})
	if err != nil {
		e.t.Fatalf("insert realization: %v", err)
	}
	return r
}

func (e *verifyEnv) verify(actor Actor, r store.OvertimeRealization, minutes int32, reason string, revision int32, key string) (VerifyResult, error) {
	e.t.Helper()
	return e.svc.VerifyRealization(e.ctxOf(e.caller(actor.AccountID, actor.EmployeeID)), actor, VerifyInput{
		RealizationID: r.ID, VerifiedMinutes: minutes, Reason: reason, ExpectedRevision: revision, Key: key,
	})
}

func (e *verifyEnv) mustVerify(actor Actor, r store.OvertimeRealization, minutes int32, reason string, revision int32) VerifyResult {
	e.t.Helper()
	out, err := e.verify(actor, r, minutes, reason, revision, newKey())
	if err != nil {
		e.t.Fatalf("verify %d: %v", minutes, err)
	}
	return out
}

// verifications lists the stored revisions of a realization, oldest first.
func (e *verifyEnv) verifications(realizationID string) []store.OvertimeVerification {
	e.t.Helper()
	rows, err := store.New(e.pool).ListVerifications(context.Background(), realizationID)
	if err != nil {
		e.t.Fatalf("list verifications: %v", err)
	}
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows
}

func (e *verifyEnv) realizationStatus(id string) string {
	e.t.Helper()
	return e.str(`SELECT status FROM overtime_realizations WHERE id = $1`, id)
}
