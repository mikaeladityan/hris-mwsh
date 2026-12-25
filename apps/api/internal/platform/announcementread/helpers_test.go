package announcementread_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/announcementread"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// announcementTables lists the tables of migration 00027 in FK order. The append-only triggers refuse DELETE, so the
// cleanup uses TRUNCATE, which fires no row trigger.
var announcementTables = []string{
	"announcement_reminders",
	"announcement_requests",
	"announcement_acknowledgements",
	"announcement_recipients",
	"announcement_versions",
	"announcement_audience_employees",
	"announcement_audience_locations",
	"announcement_audience_positions",
	"announcement_audience_divisions",
	"announcement_audience_employee_types",
	"announcement_audience_companies",
	"announcements",
}

// base is the fixed clock: 2026-12-23 17:00 in Asia/Jakarta.
var base = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	seq     int
	company string
	svc     *announcementread.Service
}

// newEnv empties the announcement tables, the employees, and the access data, then seeds one company.
func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	for _, table := range announcementTables {
		mustExec(t, pool, `TRUNCATE "`+table+`" CASCADE`)
	}
	dbtest.ResetAccessData(t, pool)
	// The clone of the package keeps the activity lines of earlier tests; the line counts start at zero.
	mustExec(t, pool, `DELETE FROM logging_activities WHERE description LIKE 'Karyawan % mengakui pengumuman versi %'`)
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
	mustExec(t, pool, `DELETE FROM locations`)
	mustExec(t, pool, `DELETE FROM companies`)
	dbtest.SeedBase(t, pool, nil)
	e := &env{t: t, pool: pool}
	e.company = queryString(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('ANC', 'ANC', now()) RETURNING id`)
	e.svc = announcementread.New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return base }, "Asia/Jakarta")
	return e
}

// ctxOf is the request context of the person: authenticate names the user there (S02).
func ctxOf(p person) context.Context {
	return auth.WithUser(context.Background(), auth.User{ID: p.accountID, Email: p.accountID + "@example.test"})
}

// versionHash reads the stored hash of a PUBLISHED version.
func (e *env) versionHash(versionID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT content_hash FROM announcement_versions WHERE id = $1`, versionID)
}

// ack runs Acknowledge for the person with the stored hash of the version.
func (e *env) ack(p person, announcementID, versionID string) (announcementread.Acknowledgement, error) {
	e.t.Helper()
	return e.svc.Acknowledge(ctxOf(p), p.accountID, announcementID, announcementread.AckInput{VersionID: versionID, ContentHash: e.versionHash(versionID)})
}

func (e *env) ackRows(announcementID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM announcement_acknowledgements WHERE announcement_id = $1`, announcementID)
}

// ackLines counts the activity lines of acknowledgements.
func (e *env) ackLines() int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Karyawan % mengakui pengumuman versi %'`)
}

func mustExec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func queryString(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

func queryInt(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var out int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

// person is an employee with its account.
type person struct{ employeeID, accountID string }

// employee inserts an account and an ACTIVE employee of the company.
func (e *env) employee() person {
	e.t.Helper()
	e.seq++
	accountID := fmt.Sprintf("acc-r%d", e.seq)
	dbtest.SeedAccount(e.t, e.pool, accountID, "ACTIVE", "role")
	employeeID := queryString(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', 'Test Employee', '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("ANC20260101%04d", e.seq), e.company, accountID)
	return person{employeeID: employeeID, accountID: accountID}
}

// accountWithoutEmployee seeds an account that has no employee row.
func (e *env) accountWithoutEmployee() string {
	e.t.Helper()
	e.seq++
	accountID := fmt.Sprintf("acc-r%d", e.seq)
	dbtest.SeedAccount(e.t, e.pool, accountID, "ACTIVE", "role")
	return accountID
}

// announcement inserts an announcement with no company filter (all_companies, so no company row is needed).
func (e *env) announcement() string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO announcements (audience_mode, all_companies, created_by_account_id, created_by_name, updated_at)
		VALUES ('filters', true, 'acc', 'HR Tester', now()) RETURNING id`)
}

// draft inserts a DRAFT version. A due date needs the flag (a table check).
func (e *env) draft(announcementID string, number int, ackRequired bool, due *time.Time) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO announcement_versions (announcement_id, number, title, body, ack_required, due_date, updated_at)
		VALUES ($1, $2, $3, 'Isi pengumuman', $4, $5, now()) RETURNING id`,
		announcementID, number, fmt.Sprintf("Judul %d", number), ackRequired, due)
}

// publishAt moves a DRAFT version to PUBLISHED with the given `published_at`. The hash uses the expression of the
// check content_hash_matches_content.
func (e *env) publishAt(versionID string, at time.Time) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE announcement_versions SET status = 'PUBLISHED', published_at = $2,
		content_hash = encode(sha256(convert_to(jsonb_build_array(title, body)::text, 'UTF8')), 'hex'),
		display_ends_at = $2::timestamptz + interval '14 days', settings_versions = '{}'::jsonb, updated_at = now()
		WHERE id = $1`, versionID, at)
}

// setStatus runs an allowed transition of the guard trigger. Only EXPIRED sets `ended_at`; the guard refuses it for
// SUPERSEDED and ARCHIVED.
func (e *env) setStatus(versionID, status string) {
	e.t.Helper()
	if status == "EXPIRED" {
		mustExec(e.t, e.pool, `UPDATE announcement_versions SET status = 'EXPIRED', ended_at = now(), updated_at = now() WHERE id = $1`, versionID)
		return
	}
	mustExec(e.t, e.pool, `UPDATE announcement_versions SET status = $2::announcement_version_status, updated_at = now() WHERE id = $1`,
		versionID, status)
}

// schedule moves a DRAFT version to SCHEDULED.
func (e *env) schedule(versionID string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE announcement_versions SET status = 'SCHEDULED', publish_at = $2, updated_at = now() WHERE id = $1`,
		versionID, base.Add(24*time.Hour))
}

// published inserts an announcement with a PUBLISHED first version for the people, and returns both ids.
func (e *env) published(at time.Time, ackRequired bool, due *time.Time, people ...person) (announcementID, versionID string) {
	e.t.Helper()
	announcementID = e.announcement()
	versionID = e.draft(announcementID, 1, ackRequired, due)
	e.publishAt(versionID, at)
	for _, p := range people {
		e.recipient(announcementID, p)
	}
	return announcementID, versionID
}

// recipient inserts the recipient row of the person and returns its id.
func (e *env) recipient(announcementID string, p person) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO announcement_recipients (announcement_id, employee_id) VALUES ($1, $2) RETURNING id`,
		announcementID, p.employeeID)
}

// acknowledge inserts an acknowledgement with the hash read from the version row.
func (e *env) acknowledge(announcementID, versionID string, p person) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO announcement_acknowledgements (announcement_id, version_id, recipient_id, employee_id, account_id, content_hash)
		SELECT $1::text, v.id, r.id, $3::text, $4::text, v.content_hash
		FROM announcement_versions v JOIN announcement_recipients r ON r.announcement_id = $1 AND r.employee_id = $3
		WHERE v.id = $2`, announcementID, versionID, p.employeeID, p.accountID)
}

// wantApp fails unless err is an *httpx.AppError with the status and code (code "" skips the code).
func wantApp(t *testing.T, err error, status int, code string) *httpx.AppError {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error = %v, want an AppError with status %d", err, status)
	}
	if app.Status != status || (code != "" && app.Code != code) {
		t.Fatalf("error = %d %s (%s), want %d %s", app.Status, app.Code, app.Message, status, code)
	}
	return app
}

// wantFieldIssue fails unless err is a 422 with one issue on the query field.
func wantFieldIssue(t *testing.T, err error, field string) {
	t.Helper()
	app := wantApp(t, err, 422, "VALIDATION_ERROR")
	issues, ok := app.Details.([]httpx.Issue)
	if !ok || len(issues) != 1 || len(issues[0].Path) != 1 || issues[0].Path[0] != field {
		t.Fatalf("details = %#v, want one issue on %s", app.Details, field)
	}
}

// ids returns the announcement ids of the items.
func ids(items []announcementread.Item) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.AnnouncementID
	}
	return out
}

func wantIDs(t *testing.T, got []announcementread.Item, want ...string) {
	t.Helper()
	g := ids(got)
	if len(g) != len(want) {
		t.Fatalf("ids = %v, want %v", g, want)
	}
	for i := range g {
		if g[i] != want[i] {
			t.Fatalf("ids = %v, want %v", g, want)
		}
	}
}

func day(s string) *time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return &d
}
