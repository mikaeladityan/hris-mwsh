package rbac

import (
	"context"
	"fmt"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

type accountQuery struct {
	Page, Take int32
	Search     *string
	RoleID     *string
	Echo       map[string]any
}

// ListAccounts lists Accounts for Role assignment, with only non-sensitive fields.
func (s *Service) ListAccounts(ctx context.Context, query accountQuery) (page[accountDTO], error) {
	q := store.New(s.pool)
	rows, err := q.ListRbacAccounts(ctx, store.ListRbacAccountsParams{
		RoleID: nargNonEmpty(query.RoleID), Search: nargNonEmpty(query.Search),
		RowLimit: query.Take, RowOffset: offsetOf(query.Page, query.Take),
	})
	if err != nil {
		return page[accountDTO]{}, fmt.Errorf("list accounts: %w", err)
	}
	total, err := q.CountRbacAccounts(ctx, store.CountRbacAccountsParams{
		RoleID: nargNonEmpty(query.RoleID), Search: nargNonEmpty(query.Search),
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
func (s *Service) AssignRole(ctx context.Context, accountID, roleID, actorID string) (accountDTO, error) {
	var out accountDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := q.LockAccountSessions(ctx, store.LockAccountSessionsParams{
			Namespace: accountSessionLockNamespace, AccountID: accountID,
		}); err != nil {
			return err
		}
		if err := takeLock(ctx, q, lockRbacGrant); err != nil {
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
		if err := q.RevokeAccountRefreshTokens(ctx, accountID); err != nil {
			return err
		}
		stamped, err := q.StampAccountRevocation(ctx, accountID)
		if err != nil {
			return err
		}
		if stamped == 0 {
			return notFound("Account not found")
		}
		rows, err := q.ListRbacAccounts(ctx, store.ListRbacAccountsParams{AccountID: db.TextFromPtr(&accountID), RowLimit: 1})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound("Account tidak ditemukan")
		}
		out = toAccountDTO(rows[0])
		return nil
	})
	if err != nil {
		return accountDTO{}, wrap("assign role", err)
	}
	return out, nil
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
