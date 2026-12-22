package user

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	platformstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// accountRow is one account with its Role names and profile. ListUsers and GetUser return the same columns.
type accountRow = store.GetUserRow

// emailOrEmpty reads the nullable login email of a response (a placeholder account has none, BR43).
func emailOrEmpty(email *string) string {
	if email == nil {
		return ""
	}
	return *email
}

func toUserDTO(row accountRow) contract.ResponseUser {
	var out contract.ResponseUser
	out.Id = row.ID
	// BR43: an account with no real email shows no email; its stored value is the placeholder.
	if !accountadmin.IsPlaceholderEmail(row.Email) {
		out.Email = &row.Email
	}
	if row.Username != "" {
		out.Username = &row.Username
	}
	out.Status = contract.Status(row.Status)
	out.IsRestricted = rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem)
	out.Role.Id = row.RoleID
	out.Role.Slug = row.RoleSlug
	out.Role.Name = rbac.RoleDisplayName(row.DivisionName, row.PositionName)
	out.Role.IsSystem = row.PositionIsSystem
	out.Profile.FirstName = row.FirstName.String // "" when the account has no profile row
	out.Profile.LastName = db.PtrFromText(row.LastName)
	out.Profile.Photo = db.PtrFromText(row.Photo)
	out.Profile.Phone = db.PtrFromText(row.Phone)
	out.Profile.Whatsapp = db.PtrFromText(row.Whatsapp)
	out.EmployeeId = db.PtrFromText(row.EmployeeID)
	out.EmployeeNumber = db.PtrFromText(row.EmployeeNumber)
	out.CreatedAt = jsontime.Time(row.CreatedAt.Time)
	out.UpdatedAt = jsontime.Time(row.UpdatedAt.Time)
	return out
}

func toListItem(user contract.ResponseUser, canActAs bool, hasGrant *bool) contract.ResponseUserListItem {
	return contract.ResponseUserListItem{
		CanActAs: canActAs, CreatedAt: user.CreatedAt, Email: user.Email, HasActAsGrant: hasGrant, Id: user.Id,
		IsRestricted: user.IsRestricted, Profile: user.Profile, Role: user.Role, Status: user.Status, UpdatedAt: user.UpdatedAt,
		EmployeeId: user.EmployeeId, EmployeeNumber: user.EmployeeNumber, Username: user.Username,
	}
}

// ── list and read ─────────────────────────────────────────────────────────────

// listUsers returns one page of users. The flags of the page come from one batch, never a query per row (D09).
func listUsers(ctx context.Context, pool *pgxpool.Pool, actorID string, q listQuery) (contract.ResponseUserList, error) {
	queries := store.New(pool)
	status := store.NullSTATUS{}
	if q.status != "" {
		status = store.NullSTATUS{STATUS: store.STATUS(q.status), Valid: true}
	}
	roleID := pgtype.Text{}
	if q.roleID != "" {
		roleID = pgtype.Text{String: q.roleID, Valid: true}
	}
	search := db.SubstringSearchText(q.search)
	rows, err := queries.ListUsers(ctx, store.ListUsersParams{
		ActorID: actorID, Status: status, RoleID: roleID, Search: search,
		RowOffset: int32((q.page - 1) * q.take), RowLimit: int32(q.take), //nolint:gosec // the list window caps both at 10000
	})
	if err != nil {
		return contract.ResponseUserList{}, fmt.Errorf("user: list: %w", err)
	}
	total, err := queries.CountUsers(ctx, store.CountUsersParams{ActorID: actorID, Status: status, RoleID: roleID, Search: search})
	if err != nil {
		return contract.ResponseUserList{}, fmt.Errorf("user: count: %w", err)
	}

	// BR13, BR14: both flags for the page come from one batch.
	pageIDs := make([]string, len(rows))
	for i, row := range rows {
		pageIDs[i] = row.ID
	}
	eligible, granted, actorIsSystem, err := actAsFlags(ctx, pool, queries, actorID, pageIDs)
	if err != nil {
		return contract.ResponseUserList{}, err
	}

	items := make([]contract.ResponseUserListItem, len(rows))
	for i, row := range rows {
		var hasGrant *bool
		if actorIsSystem {
			has := granted[row.ID]
			hasGrant = &has
		}
		items[i] = toListItem(toUserDTO(accountRow(row)), eligible[row.ID], hasGrant)
	}
	return contract.ResponseUserList{Items: items, Page: q.page, Take: q.take, Total: int(total), Query: q.echo()}, nil
}

// actAsFlags reads the actor, then the eligible accounts and (for a system actor) the granted accounts of the
// page. The number of statements does not depend on the page size.
func actAsFlags(ctx context.Context, pool *pgxpool.Pool, queries *store.Queries, actorID string, pageIDs []string) (eligible, granted map[string]bool, actorIsSystem bool, err error) {
	eligible, granted = map[string]bool{}, map[string]bool{}
	actor, err := rbac.ReadActAsActor(ctx, platformstore.New(pool), actorID)
	if err != nil {
		return nil, nil, false, fmt.Errorf("user: read act-as actor: %w", err)
	}
	if actor == nil || len(pageIDs) == 0 {
		return eligible, granted, actor != nil && actor.IsSystem, nil
	}
	// A non-system actor with no rank or no covered Division may act as nobody.
	if actor.IsSystem || (actor.Rank != nil && len(actor.CoveredDivisionIDs) > 0) {
		params := store.ListActAsEligibleIDsParams{AccountIds: pageIDs, ActorID: actorID, ActorIsSystem: actor.IsSystem, DivisionIds: actor.CoveredDivisionIDs}
		if params.DivisionIds == nil {
			params.DivisionIds = []string{}
		}
		if actor.Rank != nil {
			params.ActorRank = pgtype.Int4{Int32: *actor.Rank, Valid: true}
		}
		ids, err := queries.ListActAsEligibleIDs(ctx, params)
		if err != nil {
			return nil, nil, false, fmt.Errorf("user: list eligible: %w", err)
		}
		for _, id := range ids {
			eligible[id] = true
		}
	}
	if actor.IsSystem {
		ids, err := queries.ListGrantedAccountIDs(ctx, pageIDs)
		if err != nil {
			return nil, nil, false, fmt.Errorf("user: list granted: %w", err)
		}
		for _, id := range ids {
			granted[id] = true
		}
	}
	return eligible, granted, actor.IsSystem, nil
}

// listRoleOptions lists the Roles for the user form. Roles in hidden Divisions are left out (spec §8).
func listRoleOptions(ctx context.Context, db store.DBTX) ([]contract.ResponseRoleOption, error) {
	rows, err := store.New(db).ListRoleOptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("user: list role options: %w", err)
	}
	out := make([]contract.ResponseRoleOption, len(rows))
	for i, row := range rows {
		out[i] = contract.ResponseRoleOption{
			Id: row.ID, Slug: row.Slug, Name: rbac.RoleDisplayName(row.DivisionName, row.PositionName), IsSystem: row.PositionIsSystem,
		}
	}
	return out, nil
}

func readUser(ctx context.Context, queries *store.Queries, id string) (contract.ResponseUser, error) {
	row, err := queries.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseUser{}, errUserNotFound()
	}
	if err != nil {
		return contract.ResponseUser{}, fmt.Errorf("user: read: %w", err)
	}
	return toUserDTO(row), nil
}

func getByID(ctx context.Context, db store.DBTX, id string) (contract.ResponseUser, error) {
	return readUser(ctx, store.New(db), id)
}

// ── manageable target rules ───────────────────────────────────────────────────

// fetchManageable refuses the own account, an unknown account, a protected account (developer or system Role),
// and, for a non-system actor, an account whose Role holds a key the actor lacks (S2-F2).
func fetchManageable(ctx context.Context, queries *store.Queries, id, actorID string) error {
	if actorID != "" && id == actorID {
		return errSelfManage()
	}
	row, err := queries.GetAccountAccess(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errUserNotFound()
	}
	if err != nil {
		return fmt.Errorf("user: read account: %w", err)
	}
	if rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem) {
		return errProtectedTarget()
	}
	return assertTargetKeysHeld(ctx, queries, actorID, row.Permissions)
}

// recheckManageableLocked: the fetchManageable check runs before the transaction. A Role change that commits in
// between could make the target protected (#133). Take RBAC_GRANT, the lock every Role writer takes, then read the
// Role again inside the transaction before the write. The key rule of fetchManageable runs again here, with the
// actor keys and the target keys read under the lock. An empty actorID skips that rule (hard delete).
func recheckManageableLocked(ctx context.Context, queries *store.Queries, id, actorID string) error {
	// The same RBAC_GRANT key as accountadmin.LockRbacGrant. This function keeps its *store.Queries parameter
	// because the recheck test calls it that way, so it takes the lock through its own query.
	if err := queries.LockRbacGrant(ctx); err != nil {
		return fmt.Errorf("user: lock rbac grant: %w", err)
	}
	row, err := queries.GetAccountAccess(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errUserNotFound()
	}
	if err != nil {
		return fmt.Errorf("user: read account: %w", err)
	}
	if rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem) {
		return errProtectedTarget()
	}
	return assertTargetKeysHeld(ctx, queries, actorID, row.Permissions)
}

// assertTargetKeysHeld is the delegation rule for a write to another account (S2-F2, user decision 2026-12-21):
// a non-system actor manages only an account whose Role keys the actor holds too. The actor keys come from the
// database, never from the token (spec §8). A system actor and an empty actorID pass.
func assertTargetKeysHeld(ctx context.Context, queries *store.Queries, actorID string, targetKeys []string) error {
	if actorID == "" {
		return nil
	}
	actor, err := queries.ReadActorAccess(ctx, actorID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && actor.Status != store.STATUSACTIVE) {
		return httpx.Forbidden("Akun Anda tidak aktif", "")
	}
	if err != nil {
		return fmt.Errorf("user: read actor: %w", err)
	}
	if actor.PositionIsSystem {
		return nil
	}
	if missing := rbac.MissingPermissions(actor.Permissions, targetKeys); len(missing) > 0 {
		return httpx.Forbidden("Akun target memiliki hak akses di luar akses Anda: "+strings.Join(missing, ", "), "")
	}
	return nil
}

// assertNotEmployeeAccount is BR13: the Jabatan, the status, and the delete of an account that an employee
// owns come from the employee. The reply is 409 ACCOUNT_MANAGED_BY_EMPLOYEE. A password reset and a profile
// edit do not call this.
func assertNotEmployeeAccount(ctx context.Context, queries *store.Queries, id string) error {
	owned, err := queries.AccountBelongsToEmployee(ctx, id)
	if err != nil {
		return fmt.Errorf("user: read employee link: %w", err)
	}
	if owned {
		return errManagedByEmployee()
	}
	return nil
}

// notFound maps the shared "no account" error to the 404 of this module. Other errors pass through.
func notFound(err error) error {
	if errors.Is(err, accountadmin.ErrNotFound) {
		return errUserNotFound()
	}
	return err
}

// ── writes ────────────────────────────────────────────────────────────────────

type createInput struct {
	email, password, roleID, firstName string
	lastName                           *string
}

func createUser(ctx context.Context, pool *pgxpool.Pool, in createInput, actorID string) (contract.ResponseUser, error) {
	hash, err := auth.HashPassword(in.password)
	if err != nil {
		return contract.ResponseUser{}, err
	}
	var out contract.ResponseUser
	err = db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := accountadmin.LockRbacGrant(ctx, tx); err != nil {
			return err
		}
		if err := accountadmin.AssertRoleAssignable(ctx, tx, actorID, "", in.roleID); err != nil {
			return err
		}
		id, err := accountadmin.Create(ctx, tx, accountadmin.CreateInput{
			Email: in.email, PasswordHash: hash, RoleID: in.roleID, Status: accountadmin.StatusActive,
			FullName: fullNameOf(in.firstName, in.lastName),
		})
		if err != nil {
			return err
		}
		if err := queries.InsertUserProfile(ctx, store.InsertUserProfileParams{AccountID: id, FirstName: in.firstName, LastName: db.TextFromPtr(in.lastName)}); err != nil {
			return fmt.Errorf("user: insert profile: %w", err)
		}
		out, err = readUser(ctx, queries, id)
		return err
	})
	return out, err
}

// fullNameOf joins the profile names into the name that the generated username comes from (employee BR58).
func fullNameOf(first string, last *string) string {
	if last == nil {
		return strings.TrimSpace(first)
	}
	return strings.TrimSpace(first + " " + *last)
}

type profileInput struct {
	firstName *string
	// setLastName is true when the request named last_name; lastName nil then clears it.
	setLastName bool
	lastName    *string
}

func updateProfile(ctx context.Context, pool *pgxpool.Pool, id string, in profileInput, actorID string) (contract.ResponseUser, error) {
	if err := fetchManageable(ctx, store.New(pool), id, actorID); err != nil {
		return contract.ResponseUser{}, err
	}
	var out contract.ResponseUser
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := recheckManageableLocked(ctx, queries, id, actorID); err != nil {
			return err
		}
		err := queries.UpsertUserProfile(ctx, store.UpsertUserProfileParams{
			AccountID: id, FirstName: db.TextFromPtr(in.firstName), LastName: db.TextFromPtr(in.lastName), SetLastName: in.setLastName,
		})
		if db.ErrorCode(err) == pgForeignKeyViolation {
			return httpxConflict("User tidak dapat diperbarui")
		}
		if err != nil {
			return fmt.Errorf("user: upsert profile: %w", err)
		}
		n, err := queries.TouchAccount(ctx, id)
		if err != nil {
			return fmt.Errorf("user: touch account: %w", err)
		}
		if n == 0 {
			return errUserNotFound()
		}
		out, err = readUser(ctx, queries, id)
		return err
	})
	return out, err
}

func changeRole(ctx context.Context, pool *pgxpool.Pool, id, roleID, actorID string) (contract.ResponseUser, error) {
	if err := fetchManageable(ctx, store.New(pool), id, actorID); err != nil {
		return contract.ResponseUser{}, err
	}
	var out contract.ResponseUser
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		// Lock order: the account session lock first, then RBAC_GRANT (D14).
		if err := accountadmin.LockSessions(ctx, tx, id); err != nil {
			return err
		}
		if err := assertNotEmployeeAccount(ctx, queries, id); err != nil {
			return err
		}
		if err := accountadmin.LockRbacGrant(ctx, tx); err != nil {
			return err
		}
		if err := accountadmin.AssertRoleAssignable(ctx, tx, actorID, id, roleID); err != nil {
			return err
		}
		n, err := queries.UpdateAccountRole(ctx, store.UpdateAccountRoleParams{RoleID: roleID, ID: id})
		if err != nil {
			return fmt.Errorf("user: update role: %w", err)
		}
		if n == 0 {
			return errUserNotFound()
		}
		// BR3: the revocation time is written in this transaction, under the lock (L168).
		if err := notFound(accountadmin.RevokeSessions(ctx, tx, id)); err != nil {
			return err
		}
		out, err = readUser(ctx, queries, id)
		return err
	})
	return out, err
}

func changeStatus(ctx context.Context, pool *pgxpool.Pool, id string, status contract.Status, actorID string) (contract.ResponseUser, error) {
	if err := fetchManageable(ctx, store.New(pool), id, actorID); err != nil {
		return contract.ResponseUser{}, err
	}
	var out contract.ResponseUser
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := accountadmin.LockSessions(ctx, tx, id); err != nil {
			return err
		}
		if err := recheckManageableLocked(ctx, queries, id, actorID); err != nil {
			return err
		}
		if err := assertNotEmployeeAccount(ctx, queries, id); err != nil {
			return err
		}
		if err := notFound(accountadmin.SetStatus(ctx, tx, id, accountadmin.Status(status))); err != nil {
			return err
		}
		// BR3: a suspend writes the revocation time in this transaction, under the lock (L168).
		if status == contract.Status(store.STATUSSUSPENDED) {
			if err := notFound(accountadmin.RevokeSessions(ctx, tx, id)); err != nil {
				return err
			}
		}
		var err error
		out, err = readUser(ctx, queries, id)
		return err
	})
	return out, err
}

func resetPassword(ctx context.Context, pool *pgxpool.Pool, id, newPassword, actorID string) error {
	if err := fetchManageable(ctx, store.New(pool), id, actorID); err != nil {
		return err
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := accountadmin.LockSessions(ctx, tx, id); err != nil {
			return err
		}
		if err := recheckManageableLocked(ctx, queries, id, actorID); err != nil {
			return err
		}
		n, err := queries.UpdateAccountPassword(ctx, store.UpdateAccountPasswordParams{Password: hash, ID: id})
		if err != nil {
			return fmt.Errorf("user: update password: %w", err)
		}
		if n == 0 {
			return errUserNotFound()
		}
		return notFound(accountadmin.RevokeSessions(ctx, tx, id))
	})
}

// hardDelete removes a SUSPENDED account for good. A live account answers 409 and an unknown one 404.
func hardDelete(ctx context.Context, pool *pgxpool.Pool, id, actorID string) error {
	if actorID != "" && id == actorID {
		return errSelfManage()
	}
	queries := store.New(pool)
	row, err := queries.GetAccountAccess(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errUserNotFound()
	}
	if err != nil {
		return fmt.Errorf("user: read account: %w", err)
	}
	if rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem) {
		return errProtectedTarget()
	}
	// BR13 comes before the status rule: an account of an employee answers the same 409 in every status.
	if err := assertNotEmployeeAccount(ctx, queries, id); err != nil {
		return err
	}
	if row.Status != store.STATUSSUSPENDED {
		return httpxConflict("User harus di-suspend terlebih dahulu")
	}
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		if err := recheckManageableLocked(ctx, store.New(tx), id, ""); err != nil {
			return err
		}
		if err := assertNotEmployeeAccount(ctx, store.New(tx), id); err != nil {
			return err
		}
		// The status is checked again in the statement: a parallel unsuspend between the guard above and
		// this delete must not purge an active account (TOCTOU).
		return notFound(accountadmin.Delete(ctx, tx, id, accountadmin.StatusSuspended))
	})
}
