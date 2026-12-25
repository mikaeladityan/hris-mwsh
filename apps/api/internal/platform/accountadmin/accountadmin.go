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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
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

// RevokeSessions ends every session of the account because it is no longer active (suspend, deactivate): it revokes
// every refresh token, marks every session row `ACCOUNT_INACTIVE`, and writes the revocation time (BR3, SP-BR11). The
// caller holds the session lock. It returns ErrNotFound for an unknown account.
func RevokeSessions(ctx context.Context, d DBTX, accountID string) error {
	return endSessions(ctx, d, accountID, devicesession.ReasonAccountInactive)
}

// ResetSessions is RevokeSessions for an administrator password reset: the end reason is `ADMIN_RESET` (SP-BR11).
func ResetSessions(ctx context.Context, d DBTX, accountID string) error {
	return endSessions(ctx, d, accountID, devicesession.ReasonAdminReset)
}

func endSessions(ctx context.Context, d DBTX, accountID, reason string) error {
	if err := devicesession.EndAll(ctx, d, accountID, reason, time.Now()); err != nil {
		return err
	}
	return StampSessions(ctx, d, accountID)
}

// StampSessions writes the revocation time of the account and revokes nothing: every access token issued before it
// answers 401, and the BFF refreshes once with the live refresh token, so the new Role applies on the next request
// (SP-BR12, user answer Q3). A Role change or assignment calls it. The caller holds the session lock. It returns
// ErrNotFound for an unknown account.
func StampSessions(ctx context.Context, d DBTX, accountID string) error {
	if err := devicesession.Stamp(ctx, d, accountID); err != nil {
		if errors.Is(err, devicesession.ErrNotFound) {
			return ErrNotFound
		}
		return err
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
	// FullName is the name that the generated username comes from (employee BR58). A name of fewer than 3 letters gives no username.
	FullName string
	// EmployeeNumber is the number of the employee of the account, or "" for an account with no employee (the
	// User menu). It becomes the EMPLOYEE_NUMBER identifier (BR43, BR57).
	EmployeeNumber string
}

// Create inserts an account and its login identifier rows, and returns its id. It is the one writer of those
// rows (BR43, BR57, BR58): an EMAIL row for a real email (none for a placeholder or an empty email), an
// EMPLOYEE_NUMBER row when the number is given, and a generated USERNAME row. A taken email answers 409; a taken
// number answers 409 NUMBER_TAKEN; a username that loses 10 races answers 409 USERNAME_ALLOCATION_FAILED and
// the caller's transaction rolls back, so nothing is written. A name with no free candidate makes the account
// with no USERNAME row. The form and the import call this one function.
func Create(ctx context.Context, d DBTX, in CreateInput) (string, error) {
	queries := store.New(d)
	email := LoginIdentifier(KindEmail, in.Email)
	id, err := queries.InsertAccount(ctx, store.InsertAccountParams{
		Email: email, Password: in.PasswordHash, Status: store.STATUS(in.Status), RoleID: in.RoleID, MustChangePassword: in.MustChangePassword,
	})
	if db.ErrorCode(err) == pgUniqueViolation {
		// A placeholder derives from the unique employee number, so its clash is a taken number (BR43, L381).
		if IsPlaceholderEmail(email) {
			return "", httpx.Conflict("Nomor karyawan sudah digunakan", "NUMBER_TAKEN", nil)
		}
		return "", httpx.Conflict("Email sudah digunakan", "", nil)
	}
	if err != nil {
		return "", fmt.Errorf("accountadmin: insert account: %w", err)
	}
	if email != "" && !IsPlaceholderEmail(email) {
		err := queries.InsertLoginIdentifier(ctx, store.InsertLoginIdentifierParams{Identifier: email, Kind: store.LoginIdentifierKindEMAIL, AccountID: id})
		if db.ErrorCode(err) == pgUniqueViolation {
			return "", httpx.Conflict("Email sudah digunakan", "", nil)
		}
		if err != nil {
			return "", fmt.Errorf("accountadmin: insert email identifier: %w", err)
		}
	}
	if number := LoginIdentifier(KindEmployeeNumber, in.EmployeeNumber); number != "" {
		err := queries.InsertLoginIdentifier(ctx, store.InsertLoginIdentifierParams{Identifier: number, Kind: store.LoginIdentifierKindEMPLOYEENUMBER, AccountID: id})
		if db.ErrorCode(err) == pgUniqueViolation {
			return "", httpx.Conflict("Nomor karyawan sudah digunakan", "NUMBER_TAKEN", nil)
		}
		if err != nil {
			return "", fmt.Errorf("accountadmin: insert number identifier: %w", err)
		}
	}
	// An exhausted name (every candidate taken, or fewer than 3 letters) gives the account no USERNAME row: it logs
	// in with the email or the number, and HR or the employee sets a username by hand (BR58 item 6).
	if _, err := AllocateUsername(ctx, NewUsernameStore(d), id, UsernameCandidates(in.FullName)); errors.Is(err, ErrUsernameAllocationFailed) {
		return "", httpx.Conflict("Username tidak dapat dibuat, coba lagi", "USERNAME_ALLOCATION_FAILED", nil)
	} else if err != nil && !errors.Is(err, ErrUsernameExhausted) {
		return "", err
	}
	return id, nil
}

// ErrNotPlaceholder means that the account email is not a placeholder (or the account is unknown): a real
// email is never changed here (employee BR56).
var ErrNotPlaceholder = errors.New("accountadmin: the account email is not a placeholder")

// SetPlaceholderEmail gives a placeholder account its real login email and writes the EMAIL identifier row
// (BR56). The statement is conditional on the placeholder (D12), so no check-then-act race exists. A taken email
// answers 409 (the unique index of accounts and the identifier key are the guards, D03). The caller holds the
// session lock, revokes the sessions, and writes the activity line.
func SetPlaceholderEmail(ctx context.Context, d DBTX, accountID, email string) error {
	email = LoginIdentifier(KindEmail, email)
	queries := store.New(d)
	n, err := queries.SetPlaceholderAccountEmail(ctx, store.SetPlaceholderAccountEmailParams{Email: email, ID: accountID})
	if db.ErrorCode(err) == pgUniqueViolation {
		return httpx.Conflict("Email sudah digunakan", "", nil)
	}
	if err != nil {
		return fmt.Errorf("accountadmin: set email: %w", err)
	}
	if n == 0 {
		return ErrNotPlaceholder
	}
	err = queries.InsertLoginIdentifier(ctx, store.InsertLoginIdentifierParams{Identifier: email, Kind: store.LoginIdentifierKindEMAIL, AccountID: accountID})
	if db.ErrorCode(err) == pgUniqueViolation {
		return httpx.Conflict("Email sudah digunakan", "", nil)
	}
	if err != nil {
		return fmt.Errorf("accountadmin: insert email identifier: %w", err)
	}
	return nil
}

// SetStatus sets the status of an account. It does not revoke sessions: the caller does, under the session
// lock, when the new status needs it. A move to SUSPENDED also voids the live account link with ACCOUNT_ENDED (auth
// AA-BR12): a manager suspend and a resign both come here. The deadline job suspends through LockForDeadline, which
// leaves the link as it is. The caller holds the session lock, which the void needs. It returns ErrNotFound for an
// unknown account.
func SetStatus(ctx context.Context, d DBTX, accountID string, status Status) error {
	n, err := store.New(d).UpdateAccountStatus(ctx, store.UpdateAccountStatusParams{Status: store.STATUS(status), ID: accountID})
	if err != nil {
		return fmt.Errorf("accountadmin: update status: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	if status == StatusSuspended {
		// An empty purpose voids the live link of either purpose.
		if _, err := accountlink.New().VoidLive(ctx, d, accountID, accountlink.VoidAccountEnded, ""); err != nil {
			return err
		}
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
