package schedule_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// today is the fixed clock of every test: 2027-03-10, 12:00 UTC. It is 2027-03-10 at the Jakarta locations.
var clock = time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)

type env struct {
	t        testing.TB
	pool     *pgxpool.Pool
	svc      *schedule.Service
	company  string
	other    string
	location string
	ctx      context.Context
	seq      int
}

func newEnv(t testing.TB) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	e := &env{t: t, pool: pool}
	e.exec(`TRUNCATE schedule_cycles, schedule_roster_warn_reasons, schedule_roster_entries, schedule_rosters, schedule_shifts, schedule_pattern_days,
		schedule_pattern_versions, schedule_assignments, schedule_patterns, schedule_requests CASCADE`)
	dbtest.ResetAccessData(t, pool)
	e.exec(`DELETE FROM logging_activities`)
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
	e.exec(`DELETE FROM locations`)
	e.exec(`DELETE FROM companies`)
	dbtest.SeedBase(t, pool, nil)
	e.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('location_type') ON CONFLICT DO NOTHING`)
	locType := e.str(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('location_type', 'SCH_LT', 'SCH_LT', true, now())
		ON CONFLICT (kind, code) DO UPDATE SET active = true RETURNING id`)
	e.company = e.str(`INSERT INTO companies (code, legal_name, updated_at) VALUES ('SCA', 'SCA', now()) RETURNING id`)
	e.other = e.str(`INSERT INTO companies (code, legal_name, updated_at) VALUES ('SCB', 'SCB', now()) RETURNING id`)
	e.location = e.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'LA', 'LA', $2, 'Asia/Jakarta', now()) RETURNING id`, e.company, locType)
	e.svc = schedule.NewService(pool, slog.Default(), func() time.Time { return clock }, "Asia/Jakarta")
	e.ctx = auth.WithUser(context.Background(), auth.User{ID: "acc", Email: "acc@example.test", Perms: []string{rbac.CompanyAccessAll, rbac.ScheduleManage}})
	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (e *env) str(sql string, args ...any) string {
	e.t.Helper()
	var out string
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		e.t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("query %q: %v", sql, err)
	}
	return n
}

func date(s string) openapi_types.Date {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return openapi_types.Date{Time: d}
}

func key() string { return uuid.NewString() }

func ptr[T any](v T) *T { return &v }

func shift(code, start, end string) contract.ScheduleShiftInput {
	return contract.ScheduleShiftInput{Code: code, Name: "Shift " + code, StartTime: start, EndTime: end, BreakMinutes: 60, BreakPaid: false}
}

func fixedDays() *[]contract.ScheduleDay {
	days := make([]contract.ScheduleDay, 0, 7)
	for wd := 1; wd <= 7; wd++ {
		if wd >= 6 {
			days = append(days, contract.ScheduleDay{Weekday: wd, IsDayOff: true})
			continue
		}
		days = append(days, contract.ScheduleDay{Weekday: wd, StartTime: ptr("08:00"), EndTime: ptr("17:00"), BreakMinutes: 60})
	}
	return &days
}

func (e *env) createShiftPattern(name, from string, shifts ...contract.ScheduleShiftInput) string {
	e.t.Helper()
	id, err := e.svc.CreatePattern(e.ctx, contract.RequestSchedulePatternCreate{
		CompanyId: e.company, IdempotencyKey: key(), Name: name, PatternType: contract.SchedulePatternTypeSHIFT,
		Shifts: &shifts, ValidFrom: date(from),
	})
	if err != nil {
		e.t.Fatalf("create pattern: %v", err)
	}
	return id
}

func (e *env) versions(patternID string) []contract.ScheduleVersion {
	e.t.Helper()
	p, err := e.svc.GetPattern(e.ctx, patternID)
	if err != nil {
		e.t.Fatalf("get pattern: %v", err)
	}
	return p.Versions
}

// versionAt returns the id and row version of the live version that starts on the date.
func (e *env) versionAt(patternID, from string) (string, int) {
	e.t.Helper()
	for _, v := range e.versions(patternID) {
		if v.ValidFrom.Format(time.DateOnly) == from && v.CancelledAt == nil {
			return v.Id, v.RowVersion
		}
	}
	e.t.Fatalf("no live version from %s", from)
	return "", 0
}

func wantErr(t testing.TB, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("want AppError %d %q, got %v", status, code, err)
	}
	if app.Status != status || app.Code != code {
		t.Fatalf("want %d %q, got %d %q (%s)", status, code, app.Status, app.Code, app.Message)
	}
}

func (e *env) updateInput(rowVersion int, from string, shifts ...contract.ScheduleShiftInput) contract.RequestScheduleVersionUpdate {
	return contract.RequestScheduleVersionUpdate{RowVersion: rowVersion, ValidFrom: date(from), Shifts: &shifts}
}

// AC1: a FIXED pattern is created with seven days and one version, and is read back.
func TestCreatePatternFixed(t *testing.T) {
	e := newEnv(t)
	id, err := e.svc.CreatePattern(e.ctx, contract.RequestSchedulePatternCreate{
		CompanyId: e.company, IdempotencyKey: key(), Name: "Kantor", PatternType: contract.SchedulePatternTypeFIXED,
		Days: fixedDays(), ValidFrom: date("2027-04-01"),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	p, err := e.svc.GetPattern(e.ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if p.Name != "Kantor" || len(p.Versions) != 1 {
		t.Fatalf("pattern = %+v", p)
	}
	if n := e.count(`SELECT count(*) FROM schedule_pattern_days WHERE version_id = $1`, p.Versions[0].Id); n != 7 {
		t.Fatalf("days = %d, want 7", n)
	}
}

// AC1 (idempotency): the same key and body answer the same id; the same key with another body answers 409.
func TestCreatePatternIdempotent(t *testing.T) {
	e := newEnv(t)
	k := key()
	in := contract.RequestSchedulePatternCreate{
		CompanyId: e.company, IdempotencyKey: k, Name: "Kantor", PatternType: contract.SchedulePatternTypeFIXED,
		Days: fixedDays(), ValidFrom: date("2027-04-01"),
	}
	first, err := e.svc.CreatePattern(e.ctx, in)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := e.svc.CreatePattern(e.ctx, in)
	if err != nil || second != first {
		t.Fatalf("replay = %q, %v; want %q", second, err, first)
	}
	in.Name = "Lain"
	_, err = e.svc.CreatePattern(e.ctx, in)
	wantErr(t, err, 409, "IDEMPOTENCY_KEY_REUSED")
	if n := e.count(`SELECT count(*) FROM schedule_patterns`); n != 1 {
		t.Fatalf("patterns = %d, want 1", n)
	}
}

// AC2: a name is unique in one company (409), and a company outside the scope answers 404.
func TestCreatePatternNameAndScope(t *testing.T) {
	e := newEnv(t)
	e.createShiftPattern("Pagi", "2027-04-01", shift("P", "07:00", "15:00"))
	_, err := e.svc.CreatePattern(e.ctx, contract.RequestSchedulePatternCreate{
		CompanyId: e.company, IdempotencyKey: key(), Name: "Pagi", PatternType: contract.SchedulePatternTypeSHIFT,
		Shifts: &[]contract.ScheduleShiftInput{shift("P", "07:00", "15:00")}, ValidFrom: date("2027-04-01"),
	})
	wantErr(t, err, 409, "PATTERN_NAME_TAKEN")

	scoped := auth.WithUser(context.Background(), auth.User{ID: "acc", Perms: nil})
	_, err = e.svc.CreatePattern(scoped, contract.RequestSchedulePatternCreate{
		CompanyId: e.other, IdempotencyKey: key(), Name: "X", PatternType: contract.SchedulePatternTypeSHIFT,
		Shifts: &[]contract.ScheduleShiftInput{shift("P", "07:00", "15:00")}, ValidFrom: date("2027-04-01"),
	})
	wantErr(t, err, 404, "NOT_FOUND")
}

// AC3: a body that breaks a type rule answers 422 and writes nothing.
func TestCreatePatternValidation(t *testing.T) {
	e := newEnv(t)
	cases := map[string]contract.RequestSchedulePatternCreate{
		"fixed with six days": {PatternType: contract.SchedulePatternTypeFIXED, Days: ptr((*fixedDays())[:6])},
		"shift without shift": {PatternType: contract.SchedulePatternTypeSHIFT, Shifts: &[]contract.ScheduleShiftInput{}},
		"duplicate code": {PatternType: contract.SchedulePatternTypeSHIFT, Shifts: &[]contract.ScheduleShiftInput{
			shift("A", "07:00", "15:00"), shift("A", "15:00", "23:00")}},
		"end before start": {PatternType: contract.SchedulePatternTypeSHIFT, Shifts: &[]contract.ScheduleShiftInput{shift("A", "15:00", "07:00")}},
		"substitute on shift": {PatternType: contract.SchedulePatternTypeSHIFT, SubstituteStart: ptr("08:00"), SubstituteEnd: ptr("12:00"),
			Shifts: &[]contract.ScheduleShiftInput{shift("A", "07:00", "15:00")}},
	}
	for name, in := range cases {
		in.CompanyId, in.IdempotencyKey, in.Name, in.ValidFrom = e.company, key(), "P"+name, date("2027-04-01")
		_, err := e.svc.CreatePattern(e.ctx, in)
		wantErr(t, err, 422, "VALIDATION_ERROR")
	}
	if n := e.count(`SELECT count(*) FROM schedule_patterns`); n != 0 {
		t.Fatalf("patterns = %d, want 0", n)
	}
}

// AC32, AB7 (pattern side): a version starts after today. Today is 2027-03-10.
func TestAddVersionStartDate(t *testing.T) {
	e := newEnv(t)
	id := e.createShiftPattern("Pagi", "2027-03-11", shift("P", "07:00", "15:00"))
	// The first version itself starts tomorrow; move it back so the pattern has a begun V1.
	e.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-01-01', upper(period)) WHERE pattern_id = $1`, id)

	add := func(from string) error {
		_, err := e.svc.AddVersion(e.ctx, id, contract.RequestScheduleVersionCreate{
			IdempotencyKey: key(), ValidFrom: date(from), Shifts: &[]contract.ScheduleShiftInput{shift("M", "09:00", "17:00")},
		})
		return err
	}
	wantErr(t, add("2027-03-10"), 422, "START_BEGUN")
	wantErr(t, add("2027-03-09"), 422, "START_BEGUN")
	if err := add("2027-03-11"); err != nil {
		t.Fatalf("add tomorrow: %v", err)
	}
	var end string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT upper(period)::text FROM schedule_pattern_versions WHERE pattern_id = $1 AND lower(period) = '2027-01-01'`, id).Scan(&end); err != nil {
		t.Fatalf("read end: %v", err)
	}
	if end != "2027-03-11" {
		t.Fatalf("V1 ends %s, want 2027-03-11", end)
	}
}

// AC33: a begun version is not edited. The row stays the same.
func TestUpdateVersionBegun(t *testing.T) {
	e := newEnv(t)
	id := e.createShiftPattern("Pagi", "2027-04-01", shift("P", "07:00", "15:00"))
	e.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-03-10', upper(period)) WHERE pattern_id = $1`, id)
	versionID, rv := e.versionAt(id, "2027-03-10")
	err := e.svc.UpdateVersion(e.ctx, id, versionID, e.updateInput(rv, "2027-03-20", shift("P", "08:00", "16:00")))
	wantErr(t, err, 422, "VERSION_BEGUN")
	if got := e.str(`SELECT start_time::text FROM schedule_shifts WHERE version_id = $1`, versionID); got != "07:00:00" {
		t.Fatalf("start_time = %s, want 07:00:00", got)
	}
}

// AC54, AC55: an unbegun version is cancelled with a reason; the open previous version is open-ended again.
func TestCancelVersion(t *testing.T) {
	e := newEnv(t)
	id := e.createShiftPattern("Pagi", "2027-04-01", shift("P", "07:00", "15:00"))
	e.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-01-01', upper(period)) WHERE pattern_id = $1`, id)
	if _, err := e.svc.AddVersion(e.ctx, id, contract.RequestScheduleVersionCreate{
		IdempotencyKey: key(), ValidFrom: date("2027-04-01"), Shifts: &[]contract.ScheduleShiftInput{shift("M", "09:00", "17:00")},
	}); err != nil {
		t.Fatalf("add: %v", err)
	}
	v2, _ := e.versionAt(id, "2027-04-01")
	v1, _ := e.versionAt(id, "2027-01-01")

	wantErr(t, e.svc.CancelVersion(e.ctx, id, v2, "  "), 422, "VALIDATION_ERROR")
	if err := e.svc.CancelVersion(e.ctx, id, v2, "Salah tanggal"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM schedule_pattern_versions WHERE id = $1 AND upper_inf(period)`, v1); n != 1 {
		t.Fatalf("V1 is not open-ended after the cancel")
	}
	wantErr(t, e.svc.CancelVersion(e.ctx, id, v1, "Sudah jalan"), 422, "VERSION_BEGUN")
}

// AC74: an unbegun version moves its start; the previous version follows; one activity line holds both values.
func TestUpdateVersionMoveStart(t *testing.T) {
	e := newEnv(t)
	id := e.createShiftPattern("Pagi", "2027-04-01", shift("P", "07:00", "15:00"))
	e.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-01-01', upper(period)) WHERE pattern_id = $1`, id)
	if _, err := e.svc.AddVersion(e.ctx, id, contract.RequestScheduleVersionCreate{
		IdempotencyKey: key(), ValidFrom: date("2027-04-01"), Shifts: &[]contract.ScheduleShiftInput{shift("P", "07:00", "15:00")},
	}); err != nil {
		t.Fatalf("add: %v", err)
	}
	v2, rv := e.versionAt(id, "2027-04-01")

	wantErr(t, e.svc.UpdateVersion(e.ctx, id, v2, e.updateInput(rv, "2027-03-10", shift("P", "07:00", "15:00"))), 422, "START_BEGUN")
	wantErr(t, e.svc.UpdateVersion(e.ctx, id, v2, e.updateInput(rv, "2027-01-01", shift("P", "07:00", "15:00"))), 422, "START_BEGUN")
	wantErr(t, e.svc.UpdateVersion(e.ctx, id, v2, e.updateInput(rv+5, "2027-03-20", shift("P", "07:00", "15:00"))), 409, "STALE_VERSION")

	before := e.count(`SELECT count(*) FROM logging_activities`)
	if err := e.svc.UpdateVersion(e.ctx, id, v2, e.updateInput(rv, "2027-03-20", shift("P", "07:00", "15:00"))); err != nil {
		t.Fatalf("move: %v", err)
	}
	if got := e.str(`SELECT upper(period)::text FROM schedule_pattern_versions WHERE pattern_id = $1 AND lower(period) = '2027-01-01'`, id); got != "2027-03-20" {
		t.Fatalf("V1 ends %s, want 2027-03-20", got)
	}
	if after := e.count(`SELECT count(*) FROM logging_activities`); after != before+1 {
		t.Fatalf("activity lines = %d, want %d", after-before, 1)
	}
	line := e.str(`SELECT description FROM logging_activities WHERE description LIKE 'Pola kerja "Pagi": versi diubah%'`)
	for _, want := range []string{"2027-04-01", "2027-03-20"} {
		if !contains(line, want) {
			t.Fatalf("activity line %q lacks %s", line, want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// seedEntry puts one roster entry that uses the shift, with the roster in the state.
func (e *env) seedEntry(versionID, shiftID, state, periodStart string) {
	e.t.Helper()
	e.seq++
	account := "acc-sch-" + strconv.Itoa(e.seq)
	dbtest.SeedAccount(e.t, e.pool, account, "ACTIVE", "role")
	emp := e.str(`INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', 'Test', '2026-01-01', now()) RETURNING id`, fmt.Sprintf("EMP20260101%04d", e.seq), e.company, account)
	roster := e.str(`INSERT INTO schedule_rosters (location_id, period_start, period_end, status, pattern_version_id, pattern_type,
			created_by_account_id, updated_by_account_id, updated_at)
		VALUES ($1, $2::date, $2::date + 6, $3::schedule_roster_status, $4, 'SHIFT', 'acc', 'acc', now()) RETURNING id`,
		e.location, periodStart, state, versionID)
	e.exec(`INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, shift_id, pattern_version_id, is_day_off, updated_at)
		VALUES ($1, $2, $3::date, $4, $5, false, now())`, roster, emp, periodStart, shiftID, versionID)
}

// AC79: a shift that any roster entry uses, in any roster state, keeps its code, hours, break, and presence.
func TestUpdateVersionUsedShift(t *testing.T) {
	changes := map[string]func(contract.ScheduleShiftInput) []contract.ScheduleShiftInput{
		"code": func(s contract.ScheduleShiftInput) []contract.ScheduleShiftInput {
			s.Code = "Z"
			return []contract.ScheduleShiftInput{s}
		},
		"hours": func(s contract.ScheduleShiftInput) []contract.ScheduleShiftInput {
			s.EndTime = "16:00"
			return []contract.ScheduleShiftInput{s}
		},
		"break": func(s contract.ScheduleShiftInput) []contract.ScheduleShiftInput {
			s.BreakMinutes = 30
			return []contract.ScheduleShiftInput{s}
		},
		"removal": func(contract.ScheduleShiftInput) []contract.ScheduleShiftInput {
			return []contract.ScheduleShiftInput{shift("Q", "10:00", "18:00")}
		},
	}
	for _, state := range []string{"DRAFT", "SUBMITTED", "APPROVED", "LOCKED"} {
		for change, apply := range changes {
			t.Run(state+"/"+change, func(t *testing.T) {
				e := newEnv(t)
				original := shift("P", "07:00", "15:00")
				id := e.createShiftPattern("Pagi", "2027-04-01", original)
				versionID, rv := e.versionAt(id, "2027-04-01")
				shiftID := e.str(`SELECT id FROM schedule_shifts WHERE version_id = $1 AND code = 'P'`, versionID)
				e.seedEntry(versionID, shiftID, state, "2027-04-05")

				err := e.svc.UpdateVersion(e.ctx, id, versionID, e.updateInput(rv, "2027-04-01", apply(original)...))
				wantErr(t, err, 422, "SHIFT_IN_USE")
			})
		}
	}
}

// AC79: an unused shift edits freely, and a used shift stays when the body repeats it.
func TestUpdateVersionUnusedShift(t *testing.T) {
	e := newEnv(t)
	used, spare := shift("P", "07:00", "15:00"), shift("S", "15:00", "23:00")
	id := e.createShiftPattern("Pagi", "2027-04-01", used, spare)
	versionID, rv := e.versionAt(id, "2027-04-01")
	shiftID := e.str(`SELECT id FROM schedule_shifts WHERE version_id = $1 AND code = 'P'`, versionID)
	e.seedEntry(versionID, shiftID, "DRAFT", "2027-04-05")

	spare.EndTime, spare.Name = "22:00", "Sore"
	if err := e.svc.UpdateVersion(e.ctx, id, versionID, e.updateInput(rv, "2027-04-01", used, spare)); err != nil {
		t.Fatalf("edit unused: %v", err)
	}
	if got := e.str(`SELECT id FROM schedule_shifts WHERE version_id = $1 AND code = 'P'`, versionID); got != shiftID {
		t.Fatalf("used shift id changed")
	}
	if got := e.str(`SELECT end_time::text FROM schedule_shifts WHERE version_id = $1 AND code = 'S'`, versionID); got != "22:00:00" {
		t.Fatalf("end_time = %s, want 22:00:00", got)
	}
}

// AC81: a pattern edit writes no notification (BR31).
func TestPatternWritesNoNotification(t *testing.T) {
	e := newEnv(t)
	before := e.count(`SELECT count(*) FROM notifications`)
	id := e.createShiftPattern("Pagi", "2027-04-01", shift("P", "07:00", "15:00"))
	versionID, rv := e.versionAt(id, "2027-04-01")
	if err := e.svc.UpdateVersion(e.ctx, id, versionID, e.updateInput(rv, "2027-04-02", shift("P", "08:00", "16:00"))); err != nil {
		t.Fatalf("update: %v", err)
	}
	if after := e.count(`SELECT count(*) FROM notifications`); after != before {
		t.Fatalf("notifications grew by %d", after-before)
	}
}

// q32-F1: a version cancel waits for the company lock (namespace 7_309_002), like an entry writer.
func TestCancelVersionWaitsForCompanyLock(t *testing.T) {
	e := newEnv(t)
	id := e.createShiftPattern("Pagi", "2027-04-01", shift("P", "07:00", "15:00"))
	e.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-01-01', upper(period)) WHERE pattern_id = $1`, id)
	if _, err := e.svc.AddVersion(e.ctx, id, contract.RequestScheduleVersionCreate{
		IdempotencyKey: key(), ValidFrom: date("2027-04-01"), Shifts: &[]contract.ScheduleShiftInput{shift("M", "09:00", "17:00")},
	}); err != nil {
		t.Fatalf("add: %v", err)
	}
	v2, _ := e.versionAt(id, "2027-04-01")

	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(context.Background(), `SELECT pg_advisory_xact_lock($1, hashtext($2))`, 7_309_002, e.company); err != nil {
		t.Fatalf("hold lock: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- e.svc.CancelVersion(e.ctx, id, v2, "Salah tanggal") }()
	select {
	case err := <-done:
		t.Fatalf("cancel finished while the lock was held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatalf("release: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("cancel after release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not finish after the lock was released")
	}
}

// L381: a version edit that touches a shift waits for the company lock (namespace 7_309_002).
func TestUpdateVersionWaitsForCompanyLock(t *testing.T) {
	e := newEnv(t)
	id := e.createShiftPattern("Pagi", "2027-04-01", shift("P", "07:00", "15:00"))
	versionID, rv := e.versionAt(id, "2027-04-01")

	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(context.Background(), `SELECT pg_advisory_xact_lock($1, hashtext($2))`, 7_309_002, e.company); err != nil {
		t.Fatalf("hold lock: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- e.svc.UpdateVersion(e.ctx, id, versionID, e.updateInput(rv, "2027-04-01", shift("P", "08:00", "16:00")))
	}()
	select {
	case err := <-done:
		t.Fatalf("update finished while the lock was held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatalf("release: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("update after release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("update did not finish after the lock was released")
	}
}
