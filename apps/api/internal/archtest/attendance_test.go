package archtest_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/archtest"
)

// Rule names of AC41 (BR30).
const (
	ruleAttendanceNineKeys  = "attendance-nine-settings-keys"
	ruleAttendanceConstants = "attendance-constants-in-one-file"
)

// attendanceKeys are the ten Settings keys: the nine of BR30 and attendance.anomaly.not_clocked_in_after_minutes (ARC
// decision on AC23: no hard-coded grace). An eleventh key needs the word of the user (BR30).
var attendanceKeys = []string{
	"attendance.anomaly.not_clocked_in_after_minutes",
	"attendance.break.fallback_allowance_minutes",
	"attendance.clock_in.window_before_minutes",
	"attendance.clock_out.cutoff_hours_after_end",
	"attendance.early_leave.tolerance_minutes",
	"attendance.evidence.retention_months",
	"attendance.flag.action",
	"attendance.gps.max_accuracy_meters",
	"attendance.late.tolerance_minutes",
	"attendance.request.deadline_days",
}

// attendanceKeyLiterals returns the string literals that `settings.NewKey` receives and that start with
// "attendance.", read from the non-test Go files of dir (not recursive). Syntax only.
func attendanceKeyLiterals(dir string) ([]string, error) {
	files, err := nonTestGoFiles(dir)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var found []string
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("archtest: parse %s: %w", path, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "NewKey" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			if value, err := strconv.Unquote(lit.Value); err == nil && strings.HasPrefix(value, "attendance.") {
				found = append(found, value)
			}
			return true
		})
	}
	sort.Strings(found)
	return found, nil
}

// checkAttendanceNineKeys fails when the catalog under dir declares a key of the "attendance." family that is not one
// of the nine of BR30, or lacks one of the nine.
func checkAttendanceNineKeys(dir string) ([]archtest.Violation, error) {
	found, err := attendanceKeyLiterals(dir)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, k := range attendanceKeys {
		allowed[k] = true
	}
	seen := map[string]bool{}
	var out []archtest.Violation
	for _, k := range found {
		seen[k] = true
		if !allowed[k] {
			out = append(out, archtest.Violation{Rule: ruleAttendanceNineKeys, From: dir, To: "extra key " + k})
		}
	}
	for _, k := range attendanceKeys {
		if !seen[k] {
			out = append(out, archtest.Violation{Rule: ruleAttendanceNineKeys, From: dir, To: "missing key " + k})
		}
	}
	return out, nil
}

// constantsFile is the one file of the attendance module that holds the code invariants (AC41).
const constantsFile = "constants.go"

// checkAttendanceConstants applies AC41 to the flat package under dir:
//   - constants.go exists;
//   - every const of constants.go has a comment (the reason of the invariant);
//   - no other non-test file declares a numeric or duration const: a number lives in constants.go only.
//
// A string const (an error code, a route pattern) may live anywhere.
func checkAttendanceConstants(dir string) ([]archtest.Violation, error) {
	files, err := nonTestGoFiles(dir)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var out []archtest.Violation
	hasConstants := false
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("archtest: parse %s: %w", path, err)
		}
		isConstants := filepath.Base(path) == constantsFile
		hasConstants = hasConstants || isConstants
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs := spec.(*ast.ValueSpec)
				for _, name := range vs.Names {
					at := fset.Position(name.Pos()).String()
					switch {
					case isConstants && vs.Doc == nil && vs.Comment == nil && gen.Doc == nil:
						out = append(out, archtest.Violation{Rule: ruleAttendanceConstants, From: at, To: name.Name + " has no reason comment"})
					case !isConstants && isNumericConst(vs):
						out = append(out, archtest.Violation{Rule: ruleAttendanceConstants, From: at, To: name.Name + " is a number outside " + constantsFile})
					}
				}
			}
		}
	}
	if !hasConstants {
		out = append(out, archtest.Violation{Rule: ruleAttendanceConstants, From: dir, To: constantsFile + " is missing"})
	}
	return out, nil
}

// isNumericConst reports whether the const spec holds an integer, float, or duration value: a numeric literal, or a
// time.<Unit> selector, anywhere in the value expression. A spec with no value (an iota continuation) is numeric.
func isNumericConst(vs *ast.ValueSpec) bool {
	if len(vs.Values) == 0 {
		return true
	}
	numeric := false
	for _, v := range vs.Values {
		ast.Inspect(v, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BasicLit:
				if x.Kind == token.INT || x.Kind == token.FLOAT {
					numeric = true
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && pkg.Name == "time" {
					numeric = true
				}
			}
			return true
		})
	}
	return numeric
}

func nonTestGoFiles(dir string) ([]string, error) {
	if _, err := os.Stat(dir); err != nil {
		return nil, err
	}
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != dir {
				return filepath.SkipDir // flat package: no sub-package, no testdata, no store
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

func attendanceFixture(name string) string { return filepath.Join("testdata", "attendance", name) }

// AC41: the real catalog holds exactly the ten attendance keys.
func TestAttendanceCatalogHoldsExactlyTheNineKeys(t *testing.T) {
	vs, err := checkAttendanceNineKeys("../platform/hrsettings")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("violations = %+v", vs)
	}
}

// AC41 negative control: a catalog with a tenth key fails and names the key.
func TestAttendanceNineKeysFailsOnATenthKey(t *testing.T) {
	vs, err := checkAttendanceNineKeys(attendanceFixture("tenthkey"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Rule != ruleAttendanceNineKeys || vs[0].To != "extra key attendance.tenth.knob" {
		t.Fatalf("violations = %+v, want one for attendance.tenth.knob", vs)
	}
}

// AC41 negative control: a catalog that lacks a key fails and names the key.
func TestAttendanceNineKeysFailsOnAMissingKey(t *testing.T) {
	vs, err := checkAttendanceNineKeys(attendanceFixture("eightkeys"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].To != "missing key attendance.request.deadline_days" {
		t.Fatalf("violations = %+v, want one for attendance.request.deadline_days", vs)
	}
}

// AC41: the real module keeps every code invariant in constants.go, each with a reason comment.
func TestAttendanceModuleKeepsNumbersInTheConstantsFile(t *testing.T) {
	vs, err := checkAttendanceConstants("../modules/attendance")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("violations = %+v", vs)
	}
}

// AC41 negative control: a number const outside constants.go, and a const without a comment, both fail.
func TestAttendanceConstantsFailsOnAStrayNumberAndAMissingReason(t *testing.T) {
	vs, err := checkAttendanceConstants(attendanceFixture("stray"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		got = append(got, v.To)
	}
	sort.Strings(got)
	want := []string{"bare has no reason comment", "limit is a number outside constants.go"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("violations = %v, want %v", got, want)
	}
}

// AC41 negative control: a package with no constants.go fails.
func TestAttendanceConstantsFailsWhenTheFileIsMissing(t *testing.T) {
	vs, err := checkAttendanceConstants(attendanceFixture("nofile"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].To != "constants.go is missing" {
		t.Fatalf("violations = %+v", vs)
	}
}

// A string const outside constants.go is allowed (an error code), and a documented number inside it passes.
func TestAttendanceConstantsAcceptsACleanPackage(t *testing.T) {
	vs, err := checkAttendanceConstants(attendanceFixture("clean"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("violations = %+v", vs)
	}
}
