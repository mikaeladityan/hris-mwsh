package rbac

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

type accountQuery struct {
	Page, Take int32
	Search     *string
	RoleID     *string
	Echo       map[string]any
}

// readScope reads the company scope of the actor in the database (ADR 0035 §4, S05). IDs is never nil, so the
// queries get an empty array and not NULL.
func readScope(ctx context.Context, d dbstore.DBTX, actor auth.User) (rbac.Scope, error) {
	scope, err := rbac.CompanyScope(ctx, d, actor)
	if err != nil {
		return rbac.Scope{}, err
	}
	if scope.IDs == nil {
		scope.IDs = []string{}
	}
	return scope, nil
}

// ListAccounts lists Accounts for Role assignment, with only non-sensitive fields. It lists the accounts inside
// the company scope of the actor (BR-R2); `total` counts the same rows.
func (s *Service) ListAccounts(ctx context.Context, actor auth.User, query accountQuery) (page[accountDTO], error) {
	q := store.New(s.pool)
	scope, err := readScope(ctx, s.pool, actor)
	if err != nil {
		return page[accountDTO]{}, err
	}
	rows, err := q.ListRbacAccounts(ctx, store.ListRbacAccountsParams{
		RoleID: nargNonEmpty(query.RoleID), Search: nargNonEmpty(query.Search),
		ScopeAll: scope.All, CompanyIds: scope.IDs, ActorIsSystem: actor.IsSystem,
		RowLimit: query.Take, RowOffset: offsetOf(query.Page, query.Take),
	})
	if err != nil {
		return page[accountDTO]{}, fmt.Errorf("list accounts: %w", err)
	}
	total, err := q.CountRbacAccounts(ctx, store.CountRbacAccountsParams{
		RoleID: nargNonEmpty(query.RoleID), Search: nargNonEmpty(query.Search),
		ScopeAll: scope.All, CompanyIds: scope.IDs, ActorIsSystem: actor.IsSystem,
	})
	if err != nil {
		return page[accountDTO]{}, fmt.Errorf("count accounts: %w", err)
	}
	items := make([]accountDTO, len(rows))
	for i, row := range rows {
		items[i] = toAccountDTO(row)
	}
	return page[accountDTO]{Items: items, Total: int(total), Page: int(query.Page), Take: int(query.Take), Query: query.Echo}, nil
}

// AssignRole sets the Role of an Account and revokes its sessions.
//
// Lock order (D14): the account session lock first, then RBAC_GRANT, then the account row. Refresh
// takes the session lock first too, so the two never deadlock. The revocation time is written in this
// transaction, under the lock (BR3, L168).
func (s *Service) AssignRole(ctx context.Context, actor auth.User, accountID, roleID string) (accountDTO, error) {
	actorID := actor.ID
	var out accountDTO
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.LockAccountSessions(ctx, store.LockAccountSessionsParams{
			Namespace: accountSessionLockNamespace, AccountID: accountID,
		}); err != nil {
			return err
		}
		if err := takeLock(ctx, q, lockRbacGrant); err != nil {
			return err
		}
		scope, err := readScope(ctx, tx, actor)
		if err != nil {
			return err
		}
		// BR-R2: an account outside the scope answers 404, before any 403 or 409 rule.
		if err := assertAccountVisible(ctx, q, scope, actor, accountID); err != nil {
			return err
		}
		if err := assertRoleAssignable(ctx, q, actorID, accountID, roleID); err != nil {
			return err
		}
		updated, err := q.UpdateAccountRole(ctx, store.UpdateAccountRoleParams{ID: accountID, RoleID: roleID})
		if err != nil {
			return err
		}
		if updated == 0 {
			return notFound("Account tidak ditemukan")
		}
		// SP-BR12: a Role assignment keeps the sessions. The stamp ends the access tokens only; the refresh rows stay live.
		stamped, err := q.StampAccountRevocation(ctx, accountID)
		if err != nil {
			return err
		}
		if stamped == 0 {
			return notFound("Account not found")
		}
		rows, err := q.ListRbacAccounts(ctx, store.ListRbacAccountsParams{
			AccountID: db.TextFromPtr(&accountID), RowLimit: 1,
			ScopeAll: scope.All, CompanyIds: scope.IDs, ActorIsSystem: actor.IsSystem,
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound("Account tidak ditemukan")
		}
		out = toAccountDTO(rows[0])
		// S02, BR-L8: the log row commits with the change, one row for each company of the account.
		companies, err := q.ListAccountCompanyIds(ctx, accountID)
		if err != nil {
			return err
		}
		return s.activity.LogTxCompanies(ctx, tx, companies, activity.Update,
			"Akun "+out.Email+` ditetapkan ke jabatan "`+out.Role.Name+`"`)
	})
	if err != nil {
		return accountDTO{}, wrap("assign role", err)
	}
	return out, nil
}

// assertAccountVisible answers 404 for an account that the actor does not see in GET /rbac/accounts: unknown,
// outside the company scope, or a developer account for a non-system actor. The text is the one of an unknown id
// (BR-R2, AC-R3).
func assertAccountVisible(ctx context.Context, q *store.Queries, scope rbac.Scope, actor auth.User, accountID string) error {
	rows, err := q.ListRbacAccounts(ctx, store.ListRbacAccountsParams{
		AccountID: db.TextFromPtr(&accountID), RowLimit: 1,
		ScopeAll: scope.All, CompanyIds: scope.IDs, ActorIsSystem: actor.IsSystem,
	})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return notFound("Akun tidak ditemukan")
	}
	return nil
}

// actorAccess is the access of the actor as the database holds it. It never comes from the token (spec §8).
type actorAccess struct {
	permissions []string
	isSystem    bool
}

func readActorAccess(ctx context.Context, q *store.Queries, actorID string) (actorAccess, error) {
	row, err := q.GetActorAccess(ctx, actorID)
	if isNoRows(err) || (err == nil && row.Status != store.STATUSACTIVE) {
		return actorAccess{}, forbidden("Akun Anda tidak aktif")
	}
	if err != nil {
		return actorAccess{}, err
	}
	return actorAccess{permissions: row.Permissions, isSystem: row.IsSystem}, nil
}

// assertRoleAssignable holds the protection and delegation rules of PATCH /rbac/accounts/{id}/role
// (spec §8). Call it in a transaction after the RBAC_GRANT lock.
//
//  1. No change to the actor's own account.
//  2. Only a system account sets a Developer or system Role.
//  3. A protected account stays protected: only a system account changes its Role.
//  4. The target Account row is locked, and its current Role is read under the lock.
//  5. A non-system actor sets only a Role whose keys it holds itself (delegation).
func assertRoleAssignable(ctx context.Context, q *store.Queries, actorID, targetID, roleID string) error {
	if targetID == actorID {
		return forbidden("Tidak dapat mengubah jabatan akun sendiri")
	}
	role, err := q.GetAssignableRole(ctx, roleID)
	if isNoRows(err) {
		return notFound("Jabatan tidak ditemukan")
	}
	if err != nil {
		return err
	}
	if role.DivisionDeletedAt.Valid {
		return conflictCode("Divisi jabatan ini disembunyikan", "ROLE_DIVISION_HIDDEN")
	}

	if _, err := q.LockTargetAccount(ctx, targetID); isNoRows(err) {
		return notFound("Account tidak ditemukan")
	} else if err != nil {
		return err
	}
	target, err := q.GetTargetAccountRole(ctx, targetID)
	if err != nil {
		return err
	}

	actor, err := readActorAccess(ctx, q, actorID)
	if err != nil {
		return err
	}
	if rbac.IsProtectedRole(target.RoleSlug, target.PositionIsSystem) && !actor.isSystem {
		return forbidden("Akun dengan jabatan Developer atau System hanya dapat dikelola oleh akun System")
	}
	if actor.isSystem {
		return nil
	}
	// A non-system actor changes only an account whose current keys it holds (S2-F2, user decision 2026-12-21).
	if missing := rbac.MissingPermissions(actor.permissions, target.Permissions); len(missing) > 0 {
		return forbidden("Akun target memiliki hak akses di luar akses Anda: " + strings.Join(missing, ", "))
	}
	// Rule 2 runs before delegation: a system Role has no keys and would pass the subset check.
	if rbac.IsProtectedRole(role.Slug, role.PositionIsSystem) {
		return forbidden("Jabatan Developer atau System hanya dapat ditetapkan oleh akun System")
	}
	if missing := rbac.MissingPermissions(actor.permissions, role.Permissions); len(missing) > 0 {
		return forbidden("Jabatan tujuan memuat hak akses di luar akses Anda: " + strings.Join(missing, ", "))
	}
	return nil
}

// assertPermissionsDelegable is the delegation rule of PUT /rbac/roles/{id}/permissions (spec §8): a
// non-system actor, per the database, may add only keys that it holds now. Removing keys is free.
// Call it in a transaction after the RBAC_GRANT lock.
func assertPermissionsDelegable(ctx context.Context, q *store.Queries, actorID string, added []string) error {
	if len(added) == 0 {
		return nil
	}
	actor, err := readActorAccess(ctx, q, actorID)
	if err != nil {
		return err
	}
	if actor.isSystem {
		return nil
	}
	if missing := rbac.MissingPermissions(actor.permissions, added); len(missing) > 0 {
		return forbidden("Tidak dapat menambahkan hak akses yang tidak Anda miliki: " + strings.Join(missing, ", "))
	}
	return nil
}
