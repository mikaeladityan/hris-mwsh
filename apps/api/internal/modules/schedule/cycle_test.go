package schedule_test

import (
	"context"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const keyCycleMaxWeeks = "schedule.cycle.max_weeks"

// cycleEnv is newEnv with the Settings maximum of weeks of a Siklus set to 8.
func cycleEnv(t testing.TB) *env {
	e := newEnv(t)
	e.exec(`DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, keyCycleMaxWeeks)
	e.exec(`DELETE FROM settings_parameters WHERE key = $1`, keyCycleMaxWeeks)
	e.exec(`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ($1, 'schedule', $1, 'integer'::settings_value_type, '{}', ARRAY['global','company','location']::settings_scope_level[], now())`, keyCycleMaxWeeks)
	e.exec(`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ($1, 'global', '8'::jsonb, '2020-01-01'::date, now())`, keyCycleMaxWeeks)
	return e
}

// members adds n ACTIVE employees of the company at the location.
func (e *env) members(n int) []string {
	e.t.Helper()
	out := make([]string, n)
	for i := range out {
		out[i] = e.employee(e.company, e.location, "ACTIVE")
	}
	return out
}

// weeksCells builds the cells of a team over the weeks: Monday to Saturday for each member (6 days a week), Wednesday
// WFO, Thursday WFA with the area, the other days alternate by member.
func weeksCells(members []string, weeks int, area string) []contract.ScheduleCycleCell {
	var cells []contract.ScheduleCycleCell
	for i, m := range members {
		for d := 1; d <= weeks*7; d++ {
			weekday := (d-1)%7 + 1
			if weekday == 7 {
				continue
			}
			c := contract.ScheduleCycleCell{EmployeeId: m, DayNo: d}
			mode := contract.WFO
			switch {
			case weekday == 4:
				mode = contract.WFA
				c.WfaAreaId = ptr(area)
			case weekday != 3 && (weekday+i)%2 == 0:
				mode = contract.WFA
			}
			c.WorkMode = &mode
			cells = append(cells, c)
		}
	}
	return cells
}

func (e *env) cycleIn(ctx context.Context, location, name string, weeks int, members []string, cells []contract.ScheduleCycleCell) (string, error) {
	return e.svc.CreateCycle(ctx, contract.RequestScheduleCycleCreate{
		IdempotencyKey: key(), LocationId: location, Name: name, Weeks: weeks, AnchorDate: date("2026-12-21"), Members: members, Cells: cells,
	})
}

func (e *env) mustCycle(name string, weeks int, members []string, cells []contract.ScheduleCycleCell) string {
	e.t.Helper()
	id, err := e.cycleIn(e.ctx, e.location, name, weeks, members, cells)
	if err != nil {
		e.t.Fatalf("create cycle %q: %v", name, err)
	}
	return id
}

func replaceOf(c contract.ResponseScheduleCycle, cells []contract.ScheduleCycleCell) contract.RequestScheduleCycleReplace {
	ids := make([]string, 0, len(c.Members))
	for _, m := range c.Members {
		ids = append(ids, m.Id)
	}
	return contract.RequestScheduleCycleReplace{
		RowVersion: c.RowVersion, Name: c.Name, Weeks: c.Weeks, AnchorDate: c.AnchorDate, Members: ids, Cells: cells,
	}
}

// AC112 (BR52, BR59): the Siklus "Tim IT" of 4 weeks holds 4 members and 96 cells. A day number above 7 x weeks, weeks
// above the Settings maximum, and a member of another company answer 422. A second name in another letter case answers
// 409. A shift code that no SHIFT version holds is accepted.
func TestAC112_ACycleHoldsMembersAndCellsWithinTheLimits(t *testing.T) {
	e := cycleEnv(t)
	area := e.areaItem("OFFICE1", true)
	team := e.members(4)
	cells := weeksCells(team, 4, area)
	id := e.mustCycle("Tim IT", 4, team, cells)

	got, err := e.svc.GetCycle(e.ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(got.Members) != 4 || len(got.Cells) != 96 || got.Weeks != 4 || !got.Active || got.RowVersion != 1 {
		t.Fatalf("cycle = %d members, %d cells, weeks %d, active %v, version %d; want 4, 96, 4, true, 1",
			len(got.Members), len(got.Cells), got.Weeks, got.Active, got.RowVersion)
	}
	if got.Location.Id != e.location || got.AnchorDate.Format("2006-01-02") != "2026-12-21" {
		t.Fatalf("location %s anchor %s", got.Location.Id, got.AnchorDate.Format("2006-01-02"))
	}

	over := append(append([]contract.ScheduleCycleCell{}, cells...), contract.ScheduleCycleCell{EmployeeId: team[0], DayNo: 29, IsDayOff: true})
	_, err = e.cycleIn(e.ctx, e.location, "Hari 29", 4, team, over)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	_, err = e.cycleIn(e.ctx, e.location, "Sembilan", 9, team, nil)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	outsider := e.employee(e.other, "", "ACTIVE")
	_, err = e.cycleIn(e.ctx, e.location, "Asing", 4, []string{team[0], outsider}, nil)
	wantErr(t, err, 422, "EMPLOYEE_COMPANY")
	_, err = e.cycleIn(e.ctx, e.location, "tim it", 4, team, nil)
	wantErr(t, err, 409, "CYCLE_NAME_TAKEN")
	if _, err := e.cycleIn(e.ctx, e.location, "Toko", 1, team[:1],
		[]contract.ScheduleCycleCell{{EmployeeId: team[0], DayNo: 1, ShiftCode: ptr("NOSUCH")}}); err != nil {
		t.Fatalf("an unknown shift code must be accepted: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM schedule_cycles`); n != 2 {
		t.Fatalf("cycles = %d, want 2: a refused request must write nothing", n)
	}
}

// AC112 (cell rules, BR46, BR49, BR62): one value per cell, the area only with WFA, a day off alone in period 1, periods
// 1 to k, and no duplicate cell.
func TestCycleCellRules(t *testing.T) {
	e := cycleEnv(t)
	area := e.areaItem("OFFICE1", true)
	closed := e.areaItem("CLOSED", false)
	m := e.members(2)
	wfo, wfa := contract.WFO, contract.WFA
	cases := map[string][]contract.ScheduleCycleCell{
		"two values":        {{EmployeeId: m[0], DayNo: 1, ShiftCode: ptr("P"), WorkMode: &wfo}},
		"no value":          {{EmployeeId: m[0], DayNo: 1}},
		"area with WFO":     {{EmployeeId: m[0], DayNo: 1, WorkMode: &wfo, WfaAreaId: &area}},
		"inactive area":     {{EmployeeId: m[0], DayNo: 1, WorkMode: &wfa, WfaAreaId: &closed}},
		"unknown area":      {{EmployeeId: m[0], DayNo: 1, WorkMode: &wfa, WfaAreaId: ptr("00000000-0000-4000-8000-000000000000")}},
		"day off period 2":  {{EmployeeId: m[0], DayNo: 1, IsDayOff: true, PeriodNo: ptr(2)}},
		"day off and shift": {{EmployeeId: m[0], DayNo: 1, IsDayOff: true}, {EmployeeId: m[0], DayNo: 1, ShiftCode: ptr("P"), PeriodNo: ptr(2)}},
		"period gap":        {{EmployeeId: m[0], DayNo: 1, ShiftCode: ptr("P")}, {EmployeeId: m[0], DayNo: 1, ShiftCode: ptr("S"), PeriodNo: ptr(3)}},
		"period 4":          {{EmployeeId: m[0], DayNo: 1, ShiftCode: ptr("P"), PeriodNo: ptr(4)}},
		"duplicate":         {{EmployeeId: m[0], DayNo: 1, ShiftCode: ptr("P")}, {EmployeeId: m[0], DayNo: 1, ShiftCode: ptr("S")}},
		"not a member":      {{EmployeeId: m[1], DayNo: 1, ShiftCode: ptr("P")}},
	}
	for name, cells := range cases {
		_, err := e.cycleIn(e.ctx, e.location, "Aturan "+name, 1, m[:1], cells)
		if err == nil {
			t.Errorf("%s: want 422, got nil", name)
			continue
		}
		code := "VALIDATION_ERROR"
		if name == "duplicate" {
			code = "DUPLICATE_ENTRY"
		}
		wantErr(t, err, 422, code)
	}
	ok := []contract.ScheduleCycleCell{
		{EmployeeId: m[0], DayNo: 1, ShiftCode: ptr("P")}, {EmployeeId: m[0], DayNo: 1, ShiftCode: ptr("S"), PeriodNo: ptr(2)},
		{EmployeeId: m[0], DayNo: 2, WorkMode: &wfa, WfaAreaId: &area}, {EmployeeId: m[0], DayNo: 3, IsDayOff: true},
	}
	id := e.mustCycle("Lolos", 1, m[:1], ok)
	got, _ := e.svc.GetCycle(e.ctx, id)
	if len(got.Cells) != 4 || got.Cells[2].WfaAreaName == nil || *got.Cells[2].WfaAreaName != "OFFICE1" {
		t.Fatalf("cells = %+v", got.Cells)
	}
}

// D12 and the idempotency of S11: a replace needs the current row version; a retry of a create returns the same Siklus.
func TestCycleReplaceAndIdempotency(t *testing.T) {
	e := cycleEnv(t)
	team := e.members(3)
	area := e.areaItem("OFFICE1", true)
	id := e.mustCycle("Tim A", 2, team, weeksCells(team, 2, area))
	e.mustCycle("Tim B", 1, team[:1], nil)
	cur, _ := e.svc.GetCycle(e.ctx, id)

	in := replaceOf(cur, weeksCells(team[:2], 2, area))
	in.Members = []string{team[0], team[1]}
	if err := e.svc.ReplaceCycle(e.ctx, id, in); err != nil {
		t.Fatalf("replace: %v", err)
	}
	next, _ := e.svc.GetCycle(e.ctx, id)
	if next.RowVersion != 2 || len(next.Members) != 2 || len(next.Cells) != 24 {
		t.Fatalf("after replace = version %d, %d members, %d cells; want 2, 2, 24", next.RowVersion, len(next.Members), len(next.Cells))
	}
	wantErr(t, e.svc.ReplaceCycle(e.ctx, id, in), 409, "STALE_VERSION")
	taken := replaceOf(next, nil)
	taken.Name = "TIM b"
	wantErr(t, e.svc.ReplaceCycle(e.ctx, id, taken), 409, "CYCLE_NAME_TAKEN")
	if after, _ := e.svc.GetCycle(e.ctx, id); after.RowVersion != 2 || len(after.Cells) != 24 {
		t.Fatalf("a refused replace changed the Siklus: version %d, %d cells", after.RowVersion, len(after.Cells))
	}

	req := contract.RequestScheduleCycleCreate{
		IdempotencyKey: key(), LocationId: e.location, Name: "Sekali", Weeks: 1, AnchorDate: date("2026-12-21"), Members: team[:1],
	}
	first, err := e.svc.CreateCycle(e.ctx, req)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	again, err := e.svc.CreateCycle(e.ctx, req)
	if err != nil || again != first {
		t.Fatalf("retry = %q, %v; want %q", again, err, first)
	}
	req.Name = "Lain"
	_, err = e.svc.CreateCycle(e.ctx, req)
	wantErr(t, err, 409, "IDEMPOTENCY_KEY_REUSED")
	if n := e.count(`SELECT count(*) FROM schedule_cycles WHERE name IN ('Sekali', 'Lain')`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// AC113 and AB19 (BR52, BR24, BR21): a team lead of Office 1 writes and reads its own location only; another location
// of the same company answers 404; a holder of schedule:read alone reads every location of the access list; a company
// outside the access list is 404 and absent from the list.
func TestAC113_TheOwnLocationRuleAndTheCompanyScope(t *testing.T) {
	e := cycleEnv(t)
	lead := e.employee(e.company, e.location, "ACTIVE")
	leadCtx := managerCtx(e.accountOf(lead))
	second := e.secondLocation()
	team := e.members(2)

	own := e.mustCycle("Kantor 1", 1, team, nil)
	if _, err := e.cycleIn(leadCtx, e.location, "Lead di Kantor 1", 1, team, nil); err != nil {
		t.Fatalf("the lead writes its own location: %v", err)
	}
	_, err := e.cycleIn(leadCtx, second, "Lead di lokasi lain", 1, team, nil)
	wantErr(t, err, 404, "NOT_FOUND")
	atSecond, err := e.cycleIn(e.ctx, second, "Kantor 2", 1, team, nil)
	if err != nil {
		t.Fatalf("manager writes the second location: %v", err)
	}
	// AB19: the lead cannot read, replace, or deactivate a Siklus of another location.
	_, err = e.svc.GetCycle(leadCtx, atSecond)
	wantErr(t, err, 404, "NOT_FOUND")
	cur, _ := e.svc.GetCycle(e.ctx, atSecond)
	wantErr(t, e.svc.ReplaceCycle(leadCtx, atSecond, replaceOf(cur, nil)), 404, "NOT_FOUND")
	wantErr(t, e.svc.SetCycleActive(leadCtx, atSecond, false), 404, "NOT_FOUND")
	if after, _ := e.svc.GetCycle(e.ctx, atSecond); !after.Active || after.RowVersion != 1 {
		t.Fatal("a refused write changed the Siklus of another location")
	}
	page, err := e.svc.ListCycles(leadCtx, cycleList(""))
	if err != nil || page.Total != 2 {
		t.Fatalf("the lead list = %d, %v; want 2 (own location only)", page.Total, err)
	}

	// An actor without an employee has no location: 404.
	noEmployee := auth.WithUser(context.Background(), auth.User{ID: "acc", Email: "acc@example.test", Perms: []string{rbac.ScheduleRosterManage, rbac.ScheduleRead, rbac.CompanyAccessAll}})
	_, err = e.svc.GetCycle(noEmployee, own)
	wantErr(t, err, 404, "NOT_FOUND")

	// A holder of schedule:read alone reads all locations of the access list.
	reader := auth.WithUser(context.Background(), auth.User{ID: "acc", Email: "acc@example.test", Perms: []string{rbac.ScheduleRead, rbac.CompanyAccessAll}})
	if _, err := e.svc.GetCycle(reader, atSecond); err != nil {
		t.Fatalf("a read-only holder reads: %v", err)
	}
	if page, err := e.svc.ListCycles(reader, cycleList("")); err != nil || page.Total != 3 {
		t.Fatalf("the reader list = %d, %v; want 3", page.Total, err)
	}

	// A company outside the access list is 404 and left out of the list.
	otherLoc := e.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		SELECT $1, 'LB', 'LB', location_type_id, 'Asia/Jakarta', now() FROM locations WHERE id = $2 RETURNING id`, e.other, e.location)
	foreign, err := e.cycleIn(e.ctx, otherLoc, "Perusahaan B", 1, []string{e.employee(e.other, "", "ACTIVE")}, nil)
	if err != nil {
		t.Fatalf("manager writes company B: %v", err)
	}
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, e.accountOf(lead), e.company)
	scoped := auth.WithUser(context.Background(), auth.User{ID: e.accountOf(lead), Email: "x@example.test", Perms: []string{rbac.ScheduleRead, rbac.ScheduleManage}})
	_, err = e.svc.GetCycle(scoped, foreign)
	wantErr(t, err, 404, "NOT_FOUND")
	wantErr(t, e.svc.SetCycleActive(scoped, foreign, false), 404, "NOT_FOUND")
	if page, err := e.svc.ListCycles(scoped, cycleList("")); err != nil || page.Total != 3 {
		t.Fatalf("the scoped list = %d, %v; want 3 without company B", page.Total, err)
	}
}

func cycleList(search string) schedule.CycleListQuery {
	return schedule.CycleListQuery{Search: search, Page: 1, Take: 25}
}

// AC129 (BR52, D11): a deactivated Siklus stays readable with its cells, a repeat answers 200, the list filters on the
// state, and the module has no delete route for it.
func TestAC129_ACycleIsDeactivatedNeverDeleted(t *testing.T) {
	e := cycleEnv(t)
	team := e.members(2)
	area := e.areaItem("OFFICE1", true)
	id := e.mustCycle("Tim IT", 1, team, weeksCells(team, 1, area))

	if err := e.svc.SetCycleActive(e.ctx, id, false); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if err := e.svc.SetCycleActive(e.ctx, id, false); err != nil {
		t.Fatalf("a repeat must answer 200: %v", err)
	}
	got, err := e.svc.GetCycle(e.ctx, id)
	if err != nil || got.Active || len(got.Cells) != 12 || len(got.Members) != 2 {
		t.Fatalf("after deactivate = %+v, %v; want inactive and readable with 12 cells", got.Active, err)
	}
	if got.RowVersion != 2 {
		t.Fatalf("row version = %d, want 2: the repeat changes nothing", got.RowVersion)
	}
	off := false
	if page, _ := e.svc.ListCycles(e.ctx, schedule.CycleListQuery{Active: &off, Page: 1, Take: 25}); page.Total != 1 || page.Items[0].MemberCount != 2 {
		t.Fatalf("inactive list = %+v", page)
	}
	if err := e.svc.SetCycleActive(e.ctx, id, true); err != nil {
		t.Fatalf("activate: %v", err)
	}
	// One row for the create, one for the deactivation (the repeat writes none), one for the activation.
	if n := e.count(`SELECT count(*) FROM logging_activities`); n != 3 {
		t.Fatalf("activity rows = %d, want 3", n)
	}
}
