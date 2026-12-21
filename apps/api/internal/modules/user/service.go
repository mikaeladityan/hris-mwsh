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
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	platformstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// roleDisplayName: a Role has no stored name. Its display name is "<Division name> · <Position name>" (spec §3 rule 3).
func roleDisplayName(division, position string) string { return division + " · " + position }

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func textParam(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// likeEscaper makes a search text a plain substring in an ILIKE pattern: the backslash, % and _ lose their meaning.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func searchParam(search string) pgtype.Text {
	if search == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: likeEscaper.Replace(search), Valid: true}
}

// accountRow is one account with its Role names and profile. ListUsers and GetUser return the same columns.
type accountRow = store.GetUserRow

func toUserDTO(row accountRow) contract.ResponseUser {
	var out contract.ResponseUser
	out.Id = row.ID
	out.Email = row.Email
	out.Status = contract.Status(row.Status)
	out.IsRestricted = rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem)
	out.Role.Id = row.RoleID
	out.Role.Slug = row.RoleSlug
	out.Role.Name = roleDisplayName(row.DivisionName, row.PositionName)
	out.Role.IsSystem = row.PositionIsSystem
	out.Profile.FirstName = row.FirstName.String // "" when the account has no profile row
	out.Profile.LastName = textPtr(row.LastName)
	out.Profile.Photo = textPtr(row.Photo)
	out.Profile.Phone = textPtr(row.Phone)
	out.Profile.Whatsapp = textPtr(row.Whatsapp)
	out.CreatedAt = jsontime.Time(row.CreatedAt.Time)
	out.UpdatedAt = jsontime.Time(row.UpdatedAt.Time)
	return out
}

func toListItem(user contract.ResponseUser, canActAs bool, hasGrant *bool) contract.ResponseUserListItem {
	return contract.ResponseUserListItem{
		CanActAs: canActAs, CreatedAt: user.CreatedAt, Email: user.Email, HasActAsGrant: hasGrant, Id: user.Id,
		IsRestricted: user.IsRestricted, Profile: user.Profile, Role: user.Role, Status: user.Status, UpdatedAt: user.UpdatedAt,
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
	search := searchParam(q.search)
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
			Id: row.ID, Slug: row.Slug, Name: roleDisplayName(row.DivisionName, row.PositionName), IsSystem: row.PositionIsSystem,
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

// lockSessions takes the account session lock (D14). Take it FIRST in a transaction.
func lockSessions(ctx context.Context, queries *store.Queries, id string) error {
	if err := queries.LockAccountSessions(ctx, id); err != nil {
		return fmt.Errorf("user: lock account sessions: %w", err)
	}
	return nil
}

// revokeSessions revokes every refresh token of the account and writes the revocation time (BR3), in the
// transaction that holds the account lock.
func revokeSessions(ctx context.Context, queries *store.Queries, id string) error {
	if err := queries.RevokeRefreshTokens(ctx, id); err != nil {
		return fmt.Errorf("user: revoke refresh tokens: %w", err)
	}
	n, err := queries.StampAccountRevocation(ctx, id)
	if err != nil {
		return fmt.Errorf("user: stamp revocation: %w", err)
	}
	if n == 0 {
		return errUserNotFound()
	}
	return nil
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
		if err := queries.LockRbacGrant(ctx); err != nil {
			return fmt.Errorf("user: lock rbac grant: %w", err)
		}
		if err := assertRoleAssignable(ctx, queries, actorID, "", in.roleID); err != nil {
			return err
		}
		id, err := queries.InsertAccount(ctx, store.InsertAccountParams{Email: in.email, Password: hash, RoleID: in.roleID})
		if pgCode(err) == pgUniqueViolation {
			return httpxConflict("Email sudah digunakan")
		}
		if err != nil {
			return fmt.Errorf("user: insert account: %w", err)
		}
		if err := queries.InsertUserProfile(ctx, store.InsertUserProfileParams{AccountID: id, FirstName: in.firstName, LastName: textParam(in.lastName)}); err != nil {
			return fmt.Errorf("user: insert profile: %w", err)
		}
		out, err = readUser(ctx, queries, id)
		return err
	})
	return out, err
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
			AccountID: id, FirstName: textParam(in.firstName), LastName: textParam(in.lastName), SetLastName: in.setLastName,
		})
		if pgCode(err) == pgForeignKeyViolation {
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
		if err := lockSessions(ctx, queries, id); err != nil {
			return err
		}
		if err := queries.LockRbacGrant(ctx); err != nil {
			return fmt.Errorf("user: lock rbac grant: %w", err)
		}
		if err := assertRoleAssignable(ctx, queries, actorID, id, roleID); err != nil {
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
		if err := revokeSessions(ctx, queries, id); err != nil {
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
		if err := lockSessions(ctx, queries, id); err != nil {
			return err
		}
		if err := recheckManageableLocked(ctx, queries, id, actorID); err != nil {
			return err
		}
		n, err := queries.UpdateAccountStatus(ctx, store.UpdateAccountStatusParams{Status: store.STATUS(status), ID: id})
		if err != nil {
			return fmt.Errorf("user: update status: %w", err)
		}
		if n == 0 {
			return errUserNotFound()
		}
		// BR3: a suspend writes the revocation time in this transaction, under the lock (L168).
		if status == contract.Status(store.STATUSSUSPENDED) {
			if err := revokeSessions(ctx, queries, id); err != nil {
				return err
			}
		}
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
		if err := lockSessions(ctx, queries, id); err != nil {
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
		return revokeSessions(ctx, queries, id)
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
	if row.Status != store.STATUSSUSPENDED {
		return httpxConflict("User harus di-suspend terlebih dahulu")
	}
	if rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem) {
		return errProtectedTarget()
	}
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := recheckManageableLocked(ctx, queries, id, ""); err != nil {
			return err
		}
		// The status is checked again in the statement: a parallel unsuspend between the guard above and
		// this delete must not purge an active account (TOCTOU).
		n, err := queries.DeleteSuspendedAccount(ctx, id)
		if err != nil {
			return fmt.Errorf("user: delete account: %w", err)
		}
		if n == 0 {
			return errUserNotFound()
		}
		return nil
	})
}
