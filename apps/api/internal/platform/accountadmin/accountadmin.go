// Package accountadmin is the shared account administration code (plan N3, A02, A08). The User menu and
// the employee and organization modules call it, so none of them imports another module. The caller passes
// the DBTX and owns the transaction: this package never opens one (A08). Lock order (D14): the account
// session lock first, then RBAC_GRANT.
package accountadmin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// DBTX is a pool or a transaction.
type DBTX = store.DBTX

const (
	// CodeAccountHasHistory is the 409 code of a hard delete that history rows (attendance today) block (plan N11).
	CodeAccountHasHistory = "ACCOUNT_HAS_HISTORY"

	// pgForeignKeyViolation is a foreign key refusal with NO ACTION. pgRestrictViolation is the one of ON DELETE
	// RESTRICT, which the attendance tables use: Postgres reports 23001, not 23503.
	pgForeignKeyViolation = "23503"
	pgRestrictViolation   = "23001"
	// attendanceConstraintPrefix starts the name of every foreign key of the attendance tables.
	attendanceConstraintPrefix = "attendance_"
)

// Status is the status of an account. The values equal the database enum "STATUS".
type Status string

const (
	StatusPending   Status = "PENDING"
	StatusActive    Status = "ACTIVE"
	StatusSuspended Status = "SUSPENDED"
)

const pgUniqueViolation = "23505"

// ErrNotFound means that no account matched the id (or, for Delete, that none was in an allowed status).
// The caller maps it to the 404 text of its own module.
var ErrNotFound = errors.New("accountadmin: account not found")

// ── locks ─────────────────────────────────────────────────────────────────────

// LockRbacGrant takes RBAC_GRANT, the lock that every Role writer takes.
func LockRbacGrant(ctx context.Context, d DBTX) error {
	if err := store.New(d).LockRbacGrant(ctx); err != nil {
		return fmt.Errorf("accountadmin: lock rbac grant: %w", err)
	}
	return nil
}

// LockSessions takes the account session lock (D14). Take it before RBAC_GRANT and before any row write.
func LockSessions(ctx context.Context, d DBTX, accountID string) error {
	if err := store.New(d).LockAccountSessions(ctx, accountID); err != nil {
		return fmt.Errorf("accountadmin: lock account sessions: %w", err)
	}
	return nil
}

// RevokeSessions revokes every refresh token of the account and writes the revocation time (BR3). The caller
// holds the session lock. It returns ErrNotFound for an unknown account.
func RevokeSessions(ctx context.Context, d DBTX, accountID string) error {
	queries := store.New(d)
	if err := queries.RevokeRefreshTokens(ctx, accountID); err != nil {
		return fmt.Errorf("accountadmin: revoke refresh tokens: %w", err)
	}
	n, err := queries.StampAccountRevocation(ctx, accountID)
	if err != nil {
		return fmt.Errorf("accountadmin: stamp revocation: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ── writes ────────────────────────────────────────────────────────────────────

// CreateInput is one new account. PasswordHash is an argon2id hash: the caller hashes before it opens the
// transaction, and this package never sees a plain password.
type CreateInput struct {
	Email              string
	PasswordHash       string
	RoleID             string
	Status             Status
	MustChangePassword bool
}

// Create inserts an account and returns its id. A taken email answers 409. The form and a later import (#18)
// call this one function.
func Create(ctx context.Context, d DBTX, in CreateInput) (string, error) {
	id, err := store.New(d).InsertAccount(ctx, store.InsertAccountParams{
		Email: in.Email, Password: in.PasswordHash, Status: store.STATUS(in.Status), RoleID: in.RoleID, MustChangePassword: in.MustChangePassword,
	})
	if db.ErrorCode(err) == pgUniqueViolation {
		return "", httpx.Conflict("Email sudah digunakan", "", nil)
	}
	if err != nil {
		return "", fmt.Errorf("accountadmin: insert account: %w", err)
	}
	return id, nil
}

// SetStatus sets the status of an account. It does not revoke sessions: the caller does, under the session
// lock, when the new status needs it. It returns ErrNotFound for an unknown account.
func SetStatus(ctx context.Context, d DBTX, accountID string, status Status) error {
	n, err := store.New(d).UpdateAccountStatus(ctx, store.UpdateAccountStatusParams{Status: store.STATUS(status), ID: accountID})
	if err != nil {
		return fmt.Errorf("accountadmin: update status: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes an account whose status is one of statuses. The status is checked again in the statement,
// so a parallel status change cannot make it purge an account in another status (TOCTOU). It returns
// ErrNotFound when no row matched: an unknown account, or one in another status.
func Delete(ctx context.Context, d DBTX, accountID string, statuses ...Status) error {
	allowed := make([]string, len(statuses))
	for i, s := range statuses {
		allowed[i] = string(s)
	}
	n, err := store.New(d).DeleteAccountInStatus(ctx, store.DeleteAccountInStatusParams{ID: accountID, Statuses: allowed})
	// The attendance tables keep RESTRICT keys to accounts (attendance data.md, L290). An account with attendance rows
	// is never deleted for good: the foreign key violation is a 409, not a 500.
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == pgForeignKeyViolation || pgErr.Code == pgRestrictViolation) && strings.HasPrefix(pgErr.ConstraintName, attendanceConstraintPrefix) {
		return httpx.Conflict("Akun ini memiliki data absensi dan tidak dapat dihapus permanen", CodeAccountHasHistory, nil)
	}
	if err != nil {
		return fmt.Errorf("accountadmin: delete account: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ── role assignment rules ─────────────────────────────────────────────────────

// AssertRoleAssignable is the protection and delegation rules for every path that sets a Role on an account
// (spec §8). The caller runs it inside a transaction after it took the RBAC_GRANT lock. targetID "" means a
// new account.
func AssertRoleAssignable(ctx context.Context, d DBTX, actorID, targetID, roleID string) error {
	q := store.New(d)
	// Rule 1: no change to the actor's own account.
	if targetID != "" && targetID == actorID {
		return httpx.Forbidden("Tidak dapat mengubah jabatan akun sendiri", "")
	}

	role, err := q.GetRoleForAssignment(ctx, roleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("Jabatan tidak ditemukan", "")
	}
	if err != nil {
		return fmt.Errorf("accountadmin: read role: %w", err)
	}
	if role.DivisionDeletedAt.Valid {
		return httpx.Conflict("Divisi jabatan ini disembunyikan", "ROLE_DIVISION_HIDDEN", nil)
	}

	// Rule 4: lock the target row; read its current Role under the lock.
	targetProtected := false
	var targetKeys []string
	if targetID != "" {
		if _, err := q.LockAccountRow(ctx, targetID); errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("Account tidak ditemukan", "")
		} else if err != nil {
			return fmt.Errorf("accountadmin: lock target: %w", err)
		}
		target, err := q.GetAccountAccess(ctx, targetID)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("Account tidak ditemukan", "")
		}
		if err != nil {
			return fmt.Errorf("accountadmin: read target: %w", err)
		}
		targetProtected = rbac.IsProtectedRole(target.RoleSlug, target.PositionIsSystem)
		targetKeys = target.Permissions
	}

	actor, err := q.ReadActorAccess(ctx, actorID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && actor.Status != store.STATUSACTIVE) {
		return httpx.Forbidden("Akun Anda tidak aktif", "")
	}
	if err != nil {
		return fmt.Errorf("accountadmin: read actor: %w", err)
	}
	destinationProtected := rbac.IsProtectedRole(role.Slug, role.PositionIsSystem)

	// Rule 5: the User module never sets or changes a system Role.
	if destinationProtected {
		return httpx.Forbidden("Jabatan Developer atau System hanya dapat ditetapkan melalui RBAC", "")
	}
	// Rule 3 (the User module, for every actor): a protected account stays protected.
	if targetProtected {
		return httpx.Forbidden("Akun dengan jabatan Developer atau System hanya dapat dikelola oleh akun System", "")
	}
	// Delegation: a non-system actor may give only the keys it holds now, and may change only an
	// account whose current keys it holds (S2-F2).
	if !actor.PositionIsSystem {
		if missing := rbac.MissingPermissions(actor.Permissions, targetKeys); len(missing) > 0 {
			return httpx.Forbidden("Akun target memiliki hak akses di luar akses Anda: "+strings.Join(missing, ", "), "")
		}
		if missing := rbac.MissingPermissions(actor.Permissions, role.Permissions); len(missing) > 0 {
			return httpx.Forbidden("Jabatan tujuan memuat hak akses di luar akses Anda: "+strings.Join(missing, ", "), "")
		}
	}
	return nil
}
