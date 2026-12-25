package permohonan

// Tests of the validation and the preview (plan T44). They use fakes for the ports and the reads, so they need no
// database: the rules are pure over what the ports answer. The SQL reads have their own DB test
// (service_validate_db_test.go). Test names follow the plan row of T44.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// today is Wednesday 2027-01-13, the "today" of AC12.
var today = day(2027, time.January, 13)

type fakeTypes struct {
	types map[string]func(asOf time.Time) timeoffports.LeaveType
	asOf  []time.Time
	// options is what FormOptions answers. A test that reads the form options sets it.
	options []timeoffports.LeaveType
}

func (f *fakeTypes) Get(_ context.Context, _ timeoffports.DBTX, id string, asOf time.Time) (timeoffports.LeaveType, error) {
	f.asOf = append(f.asOf, asOf)
	build, ok := f.types[id]
	if !ok {
		return timeoffports.LeaveType{}, timeoffports.ErrLeaveTypeNotFound
	}
	return build(asOf), nil
}

func (f *fakeTypes) FormOptions(context.Context, timeoffports.DBTX, timeoffports.FormOptionsInput) ([]timeoffports.LeaveType, error) {
	return f.options, nil
}

func fixed(t timeoffports.LeaveType) func(time.Time) timeoffports.LeaveType {
	return func(time.Time) timeoffports.LeaveType { return t }
}

// fakeWork works Monday to Friday except the dates in off. A set weekdays replaces Monday to Friday.
type fakeWork struct {
	kind     plannedwork.Kind
	off      map[time.Time]bool
	weekdays map[time.Weekday]bool
}

func (f fakeWork) works(d time.Time) bool {
	if f.off[d] {
		return false
	}
	if f.weekdays != nil {
		return f.weekdays[d.Weekday()]
	}
	return d.Weekday() != time.Saturday && d.Weekday() != time.Sunday
}

func (f fakeWork) PlannedWindows(_ context.Context, _ timeoffports.DBTX, _ string, from, to time.Time) ([]plannedwork.Day, error) {
	var out []plannedwork.Day
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		status := plannedwork.StatusDayOff
		if f.works(d) {
			status = plannedwork.StatusPlanned
		}
		out = append(out, plannedwork.Day{Date: d, Status: status})
	}
	return out, nil
}

func (f fakeWork) ResolveWork(_ context.Context, _ timeoffports.DBTX, _ string, d time.Time) (plannedwork.Answer, error) {
	return plannedwork.Answer{WorkDate: d, Status: plannedwork.StatusPlanned, Kind: f.kind}, nil
}

type fakeReads struct {
	employee employeeFacts
	zone     *time.Location
	// zoneOn, when set, gives the zone of the placement in force on the date and replaces zone.
	zoneOn   func(on time.Time) *time.Location
	deadline int
	// expireDays is permohonan.expire_after_days (plan T49).
	expireDays int
	claims     []liveClaim
	open       map[openKey]bool
	approved   []time.Time
}

type openKey struct {
	date time.Time
	kind attendanceports.RequestKind
}

func (f fakeReads) Employee(context.Context, string) (employeeFacts, error) { return f.employee, nil }
func (f fakeReads) WorkZone(_ context.Context, _ string, on time.Time) (*time.Location, error) {
	if f.zoneOn != nil {
		return f.zoneOn(on), nil
	}
	return f.zone, nil
}
func (f fakeReads) DeadlineDays(context.Context, string, time.Time) (int, error) {
	return f.deadline, nil
}
func (f fakeReads) ExpireAfterDays(context.Context, string, time.Time) (int, error) {
	return f.expireDays, nil
}
func (f fakeReads) LiveClaims(_ context.Context, _ string, from, to time.Time) ([]liveClaim, error) {
	var out []liveClaim
	for _, c := range f.claims {
		if !c.Date.Before(from) && !c.Date.After(to) {
			out = append(out, c)
		}
	}
	return out, nil
}
func (f fakeReads) OpenAttendance(_ context.Context, _ string, date time.Time, kind attendanceports.RequestKind) (bool, error) {
	return f.open[openKey{date, kind}], nil
}
func (f fakeReads) ApprovedDates(_ context.Context, _, _ string, from, to time.Time) ([]time.Time, error) {
	var out []time.Time
	for _, d := range f.approved {
		if !d.Before(from) && !d.After(to) {
			out = append(out, d)
		}
	}
	return out, nil
}

func (f fakeReads) ApprovedBounds(context.Context, string, string) (time.Time, time.Time, bool, error) {
	if len(f.approved) == 0 {
		return time.Time{}, time.Time{}, false, nil
	}
	first, last := f.approved[0], f.approved[0]
	for _, d := range f.approved {
		if d.Before(first) {
			first = d
		}
		if d.After(last) {
			last = d
		}
	}
	return first, last, true, nil
}

type fakeLedger struct {
	timeoffports.UnwiredLedger
	balances []timeoffports.Balance
}

func (f fakeLedger) Balances(context.Context, timeoffports.DBTX, string, time.Time) ([]timeoffports.Balance, error) {
	return f.balances, nil
}

type env struct {
	svc   *service
	types *fakeTypes
	reads *fakeReads
}

const (
	// The ids are GUIDs: the request validator checks the format of leave_type_id on the route tests.
	typeAnnual = "a1000000-0000-4000-8000-000000000001"
	typeSick   = "a1000000-0000-4000-8000-000000000002"
	typeHaid   = "a1000000-0000-4000-8000-000000000003"
	typeLong   = "a1000000-0000-4000-8000-000000000004"
)

func newEnv(t *testing.T) *env {
	t.Helper()
	types := &fakeTypes{types: map[string]func(time.Time) timeoffports.LeaveType{
		typeAnnual: fixed(timeoffports.LeaveType{ID: typeAnnual, Code: "ANNUAL", Deducts: timeoffports.DeductsAnnual, CountBasis: timeoffports.CountWorkDays, AllowsHalfDay: true, MaxDaysPerRequest: 12}),
		typeSick: fixed(timeoffports.LeaveType{ID: typeSick, Code: "SICK", Deducts: timeoffports.DeductsNone, CountBasis: timeoffports.CountWorkDays,
			AttachmentAllowed: true, AttachmentFromDay: 3, BackdateMaxWorkDays: 3, MaxDaysPerRequest: 14}),
		typeHaid: fixed(timeoffports.LeaveType{ID: typeHaid, Code: "HAID", Gender: "FEMALE", Deducts: timeoffports.DeductsNone, CountBasis: timeoffports.CountWorkDays, MaxDaysPerRequest: 2}),
		typeLong: fixed(timeoffports.LeaveType{ID: typeLong, Code: "MELAHIRKAN", Deducts: timeoffports.DeductsNone, CountBasis: timeoffports.CountCalendarDays, MaxDaysPerRequest: 90}),
	}}
	reads := &fakeReads{
		employee: employeeFacts{ID: "emp", CompanyID: "co", Active: true, Gender: "FEMALE"},
		zone:     time.UTC, deadline: 7, expireDays: 7, open: map[openKey]bool{},
	}
	svc := &service{
		Types: types, Work: fakeWork{kind: plannedwork.KindFixed}, Ledger: fakeLedger{},
		Now:      func() time.Time { return today.Add(10 * time.Hour) },
		readsFor: func(timeoffports.DBTX) validationReads { return reads },
	}
	return &env{svc: svc, types: types, reads: reads}
}

func timeOff(typeID string, start, end time.Time, part store.PermohonanDayPart) formInput {
	f := formInput{EmployeeID: "emp", Kind: store.PermohonanKindTIMEOFF, LeaveTypeID: typeID, StartDate: start, DayPart: part}
	if !end.IsZero() {
		f.EndDate = end
	}
	return f
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error %v, want an AppError with code %s", err, code)
	}
	// A code of the contract (api.md → Error cases) is the code and the status of the error itself: a 409 VALIDATION_ERROR
	// that names it in Details is a different answer (tobp2-r1 s48).
	if want, ok := domainStatus[code]; ok {
		if app.Code != code || app.Status != want.status {
			t.Fatalf("error %d %s (%v), want %d %s", app.Status, app.Code, app.Details, want.status, code)
		}
		return
	}
	if app.Code != code && !hasIssue(app, code) {
		t.Fatalf("error code %s (%v), want %s", app.Code, app.Details, code)
	}
}

func hasIssue(app *httpx.AppError, code string) bool {
	issues, ok := app.Details.([]issue)
	if !ok {
		return false
	}
	for _, i := range issues {
		if i.Code == code {
			return true
		}
	}
	return false
}

// wantExactError checks the status and the code of the error itself, both written by the test. It reads neither the
// domainStatus table of the production code nor the Details of the error.
func wantExactError(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error %v, want an AppError %d %s", err, status, code)
	}
	if app.Status != status || app.Code != code {
		t.Fatalf("error %d %s, want %d %s", app.Status, app.Code, status, code)
	}
}

func wantStatus(t *testing.T, err error, status int) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != status {
		t.Fatalf("error %v, want status %d", err, status)
	}
}

func TestCreateBackdate_AC11_AC12(t *testing.T) {
	cases := []struct {
		name     string
		form     formInput
		onBehalf bool
		reason   string
		code     string
	}{
		{"sick two work days back is accepted", timeOff(typeSick, day(2027, 1, 11), time.Time{}, store.PermohonanDayPartFULL), false, "", ""},
		// Friday 01-08 is 5 calendar days back and exactly 3 work days back (Fri, Mon, Tue): counting by calendar days
		// would refuse it (tobp2-r1 s48).
		{"sick on the Friday before is 3 work days and 5 calendar days back, accepted", timeOff(typeSick, day(2027, 1, 8), time.Time{}, store.PermohonanDayPartFULL), false, "", ""},
		{"sick four work days back is refused", timeOff(typeSick, day(2027, 1, 7), time.Time{}, store.PermohonanDayPartFULL), false, "", CodeBackdateLimit},
		{"annual leave dated yesterday is refused (limit 0)", timeOff(typeAnnual, day(2027, 1, 12), time.Time{}, store.PermohonanDayPartFULL), false, "", CodeBackdateLimit},
		{"HR on behalf passes the limit with a 12 character reason", timeOff(typeAnnual, day(2027, 1, 12), time.Time{}, store.PermohonanDayPartFULL), true, "salah input HR", ""},
		{"HR on behalf with a 5 character reason is refused", timeOff(typeAnnual, day(2027, 1, 12), time.Time{}, store.PermohonanDayPartFULL), true, "lupa!", "VALIDATION_ERROR"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			c.form.OnBehalf, c.form.OnBehalfReason = c.onBehalf, c.reason
			_, err := e.svc.validate(context.Background(), nil, c.form)
			if c.code == "" {
				if err != nil {
					t.Fatalf("want accepted, got %v", err)
				}
				return
			}
			wantCode(t, err, c.code)
		})
	}
}

func TestCreateBackdateTwoVersions_AC33(t *testing.T) {
	// The sick limit is 3 work days until 2027-03-01 and 2 work days after (settings versions read at the submit date).
	e := newEnv(t)
	e.types.types[typeSick] = func(asOf time.Time) timeoffports.LeaveType {
		limit := 3
		if !asOf.Before(day(2027, 3, 1)) {
			limit = 2
		}
		return timeoffports.LeaveType{ID: typeSick, Deducts: timeoffports.DeductsNone, CountBasis: timeoffports.CountWorkDays, BackdateMaxWorkDays: limit, MaxDaysPerRequest: 14}
	}
	run := func(now, start time.Time) error {
		e.svc.Now = func() time.Time { return now.Add(9 * time.Hour) }
		_, err := e.svc.validate(context.Background(), nil, timeOff(typeSick, start, time.Time{}, store.PermohonanDayPartFULL))
		return err
	}
	// 2027-02-26 is a Friday: Mon 02-22 is 4 work days back (22, 23, 24, 25)? No: 3 work days back is Tue 02-23.
	if err := run(day(2027, 2, 26), day(2027, 2, 23)); err != nil {
		t.Fatalf("3 work days back on 2027-02-26: %v", err)
	}
	// 2027-03-02 is a Tuesday: 3 work days back is Thu 2027-02-25 (25, 26, 01).
	wantCode(t, run(day(2027, 3, 2), day(2027, 2, 25)), CodeBackdateLimit)
	if got := e.types.asOf[len(e.types.asOf)-1]; !got.Equal(day(2027, 3, 2)) {
		t.Fatalf("type read as of %s, want the submit date 2027-03-02", got)
	}
}

// AC33, BR12: the first Jakarta placement starts on 2027-03-02, and the sick limit changes on the same day (3 work days
// before, 2 after). At 2027-03-02 00:30 WIB it is still 2027-03-01 in UTC. The business date is 2027-03-02, so the new
// limit applies. A zone read at the UTC date has no placement, gives UTC and the date 2027-03-01, and the old limit
// would accept Thursday 2027-02-25 (tobp2-r1 s45). Preview and submit must agree.
func TestBackdateLocalDateOnFirstPlacementDay_AC33(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	e.reads.zoneOn = func(on time.Time) *time.Location {
		if on.Before(day(2027, 3, 2)) {
			return time.UTC
		}
		return jakarta
	}
	e.types.types[typeSick] = func(asOf time.Time) timeoffports.LeaveType {
		limit := 3
		if !asOf.Before(day(2027, 3, 2)) {
			limit = 2
		}
		return timeoffports.LeaveType{ID: typeSick, Deducts: timeoffports.DeductsNone, CountBasis: timeoffports.CountWorkDays, BackdateMaxWorkDays: limit, MaxDaysPerRequest: 14}
	}
	e.svc.Now = func() time.Time { return time.Date(2027, 3, 1, 17, 30, 0, 0, time.UTC) } // 2027-03-02 00:30 WIB
	form := timeOff(typeSick, day(2027, 2, 25), time.Time{}, store.PermohonanDayPartFULL)

	_, err = e.svc.validate(context.Background(), nil, form)
	wantStatus(t, err, 422)
	wantCode(t, err, CodeBackdateLimit)
	_, err = e.svc.Preview(context.Background(), nil, form)
	wantStatus(t, err, 422)
	wantCode(t, err, CodeBackdateLimit)
	if got := e.types.asOf[len(e.types.asOf)-1]; !got.Equal(day(2027, 3, 2)) {
		t.Fatalf("type read as of %s, want the local date 2027-03-02", got)
	}
}

func TestCreateAttendanceDuplicateOpen_AC9(t *testing.T) {
	e := newEnv(t)
	work := day(2027, 1, 5)
	e.reads.open[openKey{work, attendanceports.RequestForgotClockOut}] = true
	out := time.Date(2027, 1, 5, 10, 35, 0, 0, time.UTC)
	in := time.Date(2027, 1, 5, 1, 0, 0, 0, time.UTC)
	form := func(kind attendanceports.RequestKind) formInput {
		return formInput{EmployeeID: "emp", Kind: store.PermohonanKindATTENDANCE, WorkDate: work, AttendanceKind: kind, ProposedOut: &out, ProposedIn: &in}
	}
	e.svc.Now = func() time.Time { return day(2027, 1, 6).Add(8 * time.Hour) }
	_, err := e.svc.validate(context.Background(), nil, form(attendanceports.RequestForgotClockOut))
	wantCode(t, err, CodeDuplicateRequest)
	if _, err := e.svc.validate(context.Background(), nil, form(attendanceports.RequestForgotClockIn)); err != nil {
		t.Fatalf("FORGOT_CLOCK_IN for the same date: %v", err)
	}
}

func TestCreateAttendanceDeadline_AC10(t *testing.T) {
	e := newEnv(t)
	work := day(2027, 1, 5)
	in := time.Date(2027, 1, 5, 1, 0, 0, 0, time.UTC)
	form := formInput{EmployeeID: "emp", Kind: store.PermohonanKindATTENDANCE, WorkDate: work, AttendanceKind: attendanceports.RequestForgotClockIn, ProposedIn: &in}
	e.svc.Now = func() time.Time { return day(2027, 1, 12).Add(8 * time.Hour) }
	if _, err := e.svc.validate(context.Background(), nil, form); err != nil {
		t.Fatalf("on the 7th day: %v", err)
	}
	e.svc.Now = func() time.Time { return day(2027, 1, 13).Add(8 * time.Hour) }
	_, err := e.svc.validate(context.Background(), nil, form)
	wantCode(t, err, CodeDeadlinePassed)
}

func TestCreateAttendanceTimesPerKind(t *testing.T) {
	e := newEnv(t)
	work := day(2027, 1, 12)
	in := time.Date(2027, 1, 12, 1, 0, 0, 0, time.UTC)
	form := func(kind attendanceports.RequestKind, inT, outT *time.Time, reason string) formInput {
		return formInput{EmployeeID: "emp", Kind: store.PermohonanKindATTENDANCE, WorkDate: work, AttendanceKind: kind, ProposedIn: inT, ProposedOut: outT, Reason: reason}
	}
	_, err := e.svc.validate(context.Background(), nil, form(attendanceports.RequestForgotClockOut, &in, nil, ""))
	wantCode(t, err, "VALIDATION_ERROR")
	_, err = e.svc.validate(context.Background(), nil, form(attendanceports.RequestLateReason, nil, nil, ""))
	wantCode(t, err, "VALIDATION_ERROR")
	if _, err := e.svc.validate(context.Background(), nil, form(attendanceports.RequestLateReason, nil, nil, "macet")); err != nil {
		t.Fatalf("late reason with a text: %v", err)
	}
	early := in.Add(-time.Hour)
	_, err = e.svc.validate(context.Background(), nil, form(attendanceports.RequestDeviceOrNetworkFailure, &in, &early, "x"))
	wantCode(t, err, "VALIDATION_ERROR")
	future := formInput{EmployeeID: "emp", Kind: store.PermohonanKindATTENDANCE, WorkDate: day(2027, 1, 14), AttendanceKind: attendanceports.RequestLateReason, Reason: "x"}
	_, err = e.svc.validate(context.Background(), nil, future)
	wantCode(t, err, "VALIDATION_ERROR")
}

func TestCreateAttachmentRequired_AC13(t *testing.T) {
	e := newEnv(t)
	sick := func(start, end time.Time, files ...attachmentInput) formInput {
		f := timeOff(typeSick, start, end, store.PermohonanDayPartFULL)
		f.Attachments = files
		return f
	}
	got, err := e.svc.validate(context.Background(), nil, sick(day(2027, 1, 13), time.Time{}))
	if err != nil || got.AttachmentRequired {
		t.Fatalf("1 day with no file: required=%v err=%v", got.AttachmentRequired, err)
	}
	// Two days stay below the number 3 (Q1: at most 2 days without a doctor's note). Three days reach it.
	if got, err = e.svc.validate(context.Background(), nil, sick(day(2027, 1, 13), day(2027, 1, 14))); err != nil || got.AttachmentRequired {
		t.Fatalf("2 days with no file: required=%v err=%v", got.AttachmentRequired, err)
	}
	// AC13: the contract says 422 ATTACHMENT_REQUIRED. The status and the code are written here, not read from
	// domainStatus, so a change of that table fails the test (tobp2-r2-r2-s15-F1).
	_, err = e.svc.validate(context.Background(), nil, sick(day(2027, 1, 13), day(2027, 1, 15)))
	wantExactError(t, err, http.StatusUnprocessableEntity, "ATTACHMENT_REQUIRED")

	// Two approved days and one requested day: the chain is 3 (Mon 01-11 and Tue 01-12 approved, Wed 01-13 requested).
	e.reads.approved = []time.Time{day(2027, 1, 11), day(2027, 1, 12)}
	_, err = e.svc.validate(context.Background(), nil, sick(day(2027, 1, 13), time.Time{}))
	wantExactError(t, err, http.StatusUnprocessableEntity, "ATTACHMENT_REQUIRED")

	// One approved day and one requested day make the chain 2: no file yet.
	e.reads.approved = []time.Time{day(2027, 1, 12)}
	if got, err = e.svc.validate(context.Background(), nil, sick(day(2027, 1, 13), time.Time{})); err != nil || got.AttachmentRequired {
		t.Fatalf("chain of 2: required=%v err=%v", got.AttachmentRequired, err)
	}

	// The chain bridges a weekend: Thu 01-07 and Fri 01-08 approved, Mon 01-11 requested. Friday plus Monday alone are 2.
	e.reads.approved = []time.Time{day(2027, 1, 7), day(2027, 1, 8)}
	_, err = e.svc.validate(context.Background(), nil, sick(day(2027, 1, 11), time.Time{}))
	wantExactError(t, err, http.StatusUnprocessableEntity, "ATTACHMENT_REQUIRED")
	e.reads.approved = []time.Time{day(2027, 1, 8)}
	if got, err = e.svc.validate(context.Background(), nil, sick(day(2027, 1, 11), time.Time{})); err != nil || got.AttachmentRequired {
		t.Fatalf("Friday plus Monday: required=%v err=%v", got.AttachmentRequired, err)
	}

	// The later side counts too (BR13 both directions): Wed 01-13 requested, Thu 01-14 and Fri 01-15 approved.
	e.reads.approved = []time.Time{day(2027, 1, 14), day(2027, 1, 15)}
	_, err = e.svc.validate(context.Background(), nil, sick(day(2027, 1, 13), time.Time{}))
	wantExactError(t, err, http.StatusUnprocessableEntity, "ATTACHMENT_REQUIRED")

	// The same request that was refused with ATTACHMENT_REQUIRED passes with a valid PDF. The two approved days stay, so
	// the chain is still 3 and a service that refuses every chain of 3 fails here (tobp2-r2-r2-s15-F2).
	e.reads.approved = []time.Time{day(2027, 1, 11), day(2027, 1, 12)}
	_, err = e.svc.validate(context.Background(), nil, sick(day(2027, 1, 13), time.Time{}))
	wantExactError(t, err, http.StatusUnprocessableEntity, "ATTACHMENT_REQUIRED")

	pdf := attachmentInput{Name: "surat.pdf", ContentType: "application/pdf", Data: append([]byte("%PDF-1.4\n"), make([]byte, 64)...)}
	if got, err := e.svc.validate(context.Background(), nil, sick(day(2027, 1, 13), time.Time{}, pdf)); err != nil || !got.AttachmentRequired {
		t.Fatalf("with a pdf: required=%v err=%v, want a pass with the file required", got.AttachmentRequired, err)
	}
	big := attachmentInput{Name: "besar.pdf", ContentType: "application/pdf", Data: append([]byte("%PDF-1.4\n"), make([]byte, maxAttachmentBytes)...)}
	_, err = e.svc.validate(context.Background(), nil, sick(day(2027, 1, 13), time.Time{}, big))
	wantCode(t, err, CodeFileTooLarge)
	wantStatus(t, err, 413)
	exe := attachmentInput{Name: "a.exe", ContentType: "application/octet-stream", Data: []byte("MZ\x90\x00")}
	_, err = e.svc.validate(context.Background(), nil, sick(day(2027, 1, 13), time.Time{}, exe))
	wantCode(t, err, CodeAttachmentInvalid)
}

func TestCreateAttachmentOptional_AC30(t *testing.T) {
	// Day 1 is still PENDING (no approved date), the threshold is not met for day 2: the file is optional but allowed.
	e := newEnv(t)
	pdf := attachmentInput{Name: "surat.pdf", ContentType: "application/pdf", Data: append([]byte("%PDF-1.4\n"), make([]byte, 64)...)}
	form := timeOff(typeSick, day(2027, 1, 13), time.Time{}, store.PermohonanDayPartFULL)
	got, err := e.svc.validate(context.Background(), nil, form)
	if err != nil || got.AttachmentRequired || !got.AttachmentAllowed {
		t.Fatalf("required=%v allowed=%v err=%v, want false true nil", got.AttachmentRequired, got.AttachmentAllowed, err)
	}
	form.Attachments = []attachmentInput{pdf}
	if _, err := e.svc.validate(context.Background(), nil, form); err != nil {
		t.Fatalf("optional file: %v", err)
	}
	// A type with no document rule refuses a file.
	annual := timeOff(typeAnnual, day(2027, 1, 20), time.Time{}, store.PermohonanDayPartFULL)
	annual.Attachments = []attachmentInput{pdf}
	_, err = e.svc.validate(context.Background(), nil, annual)
	wantCode(t, err, CodeAttachmentInvalid)
}

func TestCreateOverlap_BR15(t *testing.T) {
	e := newEnv(t)
	feb1 := day(2027, 2, 1)
	e.reads.claims = []liveClaim{{Date: feb1, From: 0, To: 2}}
	_, err := e.svc.validate(context.Background(), nil, timeOff(typeSick, day(2027, 1, 29), feb1, store.PermohonanDayPartFULL))
	wantCode(t, err, CodeOverlap)

	// Morning plus afternoon on one date pass; two mornings fail.
	e.reads.claims = []liveClaim{{Date: feb1, From: 0, To: 1}}
	if _, err := e.svc.validate(context.Background(), nil, timeOff(typeAnnual, feb1, time.Time{}, store.PermohonanDayPartAFTERNOON)); err != nil {
		t.Fatalf("afternoon after a morning: %v", err)
	}
	_, err = e.svc.validate(context.Background(), nil, timeOff(typeAnnual, feb1, time.Time{}, store.PermohonanDayPartMORNING))
	wantCode(t, err, CodeOverlap)

	// A DAY_CHANGE on the same date overlaps a time off claim too.
	e.reads.claims = []liveClaim{{Date: day(2027, 3, 10), From: 0, To: 2}}
	_, err = e.svc.validate(context.Background(), nil, formInput{EmployeeID: "emp", Kind: store.PermohonanKindDAYCHANGE, WorkDate: day(2027, 3, 10), ChangeKind: dayChangeOff})
	wantCode(t, err, CodeOverlap)
}

func TestCreateCalendarDays_AC12(t *testing.T) {
	e := newEnv(t)
	got, err := e.svc.validate(context.Background(), nil, timeOff(typeLong, day(2027, 2, 1), day(2027, 2, 10), store.PermohonanDayPartFULL))
	if err != nil {
		t.Fatal(err)
	}
	if got.Units != 20 || len(got.Days) != 10 {
		t.Fatalf("units %d, days %d, want 20 and 10 (weekends count)", got.Units, len(got.Days))
	}
	// A work-day type over Saturday and Sunday has no work day.
	_, err = e.svc.validate(context.Background(), nil, timeOff(typeAnnual, day(2027, 1, 16), day(2027, 1, 17), store.PermohonanDayPartFULL))
	wantCode(t, err, CodeNoWorkDay)
	// The calendar OFF day does not count: Mon 01-18 to Fri 01-22 with Wed 01-20 off is 4 days.
	e.svc.Work = fakeWork{kind: plannedwork.KindFixed, off: map[time.Time]bool{day(2027, 1, 20): true}}
	got, err = e.svc.validate(context.Background(), nil, timeOff(typeAnnual, day(2027, 1, 18), day(2027, 1, 22), store.PermohonanDayPartFULL))
	if err != nil || got.Units != 8 {
		t.Fatalf("units %d err %v, want 8", got.Units, err)
	}
}

func TestCreateHalfDay_AC13(t *testing.T) {
	e := newEnv(t)
	got, err := e.svc.validate(context.Background(), nil, timeOff(typeAnnual, day(2027, 1, 20), time.Time{}, store.PermohonanDayPartMORNING))
	if err != nil || got.Units != 1 || got.Days[0].Part != store.PermohonanDayPartMORNING {
		t.Fatalf("units %d err %v, want 1 half day", got.Units, err)
	}
	_, err = e.svc.validate(context.Background(), nil, timeOff(typeAnnual, day(2027, 1, 20), day(2027, 1, 21), store.PermohonanDayPartMORNING))
	wantCode(t, err, "VALIDATION_ERROR")
	_, err = e.svc.validate(context.Background(), nil, timeOff(typeSick, day(2027, 1, 13), time.Time{}, store.PermohonanDayPartAFTERNOON))
	wantCode(t, err, "VALIDATION_ERROR")
	// A half day on a rest day has no work day.
	_, err = e.svc.validate(context.Background(), nil, timeOff(typeAnnual, day(2027, 1, 16), time.Time{}, store.PermohonanDayPartMORNING))
	wantCode(t, err, CodeNoWorkDay)
}

func TestCreateMaxDaysPerRequest(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.validate(context.Background(), nil, timeOff(typeHaid, day(2027, 1, 18), day(2027, 1, 20), store.PermohonanDayPartFULL))
	wantCode(t, err, "VALIDATION_ERROR")
	if _, err := e.svc.validate(context.Background(), nil, timeOff(typeHaid, day(2027, 1, 18), day(2027, 1, 19), store.PermohonanDayPartFULL)); err != nil {
		t.Fatalf("2 days within the limit: %v", err)
	}
}

func TestCreateGenderRestricted_AC16(t *testing.T) {
	e := newEnv(t)
	form := timeOff(typeHaid, day(2027, 1, 18), time.Time{}, store.PermohonanDayPartFULL)
	if _, err := e.svc.validate(context.Background(), nil, form); err != nil {
		t.Fatalf("female employee: %v", err)
	}
	e.reads.employee.Gender = "MALE"
	_, err := e.svc.validate(context.Background(), nil, form)
	wantCode(t, err, CodeTypeNotAllowed)
	e.reads.employee.Gender = ""
	_, err = e.svc.validate(context.Background(), nil, form)
	wantCode(t, err, CodeTypeNotAllowed)
	_, err = e.svc.validate(context.Background(), nil, timeOff("type-unknown", day(2027, 1, 18), time.Time{}, store.PermohonanDayPartFULL))
	wantCode(t, err, CodeTypeNotAllowed)
}

func TestCreateEmployeeInactive(t *testing.T) {
	e := newEnv(t)
	e.reads.employee.Active = false
	_, err := e.svc.validate(context.Background(), nil, timeOff(typeAnnual, day(2027, 1, 20), time.Time{}, store.PermohonanDayPartFULL))
	wantCode(t, err, CodeEmployeeInactive)
}

func TestDayChangeDateRule_BR19(t *testing.T) {
	e := newEnv(t)
	off := func(d time.Time) formInput {
		return formInput{EmployeeID: "emp", Kind: store.PermohonanKindDAYCHANGE, WorkDate: d, ChangeKind: dayChangeOff}
	}
	_, err := e.svc.validate(context.Background(), nil, off(day(2027, 1, 12)))
	wantCode(t, err, CodeDatePast)
	if _, err := e.svc.validate(context.Background(), nil, off(today)); err != nil {
		t.Fatalf("today: %v", err)
	}
	if _, err := e.svc.validate(context.Background(), nil, off(day(2027, 3, 10))); err != nil {
		t.Fatalf("future date: %v", err)
	}
	custom := func(start, end string) formInput {
		return formInput{EmployeeID: "emp", Kind: store.PermohonanKindDAYCHANGE, WorkDate: day(2027, 3, 10), ChangeKind: dayChangeCustom, CustomStart: start, CustomEnd: end}
	}
	if _, err := e.svc.validate(context.Background(), nil, custom("10:00", "18:00")); err != nil {
		t.Fatalf("custom hours: %v", err)
	}
	if _, err := e.svc.validate(context.Background(), nil, custom("22:00", "06:00")); err != nil {
		t.Fatalf("overnight custom hours: %v", err)
	}
	for _, bad := range [][2]string{{"", "18:00"}, {"10:00", ""}, {"10:00", "10:00"}, {"25:00", "18:00"}} {
		_, err := e.svc.validate(context.Background(), nil, custom(bad[0], bad[1]))
		wantCode(t, err, "VALIDATION_ERROR")
	}
	withTimes := off(day(2027, 3, 10))
	withTimes.CustomStart = "10:00"
	_, err = e.svc.validate(context.Background(), nil, withTimes)
	wantCode(t, err, "VALIDATION_ERROR")

	// A SHIFT employee changes the roster instead.
	e.svc.Work = fakeWork{kind: plannedwork.KindShift}
	_, err = e.svc.validate(context.Background(), nil, off(day(2027, 3, 10)))
	wantCode(t, err, CodePatternNotAllowed)
	// FLEXIBLE may send it.
	e.svc.Work = fakeWork{kind: plannedwork.KindFlexible}
	if _, err := e.svc.validate(context.Background(), nil, off(day(2027, 3, 10))); err != nil {
		t.Fatalf("FLEXIBLE: %v", err)
	}
}

func TestPreviewSameCheckAsSubmit(t *testing.T) {
	// Every failing form gives the same AppError code from Preview and from validate; every good form gives the same
	// count (BR1, flow: the preview and the submit share one check).
	e := newEnv(t)
	e.svc.Ledger = fakeLedger{balances: []timeoffports.Balance{{Bucket: "ANNUAL", Balance: 24, Held: 0, Available: 24}}}
	out := time.Date(2027, 1, 12, 10, 0, 0, 0, time.UTC)
	forms := []formInput{
		timeOff(typeAnnual, day(2027, 1, 20), day(2027, 1, 22), store.PermohonanDayPartFULL),
		timeOff(typeAnnual, day(2027, 1, 12), time.Time{}, store.PermohonanDayPartFULL),
		timeOff(typeSick, day(2027, 1, 13), day(2027, 1, 15), store.PermohonanDayPartFULL),
		{EmployeeID: "emp", Kind: store.PermohonanKindDAYCHANGE, WorkDate: day(2027, 1, 12), ChangeKind: dayChangeOff},
		{EmployeeID: "emp", Kind: store.PermohonanKindDAYCHANGE, WorkDate: day(2027, 3, 10), ChangeKind: dayChangeOff},
		{EmployeeID: "emp", Kind: store.PermohonanKindATTENDANCE, WorkDate: day(2027, 1, 12), AttendanceKind: attendanceports.RequestForgotClockOut, ProposedOut: &out},
		{EmployeeID: "emp", Kind: store.PermohonanKindATTENDANCE, WorkDate: day(2026, 12, 1), AttendanceKind: attendanceports.RequestForgotClockOut, ProposedOut: &out},
	}
	for i, f := range forms {
		checked, vErr := e.svc.validate(context.Background(), nil, f)
		got, pErr := e.svc.Preview(context.Background(), nil, f)
		var missing *httpx.AppError
		if errors.As(vErr, &missing) && missing.Code == CodeAttachmentRequired {
			// The only difference: the preview does not demand the file, it says that the form must ask for it.
			if pErr != nil || !got.AttachmentRequired {
				t.Fatalf("form %d: preview %+v err %v, want attachment_required with no error", i, got, pErr)
			}
			continue
		}
		if (vErr == nil) != (pErr == nil) {
			t.Fatalf("form %d: validate %v, preview %v", i, vErr, pErr)
		}
		if vErr != nil {
			var a, b *httpx.AppError
			if !errors.As(vErr, &a) || !errors.As(pErr, &b) || a.Code != b.Code || a.Status != b.Status {
				t.Fatalf("form %d: validate %v, preview %v", i, vErr, pErr)
			}
			continue
		}
		if got.Units != checked.Units {
			t.Fatalf("form %d: preview units %d, validate %d", i, got.Units, checked.Units)
		}
	}
}

func TestPreviewHoldAndAttachmentFlags(t *testing.T) {
	e := newEnv(t)
	e.svc.Ledger = fakeLedger{balances: []timeoffports.Balance{{Bucket: "ANNUAL", Balance: 4, Held: 2, Available: 2}, {Bucket: "COMPENSATORY", Available: 9}}}
	// 2 available units: one day fits, two days do not. The answer is 200 with hold_ok false (the contract), not an error.
	one, err := e.svc.Preview(context.Background(), nil, timeOff(typeAnnual, day(2027, 1, 20), time.Time{}, store.PermohonanDayPartFULL))
	if err != nil || !one.HoldOk || one.Units != 2 || one.AvailableUnits == nil || *one.AvailableUnits != 2 {
		t.Fatalf("one day: %+v err %v", one, err)
	}
	two, err := e.svc.Preview(context.Background(), nil, timeOff(typeAnnual, day(2027, 1, 20), day(2027, 1, 21), store.PermohonanDayPartFULL))
	if err != nil || two.HoldOk || two.Units != 4 {
		t.Fatalf("two days: %+v err %v", two, err)
	}
	// A type that deducts nothing reads no balance and has no available_units.
	sick, err := e.svc.Preview(context.Background(), nil, timeOff(typeSick, day(2027, 1, 13), time.Time{}, store.PermohonanDayPartFULL))
	if err != nil || !sick.HoldOk || sick.AvailableUnits != nil || sick.AttachmentRequired || !sick.AttachmentAllowed {
		t.Fatalf("sick: %+v err %v", sick, err)
	}
	// Preview of another kind has no units.
	dc, err := e.svc.Preview(context.Background(), nil, formInput{EmployeeID: "emp", Kind: store.PermohonanKindDAYCHANGE, WorkDate: day(2027, 3, 10), ChangeKind: dayChangeOff})
	if err != nil || dc.Units != 0 || dc.AvailableUnits != nil || !dc.HoldOk {
		t.Fatalf("day change: %+v err %v", dc, err)
	}
}

func TestPreviewBalanceFailureIsAnError(t *testing.T) {
	e := newEnv(t)
	e.svc.Ledger = timeoffports.UnwiredLedger{}
	_, err := e.svc.Preview(context.Background(), nil, timeOff(typeAnnual, day(2027, 1, 20), time.Time{}, store.PermohonanDayPartFULL))
	if !errors.Is(err, timeoffports.ErrNotWired) {
		t.Fatalf("error %v, want ErrNotWired (never a silent hold_ok)", err)
	}
}

func TestChainLength(t *testing.T) {
	work := func(d time.Time) bool { return d.Weekday() != time.Saturday && d.Weekday() != time.Sunday }
	approved := map[time.Time]bool{day(2027, 1, 8): true, day(2027, 1, 7): true, day(2027, 1, 14): true, day(2027, 1, 20): true}
	requested := []time.Time{day(2027, 1, 11), day(2027, 1, 12), day(2027, 1, 13)}
	// 07, 08 (before, over the weekend) + 11, 12, 13 + 14 (after) = 6. The 20th does not touch.
	if got, openBefore, openAfter := chainLength(requested, approved, work, 62, 62); got != 6 || openBefore || openAfter {
		t.Fatalf("chain %d (open %v %v), want 6 with both walks closed by a break", got, openBefore, openAfter)
	}
	if got, _, _ := chainLength(requested, map[time.Time]bool{}, work, 62, 62); got != 3 {
		t.Fatalf("chain %d, want 3", got)
	}
	// The read bound stops the walk and reports the side as open: the caller may read more days.
	long := map[time.Time]bool{}
	for d := day(2026, 10, 1); d.Before(day(2027, 1, 11)); d = d.AddDate(0, 0, 1) {
		long[d] = true
	}
	got, openBefore, openAfter := chainLength([]time.Time{day(2027, 1, 11)}, long, work, 5, 5)
	if got > 1+5 || !openBefore || openAfter {
		t.Fatalf("chain %d (open %v %v), want at most 6, open before only (nothing approved after)", got, openBefore, openAfter)
	}
	// Bound 0 walks no day: both sides are open.
	if got, openBefore, openAfter := chainLength(requested, approved, work, 0, 0); got != 3 || !openBefore || !openAfter {
		t.Fatalf("chain %d (open %v %v), want 3 and both open", got, openBefore, openAfter)
	}
}

func TestCheckAttachments(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	jpg := append([]byte("\xff\xd8\xff\xe0"), make([]byte, 32)...)
	pdf := append([]byte("%PDF-1.7\n"), make([]byte, 32)...)
	ok := []attachmentInput{
		{Name: "a.png", ContentType: "image/png", Data: png},
		{Name: "b.jpg", ContentType: "image/jpeg", Data: jpg},
		{Name: "c.pdf", ContentType: "application/pdf", Data: pdf},
	}
	if err := checkAttachments(ok); err != nil {
		t.Fatalf("three good files: %v", err)
	}
	// AB8: a path in the name is refused before anything is stored. Both separators count; cleanAttachmentName would
	// otherwise keep only the base name and hide the abuse (tobp2-r1 s46).
	for _, name := range []string{"folder/bukti.pdf", `folder\bukti.pdf`, "../../etc/c.pdf", `C:\dokumen\x.pdf`} {
		err := checkAttachments([]attachmentInput{{Name: name, ContentType: "application/pdf", Data: pdf}})
		if err == nil {
			t.Fatalf("name %q passed", name)
		}
		wantStatus(t, err, 422)
		wantCode(t, err, CodeAttachmentInvalid)
	}
	if err := checkAttachments(append(ok, ok[0])); err == nil {
		t.Fatal("a 4th file must fail")
	} else {
		wantCode(t, err, CodeAttachmentInvalid)
	}
	// The declared type and the bytes must agree.
	wantCode(t, checkAttachments([]attachmentInput{{Name: "a.pdf", ContentType: "application/pdf", Data: png}}), CodeAttachmentInvalid)
	wantCode(t, checkAttachments([]attachmentInput{{Name: "a.png", ContentType: "image/gif", Data: png}}), CodeAttachmentInvalid)
	wantCode(t, checkAttachments([]attachmentInput{{Name: "a.png", ContentType: "image/png", Data: nil}}), CodeAttachmentInvalid)
	// The size limit is exact: 5 MiB passes, 5 MiB + 1 fails with 413.
	// The limit is written as a number here, not read from maxAttachmentBytes: a rise of the constant must fail this test
	// (Q6: 5 MiB; tobp2-r1 s49).
	const fiveMiB = 5 * 1024 * 1024
	exact := append(append([]byte{}, pdf...), bytes.Repeat([]byte{0}, fiveMiB-len(pdf))...)
	if len(exact) != fiveMiB {
		t.Fatalf("test file has %d bytes, want %d", len(exact), fiveMiB)
	}
	if err := checkAttachments([]attachmentInput{{Name: "x.pdf", ContentType: "application/pdf", Data: exact}}); err != nil {
		t.Fatalf("5 MiB: %v", err)
	}
	err := checkAttachments([]attachmentInput{{Name: "x.pdf", ContentType: "application/pdf", Data: append(exact, 0)}})
	wantCode(t, err, CodeFileTooLarge)
	wantStatus(t, err, 413)
}

func TestCleanAttachmentName(t *testing.T) {
	long := strings.Repeat("a", 300) + ".pdf"
	cases := map[string]string{
		"surat.pdf":         "surat.pdf",
		"../../etc/passwd":  "passwd",
		`C:\dokumen\x.pdf`:  "x.pdf",
		"  ":                "lampiran",
		"a\x00b\nc.pdf":     "abc.pdf",
		"":                  "lampiran",
		"nama dengan spasi": "nama dengan spasi",
	}
	for in, want := range cases {
		if got := cleanAttachmentName(in); got != want {
			t.Errorf("cleanAttachmentName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := cleanAttachmentName(long); len([]rune(got)) != maxAttachmentNameRunes {
		t.Fatalf("long name has %d runes, want %d", len([]rune(got)), maxAttachmentNameRunes)
	}
}

// The clock of a custom-hours day change is "HH:MM" with four ASCII digits. Sscanf alone takes "08:3x" as 08:03 and
// leaves the "x" unread (tobp2-r1 s47).
func TestParseClock(t *testing.T) {
	valid := map[string]int{"00:00": 0, "08:03": 483, "08:30": 510, "23:59": 23*60 + 59}
	for in, want := range valid {
		if got, err := parseClock(in); err != nil || got != want {
			t.Errorf("parseClock(%q) = %d, %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"08:3x", "0x:30", "8:30", "08-30", "24:00", "08:60", "+8:30", "08:-3", " 8:30", "08:30 ", "٠٨:٣٠", ""} {
		if got, err := parseClock(in); err == nil {
			t.Errorf("parseClock(%q) = %d, want an error", in, got)
		}
	}
}

func TestSlotsOverlap(t *testing.T) {
	cases := []struct {
		a, b liveClaim
		want bool
	}{
		{liveClaim{From: 0, To: 2}, liveClaim{From: 0, To: 1}, true},
		{liveClaim{From: 0, To: 1}, liveClaim{From: 1, To: 2}, false},
		{liveClaim{From: 0, To: 1}, liveClaim{From: 0, To: 1}, true},
		{liveClaim{From: 1, To: 2}, liveClaim{From: 0, To: 2}, true},
	}
	for _, c := range cases {
		if got := slotsOverlap(c.a.From, c.a.To, c.b.From, c.b.To); got != c.want {
			t.Errorf("slotsOverlap(%v, %v) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
