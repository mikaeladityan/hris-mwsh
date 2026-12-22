package employee_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// utcClock is 2026-12-22 18:30 UTC. It is 2026-12-23 01:30 in Asia/Jakarta, so the business date is 12-23 there
// and 12-22 in the zone of this process clock (UTC).
func utcClock() time.Time { return time.Date(2026, 12, 22, 18, 30, 0, 0, time.UTC) }

// The business date of a read comes from BUSINESS_TIME_ZONE, never from the zone of the server clock. The
// employee starts on 2026-12-23 (the business date in Jakarta), so the assignment is in force there only.
func TestBusinessDate_TheListAndTheDetailUseTheBusinessZoneNotTheZoneOfTheClock(t *testing.T) {
	h := newHTTPEnvAt(t, utcClock)
	e := h.created(h.bodyOf("Budi Santoso", h.companyMDL, h.locMDL, "2026-12-23"))
	token := h.readerToken()

	got := h.list(token, url.Values{"search": {e.EmployeeNumber}})
	if got.Total != 1 || got.Items[0].Division == nil || got.Items[0].Division.Id != h.division {
		t.Fatalf("list item = %+v, want the division of the assignment that started on the business date 2026-12-23", got.Items)
	}
	if got := h.list(token, url.Values{"division_id": {h.division}}); got.Total != 1 {
		t.Fatalf("division filter total = %d, want 1 on the business date", got.Total)
	}

	rec := h.do(http.MethodGet, createPath+"/"+e.Id, token, nil)
	wantStatus(t, rec, http.StatusOK)
	var detail contract.ResponseEmployee
	strictData(t, rec, &detail)
	if detail.PrimaryAssignment == nil {
		t.Fatal("detail has no primary assignment on the business date 2026-12-23")
	}

	edited := h.patch(h.managerToken(), e.Id, `{"preferred_name":"Bud"}`)
	wantStatus(t, edited, http.StatusOK)
	var out contract.ResponseEmployee
	strictData(t, edited, &out)
	if out.PrimaryAssignment == nil {
		t.Fatal("edit response has no primary assignment on the business date 2026-12-23")
	}
}
