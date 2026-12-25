package app

// The world of the cross-module scenario tests of the time off feature (plan T69). Every scenario runs through the
// handler that NewHandler builds, over the real migrated database, the real catalog sync, the post-sync seed, and the
// seed-atasan command. No module is faked. The clock is the real clock (the app takes time.Now); a scenario derives its
// dates from flowToday so that it stays valid on any day.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	platformprivacynotice "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed"
)

const flowZoneName = "Asia/Jakarta"

// The five processes that seed-atasan writes.
const flowProcessList = `'overtime.order', 'overtime.order_rest_day', 'permohonan.attendance', 'permohonan.day_change', 'permohonan.time_off'`

// flowToday is the business date now in the zone of the work location, as a UTC midnight.
func flowToday(t testing.TB) time.Time {
	t.Helper()
	zone, err := time.LoadLocation(flowZoneName)
	if err != nil {
		t.Fatal(err)
	}
	n := time.Now().In(zone)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// nextWeekday is the first date on or after from that falls on the weekday.
func nextWeekday(from time.Time, weekday time.Weekday) time.Time {
	d := from
	for d.Weekday() != weekday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

func dateText(d time.Time) string { return d.Format(time.DateOnly) }

// flowPerson is an employee with an account, a role, and a token.
type flowPerson struct {
	Name       string
	EmployeeID string
	AccountID  string
	Perms      []string
	token      string
}

type flowWorld struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	h    http.Handler
	p    ProcessDeps
	b    platformBindings

	tokens   *auth.Tokens
	zone     *time.Location
	today    time.Time
	seq      int
	company  string
	location string

	itemEmpType, assignmentType, arrangement string
}

// newFlowWorld resets the data of the time off tables and builds the handler. seedAtasan runs the seed-atasan command
// (the five first workflow versions); without it the five processes hold no version, as after the default sync.
func newFlowWorld(t *testing.T, seedAtasan bool) *flowWorld {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.Pool(t)
	zone, err := time.LoadLocation(flowZoneName)
	if err != nil {
		t.Fatal(err)
	}
	w := &flowWorld{t: t, ctx: ctx, pool: pool, zone: zone, today: flowToday(t)}

	// The reset empties the settings versions too (CASCADE through divisions), so the sync and the seed come after it.
	w.reset()
	dbtest.SeedBase(t, pool, nil)
	// The queue starts empty, so a scenario runs only the jobs that it caused.
	w.exec(`DELETE FROM river_job`)
	// The world leaves no row that blocks another test: the same reset runs again when the test ends, so the result of
	// the other tests does not depend on the test order (towire-r2-s0-F3).
	t.Cleanup(func() {
		w.reset()
		_, _ = pool.Exec(context.Background(), `DELETE FROM river_job`)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workflow_versions WHERE process_key IN (`+flowProcessList+`)`)
	})

	// Clear the five processes before the sync, so that the check below sees only what the sync and the seed wrote.
	w.exec(`DELETE FROM workflow_versions WHERE process_key IN (` + flowProcessList + `)`)

	reg, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	// The sync and the post-sync seed ran 60 days ago, as in a deployment that is already live: a Settings value holds
	// from its first version on, so a read on an earlier date has no value.
	goLive := w.today.AddDate(0, 0, -60)
	if _, err := SyncCatalog(ctx, pool, reg, goLive); err != nil {
		t.Fatalf("catalog sync: %v", err)
	}
	if _, err := seed.PostSync(ctx, pool, goLive); err != nil {
		t.Fatalf("post-sync seed: %v", err)
	}
	// The default sync and the post-sync seed must leave the five processes without a version (towire-r1-s7-F1, T68).
	if n := w.count(`SELECT count(*) FROM workflow_versions WHERE process_key IN (` + flowProcessList + `)`); n != 0 {
		t.Fatalf("the sync and the post-sync seed wrote %d workflow versions of the five processes, want none", n)
	}
	if seedAtasan {
		if _, err := seed.SeedAtasan(ctx, pool, w.today); err != nil {
			t.Fatalf("seed-atasan: %v", err)
		}
	}

	jobClient, err := jobs.NewInsertOnlyClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	w.tokens, err = auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	w.p = ProcessDeps{
		Config: config.Config{
			Env: "test", BFFSecret: testSecret, PasetoLocalKey: testKeyHex, BusinessTimeZone: flowZoneName,
			AccessTokenTTLSec: 900, RefreshTokenTTLSec: 2592000, RefreshCookieName: "REFRESH-TOKEN",
			RefreshTokenRetentionDays: 30, S3PresignedTTLSec: 3600,
		},
		Pool: pool, Redis: dbtest.Redis(t, redisSlot), Jobs: jobClient, Storage: dbtest.NopStorage{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Started: time.Now(),
	}
	h, bindings, err := buildHandler(w.p)
	if err != nil {
		t.Fatal(err)
	}
	w.h, w.b = dbtest.ValidateResponses(t, h), bindings

	w.buildOrganization()
	return w
}

// reset empties the time off, schedule, organization, and access data that a scenario writes.
func (w *flowWorld) reset() {
	w.t.Helper()
	w.exec(`TRUNCATE schedule_day_exceptions`)
	w.exec(`TRUNCATE schedule_roster_warn_reasons, schedule_roster_entries, schedule_rosters, schedule_shifts, schedule_pattern_days,
		schedule_pattern_versions, schedule_assignments, schedule_patterns CASCADE`)
	dbtest.ResetAccessData(w.t, w.pool)
	dbtest.TruncateCascade(w.t, w.pool, `TRUNCATE employees CASCADE`)
	w.exec(`DELETE FROM locations`)
	w.exec(`DELETE FROM companies`)
}

func (w *flowWorld) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.pool.Exec(w.ctx, sql, args...); err != nil {
		w.t.Fatalf("exec: %v\n%s", err, sql)
	}
}

func (w *flowWorld) str(sql string, args ...any) string {
	w.t.Helper()
	var out string
	if err := w.pool.QueryRow(w.ctx, sql, args...).Scan(&out); err != nil {
		w.t.Fatalf("query: %v\n%s", err, sql)
	}
	return out
}

func (w *flowWorld) count(sql string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.pool.QueryRow(w.ctx, sql, args...).Scan(&n); err != nil {
		w.t.Fatalf("count: %v\n%s", err, sql)
	}
	return n
}

// buildOrganization writes one company with one location, and one FIXED pattern for the whole company: Monday to
// Saturday 09:00 to 17:00, Sunday off.
func (w *flowWorld) buildOrganization() {
	w.t.Helper()
	w.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('employee_type'), ('location_type') ON CONFLICT DO NOTHING`)
	item := func(kind, code string) string {
		return w.str(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ($1, $2, $2, true, now())
			ON CONFLICT (kind, code) DO UPDATE SET active = true RETURNING id`, kind, code)
	}
	locationType := item("location_type", "FLOW_LT")
	w.itemEmpType = item("employee_type", "FLOW_ET")
	w.assignmentType = w.str(`SELECT id FROM reference_list_items WHERE kind = 'assignment_type' AND code = 'PRIMARY'`)
	w.arrangement = w.str(`SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = 'FULL_WFO'`)
	w.company = w.str(`INSERT INTO companies (code, legal_name, updated_at) VALUES ('FLOW', 'Flow Test', now()) RETURNING id`)
	w.location = w.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'FLOWLOC', 'Flow', $2, $3, now()) RETURNING id`, w.company, locationType, flowZoneName)

	pattern := w.str(`INSERT INTO schedule_patterns (company_id, name, pattern_type, updated_at) VALUES ($1, 'Flow week', 'FIXED'::schedule_pattern_type, now()) RETURNING id`, w.company)
	version := w.str(`INSERT INTO schedule_pattern_versions (pattern_id, pattern_type, version_no, period, updated_at)
		VALUES ($1, 'FIXED'::schedule_pattern_type, 1, daterange('2026-01-01'::date, NULL), now()) RETURNING id`, pattern)
	for weekday := 1; weekday <= 7; weekday++ {
		if weekday == 7 {
			w.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, is_day_off) VALUES ($1, 'FIXED', 7, true)`, version)
			continue
		}
		w.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, is_day_off, start_time, end_time, break_minutes, break_paid)
			VALUES ($1, 'FIXED', $2, false, '09:00'::time, '17:00'::time, 60, false)`, version, weekday)
	}
	w.exec(`INSERT INTO schedule_assignments (company_id, pattern_id, target_level, period, updated_at)
		VALUES ($1, $2, 'COMPANY', daterange('2026-01-01'::date, NULL), now())`, w.company, pattern)
}

// person creates an ACTIVE employee under the manager ("" for none) with an account whose role holds the keys.
func (w *flowWorld) person(name, manager string, perms ...string) *flowPerson {
	w.t.Helper()
	w.seq++
	account := fmt.Sprintf("flow-acc-%d", w.seq)
	role := fmt.Sprintf("flow-role-%d", w.seq)
	position := fmt.Sprintf("flow-pos-%d", w.seq)
	dbtest.SeedPosition(w.t, w.pool, position, nil, false)
	dbtest.SeedRole(w.t, w.pool, role, "div", position, perms)
	dbtest.SeedAccount(w.t, w.pool, account, "ACTIVE", role)
	id := w.str(`INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, gender, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', $4, '2026-01-01', 'FEMALE', now()) RETURNING id`,
		fmt.Sprintf("FLOW20260101%04d", w.seq), w.company, account, name)
	var mgr any
	if manager != "" {
		mgr = manager
	}
	w.exec(`INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
			employee_type_id, work_arrangement_id, manager_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
		VALUES ($1, $2, 'div', 'pos', $3, $4, $5, $6, 1, daterange('2026-01-01'::date, NULL), 'acc', 'HR Tester', now())`,
		id, w.assignmentType, w.location, w.itemEmpType, w.arrangement, mgr)
	return &flowPerson{Name: name, EmployeeID: id, AccountID: account, Perms: perms}
}

// bearer is the access token of the person. The token carries the keys of the role, as the login does.
func (w *flowWorld) bearer(p *flowPerson) string {
	w.t.Helper()
	if p.token != "" {
		return p.token
	}
	family := "flow-fam-" + p.AccountID
	dbtest.SeedRefreshToken(w.t, w.pool, "flow-rt-"+p.AccountID, p.AccountID, family, time.Hour, false)
	role := w.str(`SELECT role_id FROM accounts WHERE id = $1`, p.AccountID)
	tok, err := w.tokens.EncryptAccess(
		auth.AccessClaims{Sub: p.AccountID, Role: role, Perms: p.Perms, Email: p.AccountID + "@example.test", Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		w.t.Fatal(err)
	}
	p.token = tok
	return tok
}

// do sends one request through the real handler as the person (nil for no token).
func (w *flowWorld) do(as *flowPerson, method, path string, body any) *httptest.ResponseRecorder {
	w.t.Helper()
	var reader io.Reader = bytes.NewReader(nil)
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			w.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("X-BFF-Secret", testSecret)
	if as != nil {
		req.Header.Set("Authorization", "Bearer "+w.bearer(as))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, req)
	return rec
}

func flowWant(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	if code == "" {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != code {
		t.Fatalf("code = %q (%v), want %q; body %s", body.Code, err, code, rec.Body.String())
	}
}

// flowData decodes the data of a success envelope.
func flowData(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("envelope: %v (%s)", err, rec.Body.String())
	}
	if err := json.Unmarshal(envelope.Data, dst); err != nil {
		t.Fatalf("data: %v (%s)", err, envelope.Data)
	}
}

var flowKeySeq int

// flowKey is a new idempotency key (a GUID).
func flowKey() string {
	flowKeySeq++
	return fmt.Sprintf("f10e0000-0000-4000-8000-%012d", flowKeySeq)
}

// The key sets of the people of the scenarios.
var (
	hrKeys = []string{
		rbac.CompanyAccessAll, rbac.PermohonanRead, rbac.PermohonanApprove, rbac.PermohonanHrStepApprove,
		rbac.PermohonanCreateOnbehalf, rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust, rbac.OvertimeRead,
		rbac.OvertimeOrderApprove, rbac.OvertimeHrStepApprove, rbac.OvertimeVerify, rbac.OvertimeHolidayWorkValidate,
	}
	atasanKeys = []string{rbac.CompanyAccessAll, rbac.PermohonanApprove, rbac.OvertimeOrderCreate, rbac.OvertimeOrderApprove}
)

// grantAnnual gives the employee days of annual leave through the adjustment route of leave, as HR does.
func (w *flowWorld) grantAnnual(hr *flowPerson, employee string, days float64) {
	w.t.Helper()
	rec := w.do(hr, http.MethodPost, "/api/app/leave/balances/"+employee+"/adjustments", map[string]any{
		"idempotency_key": flowKey(), "bucket": "ANNUAL", "days": days, "reason": "Saldo awal untuk skenario uji",
	})
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		w.t.Fatalf("grant annual: %d %s", rec.Code, rec.Body.String())
	}
}

// jobWorkers registers the workers of the time off jobs, as cmd/worker does (J01). It registers no periodic job: the
// scenario inserts the job that it needs and runs it.
func (w *flowWorld) jobWorkers() *river.Workers {
	w.t.Helper()
	workers := river.NewWorkers()
	d := deps.Deps{Pool: w.pool, Config: w.p.Config, Logger: w.p.Logger, Now: time.Now, Storage: dbtest.NopStorage{}}
	reader := platformsettings.NewReader()
	planned := plannedwork.NewReader(plannedwork.WithSettings(reader))
	ports, jobPorts := WorkerPermohonanPorts(w.pool, d, reader, w.zone)
	if _, err := attendance.RegisterJobs(workers, d, attendance.Services{
		Settings: reader, Planned: planned, Privacy: platformprivacynotice.New(reader, w.zone), Placement: placement.Source{},
		Ports:   attendance.Ports{OpenRequests: ports.OpenRequests, Opener: ports.Opener, OvertimeWindows: overtime.NewWindowReader()},
		TimeOff: ports.TimeOff,
	}); err != nil {
		w.t.Fatal(err)
	}
	if _, err := RegisterLeaveJobs(workers, w.pool, w.p.Logger, reader, w.zone); err != nil {
		w.t.Fatal(err)
	}
	if _, err := permohonan.RegisterJobs(workers, d, jobPorts); err != nil {
		w.t.Fatal(err)
	}
	if _, err := overtime.RegisterJobs(workers, d, overtime.JobServices{
		Settings: reader, Punches: attendance.NewEffectivePunchReader(), Roster: overtime.NewHolidayRoster(planned),
	}); err != nil {
		w.t.Fatal(err)
	}
	return workers
}

// runJobs starts a worker client, waits until no job is left to run, and stops it. It fails when a job was discarded or
// cancelled. The jobs that the scenario inserted are the only ones: the clone starts each package with an empty queue.
func (w *flowWorld) runJobs() {
	w.t.Helper()
	client, err := jobs.NewWorkerClient(w.pool, w.jobWorkers(), nil)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := client.Start(w.ctx); err != nil {
		w.t.Fatalf("start the worker client: %v", err)
	}
	deadline := time.Now().Add(45 * time.Second)
	for w.count(`SELECT count(*) FROM river_job WHERE state IN ('available', 'running', 'retryable', 'scheduled')`) > 0 {
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := client.Stop(stopCtx); err != nil {
		w.t.Fatalf("stop the worker client: %v", err)
	}
	if left := w.count(`SELECT count(*) FROM river_job WHERE state IN ('available', 'running', 'retryable', 'scheduled')`); left > 0 {
		w.t.Fatalf("%d jobs still wait after 45 seconds", left)
	}
	if bad := w.count(`SELECT count(*) FROM river_job WHERE state IN ('discarded', 'cancelled')`); bad > 0 {
		w.t.Fatalf("%d jobs were discarded or cancelled", bad)
	}
}

// attendanceRecord inserts the record of one planned day (09:00 to 17:00 in the zone of the location) with the status
// and the effective times (local wall times, "" for none), as the status job wrote it.
func (w *flowWorld) attendanceRecord(employee string, date time.Time, status, in, out string) string {
	w.t.Helper()
	return w.str(`INSERT INTO attendance_records
		(employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, daily_status,
		 effective_in_at, effective_out_at, updated_at)
		SELECT $1, $3::date, 1, l.id, 'WFO', l.time_zone, ($3::date + time '09:00') AT TIME ZONE l.time_zone,
		       ($3::date + time '17:00') AT TIME ZONE l.time_zone, $4::attendance_daily_status,
		       NULLIF($5, '')::timestamp AT TIME ZONE l.time_zone, NULLIF($6, '')::timestamp AT TIME ZONE l.time_zone, now()
		FROM locations l WHERE l.id = $2 RETURNING id`, employee, w.location, dateText(date), status, in, out)
}

// lastWorkDay is the day before today, or the one before it when that is a Sunday (the day off of the pattern).
func (w *flowWorld) lastWorkDay() time.Time {
	d := w.today.AddDate(0, 0, -1)
	if d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, -1)
	}
	return d
}

// leaveTypeID reads the id of a seeded leave type by its code.
func (w *flowWorld) leaveTypeID(code string) string {
	w.t.Helper()
	return w.str(`SELECT id FROM reference_list_items WHERE kind = 'leave_type' AND code = $1`, code)
}
