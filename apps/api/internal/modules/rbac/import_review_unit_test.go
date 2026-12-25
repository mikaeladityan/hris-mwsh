package rbac

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
)

// Unit tests of the review step of the structure imports. They need no database.

// divisionTable builds a table of the divisions file from (name, parent_path) pairs. Row numbers start at 2.
func divisionTable(pairs ...[2]string) *csvimport.Table {
	t := &csvimport.Table{Headers: []string{"name", "parent_path"}}
	for i, p := range pairs {
		t.Rows = append(t.Rows, csvimport.Row{Number: i + 2, Cells: []string{p[0], p[1]}})
	}
	return t
}

func reviewIssue(t *testing.T, rv importReview, row int, code string) csvimport.Issue {
	t.Helper()
	for _, it := range rv.issues.Items() {
		if it.Row == row && it.Code == code {
			return it
		}
	}
	t.Fatalf("no issue %s on row %d in %+v", code, row, rv.issues.Items())
	return csvimport.Issue{}
}

// Review findings s5-F5, s8-F4: the slug index returns only the run of slugs with the prefix, and an added slug is
// found by the next lookup, so a chunk needs no copy of every stored slug for each new row.
func TestSlugIndexReturnsTheRunOfAPrefixAndKeepsNewSlugs(t *testing.T) {
	ix := newSlugIndex([]string{"staf-2", "manajer", "staf", "supervisor", "stafa"})

	if got := ix.taken("staf"); len(got) != 3 || got[0] != "staf" || got[1] != "staf-2" || got[2] != "stafa" {
		t.Fatalf("taken(staf) = %v, want staf, staf-2, stafa", got)
	}
	ix.add("staf-3")
	if got := nextAvailableSlug("staf", ix.taken("staf"), 40); got != "staf-4" {
		t.Fatalf("next slug = %q, want staf-4", got)
	}
	if got := ix.taken("zzz"); len(got) != 0 {
		t.Fatalf("taken(zzz) = %v, want none", got)
	}
}

// RBAC AC16, BR9, BR12 (review finding s5-F1): the file `A,A` then `A,` on an empty tree defines a child of the root `A`
// that row 3 creates. The verdict must not depend on the order of the rows.
func TestReviewDivisionsCycleVerdictDoesNotDependOnRowOrder(t *testing.T) {
	orders := map[string]*csvimport.Table{
		"child first": divisionTable([2]string{"A", "A"}, [2]string{"A", ""}),
		"root first":  divisionTable([2]string{"A", ""}, [2]string{"A", "A"}),
	}
	for name, table := range orders {
		t.Run(name, func(t *testing.T) {
			rv := reviewDivisions(table, nil)

			if rv.issues.ErrorRows() != 0 || len(rv.valid) != 2 {
				t.Fatalf("error rows = %d, valid = %d; want 0 and 2; issues %+v", rv.issues.ErrorRows(), len(rv.valid), rv.issues.Items())
			}
		})
	}
}

// RBAC BR9, BR10, BR12 (review finding mdi-r1-r1-s0-F1): on an empty tree the rows `A` under `B`, `B` under `B > A`
// and `B` at the root are the valid chain B > A > B. A parent is matched by its full path, so the name `B` of row 3
// does not make row 3 wait for row 2, in any order of the rows.
func TestReviewDivisionsMatchesAParentByItsFullPath(t *testing.T) {
	a, mid, root := [2]string{"A", "B"}, [2]string{"B", "B > A"}, [2]string{"B", ""}
	orders := map[string][][2]string{
		"deepest first": {a, mid, root},
		"root first":    {root, mid, a},
		"middle first":  {mid, a, root},
		"mixed":         {a, root, mid},
	}
	for name, pairs := range orders {
		t.Run(name, func(t *testing.T) {
			rv := reviewDivisions(divisionTable(pairs...), nil)

			if rv.issues.ErrorRows() != 0 || len(rv.valid) != 3 {
				t.Fatalf("error rows = %d, valid = %d; want 0 and 3; issues %+v", rv.issues.ErrorRows(), len(rv.valid), rv.issues.Items())
			}
		})
	}
}

// A division that names itself as its only parent is still a cycle (AC16).
func TestReviewDivisionsStillRefusesASelfParent(t *testing.T) {
	rv := reviewDivisions(divisionTable([2]string{"A", "A"}), nil)

	if len(rv.valid) != 0 {
		t.Fatalf("valid = %d, want 0", len(rv.valid))
	}
	reviewIssue(t, rv, 2, importCodeCycle)
}

// Settings BR50 (review finding s5-F2): a root that exists is `skipped`, and a second row of the same key in the file
// is a DUPLICATE_KEY error that names the first row, as for a new key.
func TestReviewDivisionsCountsASkippedRowForTheDuplicateCheck(t *testing.T) {
	all := []store.ImportAllDivisionsRow{{ID: "d1", Name: "Keuangan", Slug: "keuangan"}}

	rv := reviewDivisions(divisionTable([2]string{"Keuangan", ""}, [2]string{"keuangan", ""}), all)

	reviewIssue(t, rv, 2, importCodeKeyExists)
	dup := reviewIssue(t, rv, 3, importCodeDuplicateKey)
	if dup.Params["first_row"] != "2" {
		t.Fatalf("first_row = %q, want 2", dup.Params["first_row"])
	}
	if len(rv.valid) != 1 || rv.skipped != 1 {
		t.Fatalf("valid = %d, skipped = %d; want 1 and 1", len(rv.valid), rv.skipped)
	}
}

// Settings BR50 (review finding mdi-r1-r1-s1-F1): a formula in the flag cell makes row 2 an error, but the name cell is
// good, so row 2 is the first occurrence of `Staf` and the later `staf` is the duplicate.
func TestReviewPositionsRecordsTheFirstRowOfANameWithAFormulaInTheFlag(t *testing.T) {
	table := &csvimport.Table{
		Headers: []string{"name", "is_cross_division"},
		Rows: []csvimport.Row{
			{Number: 2, Cells: []string{"Staf", "=1"}},
			{Number: 3, Cells: []string{"staf", "ya"}},
		},
	}

	rv := reviewPositions(table, nil, nametidy.Rules{})

	reviewIssue(t, rv, 2, csvimport.CodeFormulaCharacter)
	dup := reviewIssue(t, rv, 3, importCodeDuplicateKey)
	if dup.Params["first_row"] != "2" {
		t.Fatalf("first_row = %q, want 2", dup.Params["first_row"])
	}
	if len(rv.valid) != 0 {
		t.Fatalf("valid = %d, want 0", len(rv.valid))
	}
}

// Settings BR50 (review finding s8-F1): the first row of a name counts as its first occurrence even when another
// cell of that row is wrong, so the later row of the same name is the duplicate.
func TestReviewPositionsRecordsTheFirstRowOfANameWithABadFlag(t *testing.T) {
	table := &csvimport.Table{
		Headers: []string{"name", "is_cross_division"},
		Rows: []csvimport.Row{
			{Number: 2, Cells: []string{"Staf", "mungkin"}},
			{Number: 3, Cells: []string{"staf", "ya"}},
		},
	}

	rv := reviewPositions(table, nil, nametidy.Rules{})

	reviewIssue(t, rv, 2, importCodeInvalidFlag)
	dup := reviewIssue(t, rv, 3, importCodeDuplicateKey)
	if dup.Params["first_row"] != "2" {
		t.Fatalf("first_row = %q, want 2", dup.Params["first_row"])
	}
	if len(rv.valid) != 0 {
		t.Fatalf("valid = %d, want 0", len(rv.valid))
	}
}
