package rbac

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbacadmin"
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
//
// The checks of KEY_EXISTS and of a duplicate row compare the match key of the tidy result (employee BR72, BR74, AC164).
// The cache keeps the typed name; the job tidies it again with the rules that it reads at its start (BR77).
func reviewPositions(t *csvimport.Table, all []store.ImportAllPositionsRow, rules nametidy.Rules) importReview {
	rv := importReview{issues: csvimport.NewIssues(0)}
	existing := make(map[string]bool, len(all))
	for _, p := range all {
		existing[rbacadmin.PositionNameKey(p.Name)] = true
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
		// Only a formula in the name cell stops the name from counting. A formula in another cell does not (BR50).
		formula := csvimport.CheckFormula(name)
		nameIssue := nameCode(name)
		if nameIssue != "" && !formula {
			fail("name", nameIssue, nil)
		}
		value, ok := parseCrossDivision(flag)
		if !ok {
			fail("is_cross_division", importCodeInvalidFlag, nil)
		}
		key := nametidy.Key(nametidy.Tidy(name, rules))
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
//
// Each row is tidied with the rules that the job read at its start, then its match key is checked against the match key
// of every stored name inside the lock (employee BR74, AC182). A key that exists is `skipped` and the next row goes on.
func writePositionChunk(ctx context.Context, q *store.Queries, rows []importRow, rules nametidy.Rules, res *importResult) error {
	if err := takeLock(ctx, q, lockPositionOrder); err != nil {
		return err
	}
	all, err := q.ImportAllPositions(ctx)
	if err != nil {
		return fmt.Errorf("read positions: %w", err)
	}
	names := make(map[string]bool, len(all))
	stored := make([]string, 0, len(all))
	for _, p := range all {
		names[rbacadmin.PositionNameKey(p.Name)] = true
		stored = append(stored, p.Slug)
	}
	slugs := newSlugIndex(stored)
	maxRank, err := q.MaxNonSystemPositionRank(ctx)
	if err != nil {
		return fmt.Errorf("read position rank: %w", err)
	}

	// The new positions are collected in file order and written with one statement (D09, L145). The ranks follow the
	// file order, and a name that repeats in the chunk is not made twice.
	var ins store.ImportInsertPositionsParams
	for _, r := range rows {
		name := nametidy.Tidy(r.Cells["name"], rules)
		key := nametidy.Key(name)
		if names[key] {
			res.Skipped++
			continue
		}
		base := normalizeSlug(name)
		slug := nextAvailableSlug(base, slugs.taken(slugLookupPrefix(base, positionSlugMax)), positionSlugMax)
		maxRank++
		ins.Names, ins.Slugs = append(ins.Names, name), append(ins.Slugs, slug)
		ins.Ranks, ins.Flags = append(ins.Ranks, maxRank), append(ins.Flags, r.Cells["is_cross_division"] == "true")
		names[key] = true
		slugs.add(slug)
	}
	if len(ins.Names) == 0 {
		return nil
	}
	got, err := q.ImportInsertPositions(ctx, ins)
	if err != nil {
		return fmt.Errorf("insert positions: %w", err)
	}
	res.Created += len(got)
	return nil
}
