package attendance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

func instantOf(t time.Time) *contract.AttendanceInstant {
	v := contract.AttendanceInstant(t)
	return &v
}

func reasonOf(r contract.AttendanceNextActionReason) *contract.AttendanceNextActionReason { return &r }

// today is the card of the phone screen (A11): the periods of the local date with their records, the action that the
// button does, and the limits that the screen needs. It reads only the own employee (BR35) and writes nothing.
func (s *service) today(ctx context.Context, user auth.User) (contract.ResponseAttendanceToday, error) {
	emp, err := s.employeeOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceToday{}, err
	}
	now := s.now()
	date := civil(now, s.zone)
	out, err := s.todayOn(ctx, emp, now, date)
	if err != nil || out.NextAction.Kind != contract.AttendanceNextActionKindNONE {
		return out, err
	}
	// Q2: Clock In also accepts an occurrence of tomorrow whose window is open now (an early shift). When today offers no
	// action, the card shows that occurrence if it is the one that Clock In would target (pickClockInTarget looks at +1 day).
	tomorrow, err := s.todayOn(ctx, emp, now, date.AddDate(0, 0, 1))
	if err != nil {
		return out, err // a read error of tomorrow is an error of the card, not a reason to show today
	}
	if tomorrow.NextAction.Kind == contract.AttendanceNextActionKindCLOCKIN {
		return tomorrow, nil
	}
	return out, nil
}

// todayOn builds the card of one local date.
func (s *service) todayOn(ctx context.Context, emp employeeRow, now, date time.Time) (contract.ResponseAttendanceToday, error) {
	q := store.New(s.pool)
	cfg, err := s.loadSettings(ctx, s.pool, emp.id, date)
	if err != nil {
		return contract.ResponseAttendanceToday{}, err
	}
	notice, err := s.Privacy.Status(ctx, s.pool, emp.id, date)
	if err != nil {
		return contract.ResponseAttendanceToday{}, fmt.Errorf("attendance: privacy status: %w", err)
	}
	answer, err := s.Planned.ResolveWork(ctx, s.pool, emp.id, date)
	if err != nil {
		return contract.ResponseAttendanceToday{}, fmt.Errorf("attendance: planned work: %w", err)
	}

	maxAccuracy, before, acknowledged := cfg.MaxAccuracy, int(cfg.WindowBefore/time.Minute), notice.Compliant
	out := contract.ResponseAttendanceToday{
		WorkDate: openapiDate(date), Periods: []contract.AttendancePeriod{}, MaxAccuracyM: &maxAccuracy,
		ClockInWindowBeforeMinutes: &before, PrivacyAcknowledged: &acknowledged,
	}
	records, err := q.ListRecordsOfEmployeeOnDate(ctx, store.ListRecordsOfEmployeeOnDateParams{EmployeeID: emp.id, WorkDate: dateArg(date)})
	if err != nil {
		return out, fmt.Errorf("attendance: read the records of the day: %w", err)
	}
	byNo := map[int]store.ListRecordsOfEmployeeOnDateRow{}
	for _, r := range records {
		byNo[int(r.OccurrenceNo)] = r
	}

	var occurrences []plannedwork.Answer
	if answer.Status == plannedwork.StatusPlanned {
		occurrences = answer.Occurrences
		if len(occurrences) == 0 {
			occurrences = []plannedwork.Answer{answer}
		}
		applied, err := modeOf(answer.WorkMode)
		if err != nil {
			return out, err
		}
		tz, mode := answer.TimeZone, contract.ScheduleWorkMode(applied)
		out.TimeZone, out.WorkMode = &tz, &mode
		if answer.WfaAreaName != "" {
			out.WfaAreaName = &answer.WfaAreaName
		}
	}

	var next *contract.AttendancePeriod
	var nextOpensAt *time.Time
	allDone, anyClosed := len(occurrences) > 0, false
	for _, o := range occurrences {
		w, err := windowOf(o)
		if err != nil {
			return out, err
		}
		opens := w.Start.Add(-cfg.WindowBefore)
		p := contract.AttendancePeriod{
			OccurrenceNo: o.OccurrenceNo, PlannedStartAt: contract.AttendanceInstant(w.Start), PlannedEndAt: contract.AttendanceInstant(w.End),
			WindowOpensAt: instantOf(opens), State: contract.AttendancePeriodStateNOTOPEN,
		}
		rec, has := byNo[o.OccurrenceNo]
		switch {
		case has && rec.DailyStatus == string(contract.AttendanceDailyStatusABSENT):
			p.State = contract.AttendancePeriodStateABSENT
		case has && rec.CloseReason.Valid:
			p.State, anyClosed = contract.AttendancePeriodStateMISSINGCLOCKOUT, true
		case has && rec.EffectiveOutAt.Valid:
			p.State = contract.AttendancePeriodStateDONE
		case has && rec.EffectiveInAt.Valid:
			cutoff, err := clockOutCutoffFor(ctx, s.Planned, s.pool, emp.id, w, cfg.cutoff())
			if err != nil {
				return out, err
			}
			p.State = contract.AttendancePeriodStateINPROGRESS
			if !clockOutOpen(now, cutoff) {
				p.State, anyClosed = contract.AttendancePeriodStateMISSINGCLOCKOUT, true
			}
		case clockInOpen(now, w.Start, w.End, cfg.WindowBefore):
			if next == nil {
				p.State = contract.AttendancePeriodStateNEXT
			}
		case now.Before(opens) && nextOpensAt == nil:
			t := opens
			nextOpensAt = &t
			noOpen := o.OccurrenceNo
			out.NextAction.OccurrenceNo = &noOpen
		}
		if has {
			id := rec.ID
			p.RecordId = &id
			st := contract.AttendanceDailyStatus(rec.DailyStatus)
			p.DailyStatus = &st
			p.EffectiveInAt, p.EffectiveOutAt = instantPtrOut(rec.EffectiveInAt), instantPtrOut(rec.EffectiveOutAt)
			p.BreakMinutes, p.LateMinutes, p.EarlyLeaveMinutes = int(rec.BreakMinutes), int(rec.LateMinutes), int(rec.EarlyLeaveMinutes)
		}
		allDone = allDone && (p.State == contract.AttendancePeriodStateDONE || p.State == contract.AttendancePeriodStateABSENT)
		out.Periods = append(out.Periods, p)
		if p.State == contract.AttendancePeriodStateNEXT {
			cp := out.Periods[len(out.Periods)-1]
			next = &cp
		}
	}

	return s.finishToday(ctx, q, emp, now, date, answer, cfg, notice.Compliant, out, next, nextOpensAt, allDone, anyClosed)
}

// finishToday sets the next action, the zone line, the location, and the break card.
func (s *service) finishToday(ctx context.Context, q *store.Queries, emp employeeRow, now, date time.Time, answer plannedwork.Answer, cfg attendanceSettings,
	privacyOK bool, out contract.ResponseAttendanceToday, next *contract.AttendancePeriod, nextOpensAt *time.Time, allDone, anyClosed bool) (contract.ResponseAttendanceToday, error) {
	savedOccurrence := out.NextAction.OccurrenceNo
	out.NextAction = contract.AttendanceNextAction{Kind: contract.AttendanceNextActionKindNONE}

	// An open record of any date: a Clock Out is next, even for a night shift of yesterday.
	open, err := q.ListRecordsAwaitingClockOut(ctx, emp.id)
	if err != nil {
		return out, fmt.Errorf("attendance: read the open records: %w", err)
	}
	var openRecord *store.ListRecordsAwaitingClockOutRow
	for i := range open {
		if !open[i].CloseReason.Valid {
			openRecord = &open[i]
		}
	}

	var location string
	if place, ok, err := s.Placement.EffectivePlacement(ctx, s.pool, emp.id, date); err != nil {
		return out, err
	} else if ok {
		location = place.LocationID
		if name, err := q.GetLocationName(ctx, place.LocationID); err == nil {
			out.LocationName = &name
		}
	}
	geofenceMissing := false
	if out.WorkMode != nil && *out.WorkMode == contract.WFO && location != "" {
		rule, err := ResolveZoneRule(ctx, s.pool, location, emp.id, date)
		if err != nil {
			return out, err
		}
		geofenceMissing = rule.Kind == ZoneRuleNoGeofence
		state := contract.AttendanceZoneStateREADY
		if geofenceMissing {
			state = contract.AttendanceZoneStateNOTCONFIGURED
		}
		// After a punch the line shows the zone result of the last punch of the local date, never a flag (AC70). A night
		// shift Clock Out after midnight counts for the date of its own time (AC20).
		y, m, d := date.Date()
		from := time.Date(y, m, d, 0, 0, 0, 0, s.zone)
		last, err := q.LastZoneResultOfEmployeeOnDate(ctx, store.LastZoneResultOfEmployeeOnDateParams{
			EmployeeID: emp.id,
			FromAt:     pgtype.Timestamptz{Time: from, Valid: true},
			UntilAt:    pgtype.Timestamptz{Time: from.AddDate(0, 0, 1), Valid: true},
		})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return out, fmt.Errorf("attendance: read the zone result of the day: %w", err)
		case last == string(contract.AttendanceZoneResultINZONE):
			state = contract.AttendanceZoneStateINZONE
		case last == string(contract.AttendanceZoneResultOUTOFZONE):
			state = contract.AttendanceZoneStateOUTOFZONE
		}
		out.ZoneState = &state
	} else if out.WorkMode != nil && *out.WorkMode == contract.WFA {
		state := contract.AttendanceZoneStateFREE
		out.ZoneState = &state
	}

	switch {
	case !privacyOK:
		out.NextAction.Reason = reasonOf(contract.AttendanceNextActionReasonPRIVACYNOTACKNOWLEDGED)
	case openRecord != nil:
		no := int(openRecord.OccurrenceNo)
		out.NextAction = contract.AttendanceNextAction{Kind: contract.AttendanceNextActionKindCLOCKOUT, OccurrenceNo: &no}
	case next != nil && geofenceMissing:
		out.NextAction.Reason = reasonOf(contract.AttendanceNextActionReasonNOGEOFENCE)
	case next != nil:
		no := next.OccurrenceNo
		out.NextAction = contract.AttendanceNextAction{Kind: contract.AttendanceNextActionKindCLOCKIN, OccurrenceNo: &no}
	case nextOpensAt != nil:
		out.NextAction = contract.AttendanceNextAction{
			Kind: contract.AttendanceNextActionKindNONE, OccurrenceNo: savedOccurrence, OpensAt: instantPtrFromTime(*nextOpensAt),
			Reason: reasonOf(contract.AttendanceNextActionReasonWINDOWNOTOPEN),
		}
	case len(out.Periods) > 0 && allDone:
		out.NextAction.Reason = reasonOf(contract.AttendanceNextActionReasonDAYCOMPLETE)
	case len(out.Periods) > 0 && anyClosed:
		out.NextAction.Reason = reasonOf(contract.AttendanceNextActionReasonRECORDCLOSED)
	case len(out.Periods) > 0:
		out.NextAction.Reason = reasonOf(contract.AttendanceNextActionReasonWINDOWNOTOPEN)
	default:
		out.NextAction.Reason = reasonOf(noWorkReason(answer))
	}

	if openRecord != nil {
		br := contract.AttendanceBreakState{}
		allowance, err := q.GetRecordBreakAllowance(ctx, openRecord.ID)
		if err != nil {
			return out, fmt.Errorf("attendance: read the allowance: %w", err)
		}
		total := int(allowance.BreakMinutes)
		limit := allowanceOf(allowance.PlannedBreakMinutes, cfg.BreakFallback)
		over := max(0, total-limit)
		br.TotalMinutes, br.AllowanceMinutes, br.OverMinutes = total, &limit, &over
		if ob, err := q.GetOpenBreak(ctx, openRecord.ID); err == nil {
			br.Open, br.StartedAt = true, instantPtrOut(ob.EffectiveStartAt)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return out, fmt.Errorf("attendance: read the open break: %w", err)
		}
		out.Break = &br
	}
	return out, nil
}

func instantPtrFromTime(t time.Time) *contract.AttendanceInstant { return instantOf(t) }

// noWorkReason names why the date has no period (BR1).
func noWorkReason(a plannedwork.Answer) contract.AttendanceNextActionReason {
	switch {
	case a.Status == plannedwork.StatusDayOff:
		return contract.AttendanceNextActionReasonDAYOFF
	case a.Reason == plannedwork.ReasonOutsideEmployment:
		return contract.AttendanceNextActionReasonOUTSIDEEMPLOYMENT
	default:
		return contract.AttendanceNextActionReasonNOPLANNEDWORK
	}
}
