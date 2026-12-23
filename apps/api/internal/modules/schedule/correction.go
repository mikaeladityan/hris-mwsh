package schedule

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const codeCorrectionWindow = "CORRECTION_WINDOW"

func dateOf(t time.Time) openapi_types.Date { return openapi_types.Date{Time: t} }

// correctionBounds answers the first and last date that a correction may change (BR18, UX-Q6): N days back from today
// in the zone of the roster location, through the last day of the period. The period start bounds it too.
func (s *Service) correctionBounds(ctx context.Context, d store.DBTX, head store.GetRosterRow) (first, last time.Time, err error) {
	zone, lerr := time.LoadLocation(head.TimeZone)
	if lerr != nil {
		zone = s.zone
	}
	today := dayOf(s.now().In(zone))
	res, err := s.settings.Resolve(ctx, d, plannedwork.KeyRosterCorrectionMaxDays,
		platformsettings.Subject{CompanyID: head.CompanyID, LocationID: head.LocationID}, today)
	if err != nil {
		return first, last, fmt.Errorf("resolve %s: %w", plannedwork.KeyRosterCorrectionMaxDays, err)
	}
	var n int
	if err := json.Unmarshal(res.Value, &n); err != nil {
		return first, last, fmt.Errorf("decode %s: %w", plannedwork.KeyRosterCorrectionMaxDays, err)
	}
	first = today.AddDate(0, 0, -n)
	if head.PeriodStart.Time.After(first) {
		first = head.PeriodStart.Time
	}
	return first, head.PeriodEnd.Time, nil
}

// cellInputs turns the stored rows of one employee into save inputs, applies the corrected value to the date, and
// answers the result. SHIFT and WORK_MODE replace the period of the value; DAY_OFF and FOLLOW_PATTERN clear the date.
func cellInputs(rows []store.ListRosterEntriesRow, employee string, day time.Time, v contract.ScheduleCellValue) ([]contract.ScheduleEntryInput, error) {
	period := firstPeriod
	if v.PeriodNo != nil {
		period = *v.PeriodNo
	}
	clearDate := v.Kind == contract.ScheduleCellKindDAYOFF || v.Kind == contract.ScheduleCellKindFOLLOWPATTERN
	if clearDate && period != firstPeriod {
		return nil, invalid("value.period_no", "Hari libur dan ikut pola tidak memakai periode di atas 1")
	}
	var out []contract.ScheduleEntryInput
	for _, r := range rows {
		if r.EmployeeID != employee {
			continue
		}
		if r.WorkDate.Time.Equal(day) && (clearDate || int(r.PeriodNo) == period) {
			continue
		}
		in := contract.ScheduleEntryInput{EmployeeId: r.EmployeeID, WorkDate: dateOf(r.WorkDate.Time), PeriodNo: ptr(int(r.PeriodNo))}
		if r.ShiftCode.Valid {
			in.ShiftCode = ptr(r.ShiftCode.String)
		}
		if r.WorkMode != "" {
			in.WorkMode = ptr(contract.ScheduleWorkMode(r.WorkMode))
		}
		if r.WfaAreaID.Valid {
			in.WfaAreaId = ptr(r.WfaAreaID.String)
		}
		out = append(out, in)
	}
	in := contract.ScheduleEntryInput{EmployeeId: employee, WorkDate: dateOf(day), PeriodNo: ptr(period)}
	switch v.Kind {
	case contract.ScheduleCellKindSHIFT:
		if v.ShiftCode == nil || v.WorkMode != nil || v.WfaAreaId != nil {
			return nil, invalid("value", "Nilai SHIFT memuat kode shift saja")
		}
		in.ShiftCode = v.ShiftCode
	case contract.ScheduleCellKindWORKMODE:
		if v.WorkMode == nil || v.ShiftCode != nil {
			return nil, invalid("value", "Nilai WORK_MODE memuat tempat kerja saja")
		}
		in.WorkMode, in.WfaAreaId = v.WorkMode, v.WfaAreaId
	case contract.ScheduleCellKindDAYOFF:
		if v.ShiftCode != nil || v.WorkMode != nil || v.WfaAreaId != nil {
			return nil, invalid("value", "Hari libur tidak memuat shift atau tempat kerja")
		}
	case contract.ScheduleCellKindFOLLOWPATTERN:
		if v.ShiftCode != nil || v.WorkMode != nil || v.WfaAreaId != nil {
			return nil, invalid("value", "Ikut pola tidak memuat shift atau tempat kerja")
		}
		return out, nil
	default:
		return nil, invalid("value.kind", "Jenis nilai tidak dikenal")
	}
	return append(out, in), nil
}

// CorrectEntry changes one entry of the current LOCKED revision with a reason (BR18). It creates a CORRECTION revision
// that is LOCKED and current at once, under the company and chain locks, in one transaction. The date is any date of
// the period from N days back (Settings), also a date that has not begun; another date, or a blank reason, answers 422
// CORRECTION_WINDOW. An open revision answers 409 REVISION_OPEN. The attendance port and the employee lock check the
// changed cell (BR34, T80). The changed employee gets one notice that names the date (BR23, AC71).
func (s *Service) CorrectEntry(ctx context.Context, rosterID string, in contract.RequestScheduleRosterCorrection) (contract.ResponseScheduleRosterState, error) {
	user, head, err := s.revisionActor(ctx, rosterID)
	if err != nil {
		return contract.ResponseScheduleRosterState{}, err
	}
	day := dayOf(in.WorkDate.Time)
	reason := strings.TrimSpace(in.Reason)
	first, last, err := s.correctionBounds(ctx, s.pool, head)
	if err != nil {
		return contract.ResponseScheduleRosterState{}, err
	}
	if reason == "" || len(reason) > maxReasonLength || day.Before(first) || day.After(last) {
		return contract.ResponseScheduleRosterState{}, unprocessable("Koreksi hanya untuk tanggal dalam periode roster, paling jauh "+
			"sejumlah hari yang ditetapkan ke belakang, dengan alasan 1 sampai 500 karakter", codeCorrectionWindow,
			[]issue{{Field: "work_date", Message: "Tanggal atau alasan koreksi tidak memenuhi batas"}})
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "correction:"+rosterID, struct {
		Employee, Day, Reason string
		Value                 contract.ScheduleCellValue
	}{in.EmployeeId, day.Format(time.DateOnly), reason, in.Value})
	if err != nil {
		return contract.ResponseScheduleRosterState{}, err
	}
	var out contract.ResponseScheduleRosterState
	var replay string
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if replay, err = req.begin(ctx, q, resultTypeCorrection); err != nil || replay != "" {
			return err
		}
		current, err := lockChain(ctx, q, head, true)
		if err != nil {
			return err
		}
		if err := q.ClearCurrentOfChain(ctx, store.ClearCurrentOfChainParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart}); err != nil {
			return fmt.Errorf("clear current revision: %w", err)
		}
		row, err := q.InsertRevision(ctx, store.InsertRevisionParams{Kind: revisionKindCorrection, Reason: reason, AccountID: user.ID, SourceID: current})
		if db.ErrorCode(err) == pgUniqueViolation {
			return httpx.Conflict("Roster ini sedang berubah; coba lagi", codeRevisionOpen, nil)
		}
		if err != nil {
			return fmt.Errorf("insert correction: %w", err)
		}
		if err := q.CopyRosterEntries(ctx, store.CopyRosterEntriesParams{RosterID: row.ID, SourceID: current}); err != nil {
			return fmt.Errorf("copy entries: %w", err)
		}
		if err := s.applyCorrection(ctx, tx, q, head, row.ID, in.EmployeeId, day, in.Value); err != nil {
			return err
		}
		body := fmt.Sprintf("Jadwal kerja Anda pada tanggal %s diubah. Buka jadwal untuk melihat.", day.Format(time.DateOnly))
		if err := s.notifyLocked(ctx, tx, q, row.ID, current, body); err != nil {
			return err
		}
		if err := req.finish(ctx, q, resultTypeCorrection, row.ID); err != nil {
			return fmt.Errorf("store request: %w", err)
		}
		out = revisionState(row)
		return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Roster %s periode %s: koreksi tanggal %s (revisi %d)",
			head.LocationCode, head.PeriodStart.Time.Format(time.DateOnly), day.Format(time.DateOnly), row.RevisionNo))
	})
	if err != nil {
		return contract.ResponseScheduleRosterState{}, err
	}
	if replay != "" {
		return s.stateOf(ctx, replay)
	}
	return out, nil
}

// applyCorrection replaces the entries of the employee in the new revision with the corrected set. checkEntries runs the
// rules of an entry save over that set (shift code, area, periods, double assignment, employee company) and, for the
// cells that differ from the copied rows, the employee lock and the attendance port (T80, BR34).
func (s *Service) applyCorrection(ctx context.Context, tx pgx.Tx, q *store.Queries, head store.GetRosterRow, rosterID, employee string,
	day time.Time, v contract.ScheduleCellValue) error {
	rows, err := q.ListRosterEntries(ctx, rosterID)
	if err != nil {
		return fmt.Errorf("list entries: %w", err)
	}
	inputs, err := cellInputs(rows, employee, day, v)
	if err != nil {
		return err
	}
	locked, err := q.LockRoster(ctx, rosterID)
	if err != nil {
		return fmt.Errorf("lock revision: %w", err)
	}
	scope := []string{employee}
	args, err := s.checkEntries(ctx, q, tx, locked, head.CompanyID, inputs, scope)
	if err != nil {
		return err
	}
	if err := q.DeleteRosterEntriesOf(ctx, store.DeleteRosterEntriesOfParams{RosterID: rosterID, EmployeeIds: scope}); err != nil {
		return fmt.Errorf("clear entries: %w", err)
	}
	args.RosterID, args.PatternVersionID = rosterID, locked.PatternVersionID.String
	if len(args.EmployeeIds) == 0 {
		return nil
	}
	if err := q.InsertRosterEntries(ctx, args); err != nil {
		return fmt.Errorf("insert entries: %w", err)
	}
	return nil
}
