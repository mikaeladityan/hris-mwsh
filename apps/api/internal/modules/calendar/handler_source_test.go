package calendar_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

const sourcePath = "/api/app/calendar/source"

// newSourceHTTPEnv mounts the module with an insert-only job client, a source URL (never called), and the Settings
// of a new deployment. change adjusts the Deps before the mount.
func newSourceHTTPEnv(t *testing.T, change func(*deps.Deps)) *httpEnv {
	t.Helper()
	e := newHTTPEnvWith(t, func(d *deps.Deps) {
		if err := jobs.Migrate(context.Background(), d.Pool); err != nil {
			t.Fatal(err)
		}
		client, err := jobs.NewInsertOnlyClient(d.Pool)
		if err != nil {
			t.Fatal(err)
		}
		d.Jobs = client
		d.Config.HolidaySourceURL = "https://holidays.example.test/basic.ics"
		d.Config.HolidaySourceTimeout = 10 * time.Second
		d.Config.HolidaySourceMaxBytes = 1 << 20
		if change != nil {
			change(d)
		}
	})
	mustExec(t, e.pool, `DELETE FROM river_job WHERE kind LIKE 'calendar_%'`)
	t.Cleanup(func() { mustExec(t, e.pool, `DELETE FROM river_job WHERE kind LIKE 'calendar_%'`) })
	fixtureOf(t, e.env).syncSetup()
	setSyncSettings(t, e.pool, true, 1)
	return e
}

// S01, T02: every source route answers 401 with no token and 403 without its key. The read routes need
// `calendar:read`. The start needs `calendar:manage`: a reader gets 403, and nothing is queued.
func TestTheSourceRoutesAnswer401And403(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	noKey := e.token("hr", "company:access:all")
	manageOnly := e.token("hr", "calendar:manage")

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, sourcePath + "/status"},
		{http.MethodGet, sourcePath + "/runs"},
		{http.MethodGet, sourcePath + "/days?year=2027"},
		{http.MethodPost, sourcePath + "/runs"},
	} {
		wantError(t, e.do(route.method, route.path, "", nil), http.StatusUnauthorized, "")
		wantError(t, e.do(route.method, route.path, noKey, nil), http.StatusForbidden, "")
	}
	wantError(t, e.do(http.MethodGet, sourcePath+"/status", manageOnly, nil), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, sourcePath+"/runs", e.readOnlyToken(), nil), http.StatusForbidden, "")

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_source_runs`); n != 0 {
		t.Fatalf("runs = %d, want 0 after the refused calls", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'calendar_source_sync'`); n != 0 {
		t.Fatalf("source jobs = %d, want 0", n)
	}
}

// C-AC51, BR24: the start answers 202 at once with the QUEUED run. The run row and the job exist, the activity line
// names the run, and the handler made no call (the URL is a host that no test can reach). A second press answers 409
// SYNC_RUNNING and adds nothing.
func TestTheStartRouteQueuesTheRunAndAnswers202(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	before := e.activityLines()

	run := data[contract.ResponseCalendarSourceRun](t, e.do(http.MethodPost, sourcePath+"/runs", e.hrToken(), nil), http.StatusAccepted)

	if run.Status != contract.CalendarRunStatusQUEUED || run.Trigger != contract.CalendarSourceTriggerMANUAL || run.Kind != contract.API ||
		run.FinishedAt != nil || run.ErrorCode != nil || run.RowsFetched != 0 || run.RequestsCreated != 0 {
		t.Fatalf("run = %+v", run)
	}
	if got := queryString(t, e.pool, `SELECT status::text || '|' || started_by FROM calendar_source_runs WHERE id = $1`, run.Id); got != "QUEUED|"+e.hr.ID {
		t.Fatalf("run row = %s", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'calendar_source_sync' AND args->>'run_id' = $1`, run.Id); n != 1 {
		t.Fatalf("source jobs for the run = %d, want 1", n)
	}
	if e.activityLines()-before != 1 {
		t.Fatalf("activity lines = %d, want 1", e.activityLines()-before)
	}

	wantError(t, e.do(http.MethodPost, sourcePath+"/runs", e.hrToken(), nil), http.StatusConflict, "SYNC_RUNNING")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_source_runs`); n != 1 {
		t.Fatalf("runs = %d, want 1", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'calendar_source_sync'`); n != 1 {
		t.Fatalf("source jobs = %d, want 1", n)
	}

	list := data[contract.ResponseCalendarSourceRunList](t, e.do(http.MethodGet, sourcePath+"/runs", e.readOnlyToken(), nil), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].Id != run.Id || list.Items[0].Status != contract.CalendarRunStatusQUEUED {
		t.Fatalf("list = %+v", list.Items)
	}
}

// C-AC45, BR29: the kill switch off answers 409 SYNC_DISABLED. No run and no job exist.
func TestTheStartRouteAnswers409WhenTheKillSwitchIsOff(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	setSyncSettings(t, e.pool, false, 1)

	wantError(t, e.do(http.MethodPost, sourcePath+"/runs", e.hrToken(), nil), http.StatusConflict, "SYNC_DISABLED")

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_source_runs`); n != 0 {
		t.Fatalf("runs = %d, want 0", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'calendar_source_sync'`); n != 0 {
		t.Fatalf("source jobs = %d, want 0", n)
	}
	status := data[contract.ResponseCalendarSourceStatus](t, e.do(http.MethodGet, sourcePath+"/status", e.readOnlyToken(), nil), http.StatusOK)
	if status.Enabled || status.NextRunAt != nil {
		t.Fatalf("status = %+v, want disabled with no next run", status)
	}
}

// S15, API4: the start route takes at most 5 calls per account in the window. The 6th answers 429 (the 2nd to the 5th
// answer 409 because the first run is active).
func TestTheStartRouteIsRateLimitedPerAccount(t *testing.T) {
	e := newSourceHTTPEnv(t, func(d *deps.Deps) {
		d.Redis = dbtest.Redis(t, redisSlot)
		d.Config.Env = "development"
	})
	hr := e.hrToken()

	data[contract.ResponseCalendarSourceRun](t, e.do(http.MethodPost, sourcePath+"/runs", hr, nil), http.StatusAccepted)
	for i := 2; i <= 5; i++ {
		wantError(t, e.do(http.MethodPost, sourcePath+"/runs", hr, nil), http.StatusConflict, "SYNC_RUNNING")
	}
	limited := e.do(http.MethodPost, sourcePath+"/runs", hr, nil)

	wantError(t, limited, http.StatusTooManyRequests, "")
	if limited.Header().Get("Retry-After") == "" {
		t.Fatalf("no Retry-After on the 429; headers %v", limited.Header())
	}
}

// C-AC52: the status route reports the kill switch, the configuration (the host name only), the last success, the last
// failure with its text, and the next weekly run.
func TestTheStatusRouteReportsTheSourceState(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	mustExec(t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, finished_at, updated_at)
		VALUES ('SCHEDULE', 'API', 'SUCCEEDED', '2026-12-20 03:00+00', '2026-12-20 03:00:05+00', now())`)
	mustExec(t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, finished_at, error_code, updated_at)
		VALUES ('MANUAL', 'API', 'FAILED', '2026-12-22 03:00+00', '2026-12-22 03:00:05+00', 'SOURCE_FETCH_FAILED', now())`)

	status := data[contract.ResponseCalendarSourceStatus](t, e.do(http.MethodGet, sourcePath+"/status", e.readOnlyToken(), nil), http.StatusOK)

	if !status.Enabled || !status.Configured || status.SourceHost == nil || *status.SourceHost != "holidays.example.test" {
		t.Fatalf("status = %+v", status)
	}
	if status.LastSuccessAt == nil || !time.Time(*status.LastSuccessAt).Equal(time.Date(2026, 12, 20, 3, 0, 5, 0, time.UTC)) {
		t.Fatalf("last success = %v", status.LastSuccessAt)
	}
	if f := status.LastFailure; f == nil || f.ErrorCode != "SOURCE_FETCH_FAILED" || f.Message == "" || !time.Time(f.At).Equal(time.Date(2026, 12, 22, 3, 0, 5, 0, time.UTC)) {
		t.Fatalf("last failure = %+v", status.LastFailure)
	}
	if status.NextRunAt == nil || !time.Time(*status.NextRunAt).Equal(time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)) {
		t.Fatalf("next run = %v, want Monday 03:00 Asia/Jakarta", status.NextRunAt)
	}
}

// C-AC52: with no source URL the status says it is not configured and has no host.
func TestTheStatusRouteSaysThatAnEmptyUrlIsNotConfigured(t *testing.T) {
	e := newSourceHTTPEnv(t, func(d *deps.Deps) { d.Config.HolidaySourceURL = "" })

	status := data[contract.ResponseCalendarSourceStatus](t, e.do(http.MethodGet, sourcePath+"/status", e.readOnlyToken(), nil), http.StatusOK)

	if status.Configured || status.SourceHost != nil || !status.Enabled || status.LastSuccessAt != nil || status.LastFailure != nil {
		t.Fatalf("status = %+v", status)
	}
}

// C-AC52: the days route reads the latest SUCCEEDED run that covers the year. A year that no run covers has no day.
// The query needs a year in range.
func TestTheDaysRouteReadsTheLatestRunOfTheYear(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	f := &fixture{env: e.env} // newSourceHTTPEnv built the calendar and the workflow already
	f.mustPromote([]int{2027}, snat("2027-03-11", "Hari Raya Nyepi"), scol("2027-03-12", "Cuti Bersama Nyepi"))

	days := data[contract.ResponseCalendarSourceDayList](t, e.do(http.MethodGet, sourcePath+"/days?year=2027", e.readOnlyToken(), nil), http.StatusOK)

	if len(days.Items) != 2 || days.Items[0].Name != "Hari Raya Nyepi" || days.Items[0].DayKind != contract.NATIONALHOLIDAY ||
		days.Items[0].SourceDate.Format(time.DateOnly) != "2027-03-11" || days.Items[1].DayKind != contract.COLLECTIVELEAVE {
		t.Fatalf("days = %+v", days.Items)
	}
	none := data[contract.ResponseCalendarSourceDayList](t, e.do(http.MethodGet, sourcePath+"/days?year=2026", e.readOnlyToken(), nil), http.StatusOK)
	if len(none.Items) != 0 {
		t.Fatalf("days of an uncovered year = %+v, want none", none.Items)
	}
	for _, query := range []string{"", "?year=1999", "?year=2101", "?year=abc"} {
		rec := e.do(http.MethodGet, sourcePath+"/days"+query, e.readOnlyToken(), nil)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("query %q: status = %d, want 400 or 422", query, rec.Code)
		}
	}
}
