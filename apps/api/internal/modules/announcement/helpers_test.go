package announcement_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// announcementTables lists the 13 tables of migration 00027 in FK order: each table comes before the tables that it
// references (L137, L290). The append-only triggers refuse DELETE, so the cleanup uses TRUNCATE, which fires no row trigger.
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

// Postgres error codes that the DB rule tests assert.
const (
	pgRestrictViolation = "23001"
	pgForeignKey        = "23503"
	pgUnique            = "23505"
	pgCheck             = "23514"
)

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	seq  int

	company string
}

// newEnv empties the announcement tables, the employees, and the access data, then seeds one company.
func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	for _, table := range announcementTables {
		mustExec(t, pool, `TRUNCATE "`+table+`" CASCADE`)
	}
	dbtest.ResetAccessData(t, pool)
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
	mustExec(t, pool, `DELETE FROM locations`)
	mustExec(t, pool, `DELETE FROM companies`)
	dbtest.SeedBase(t, pool, nil)
	e := &env{t: t, pool: pool}
	e.company = queryString(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('ANC', 'ANC', now()) RETURNING id`)
	return e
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

// wantPg fails unless err is a Postgres error with the SQLSTATE and, when given, the constraint name.
func wantPg(t *testing.T, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("error = %v, want a Postgres error %s %s", err, code, constraint)
	}
	if pgErr.Code != code || (constraint != "" && pgErr.ConstraintName != constraint) {
		t.Fatalf("error = %s constraint %q (%s), want %s %q", pgErr.Code, pgErr.ConstraintName, pgErr.Message, code, constraint)
	}
}

// exec runs a statement and returns its error, so a test can assert a refusal.
func (e *env) exec(sql string, args ...any) error {
	_, err := e.pool.Exec(context.Background(), sql, args...)
	return err
}

// announcement inserts an announcement with no company filter (all_companies, so no company row is needed).
func (e *env) announcement() string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO announcements (audience_mode, all_companies, created_by_account_id, created_by_name, updated_at)
		VALUES ('filters', true, 'acc', 'HR Tester', now()) RETURNING id`)
}

// draft inserts a DRAFT version with the number.
func (e *env) draft(announcementID string, number int) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO announcement_versions (announcement_id, number, title, body, ack_required, updated_at)
		VALUES ($1, $2, 'Judul', 'Isi pengumuman', true, now()) RETURNING id`, announcementID, number)
}

// publishSQL is the publish UPDATE of flow.md: the hash uses the expression of the check content_hash_matches_content.
const publishSQL = `UPDATE announcement_versions SET status = 'PUBLISHED', published_at = now(),
	content_hash = encode(sha256(convert_to(jsonb_build_array(title, body)::text, 'UTF8')), 'hex'),
	display_ends_at = now() + interval '14 days', settings_versions = '{}'::jsonb, updated_at = now()
	WHERE id = $1`

// published inserts a version and publishes it.
func (e *env) published(announcementID string, number int) string {
	e.t.Helper()
	id := e.draft(announcementID, number)
	mustExec(e.t, e.pool, publishSQL, id)
	return id
}

// employee inserts an account and an ACTIVE employee of the company, and returns the employee id and the account id.
func (e *env) employee() (employeeID, accountID string) {
	e.t.Helper()
	e.seq++
	accountID = fmt.Sprintf("acc-a%d", e.seq)
	dbtest.SeedAccount(e.t, e.pool, accountID, "ACTIVE", "role")
	employeeID = queryString(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', 'Test Employee', '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("ANC20260101%04d", e.seq), e.company, accountID)
	return employeeID, accountID
}

// recipient inserts the recipient row of the employee and returns its id.
func (e *env) recipient(announcementID, employeeID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO announcement_recipients (announcement_id, employee_id) VALUES ($1, $2) RETURNING id`,
		announcementID, employeeID)
}

// acknowledge inserts an acknowledgement with the version hash read from the version row.
func (e *env) acknowledge(announcementID, versionID, recipientID, employeeID, accountID string) error {
	return e.exec(`INSERT INTO announcement_acknowledgements (announcement_id, version_id, recipient_id, employee_id, account_id, content_hash)
		SELECT $1::text, v.id, $3::text, $4::text, $5::text, v.content_hash FROM announcement_versions v WHERE v.id = $2`,
		announcementID, versionID, recipientID, employeeID, accountID)
}
