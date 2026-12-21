package user

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// isProtected is true for the developer Role and for every Role on a system Position (#108): such an
// account stays under system-actor control.
func isProtected(roleSlug string, positionIsSystem bool) bool {
	return roleSlug == "developer" || positionIsSystem
}

// missingPermissions returns the keys in required that held does not contain, each once.
func missingPermissions(held, required []string) []string {
	var missing []string
	for _, key := range required {
		if !slices.Contains(held, key) && !slices.Contains(missing, key) {
			missing = append(missing, key)
		}
	}
	return missing
}

// assertRoleAssignable is the protection and delegation rules for every path of this module that sets a
// Role on an account (spec §8): POST /users and PATCH /users/{id}/role. The caller runs it inside a
// transaction after it took the RBAC_GRANT lock. targetID "" means a new account.
func assertRoleAssignable(ctx context.Context, q *store.Queries, actorID, targetID, roleID string) error {
	// Rule 1: no change to the actor's own account.
	if targetID != "" && targetID == actorID {
		return httpx.Forbidden("Tidak dapat mengubah jabatan akun sendiri", "")
	}

	role, err := q.GetRoleForAssignment(ctx, roleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("Jabatan tidak ditemukan", "")
	}
	if err != nil {
		return fmt.Errorf("user: read role: %w", err)
	}
	if role.DivisionDeletedAt.Valid {
		return httpx.Conflict("Divisi jabatan ini disembunyikan", "ROLE_DIVISION_HIDDEN", nil)
	}

	// Rule 4: lock the target row; read its current Role under the lock.
	targetProtected := false
	if targetID != "" {
		if _, err := q.LockAccountRow(ctx, targetID); errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("Account tidak ditemukan", "")
		} else if err != nil {
			return fmt.Errorf("user: lock target: %w", err)
		}
		target, err := q.GetAccountAccess(ctx, targetID)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("Account tidak ditemukan", "")
		}
		if err != nil {
			return fmt.Errorf("user: read target: %w", err)
		}
		targetProtected = isProtected(target.RoleSlug, target.PositionIsSystem)
	}

	actor, err := q.ReadActorAccess(ctx, actorID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && actor.Status != store.STATUSACTIVE) {
		return httpx.Forbidden("Akun Anda tidak aktif", "")
	}
	if err != nil {
		return fmt.Errorf("user: read actor: %w", err)
	}
	destinationProtected := isProtected(role.Slug, role.PositionIsSystem)

	// Rule 5: the User module never sets or changes a system Role.
	if destinationProtected {
		return httpx.Forbidden("Jabatan Developer atau System hanya dapat ditetapkan melalui RBAC", "")
	}
	// Rule 3 (the User module, for every actor): a protected account stays protected.
	if targetProtected {
		return httpx.Forbidden("Akun dengan jabatan Developer atau System hanya dapat dikelola oleh akun System", "")
	}
	// Delegation: a non-system actor may give only the keys it holds now.
	if !actor.PositionIsSystem {
		if missing := missingPermissions(actor.Permissions, role.Permissions); len(missing) > 0 {
			return httpx.Forbidden("Jabatan tujuan memuat hak akses di luar akses Anda: "+strings.Join(missing, ", "), "")
		}
	}
	return nil
}
