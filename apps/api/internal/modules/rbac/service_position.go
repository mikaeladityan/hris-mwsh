package rbac

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbacadmin"
)

// ListPositions lists the Positions by rank (system Positions, which have no rank, last) with the
// number of Roles of each. System Positions show only when includeSystem is true.
func (s *Service) ListPositions(ctx context.Context, includeSystem bool, search *string) ([]positionDTO, error) {
	return listPositions(ctx, store.New(s.pool), includeSystem, nil, search)
}

func listPositions(ctx context.Context, q *store.Queries, includeSystem bool, id, search *string) ([]positionDTO, error) {
	rows, err := q.ListPositions(ctx, store.ListPositionsParams{
		IncludeSystem: includeSystem, PositionID: db.TextFromPtr(id), Search: nargNonEmpty(search),
	})
	if err != nil {
		return nil, fmt.Errorf("list positions: %w", err)
	}
	out := make([]positionDTO, len(rows))
	for i, row := range rows {
		out[i] = toPositionDTO(row)
	}
	return out, nil
}

// getPosition reads one Position of any kind inside the transaction of q.
func getPosition(ctx context.Context, q *store.Queries, id string) (positionDTO, error) {
	rows, err := listPositions(ctx, q, true, &id, nil)
	if err != nil {
		return positionDTO{}, err
	}
	if len(rows) == 0 {
		return positionDTO{}, notFound("Posisi tidak ditemukan")
	}
	return rows[0], nil
}

// assertPositionNameFree: the table has no constraint on the name, so the lock keeps it unique.
// The caller holds POSITION_ORDER and passes a tidy name. The name key (employee BR74) catches a stored name that keeps
// its spacing, which SQL lower misses (AC182); the SQL check stays as an additional guard.
func assertPositionNameFree(ctx context.Context, q *store.Queries, name string, excludeID *string) error {
	names, err := q.ListPositionNames(ctx)
	if err != nil {
		return fmt.Errorf("read position names: %w", err)
	}
	exclude := ""
	if excludeID != nil {
		exclude = *excludeID
	}
	if rbacadmin.KeyTaken(rbacadmin.PositionNameKey(name), exclude, len(names), func(i int) (string, string) { return names[i].ID, names[i].Name }) {
		return conflict("Nama posisi sudah digunakan")
	}
	taken, err := q.PositionNameTaken(ctx, store.PositionNameTakenParams{Name: name, ExcludeID: db.TextFromPtr(excludeID)})
	if err != nil {
		return fmt.Errorf("check position name: %w", err)
	}
	if taken {
		return conflict("Nama posisi sudah digunakan")
	}
	return nil
}

// CreatePosition adds a Position at the last rank, under the POSITION_ORDER lock. It tidies the name first (BR74):
// the rules are read once, before the transaction, and a missing value answers 500 with no row (BR79).
func (s *Service) CreatePosition(ctx context.Context, name string, crossDivision bool) (positionDTO, error) {
	rules, err := s.nameTidyRules(ctx)
	if err != nil {
		return positionDTO{}, wrap("create position", err)
	}
	name = nametidy.Tidy(name, rules)
	var out positionDTO
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := takeLock(ctx, q, lockPositionOrder); err != nil {
			return err
		}
		// The create code is shared with the employee import (BR50 item 9).
		id, err := rbacadmin.CreatePosition(ctx, tx, name, crossDivision)
		if err != nil {
			return err
		}
		out, err = getPosition(ctx, q, id)
		return err
	})
	if err != nil {
		return positionDTO{}, wrap("create position", err)
	}
	return out, nil
}

// positionPatch is the body of a Position update: a nil field stays as it is.
type positionPatch struct {
	Name          *string
	CrossDivision *bool
}

// UpdatePosition changes the name and the cross-division flag. The slug never changes.
func (s *Service) UpdatePosition(ctx context.Context, id string, patch positionPatch) (positionDTO, error) {
	// A request with no name reads no rules (BR75). The rules are read once, before the transaction (BR74, BR79).
	if patch.Name != nil {
		rules, err := s.nameTidyRules(ctx)
		if err != nil {
			return positionDTO{}, wrap("update position", err)
		}
		tidy := nametidy.Tidy(*patch.Name, rules)
		patch.Name = &tidy
	}
	var out positionDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		// The lock also keeps the name unique: the table has no DB constraint on name.
		if err := takeLock(ctx, q, lockPositionOrder); err != nil {
			return err
		}
		current, err := q.GetPositionBasics(ctx, id)
		if isNoRows(err) {
			return notFound("Posisi tidak ditemukan")
		}
		if err != nil {
			return err
		}
		if current.IsSystem {
			return forbidden("Posisi system tidak dapat diubah")
		}
		if patch.Name != nil {
			if err := assertPositionNameFree(ctx, q, *patch.Name, &id); err != nil {
				return err
			}
		}
		params := store.UpdatePositionParams{ID: id}
		if patch.Name != nil {
			params.Name = pgtype.Text{String: *patch.Name, Valid: true}
		}
		if patch.CrossDivision != nil {
			params.IsCrossDivision = pgtype.Bool{Bool: *patch.CrossDivision, Valid: true}
		}
		if _, err := q.UpdatePosition(ctx, params); err != nil {
			return err
		}
		out, err = getPosition(ctx, q, id)
		return err
	})
	if err != nil {
		return positionDTO{}, wrap("update position", err)
	}
	return out, nil
}

// writeRanks rewrites every rank in one statement: the rank is the 1-based index in ids (spec §3 rule 7).
func writeRanks(ctx context.Context, q *store.Queries, ids []string) error {
	ranks := make([]int32, len(ids))
	for i := range ids {
		ranks[i] = int32(i + 1)
	}
	return q.WritePositionRanks(ctx, store.WritePositionRanksParams{Ids: ids, Ranks: ranks})
}

// ReorderPositions sets the rank order of the non-system Positions. The list must hold exactly the
// current set; a stale list is a conflict.
func (s *Service) ReorderPositions(ctx context.Context, ids []string) ([]positionDTO, error) {
	var out []positionDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := takeLock(ctx, q, lockPositionOrder); err != nil {
			return err
		}
		current, err := q.ListNonSystemPositionIDs(ctx)
		if err != nil {
			return err
		}
		if len(ids) != len(current) || slices.ContainsFunc(ids, func(id string) bool { return !slices.Contains(current, id) }) {
			return conflictCode("Daftar posisi sudah berubah. Muat ulang lalu coba lagi.", "POSITION_ORDER_STALE")
		}
		if err := writeRanks(ctx, q, ids); err != nil {
			return err
		}
		out, err = listPositions(ctx, q, false, nil, nil)
		return err
	})
	if err != nil {
		return nil, wrap("reorder positions", err)
	}
	return out, nil
}

// DeletePosition deletes an unused, non-system Position and keeps the ranks at 1..n after the gap.
func (s *Service) DeletePosition(ctx context.Context, id string) (positionDTO, error) {
	var out positionDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := takeLock(ctx, q, lockPositionOrder); err != nil {
			return err
		}
		row, err := getPosition(ctx, q, id)
		if err != nil {
			return err
		}
		if row.IsSystem {
			return forbidden("Posisi system tidak dapat dihapus")
		}
		if row.RoleCount > 0 {
			return conflict(fmt.Sprintf("Posisi dipakai oleh %d jabatan", row.RoleCount))
		}
		// An assignment row of an employee keeps the Position (the RESTRICT foreign key is the backstop, D13).
		assignments, err := q.CountAssignmentsInPosition(ctx, id)
		if err != nil {
			return err
		}
		if assignments > 0 {
			return conflict(fmt.Sprintf("Posisi dipakai oleh %d penugasan karyawan", assignments))
		}
		deleted, err := q.DeletePosition(ctx, id)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return notFound("Posisi tidak ditemukan")
		}
		remaining, err := q.ListNonSystemPositionIDs(ctx)
		if err != nil {
			return err
		}
		if len(remaining) > 0 {
			if err := writeRanks(ctx, q, remaining); err != nil {
				return err
			}
		}
		out = row
		return nil
	})
	if isReferencedViolation(err) {
		return positionDTO{}, conflict("Posisi dipakai oleh jabatan atau penugasan karyawan")
	}
	if err != nil {
		return positionDTO{}, wrap("delete position", err)
	}
	return out, nil
}
