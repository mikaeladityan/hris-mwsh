// Package rbacadmin holds the shared create code of a Position and a Role (employee BR50 item 9, plan N3). The
// rbac module and the employee import call it, so neither imports the other (A02, A08). The caller passes the DBTX
// and owns the transaction and the locks: this package never opens a transaction and never takes a lock for you.
//
// Lock order (D14, N2): the account session lock, then DIVISION_TREE, then POSITION_ORDER, then RBAC_GRANT. A
// create of a Position needs POSITION_ORDER; a create of a Role needs DIVISION_TREE and then POSITION_ORDER. Never
// take RBAC_GRANT before them. The lock helpers are here so that a caller does not copy the key numbers.
package rbacadmin

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbacadmin/store"
)

// DBTX is a pool or a transaction.
type DBTX = store.DBTX

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

// LockDivisionTree takes DIVISION_TREE (7_301_001): the lock of Division delete, hide, and Role create.
func LockDivisionTree(ctx context.Context, d DBTX) error {
	if err := store.New(d).LockDivisionTree(ctx); err != nil {
		return fmt.Errorf("rbacadmin: lock division tree: %w", err)
	}
	return nil
}

// LockPositionOrder takes POSITION_ORDER (7_301_002): the lock of every Position write and Role create.
func LockPositionOrder(ctx context.Context, d DBTX) error {
	if err := store.New(d).LockPositionOrder(ctx); err != nil {
		return fmt.Errorf("rbacadmin: lock position order: %w", err)
	}
	return nil
}

// CreatePosition adds a Position at the last rank and returns its id. The caller holds POSITION_ORDER, which also
// keeps the name unique (the table has no constraint on the name). The new Position is not cross-division unless
// crossDivision says so. A taken name answers 409.
func CreatePosition(ctx context.Context, d DBTX, name string, crossDivision bool) (string, error) {
	q := store.New(d)
	taken, err := q.PositionNameTaken(ctx, name)
	if err != nil {
		return "", fmt.Errorf("rbacadmin: check position name: %w", err)
	}
	if taken {
		return "", httpx.Conflict("Nama posisi sudah digunakan", "", nil)
	}
	maxRank, err := q.MaxNonSystemPositionRank(ctx)
	if err != nil {
		return "", fmt.Errorf("rbacadmin: read last rank: %w", err)
	}
	base := NormalizeSlug(name)
	slugs, err := q.ListPositionSlugsWithPrefix(ctx, SlugLookupPrefix(base, PositionSlugMax))
	if err != nil {
		return "", fmt.Errorf("rbacadmin: read position slugs: %w", err)
	}
	id, err := q.InsertPosition(ctx, store.InsertPositionParams{
		Name: name, Slug: NextAvailableSlug(base, slugs, PositionSlugMax),
		Rank: pgtype.Int4{Int32: maxRank + 1, Valid: true}, IsCrossDivision: crossDivision,
	})
	if db.ErrorCode(err) == pgUniqueViolation {
		return "", httpx.Conflict("Slug posisi sudah digunakan", "", nil)
	}
	if err != nil {
		return "", fmt.Errorf("rbacadmin: insert position: %w", err)
	}
	return id, nil
}
