package schedule

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

const (
	codeDuplicateEntry   = "DUPLICATE_ENTRY"
	codeDoubleAssignment = "DOUBLE_ASSIGNMENT"
	codeAttendanceExists = "ATTENDANCE_EXISTS"
	codeEmployeeCompany  = "EMPLOYEE_COMPANY"
	resultTypeEntries    = "entries"
)

// WithAttendance replaces the default attendance port, which answers "none" (BR34, plan N6). internal/app wires the
// real port when the attendance module exists.
func (s *Service) WithAttendance(p plannedwork.AttendancePort) *Service {
	s.attendance = p
	return s
}

// cell is one employee on one date.
type cell struct {
	employee string
	day      time.Time
}

// SaveEntries replaces all entries of a DRAFT roster (BR12, BR32, BR34). It takes the idempotency lock, the company
// lock, and the chain lock in that order, checks the body, calls the attendance port once for the changed cells, and
// writes the whole body in one batch. A WARN or BLOCK finding never refuses the save (BR15, AC73); the answer carries
// them. A retry with the same key and body answers the current row version with no write (AC64).
func (s *Service) SaveEntries(ctx context.Context, rosterID string, in contract.RequestScheduleEntriesSave) (contract.ResponseScheduleEntriesSaved, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	head, err := store.New(s.pool).GetRoster(ctx, rosterID)
	if isNoRows(err) {
		return contract.ResponseScheduleEntriesSaved{}, notFoundRoster()
	}
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, fmt.Errorf("read roster: %w", err)
	}
	if err := s.authorizeLocation(ctx, store.New(s.pool), user, scope, head.CompanyID, head.LocationID); err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "entries.save:"+rosterID, struct {
		RowVersion int
		Entries    []contract.ScheduleEntryInput
	}{in.RowVersion, in.Entries})
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}

	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		replay, err := req.begin(ctx, q, resultTypeEntries)
		if err != nil || replay != "" {
			return err
		}
		// Lock step 2: the company lock; step 3: the chain lock; then the row.
		if err := q.TakeCompanyEntriesLock(ctx, head.CompanyID); err != nil {
			return fmt.Errorf("take company lock: %w", err)
		}
		if err := q.TakeChainLock(ctx, store.TakeChainLockParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart}); err != nil {
			return fmt.Errorf("take chain lock: %w", err)
		}
		row, err := q.LockRoster(ctx, rosterID)
		if err != nil {
			return fmt.Errorf("lock roster: %w", err)
		}
		if row.Status != statusDraft {
			return httpx.Conflict("Hanya roster berstatus DRAFT yang dapat diisi", codeInvalidState, nil)
		}
		if int(row.RowVersion) != in.RowVersion {
			return httpx.Conflict("Roster telah berubah; muat ulang halaman", codeStaleVersion, nil)
		}
		args, err := s.checkEntries(ctx, q, tx, row, head.CompanyID, in.Entries)
		if err != nil {
			return err
		}
		if err := q.DeleteRosterEntries(ctx, rosterID); err != nil {
			return fmt.Errorf("clear entries: %w", err)
		}
		args.RosterID, args.PatternVersionID = rosterID, row.PatternVersionID.String
		if len(args.EmployeeIds) > 0 {
			if err := q.InsertRosterEntries(ctx, args); err != nil {
				return fmt.Errorf("insert entries: %w", err)
			}
		}
		if _, err := q.TouchRoster(ctx, store.TouchRosterParams{ID: rosterID, AccountID: user.ID}); err != nil {
			return fmt.Errorf("touch roster: %w", err)
		}
		if err := req.finish(ctx, q, resultTypeEntries, rosterID); err != nil {
			return fmt.Errorf("store request: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Update,
			fmt.Sprintf("Roster %s periode %s: %d entri disimpan", head.LocationCode, row.PeriodStart.Time.Format(time.DateOnly), len(in.Entries)))
	})
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	current, err := store.New(s.pool).GetRoster(ctx, rosterID)
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, fmt.Errorf("read roster: %w", err)
	}
	findings, err := s.findingsOf(ctx, s.pool, current)
	if err != nil {
		return contract.ResponseScheduleEntriesSaved{}, err
	}
	return contract.ResponseScheduleEntriesSaved{RowVersion: int(current.RowVersion), Findings: findings}, nil
}

// checkEntries validates the body and builds the batch. It answers 422 DUPLICATE_ENTRY, 422 VALIDATION_ERROR (date or
// shift code), 422 EMPLOYEE_COMPANY, 409 for a double assignment, and 422 ATTENDANCE_EXISTS.
func (s *Service) checkEntries(ctx context.Context, q *store.Queries, d store.DBTX, row store.LockRosterRow, companyID string,
	entries []contract.ScheduleEntryInput) (store.InsertRosterEntriesParams, error) {
	var args store.InsertRosterEntriesParams
	shifts, err := q.ListShifts(ctx, row.PatternVersionID.String)
	if err != nil {
		return args, fmt.Errorf("list shifts: %w", err)
	}
	shiftID := map[string]string{}
	for _, sh := range shifts {
		shiftID[sh.Code] = sh.ID
	}
	seen := map[cell]bool{}
	ids := make([]string, 0, len(entries))
	idSet := map[string]bool{}
	for i, e := range entries {
		day := dayOf(e.WorkDate.Time)
		field := fmt.Sprintf("entries[%d]", i)
		if day.Before(row.PeriodStart.Time) || day.After(row.PeriodEnd.Time) {
			return args, invalid(field+".work_date", "Tanggal di luar periode roster")
		}
		code := ""
		if e.ShiftCode != nil {
			code = *e.ShiftCode
			if _, ok := shiftID[code]; !ok {
				return args, invalid(field+".shift_code", "Kode shift tidak ada di pola roster")
			}
		}
		c := cell{e.EmployeeId, day}
		if seen[c] {
			return args, unprocessable("Satu pegawai punya dua entri pada tanggal yang sama", codeDuplicateEntry,
				[]issue{{Field: field, Message: "Entri ganda untuk pegawai dan tanggal yang sama"}})
		}
		seen[c] = true
		if !idSet[e.EmployeeId] {
			idSet[e.EmployeeId] = true
			ids = append(ids, e.EmployeeId)
		}
		args.EmployeeIds = append(args.EmployeeIds, e.EmployeeId)
		args.WorkDates = append(args.WorkDates, pgDate(day))
		args.ShiftIds = append(args.ShiftIds, shiftID[code])
	}
	if len(ids) == 0 {
		return args, s.checkAttendance(ctx, q, d, row.ID, nil)
	}
	owners, err := q.ListEntryEmployees(ctx, ids)
	if err != nil {
		return args, fmt.Errorf("list employees: %w", err)
	}
	if len(owners) != len(ids) {
		return args, unprocessable("Pegawai tidak ditemukan", codeEmployeeCompany, []issue{{Field: "entries", Message: "Pegawai tidak ditemukan"}})
	}
	for _, o := range owners {
		if o.CompanyID != companyID {
			return args, unprocessable("Pegawai bukan dari perusahaan lokasi roster", codeEmployeeCompany,
				[]issue{{Field: "entries", Message: "Pegawai bukan dari perusahaan lokasi roster"}})
		}
	}
	others, err := q.ListDoubleAssignments(ctx, store.ListDoubleAssignmentsParams{
		LocationID: row.LocationID, PeriodStart: row.PeriodStart, PeriodEnd: row.PeriodEnd, EmployeeIds: ids,
	})
	if err != nil {
		return args, fmt.Errorf("list double assignments: %w", err)
	}
	for _, o := range others {
		if seen[cell{o.EmployeeID, o.WorkDate.Time}] {
			return args, httpx.Conflict("Pegawai sudah punya entri pada tanggal itu di roster lain", codeDoubleAssignment,
				[]issue{{Field: "entries", Message: o.EmployeeID + " " + o.WorkDate.Time.Format(time.DateOnly)}})
		}
	}
	return args, s.checkAttendance(ctx, q, d, row.ID, entries)
}

// checkAttendance calls the attendance port once for the cells that differ from the saved ones (BR34, AC69). An
// unchanged cell passes.
func (s *Service) checkAttendance(ctx context.Context, q *store.Queries, d store.DBTX, rosterID string, entries []contract.ScheduleEntryInput) error {
	saved, err := q.ListRosterEntries(ctx, rosterID)
	if err != nil {
		return fmt.Errorf("list saved entries: %w", err)
	}
	type value struct {
		off  bool
		code string
	}
	before := map[cell]value{}
	for _, e := range saved {
		before[cell{e.EmployeeID, e.WorkDate.Time}] = value{e.IsDayOff, e.ShiftCode.String}
	}
	after := map[cell]value{}
	for _, e := range entries {
		v := value{off: e.ShiftCode == nil}
		if e.ShiftCode != nil {
			v.code = *e.ShiftCode
		}
		after[cell{e.EmployeeId, dayOf(e.WorkDate.Time)}] = v
	}
	var changed []plannedwork.EmployeeDate
	for c, v := range after {
		if old, ok := before[c]; !ok || old != v {
			changed = append(changed, plannedwork.EmployeeDate{EmployeeID: c.employee, Date: c.day})
		}
	}
	for c := range before {
		if _, ok := after[c]; !ok {
			changed = append(changed, plannedwork.EmployeeDate{EmployeeID: c.employee, Date: c.day})
		}
	}
	if len(changed) == 0 {
		return nil
	}
	have, err := s.attendance.WithAttendance(ctx, d, changed)
	if err != nil {
		return fmt.Errorf("attendance port: %w", err)
	}
	var cells []issue
	for _, c := range changed {
		if have[c] {
			cells = append(cells, issue{Field: c.EmployeeID + " " + c.Date.Format(time.DateOnly), Message: "Tanggal sudah punya absensi"})
		}
	}
	if len(cells) > 0 {
		return unprocessable("Tanggal sudah punya absensi dan tidak dapat diubah", codeAttendanceExists, cells)
	}
	return nil
}
