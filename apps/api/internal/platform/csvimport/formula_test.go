package csvimport

import (
	"strings"
	"testing"
)

var formulaSpec = Spec{
	Required:      []string{"CODE", "NAME"},
	Optional:      []string{"PHONE"},
	SignedColumns: []string{"PHONE"},
}

func checkSource(t *testing.T, src string) *Issues {
	t.Helper()
	tbl, err := Read(strings.NewReader(src), formulaSpec, Limits{MaxBytes: 64 << 10, MaxRows: 100})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	issues := NewIssues(200)
	for _, row := range tbl.Rows {
		CheckRow(tbl, row, issues)
	}
	return issues
}

func TestCheckFormula(t *testing.T) {
	flagged := []string{"=SUM(A1)", "@SUM(1)", "+1", "-1", "\t=1", "\r=1", "  =1", " -5", "=cmd|' /C calc'!A0"}
	for _, c := range flagged {
		if !CheckFormula(c) {
			t.Errorf("CheckFormula(%q) = false, want true", c)
		}
	}
	clean := []string{"", "abc", "a=b", "1+1", "Rp 5-3", "x@y.id", "\u00a0abc"}
	for _, c := range clean {
		if CheckFormula(c) {
			t.Errorf("CheckFormula(%q) = true, want false", c)
		}
	}
}

// AC7, AB1
func TestCheckRowFormulaIssue(t *testing.T) {
	issues := checkSource(t, "CODE,NAME\nA,=SUM(A1)\nB,\"=cmd|' /C calc'!A0\"\n")
	items := issues.Items()
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Row != 2 || items[0].Column != "NAME" || items[0].Code != CodeFormulaCharacter || items[0].Severity != SeverityError {
		t.Fatalf("item 0 = %+v", items[0])
	}
	if items[1].Row != 3 {
		t.Fatalf("item 1 = %+v", items[1])
	}
}

// AC8
func TestCheckRowSignedColumn(t *testing.T) {
	issues := checkSource(t, "CODE,NAME,PHONE\nA,-5,-5\n")
	items := issues.Items()
	if len(items) != 1 || items[0].Column != "NAME" {
		t.Fatalf("-5 must flag only the text column: %+v", items)
	}
}

// AC21
func TestCheckRowPhoneInSignedColumn(t *testing.T) {
	issues := checkSource(t, "CODE,NAME,PHONE\nA,B,+62 812-555\nC,+62 812-555,\n")
	items := issues.Items()
	if len(items) != 1 || items[0].Row != 3 || items[0].Column != "NAME" {
		t.Fatalf("items = %+v", items)
	}
}

func TestCheckRowSignedColumnStillRefusesFormula(t *testing.T) {
	// "+ 1" and "- 5": the sign must touch the number or phone value (BR7).
	cells := []string{"+cmd", "-1+cmd", "=1", "@x", "+", "-", "--", "+(1);x", "+ 1", "- 5", "+ 62 812", "+.5", "+-5"}
	for _, c := range cells {
		issues := checkSource(t, "CODE,NAME,PHONE\nA,B,\""+c+"\"\n")
		if issues.Total() != 1 {
			t.Errorf("signed column cell %q: total = %d, want 1", c, issues.Total())
		}
	}
	ok := []string{"+62 812", "-5", "+1.5", "(021) 555-0100", "+62(812)555,1"}
	for _, c := range ok {
		if n := checkSource(t, "CODE,NAME,PHONE\nA,B,\""+c+"\"\n").Total(); n != 0 {
			t.Errorf("signed column cell %q: total = %d, want 0", c, n)
		}
	}
}

// AC24
func TestTrimThenFormulaCheck(t *testing.T) {
	src := "CODE,NAME,PHONE\n" +
		"a,  =1+1,\n" +
		"b,\t=1+1,\n" +
		"c,   -5,\n" +
		"d,e, +62 812\n" +
		"f,\tabc,\n"
	tbl, err := Read(strings.NewReader(src), formulaSpec, Limits{MaxBytes: 64 << 10, MaxRows: 100})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if tbl.Rows[0].Cells[1] != "=1+1" || tbl.Rows[1].Cells[1] != "=1+1" || tbl.Rows[2].Cells[1] != "-5" || tbl.Rows[3].Cells[2] != "+62 812" || tbl.Rows[4].Cells[1] != "abc" {
		t.Fatalf("stored cells wrong: %+v", tbl.Rows)
	}
	issues := NewIssues(200)
	for _, row := range tbl.Rows {
		CheckRow(tbl, row, issues)
	}
	rows := map[int]bool{}
	for _, it := range issues.Items() {
		if it.Code != CodeFormulaCharacter {
			t.Fatalf("unexpected issue %+v", it)
		}
		rows[it.Row] = true
	}
	if len(rows) != 3 || !rows[2] || !rows[3] || !rows[4] {
		t.Fatalf("flagged rows = %v, want 2, 3, 4 only", rows)
	}
}
