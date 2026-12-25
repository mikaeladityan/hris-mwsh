package placement_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// buildChain adds n employees of company A. Employee 0 is the top; employee i has employee i-1 as its manager.
func buildChain(t *testing.T, e *env, n int) []string {
	t.Helper()
	ids := make([]string, n)
	for i := range ids {
		ids[i] = e.employee(e.companyA)
		in := e.input(ids[i], "2026-01-01")
		if i > 0 {
			in.ManagerID = ptr(ids[i-1])
		}
		e.mustAdd(in)
	}
	return ids
}

// P-AC26 (BR20): the subordinate tree goes to the leaf. No depth cap exists: 101 levels are read in full.
func TestSubordinateTree_AC26(t *testing.T) {
	ctx := context.Background()
	for _, levels := range []int{15, 101} {
		t.Run(fmt.Sprintf("%d levels", levels), func(t *testing.T) {
			e := newEnv(t)
			ids := buildChain(t, e, levels+1) // the top plus `levels` levels below it

			got, err := placement.SubordinateTree(ctx, e.pool, ids[0], date("2026-06-01"))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != levels {
				t.Fatalf("tree size = %d, want %d", len(got), levels)
			}
			for i, s := range got {
				if s.EmployeeID != ids[i+1] || s.Depth != i+1 {
					t.Fatalf("row %d = %+v, want employee %s at depth %d", i, s, ids[i+1], i+1)
				}
			}
		})
	}

	t.Run("a cycle ends", func(t *testing.T) {
		e := newEnv(t)
		ids := buildChain(t, e, 3) // 0 <- 1 <- 2
		// Add refuses a cycle (BR6). Old data can hold one: close the loop with a direct write, so 0 reports to 2.
		mustExec(t, e.pool, `UPDATE employee_assignments SET manager_id = $1 WHERE employee_id = $2`, ids[2], ids[0])

		for _, root := range ids {
			got, err := placement.SubordinateTree(ctx, e.pool, root, date("2026-06-01"))
			if err != nil {
				t.Fatalf("root %s: %v", root, err)
			}
			if len(got) != 2 {
				t.Fatalf("root %s: tree size = %d, want 2 (the other two employees, each once): %+v", root, len(got), got)
			}
			for _, s := range got {
				if s.EmployeeID == root {
					t.Fatalf("root %s appears in its own tree: %+v", root, got)
				}
			}
		}
	})

	// s4-F1 (permohonan flow.md:104): the statement reports the closing edge of a cycle, and the reader logs one
	// error. A plain chain logs nothing.
	t.Run("a cycle logs one error and a chain logs none", func(t *testing.T) {
		var buf bytes.Buffer
		prev := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
		t.Cleanup(func() { slog.SetDefault(prev) })

		e := newEnv(t)
		ids := buildChain(t, e, 3)
		if _, err := placement.SubordinateTree(ctx, e.pool, ids[0], date("2026-06-01")); err != nil {
			t.Fatal(err)
		}
		if buf.Len() != 0 {
			t.Fatalf("a chain must not log, got %q", buf.String())
		}

		mustExec(t, e.pool, `UPDATE employee_assignments SET manager_id = $1 WHERE employee_id = $2`, ids[2], ids[0])
		got, err := placement.SubordinateTree(ctx, e.pool, ids[0], date("2026-06-01"))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 {
			t.Fatalf("tree size = %d, want 2", len(got))
		}
		if n := strings.Count(buf.String(), "level=ERROR"); n != 1 {
			t.Fatalf("logged %d errors, want 1: %q", n, buf.String())
		}
	})

	// s4-F2: the result is the same when the date picks a lower priority row for an employee outside the tree.
	t.Run("a higher priority row of another employee does not enter the tree", func(t *testing.T) {
		e := newEnvAt(t, date("2026-05-15").Add(12*time.Hour), defaultPolicy())
		boss, other, emp := e.employee(e.companyA), e.employee(e.companyA), e.employee(e.companyA)
		base := e.input(emp, "2026-01-01")
		base.ManagerID = ptr(boss)
		e.mustAdd(base)
		temp := e.input(emp, "2026-05-01")
		temp.AssignmentTypeID = e.typeTemporary
		temp.ManagerID = ptr(other)
		temp.EndsOn = ptr(date("2026-06-01"))
		e.mustAdd(temp)

		got, err := placement.SubordinateTree(ctx, e.pool, boss, date("2026-05-10"))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Fatalf("the outranked row must not give a report: %+v", got)
		}
	})

	// s4-F2, r2 s0-F1: the old statement chose the effective row of every employee first, so it returned every live
	// row of the date from the base table. The new one reads the candidates of the walked manager only. The result is
	// equal, so the test reads the plan: the rows that the scans of employee_assignments return stay small although
	// 30 other employees hold a live assignment.
	t.Run("the walk reads only the candidates of the manager", func(t *testing.T) {
		e := newEnv(t)
		buildChain(t, e, 30) // 30 live assignments outside the tree of boss
		boss, report := e.employee(e.companyA), e.employee(e.companyA)
		in := e.input(report, "2026-01-01")
		in.ManagerID = ptr(boss)
		e.mustAdd(in)

		got, err := placement.SubordinateTree(ctx, e.pool, boss, date("2026-06-01"))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].EmployeeID != report || got[0].Depth != 1 {
			t.Fatalf("tree = %+v, want only %s at depth 1", got, report)
		}

		if rows := scannedAssignmentRows(t, e, boss, "2026-06-01"); rows > 5 {
			t.Fatalf("the scans of employee_assignments returned %.0f rows, want at most 5 (the old statement returned 31 or more)", rows)
		}
	})

	t.Run("an employee with no report has an empty tree", func(t *testing.T) {
		e := newEnv(t)
		ids := buildChain(t, e, 2)
		got, err := placement.SubordinateTree(ctx, e.pool, ids[1], date("2026-06-01"))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Fatalf("tree = %+v, want empty", got)
		}
	})

	t.Run("the date selects the effective manager", func(t *testing.T) {
		e := newEnvAt(t, date("2026-05-15").Add(12*time.Hour), defaultPolicy())
		boss, other, emp := e.employee(e.companyA), e.employee(e.companyA), e.employee(e.companyA)
		first := e.input(emp, "2026-01-01")
		first.ManagerID = ptr(boss)
		e.mustAdd(first)
		temp := e.input(emp, "2026-05-01")
		temp.AssignmentTypeID = e.typeTemporary
		temp.ManagerID = ptr(other)
		temp.EndsOn = ptr(date("2026-06-01"))
		e.mustAdd(temp)

		for _, c := range []struct {
			asOf, manager string
			want          int
		}{
			{"2026-04-30", boss, 1},
			{"2026-04-30", other, 0},
			{"2026-05-10", boss, 0}, // the temporary row has the higher priority
			{"2026-05-10", other, 1},
			{"2026-06-01", boss, 1}, // the end date is exclusive
		} {
			got, err := placement.SubordinateTree(ctx, e.pool, c.manager, date(c.asOf))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != c.want {
				t.Fatalf("as of %s, manager %s: tree size = %d, want %d", c.asOf, c.manager, len(got), c.want)
			}
		}
	})
}

// P-BR20: the manager of the effective assignment on the date, by the rule of EffectivePlacement.
func TestManagerOfEffectiveDate(t *testing.T) {
	ctx := context.Background()
	e := newEnvAt(t, date("2026-05-15").Add(12*time.Hour), defaultPolicy())
	boss, other, emp := e.employee(e.companyA), e.employee(e.companyA), e.employee(e.companyA)

	first := e.input(emp, "2026-01-01")
	first.ManagerID = ptr(boss)
	e.mustAdd(first)
	temp := e.input(emp, "2026-05-01")
	temp.AssignmentTypeID = e.typeTemporary
	temp.ManagerID = ptr(other)
	temp.EndsOn = ptr(date("2026-06-01"))
	e.mustAdd(temp)

	for _, c := range []struct {
		asOf  string
		want  string
		found bool
	}{
		{"2025-12-31", "", false},  // before the first row
		{"2026-04-30", boss, true}, // before the temporary row
		{"2026-05-10", other, true},
		{"2026-06-01", boss, true}, // the end date is exclusive
	} {
		got, found, err := placement.ManagerOf(ctx, e.pool, emp, date(c.asOf))
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want || found != c.found {
			t.Fatalf("as of %s: ManagerOf = (%q, %v), want (%q, %v)", c.asOf, got, found, c.want, c.found)
		}
	}

	// A cancelled row never applies: the primary row answers again.
	mustExec(t, e.pool, `UPDATE employee_assignments SET cancelled_at = now(), cancel_reason = 'wrong', cancelled_by_account_id = 'acc'
		WHERE employee_id = $1 AND priority = 2`, emp)
	got, found, err := placement.ManagerOf(ctx, e.pool, emp, date("2026-05-10"))
	if err != nil {
		t.Fatal(err)
	}
	if got != boss || !found {
		t.Fatalf("after the cancel: ManagerOf = (%q, %v), want (%q, true)", got, found, boss)
	}
}

// The effective row decides, even when it has no manager: a lower row with a manager does not fill the gap.
func TestManagerOfEffectiveRowWithoutManager(t *testing.T) {
	ctx := context.Background()
	e := newEnvAt(t, date("2026-05-15").Add(12*time.Hour), defaultPolicy())
	boss, emp := e.employee(e.companyA), e.employee(e.companyA)

	first := e.input(emp, "2026-01-01")
	first.ManagerID = ptr(boss)
	e.mustAdd(first)
	temp := e.input(emp, "2026-05-01") // higher priority, no manager
	temp.AssignmentTypeID = e.typeTemporary
	e.mustAdd(temp)

	got, found, err := placement.ManagerOf(ctx, e.pool, emp, date("2026-05-10"))
	if err != nil {
		t.Fatal(err)
	}
	if found || got != "" {
		t.Fatalf("ManagerOf = (%q, %v), want (\"\", false)", got, found)
	}
	got, found, err = placement.ManagerOf(ctx, e.pool, "no-such-employee", date("2026-05-10"))
	if err != nil {
		t.Fatal(err)
	}
	if found || got != "" {
		t.Fatalf("unknown employee: ManagerOf = (%q, %v), want (\"\", false)", got, found)
	}
}

// P-BR20: IsDirectReport is ManagerOf(employee, date) = manager. A manager of a manager is not a direct manager.
func TestIsDirectReport(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	ids := buildChain(t, e, 3) // 0 <- 1 <- 2
	day := date("2026-06-01")

	for _, c := range []struct {
		name              string
		manager, employee string
		want              bool
	}{
		{"direct report", ids[0], ids[1], true},
		{"second direct report", ids[1], ids[2], true},
		{"a manager of a manager", ids[0], ids[2], false},
		{"the wrong direction", ids[1], ids[0], false},
		{"an employee with no manager", ids[1], ids[0], false},
		{"itself", ids[1], ids[1], false},
	} {
		got, err := placement.IsDirectReport(ctx, e.pool, c.manager, c.employee, day)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != c.want {
			t.Fatalf("%s: IsDirectReport = %v, want %v", c.name, got, c.want)
		}
	}

	// Before the first row, no one reports to anyone.
	got, err := placement.IsDirectReport(ctx, e.pool, ids[0], ids[1], date("2025-12-31"))
	if err != nil {
		t.Fatal(err)
	}
	if got {
		t.Fatal("IsDirectReport before the first row = true, want false")
	}
}

// subordinateTreeSQL returns the SubordinateTree statement of queries.sql with $1 (date) and $2 (manager) in place of
// the sqlc arguments, so the test can run it under EXPLAIN.
func subordinateTreeSQL(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("queries.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(raw), "-- name: SubordinateTree :many")
	if !ok {
		t.Fatal("SubordinateTree is not in queries.sql")
	}
	body, _, _ := strings.Cut(rest, "-- name:")
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "--") {
			lines = append(lines, line)
		}
	}
	return strings.NewReplacer("sqlc.arg(business_date)", "$1", "sqlc.arg(manager_id)", "$2").Replace(strings.Join(lines, "\n"))
}

// scannedAssignmentRows runs SubordinateTree under EXPLAIN (ANALYZE, FORMAT JSON) and adds the rows that every scan of
// employee_assignments returned (Actual Rows times Actual Loops).
func scannedAssignmentRows(t *testing.T, e *env, managerID, day string) float64 {
	t.Helper()
	var raw []byte
	if err := e.pool.QueryRow(context.Background(), "EXPLAIN (ANALYZE, FORMAT JSON) "+subordinateTreeSQL(t), date(day), managerID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var plans []struct {
		Plan map[string]any `json:"Plan"`
	}
	if err := json.Unmarshal(raw, &plans); err != nil || len(plans) != 1 {
		t.Fatalf("plan json: %v (%d plans)", err, len(plans))
	}
	var walk func(node map[string]any) float64
	walk = func(node map[string]any) float64 {
		var sum float64
		if node["Relation Name"] == "employee_assignments" {
			rows, _ := node["Actual Rows"].(float64)
			loops, _ := node["Actual Loops"].(float64)
			sum += rows * loops
		}
		children, _ := node["Plans"].([]any)
		for _, c := range children {
			if m, ok := c.(map[string]any); ok {
				sum += walk(m)
			}
		}
		return sum
	}
	return walk(plans[0].Plan)
}
