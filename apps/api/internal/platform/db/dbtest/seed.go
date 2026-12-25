package dbtest

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// The Seed helpers insert one row with the columns a test needs. They are for _test.go files.
// Each takes a plain id and uses it for the unique name, slug, and email columns too.

func exec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("dbtest seed: %v", err)
	}
}

// ResetAccessData empties the RBAC, account, and refresh token tables. Call it at the start of a test
// that seeds them: the tests of one package share one database clone.
func ResetAccessData(t testing.TB, pool *pgxpool.Pool) {
	t.Helper()
	// The import rows hold a RESTRICT foreign key to employees, and the batch header holds none to anything: the
	// batch tables go first in the list so no test keeps a staged row of an employee that the reset removes.
	// Through accounts, this CASCADE reaches the leave ledger tables, which refuse a plain TRUNCATE (00047).
	TruncateCascade(t, pool, `TRUNCATE employee_import_rows, employee_import_batches, act_as_grant_divisions, refresh_tokens, accounts, roles, positions, divisions CASCADE`)
}

// SeedNameTidyRules gives the Settings parameter name_tidy.rules its first catalog value as the only global version,
// from 2020-01-01 on, and creates the parameter row when it is missing. Call it after ResetAccessData: the reset
// truncates divisions and positions with CASCADE, and that removes every settings_parameter_versions row, the
// catalog seed included. A test that needs another value or no value changes the version itself.
// The value and the key repeat the first value of apps/api/internal/platform/hrsettings/hrsettings_name_tidy.go.
func SeedNameTidyRules(t testing.TB, pool *pgxpool.Pool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// One transaction: a failed write leaves no partial fixture (ntci-r1 F3, D03: db.InTx, ntci-r2 s0-F1).
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		for _, stmt := range []string{
			`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
				VALUES ('name_tidy.rules', 'settings', 'Aturan perapian nama', 'object', '{"type":"object"}'::jsonb,
				        ARRAY['global']::settings_scope_level[], now()) ON CONFLICT (key) DO NOTHING`,
			`DELETE FROM settings_parameter_versions WHERE parameter_key = 'name_tidy.rules'`,
			`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
				VALUES ('name_tidy.rules', 'global', '{"fixed_words":["bin","binti","van","de","al"],"short_capitals_max_letters":3}'::jsonb,
				        '2020-01-01', now())`,
		} {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("dbtest seed: %v", err)
	}
}

// SeedDivision inserts a Division. parentID "" means a root.
func SeedDivision(t testing.TB, pool *pgxpool.Pool, id, parentID string) {
	t.Helper()
	var parent *string
	if parentID != "" {
		parent = &parentID
	}
	exec(t, pool, `INSERT INTO divisions (id, name, slug, parent_id, updated_at) VALUES ($1::text, $1::text, $1::text, $2::text, now())`, id, parent)
}

// SeedPosition inserts a Position. rank nil means no rank.
func SeedPosition(t testing.TB, pool *pgxpool.Pool, id string, rank *int, isSystem bool) {
	t.Helper()
	exec(t, pool, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at) VALUES ($1::text, $1::text, $1::text, $2::int, $3::boolean, now())`, id, rank, isSystem)
}

// SeedRole inserts a Role. Its slug is the id.
func SeedRole(t testing.TB, pool *pgxpool.Pool, id, divisionID, positionID string, perms []string) {
	t.Helper()
	if perms == nil {
		perms = []string{}
	}
	exec(t, pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at) VALUES ($1::text, $1::text, $2::text, $3::text, $4::text[], now())`, id, divisionID, positionID, perms)
}

// SeedAccount inserts an Account. status is PENDING, ACTIVE, or SUSPENDED. The email is "<id>@example.test".
func SeedAccount(t testing.TB, pool *pgxpool.Pool, id, status, roleID string) {
	t.Helper()
	exec(t, pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at) VALUES ($1::text, $1::text || '@example.test', 'x', $2::"STATUS", $3::text, now())`, id, status, roleID)
	// The login reads login_identifiers (employee BR43): the seeded email is an identifier of the account.
	exec(t, pool, `INSERT INTO login_identifiers (identifier, kind, account_id) VALUES ($1::text || '@example.test', 'EMAIL', $1::text)`, id)
}

// SeedActAsGrant lets the account act as accounts of the Division and its sub-Divisions.
func SeedActAsGrant(t testing.TB, pool *pgxpool.Pool, accountID, divisionID string) {
	t.Helper()
	exec(t, pool, `INSERT INTO act_as_grant_divisions (account_id, division_id, granted_by) VALUES ($1, $2, 'test')`, accountID, divisionID)
}

// SeedRefreshToken inserts a refresh token row. expiresIn is relative to now (UTC); revoked marks it revoked.
func SeedRefreshToken(t testing.TB, pool *pgxpool.Pool, id, accountID, familyID string, expiresIn time.Duration, revoked bool) {
	t.Helper()
	exec(t, pool, `INSERT INTO refresh_tokens (id, jti, family_id, account_id, expires_at, revoked_at)
		VALUES ($1::text, $1::text, $2::text, $3::text, (now() AT TIME ZONE 'UTC') + $4::interval, CASE WHEN $5::boolean THEN (now() AT TIME ZONE 'UTC') END)`,
		id, familyID, accountID, expiresIn.String(), revoked)
}

// SetSessionsRevokedAt sets the account revocation time (ADR 0010).
func SetSessionsRevokedAt(t testing.TB, pool *pgxpool.Pool, accountID string, at time.Time) {
	t.Helper()
	exec(t, pool, `UPDATE accounts SET sessions_revoked_at = $2 WHERE id = $1`, accountID, at)
}

// SeedBase inserts one Division "div", one Position "pos" (rank 10), one Role "role" with perms, and one ACTIVE account "acc".
func SeedBase(t testing.TB, pool *pgxpool.Pool, perms []string) {
	t.Helper()
	rank := 10
	SeedDivision(t, pool, "div", "")
	SeedPosition(t, pool, "pos", &rank, false)
	SeedRole(t, pool, "role", "div", "pos", perms)
	SeedAccount(t, pool, "acc", "ACTIVE", "role")
}
