package rbac

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Visibility filters of the Division list (#114).
const (
	visibilityActive = "active"
	visibilityHidden = "hidden"
	visibilityAll    = "all"
)

type divisionQuery struct {
	Page, Take int32
	Search     *string
	ParentID   *string
	Visibility string
	// echo is the validated query that the response returns.
	Echo map[string]any
}

// ListDivisions lists Divisions by visibility. Any RBAC read key lists active Divisions; the hidden
// and all views need the manage key, which the handler checks before this call.
func (s *Service) ListDivisions(ctx context.Context, query divisionQuery) (page[divisionDTO], error) {
	q := store.New(s.pool)
	rows, err := q.ListDivisions(ctx, store.ListDivisionsParams{
		Visibility: query.Visibility, ParentID: nargNonEmpty(query.ParentID), Search: nargNonEmpty(query.Search),
		RowLimit: query.Take, RowOffset: offsetOf(query.Page, query.Take),
	})
	if err != nil {
		return page[divisionDTO]{}, fmt.Errorf("list divisions: %w", err)
	}
	total, err := q.CountDivisions(ctx, store.CountDivisionsParams{
		Visibility: query.Visibility, ParentID: nargNonEmpty(query.ParentID), Search: nargNonEmpty(query.Search),
	})
	if err != nil {
		return page[divisionDTO]{}, fmt.Errorf("count divisions: %w", err)
	}
	items := make([]divisionDTO, len(rows))
	for i, row := range rows {
		items[i] = toDivisionDTO(row)
	}
	return page[divisionDTO]{Items: items, Total: int(total), Page: int(query.Page), Take: int(query.Take), Query: query.Echo}, nil
}

// GetDivision reads one visible Division.
func (s *Service) GetDivision(ctx context.Context, id string) (divisionDTO, error) {
	row, err := store.New(s.pool).GetDivision(ctx, id)
	if isNoRows(err) || (err == nil && row.DeletedAt.Valid) {
		return divisionDTO{}, notFound("Divisi tidak ditemukan")
	}
	if err != nil {
		return divisionDTO{}, fmt.Errorf("get division: %w", err)
	}
	return toDivisionDTO(row), nil
}

// DivisionTree returns the active Divisions as a forest, each with its Roles. One query per table,
// joined in memory (spec §8).
// Each Role `account_count` counts the accounts inside the company scope of the actor (BR-R3).
func (s *Service) DivisionTree(ctx context.Context, actor auth.User) ([]treeNodeDTO, error) {
	q := store.New(s.pool)
	scope, err := readScope(ctx, s.pool, actor)
	if err != nil {
		return nil, err
	}
	divisions, err := q.ListActiveDivisionTreeRows(ctx)
	if err != nil {
		return nil, fmt.Errorf("tree divisions: %w", err)
	}
	roles, err := q.ListTreeRoles(ctx)
	if err != nil {
		return nil, fmt.Errorf("tree roles: %w", err)
	}
	counts, err := q.CountAccountsPerRole(ctx, store.CountAccountsPerRoleParams{ScopeAll: scope.All, CompanyIds: scope.IDs})
	if err != nil {
		return nil, fmt.Errorf("tree account counts: %w", err)
	}

	accountCount := make(map[string]int, len(counts))
	for _, c := range counts {
		accountCount[c.RoleID] = int(c.AccountCount)
	}
	// System Roles (rank null) first, then by rank, then by Position name.
	sort.SliceStable(roles, func(i, j int) bool {
		a, b := roles[i], roles[j]
		if ra, rb := a.PositionRank.Int32, b.PositionRank.Int32; ra != rb {
			return ra < rb
		}
		return strings.Compare(a.PositionName, b.PositionName) < 0
	})
	rolesByDivision := map[string][]treeRoleDTO{}
	for _, role := range roles {
		rolesByDivision[role.DivisionID] = append(rolesByDivision[role.DivisionID], treeRoleDTO{
			ID: role.ID, Slug: role.Slug, Name: rbac.RoleDisplayName(role.DivisionName, role.PositionName),
			Position: rolePositionDTO{
				ID: role.PositionID, Name: role.PositionName, Slug: role.PositionSlug, Rank: intPtr(role.PositionRank),
				IsSystem: role.PositionIsSystem, IsCrossDivision: role.PositionIsCrossDivision,
			},
			AccountCount: accountCount[role.ID],
		})
	}

	rows := make([]treeRow, len(divisions))
	for i, d := range divisions {
		rows[i] = treeRow{ID: d.ID, Name: d.Name, Slug: d.Slug, ParentID: textOrEmpty(d.ParentID)}
	}
	var toNode func(n *treeNode) treeNodeDTO
	toNode = func(n *treeNode) treeNodeDTO {
		node := treeNodeDTO{
			ID: n.ID, Name: n.Name, Slug: n.Slug, Roles: orEmptyRoles(rolesByDivision[n.ID]),
			Children: make([]treeNodeDTO, len(n.Children)),
		}
		if n.ParentID != "" {
			parent := n.ParentID
			node.ParentID = &parent
		}
		for i, child := range n.Children {
			node.Children[i] = toNode(child)
		}
		return node
	}
	roots := buildTree(rows)
	out := make([]treeNodeDTO, len(roots))
	for i, root := range roots {
		out[i] = toNode(root)
	}
	return out, nil
}

func orEmptyRoles(roles []treeRoleDTO) []treeRoleDTO {
	if roles == nil {
		return []treeRoleDTO{}
	}
	return roles
}

// assertParentVisible: the parent must exist and be visible.
func assertParentVisible(ctx context.Context, q *store.Queries, parentID string) error {
	visible, err := q.DivisionIsVisible(ctx, parentID)
	if err != nil {
		return fmt.Errorf("check parent division: %w", err)
	}
	if !visible {
		return notFound("Divisi induk tidak ditemukan")
	}
	return nil
}

// assertSiblingNameFree: spec §3 rule 5. The name is unique among siblings of one parent,
// case-insensitive. A hidden sibling counts.
func assertSiblingNameFree(ctx context.Context, q *store.Queries, name string, parentID *string, excludeID *string) error {
	taken, err := q.DivisionSiblingNameTaken(ctx, store.DivisionSiblingNameTakenParams{
		ParentID: db.TextFromPtr(parentID), Name: name, ExcludeID: db.TextFromPtr(excludeID),
	})
	if err != nil {
		return fmt.Errorf("check division name: %w", err)
	}
	if taken {
		return conflict("Nama divisi sudah digunakan di induk yang sama")
	}
	return nil
}

func nextDivisionSlug(ctx context.Context, q *store.Queries, name string) (string, error) {
	base := normalizeSlug(name)
	taken, err := q.ListDivisionSlugsWithPrefix(ctx, slugLookupPrefix(base, divisionSlugMax))
	if err != nil {
		return "", fmt.Errorf("list division slugs: %w", err)
	}
	return nextAvailableSlug(base, taken, divisionSlugMax), nil
}

// CreateDivision creates a Division under the optional visible parent.
func (s *Service) CreateDivision(ctx context.Context, name string, parentID *string) (divisionDTO, error) {
	var out divisionDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := takeLock(ctx, q, lockDivisionTree); err != nil {
			return err
		}
		if parentID != nil {
			if err := assertParentVisible(ctx, q, *parentID); err != nil {
				return err
			}
		}
		if err := assertSiblingNameFree(ctx, q, name, parentID, nil); err != nil {
			return err
		}
		slug, err := nextDivisionSlug(ctx, q, name)
		if err != nil {
			return err
		}
		row, err := q.InsertDivision(ctx, store.InsertDivisionParams{Name: name, Slug: slug, ParentID: db.TextFromPtr(parentID)})
		if err != nil {
			return err
		}
		out = toDivisionDTO(row)
		return nil
	})
	if appErr := divisionUniqueConflict(err); appErr != nil {
		return divisionDTO{}, appErr
	}
	if db.ErrorCode(err) == pgUniqueViolation {
		// Another unique violation keeps the old answer.
		return divisionDTO{}, conflict("Slug divisi sudah digunakan")
	}
	if err != nil {
		return divisionDTO{}, fmt.Errorf("create division: %w", err)
	}
	return out, nil
}

// divisionPatch is the body of a Division update. A nil Name keeps the name; ParentSet false keeps the parent.
type divisionPatch struct {
	Name      *string
	ParentSet bool
	ParentID  *string
}

func sameParent(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// UpdateDivision renames a Division or moves it under another parent. A move cannot create a cycle.
func (s *Service) UpdateDivision(ctx context.Context, id string, patch divisionPatch) (divisionDTO, error) {
	var out divisionDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := takeLock(ctx, q, lockDivisionTree); err != nil {
			return err
		}
		current, err := q.ListVisibleDivisionBasics(ctx, id)
		if isNoRows(err) {
			return notFound("Divisi tidak ditemukan")
		}
		if err != nil {
			return err
		}
		currentParent := db.PtrFromText(current.ParentID)
		parentID := currentParent
		if patch.ParentSet {
			parentID = patch.ParentID
		}
		moved := !sameParent(parentID, currentParent)
		if moved {
			if current.Slug == systemDivisionSlug {
				return conflict("Divisi System tidak dapat dipindah")
			}
			if parentID != nil {
				if err := assertParentVisible(ctx, q, *parentID); err != nil {
					return err
				}
				// Read the tree after the lock: a parallel move is committed or not started.
				all, err := q.ListAllDivisionParents(ctx)
				if err != nil {
					return err
				}
				rows := make([]parentRow, len(all))
				for i, r := range all {
					rows[i] = parentRow{ID: r.ID, ParentID: textOrEmpty(r.ParentID)}
				}
				if wouldCreateCycle(rows, id, *parentID) {
					return conflictCode("Divisi tidak dapat dipindah ke dirinya sendiri atau ke sub-divisinya", "DIVISION_CYCLE")
				}
			}
		}
		name := current.Name
		if patch.Name != nil {
			name = *patch.Name
		}
		if name != current.Name || moved {
			if err := assertSiblingNameFree(ctx, q, name, parentID, &id); err != nil {
				return err
			}
		}
		row, err := q.UpdateDivision(ctx, store.UpdateDivisionParams{ID: id, Name: name, ParentID: db.TextFromPtr(parentID)})
		if isNoRows(err) {
			return notFound("Divisi tidak ditemukan")
		}
		if err != nil {
			return err
		}
		out = toDivisionDTO(row)
		return nil
	})
	if appErr := divisionUniqueConflict(err); appErr != nil {
		return divisionDTO{}, appErr
	}
	if err != nil {
		return divisionDTO{}, wrap("update division", err)
	}
	return out, nil
}

// ChangeDivisionVisibility hides or shows a Division. Hide competes with every Role assignment
// (ROLE_DIVISION_HIDDEN), so it takes the grant lock too. The order is always DIVISION_TREE then
// RBAC_GRANT; an assignment takes RBAC_GRANT only, so no deadlock.
func (s *Service) ChangeDivisionVisibility(ctx context.Context, id, action string) (divisionDTO, error) {
	var out divisionDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := takeLock(ctx, q, lockDivisionTree); err != nil {
			return err
		}
		if err := takeLock(ctx, q, lockRbacGrant); err != nil {
			return err
		}
		state, err := q.GetDivisionWithParentState(ctx, id)
		if isNoRows(err) {
			return notFound("Divisi tidak ditemukan")
		}
		if err != nil {
			return err
		}

		if action == "hide" {
			if err := s.assertHideable(ctx, q, id, state.Slug, state.DeletedAt.Valid); err != nil {
				return err
			}
		} else {
			if !state.DeletedAt.Valid {
				return conflict("Divisi sudah terlihat")
			}
			if state.ParentID.Valid && state.ParentDeletedAt.Valid {
				return conflict("Tampilkan divisi induk terlebih dahulu")
			}
		}

		var row store.Division
		if action == "hide" {
			row, err = q.HideDivision(ctx, id)
		} else {
			row, err = q.ShowDivision(ctx, id)
		}
		if isNoRows(err) {
			return notFound("Divisi tidak ditemukan")
		}
		if err != nil {
			return err
		}
		out = toDivisionDTO(row)
		return nil
	})
	if err != nil {
		return divisionDTO{}, wrap("change division visibility", err)
	}
	return out, nil
}

func (s *Service) assertHideable(ctx context.Context, q *store.Queries, id, slug string, hidden bool) error {
	if slug == systemDivisionSlug {
		return conflict("Divisi System tidak dapat disembunyikan")
	}
	if hidden {
		return conflict("Divisi sudah disembunyikan")
	}
	children, err := q.CountActiveChildDivisions(ctx, db.TextFromPtr(&id))
	if err != nil {
		return err
	}
	if children > 0 {
		return conflict(fmt.Sprintf("Divisi memiliki %d sub-divisi aktif", children))
	}
	accounts, err := q.CountAccountsInDivision(ctx, id)
	if err != nil {
		return err
	}
	if accounts > 0 {
		return conflict(fmt.Sprintf("Divisi memiliki %d akun", accounts))
	}
	return nil
}

// HardDeleteDivision deletes an empty Division for good and returns its row, for the log.
func (s *Service) HardDeleteDivision(ctx context.Context, id string) (divisionDTO, error) {
	var out divisionDTO
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := takeLock(ctx, q, lockDivisionTree); err != nil {
			return err
		}
		row, err := q.GetDivision(ctx, id)
		if isNoRows(err) {
			return notFound("Divisi tidak ditemukan")
		}
		if err != nil {
			return err
		}
		if row.Slug == systemDivisionSlug {
			return conflict("Divisi System tidak dapat dihapus")
		}
		children, err := q.CountChildDivisions(ctx, db.TextFromPtr(&id))
		if err != nil {
			return err
		}
		if children > 0 {
			return conflict(fmt.Sprintf("Hapus %d sub-divisi dulu sebelum hapus divisi", children))
		}
		roles, err := q.CountRolesInDivision(ctx, id)
		if err != nil {
			return err
		}
		if roles > 0 {
			return conflict(fmt.Sprintf("Hapus %d jabatan dulu sebelum hapus divisi", roles))
		}
		// An assignment row of an employee keeps the Division (the RESTRICT foreign key is the backstop, D13).
		assignments, err := q.CountAssignmentsInDivision(ctx, id)
		if err != nil {
			return err
		}
		if assignments > 0 {
			return conflict(fmt.Sprintf("Divisi dipakai oleh %d penugasan karyawan", assignments))
		}
		deleted, err := q.DeleteDivision(ctx, id)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return notFound("Divisi tidak ditemukan")
		}
		out = toDivisionDTO(row)
		return nil
	})
	if isReferencedViolation(err) {
		return divisionDTO{}, conflict("Divisi masih dipakai oleh jabatan, sub-divisi, atau penugasan karyawan")
	}
	if err != nil {
		return divisionDTO{}, wrap("delete division", err)
	}
	return out, nil
}

// wrap keeps a client error (httpx.AppError) as it is and adds context to any other error.
func wrap(operation string, err error) error {
	var appErr *httpx.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return fmt.Errorf("%s: %w", operation, err)
}
