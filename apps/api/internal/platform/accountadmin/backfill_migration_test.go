package accountadmin_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/migrations"
)

// backfillFixture is the seeded access data without its three accounts: they would take usernames of their own.
func backfillFixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := seed(t)
	if _, err := pool.Exec(context.Background(), `DELETE FROM accounts WHERE id IN ('actor', 'sysactor', 'target')`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

var fixtureEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// insertAccount makes an account with no identifier row, as an account of an old deployment. The order of the
// calls is the order of created_at.
func insertAccount(t *testing.T, pool *pgxpool.Pool, id string, order int) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO accounts (id, email, password, status, role_id, created_at, updated_at)
		VALUES ($1::text, $1::text || '@example.test', 'x', 'ACTIVE', 'narrow', $2, now())`, id, fixtureEpoch.Add(time.Duration(order)*time.Hour))
}

func insertEmployee(t *testing.T, pool *pgxpool.Pool, accountID, fullName string) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('BKF', 'Backfill Co', now()) ON CONFLICT (code) DO NOTHING`)
	mustExec(t, pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		SELECT 'BKF2026' || upper($1::text), c.id, $1::text, 'ACTIVE', $2::text, '2026-01-01', now() FROM companies c WHERE c.code = 'BKF'`, accountID, fullName)
}

func insertProfile(t *testing.T, pool *pgxpool.Pool, accountID, first string, last *string) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO users (id, account_id, first_name, last_name, updated_at) VALUES (gen_random_uuid()::text, $1, $2, $3, now())`, accountID, first, last)
}

func usernamesByAccount(t *testing.T, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT account_id, identifier FROM login_identifiers WHERE kind = 'USERNAME' AND retired_at IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var account, name string
		if err := rows.Scan(&account, &name); err != nil {
			t.Fatal(err)
		}
		out[account] = name
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func runBackfill(t *testing.T, pool *pgxpool.Pool) migrations.BackfillResult {
	t.Helper()
	var result migrations.BackfillResult
	err := inTx(t, pool, func(tx pgx.Tx) (err error) {
		result, err = migrations.BackfillUsernames(context.Background(), tx)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// AC133 and AC128: the names of AC124 and AC132, an accented name, an empty name, a symbol-only name, and a 40-letter
// one-word name. Each account gets the output of the live UsernameBase and allocator, numbered from 2 in
// created_at order. An account without an employee takes the name of its profile. A second run changes nothing.
func TestAC133_AC128_TheBackfillGivesEveryAccountItsUsernameInCreationOrder(t *testing.T) {
	pool := backfillFixture(t)
	last := "Aditya N"
	for i, c := range []struct {
		id, employeeName string
	}{
		{"a01", "Mikael Aditya N"}, {"a03", "Dewi Sri-Lestari"}, {"a04", "Éric O'Neil"}, {"a05", "Li"},
		{"a06", "Éric Çelik"}, {"a09", strings.Repeat("a", 40)}, {"a10", "Mikael Aditya N"}, {"a11", "Ana_Maria 100%"},
	} {
		insertAccount(t, pool, c.id, i)
		insertEmployee(t, pool, c.id, c.employeeName)
	}
	// Accounts with no employee: a profile name, a symbol-only profile name, and no name at all.
	insertAccount(t, pool, "a02", 20)
	insertProfile(t, pool, "a02", "Mikael", &last)
	insertAccount(t, pool, "a07", 21)
	insertProfile(t, pool, "a07", "_%", nil)
	insertAccount(t, pool, "a08", 22)

	result := runBackfill(t, pool)

	if result.Assigned != 11 || result.LeftWithout != 0 {
		t.Fatalf("result = %+v, want 11 assigned and none left", result)
	}
	want := map[string]string{
		"a01": "mikaelan", "a10": "mikaelan2", "a02": "mikaelan3",
		"a03": "dewis", "a04": "erico", "a05": "li0", "a06": "ericc",
		"a09": strings.Repeat("a", 30), "a11": "anamaria",
		"a07": "user", "a08": "user2",
	}
	got := usernamesByAccount(t, pool)
	for account, name := range want {
		if got[account] != name {
			t.Fatalf("account %s = %q, want %q (all: %v)", account, got[account], name, got)
		}
		if !usernameShape.MatchString(name) {
			t.Fatalf("%q breaks the database shape", name)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("%d active usernames, want %d", len(got), len(want))
	}

	// A second run changes nothing.
	if again := runBackfill(t, pool); again.Assigned != 0 || again.LeftWithout != 0 {
		t.Fatalf("second run = %+v, want nothing", again)
	}
	after := usernamesByAccount(t, pool)
	for account, name := range want {
		if after[account] != name {
			t.Fatalf("second run changed %s to %q", account, after[account])
		}
	}
}

// AC128: three colliding names created at different times; the oldest has the base. Identifiers of other kinds
// count as taken (d11b-F2).
func TestAC128_ThreeCollidingNamesAreNumberedByCreationOrderAndSkipOtherKinds(t *testing.T) {
	pool := backfillFixture(t)
	for i, id := range []string{"c1", "c2", "c3"} {
		insertAccount(t, pool, id, i)
		insertEmployee(t, pool, id, "Abc")
	}
	// The employee number ABC2 of another account is an identifier, so abc2 is not free.
	insertAccount(t, pool, "holder", 50)
	mustExec(t, pool, `INSERT INTO login_identifiers (identifier, kind, account_id) VALUES ('abc2', 'EMPLOYEE_NUMBER', 'holder'), ('holder0', 'USERNAME', 'holder')`)

	runBackfill(t, pool)

	got := usernamesByAccount(t, pool)
	if got["c1"] != "abc" || got["c2"] != "abc3" || got["c3"] != "abc4" {
		t.Fatalf("usernames = %v, want c1=abc, c2=abc3, c3=abc4", got)
	}
}

// AC133: an account for which no number from 2 to 9999 is free gets no row; the run does not fail and still counts.
func TestAC133_AnAccountWithNoFreeNumberIsLeftWithoutARow(t *testing.T) {
	pool := backfillFixture(t)
	insertAccount(t, pool, "holder", 0)
	mustExec(t, pool, `INSERT INTO login_identifiers (identifier, kind, account_id) VALUES ('holder0', 'USERNAME', 'holder')`)
	mustExec(t, pool, `INSERT INTO login_identifiers (identifier, kind, account_id)
		SELECT 'zed' || CASE WHEN n = 1 THEN '' ELSE n::text END, 'EMPLOYEE_NUMBER', 'holder' FROM generate_series(1, 9999) AS n`)
	insertAccount(t, pool, "full", 1)
	insertEmployee(t, pool, "full", "Zed")
	insertAccount(t, pool, "free", 2)
	insertEmployee(t, pool, "free", "Yan")

	result := runBackfill(t, pool)

	if result.Assigned != 1 || result.LeftWithout != 1 {
		t.Fatalf("result = %+v, want 1 assigned and 1 left without", result)
	}
	got := usernamesByAccount(t, pool)
	if _, has := got["full"]; has {
		t.Fatalf("the account with no free number got %q, want no row", got["full"])
	}
	if got["free"] != "yan" {
		t.Fatalf("free account = %q, want yan", got["free"])
	}
}

// doBlock returns the preflight DO block of 00013 (between the goose statement markers).
func doBlock(t *testing.T) string {
	t.Helper()
	raw, err := migrations.FS.ReadFile("00013_employee_import.sql")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	start := strings.Index(text, "-- +goose StatementBegin")
	end := strings.Index(text, "-- +goose StatementEnd")
	if start < 0 || end < start {
		t.Fatal("the preflight block of 00013 was not found")
	}
	return text[start+len("-- +goose StatementBegin") : end]
}

// AC123: two accounts whose emails differ only by case and edge spaces make the preflight fail with a count and no
// email value, and the failed block writes no identifier row. The test drops the guards inside a transaction and rolls back.
func TestAC123_ThePreflightFailsWithACountAndNoEmailValue(t *testing.T) {
	ctx := context.Background()
	pool := backfillFixture(t)
	block := doBlock(t)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, stmt := range []string{
		`ALTER TABLE accounts DROP CONSTRAINT accounts_email_canonical_check`,
		`DROP INDEX accounts_email_lower_key`,
		`INSERT INTO accounts (id, email, password, status, role_id, updated_at) VALUES ('p1', 'A@x.id', 'x', 'ACTIVE', 'narrow', now()), ('p2', ' a@x.id ', 'x', 'ACTIVE', 'narrow', now())`,
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	_, err = tx.Exec(ctx, block)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("err = %v, want a Postgres exception from the preflight", err)
	}
	if !strings.Contains(pgErr.Message, "1 account email group(s) collide") {
		t.Fatalf("message = %q, want the count of collision groups", pgErr.Message)
	}
	if strings.Contains(pgErr.Message, "x.id") {
		t.Fatalf("the exception holds an email value: %q", pgErr.Message)
	}
}

// AC123: clean data passes the preflight even with a stored email that is not canonical; the CHECK then refuses a write
// of a non-canonical email to accounts.
func TestAC123_ACleanPreflightPassesAndTheCanonicalCheckRefusesALaterWrite(t *testing.T) {
	ctx := context.Background()
	pool := backfillFixture(t)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`ALTER TABLE accounts DROP CONSTRAINT accounts_email_canonical_check`,
		`DROP INDEX accounts_email_lower_key`,
		`INSERT INTO accounts (id, email, password, status, role_id, updated_at) VALUES ('p3', ' B@x.id ', 'x', 'ACTIVE', 'narrow', now())`,
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, doBlock(t)); err != nil {
		t.Fatalf("a clean preflight failed: %v", err)
	}
	_ = tx.Rollback(ctx)

	_, err = pool.Exec(ctx, `INSERT INTO accounts (id, email, password, status, role_id, updated_at) VALUES ('p4', ' C@x.id ', 'x', 'ACTIVE', 'narrow', now())`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("err = %v, want the check violation 23514 of the canonical email", err)
	}
}

// The registration of the Go migration is in one place: a provider on the embedded files lists a version for every
// migration file of the folder, and fails on a gap.
func TestTheRegisteredVersionsEqualTheMigrationFiles(t *testing.T) {
	pool := dbtest.Pool(t)
	provider, err := goose.NewProvider(goose.DialectPostgres, stdlib.OpenDBFromPool(pool), migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	registered := map[int64]string{}
	for _, s := range provider.ListSources() {
		registered[s.Version] = string(s.Type)
	}

	files, err := os.ReadDir(filepath.Join("..", "..", "..", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	filePattern := regexp.MustCompile(`^(\d{5})_.+\.(sql|go)$`)
	onDisk := map[int64]string{}
	for _, f := range files {
		m := filePattern.FindStringSubmatch(f.Name())
		if m == nil || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		version, _ := strconv.ParseInt(m[1], 10, 64)
		onDisk[version] = m[2]
	}
	if _, ok := onDisk[14]; !ok {
		t.Fatal("00014_username_backfill.go is not on disk")
	}
	if len(registered) != len(onDisk) {
		t.Fatalf("registered versions %v, files %v: a gap", registered, onDisk)
	}
	for version, kind := range onDisk {
		if _, ok := registered[version]; !ok {
			t.Fatalf("version %d (%s) is not registered", version, kind)
		}
	}
	if registered[14] != "go" {
		t.Fatalf("version 14 type = %q, want go", registered[14])
	}
}
