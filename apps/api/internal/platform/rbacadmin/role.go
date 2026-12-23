package rbacadmin

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbacadmin/store"
)

// CreateRole creates a Role (a Jabatan) for a visible Division and a non-system Position, with no permission key,
// and returns its id. The caller holds DIVISION_TREE and then POSITION_ORDER. The slug is
// <division slug>-<position slug> with a -2, -3 suffix when it is taken, and it never changes.
func CreateRole(ctx context.Context, d DBTX, divisionID, positionID string) (string, error) {
	q := store.New(d)
	division, err := q.GetVisibleDivisionForRole(ctx, divisionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.NotFound("Divisi tidak ditemukan", "")
	}
	if err != nil {
		return "", fmt.Errorf("rbacadmin: read division: %w", err)
	}
	position, err := q.GetPositionBasics(ctx, positionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.NotFound("Posisi tidak ditemukan", "")
	}
	if err != nil {
		return "", fmt.Errorf("rbacadmin: read position: %w", err)
	}
	if position.IsSystem {
		return "", httpx.Forbidden("Posisi system tidak dapat dipakai untuk jabatan baru", "")
	}
	exists, err := q.RoleExistsForPair(ctx, store.RoleExistsForPairParams{DivisionID: division.ID, PositionID: position.ID})
	if err != nil {
		return "", fmt.Errorf("rbacadmin: check role pair: %w", err)
	}
	if exists {
		return "", httpx.Conflict("Jabatan dengan divisi dan posisi ini sudah ada", "", nil)
	}

	base := division.Slug + "-" + position.Slug
	slugs, err := q.ListRoleSlugsWithPrefix(ctx, SlugLookupPrefix(base, RoleSlugMax))
	if err != nil {
		return "", fmt.Errorf("rbacadmin: read role slugs: %w", err)
	}
	id, err := q.InsertRole(ctx, store.InsertRoleParams{
		Slug: NextAvailableSlug(base, slugs, RoleSlugMax), DivisionID: division.ID, PositionID: position.ID,
	})
	switch db.ErrorCode(err) {
	case pgUniqueViolation:
		return "", httpx.Conflict("Jabatan dengan divisi dan posisi ini sudah ada", "", nil)
	case pgForeignKeyViolation:
		return "", httpx.NotFound("Divisi atau posisi tidak ditemukan", "")
	}
	if err != nil {
		return "", fmt.Errorf("rbacadmin: insert role: %w", err)
	}
	return id, nil
}
