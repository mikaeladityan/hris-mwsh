package me

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

const (
	scheduleDays    = 14
	scheduleMaxAway = 60
)

func dateValue(t time.Time) openapi_types.Date { return openapi_types.Date{Time: t} }

func textPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func idList(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// toPlannedWork maps an answer of the reader to the wire shape (BR19, BR47). A field that does not apply is null.
func toPlannedWork(a plannedwork.Answer) contract.SchedulePlannedWork {
	out := contract.SchedulePlannedWork{
		Status: contract.SchedulePlanStatus(a.Status), WorkDate: dateValue(a.WorkDate), HolidayWork: a.HolidayWork,
		AssignmentId: textPtr(a.AssignmentID), PatternVersionId: textPtr(a.PatternVersionID), RosterEntryId: textPtr(a.RosterEntryID),
		RosterId: textPtr(a.RosterID), ArrangementItemId: textPtr(a.ArrangementItemID), TimeZone: textPtr(a.TimeZone),
		LocalStart: textPtr(a.LocalStart), LocalEnd: textPtr(a.LocalEnd), StartWindowEarliest: textPtr(a.EarliestStart),
		StartWindowLatest: textPtr(a.LatestStart), BreakMinutes: a.BreakMinutes, BreakPaid: a.BreakPaid, PlannedMinutes: a.PlannedMinutes,
		RequiredMinutes: a.RequiredMinutes, RevisionNo: a.RevisionNo, CycleWeek: a.CycleWeek,
		CalendarEntryIds: idList(a.CalendarEntryIDs), SettingsVersionIds: idList(a.SettingsVersionIDs),
	}
	if a.Reason != plannedwork.ReasonNone {
		reason := contract.SchedulePlanReason(a.Reason)
		out.Reason = &reason
	}
	if a.Kind != plannedwork.KindNone {
		kind := contract.SchedulePatternType(a.Kind)
		out.PatternType = &kind
	}
	if a.OccurrenceNo > 0 {
		out.OccurrenceNo = &a.OccurrenceNo
	}
	if !a.StartsAt.IsZero() {
		starts, ends := jsontime.Time(a.StartsAt), jsontime.Time(a.EndsAt)
		out.StartsAt, out.EndsAt = &starts, &ends
	}
	if a.WorkMode != plannedwork.WorkModeNone {
		mode := contract.ScheduleWorkMode(a.WorkMode)
		out.WorkMode = &mode
	}
	if a.WorkModeSource != plannedwork.SourceNone {
		source := contract.ScheduleWorkModeSource(a.WorkModeSource)
		out.WorkModeSource = &source
	}
	if a.WfaAreaID != "" {
		out.WfaArea = &contract.ScheduleNamedRef{Id: a.WfaAreaID, Name: a.WfaAreaName}
	}
	return out
}

func toCalendarDay(day time.Time, c plannedwork.CalendarDay) contract.ScheduleCalendarDay {
	return contract.ScheduleCalendarDay{
		CalendarEntryId: c.EntryID, Effect: contract.ScheduleCalendarEffect(c.Effect), WorkDate: dateValue(day),
		WorkFrom: textPtr(c.WorkFrom), WorkUntil: textPtr(c.WorkUntil),
	}
}

// getSchedule answers the planned work of the employee of the token account for 14 days from `from` (BR22). The
// account is the only input: no employee id exists on the route (AB10). The reader counts only APPROVED and LOCKED
// rosters. An account without an employee gets an empty list.
func (s *service) getSchedule(ctx context.Context, accountID string, from time.Time) (contract.ResponseMeSchedule, error) {
	out := contract.ResponseMeSchedule{From: dateValue(from), Days: []contract.ResponseMeScheduleDay{}}
	employeeID, err := s.q().GetOwnEmployeeID(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("me: read own employee: %w", err)
	}
	answers := make([]plannedwork.Answer, 0, scheduleDays)
	var rosterIDs []string
	for i := range scheduleDays {
		day := from.AddDate(0, 0, i)
		a, err := s.planned.ResolveWork(ctx, s.pool, employeeID, day)
		if errors.Is(err, plannedwork.ErrEmployeeNotFound) {
			// No effective placement on the date: no plan can match (BR6).
			a = plannedwork.Answer{WorkDate: day, Status: plannedwork.StatusNoScheduleMatch, Reason: plannedwork.ReasonNoAssignment}
		} else if err != nil {
			return out, fmt.Errorf("me: read planned work: %w", err)
		}
		answers = append(answers, a)
		if a.RosterID != "" {
			rosterIDs = append(rosterIDs, a.RosterID)
		}
	}
	statuses := map[string]string{}
	if len(rosterIDs) > 0 {
		rows, err := s.q().ListRosterStatuses(ctx, rosterIDs)
		if err != nil {
			return out, fmt.Errorf("me: read roster statuses: %w", err)
		}
		for _, r := range rows {
			statuses[r.ID] = r.Status
		}
	}
	for _, a := range answers {
		day := contract.ResponseMeScheduleDay{Planned: toPlannedWork(a), CalendarDays: []contract.ScheduleCalendarDay{}}
		occurrences := []contract.SchedulePlannedWork{day.Planned}
		if len(a.Occurrences) > 0 {
			occurrences = occurrences[:0]
			for _, o := range a.Occurrences {
				occurrences = append(occurrences, toPlannedWork(o))
			}
		}
		day.Occurrences = &occurrences
		if status, ok := statuses[a.RosterID]; ok {
			st := contract.ScheduleRosterStatus(status)
			day.RosterStatus = &st
		}
		entries, err := s.calendarOf(ctx, employeeID, a.WorkDate)
		if err != nil {
			return out, err
		}
		for _, c := range entries {
			day.CalendarDays = append(day.CalendarDays, toCalendarDay(a.WorkDate, c))
		}
		out.Days = append(out.Days, day)
	}
	return out, nil
}

// calendarOf lists the calendar entries that cover the date at the effective placement of the employee.
func (s *service) calendarOf(ctx context.Context, employeeID string, day time.Time) ([]plannedwork.CalendarDay, error) {
	where, found, err := placement.Source{}.EffectivePlacement(ctx, s.pool, employeeID, day)
	if err != nil {
		return nil, fmt.Errorf("me: read placement: %w", err)
	}
	if !found {
		return nil, nil
	}
	entries, err := s.calendar.DayEntries(ctx, s.pool, where.CompanyID, where.LocationID, day)
	if err != nil {
		return nil, fmt.Errorf("me: read calendar: %w", err)
	}
	return entries, nil
}

// scheduleFrom reads the optional `from` date: today in the business zone by default, at most 60 days from today.
func (s *service) scheduleFrom(r *http.Request) (time.Time, error) {
	t := s.now().In(s.zone)
	today := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	raw := r.URL.Query().Get("from")
	if raw == "" {
		return today, nil
	}
	from, err := time.Parse(time.DateOnly, raw)
	if err != nil || from.Before(today.AddDate(0, 0, -scheduleMaxAway)) || from.After(today.AddDate(0, 0, scheduleMaxAway)) {
		return time.Time{}, httpx.Validation("Validasi gagal", []map[string]any{
			{"code": "invalid_value", "path": []any{"from"}, "message": "Tanggal harus paling jauh 60 hari dari hari ini"},
		})
	}
	return from, nil
}

func (h *handler) getSchedule(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	if err := strictQuery(r, "from"); err != nil {
		return err
	}
	from, err := h.svc.scheduleFrom(r)
	if err != nil {
		return err
	}
	out, err := h.svc.getSchedule(r.Context(), user.ID, from)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
