package rbac

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbacadmin"
)

// Port of apps/api/src/lib/rbac/ (slug.ts, division-tree.ts, role-name.ts, locks.ts).

// The advisory lock keys of the RBAC changes (spec §8). They are global transaction-scoped locks.
// Lock order: the account session lock first, then DIVISION_TREE, then POSITION_ORDER, then RBAC_GRANT.
const (
	lockDivisionTree  int64 = 7_301_001
	lockPositionOrder int64 = 7_301_002
	lockRbacGrant     int64 = 7_301_003
)

// accountSessionLockNamespace is the first key of the per-account session lock (D14). The second
// key is the hash of the account ID. Every writer of the account refresh tokens takes it first.
const accountSessionLockNamespace int32 = 7_302_001

const (
	systemDivisionSlug = "system"
	divisionSlugMax    = 100
	positionSlugMax    = 100
	roleSlugMax        = 200
)

// The slug rules live in platform/rbacadmin, which the employee import shares (BR50 item 9). These three names stay
// so that the division code and the unit tests of this module read as before.
func normalizeSlug(name string) string { return rbacadmin.NormalizeSlug(name) }

func nextAvailableSlug(base string, taken []string, maxLength int) string {
	return rbacadmin.NextAvailableSlug(base, taken, maxLength)
}

func slugLookupPrefix(base string, maxLength int) string {
	return rbacadmin.SlugLookupPrefix(base, maxLength)
}

// parentRow is one Division with its parent. ParentID "" is a root.
type parentRow struct{ ID, ParentID string }

// descendantIDs returns the IDs of every level below id. id itself is not in the result. It is safe on cyclic data.
func descendantIDs(rows []parentRow, id string) map[string]struct{} {
	children := map[string][]string{}
	for _, row := range rows {
		if row.ParentID != "" {
			children[row.ParentID] = append(children[row.ParentID], row.ID)
		}
	}
	result := map[string]struct{}{}
	stack := []string{id}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, child := range children[current] {
			if _, seen := result[child]; child == id || seen {
				continue
			}
			result[child] = struct{}{}
			stack = append(stack, child)
		}
	}
	return result
}

// wouldCreateCycle is true when newParentID is id or one of its descendants. "" is the root: never a cycle.
func wouldCreateCycle(rows []parentRow, id, newParentID string) bool {
	if newParentID == "" {
		return false
	}
	if newParentID == id {
		return true
	}
	_, below := descendantIDs(rows, id)[newParentID]
	return below
}

// treeRow is one Division of the tree. ParentID "" is a root.
type treeRow struct{ ID, Name, Slug, ParentID string }

type treeNode struct {
	treeRow
	Children []*treeNode
}

// buildTree builds a forest. A row whose parent is not in rows becomes a root. The input order is kept.
func buildTree(rows []treeRow) []*treeNode {
	nodes := make([]*treeNode, len(rows))
	byID := make(map[string]*treeNode, len(rows))
	for i, row := range rows {
		nodes[i] = &treeNode{treeRow: row}
		byID[row.ID] = nodes[i]
	}
	var roots []*treeNode
	for _, node := range nodes {
		if parent, found := byID[node.ParentID]; node.ParentID != "" && found && parent != node {
			parent.Children = append(parent.Children, node)
		} else {
			roots = append(roots, node)
		}
	}
	return roots
}

// isoTime is the time text of a `timestamp(3)` column in UTC (jsontime).
func isoTime(ts pgtype.Timestamp) string { return jsontime.Format(ts.Time) }

func isoTimePtr(ts pgtype.Timestamp) *string {
	if !ts.Valid {
		return nil
	}
	s := isoTime(ts)
	return &s
}

func textOrEmpty(t pgtype.Text) string { return t.String }

func intPtr(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

// nargNonEmpty is a text filter: nil and "" mean no filter (a falsy value skips the filter in the TypeScript API).
func nargNonEmpty(s *string) pgtype.Text {
	if s == nil || *s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}
