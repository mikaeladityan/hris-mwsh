package rbac

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

type roleQuery struct {
	Page, Take             int32
	DivisionID, PositionID *string
	Search                 *string
	Echo                   map[string]any
}

// ListRoles lists Roles with the number of Accounts of each, never the Accounts.
// `account_count` counts the accounts inside the company scope of the actor (BR-R3).
func (s *Service) ListRoles(ctx context.Context, actor auth.User, query roleQuery) (page[roleDTO], error) {
	q := store.New(s.pool)
	scope, err := readScope(ctx, s.pool, actor)
	if err != nil {
		return page[roleDTO]{}, err
	}
	rows, err := q.ListRoles(ctx, store.ListRolesParams{
		DivisionID: nargNonEmpty(query.DivisionID), PositionID: nargNonEmpty(query.PositionID), Search: nargNonEmpty(query.Search),
		ScopeAll: scope.All, CompanyIds: scope.IDs,
		RowLimit: query.Take, RowOffset: offsetOf(query.Page, query.Take),
	})
	if err != nil {
		return page[roleDTO]{}, fmt.Errorf("list roles: %w", err)
	}
	total, err := q.CountRoles(ctx, store.CountRolesParams{
		DivisionID: nargNonEmpty(query.DivisionID), PositionID: nargNonEmpty(query.PositionID), Search: nargNonEmpty(query.Search),
	})
	if err != nil {
		return page[roleDTO]{}, fmt.Errorf("count roles: %w", err)
	}
	items := make([]roleDTO, len(rows))
	for i, row := range rows {
		items[i] = toRoleDTO(row)
	}
	return page[roleDTO]{Items: items, Total: int(total), Page: int(query.Page), Take: int(query.Take), Query: query.Echo}, nil
}

// readRole reads one Role inside the transaction (or on the pool) of q. `account_count` counts the accounts
// inside scope.
func readRole(ctx context.Context, q *store.Queries, id string, scope rbac.Scope) (roleDTO, error) {
	rows, err := q.ListRoles(ctx, store.ListRolesParams{
		RoleID: db.TextFromPtr(&id), RowLimit: 1, ScopeAll: scope.All, CompanyIds: scope.IDs,
	})
	if err != nil {
		return roleDTO{}, fmt.Errorf("get role: %w", err)
	}
	if len(rows) == 0 {
		return roleDTO{}, notFound("Jabatan tidak ditemukan")
	}
	return toRoleDTO(rows[0]), nil
}

// getRole reads one Role with the real count of its accounts. The writes and the delete guard use it: the guard
// must count every account (BR-R5), and the write result of an actor with the all scope shows the same count.
func getRole(ctx context.Context, q *store.Queries, id string) (roleDTO, error) {
	return readRole(ctx, q, id, rbac.Scope{All: true, IDs: []string{}})
}

// GetRole reads one Role. `account_count` counts the accounts inside the company scope of the actor (BR-R3).
func (s *Service) GetRole(ctx context.Context, actor auth.User, id string) (roleDTO, error) {
	scope, err := readScope(ctx, s.pool, actor)
	if err != nil {
		return roleDTO{}, err
	}
	return readRole(ctx, store.New(s.pool), id, scope)
}

// CreateRole creates a Role for a visible Division and a non-system Position, with no permission key.
// It serializes with Division delete and hide (DIVISION_TREE) and with Position delete (POSITION_ORDER).
// The lock order is DIVISION_TREE then POSITION_ORDER; no other path takes them in reverse order.
func (s *Service) CreateRole(ctx context.Context, divisionID, positionID string) (roleDTO, error) {
	var out roleDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := takeLock(ctx, q, lockDivisionTree); err != nil {
			return err
		}
		if err := takeLock(ctx, q, lockPositionOrder); err != nil {
			return err
		}
		division, err := q.GetVisibleDivisionForRole(ctx, divisionID)
		if isNoRows(err) {
			return notFound("Divisi tidak ditemukan")
		}
		if err != nil {
			return err
		}
		position, err := q.GetPositionBasics(ctx, positionID)
		if isNoRows(err) {
			return notFound("Posisi tidak ditemukan")
		}
		if err != nil {
			return err
		}
		if position.IsSystem {
			return forbidden("Posisi system tidak dapat dipakai untuk jabatan baru")
		}
		exists, err := q.RoleExistsForPair(ctx, store.RoleExistsForPairParams{DivisionID: division.ID, PositionID: position.ID})
		if err != nil {
			return err
		}
		if exists {
			return conflict("Jabatan dengan divisi dan posisi ini sudah ada")
		}

		// Spec §3 rule 4: slug = <division slug>-<position slug>, suffix -2, -3; it never changes.
		base := division.Slug + "-" + position.Slug
		taken, err := q.ListRoleSlugsWithPrefix(ctx, slugLookupPrefix(base, roleSlugMax))
		if err != nil {
			return err
		}
		id, err := q.InsertRole(ctx, store.InsertRoleParams{
			Slug: nextAvailableSlug(base, taken, roleSlugMax), DivisionID: division.ID, PositionID: position.ID,
		})
		if err != nil {
			return err
		}
		out, err = getRole(ctx, q, id)
		return err
	})
	switch db.ErrorCode(err) {
	case pgUniqueViolation:
		return roleDTO{}, conflict("Jabatan dengan divisi dan posisi ini sudah ada")
	case pgForeignKeyViolation:
		return roleDTO{}, notFound("Divisi atau posisi tidak ditemukan")
	}
	if err != nil {
		return roleDTO{}, wrap("create role", err)
	}
	return out, nil
}

// uniqueKeys drops duplicate keys and keeps the first-seen order.
func uniqueKeys(keys []string) []string {
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		if !slices.Contains(out, key) {
			out = append(out, key)
		}
	}
	return out
}

// assertKeysValid: BR29. Every key must be a key of the static registry.
func assertKeysValid(keys []string) error {
	var invalid []string
	for _, key := range keys {
		if !slices.Contains(rbac.Keys, key) {
			invalid = append(invalid, key)
		}
	}
	if len(invalid) > 0 {
		return httpx.Validation("Permission key tidak valid: "+strings.Join(invalid, ", "), nil)
	}
	return nil
}

// UpdateRolePermissions replaces the permission keys of a Role. A non-system actor, per the database,
// may add only the keys that it holds now; removing keys is free (spec §8).
func (s *Service) UpdateRolePermissions(ctx context.Context, id string, permissions []string, actorID string) (roleDTO, error) {
	next := uniqueKeys(permissions)
	if err := assertKeysValid(next); err != nil {
		return roleDTO{}, err
	}
	var out roleDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := takeLock(ctx, q, lockRbacGrant); err != nil {
			return err
		}
		// Reads the Role and locks its row, so the old and the new list compare on one row version.
		if _, err := q.LockRole(ctx, id); isNoRows(err) {
			return notFound("Jabatan tidak ditemukan")
		} else if err != nil {
			return err
		}
		current, err := q.GetRoleForPermissionChange(ctx, id)
		if err != nil {
			return err
		}
		if rbac.IsProtectedRole(current.Slug, current.IsSystem) {
			return httpx.Validation("Jabatan system memiliki akses penuh otomatis. Daftar hak akses tidak dipakai.", nil)
		}
		added := make([]string, 0, len(next))
		for _, key := range next {
			if !slices.Contains(current.Permissions, key) {
				added = append(added, key)
			}
		}
		if err := assertPermissionsDelegable(ctx, q, actorID, added); err != nil {
			return err
		}
		if _, err := q.UpdateRolePermissions(ctx, store.UpdateRolePermissionsParams{ID: id, Permissions: next}); err != nil {
			return err
		}
		out, err = getRole(ctx, q, id)
		return err
	})
	if err != nil {
		return roleDTO{}, wrap("update role permissions", err)
	}
	return out, nil
}

// DeleteRole deletes a Role that no Account uses. A protected Role is never deleted.
func (s *Service) DeleteRole(ctx context.Context, id string) (roleDTO, error) {
	var out roleDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := takeLock(ctx, q, lockRbacGrant); err != nil {
			return err
		}
		row, err := getRole(ctx, q, id)
		if err != nil {
			return err
		}
		if rbac.IsProtectedRole(row.Slug, row.Position.IsSystem) {
			return forbidden("Jabatan system tidak dapat dihapus")
		}
		if row.AccountCount > 0 {
			return conflict(fmt.Sprintf("Jabatan masih dipakai oleh %d akun", row.AccountCount))
		}
		deleted, err := q.DeleteRole(ctx, id)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return notFound("Jabatan tidak ditemukan")
		}
		out = row
		return nil
	})
	if isReferencedViolation(err) {
		return roleDTO{}, conflict("Jabatan masih dipakai oleh akun")
	}
	if err != nil {
		return roleDTO{}, wrap("delete role", err)
	}
	return out, nil
}

// ListPermissions lists every key that the Hak Akses editor can offer: the registry keys, each with
// its level and prerequisites, in catalog order.
func (s *Service) ListPermissions() []permissionItemDTO {
	out := make([]permissionItemDTO, len(rbac.Catalog))
	for i, entry := range rbac.Catalog {
		dependsOn := entry.DependsOn
		if dependsOn == nil {
			dependsOn = []string{}
		}
		out[i] = permissionItemDTO{
			Key: entry.Key, Description: entry.Description, Module: entry.Group, Level: entry.Level, DependsOn: dependsOn,
		}
	}
	return out
}
