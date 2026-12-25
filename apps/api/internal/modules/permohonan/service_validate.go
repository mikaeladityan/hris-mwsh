package permohonan

// The shared validation of a request (plan T44, docs/modules/permohonan/README.md BR1 to BR19). The preview and the
// create service call it, so the form and the submit never disagree. Nothing here writes: a rule that needs a lock
// (the employee lock, the header lock) is checked again by the create task under that lock (D03).
//
// The ports and the reads are fields of the service, so a test replaces them with fakes (T04 allows a fake for a port;
// the SQL reads have their own database test).

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// dbtx is a pool or the transaction of the caller.
type dbtx = dbstore.DBTX

// The values of permohonan_day_change.change_kind.
const (
	dayChangeOff    = "DAY_OFF"
	dayChangeCustom = "CUSTOM_HOURS"
)

// workCalendar is the part of plannedwork.Reader that the validation reads (plan N2, platform ports).
type workCalendar interface {
	PlannedWindows(ctx context.Context, d timeoffports.DBTX, employeeID string, from, to time.Time) ([]plannedwork.Day, error)
	ResolveWork(ctx context.Context, d timeoffports.DBTX, employeeID string, workDate time.Time) (plannedwork.Answer, error)
}

// employeeFacts is what the validation needs of the subject employee of a request. The subject is the employee whose
// day the request changes: the requester, also when HR files it on behalf (flow.md → Approver resolution).
type employeeFacts struct {
	ID        string
	CompanyID string
	Active    bool
	// Gender is "MALE", "FEMALE", or "" when the employee has none (leave data.md rule 8).
	Gender string
}

// liveClaim is a live day claim of the employee with its half-day slot range.
type liveClaim struct {
	Date     time.Time
	From, To int32
}

// validationReads are the database and Settings reads of the validation.
type validationReads interface {
	Employee(ctx context.Context, employeeID string) (employeeFacts, error)
	// WorkZone is the zone of the work location of the employee on the date. It is UTC when the employee has none.
	WorkZone(ctx context.Context, employeeID string, on time.Time) (*time.Location, error)
	// DeadlineDays is the Settings number attendance.request.deadline_days for the employee on the date (BR10).
	DeadlineDays(ctx context.Context, employeeID string, on time.Time) (int, error)
	// ExpireAfterDays is the Settings number permohonan.expire_after_days: the review window after the submit date of a
	// back-dated request (BR18). Only the expire job reads it (plan T49).
	ExpireAfterDays(ctx context.Context, employeeID string, on time.Time) (int, error)
	LiveClaims(ctx context.Context, employeeID string, from, to time.Time) ([]liveClaim, error)
	OpenAttendance(ctx context.Context, employeeID string, workDate time.Time, kind attendanceports.RequestKind) (bool, error)
	ApprovedDates(ctx context.Context, employeeID, leaveTypeID string, from, to time.Time) ([]time.Time, error)
	// ApprovedBounds is the first and the last approved date of the type for the employee. found is false with none.
	ApprovedBounds(ctx context.Context, employeeID, leaveTypeID string) (first, last time.Time, found bool, err error)
}

// service holds the dependencies of the module services. The create, decide, and cancel tasks add their own fields.
type service struct {
	Types  timeoffports.TypeReader
	Ledger timeoffports.Ledger
	Work   workCalendar
	// Placement and Settings feed the default SQL reads.
	Placement settings.PlacementSource
	Settings  *settings.Reader
	// Now is the clock. A test sets a fixed one.
	Now func() time.Time
	// readsFor builds the reads over a pool or a transaction. nil means the SQL reads.
	readsFor func(d dbtx) validationReads

	// The fields below belong to the submit (plan T84).
	Pool    *pgxpool.Pool
	Storage deps.Storage
	// Activity writes the activity log line inside the submit transaction (S02).
	Activity *activity.Writer
	// Managers reads the Atasan of the subject employee. nil means the effective placement (approval.PlacementManagers).
	Managers func(d dbtx) approval.ManagerFunc

	// Applier runs the effect of the last approval (plan T45, T46). nil fails closed: no request is approved without it.
	Applier requestApplier

	// Inbox holds the sources of the approval queue that other modules own (plan T48). nil means the queue shows only
	// the requests of this module.
	Inbox *approvalinbox.Registry
	// Subordinates reads the subordinate tree of a manager on a date. nil means placement.SubordinateTree.
	Subordinates func(ctx context.Context, d placement.DBTX, managerID string, on time.Time) ([]placement.Subordinate, error)
}

func (s *service) reads(d dbtx) validationReads {
	if s.readsFor != nil {
		return s.readsFor(d)
	}
	return newSQLReads(d, s.Placement, s.Settings)
}

// formInput is a request form after the handler read it: the same fields for a preview and a create, own or on behalf.
// A date is at 00:00 UTC; the zero time means "not sent". The handler takes the employee from the token or, for HR,
// from the body, and never takes status, units, approver, or step from the client (AB7, S10).
type formInput struct {
	EmployeeID string
	Kind       store.PermohonanKind

	// TIME_OFF.
	LeaveTypeID string
	StartDate   time.Time
	EndDate     time.Time
	DayPart     store.PermohonanDayPart

	// DAY_CHANGE and ATTENDANCE.
	WorkDate time.Time

	// DAY_CHANGE: ChangeKind is dayChangeOff or dayChangeCustom; the times are "HH:MM".
	ChangeKind  string
	CustomStart string
	CustomEnd   string

	// ATTENDANCE.
	AttendanceKind attendanceports.RequestKind
	ProposedIn     *time.Time
	ProposedOut    *time.Time

	Reason string

	// PreviousRequestID is the rejected request that this one resubmits (BR9). Empty for a first request.
	PreviousRequestID string

	// OnBehalf is true when HR files the request for the employee (BR11).
	OnBehalf       bool
	OnBehalfReason string

	Attachments []attachmentInput
}

// claimDay is one day that a TIME_OFF or DAY_CHANGE request will occupy (BR15).
type claimDay struct {
	Date time.Time
	Part store.PermohonanDayPart
}

// checkedRequest is the result of a passed check. The create task writes it, and the preview reads it.
type checkedRequest struct {
	Form     formInput
	Employee employeeFacts
	// Today is the local business date of the work location. It is the submit date (BR2, BR3).
	Today time.Time
	// Type is the leave type in force on Today. Set for TIME_OFF only; the create task copies it into the snapshot (BR12).
	Type timeoffports.LeaveType
	Days []claimDay
	// Units are half days. Zero for a kind other than TIME_OFF.
	Units              int
	AttachmentRequired bool
	AttachmentAllowed  bool
}

// validate runs every check of a create request, with the presence of a required file included. It writes nothing.
func (s *service) validate(ctx context.Context, d dbtx, f formInput) (checkedRequest, error) {
	checked, err := s.inspect(ctx, d, f)
	if err != nil {
		return checkedRequest{}, err
	}
	if checked.AttachmentRequired && len(f.Attachments) == 0 {
		return checkedRequest{}, domainError(CodeAttachmentRequired, "Lampiran wajib diunggah untuk pengajuan ini")
	}
	return checked, nil
}

// inspect runs every check except the presence of a required file. The preview uses it: the form shows
// attachment_required and asks for the file (BR13, to3-s2-F10). A file that was sent is always checked.
func (s *service) inspect(ctx context.Context, d dbtx, f formInput) (checkedRequest, error) {
	reads := s.reads(d)
	emp, err := reads.Employee(ctx, f.EmployeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return checkedRequest{}, domainError(CodeNotFound, "Karyawan tidak ditemukan")
	}
	if err != nil {
		return checkedRequest{}, fmt.Errorf("permohonan: read employee: %w", err)
	}
	if !emp.Active {
		return checkedRequest{}, domainError(CodeEmployeeInactive, "Karyawan tidak aktif")
	}
	if f.OnBehalf {
		if n := utf8.RuneCountInString(f.OnBehalfReason); n < minOnBehalfReasonRunes || n > maxOnBehalfReasonRunes {
			return checkedRequest{}, errValidation("ON_BEHALF_REASON", "Alasan harus 10 sampai 1.000 karakter", "on_behalf_reason")
		}
	}
	if err := checkAttachments(f.Attachments); err != nil {
		return checkedRequest{}, err
	}

	// The zone comes from the placement in force on the local date, not on the UTC date (BR12, AC33).
	today, err := s.localToday(ctx, d, emp.ID)
	if err != nil {
		return checkedRequest{}, err
	}
	out := checkedRequest{Form: f, Employee: emp, Today: today}

	switch f.Kind {
	case store.PermohonanKindTIMEOFF:
		return s.inspectTimeOff(ctx, d, reads, out)
	case store.PermohonanKindDAYCHANGE:
		return s.inspectDayChange(ctx, d, reads, out)
	case store.PermohonanKindATTENDANCE:
		return s.inspectAttendance(ctx, reads, out)
	default:
		return checkedRequest{}, errValidation("KIND", "Jenis pengajuan tidak dikenal", "kind")
	}
}

func (s *service) inspectTimeOff(ctx context.Context, d dbtx, reads validationReads, c checkedRequest) (checkedRequest, error) {
	f := c.Form
	typ, err := s.Types.Get(ctx, d, f.LeaveTypeID, c.Today)
	if errors.Is(err, timeoffports.ErrLeaveTypeNotFound) {
		return checkedRequest{}, domainError(CodeTypeNotAllowed, "Jenis cuti tidak tersedia")
	}
	if err != nil {
		return checkedRequest{}, fmt.Errorf("permohonan: read leave type: %w", err)
	}
	if typ.Gender != "" && typ.Gender != c.Employee.Gender {
		return checkedRequest{}, domainError(CodeTypeNotAllowed, "Jenis cuti ini tidak tersedia untuk karyawan ini")
	}
	c.Type = typ

	start := dateOnly(f.StartDate)
	end := start
	if !f.EndDate.IsZero() {
		end = dateOnly(f.EndDate)
	}
	if end.Before(start) {
		return checkedRequest{}, errValidation("DATE_RANGE", "Tanggal selesai tidak boleh sebelum tanggal mulai", "end_date")
	}
	if int(end.Sub(start).Hours()/24)+1 > maxRequestDates {
		return checkedRequest{}, errValidation("DATE_RANGE", "Rentang tanggal terlalu panjang", "end_date")
	}
	part := f.DayPart
	if part == "" {
		part = store.PermohonanDayPartFULL
	}
	if part != store.PermohonanDayPartFULL {
		if !start.Equal(end) {
			return checkedRequest{}, errValidation("HALF_DAY_RANGE", "Setengah hari hanya untuk satu tanggal", "day_part")
		}
		if !typ.AllowsHalfDay {
			return checkedRequest{}, errValidation("HALF_DAY_NOT_ALLOWED", "Jenis cuti ini tidak mengizinkan setengah hari", "day_part")
		}
	}

	dates, err := s.countedDates(ctx, d, c.Employee.ID, typ.CountBasis, start, end)
	if err != nil {
		return checkedRequest{}, err
	}
	if len(dates) == 0 {
		return checkedRequest{}, domainError(CodeNoWorkDay, "Rentang tanggal tidak memuat hari kerja")
	}
	if typ.MaxDaysPerRequest > 0 && len(dates) > typ.MaxDaysPerRequest {
		return checkedRequest{}, errValidation("MAX_DAYS_EXCEEDED", "Jumlah hari melebihi batas jenis cuti ini", "end_date")
	}
	for _, day := range dates {
		c.Days = append(c.Days, claimDay{Date: day, Part: part})
	}
	c.Units = 2 * len(dates)
	if part != store.PermohonanDayPartFULL {
		c.Units = 1
	}

	if err := s.checkBackdate(ctx, d, c, start); err != nil {
		return checkedRequest{}, err
	}
	if err := checkOverlap(ctx, reads, c.Employee.ID, c.Days); err != nil {
		return checkedRequest{}, err
	}
	return s.applyAttachmentRule(ctx, d, reads, c, dates)
}

// countedDates is the list of dates that the request counts (leave BR9): the planned work days for WORK_DAYS, every
// date for CALENDAR_DAYS.
func (s *service) countedDates(ctx context.Context, d dbtx, employeeID string, basis timeoffports.CountBasis, start, end time.Time) ([]time.Time, error) {
	if basis == timeoffports.CountCalendarDays {
		var out []time.Time
		for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
			out = append(out, day)
		}
		return out, nil
	}
	planned, err := s.Work.PlannedWindows(ctx, d, employeeID, start, end)
	if err != nil {
		return nil, s.workError(err)
	}
	var out []time.Time
	for _, p := range planned {
		if p.Works() {
			out = append(out, dateOnly(p.Date))
		}
	}
	return out, nil
}

func (s *service) workError(err error) error {
	switch {
	case errors.Is(err, plannedwork.ErrEmployeeNotFound):
		return domainError(CodeNotFound, "Karyawan tidak ditemukan")
	case errors.Is(err, plannedwork.ErrInvalidRange):
		return errValidation("DATE_RANGE", "Rentang tanggal tidak valid", "end_date")
	default:
		return fmt.Errorf("permohonan: read planned work: %w", err)
	}
}

// checkBackdate is BR12: a request that starts in the past may go back at most the limit of the type in work days,
// counted from the start date up to yesterday. HR on behalf passes it with a reason (BR11, checked in inspect).
func (s *service) checkBackdate(ctx context.Context, d dbtx, c checkedRequest, start time.Time) error {
	if !start.Before(c.Today) || c.Form.OnBehalf {
		return nil
	}
	past, err := s.Work.PlannedWindows(ctx, d, c.Employee.ID, start, c.Today.AddDate(0, 0, -1))
	if err != nil {
		return s.workError(err)
	}
	back := 0
	for _, p := range past {
		if p.Works() {
			back++
		}
	}
	if back > c.Type.BackdateMaxWorkDays {
		return domainError(CodeBackdateLimit, "Tanggal mulai melewati batas pengajuan mundur; hubungi HR")
	}
	return nil
}

// checkOverlap is BR15: a live claim of the employee on the same date and half day. The exclusion constraint of
// the table is the authority at write time; this read gives the preview the same answer.
func checkOverlap(ctx context.Context, reads validationReads, employeeID string, days []claimDay) error {
	if len(days) == 0 {
		return nil
	}
	first, last := days[0].Date, days[0].Date
	for _, day := range days {
		if day.Date.Before(first) {
			first = day.Date
		}
		if day.Date.After(last) {
			last = day.Date
		}
	}
	live, err := reads.LiveClaims(ctx, employeeID, first, last)
	if err != nil {
		return fmt.Errorf("permohonan: read live claims: %w", err)
	}
	for _, day := range days {
		from, to := partSlot(string(day.Part))
		for _, claim := range live {
			if claim.Date.Equal(day.Date) && slotsOverlap(from, to, claim.From, claim.To) {
				return domainError(CodeOverlap, "Tanggal ini sudah dipakai pengajuan lain")
			}
		}
	}
	return nil
}

// applyAttachmentRule sets attachment_required and attachment_allowed (BR13, to3-s2-F10). A type with a threshold needs
// a file when the chain of consecutive days of that type, with the approved days on both sides, reaches the number.
func (s *service) applyAttachmentRule(ctx context.Context, d dbtx, reads validationReads, c checkedRequest, dates []time.Time) (checkedRequest, error) {
	typ := c.Type
	required := typ.AttachmentRequired
	if !required && typ.AttachmentFromDay > 0 {
		chain, err := s.consecutiveDays(ctx, d, reads, c.Employee.ID, typ.ID, dates, typ.AttachmentFromDay)
		if err != nil {
			return checkedRequest{}, err
		}
		required = chain >= typ.AttachmentFromDay
	}
	c.AttachmentRequired = required
	c.AttachmentAllowed = typ.AttachmentAllowed || required
	if !c.AttachmentAllowed && len(c.Form.Attachments) > 0 {
		return checkedRequest{}, domainError(CodeAttachmentInvalid, "Jenis cuti ini tidak menerima lampiran")
	}
	return c, nil
}

// consecutiveDays measures the chain of BR13: the requested days plus the approved days of the same type that touch
// them before the first day and after the last day. A day that is not a work day does not break the chain. The read
// goes one range of chainReadDays at a time on each side that is still open, and stops when the chain reaches need
// (the Settings number), at a work day without an approved claim, or when the read passed the first or the last approved
// date of the type (the claim bounds). No fixed span cuts a chain short: a chain over a long run of days off is still
// counted (tobp2-r2-r2-s14-F1). The result is exact up to need: a result at or above need means the chain is long enough.
func (s *service) consecutiveDays(ctx context.Context, d dbtx, reads validationReads, employeeID, typeID string, dates []time.Time, need int) (int, error) {
	if len(dates) >= need {
		return len(dates), nil
	}
	first, last := dates[0], dates[len(dates)-1]
	earliest, latest, found, err := reads.ApprovedBounds(ctx, employeeID, typeID)
	if err != nil {
		return 0, fmt.Errorf("permohonan: read approved bounds: %w", err)
	}
	if !found {
		return len(dates), nil
	}
	approved := map[time.Time]bool{}
	works := map[time.Time]bool{}
	readRange := func(from, to time.Time) error {
		days, err := reads.ApprovedDates(ctx, employeeID, typeID, from, to)
		if err != nil {
			return fmt.Errorf("permohonan: read approved days: %w", err)
		}
		for _, day := range days {
			approved[dateOnly(day)] = true
		}
		planned, err := s.Work.PlannedWindows(ctx, d, employeeID, from, to)
		if err != nil {
			return s.workError(err)
		}
		for _, p := range planned {
			works[dateOnly(p.Date)] = p.Works()
		}
		return nil
	}
	isWork := func(day time.Time) bool { return works[day] }

	before, after := 0, 0 // calendar days read before the first day and after the last day
	for {
		// A bound of 0 walks no day, so the first pass reports both sides open.
		n, openBefore, openAfter := chainLength(dates, approved, isWork, before, after)
		// A side is open only while an approved date lies beyond what the read covered on that side.
		openBefore = openBefore && !earliest.After(first.AddDate(0, 0, -before-1))
		openAfter = openAfter && !latest.Before(last.AddDate(0, 0, after+1))
		if n >= need || (!openBefore && !openAfter) {
			return n, nil
		}
		if openBefore {
			if err := readRange(first.AddDate(0, 0, -before-chainReadDays), first.AddDate(0, 0, -before-1)); err != nil {
				return 0, err
			}
			before += chainReadDays
		}
		if openAfter {
			if err := readRange(last.AddDate(0, 0, after+1), last.AddDate(0, 0, after+chainReadDays)); err != nil {
				return 0, err
			}
			after += chainReadDays
		}
	}
}

func (s *service) inspectDayChange(ctx context.Context, d dbtx, reads validationReads, c checkedRequest) (checkedRequest, error) {
	f := c.Form
	workDate := dateOnly(f.WorkDate)
	if workDate.Before(c.Today) {
		return checkedRequest{}, domainError(CodeDatePast, "Tanggal perubahan hari tidak boleh sebelum hari ini")
	}
	switch f.ChangeKind {
	case dayChangeOff:
		if f.CustomStart != "" || f.CustomEnd != "" {
			return checkedRequest{}, errValidation("CUSTOM_HOURS", "Libur tidak memakai jam kerja", "custom_start")
		}
	case dayChangeCustom:
		start, errStart := parseClock(f.CustomStart)
		end, errEnd := parseClock(f.CustomEnd)
		if errStart != nil || errEnd != nil || start == end {
			return checkedRequest{}, errValidation("CUSTOM_HOURS", "Jam mulai dan jam selesai harus diisi dan berbeda", "custom_start")
		}
	default:
		return checkedRequest{}, errValidation("CHANGE_KIND", "Jenis perubahan hari tidak dikenal", "change_kind")
	}

	answer, err := s.Work.ResolveWork(ctx, d, c.Employee.ID, workDate)
	if err != nil {
		return checkedRequest{}, s.workError(err)
	}
	if answer.Kind != plannedwork.KindFixed && answer.Kind != plannedwork.KindFlexible {
		return checkedRequest{}, domainError(CodePatternNotAllowed, "Perubahan hari hanya untuk jadwal tetap atau fleksibel; ubah roster untuk jadwal shift")
	}
	c.Days = []claimDay{{Date: workDate, Part: store.PermohonanDayPartFULL}}
	if err := checkOverlap(ctx, reads, c.Employee.ID, c.Days); err != nil {
		return checkedRequest{}, err
	}
	return c, nil
}

func (s *service) inspectAttendance(ctx context.Context, reads validationReads, c checkedRequest) (checkedRequest, error) {
	f := c.Form
	if f.ChangeKind != "" || f.LeaveTypeID != "" {
		return checkedRequest{}, errValidation("KIND_FIELDS", "Isian tidak sesuai jenis pengajuan", "kind")
	}
	if !attendanceKindFromForm(f.AttendanceKind) {
		return checkedRequest{}, errValidation("ATTENDANCE_KIND", "Jenis koreksi absensi tidak dikenal", "attendance_kind")
	}
	workDate := dateOnly(f.WorkDate)
	if workDate.After(c.Today) {
		return checkedRequest{}, errValidation("WORK_DATE", "Tanggal kerja tidak boleh setelah hari ini", "work_date")
	}
	if err := checkAttendanceTimes(f); err != nil {
		return checkedRequest{}, err
	}

	deadline, err := reads.DeadlineDays(ctx, c.Employee.ID, c.Today)
	if err != nil {
		return checkedRequest{}, fmt.Errorf("permohonan: read attendance deadline: %w", err)
	}
	if c.Today.After(workDate.AddDate(0, 0, deadline)) {
		return checkedRequest{}, domainError(CodeDeadlinePassed, "Batas waktu pengajuan koreksi absensi sudah lewat; hubungi HR")
	}
	open, err := reads.OpenAttendance(ctx, c.Employee.ID, workDate, f.AttendanceKind)
	if err != nil {
		return checkedRequest{}, fmt.Errorf("permohonan: read open attendance request: %w", err)
	}
	if open {
		return checkedRequest{}, domainError(CodeDuplicateRequest, "Sudah ada pengajuan terbuka untuk tanggal dan jenis ini")
	}
	return c, nil
}

// attendanceKindFromForm is true for a kind that an employee may send. OUT_OF_ZONE_REVIEW is opened by attendance
// itself inside the punch transaction (attendance BR10), so no form sends it.
func attendanceKindFromForm(kind attendanceports.RequestKind) bool {
	for _, k := range attendanceports.RequestKinds() {
		if k == kind {
			return kind != attendanceports.RequestOutOfZoneReview
		}
	}
	return false
}

// checkAttendanceTimes checks the proposed times that each kind needs. The schema only checks the shape.
func checkAttendanceTimes(f formInput) error {
	switch f.AttendanceKind {
	case attendanceports.RequestForgotClockIn:
		if f.ProposedIn == nil {
			return errValidation("PROPOSED_IN", "Jam masuk usulan wajib diisi", "proposed_in")
		}
	case attendanceports.RequestForgotClockOut:
		if f.ProposedOut == nil {
			return errValidation("PROPOSED_OUT", "Jam pulang usulan wajib diisi", "proposed_out")
		}
	case attendanceports.RequestDeviceOrNetworkFailure:
		if f.ProposedIn == nil && f.ProposedOut == nil {
			return errValidation("PROPOSED_TIME", "Isi jam masuk atau jam pulang usulan", "proposed_in")
		}
	case attendanceports.RequestLateReason, attendanceports.RequestEarlyLeaveReason:
		if f.Reason == "" {
			return errValidation("REASON", "Alasan wajib diisi", "reason")
		}
	}
	if f.ProposedIn != nil && f.ProposedOut != nil && !f.ProposedOut.After(*f.ProposedIn) {
		return errValidation("PROPOSED_TIME", "Jam pulang harus setelah jam masuk", "proposed_out")
	}
	return nil
}
