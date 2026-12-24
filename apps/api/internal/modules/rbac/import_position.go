package rbac

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// failRow counts a row that the job could not write and keeps its issue, the first 200 (settings BR51). It holds the
// source line and the column, never a cell value.
func failRow(res *importResult, row int, column, code string) {
	res.Failed++
	res.IssuesTotal++
	if len(res.Issues) < csvimport.DefaultKeepIssues {
		col := column
		res.Issues = append(res.Issues, contract.ImportRowIssue{
			Code: code, Column: &col, RowNumber: row, Severity: contract.ImportIssueSeverity(csvimport.SeverityError),
		})
	}
}

// parseCrossDivision reads the `is_cross_division` cell (BR11): `ya` or `true`, `tidak` or `false`, without regard to
// case; an empty cell means `tidak`. ok is false for any other text.
func parseCrossDivision(cell string) (value string, ok bool) {
	switch strings.ToLower(cell) {
	case "", "tidak", "false":
		return "false", true
	case "ya", "true":
		return "true", true
	}
	return "", false
}

// reviewPositions checks every row of the file against the stored positions (BR10, BR11). A name that exists, without
// regard to case, is a KEY_EXISTS warning and `skipped`; the rank of an existing position never changes.
func reviewPositions(t *csvimport.Table, all []store.ImportAllPositionsRow) importReview {
	rv := importReview{issues: csvimport.NewIssues(0)}
	existing := make(map[string]bool, len(all))
	for _, p := range all {
		existing[strings.ToLower(p.Name)] = true
	}
	nameCol, flagCol := t.Col("name"), t.Col("is_cross_division")
	seen := map[string]int{}

	for _, src := range t.Rows {
		before := rv.issues.ErrorRows()
		csvimport.CheckRow(t, src, rv.issues)
		name, flag := cellAt(src, nameCol), cellAt(src, flagCol)
		fail := func(column, code string, params map[string]string) {
			rv.issues.Add(csvimport.Issue{Row: src.Number, Column: column, Code: code, Severity: csvimport.SeverityError, Params: params})
		}
		formula := rv.issues.ErrorRows() != before
		nameIssue := nameCode(name)
		if nameIssue != "" && !formula {
			fail("name", nameIssue, nil)
		}
		value, ok := parseCrossDivision(flag)
		if !ok {
			fail("is_cross_division", importCodeInvalidFlag, nil)
		}
		key := strings.ToLower(name)
		// The first row of a good name is its first occurrence, also when another cell of that row is wrong (BR50).
		if nameIssue == "" && !formula {
			if first, dup := seen[key]; dup {
				fail("name", importCodeDuplicateKey, map[string]string{"first_row": strconv.Itoa(first)})
			} else {
				seen[key] = src.Number
			}
		}
		if rv.issues.ErrorRows() != before {
			continue
		}
		if existing[key] {
			rv.issues.Add(csvimport.Issue{Row: src.Number, Column: "name", Code: importCodeKeyExists, Severity: csvimport.SeverityWarning})
			rv.skipped++
		} else {
			rv.create++
		}
		rv.valid = append(rv.valid, importRow{Row: src.Number, Cells: map[string]string{"name": name, "is_cross_division": value}})
	}
	return rv
}

// writePositionChunk writes the rows of one chunk under the position order lock, the lock of the manual create
// (BR10, BR11). A name that exists is `skipped`. A new position gets the next rank after the highest non-system rank,
// in file order, and the import changes no rank of an existing position. The slug is made as the manual create makes
// it (BR49). It touches no role (BR12).
func writePositionChunk(ctx context.Context, q *store.Queries, rows []importRow, res *importResult) error {
	if err := takeLock(ctx, q, lockPositionOrder); err != nil {
		return err
	}
	all, err := q.ImportAllPositions(ctx)
	if err != nil {
		return fmt.Errorf("read positions: %w", err)
	}
	names := make(map[string]bool, len(all))
	slugs := make([]string, 0, len(all))
	for _, p := range all {
		names[strings.ToLower(p.Name)] = true
		slugs = append(slugs, p.Slug)
	}
	maxRank, err := q.MaxNonSystemPositionRank(ctx)
	if err != nil {
		return fmt.Errorf("read position rank: %w", err)
	}

	for _, r := range rows {
		name := r.Cells["name"]
		key := strings.ToLower(name)
		if names[key] {
			res.Skipped++
			continue
		}
		base := normalizeSlug(name)
		prefix := slugLookupPrefix(base, positionSlugMax)
		taken := slices.DeleteFunc(slices.Clone(slugs), func(s string) bool { return !strings.HasPrefix(s, prefix) })
		slug := nextAvailableSlug(base, taken, positionSlugMax)
		maxRank++
		if _, err := q.InsertPosition(ctx, store.InsertPositionParams{
			Name: name, Slug: slug, Rank: pgtype.Int4{Int32: maxRank, Valid: true}, IsCrossDivision: r.Cells["is_cross_division"] == "true",
		}); err != nil {
			return fmt.Errorf("insert position: %w", err)
		}
		names[key] = true
		slugs = append(slugs, slug)
		res.Created++
	}
	return nil
}
