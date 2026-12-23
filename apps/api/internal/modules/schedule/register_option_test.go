package schedule_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// WithAttendancePort (BR34, plan T18): the port that internal/app passes reaches the roster save of the routes. A port
// that answers attendance for every pair makes the save answer 422 ATTENDANCE_EXISTS; the default would save.
func TestRegisterOptionWiresTheAttendancePort(t *testing.T) {
	port := &switchAttendance{}
	port.on.Store(true)
	e := newHTTPEnvWith(t, schedule.WithAttendancePort(port))
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	emp := e.employee(e.company, e.location, "ACTIVE")
	e.exec(`UPDATE divisions SET id = '5a1f0c3e-0000-4000-8000-000000000001' WHERE id = 'div'`)
	roster := e.mustRoster(e.location, "2027-03-08")
	tok := e.tokenFor(e.accountOf(emp), rbac.ScheduleRead, rbac.ScheduleRosterManage, rbac.CompanyAccessAll)

	put := contract.RequestScheduleEntriesSave{IdempotencyKey: key(), RowVersion: 1, Entries: []contract.ScheduleEntryInput{ent(emp, "2027-03-09", ptr("I"))}}
	rec := e.do("PUT", apiRosters+"/"+roster+"/entries", tok, put)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("save status = %d, want 422; body %s", rec.Code, rec.Body.String())
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE roster_id = '` + roster + `'`); n != 0 {
		t.Fatalf("entries = %d, want 0", n)
	}
}
