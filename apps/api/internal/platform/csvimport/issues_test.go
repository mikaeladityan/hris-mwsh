package csvimport

import "testing"

// AC31
func TestIssuesKeepInvariant(t *testing.T) {
	for _, n := range []int{0, 1, 199, 200, 201, 450} {
		is := NewIssues(200)
		for i := 0; i < n; i++ {
			is.Add(Issue{Row: i + 2, Column: "A", Code: "X", Severity: SeverityError})
		}
		want := n
		if want > 200 {
			want = 200
		}
		if got := len(is.Items()); got != want {
			t.Fatalf("n=%d: len(Items) = %d, want %d", n, got, want)
		}
		if is.Total() != n {
			t.Fatalf("n=%d: Total = %d", n, is.Total())
		}
		if len(is.Items()) > is.Total() {
			t.Fatalf("n=%d: Items exceed Total", n)
		}
		if is.Truncated() != (n > 200) {
			t.Fatalf("n=%d: Truncated = %v", n, is.Truncated())
		}
	}
}

func TestIssuesDefaultKeep(t *testing.T) {
	is := NewIssues(0)
	for i := 0; i < 250; i++ {
		is.Add(Issue{Row: i + 2, Code: "X", Severity: SeverityError})
	}
	if len(is.Items()) != DefaultKeepIssues {
		t.Fatalf("len = %d", len(is.Items()))
	}
}

func TestIssuesSortedByRowThenArrival(t *testing.T) {
	is := NewIssues(3)
	// Out of order, as a batched database check can add them.
	is.Add(Issue{Row: 9, Column: "B", Code: "A", Severity: SeverityError})
	is.Add(Issue{Row: 4, Column: "A", Code: "B", Severity: SeverityError})
	is.Add(Issue{Row: 4, Column: "C", Code: "C", Severity: SeverityError})
	is.Add(Issue{Row: 2, Column: "A", Code: "D", Severity: SeverityWarning})
	is.Add(Issue{Row: 20, Column: "A", Code: "E", Severity: SeverityError})
	items := is.Items()
	if len(items) != 3 || items[0].Row != 2 || items[1].Code != "B" || items[2].Code != "C" {
		t.Fatalf("items = %+v", items)
	}
	if is.Total() != 5 {
		t.Fatalf("total = %d", is.Total())
	}
}

func TestIssuesRowCounters(t *testing.T) {
	is := NewIssues(1)
	is.Add(Issue{Row: 2, Column: "A", Code: "X", Severity: SeverityError})
	is.Add(Issue{Row: 2, Column: "B", Code: "X", Severity: SeverityError})
	is.Add(Issue{Row: 3, Column: "A", Code: "X", Severity: SeverityWarning})
	is.Add(Issue{Row: 3, Column: "B", Code: "X", Severity: SeverityWarning})
	is.Add(Issue{Row: 4, Column: "A", Code: "X", Severity: SeverityError})
	if is.ErrorRows() != 2 || is.WarningRows() != 1 {
		t.Fatalf("error rows %d, warning rows %d", is.ErrorRows(), is.WarningRows())
	}
	if len(is.Items()) != 1 {
		t.Fatalf("items = %d", len(is.Items()))
	}
}

func TestIssuesItemsIsACopy(t *testing.T) {
	is := NewIssues(5)
	is.Add(Issue{Row: 2, Code: "X", Severity: SeverityError})
	got := is.Items()
	got[0].Code = "CHANGED"
	if is.Items()[0].Code != "X" {
		t.Fatal("Items must return a copy")
	}
}
