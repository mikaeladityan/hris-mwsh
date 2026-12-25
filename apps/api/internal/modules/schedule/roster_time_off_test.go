package schedule_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// fakeTimeOff answers the claims of a fixed map for the pairs that the caller asks for. It keeps the order of the
// claims as the test gives it, so a test can prove that the board sorts them.
type fakeTimeOff struct {
	claims map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim
	calls  int
}

func (f *fakeTimeOff) TimeOffForDates(_ context.Context, _ timeoffports.DBTX, pairs []timeoffports.EmployeeDate) (map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim, error) {
	f.calls++
	out := map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{}
	for _, p := range pairs {
		if c, ok := f.claims[p]; ok {
			out[p] = c
		}
	}
	return out, nil
}

func offDay(employee, day string) timeoffports.EmployeeDate {
	return timeoffports.EmployeeDate{EmployeeID: employee, Date: date(day).Time}
}

func claim(name string, slot timeoffports.Slot) timeoffports.TimeOffClaim {
	// The code differs from the name, so a board that maps the code to type_name fails (to-be-deltas-r1-s6-F1).
	code := "CODE_" + strings.ToUpper(strings.ReplaceAll(name, " ", "_"))
	return timeoffports.TimeOffClaim{TypeCode: code, TypeName: name, Slot: slot, ExcusesAttendance: true}
}

// The board shows approved time off in a cell (display only): the type name and the slot. A blank board and a board
// with a roster both show it. A cell with no claim shows nothing, and the default port (not wired) shows nothing.
func TestRosterBoardTimeOffCell(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	other := e.employee(e.company, e.location, "ACTIVE")
	port := &fakeTimeOff{claims: map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{
		offDay(emp, "2027-03-10"): {claim("Cuti Tahunan", timeoffports.SlotFull)},
	}}

	// Default: the port is not wired. The board answers, with no time off.
	board, err := e.svc.GetBoard(e.ctx, e.location, date("2027-03-08").Time)
	if err != nil {
		t.Fatalf("board with the default port: %v", err)
	}
	if board.TimeOff != nil && len(*board.TimeOff) != 0 {
		t.Fatalf("time off with the default port = %+v, want none", *board.TimeOff)
	}

	e.svc.WithTimeOffReader(port)
	board, err = e.svc.GetBoard(e.ctx, e.location, date("2027-03-08").Time)
	if err != nil || board.Id == nil || *board.Id != roster {
		t.Fatalf("board = %v, %v; want the roster %s", board.Id, err, roster)
	}
	if board.TimeOff == nil || len(*board.TimeOff) != 1 {
		t.Fatalf("time off = %+v, want one claim", board.TimeOff)
	}
	got := (*board.TimeOff)[0]
	if got.EmployeeId != emp || got.WorkDate.Format("2006-01-02") != "2027-03-10" || got.TypeName != "Cuti Tahunan" || got.Slot != contract.ScheduleTimeOffSlotFULL {
		t.Fatalf("claim = %+v", got)
	}
	if port.calls != 1 {
		t.Fatalf("port calls = %d, want one batch call", port.calls)
	}

	// A period with no roster answers a blank board that shows the claim too, and writes nothing.
	port.claims[offDay(other, "2027-03-18")] = []timeoffports.TimeOffClaim{claim("Izin", timeoffports.SlotMorning)}
	blank, err := e.svc.GetBoard(e.ctx, e.location, date("2027-03-15").Time)
	if err != nil {
		t.Fatalf("blank board: %v", err)
	}
	if blank.Id != nil || blank.TimeOff == nil || len(*blank.TimeOff) != 1 || (*blank.TimeOff)[0].Slot != contract.ScheduleTimeOffSlotFIRSTHALF {
		t.Fatalf("blank board = id %v, time off %+v; want one FIRST_HALF claim", blank.Id, blank.TimeOff)
	}
}

// A date with two half-day claims shows both, first half then second half, each with its own type. The port may
// answer them in any order.
func TestRosterTwoClaimsOrder(t *testing.T) {
	e, _, emp := rosterEnv(t)
	e.svc.WithTimeOffReader(&fakeTimeOff{claims: map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{
		offDay(emp, "2027-03-10"): {claim("Izin", timeoffports.SlotAfternoon), claim("Cuti Tahunan", timeoffports.SlotMorning)},
	}})
	board, err := e.svc.GetBoard(e.ctx, e.location, date("2027-03-08").Time)
	if err != nil {
		t.Fatalf("board: %v", err)
	}
	if board.TimeOff == nil || len(*board.TimeOff) != 2 {
		t.Fatalf("time off = %+v, want two claims", board.TimeOff)
	}
	first, second := (*board.TimeOff)[0], (*board.TimeOff)[1]
	if first.TypeName != "Cuti Tahunan" || first.Slot != contract.ScheduleTimeOffSlotFIRSTHALF ||
		second.TypeName != "Izin" || second.Slot != contract.ScheduleTimeOffSlotSECONDHALF {
		t.Fatalf("claims = %+v then %+v, want Cuti Tahunan (first half) then Izin (second half)", first, second)
	}
}

// User decision 6: a save on a day with approved time off is WARN, never BLOCK. The save passes and shows the finding
// EMPLOYEE_ON_TIME_OFF. A submit needs a reason for it (422 WARN_REASON_REQUIRED) and stores the reason with the code.
// A day with no claim and a day-off entry give no finding.
func TestRosterSaveTimeOffWarn_decision6(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.quietAll()
	e.svc.WithTimeOffReader(&fakeTimeOff{claims: map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{
		offDay(emp, "2027-03-10"): {claim("Cuti Tahunan", timeoffports.SlotFull)},
		offDay(emp, "2027-03-11"): {claim("Cuti Tahunan", timeoffports.SlotFull)},
	}})
	saved, err := e.save(roster, 1,
		ent(emp, "2027-03-09", ptr("I")), ent(emp, "2027-03-10", ptr("I")), ent(emp, "2027-03-11", nil))
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	fired := rules(saved.Findings, contract.EMPLOYEEONTIMEOFF)
	if len(fired) != 1 {
		t.Fatalf("findings = %+v, want one EMPLOYEE_ON_TIME_OFF (the day-off entry of 2027-03-11 gives none)", saved.Findings)
	}
	if f := fired[0]; f.Severity != contract.WARN || f.Message != "Karyawan cuti pada tanggal ini" || f.EmployeeId != emp ||
		f.WorkDate == nil || f.WorkDate.Format("2006-01-02") != "2027-03-10" {
		t.Fatalf("finding = %+v", f)
	}

	_, err = e.submit(roster, saved.RowVersion)
	wantErr(t, err, 422, "WARN_REASON_REQUIRED")
	if got := e.status(roster); got != "DRAFT" {
		t.Fatalf("status = %s, want DRAFT", got)
	}
	out, err := e.submit(roster, saved.RowVersion, contract.ScheduleWarnReason{RuleCode: contract.EMPLOYEEONTIMEOFF, Reason: "Pengganti sudah disepakati"})
	if err != nil {
		t.Fatalf("submit with a reason: %v", err)
	}
	if out.Status != contract.ScheduleRosterStatusSUBMITTED || len(out.WarnReasons) != 1 || out.WarnReasons[0].RuleCode != contract.EMPLOYEEONTIMEOFF {
		t.Fatalf("roster = %+v", out)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_warn_reasons WHERE rule_code = 'EMPLOYEE_ON_TIME_OFF'`); n != 1 {
		t.Fatalf("stored reasons = %d, want 1", n)
	}
}

// With the default port (not wired) the rule never fires: the save and the findings read still work.
func TestRosterTimeOffWarnDefaultPort(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	e.quietAll()
	saved := e.mustSave(roster, 1, ent(emp, "2027-03-10", ptr("I")))
	if got := rules(saved.Findings, contract.EMPLOYEEONTIMEOFF); len(got) != 0 {
		t.Fatalf("findings = %+v, want none with the default port", got)
	}
}

// 401 and 403 of the board route, and the claim in the HTTP answer. The route keeps its key (S01, S05).
func TestRosterBoardTimeOffHTTP(t *testing.T) {
	port := &fakeTimeOff{}
	e := newHTTPEnvWith(t, schedule.WithTimeOffPort(port))
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	emp := e.employee(e.company, e.location, "ACTIVE")
	e.exec(`UPDATE divisions SET id = '5a1f0c3e-0000-4000-8000-000000000001' WHERE id = 'div'`)
	port.claims = map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{
		{EmployeeID: emp, Date: time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC)}: {claim("Cuti Tahunan", timeoffports.SlotFull)},
	}
	url := apiRosters + "/board?location_id=" + e.location + "&period_start=2027-03-08"

	if rec := e.do("GET", url, "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("no token = %d, want 401", rec.Code)
	}
	if rec := e.do("GET", url, e.token(rbac.ScheduleManage, rbac.CompanyAccessAll), nil); rec.Code != http.StatusForbidden {
		t.Errorf("no schedule:read = %d, want 403", rec.Code)
	}
	board := decode[contract.ResponseScheduleBoard](t, e.do("GET", url, e.allKeys(), nil), 200)
	if board.TimeOff == nil || len(*board.TimeOff) != 1 || (*board.TimeOff)[0].TypeName != "Cuti Tahunan" {
		t.Fatalf("time off = %+v, want the Cuti Tahunan claim", board.TimeOff)
	}
}
