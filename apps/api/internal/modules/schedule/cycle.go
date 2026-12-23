package schedule

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const (
	codeCycleNameTaken = "CYCLE_NAME_TAKEN"
	resultTypeCycle    = "cycle"
	daysPerWeek        = 7
)

func notFoundCycle() *httpx.AppError { return httpx.NotFound("Siklus tidak ditemukan", "") }

// CycleListQuery is the validated query of GET /cycles. The handler fills the defaults.
type CycleListQuery struct {
	LocationID, Search string
	Active             *bool
	Page, Take         int32
	Echo               contract.QueryEcho
}

// ownLocationOnly is true for a team lead: a holder of schedule:roster:manage with none of the wider keys. It sees and
// writes only the location of its own effective placement (BR24, BR52).
func ownLocationOnly(user auth.User) bool {
	return rbac.HasPerm(user, rbac.ScheduleRosterManage) &&
		!rbac.HasPerm(user, rbac.ScheduleManage) && !rbac.HasPerm(user, rbac.ScheduleRosterLock) && !rbac.HasPerm(user, rbac.ScheduleRosterApprove)
}

// authorizeCycleWrite applies BR24 and BR21 to a Siklus write: any failure is 404.
func (s *Service) authorizeCycleWrite(ctx context.Context, q *store.Queries, user auth.User, scope rbac.Scope, companyID, locationID string) error {
	if err := s.authorizeLocation(ctx, q, user, scope, companyID, locationID); err != nil {
		return notFoundCycle()
	}
	return nil
}

// authorizeCycleRead applies the same rule to a read, except for a holder of schedule:read alone: it reads every
// location of the company access list (BR52).
func (s *Service) authorizeCycleRead(ctx context.Context, q *store.Queries, user auth.User, scope rbac.Scope, companyID, locationID string) error {
	if !ownLocationOnly(user) {
		if !scope.Allows(companyID) {
			return notFoundCycle()
		}
		return nil
	}
	return s.authorizeCycleWrite(ctx, q, user, scope, companyID, locationID)
}

// cycleDayNo is the day number of a date in a Siklus (BR53): ((date - anchor) mod (7 x weeks)) + 1 with a floor modulo,
// so a date before the anchor also gets a number and the result does not depend on the roster period.
func cycleDayNo(anchor, day time.Time, weeks int) int {
	span := weeks * daysPerWeek
	offset := int(dayOf(day).Sub(dayOf(anchor)).Hours() / hoursPerDay)
	return ((offset%span)+span)%span + 1
}

// cycleBatch is the validated cells of a Siklus as the parallel arrays of InsertCycleCells.
type cycleBatch struct {
	members []string
	cells   store.InsertCycleCellsParams
}

// checkCycleBody validates the members and the cells of a create or replace (BR52, BR62). keptAreas holds the area ids
// that the stored Siklus already uses (an old cell keeps an inactive item, BR49). It answers 422 for a problem.
func (s *Service) checkCycleBody(ctx context.Context, d store.DBTX, companyID string, weeks int, members []contract.Guid,
	cells []contract.ScheduleCycleCell, keptAreas map[string]bool) (cycleBatch, error) {
	var out cycleBatch
	q := store.New(d)
	maxWeeks, err := s.settingInt(ctx, d, plannedwork.KeyCycleMaxWeeks, companyID, "", dayOf(s.now().In(s.zone)))
	if err != nil {
		return out, err
	}
	if weeks < 1 || weeks > maxWeeks {
		return out, invalid("weeks", fmt.Sprintf("Jumlah minggu harus 1 sampai %d", maxWeeks))
	}
	memberSet := map[string]bool{}
	for _, id := range members {
		if memberSet[id] {
			return out, invalid("members", "Anggota Siklus tidak boleh ganda")
		}
		memberSet[id] = true
		out.members = append(out.members, id)
	}
	slices.Sort(out.members)
	owners, err := q.ListEntryEmployees(ctx, out.members)
	if err != nil {
		return out, fmt.Errorf("list employees: %w", err)
	}
	if len(owners) != len(out.members) {
		return out, unprocessable("Pegawai tidak ditemukan", codeEmployeeCompany, []issue{{Field: "members", Message: "Pegawai tidak ditemukan"}})
	}
	for _, o := range owners {
		if o.CompanyID != companyID {
			return out, unprocessable("Pegawai bukan dari perusahaan lokasi Siklus", codeEmployeeCompany,
				[]issue{{Field: "members", Message: "Pegawai bukan dari perusahaan lokasi Siklus"}})
		}
	}
	areas, err := s.cycleAreas(ctx, q, cells, keptAreas)
	if err != nil {
		return out, err
	}
	type slot struct {
		employee string
		day      int
	}
	type key struct {
		slot
		period int
	}
	seen := map[key]bool{}
	periods := map[slot][]int{}
	dayOff := map[slot]bool{}
	for i, c := range cells {
		field := fmt.Sprintf("cells[%d]", i)
		if !memberSet[c.EmployeeId] {
			return out, invalid(field+".employee_id", "Pegawai bukan anggota Siklus")
		}
		if c.DayNo < 1 || c.DayNo > weeks*daysPerWeek {
			return out, invalid(field+".day_no", fmt.Sprintf("Nomor hari harus 1 sampai %d", weeks*daysPerWeek))
		}
		period := firstPeriod
		if c.PeriodNo != nil {
			period = *c.PeriodNo
		}
		if period < firstPeriod || period > maxPeriodsPerDate {
			return out, invalid(field+".period_no", "Nomor periode harus 1 sampai 3")
		}
		code, mode, area := "", "", ""
		kinds := 0
		if c.ShiftCode != nil {
			kinds++
			code = strings.TrimSpace(*c.ShiftCode)
			if code == "" || len(code) > maxShiftCodeLength {
				return out, invalid(field+".shift_code", "Kode shift harus 1 sampai 20 karakter")
			}
		}
		if c.IsDayOff {
			kinds++
			if period != firstPeriod {
				return out, invalid(field+".period_no", "Hari libur hanya memakai periode 1")
			}
		}
		if c.WorkMode != nil {
			kinds++
			mode = string(*c.WorkMode)
		}
		if kinds != 1 {
			return out, invalid(field, "Isi tepat satu: shift, hari libur, atau tempat kerja")
		}
		if c.WfaAreaId != nil {
			if c.WorkMode == nil || *c.WorkMode != contract.WFA {
				return out, invalid(field+".wfa_area_id", "Area WFA hanya untuk tempat kerja WFA")
			}
			if !areas[*c.WfaAreaId] {
				return out, invalid(field+".wfa_area_id", "Area WFA tidak ditemukan atau tidak aktif")
			}
			area = *c.WfaAreaId
		}
		sl := slot{c.EmployeeId, c.DayNo}
		if seen[key{sl, period}] {
			return out, unprocessable("Dua sel Siklus untuk anggota, hari, dan periode yang sama", codeDuplicateEntry,
				[]issue{{Field: field, Message: "Sel ganda untuk anggota, hari, dan periode yang sama"}})
		}
		seen[key{sl, period}] = true
		periods[sl] = append(periods[sl], period)
		dayOff[sl] = dayOff[sl] || c.IsDayOff
		out.cells.EmployeeIds = append(out.cells.EmployeeIds, c.EmployeeId)
		out.cells.DayNos = append(out.cells.DayNos, int32(c.DayNo)) //nolint:gosec // the day number is checked against 7 x weeks above
		out.cells.PeriodNos = append(out.cells.PeriodNos, int32(period))
		out.cells.ShiftCodes = append(out.cells.ShiftCodes, code)
		out.cells.DayOffs = append(out.cells.DayOffs, c.IsDayOff)
		out.cells.WorkModes = append(out.cells.WorkModes, mode)
		out.cells.AreaIds = append(out.cells.AreaIds, area)
	}
	for sl, list := range periods {
		slices.Sort(list)
		if len(list) > 1 && dayOff[sl] {
			return out, invalid("cells", "Hari libur tidak boleh bersama sel lain pada hari yang sama")
		}
		for i, p := range list {
			if p != i+firstPeriod {
				return out, invalid("cells", "Periode harus berurutan 1 sampai k tanpa lompatan")
			}
		}
	}
	return out, nil
}

// cycleAreas returns the Area WFA ids that a cell may hold: the item exists in the list kind and is active, or the
// stored Siklus already holds it.
func (s *Service) cycleAreas(ctx context.Context, q *store.Queries, cells []contract.ScheduleCycleCell, kept map[string]bool) (map[string]bool, error) {
	var want []string
	for _, c := range cells {
		if c.WfaAreaId != nil {
			want = append(want, *c.WfaAreaId)
		}
	}
	out := map[string]bool{}
	if len(want) == 0 {
		return out, nil
	}
	rows, err := q.ListWfaAreas(ctx, want)
	if err != nil {
		return nil, fmt.Errorf("list areas: %w", err)
	}
	for _, r := range rows {
		out[r.ID] = r.Active || kept[r.ID]
	}
	return out, nil
}

// writeCycleBody replaces the members and the cells of a Siklus. The cells are template rows, so the replace is a
// delete and a batch insert (data.md → Siklus).
func writeCycleBody(ctx context.Context, q *store.Queries, cycleID string, b cycleBatch) error {
	if err := q.DeleteCycleMembers(ctx, cycleID); err != nil {
		return fmt.Errorf("clear members: %w", err)
	}
	if err := q.InsertCycleMembers(ctx, store.InsertCycleMembersParams{CycleID: cycleID, EmployeeIds: b.members}); err != nil {
		return fmt.Errorf("insert members: %w", err)
	}
	if len(b.cells.EmployeeIds) == 0 {
		return nil
	}
	b.cells.CycleID = cycleID
	if err := q.InsertCycleCells(ctx, b.cells); err != nil {
		return fmt.Errorf("insert cells: %w", err)
	}
	return nil
}

// CreateCycle adds a Siklus with its members and cells (BR52). It answers the id. A retry with the same key and body
// answers the same id. 409 CYCLE_NAME_TAKEN, 404 for another location (BR24), 422 for a bad body.
func (s *Service) CreateCycle(ctx context.Context, in contract.RequestScheduleCycleCreate) (string, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return "", err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return "", err
	}
	q := store.New(s.pool)
	loc, err := q.GetLocation(ctx, in.LocationId)
	if isNoRows(err) {
		return "", httpx.NotFound(locationNotFoundMsg, "")
	}
	if err != nil {
		return "", fmt.Errorf("read location: %w", err)
	}
	if err := s.authorizeCycleWrite(ctx, q, user, scope, loc.CompanyID, loc.ID); err != nil {
		return "", httpx.NotFound(locationNotFoundMsg, "")
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "cycle.create", struct {
		Location, Name string
		Weeks          int
		Anchor         string
		Members        []string
		Cells          []contract.ScheduleCycleCell
	}{loc.ID, in.Name, in.Weeks, in.AnchorDate.Format(time.DateOnly), in.Members, in.Cells})
	if err != nil {
		return "", err
	}
	var id string
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if id, err = req.begin(ctx, q, resultTypeCycle); err != nil || id != "" {
			return err
		}
		batch, err := s.checkCycleBody(ctx, tx, loc.CompanyID, in.Weeks, in.Members, in.Cells, nil)
		if err != nil {
			return err
		}
		id, err = q.InsertCycle(ctx, store.InsertCycleParams{
			LocationID: loc.ID, Name: strings.TrimSpace(in.Name), Weeks: int32(in.Weeks), AnchorDate: pgDate(dayOf(in.AnchorDate.Time)), AccountID: user.ID, //nolint:gosec // weeks is checked against the Settings maximum
		})
		if db.ErrorCode(err) == pgUniqueViolation {
			return httpx.Conflict("Nama Siklus sudah dipakai di lokasi ini", codeCycleNameTaken, nil)
		}
		if err != nil {
			return fmt.Errorf("insert cycle: %w", err)
		}
		if err := writeCycleBody(ctx, q, id, batch); err != nil {
			return err
		}
		if err := req.finish(ctx, q, resultTypeCycle, id); err != nil {
			return fmt.Errorf("store request: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Create,
			fmt.Sprintf(`Siklus "%s" di %s dibuat: %d minggu, %d anggota`, in.Name, loc.Code, in.Weeks, len(in.Members)))
	})
	return id, err
}

// ReplaceCycle replaces the header, the members, and the cells of a Siklus under its row version (D12). The location
// never changes. 409 STALE_VERSION or CYCLE_NAME_TAKEN.
func (s *Service) ReplaceCycle(ctx context.Context, id string, in contract.RequestScheduleCycleReplace) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return err
	}
	head, err := store.New(s.pool).GetCycle(ctx, id)
	if isNoRows(err) {
		return notFoundCycle()
	}
	if err != nil {
		return fmt.Errorf("read cycle: %w", err)
	}
	if err := s.authorizeCycleWrite(ctx, store.New(s.pool), user, scope, head.CompanyID, head.LocationID); err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		row, err := q.LockCycle(ctx, id)
		if err != nil {
			return fmt.Errorf("lock cycle: %w", err)
		}
		if int(row.RowVersion) != in.RowVersion {
			return httpx.Conflict("Siklus telah berubah; muat ulang halaman", codeStaleVersion, nil)
		}
		kept := map[string]bool{}
		stored, err := q.ListCycleCells(ctx, id)
		if err != nil {
			return fmt.Errorf("list cells: %w", err)
		}
		for _, c := range stored {
			if c.WfaAreaID.Valid {
				kept[c.WfaAreaID.String] = true
			}
		}
		batch, err := s.checkCycleBody(ctx, tx, head.CompanyID, in.Weeks, in.Members, in.Cells, kept)
		if err != nil {
			return err
		}
		n, err := q.UpdateCycleHeader(ctx, store.UpdateCycleHeaderParams{
			ID: id, Name: strings.TrimSpace(in.Name), Weeks: int32(in.Weeks), AnchorDate: pgDate(dayOf(in.AnchorDate.Time)), //nolint:gosec // weeks is checked against the Settings maximum
			AccountID: user.ID, RowVersion: int32(in.RowVersion), //nolint:gosec // the spec bounds the row version
		})
		if db.ErrorCode(err) == pgUniqueViolation {
			return httpx.Conflict("Nama Siklus sudah dipakai di lokasi ini", codeCycleNameTaken, nil)
		}
		if err != nil {
			return fmt.Errorf("update cycle: %w", err)
		}
		if n != 1 {
			return httpx.Conflict("Siklus telah berubah; muat ulang halaman", codeStaleVersion, nil)
		}
		if err := writeCycleBody(ctx, q, id, batch); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update,
			fmt.Sprintf(`Siklus "%s" di %s disimpan: %d minggu, %d anggota`, in.Name, head.LocationCode, in.Weeks, len(in.Members)))
	})
}

// SetCycleActive activates or deactivates a Siklus (BR52, AC129). A repeat finds the same state and changes nothing.
// A deactivated Siklus stays readable and its earlier entries stay.
func (s *Service) SetCycleActive(ctx context.Context, id string, active bool) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return err
	}
	head, err := store.New(s.pool).GetCycle(ctx, id)
	if isNoRows(err) {
		return notFoundCycle()
	}
	if err != nil {
		return fmt.Errorf("read cycle: %w", err)
	}
	if err := s.authorizeCycleWrite(ctx, store.New(s.pool), user, scope, head.CompanyID, head.LocationID); err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockCycle(ctx, id); err != nil {
			return fmt.Errorf("lock cycle: %w", err)
		}
		n, err := q.SetCycleActive(ctx, store.SetCycleActiveParams{ID: id, Active: active, AccountID: user.ID})
		if err != nil {
			return fmt.Errorf("set cycle state: %w", err)
		}
		if n == 0 {
			return nil
		}
		state := "dinonaktifkan"
		if active {
			state = "diaktifkan"
		}
		return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf(`Siklus "%s" di %s %s`, head.Name, head.LocationCode, state))
	})
}

// GetCycle answers a Siklus with its members and cells. 404 outside the access rules (BR21, BR24).
func (s *Service) GetCycle(ctx context.Context, id string) (contract.ResponseScheduleCycle, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleCycle{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseScheduleCycle{}, err
	}
	q := store.New(s.pool)
	head, err := q.GetCycle(ctx, id)
	if isNoRows(err) {
		return contract.ResponseScheduleCycle{}, notFoundCycle()
	}
	if err != nil {
		return contract.ResponseScheduleCycle{}, fmt.Errorf("read cycle: %w", err)
	}
	if err := s.authorizeCycleRead(ctx, q, user, scope, head.CompanyID, head.LocationID); err != nil {
		return contract.ResponseScheduleCycle{}, err
	}
	members, err := q.ListCycleMembers(ctx, id)
	if err != nil {
		return contract.ResponseScheduleCycle{}, fmt.Errorf("list members: %w", err)
	}
	cells, err := q.ListCycleCells(ctx, id)
	if err != nil {
		return contract.ResponseScheduleCycle{}, fmt.Errorf("list cells: %w", err)
	}
	out := contract.ResponseScheduleCycle{
		Id: head.ID, Name: head.Name, Weeks: int(head.Weeks), AnchorDate: openapi_types.Date{Time: head.AnchorDate.Time},
		Active: head.Active, RowVersion: int(head.RowVersion), UpdatedAt: jsontime.Time(head.UpdatedAt.Time),
		Location: contract.ScheduleLocationRef{Id: head.LocationID, CompanyId: head.CompanyID, Code: head.LocationCode, Name: head.LocationName, TimeZone: head.TimeZone},
		Members:  make([]contract.ScheduleEmployeeRef, 0, len(members)), Cells: make([]contract.ResponseScheduleCycleCell, 0, len(cells)),
	}
	for _, m := range members {
		out.Members = append(out.Members, contract.ScheduleEmployeeRef{Id: m.ID, EmployeeNumber: m.EmployeeNumber, Name: m.FullName})
	}
	for _, c := range cells {
		cell := contract.ResponseScheduleCycleCell{
			EmployeeId: c.EmployeeID, DayNo: int(c.DayNo), PeriodNo: ptr(int(c.PeriodNo)), IsDayOff: c.IsDayOff,
		}
		if c.ShiftCode.Valid {
			cell.ShiftCode = ptr(c.ShiftCode.String)
		}
		if c.WorkMode != "" {
			cell.WorkMode = ptr(contract.ScheduleWorkMode(c.WorkMode))
		}
		if c.WfaAreaID.Valid {
			cell.WfaAreaId, cell.WfaAreaName = ptr(c.WfaAreaID.String), ptr(c.WfaAreaName)
		}
		out.Cells = append(out.Cells, cell)
	}
	return out, nil
}

// ListCycles answers one page of the Siklus inside the company scope. A team lead sees its own location only (BR24).
func (s *Service) ListCycles(ctx context.Context, in CycleListQuery) (contract.ResponseScheduleCycleList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleCycleList{}, err
	}
	all, ids, err := s.listScope(ctx)
	if err != nil {
		return contract.ResponseScheduleCycleList{}, err
	}
	q := store.New(s.pool)
	params := store.ListCyclesParams{
		ScopeAll: all, CompanyIds: ids, LocationID: in.LocationID, Search: in.Search, Skip: skipOf(in.Page, in.Take), Take: in.Take,
	}
	if in.Active != nil {
		params.Active = pgtype.Bool{Bool: *in.Active, Valid: true}
	}
	if ownLocationOnly(user) {
		params.RestrictLocation = true
		own, err := q.ActorPlacementLocation(ctx, store.ActorPlacementLocationParams{AccountID: user.ID, OnDate: s.today()})
		if err != nil && !isNoRows(err) {
			return contract.ResponseScheduleCycleList{}, fmt.Errorf("read placement of the actor: %w", err)
		}
		params.OwnLocationID = own
	}
	rows, err := q.ListCycles(ctx, params)
	if err != nil {
		return contract.ResponseScheduleCycleList{}, fmt.Errorf("list cycles: %w", err)
	}
	out := contract.ResponseScheduleCycleList{
		Items: make([]contract.ResponseScheduleCycleListItem, 0, len(rows)), Page: int(in.Page), Take: int(in.Take), Query: in.Echo,
	}
	for _, r := range rows {
		out.Items = append(out.Items, contract.ResponseScheduleCycleListItem{
			Id: r.ID, Name: r.Name, Weeks: int(r.Weeks), AnchorDate: openapi_types.Date{Time: r.AnchorDate.Time}, Active: r.Active,
			MemberCount: int(r.MemberCount), RowVersion: int(r.RowVersion),
			Location: contract.ScheduleLocationRef{Id: r.LocationID, CompanyId: r.CompanyID, Code: r.LocationCode, Name: r.LocationName, TimeZone: r.TimeZone},
		})
		out.Total = int(r.Total)
	}
	return out, nil
}
