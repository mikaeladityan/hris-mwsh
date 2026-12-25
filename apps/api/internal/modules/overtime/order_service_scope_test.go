package overtime

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Service tests of the company scope and the work date of the order create (plan T55, review tobo-r1 slice 14). CI only.

// outsideActor is Ragel after the access to the company of the orders was revoked: the list holds another company.
func (e *orderEnv) outsideActor() Actor {
	return Actor{AccountID: e.leadAcc, EmployeeID: e.lead, Scope: rbac.Scope{IDs: []string{e.company2}}}
}

// BR15, S05, tobo-r1-s14-F1: a replay after the company access was revoked is a 404. It returns neither the order nor its steps.
func TestOrderReplayAfterAccessRevoked_S05(t *testing.T) {
	e := newOrderEnv(t)
	key := newKey()
	req := e.request(tue, "18:00", "20:00", "")
	if _, err := e.svc.CreateOrder(e.ctx, e.ragel(), key, req); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := e.svc.CreateOrder(e.ctx, e.outsideActor(), key, req)

	appError(t, err, http.StatusNotFound, "")
	if got.Order.ID != "" || len(got.Steps) != 0 {
		t.Fatalf("a revoked replay returned %+v", got)
	}
	// The same key with another body is also a 404, not a 409 that shows the key exists.
	_, err = e.svc.CreateOrder(e.ctx, e.outsideActor(), key, e.request(tue, "18:00", "21:00", ""))
	appError(t, err, http.StatusNotFound, "")
}

// BR15, S05, tobo-r1-s14-F2: a wrong client work date gives the same 404 for an employee out of scope and for a missing
// employee. The 422 WORK_DATE_MISMATCH never shows whether an out-of-scope employee exists.
func TestOrderOutOfScopeHidesEmployee_S05(t *testing.T) {
	e := newOrderEnv(t)
	wrong, _ := time.Parse(time.DateOnly, mon)

	outOfScope := e.request(tue, "18:00", "20:00", "")
	outOfScope.ClientWorkDate = &wrong
	_, errOut := e.svc.CreateOrder(e.ctx, e.outsideActor(), newKey(), outOfScope)

	missing := outOfScope
	missing.EmployeeID = e.prefix + "missing"
	_, errMissing := e.svc.CreateOrder(e.ctx, e.outsideActor(), newKey(), missing)

	appError(t, errOut, http.StatusNotFound, "")
	appError(t, errMissing, http.StatusNotFound, "")
	var a, b *httpx.AppError
	if !errors.As(errOut, &a) || !errors.As(errMissing, &b) || a.Status != b.Status || a.Message != b.Message || a.Code != b.Code {
		t.Fatalf("answers differ: %v and %v", errOut, errMissing)
	}
}

// BR1, tobo-r1-s14-F3: on the first day of a placement, 00:30 local time is still the day before in UTC. The order is
// accepted, and the work date is the local date.
func TestOrderWorkDateFirstDayOfPlacement(t *testing.T) {
	e := newOrderEnv(t)
	e.exec(`UPDATE employee_assignments SET period = daterange($2::date, NULL) WHERE employee_id = $1`, e.emp, wed)

	got, err := e.create(e.request(wed, "00:30", "02:00", ""))

	if err != nil {
		t.Fatalf("first day of the placement: %v", err)
	}
	if got.Order.WorkDate.Time.Format(time.DateOnly) != wed {
		t.Fatalf("work date = %s, want %s", got.Order.WorkDate.Time.Format(time.DateOnly), wed)
	}
	// A start before the placement begins is still a 404.
	_, err = e.create(e.request(tue, "18:00", "20:00", ""))
	appError(t, err, http.StatusNotFound, "")
}
