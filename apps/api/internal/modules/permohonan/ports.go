package permohonan

// The ports that permohonan implements for other modules (plan T85; flow.md → Jobs and cross-module calls):
//   - timeoffports.TimeOffReader: the approved time off of a batch of employee and date pairs (attendance, schedule,
//     overtime read it).
//   - attendanceports.RequestOpener: opens the OUT_OF_ZONE_REVIEW request inside the punch transaction of attendance.
//   - attendanceports.OpenRequestReader: tells which punches have an open request (the retention job skips them, BR25).
//
// internal/app binds them (plan T66). Each one reads the tables of its own module, so no module imports another (A03).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// Ports are the implementations that permohonan offers to the other modules.
type Ports struct {
	TimeOff      timeoffports.TimeOffReader
	Opener       attendanceports.RequestOpener
	OpenRequests attendanceports.OpenRequestReader
}

// NewPorts builds the three port implementations. The opener shares the services of the routes, so it plans the steps
// with the same workflow, Atasan reader, and clock.
func NewPorts(d deps.Deps, services Services) Ports {
	if err := services.validate(); err != nil {
		panic(err)
	}
	return Ports{
		TimeOff:      timeOffReader{},
		Opener:       requestOpener{svc: newService(d, services)},
		OpenRequests: openRequestReader{},
	}
}

var (
	_ timeoffports.TimeOffReader        = timeOffReader{}
	_ attendanceports.RequestOpener     = requestOpener{}
	_ attendanceports.OpenRequestReader = openRequestReader{}
)

// timeOffReader implements timeoffports.TimeOffReader over permohonan_day_claims.
type timeOffReader struct{}

// TimeOffForDates answers the live claims of APPROVED TIME_OFF requests in one statement. A PENDING request answers
// nothing, so it never excuses a day (BR14, AC14). A pair with no claim is absent from the map. Two half-day claims on
// one date give two entries.
func (timeOffReader) TimeOffForDates(ctx context.Context, d timeoffports.DBTX, pairs []timeoffports.EmployeeDate) (map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim, error) {
	if len(pairs) == 0 {
		return map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{}, nil
	}
	// Two parallel arrays: element i of each one is one distinct asked pair, so the statement reads no other combination.
	type key struct {
		employee string
		date     string
	}
	seen := map[key]bool{}
	var employees []string
	var dates []pgtype.Date
	for _, p := range pairs {
		day := dateOnly(p.Date)
		k := key{p.EmployeeID, day.Format("2006-01-02")}
		if seen[k] {
			continue
		}
		seen[k] = true
		employees = append(employees, p.EmployeeID)
		dates = append(dates, pgDate(day))
	}
	rows, err := store.New(d).ReadTimeOffForDates(ctx, store.ReadTimeOffForDatesParams{EmployeeIds: employees, WorkDates: dates})
	if err != nil {
		return nil, fmt.Errorf("permohonan: read time off for dates: %w", err)
	}
	return groupClaims(rows, pairs)
}

// groupClaims keys the rows by the pair as the caller sent it. The statement reads only the asked pairs; the lookup
// below still drops a row of a pair that nobody asked for. A pair sent twice keeps one claim list.
func groupClaims(rows []store.ReadTimeOffForDatesRow, pairs []timeoffports.EmployeeDate) (map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim, error) {
	type key struct {
		employee string
		date     string
	}
	asked := make(map[key][]timeoffports.EmployeeDate, len(pairs))
	for _, p := range pairs {
		k := key{p.EmployeeID, dateOnly(p.Date).Format("2006-01-02")}
		if !slices.Contains(asked[k], p) {
			asked[k] = append(asked[k], p)
		}
	}
	out := map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{}
	for _, row := range rows {
		originals := asked[key{row.EmployeeID, dateOnly(row.WorkDate.Time).Format("2006-01-02")}]
		if len(originals) == 0 {
			continue
		}
		slot, err := slotOf(row.SlotFrom, row.SlotTo)
		if err != nil {
			return nil, err
		}
		claim := timeoffports.TimeOffClaim{TypeCode: row.TypeCode, TypeName: row.TypeName, Slot: slot, ExcusesAttendance: row.ExcusesAttendance}
		for _, p := range originals {
			out[p] = append(out[p], claim)
		}
	}
	return out, nil
}

// slotOf maps the bounds of a day claim slot to the slot of the port: [0,2) FULL, [0,1) MORNING, [1,2) AFTERNOON.
func slotOf(from, to int32) (timeoffports.Slot, error) {
	switch {
	case from == 0 && to == halfDaySlotEnd:
		return timeoffports.SlotFull, nil
	case from == 0 && to == 1:
		return timeoffports.SlotMorning, nil
	case from == 1 && to == halfDaySlotEnd:
		return timeoffports.SlotAfternoon, nil
	default:
		return "", fmt.Errorf("permohonan: day claim slot [%d,%d) is not a known slot", from, to)
	}
}

// openRequestReader implements attendanceports.OpenRequestReader over permohonan_attendance.
type openRequestReader struct{}

// OpenRequestPunchIDs returns the subset of punchIDs that an open ATTENDANCE request names (BR25).
func (openRequestReader) OpenRequestPunchIDs(ctx context.Context, d attendanceports.DBTX, punchIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(punchIDs) == 0 {
		return out, nil
	}
	ids, err := store.New(d).ListOpenAttendancePunchIDs(ctx, punchIDs)
	if err != nil {
		return nil, fmt.Errorf("permohonan: list open request punches: %w", err)
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// requestOpener implements attendanceports.RequestOpener.
type requestOpener struct {
	svc *service
}

// zoneReviewKeyPrefix starts the create key of an opened request. The key is unique per punch, so a punch opens at most
// one request even if the caller ran twice.
const zoneReviewKeyPrefix = "zone-review:"

// OpenRequest creates the ATTENDANCE request of kind OUT_OF_ZONE_REVIEW for a punch, inside the punch transaction of
// attendance. The creator is the account of the employee, and the workflow is the process permohonan.attendance. The
// request exists exactly when the punch commits. It returns "" when BR10 already has an open request for the same
// employee, date, and kind: that request stays the one that HR reviews, and the punch keeps its OUT_OF_ZONE flag.
//
// A failure returns an error, so the punch rolls back. A missing workflow is such a failure: a silent skip would leave
// an out-of-zone punch with no review.
func (o requestOpener) OpenRequest(ctx context.Context, tx attendanceports.DBTX, in attendanceports.OpenRequestInput) (string, error) {
	if in.Kind != attendanceports.RequestOutOfZoneReview {
		return "", fmt.Errorf("permohonan: the opener supports only %s, got %s", attendanceports.RequestOutOfZoneReview, in.Kind)
	}
	q := store.New(tx)

	punch, err := q.GetPunchWorkDate(ctx, store.GetPunchWorkDateParams{PunchID: in.PunchID, EmployeeID: in.EmployeeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("permohonan: punch %s of employee %s not found", in.PunchID, in.EmployeeID)
	}
	if err != nil {
		return "", fmt.Errorf("permohonan: read punch work date: %w", err)
	}
	workDate := dateOnly(punch.WorkDate.Time)

	// No employee lock: the punch transaction already holds the attendance lock, and the permohonan employee lock would
	// reverse the lock order of a submit (D03). The partial unique index of BR10 is the guard. A read first skips the
	// common case; a race ends in the unique violation, which a savepoint turns into "the open request stays".
	open, err := o.svc.reads(tx).OpenAttendance(ctx, in.EmployeeID, workDate, in.Kind)
	if err != nil {
		return "", fmt.Errorf("permohonan: read open attendance request: %w", err)
	}
	if open {
		return "", nil
	}
	beginner, ok := tx.(interface {
		Begin(context.Context) (pgx.Tx, error)
	})
	if !ok {
		return "", errors.New("permohonan: the punch transaction cannot open a savepoint")
	}
	sp, err := beginner.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("permohonan: open savepoint: %w", err)
	}
	id, err := o.open(ctx, sp, in, workDate, int16(punch.OccurrenceNo)) //nolint:gosec // occurrence_no is 1 to 3 (CHECK)
	if err != nil {
		// A failed rollback leaves the punch transaction broken: pass it on, also for the BR10 duplicate
		// (tobp2-r2-r2-s2-F1).
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return "", fmt.Errorf("permohonan: roll back savepoint: %w (after: %w)", rbErr, err)
		}
		if isUniqueViolation(err, constraintAttendanceOpen) {
			return "", nil
		}
		return "", err
	}
	if err := sp.Commit(ctx); err != nil {
		return "", fmt.Errorf("permohonan: release savepoint: %w", err)
	}
	return id, nil
}

// open writes the request, its detail, steps, notice, and activity line inside the savepoint of OpenRequest.
func (o requestOpener) open(ctx context.Context, tx dbtx, in attendanceports.OpenRequestInput, workDate time.Time, occurrenceNo int16) (string, error) {
	s := o.svc
	q := store.New(tx)
	reads := s.reads(tx)

	emp, err := reads.Employee(ctx, in.EmployeeID)
	if err != nil {
		return "", fmt.Errorf("permohonan: read employee: %w", err)
	}
	account, err := q.GetEmployeeAccount(ctx, in.EmployeeID)
	if err != nil {
		return "", fmt.Errorf("permohonan: read employee account: %w", err)
	}
	if !account.AccountID.Valid {
		return "", fmt.Errorf("permohonan: employee %s has no account", in.EmployeeID)
	}
	now := s.Now().UTC()
	today, err := s.localToday(ctx, tx, emp.ID)
	if err != nil {
		return "", err
	}
	checked := checkedRequest{
		Form: formInput{
			EmployeeID: emp.ID, Kind: store.PermohonanKindATTENDANCE, WorkDate: workDate, AttendanceKind: in.Kind,
		},
		Employee: emp, Today: today,
	}

	wf, err := approval.EffectiveWorkflow(ctx, tx, processAttendance, &emp.CompanyID, checked.Today)
	if err != nil {
		return "", fmt.Errorf("permohonan: read workflow %s: %w", processAttendance, err)
	}
	plan, err := s.planSteps(ctx, tx, wf, checked, emp.ID)
	if err != nil {
		return "", err
	}
	current, ok := firstWaiting(plan)
	if !ok {
		return "", errors.New("permohonan: the plan has no waiting step")
	}

	create := createInput{Form: checked.Form, CreatorAccountID: account.AccountID.String, IdempotencyKey: zoneReviewKeyPrefix + in.PunchID}
	header, err := s.insertHeader(ctx, q, create, requestHash(checked.Form), checked, wf.VersionID, current.Order)
	if err != nil {
		return "", err
	}
	if _, err := q.InsertAttendance(ctx, store.InsertAttendanceParams{
		RequestID: header.ID, EmployeeID: header.EmployeeID, WorkDate: pgDate(workDate), OccurrenceNo: occurrenceNo,
		AttendanceKind: store.AttendanceRequestKindOUTOFZONEREVIEW, PunchID: db.TextOrNull(in.PunchID),
	}); err != nil {
		return "", fmt.Errorf("permohonan: insert zone review detail: %w", err)
	}
	if err := insertSteps(ctx, q, header.ID, plan, current, now); err != nil {
		return "", err
	}
	if err := s.notifyFirstApprover(ctx, tx, header, current, account.FullName, []string{account.AccountID.String}); err != nil {
		return "", err
	}
	if err := s.Activity.LogTx(ctx, tx, activity.Create, submitDescription(header, account.FullName, false)); err != nil {
		return "", err
	}
	return header.ID, nil
}
