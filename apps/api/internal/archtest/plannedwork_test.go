package archtest_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/archtest"
)

// ruleNoScheduleLiteral names the rule of BR20 and AC29: production code of the schedule job holds no
// shift time, no break value, and no rule severity. They come from Settings and from the data.
const ruleNoScheduleLiteral = "no-schedule-business-literal"

var clockLiteral = regexp.MustCompile(`^([01]?\d|2[0-3]):[0-5]\d(:[0-5]\d)?$`)

// checkScheduleLiterals reads the non-test Go files under root, syntax only. It reports:
//   - a string literal that is a clock time ("09:00", "22:00:00");
//   - a string literal that is a rule severity ("BLOCK", "WARN");
//   - a non-zero integer literal that a name containing "break" receives (a field in a composite
//     literal, a variable or constant, or an assignment).
//
// A directory named testdata is skipped, unless it is root. A missing root is an error.
func checkScheduleLiterals(root string) ([]archtest.Violation, error) {
	if _, err := os.Stat(root); err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var out []archtest.Violation
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("archtest: parse %s: %w", path, err)
		}
		report := func(pos token.Pos, what string) {
			out = append(out, archtest.Violation{Rule: ruleNoScheduleLiteral, From: fset.Position(pos).String(), To: what})
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ImportSpec:
				return false // an import path is not a value
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					return true
				}
				s, err := strconv.Unquote(x.Value)
				if err != nil {
					return true
				}
				switch {
				case clockLiteral.MatchString(s):
					report(x.Pos(), "shift time literal "+x.Value)
				case s == "BLOCK" || s == "WARN":
					report(x.Pos(), "rule severity literal "+x.Value)
				}
			case *ast.KeyValueExpr:
				if id, ok := x.Key.(*ast.Ident); ok {
					checkBreakValue(id.Name, x.Value, report)
				}
			case *ast.ValueSpec:
				for i, name := range x.Names {
					if i < len(x.Values) {
						checkBreakValue(name.Name, x.Values[i], report)
					}
				}
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					if i >= len(x.Rhs) {
						continue
					}
					switch l := lhs.(type) {
					case *ast.Ident:
						checkBreakValue(l.Name, x.Rhs[i], report)
					case *ast.SelectorExpr:
						checkBreakValue(l.Sel.Name, x.Rhs[i], report)
					}
				}
			}
			return true
		})
		return nil
	})
	return out, err
}

func checkBreakValue(name string, value ast.Expr, report func(token.Pos, string)) {
	if !strings.Contains(strings.ToLower(name), "break") {
		return
	}
	lit, ok := value.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return
	}
	if n, err := strconv.ParseInt(lit.Value, 0, 64); err == nil && n != 0 {
		report(lit.Pos(), "break value literal "+name+" = "+lit.Value)
	}
}

func plannedworkFixture(name string) string { return filepath.Join("testdata", "plannedwork", name) }

// AC29, BR20 (positive control): the check flags every planted literal of its fixture, so a clean result
// on the real packages is a real result and not a blind scan.
func TestScheduleLiteralCheckFlagsPlantedLiterals(t *testing.T) {
	vs, err := checkScheduleLiterals(plannedworkFixture("planted"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`shift time literal "09:00"`,
		`shift time literal "22:00:00"`,
		`rule severity literal "BLOCK"`,
		`rule severity literal "WARN"`,
		"break value literal BreakMinutes = 45",
		"break value literal defaultBreak = 60",
		"break value literal breakAfter = 30",
	}
	var got []string
	for _, v := range vs {
		if v.Rule != ruleNoScheduleLiteral || !strings.HasSuffix(strings.Split(v.From, ":")[0], "planted.go") {
			t.Errorf("unexpected violation %+v", v)
		}
		got = append(got, v.To)
	}
	for _, w := range want {
		if !contains(got, w) {
			t.Errorf("planted literal not flagged: %s (got %v)", w, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("violations = %v, want exactly %v", got, want)
	}
}

// The clean fixture holds near misses that are no business value: a zero break, a break that comes from a
// parameter, a non-time string, an import path, and the word "BLOCKED". The check passes it.
func TestScheduleLiteralCheckAcceptsNearMisses(t *testing.T) {
	vs, err := checkScheduleLiterals(plannedworkFixture("clean"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("violations = %+v, want none", vs)
	}
}

func TestScheduleLiteralCheckReportsAMissingRoot(t *testing.T) {
	if _, err := checkScheduleLiterals(plannedworkFixture("absent")); err == nil {
		t.Fatal("a missing root must be an error")
	}
}

// AC29, BR20: no shift time, break value, or rule severity literal exists in the reader package or in the
// schedule module. The reader package must exist; the module folder is checked as soon as it exists (T11).
func TestScheduleCodeHoldsNoShiftTimeBreakValueOrSeverityLiteral(t *testing.T) {
	roots := []struct {
		path     string
		required bool
	}{
		{filepath.Join("..", "platform", "plannedwork"), true},
		{filepath.Join("..", "modules", "schedule"), false},
	}
	for _, r := range roots {
		if _, err := os.Stat(r.path); os.IsNotExist(err) && !r.required {
			continue
		}
		vs, err := checkScheduleLiterals(r.path)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range vs {
			t.Errorf("%s", v)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
