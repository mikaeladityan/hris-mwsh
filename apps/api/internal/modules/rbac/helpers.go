package rbac

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// Port of apps/api/src/lib/rbac/ (slug.ts, division-tree.ts, role-name.ts, locks.ts) and the
// identity rules of lib/activity-logger.ts.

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
	developerRoleSlug  = "developer"
	divisionSlugMax    = 100
	positionSlugMax    = 100
	roleSlugMax        = 200
	// slugSuffixRoom is the room that a slug lookup keeps for a "-N" suffix.
	slugSuffixRoom = 8
	roleSeparator  = " · "
	// descriptionMax is the size of logging_activities.description.
	descriptionMax = 255
)

var (
	slugStrip  = regexp.MustCompile(`[^a-z0-9\s\v\p{Zs}\x{FEFF}\x{2028}\x{2029}-]`)
	slugSpaces = regexp.MustCompile(`[\s\v\p{Zs}\x{FEFF}\x{2028}\x{2029}]+`)
	slugDashes = regexp.MustCompile(`-+`)
)

// normalizeSlug is the slug of a name: lower case, ASCII letters and digits, one dash between words.
func normalizeSlug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugStrip.ReplaceAllString(s, "")
	s = slugSpaces.ReplaceAllString(s, "-")
	return slugDashes.ReplaceAllString(s, "-")
}

// A name such as "Staff +" normalizes to "staff-"; both slug helpers must use "staff".
func trimTrailingDashes(s string) string { return strings.TrimRight(s, "-") }

// nextAvailableSlug returns base, or base-2, base-3, … the first value not in taken. It cuts base so
// that the result fits maxLength (spec §3 rules 4 and 5).
func nextAvailableSlug(base string, taken []string, maxLength int) string {
	used := make(map[string]struct{}, len(taken))
	for _, slug := range taken {
		used[slug] = struct{}{}
	}
	clean := trimTrailingDashes(base)
	for n := 1; ; n++ {
		suffix := ""
		if n > 1 {
			suffix = "-" + strconv.Itoa(n)
		}
		cut := clean
		if room := maxLength - len(suffix); len(cut) > room {
			cut = cut[:room]
		}
		candidate := trimTrailingDashes(cut) + suffix
		if _, found := used[candidate]; !found {
			return candidate
		}
	}
}

// slugLookupPrefix is the prefix of the query that loads the taken slugs for nextAvailableSlug.
func slugLookupPrefix(base string, maxLength int) string {
	clean := trimTrailingDashes(base)
	if keep := max(1, maxLength-slugSuffixRoom); len(clean) > keep {
		return clean[:keep]
	}
	return clean
}

// roleDisplayName: a Role has no stored name. Its name is "<Division name> · <Position name>" (spec §3 rule 3).
func roleDisplayName(divisionName, positionName string) string {
	return divisionName + roleSeparator + positionName
}

// isProtectedRole: Developer and system Roles stay under system-account control (#108).
func isProtectedRole(slug string, positionIsSystem bool) bool {
	return slug == developerRoleSlug || positionIsSystem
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

// auditEntry is the identity and the description of an activity log entry (BR12). In an act-as
// session the real actor is the identity and the target is named in the description. The prefix
// comes first, so a long description loses its end, not the prefix. The size is in characters.
func auditEntry(user auth.User, description string) (email, text string) {
	email = user.Email
	text = description
	if user.Act != nil {
		email = user.Act.Email
		text = "[act-as " + user.Email + "] " + description
	}
	if runes := []rune(text); len(runes) > descriptionMax {
		text = string(runes[:descriptionMax-3]) + "..."
	}
	return email, text
}

// isoMillis is the time form of the TypeScript API (`Date.toISOString()`). The columns are `timestamp(3)` in UTC.
const isoMillis = "2006-01-02T15:04:05.000Z"

func isoTime(ts pgtype.Timestamp) string { return ts.Time.UTC().Format(isoMillis) }

func isoTimePtr(ts pgtype.Timestamp) *string {
	if !ts.Valid {
		return nil
	}
	s := isoTime(ts)
	return &s
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func textOrEmpty(t pgtype.Text) string { return t.String }

func intPtr(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

func narg(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// nargNonEmpty is a text filter: nil and "" mean no filter (a falsy value skips the filter in the TypeScript API).
func nargNonEmpty(s *string) pgtype.Text {
	if s == nil || *s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}
