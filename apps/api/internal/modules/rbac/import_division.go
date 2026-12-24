package rbac

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// divKey is the sibling key of a division: the parent and the lower-case name. The parent is "" for the root group, the
// id of a stored division, or "row:N" for a division that row N of the file creates (BR8, BR10).
type divKey struct{ parent, name string }

// divRow is one row of the division review.
type divRow struct {
	number       int
	name, path   string
	key, full    string // full: the lower-case parent path and name joined by ">"
	formula      bool
	state        int // 0 not resolved, 1 resolving, 2 done
	ok, skipped  bool
	cycle        bool
	ref, parent  string
	code, column string
	params       map[string]string
}

// nameCode applies cleanName (RbacEntityNameSchema): 1 to 100 characters with a letter or a digit. It returns the row
// issue code, or "" when the name is good.
func nameCode(name string) string {
	switch {
	case name == "":
		return importCodeRequired
	case utf8.RuneCountInString(name) > nameMax:
		return importCodeTooLong
	case !letterOrDigit.MatchString(name):
		return importCodeNoLetter
	}
	return ""
}

func parentOf(d store.ImportAllDivisionsRow) string {
	if d.ParentID.Valid {
		return d.ParentID.String
	}
	return ""
}

// reviewDivisions checks every row of the file against the whole division tree (BR9, BR10, BR12). A parent path is
// resolved from the visible divisions and from the divisions that other rows of the file create, in any order of the
// rows; a cycle inside the file is an error on every row of the cycle.
func reviewDivisions(t *csvimport.Table, all []store.ImportAllDivisionsRow) importReview {
	rv := importReview{issues: csvimport.NewIssues(0)}
	existing := make(map[divKey]store.ImportAllDivisionsRow, len(all))
	for _, d := range all {
		existing[divKey{parentOf(d), strings.ToLower(d.Name)}] = d
	}

	nameCol, pathCol := t.Col("name"), t.Col("parent_path")
	rows := make([]divRow, len(t.Rows))
	byName := map[string][]int{}
	for i, src := range t.Rows {
		before := rv.issues.ErrorRows()
		csvimport.CheckRow(t, src, rv.issues)
		r := &rows[i]
		r.number = src.Number
		r.name, r.path = cellAt(src, nameCol), cellAt(src, pathCol)
		r.formula = rv.issues.ErrorRows() != before
		if r.formula {
			r.state = 2
			continue
		}
		if code := nameCode(r.name); code != "" {
			r.state, r.code, r.column = 2, code, "name"
			continue
		}
		r.key = strings.ToLower(r.name)
		r.full = fullPath(r.path, r.key)
		byName[r.key] = append(byName[r.key], i)
	}

	var stack []int
	var resolve func(i int)
	// lookup finds the child `seg` of the node `cur` in the stored tree, then among the rows. `want` is the text path
	// of that child. A row whose full path equals `want` comes first: its path is shorter than the row that asks, so it
	// never closes a cycle. Other rows of the same name are the fallback. ok is false when the child does not exist, is
	// hidden, or when resolving it meets a cycle. A row that is still resolving is a cycle only when no other row can
	// be the parent, so the verdict does not depend on the order of the rows (AC16).
	lookup := func(cur, seg, want string) (string, bool) {
		if d, found := existing[divKey{cur, seg}]; found {
			return d.ID, !d.Hidden
		}
		for _, j := range byName[seg] {
			if rows[j].full != want {
				continue
			}
			resolve(j)
			if rows[j].ok && !rows[j].skipped && rows[j].parent == cur {
				return rows[j].ref, true
			}
		}
		resolving := -1
		for _, j := range byName[seg] {
			if rows[j].full == want {
				continue
			}
			if rows[j].state == 1 {
				resolving = j
				continue
			}
			resolve(j)
			if rows[j].ok && !rows[j].skipped && rows[j].parent == cur {
				return rows[j].ref, true
			}
		}
		if resolving >= 0 {
			at := slices.Index(stack, resolving)
			for _, k := range stack[at:] {
				rows[k].cycle, rows[k].ok = true, false
				rows[k].code, rows[k].column = importCodeCycle, "parent_path"
			}
		}
		return "", false
	}
	resolve = func(i int) {
		r := &rows[i]
		if r.state != 0 {
			return
		}
		r.state = 1
		stack = append(stack, i)
		defer func() {
			stack = stack[:len(stack)-1]
			r.state = 2
		}()

		parent := ""
		if r.path != "" {
			want := ""
			for _, seg := range strings.Split(r.path, ">") {
				seg = strings.TrimSpace(seg)
				if seg == "" {
					r.code, r.column = importCodeInvalidPath, "parent_path"
					return
				}
				seg = strings.ToLower(seg)
				if want != "" {
					want += ">"
				}
				want += seg
				ref, ok := lookup(parent, seg, want)
				if r.cycle {
					return
				}
				if !ok {
					r.code, r.column = importCodeParentMissing, "parent_path"
					return
				}
				parent = ref
			}
		}
		r.parent = parent
		if d, found := existing[divKey{parent, r.key}]; found {
			r.skipped, r.ok, r.ref = true, true, d.ID
			return
		}
		r.ok, r.ref = true, "row:"+strconv.Itoa(r.number)
	}
	for i := range rows {
		resolve(i)
	}

	// A name twice under one parent: the later row is the error and names the first (BR10, settings BR50). A row of a
	// name that exists counts too: both rows are `skipped`, and the second is still a duplicate.
	seen := map[divKey]int{}
	for i := range rows {
		r := &rows[i]
		if !r.ok {
			continue
		}
		k := divKey{r.parent, r.key}
		if first, dup := seen[k]; dup {
			r.ok, r.code, r.column = false, importCodeDuplicateKey, "name"
			r.params = map[string]string{"first_row": strconv.Itoa(first)}
			continue
		}
		seen[k] = r.number
	}

	for _, r := range rows {
		switch {
		case r.code != "":
			rv.issues.Add(csvimport.Issue{Row: r.number, Column: r.column, Code: r.code, Severity: csvimport.SeverityError, Params: r.params})
		case r.skipped:
			rv.issues.Add(csvimport.Issue{Row: r.number, Column: "name", Code: importCodeKeyExists, Severity: csvimport.SeverityWarning})
			rv.skipped++
		case r.ok:
			rv.create++
		}
		if r.ok {
			rv.valid = append(rv.valid, importRow{Row: r.number, Cells: map[string]string{"name": r.name, "parent_path": r.path}})
			rv.depth = append(rv.depth, len(r.segsOfPath()))
		}
	}
	// A parent comes before its children: the job writes in order of depth (BR12). The sort keeps the file order.
	sortByDepth(&rv)
	return rv
}

// fullPath joins the parent path and the name of a row in one lower-case text path: "a>b" for `b` under `a`.
func fullPath(path, key string) string {
	if path == "" {
		return key
	}
	segs := strings.Split(path, ">")
	for i, s := range segs {
		segs[i] = strings.ToLower(strings.TrimSpace(s))
	}
	return strings.Join(segs, ">") + ">" + key
}

func (r divRow) segsOfPath() []string {
	if r.path == "" {
		return nil
	}
	return strings.Split(r.path, ">")
}

func cellAt(row csvimport.Row, i int) string {
	if i < 0 || i >= len(row.Cells) {
		return ""
	}
	return row.Cells[i]
}

// sortByDepth orders the valid rows by the number of path segments, then by file order.
func sortByDepth(rv *importReview) {
	idx := make([]int, len(rv.valid))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int { return rv.depth[a] - rv.depth[b] })
	sorted := make([]importRow, len(rv.valid))
	for to, from := range idx {
		sorted[to] = rv.valid[from]
	}
	rv.valid, rv.depth = sorted, nil
}

// divisionIndex is the division tree that one chunk works on: read once under the tree lock, and kept current as the
// chunk inserts rows, so the chunk has no read query per row (D09).
type divisionIndex struct {
	byKey map[divKey]store.ImportAllDivisionsRow
	slugs *slugIndex
}

// resolvePath walks a parent path from the root. ok is false for a path that does not resolve or names a hidden
// division (BR9).
func (ix divisionIndex) resolvePath(path string) (parent string, ok bool) {
	if path == "" {
		return "", true
	}
	for _, seg := range strings.Split(path, ">") {
		d, found := ix.byKey[divKey{parent, strings.ToLower(strings.TrimSpace(seg))}]
		if !found || d.Hidden {
			return "", false
		}
		parent = d.ID
	}
	return parent, true
}

// writeDivisionChunk writes the rows of one chunk under the division tree lock, the lock of the manual create (BR10,
// BR12). A row whose name exists under its parent, a hidden sibling included, is `skipped` and stays as it is. A row
// whose parent vanished since the review is `failed`. The slug is made as the manual create makes it (BR49).
func writeDivisionChunk(ctx context.Context, q *store.Queries, rows []importRow, res *importResult) error {
	if err := takeLock(ctx, q, lockDivisionTree); err != nil {
		return err
	}
	all, err := q.ImportAllDivisions(ctx)
	if err != nil {
		return fmt.Errorf("read divisions: %w", err)
	}
	ix := divisionIndex{byKey: make(map[divKey]store.ImportAllDivisionsRow, len(all))}
	stored := make([]string, 0, len(all))
	for _, d := range all {
		ix.byKey[divKey{parentOf(d), strings.ToLower(d.Name)}] = d
		stored = append(stored, d.Slug)
	}
	ix.slugs = newSlugIndex(stored)

	for _, r := range rows {
		name := r.Cells["name"]
		parent, ok := ix.resolvePath(r.Cells["parent_path"])
		if !ok {
			failRow(res, r.Row, "parent_path", importCodeParentMissing)
			continue
		}
		key := divKey{parent, strings.ToLower(name)}
		if _, exists := ix.byKey[key]; exists {
			res.Skipped++
			continue
		}
		base := normalizeSlug(name)
		slug := nextAvailableSlug(base, ix.slugs.taken(slugLookupPrefix(base, divisionSlugMax)), divisionSlugMax)
		var parentID *string
		if parent != "" {
			parentID = &parent
		}
		row, err := q.InsertDivision(ctx, store.InsertDivisionParams{Name: name, Slug: slug, ParentID: textFromPtr(parentID)})
		if err != nil {
			return fmt.Errorf("insert division: %w", err)
		}
		ix.byKey[key] = store.ImportAllDivisionsRow{ID: row.ID, Name: row.Name, Slug: row.Slug, ParentID: row.ParentID}
		ix.slugs.add(row.Slug)
		res.Created++
	}
	return nil
}

func textFromPtr(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}
