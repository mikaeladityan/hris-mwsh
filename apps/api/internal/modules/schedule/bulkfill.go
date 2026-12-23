package schedule

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const resultTypeBulkFill = "bulk_fill"

// BulkFill fills many cells over many roster periods (BR36, BR53, BR60). The source is a value (employees, weekdays, one
// value) or a Siklus. With dry_run it counts and returns the version pairs and writes nothing. Otherwise it runs in one
// transaction: the idempotency lock, the company lock, the chain locks in ascending period, the employee locks, then
// the writes; a failure in any period rolls back every period (AC83). A period whose chain is not a DRAFT is skipped and
// listed. A cell with attendance, a missing shift code, or a calendar OFF date is skipped and listed.
func (s *Service) BulkFill(ctx context.Context, in contract.RequestScheduleBulkFill) (contract.ResponseScheduleBulkFill, error) {
	var none contract.ResponseScheduleBulkFill
	user, err := requestUser(ctx)
	if err != nil {
		return none, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return none, err
	}
	q := store.New(s.pool)
	loc, err := q.GetLocation(ctx, in.LocationId)
	if isNoRows(err) {
		return none, httpx.NotFound(locationNotFoundMsg, "")
	}
	if err != nil {
		return none, fmt.Errorf("read location: %w", err)
	}
	if err := s.authorizeLocation(ctx, q, user, scope, loc.CompanyID, loc.ID); err != nil {
		return none, httpx.NotFound(locationNotFoundMsg, "")
	}
	load, err := s.sourceLoader(user, scope, loc, in)
	if err != nil {
		return none, err
	}
	f := fillRequest{loc: loc, in: in, load: load}

	if in.DryRun {
		plan, err := s.planFill(ctx, s.pool, f)
		if err != nil {
			return none, err
		}
		if err := s.skipAttendance(ctx, s.pool, plan, false); err != nil {
			return none, err
		}
		return responseOf(plan, true, nil), nil
	}

	body := in
	body.IdempotencyKey, body.DryRun = "", false
	req, err := newRequest(user.ID, in.IdempotencyKey, "bulk.fill", body)
	if err != nil {
		return none, err
	}
	f.lock = true
	var out contract.ResponseScheduleBulkFill
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		replay, err := req.begin(ctx, q, resultTypeBulkFill)
		if err != nil {
			return err
		}
		if replay != "" {
			stored, err := q.GetRequestResult(ctx, store.GetRequestResultParams{ActorAccountID: req.accountID, IdempotencyKey: req.key})
			if err != nil {
				return fmt.Errorf("read stored result: %w", err)
			}
			if err := json.Unmarshal(stored, &out); err != nil {
				return fmt.Errorf("decode stored result: %w", err)
			}
			return nil
		}
		plan, err := s.planFill(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := checkVersions(plan, in.ScopeVersions); err != nil {
			return err
		}
		if err := s.skipAttendance(ctx, tx, plan, true); err != nil {
			return err
		}
		ids, err := s.writeFill(ctx, tx, user, f, plan)
		if err != nil {
			return err
		}
		out = responseOf(plan, false, ids)
		raw, err := json.Marshal(out)
		if err != nil {
			return fmt.Errorf("encode result: %w", err)
		}
		if err := req.finish(ctx, q, resultTypeBulkFill, loc.ID); err != nil {
			return fmt.Errorf("store request: %w", err)
		}
		if err := q.SetRequestResult(ctx, store.SetRequestResultParams{ActorAccountID: req.accountID, IdempotencyKey: req.key, Result: raw}); err != nil {
			return fmt.Errorf("store result: %w", err)
		}
		return nil
	})
	return out, err
}

// sourceLoader checks the shape of the request and returns the function that loads its source. The value source is
// validated here. The Siklus is read later, under the locks (planFill calls the loader after them).
func (s *Service) sourceLoader(user auth.User, scope rbac.Scope, loc store.GetLocationRow, in contract.RequestScheduleBulkFill) (func(context.Context, store.DBTX, bool) (fillSource, error), error) {
	hasValue := in.EmployeeIds != nil || in.Weekdays != nil || in.Value != nil
	hasCycle := in.CycleId != nil
	switch {
	case hasValue && hasCycle:
		return nil, invalid("cycle_id", "Sumber nilai dan sumber Siklus tidak boleh dipakai bersamaan")
	case !hasValue && !hasCycle:
		return nil, invalid("cycle_id", "Isi sumber nilai atau sumber Siklus")
	case hasCycle:
		return func(ctx context.Context, d store.DBTX, lock bool) (fillSource, error) {
			return s.loadCycleSource(ctx, d, user, scope, loc, in, lock)
		}, nil
	}
	if in.EmployeeIds == nil || len(*in.EmployeeIds) == 0 || in.Weekdays == nil || len(*in.Weekdays) == 0 || in.Value == nil {
		return nil, invalid("value", "Sumber nilai butuh pegawai, hari, dan nilai")
	}
	src := fillSource{weekdays: map[int]bool{}}
	for _, id := range *in.EmployeeIds {
		if !slices.Contains(src.employees, id) {
			src.employees = append(src.employees, id)
		}
	}
	slices.Sort(src.employees)
	for _, w := range *in.Weekdays {
		if w < 1 || w > isoWeekdaySunday {
			return nil, invalid("weekdays", "Hari harus 1 sampai 7")
		}
		src.weekdays[w] = true
	}
	v, err := valueOf(*in.Value)
	if err != nil {
		return nil, err
	}
	src.value = v
	return func(ctx context.Context, d store.DBTX, _ bool) (fillSource, error) {
		if v.row.area != "" {
			rows, err := store.New(d).ListWfaAreas(ctx, []string{v.row.area})
			if err != nil {
				return fillSource{}, fmt.Errorf("list areas: %w", err)
			}
			if len(rows) != 1 || !rows[0].Active {
				return fillSource{}, invalid("value.wfa_area_id", "Area WFA tidak ditemukan atau tidak aktif")
			}
		}
		return src, nil
	}, nil
}

// valueOf validates the value of the value source (BR36, BR37, BR46, BR49, BR62).
func valueOf(v contract.ScheduleCellValue) (*valueSpec, error) {
	period := firstPeriod
	if v.PeriodNo != nil {
		period = *v.PeriodNo
	}
	if period < firstPeriod || period > maxPeriodsPerDate {
		return nil, invalid("value.period_no", "Nomor periode harus 1 sampai 3")
	}
	out := &valueSpec{kind: v.Kind, period: period}
	switch v.Kind {
	case contract.ScheduleCellKindSHIFT:
		if v.ShiftCode == nil || *v.ShiftCode == "" || len(*v.ShiftCode) > maxShiftCodeLength || v.WorkMode != nil || v.WfaAreaId != nil {
			return nil, invalid("value", "Nilai SHIFT butuh kode shift saja")
		}
		out.row = fillRow{period: period, shiftCode: *v.ShiftCode}
	case contract.ScheduleCellKindWORKMODE:
		if v.WorkMode == nil || v.ShiftCode != nil {
			return nil, invalid("value", "Nilai WORK_MODE butuh tempat kerja saja")
		}
		out.row = fillRow{period: period, mode: string(*v.WorkMode)}
		if v.WfaAreaId != nil {
			if *v.WorkMode != contract.WFA {
				return nil, invalid("value.wfa_area_id", "Area WFA hanya untuk tempat kerja WFA")
			}
			out.row.area = *v.WfaAreaId
		}
	case contract.ScheduleCellKindDAYOFF, contract.ScheduleCellKindFOLLOWPATTERN:
		if v.ShiftCode != nil || v.WorkMode != nil || v.WfaAreaId != nil || period != firstPeriod {
			return nil, invalid("value", "Nilai ini tidak memakai shift, tempat kerja, atau periode di atas 1")
		}
	default:
		return nil, invalid("value.kind", "Jenis nilai tidak dikenal")
	}
	return out, nil
}

// loadCycleSource reads the Siklus of a request (BR53): 404 for another location (AB19), 422 CYCLE_INACTIVE for an
// inactive one. With lock it takes the row lock, so a replace waits until the generation commits.
func (s *Service) loadCycleSource(ctx context.Context, d store.DBTX, user auth.User, scope rbac.Scope, loc store.GetLocationRow,
	in contract.RequestScheduleBulkFill, lock bool) (fillSource, error) {
	q := store.New(d)
	head, err := q.GetCycle(ctx, *in.CycleId)
	if isNoRows(err) || (err == nil && head.LocationID != loc.ID) {
		return fillSource{}, notFoundCycle()
	}
	if err != nil {
		return fillSource{}, fmt.Errorf("read cycle: %w", err)
	}
	if err := s.authorizeCycleWrite(ctx, q, user, scope, head.CompanyID, head.LocationID); err != nil {
		return fillSource{}, err
	}
	if lock {
		if _, err := q.LockCycle(ctx, head.ID); err != nil {
			return fillSource{}, fmt.Errorf("lock cycle: %w", err)
		}
		if head, err = q.GetCycle(ctx, head.ID); err != nil {
			return fillSource{}, fmt.Errorf("read cycle: %w", err)
		}
	}
	if !head.Active {
		return fillSource{}, unprocessable("Siklus tidak aktif", codeCycleInactive, nil)
	}
	members, err := q.ListCycleMembers(ctx, head.ID)
	if err != nil {
		return fillSource{}, fmt.Errorf("list members: %w", err)
	}
	src := fillSource{cycle: &cycleSource{id: head.ID, name: head.Name, weeks: int(head.Weeks), anchor: head.AnchorDate.Time, cells: map[cycleSlot][]fillRow{}}}
	for _, m := range members {
		src.employees = append(src.employees, m.ID)
	}
	if in.ScopeEmployeeIds != nil {
		for _, id := range *in.ScopeEmployeeIds {
			if !slices.Contains(src.employees, id) {
				return fillSource{}, invalid("scope_employee_ids", "Pegawai bukan anggota Siklus")
			}
		}
		src.employees = slices.DeleteFunc(src.employees, func(id string) bool { return !slices.Contains(*in.ScopeEmployeeIds, id) })
	}
	slices.Sort(src.employees)
	cells, err := q.ListCycleCells(ctx, head.ID)
	if err != nil {
		return fillSource{}, fmt.Errorf("list cells: %w", err)
	}
	for _, c := range cells {
		slot := cycleSlot{c.EmployeeID, int(c.DayNo)}
		src.cycle.cells[slot] = append(src.cycle.cells[slot], fillRow{
			period: int(c.PeriodNo), dayOff: c.IsDayOff, shiftCode: c.ShiftCode.String, mode: c.WorkMode, area: c.WfaAreaID.String,
		})
	}
	return src, nil
}

// writeFill writes the plan, period by period in ascending order: it creates the DRAFT roster of a period that has none,
// validates the whole entry set of the employees in scope (checkEntries, which also asks the attendance port again
// for the cells that remain), replaces those employees' entries, and bumps the row version. It answers the roster ids.
func (s *Service) writeFill(ctx context.Context, tx pgx.Tx, user auth.User, f fillRequest, plan *fillPlan) ([]string, error) {
	q := store.New(tx)
	ids := []string{}
	for _, p := range plan.periods {
		if !p.writable {
			continue
		}
		if !p.hasChain {
			id, err := q.InsertRoster(ctx, store.InsertRosterParams{
				LocationID: f.loc.ID, PeriodStart: pgDate(p.start), PeriodEnd: pgDate(p.end), PatternVersionID: p.versionID, AccountID: user.ID,
			})
			if db.ErrorCode(err) == pgUniqueViolation {
				return nil, httpx.Conflict("Roster lokasi dan periode ini sudah ada", codeRosterExists, nil)
			}
			if err != nil {
				return nil, fmt.Errorf("insert roster: %w", err)
			}
			p.rosterID = id
		}
		ids = append(ids, p.rosterID)
		if len(p.cells) > 0 {
			row, err := q.LockRoster(ctx, p.rosterID)
			if err != nil {
				return nil, fmt.Errorf("lock roster: %w", err)
			}
			stored, err := q.ListRosterEntries(ctx, p.rosterID)
			if err != nil {
				return nil, fmt.Errorf("list entries: %w", err)
			}
			args, err := s.checkEntries(ctx, q, tx, row, f.loc.CompanyID, p.entriesOf(stored), p.scope)
			if err != nil {
				return nil, err
			}
			if err := q.DeleteRosterEntriesOf(ctx, store.DeleteRosterEntriesOfParams{RosterID: p.rosterID, EmployeeIds: p.scope}); err != nil {
				return nil, fmt.Errorf("clear entries: %w", err)
			}
			args.RosterID, args.PatternVersionID = p.rosterID, row.PatternVersionID.String
			if len(args.EmployeeIds) > 0 {
				if err := q.InsertRosterEntries(ctx, args); err != nil {
					return nil, fmt.Errorf("insert entries: %w", err)
				}
			}
			if _, err := q.TouchRoster(ctx, store.TouchRosterParams{ID: p.rosterID, AccountID: user.ID}); err != nil {
				return nil, fmt.Errorf("touch roster: %w", err)
			}
		}
		source := ""
		if plan.cycleName != "" {
			source = fmt.Sprintf(` dari Siklus "%s"`, plan.cycleName)
		}
		kind := activity.Update
		if !p.hasChain {
			kind = activity.Create
		}
		if err := s.activity.LogTx(ctx, tx, kind,
			fmt.Sprintf("Roster %s periode %s: isi massal%s, %d sel diubah", f.loc.Code, p.start.Format(time.DateOnly), source, len(p.cells))); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// responseOf builds the answer of a dry run or a real run from the plan.
func responseOf(plan *fillPlan, dry bool, rosterIDs []string) contract.ResponseScheduleBulkFill {
	out := contract.ResponseScheduleBulkFill{
		DryRun: dry, SkippedPeriods: []contract.ScheduleSkippedPeriod{}, RosterIds: []string{},
		SkippedAttendance:   plan.count(contract.ScheduleBulkSkipReasonATTENDANCEEXISTS),
		SkippedMissingShift: plan.count(contract.ScheduleBulkSkipReasonSHIFTNOTINVERSION),
	}
	if rosterIDs != nil {
		out.RosterIds = rosterIDs
	}
	// The wire type is an array: a clone of a nil slice would answer null.
	cells := append([]contract.ScheduleBulkSkippedCell{}, plan.skipped...)
	out.SkippedCells = &cells
	for _, p := range plan.periods {
		if !p.writable {
			status := contract.ScheduleRosterStatus(p.status)
			open := p.openRevision
			out.SkippedPeriods = append(out.SkippedPeriods, contract.ScheduleSkippedPeriod{PeriodStart: openapiDate(p.start), Status: &status, OpenRevision: &open})
			continue
		}
		out.CellsToChange += len(p.cells)
		if !p.hasChain {
			out.RostersToCreate++
		}
	}
	if dry {
		pairs := append([]contract.ScheduleScopePeriodVersion{}, plan.pairs...)
		out.ScopeVersions = &pairs
	}
	return out
}
