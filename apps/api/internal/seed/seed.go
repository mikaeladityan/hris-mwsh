// Package seed is the seed program of the Go API (cmd/seed). It ports prisma/seed.ts, prisma/seed-rbac.ts,
// and prisma/seed-data/rbac.ts of the TypeScript API, so a new database gets its first Super Admin (BR13).
//
// Two modes: Run with RBACOnly false seeds the RBAC base and the Super Admin account; with RBACOnly true it
// seeds the RBAC base only and touches no account. The RBAC base holds no organisation data: the System
// Division, the system Positions and Roles (Super Admin, Developer), and the level Positions.
package seed

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed/store"
)

// DefaultSuperadminEmail and DevSuperadminPassword are the values of a development target.
const (
	DefaultSuperadminEmail = "superadmin@hris.local"
	DevSuperadminPassword  = "ChangeMe123!"
	superadminSlug         = "superadmin"
	superadminFirstName    = "Super Admin"
	// minPasswordLength and maxPasswordLength are the bounds of the Password schema of the contract.
	minPasswordLength = 8
	maxPasswordLength = 128
)

type namedSlug struct{ name, slug string }

type levelPosition struct {
	name, slug    string
	crossDivision bool
}

var (
	systemDivision  = namedSlug{name: "System", slug: "system"}
	systemPositions = []namedSlug{{name: "Super Admin", slug: "superadmin"}, {name: "Developer", slug: "developer"}}
	levelPositions  = []levelPosition{
		{name: "C-Level", slug: "c-level", crossDivision: true},
		{name: "Manager", slug: "manager"},
		{name: "Kepala Unit", slug: "kepala-unit"},
		{name: "Staff", slug: "staff"},
	}
)

// Result counts the rows that Rbac created.
type Result struct{ Divisions, Positions, Roles int }

// AssertTarget refuses to run unless confirmed (SEED_TARGET_DB) names the database that databaseURL points at.
// The seed changes accounts and master data, and a .env can point at production, so the operator names the
// target on every run. It returns the database name.
func AssertTarget(databaseURL, confirmed string) (string, error) {
	database := ""
	if databaseURL != "" {
		if u, err := url.Parse(databaseURL); err == nil {
			database = strings.TrimPrefix(u.Path, "/")
		}
	}
	if database == "" {
		return "", errors.New("Seed refused: DATABASE_URL is missing or has no database name.") //nolint:staticcheck // the operator-facing text of the TypeScript seed
	}
	if confirmed == "" {
		return "", fmt.Errorf("Seed refused: it would write to database %q. Re-run with SEED_TARGET_DB=%s to confirm that target.", database, database) //nolint:staticcheck // as above
	}
	if confirmed != database {
		return "", fmt.Errorf("Seed refused: SEED_TARGET_DB is %q but DATABASE_URL points at %q.", confirmed, database) //nolint:staticcheck // as above
	}
	return database, nil
}

// SuperadminPassword returns the Super Admin password. A configured value must pass the password rule of
// the API (8 to 128 characters and the four character classes). Without one, only NODE_ENV exactly
// `development` or `test` gets the public development value; an empty or any other environment is refused
// before any write (S1-F4), so a host with no NODE_ENV never gets the public password.
func SuperadminPassword(environment, configured string) (string, error) {
	if configured != "" {
		if n := utf8.RuneCountInString(configured); n < minPasswordLength || n > maxPasswordLength {
			return "", fmt.Errorf("Seed refused: SEED_SUPERADMIN_PASSWORD must have %d to %d characters.", minPasswordLength, maxPasswordLength) //nolint:staticcheck // the operator-facing text, as above
		}
		if violations := platformauth.PasswordRuleViolations(configured); len(violations) > 0 {
			return "", fmt.Errorf("Seed refused: SEED_SUPERADMIN_PASSWORD is too weak: %s.", strings.Join(violations, "; ")) //nolint:staticcheck // as above
		}
		return configured, nil
	}
	switch environment {
	case "development", "test":
		return DevSuperadminPassword, nil
	case "production":
		return "", errors.New("Seed refused: set SEED_SUPERADMIN_PASSWORD for a production target.") //nolint:staticcheck // the operator-facing text of the TypeScript seed
	default:
		return "", errors.New("Seed refused: set SEED_SUPERADMIN_PASSWORD, or set NODE_ENV to development or test.") //nolint:staticcheck // as above
	}
}

// Rbac seeds the generic RBAC base. It is create-only and idempotent, so it is safe on a database with data:
// a row is skipped when its slug or its name (case-insensitive) exists, and a Role is skipped when its slug or
// its Division and Position pair exists. It never updates a row and never touches an account. It fails when a
// matched System Division or system Position lacks the system properties, because a system Role must not
// reuse other data. The caller owns the transaction.
func Rbac(ctx context.Context, q *store.Queries) (Result, error) {
	var result Result

	divisionID, created, err := ensureSystemDivision(ctx, q)
	if err != nil {
		return result, err
	}
	if created {
		result.Divisions++
	}

	for _, item := range systemPositions {
		positionID, created, err := ensureSystemPosition(ctx, q, item)
		if err != nil {
			return result, err
		}
		if created {
			result.Positions++
		}
		_, err = q.FindSeedRole(ctx, store.FindSeedRoleParams{Slug: item.slug, DivisionID: divisionID, PositionID: positionID})
		if err == nil {
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return result, fmt.Errorf("seed: find role %s: %w", item.slug, err)
		}
		if err := q.InsertSeedRole(ctx, store.InsertSeedRoleParams{Slug: item.slug, DivisionID: divisionID, PositionID: positionID}); err != nil {
			return result, fmt.Errorf("seed: insert role %s: %w", item.slug, err)
		}
		result.Roles++
	}

	for _, item := range levelPositions {
		_, err := q.FindSeedPosition(ctx, store.FindSeedPositionParams{Slug: item.slug, Name: item.name})
		if err == nil {
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return result, fmt.Errorf("seed: find position %s: %w", item.slug, err)
		}
		if err := q.InsertSeedLevelPosition(ctx, store.InsertSeedLevelPositionParams{Name: item.name, Slug: item.slug, IsCrossDivision: item.crossDivision}); err != nil {
			return result, fmt.Errorf("seed: insert position %s: %w", item.slug, err)
		}
		result.Positions++
	}
	return result, nil
}

func ensureSystemDivision(ctx context.Context, q *store.Queries) (id string, created bool, err error) {
	found, err := q.FindSeedDivision(ctx, store.FindSeedDivisionParams{Slug: systemDivision.slug, Name: systemDivision.name})
	if err == nil {
		if found.Slug != systemDivision.slug {
			return "", false, fmt.Errorf("RBAC seed conflict: Division %q exists with slug %q; expected %q", systemDivision.name, found.Slug, systemDivision.slug)
		}
		return found.ID, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("seed: find division: %w", err)
	}
	id, err = q.InsertSeedDivision(ctx, store.InsertSeedDivisionParams{Name: systemDivision.name, Slug: systemDivision.slug})
	if err != nil {
		return "", false, fmt.Errorf("seed: insert division: %w", err)
	}
	return id, true, nil
}

func ensureSystemPosition(ctx context.Context, q *store.Queries, item namedSlug) (id string, created bool, err error) {
	found, err := q.FindSeedPosition(ctx, store.FindSeedPositionParams{Slug: item.slug, Name: item.name})
	if err == nil {
		if !found.IsSystem {
			return "", false, fmt.Errorf("RBAC seed conflict: Position %q matches %q, which is not a system Position", item.name, found.Slug)
		}
		return found.ID, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("seed: find position %s: %w", item.slug, err)
	}
	id, err = q.InsertSeedSystemPosition(ctx, store.InsertSeedSystemPositionParams{Name: item.name, Slug: item.slug})
	if err != nil {
		return "", false, fmt.Errorf("seed: insert position %s: %w", item.slug, err)
	}
	return id, true, nil
}

// Options are the inputs of Run.
type Options struct {
	// Target is the database name that AssertTarget returned; Run prints it.
	Target string
	// RBACOnly seeds the RBAC base and touches no account.
	RBACOnly bool
	// Email and Password belong to the Super Admin account. Run ignores them when RBACOnly is set.
	Email    string
	Password string
}

// Run seeds the database in one transaction and writes the progress lines to out.
// The password is hashed before the transaction opens, so no transaction waits for argon2id.
func Run(ctx context.Context, pool *pgxpool.Pool, out io.Writer, opts Options) error {
	if opts.RBACOnly {
		return db.InTx(ctx, pool, func(tx pgx.Tx) error {
			result, err := Rbac(ctx, store.New(tx))
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(out, "RBAC seed on %s: divisions +%d, positions +%d, roles +%d.\n", opts.Target, result.Divisions, result.Positions, result.Roles)
			return nil
		})
	}

	hash, err := platformauth.HashPassword(opts.Password)
	if err != nil {
		return err
	}
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		_, _ = fmt.Fprintf(out, "Seeding database %s...\n", opts.Target)
		_, _ = fmt.Fprintln(out, "Seeding RBAC base...")
		result, err := Rbac(ctx, q)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(out, "  divisions +%d, positions +%d, roles +%d\n", result.Divisions, result.Positions, result.Roles)

		_, _ = fmt.Fprintln(out, "Seeding Super Admin account...")
		roleID, err := q.GetSeedRoleIDBySlug(ctx, superadminSlug)
		if err != nil {
			return fmt.Errorf("seed: find the superadmin role: %w", err)
		}
		// Login lower-cases the email, so the account keeps it lower-case or it could never sign in.
		email := strings.ToLower(strings.TrimSpace(opts.Email))
		accountID, err := q.UpsertSeedAccount(ctx, store.UpsertSeedAccountParams{Email: email, Password: hash, RoleID: roleID})
		if err != nil {
			return fmt.Errorf("seed: upsert the Super Admin account: %w", err)
		}
		if err := q.InsertSeedEmailIdentifier(ctx, store.InsertSeedEmailIdentifierParams{Identifier: email, AccountID: accountID}); err != nil {
			return fmt.Errorf("seed: insert the Super Admin login identifier: %w", err)
		}
		if err := q.InsertSeedProfile(ctx, store.InsertSeedProfileParams{AccountID: accountID, FirstName: superadminFirstName}); err != nil {
			return fmt.Errorf("seed: insert the Super Admin profile: %w", err)
		}
		_, _ = fmt.Fprintln(out, "Seed complete.")
		return nil
	})
}
