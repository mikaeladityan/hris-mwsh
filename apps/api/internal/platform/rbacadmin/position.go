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
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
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

// FindPosition returns the id of the non-system Position with the name (without case), and false when there is
// none. The caller holds POSITION_ORDER, so the answer holds until COMMIT.
func FindPosition(ctx context.Context, d DBTX, name string) (string, bool, error) {
	id, err := store.New(d).GetPositionIDByName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("rbacadmin: find position: %w", err)
	}
	return id, true, nil
}

// JabatanExists reports whether a Role exists for the pair of a Division and a Position.
func JabatanExists(ctx context.Context, d DBTX, divisionID, positionID string) (bool, error) {
	found, err := store.New(d).RoleExistsForPair(ctx, store.RoleExistsForPairParams{DivisionID: divisionID, PositionID: positionID})
	if err != nil {
		return false, fmt.Errorf("rbacadmin: check role pair: %w", err)
	}
	return found, nil
}

// PositionNameKey is the key that the unique check of a Position name compares (employee BR72, BR74). A stored name
// keeps its spacing (BR78), so the key collapses the white space first. For every valid rule set the key of the tidy
// result equals the key of the collapsed text (plan N2, proved by TestN2 in platform/nametidy), so the key needs no
// rules and this package never reads Settings (A08).
func PositionNameKey(name string) string {
	return nametidy.Key(strings.Join(strings.Fields(name), " "))
}

// PositionNameKeyTaken reports whether a stored Position other than excludeID (empty: none) has the same name key
// as name. It reads every name once. The caller holds POSITION_ORDER, so the answer holds until COMMIT.
func PositionNameKeyTaken(ctx context.Context, d DBTX, name, excludeID string) (bool, error) {
	rows, err := store.New(d).ListPositionNames(ctx)
	if err != nil {
		return false, fmt.Errorf("rbacadmin: read position names: %w", err)
	}
	return KeyTaken(PositionNameKey(name), excludeID, len(rows), func(i int) (string, string) { return rows[i].ID, rows[i].Name }), nil
}

// KeyTaken is the comparison of PositionNameKeyTaken over n stored rows: at returns the id and the name of row i.
// The rbac module calls it with its own query rows.
func KeyTaken(key, excludeID string, n int, at func(i int) (id, name string)) bool {
	for i := range n {
		id, name := at(i)
		if id != excludeID && PositionNameKey(name) == key {
			return true
		}
	}
	return false
}

// CreatePosition adds a Position at the last rank and returns its id. The caller holds POSITION_ORDER, which also
// keeps the name unique (the table has no constraint on the name), and passes a name that it has already tidied. A
// stored name that has the same key (PositionNameKey) or the same lower-case text answers 409. The new Position is not
// cross-division unless crossDivision says so.
func CreatePosition(ctx context.Context, d DBTX, name string, crossDivision bool) (string, error) {
	q := store.New(d)
	keyTaken, err := PositionNameKeyTaken(ctx, d, name, "")
	if err != nil {
		return "", err
	}
	if keyTaken {
		return "", httpx.Conflict("Nama posisi sudah digunakan", "", nil)
	}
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
