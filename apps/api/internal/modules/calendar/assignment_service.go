package calendar

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// assignmentUpcoming is the status of a new link: its start date is after today at the location.
const assignmentUpcoming = "UPCOMING"

// Assignment is the link of one location to a calendar for the period [StartDate, EndDate). A nil EndDate is open.
type Assignment struct {
	ID           string
	LocationID   string
	LocationName string
	TimeZone     string
	StartDate    time.Time
	EndDate      *time.Time
	// Status is ACTIVE, UPCOMING, or CLOSED on the business date.
	Status string
}

// AssignmentInput is the body of a link (api.md endpoint 7).
type AssignmentInput struct {
	CalendarID string
	LocationID string
	StartDate  time.Time
}

// CreateAssignment links a location to a calendar from a start date (BR11). The new period has no end. The open
// period of the location that covers the start date ends on the start date, in the same transaction.
//
// The calendar row is read `FOR SHARE` first (BR19): a deactivation holds the row `FOR UPDATE`, so the two cannot
// both pass their checks. The company of the location and the company of the calendar must be the same: the
// composite foreign keys guard it in the database, and the service answers 422 before the insert. The start date
// must come after the business date of the location in its own time zone (AC21). A period that overlaps another
// period of the location answers 409 ASSIGNMENT_OVERLAP (the EXCLUDE constraint, D03).
func (s *Service) CreateAssignment(ctx context.Context, in AssignmentInput) (Assignment, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Assignment{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return Assignment{}, err
	}
	start := civilDate(in.StartDate)

	var out Assignment
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		cal, err := q.LockCalendarForShare(ctx, in.CalendarID)
		if isNoRows(err) || (err == nil && !scope.Allows(cal.CompanyID)) {
			return notFoundCalendar()
		}
		if err != nil {
			return err
		}
		loc, err := q.GetLocationRow(ctx, in.LocationID)
		if isNoRows(err) || (err == nil && !scope.Allows(loc.CompanyID)) {
			return notFoundLocation()
		}
		if err != nil {
			return err
		}
		if loc.CompanyID != cal.CompanyID {
			return httpx.Validation("Lokasi dan kalender harus berasal dari perusahaan yang sama", nil)
		}
		if !cal.Active {
			return httpx.Validation("Kalender tidak aktif dan tidak dapat ditautkan ke lokasi", nil)
		}
		zone, err := time.LoadLocation(loc.TimeZone)
		if err != nil {
			return fmt.Errorf("location %s has an unknown time zone %q: %w", loc.ID, loc.TimeZone, err)
		}
		localToday := civilDate(s.now().In(zone))
		if !start.After(localToday) {
			return httpx.Validation("Tanggal mulai harus setelah tanggal hari ini di lokasi", nil)
		}

		if _, err := q.CloseOpenAssignmentAt(ctx, store.CloseOpenAssignmentAtParams{StartDate: dateArg(start), LocationID: loc.ID}); err != nil {
			return err
		}
		row, err := q.InsertAssignment(ctx, store.InsertAssignmentParams{
			LocationID: loc.ID, CalendarID: cal.ID, CompanyID: cal.CompanyID, StartDate: dateArg(start), CreatedBy: user.ID,
		})
		if db.ErrorCode(err) == pgExclusionViolate && pgConstraint(err) == constraintAssignOverlap {
			return httpx.Conflict("Periode tautan bertabrakan dengan tautan lain dari lokasi ini", codeAssignOverlap, nil)
		}
		if err != nil {
			return err
		}
		out = Assignment{
			ID: row.ID, LocationID: row.LocationID, LocationName: loc.Name, TimeZone: loc.TimeZone,
			StartDate: dayOf(row.StartDate), Status: assignmentUpcoming,
		}
		desc := fmt.Sprintf("Calendar %q linked to location %q from %s", cal.Name, loc.Name, start.Format(time.DateOnly))
		return s.activity.LogTx(ctx, tx, activity.Create, desc)
	})
	return out, err
}

// ListAssignments returns the assignments of a calendar, the newest start first, with their status on the business
// date (api.md endpoint 6).
func (s *Service) ListAssignments(ctx context.Context, calendarID string) ([]Assignment, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return nil, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return nil, err
	}
	q := store.New(s.pool)
	cal, err := q.GetCalendarRow(ctx, calendarID)
	if isNoRows(err) || (err == nil && !scope.Allows(cal.CompanyID)) {
		return nil, notFoundCalendar()
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.ListAssignmentsOfCalendar(ctx, store.ListAssignmentsOfCalendarParams{CalendarID: calendarID, Today: dateArg(s.businessToday())})
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, len(rows))
	for i, r := range rows {
		a := Assignment{
			ID: r.ID, LocationID: r.LocationID, LocationName: r.LocationName, TimeZone: r.LocationTimeZone,
			StartDate: dayOf(r.StartDate), Status: r.Status,
		}
		if r.EndDate.Valid {
			end := dayOf(r.EndDate)
			a.EndDate = &end
		}
		out[i] = a
	}
	return out, nil
}
