package parity

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// N3, BR1: ported-tests.txt has one line for each TypeScript test file under apps/api/src. A line says
// where the tests of that file went:
//
//	apps/api/src/x.test.ts | internal/modules/auth: TestA, TestB; internal/platform/auth: TestC
//	apps/api/src/y.test.ts | moved: internal/archtest - <reason>
//	apps/api/src/z.test.ts | dropped: <reason>
//
// A Go test named in a line must exist in the package that the line names. The tests then run in the
// normal `go test ./...`, so a named test that fails fails that run.
//
// While apps/api/src exists, the set of TypeScript test files must equal the set of lines. After T15
// deletes apps/api/src, that half compares nothing and the other checks still run.

const (
	inventoryFile = "ported-tests.txt"
	apiRoot       = "../.." // apps/api, seen from internal/parity
	tsRoot        = "apps/api/"
)

var (
	goTestName = regexp.MustCompile(`^Test[A-Za-z0-9_]+$`)
	goPackage  = regexp.MustCompile(`^(internal|cmd)(/[A-Za-z0-9_.-]+)+$`)
)

// inventoryEntry is one parsed line.
type inventoryEntry struct {
	Line int
	TS   string
	// GoTests maps a package path (relative to apps/api) to the test names the line names.
	GoTests map[string][]string
	// Home is the new home of a moved test: a path relative to apps/api.
	Home string
	// Reason is the text after "moved: <home> - " or "dropped: ".
	Reason string
	Kind   string // "go", "moved", or "dropped"
}

// parseInventory reads the text of ported-tests.txt. It returns the entries and one problem per bad line.
func parseInventory(text string) ([]inventoryEntry, []string) {
	var entries []inventoryEntry
	var problems []string
	seen := map[string]int{}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i, raw := range lines {
		n := i + 1
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Sprintf("line %d: %s", n, fmt.Sprintf(format, args...)))
		}
		if strings.TrimSpace(raw) == "" {
			bad("the line is empty")
			continue
		}
		ts, rest, ok := strings.Cut(raw, " | ")
		if !ok {
			bad("the line has no ' | ' between the TypeScript path and the answer")
			continue
		}
		if !strings.HasPrefix(ts, tsRoot+"src/") || !strings.HasSuffix(ts, ".test.ts") || strings.ContainsAny(ts, " \t") {
			bad("%q is not a path of the form apps/api/src/**/*.test.ts", ts)
			continue
		}
		if first, dup := seen[ts]; dup {
			bad("%s is already on line %d", ts, first)
			continue
		}
		seen[ts] = n

		entry := inventoryEntry{Line: n, TS: ts}
		switch {
		case strings.HasPrefix(rest, "dropped: "):
			entry.Kind, entry.Reason = "dropped", strings.TrimSpace(strings.TrimPrefix(rest, "dropped: "))
			if len(entry.Reason) < 20 {
				bad("the reason of a dropped test is too short to explain anything")
				continue
			}
		case strings.HasPrefix(rest, "moved: "):
			entry.Kind = "moved"
			home, reason, ok := strings.Cut(strings.TrimPrefix(rest, "moved: "), " - ")
			if !ok || strings.TrimSpace(home) == "" || len(strings.TrimSpace(reason)) < 20 {
				bad("a moved line is 'moved: <new home> - <reason>' with a reason")
				continue
			}
			entry.Home, entry.Reason = strings.TrimSpace(home), strings.TrimSpace(reason)
		default:
			entry.Kind, entry.GoTests = "go", map[string][]string{}
			for _, part := range strings.Split(rest, ";") {
				pkg, names, ok := strings.Cut(part, ":")
				pkg = strings.TrimSpace(pkg)
				if !ok || !goPackage.MatchString(pkg) {
					bad("%q is not '<package path>: TestName, TestName'", strings.TrimSpace(part))
					continue
				}
				for _, name := range strings.Split(names, ",") {
					name = strings.TrimSpace(name)
					if !goTestName.MatchString(name) {
						bad("%q in package %s is not a test function name", name, pkg)
						continue
					}
					entry.GoTests[pkg] = append(entry.GoTests[pkg], name)
				}
			}
			if len(entry.GoTests) == 0 {
				bad("the line names no Go test, no new home, and no reason")
				continue
			}
		}
		entries = append(entries, entry)
	}
	return entries, problems
}

// testFunctions returns the names of the top-level Test functions in the _test.go files of a directory.
func testFunctions(dir string) (map[string]bool, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	fset := token.NewFileSet()
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				names[fn.Name.Name] = true
			}
		}
	}
	return names, nil
}

// checkTargets returns one problem for each Go test that does not exist and each new home that does not exist.
func checkTargets(root string, entries []inventoryEntry) []string {
	var problems []string
	cache := map[string]map[string]bool{}
	for _, e := range entries {
		if e.Kind == "moved" {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(e.Home))); err != nil {
				problems = append(problems, fmt.Sprintf("line %d (%s): the new home %s does not exist", e.Line, e.TS, e.Home))
			}
		}
		pkgs := make([]string, 0, len(e.GoTests))
		for pkg := range e.GoTests {
			pkgs = append(pkgs, pkg)
		}
		sort.Strings(pkgs)
		for _, pkg := range pkgs {
			names, ok := cache[pkg]
			if !ok {
				var err error
				if names, err = testFunctions(filepath.Join(root, filepath.FromSlash(pkg))); err != nil {
					problems = append(problems, fmt.Sprintf("line %d (%s): read package %s: %v", e.Line, e.TS, pkg, err))
					continue
				}
				cache[pkg] = names
			}
			for _, name := range e.GoTests[pkg] {
				if !names[name] {
					problems = append(problems, fmt.Sprintf("line %d (%s): package %s has no test function %s", e.Line, e.TS, pkg, name))
				}
			}
		}
	}
	return problems
}

// compareFiles returns one problem for each TypeScript test file with no line and each line with no file.
func compareFiles(tsFiles []string, entries []inventoryEntry) []string {
	var problems []string
	have := map[string]bool{}
	for _, f := range tsFiles {
		have[f] = true
	}
	listed := map[string]bool{}
	for _, e := range entries {
		listed[e.TS] = true
		if !have[e.TS] {
			problems = append(problems, fmt.Sprintf("line %d: %s does not exist", e.Line, e.TS))
		}
	}
	for _, f := range tsFiles {
		if !listed[f] {
			problems = append(problems, fmt.Sprintf("%s has no line in %s", f, inventoryFile))
		}
	}
	sort.Strings(problems)
	return problems
}

// typeScriptTests lists every *.test.ts file under apps/api/src as an apps/api/... path. exists is false
// once T15 has deleted the directory.
func typeScriptTests(root string) (files []string, exists bool, err error) {
	src := filepath.Join(root, "src")
	if _, err := os.Stat(src); os.IsNotExist(err) {
		return nil, false, nil
	}
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".test.ts") {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			files = append(files, tsRoot+filepath.ToSlash(rel))
		}
		return err
	})
	sort.Strings(files)
	return files, true, err
}

func report(t *testing.T, problems []string) {
	t.Helper()
	if len(problems) > 0 {
		t.Fatalf("%d problems:\n%s", len(problems), strings.Join(problems, "\n"))
	}
}

// N3: the real inventory. It never skips: with apps/api/src gone, the file-set half compares nothing and
// the named Go tests are still checked.
func TestPortedTestsInventory(t *testing.T) {
	raw, err := os.ReadFile(inventoryFile)
	if err != nil {
		t.Fatal(err)
	}
	entries, problems := parseInventory(string(raw))
	report(t, problems)
	if len(entries) == 0 {
		t.Fatal("the inventory has no line")
	}

	problems = checkTargets(apiRoot, entries)

	files, exists, err := typeScriptTests(apiRoot)
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		if len(files) == 0 {
			t.Fatal("apps/api/src exists and holds no *.test.ts file: the walk is broken")
		}
		problems = append(problems, compareFiles(files, entries)...)
	}
	report(t, problems)
}

func TestParseInventoryAcceptsEachForm(t *testing.T) {
	text := "apps/api/src/a.test.ts | internal/modules/auth: TestA, TestB; internal/platform/auth: TestC\n" +
		"apps/api/src/b.test.ts | moved: internal/archtest - the rule is a check of the Go import graph\n" +
		"apps/api/src/c.test.ts | dropped: the helper has no caller in the kept modules\n"

	entries, problems := parseInventory(text)

	if len(problems) != 0 || len(entries) != 3 {
		t.Fatalf("entries = %d, problems = %v", len(entries), problems)
	}
	if got := entries[0].GoTests["internal/modules/auth"]; len(got) != 2 || got[1] != "TestB" || entries[0].GoTests["internal/platform/auth"][0] != "TestC" {
		t.Fatalf("go tests = %v", entries[0].GoTests)
	}
	if entries[1].Home != "internal/archtest" || entries[2].Kind != "dropped" {
		t.Fatalf("entries = %+v", entries[1:])
	}
}

func TestParseInventoryFlagsEachBadLine(t *testing.T) {
	cases := map[string]string{
		"an empty line":         "apps/api/src/a.test.ts | internal/x: TestA\n\napps/api/src/b.test.ts | dropped: the helper has no caller anywhere",
		"no separator":          "apps/api/src/a.test.ts internal/x: TestA",
		"a path outside src":    "apps/api/lib/a.test.ts | internal/x: TestA",
		"a duplicate":           "apps/api/src/a.test.ts | internal/x: TestA\napps/api/src/a.test.ts | internal/x: TestB",
		"a short reason":        "apps/api/src/a.test.ts | dropped: old",
		"moved without reason":  "apps/api/src/a.test.ts | moved: internal/archtest",
		"a bad package":         "apps/api/src/a.test.ts | x: TestA",
		"a bad test name":       "apps/api/src/a.test.ts | internal/x: helperA",
		"no name after package": "apps/api/src/a.test.ts | internal/x:",
		"an empty answer":       "apps/api/src/a.test.ts | ",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			if _, problems := parseInventory(text); len(problems) == 0 {
				t.Fatal("the line was accepted")
			}
		})
	}
}

func TestCheckTargetsFlagsAMissingTestAndAMissingHome(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "internal", "x")
	if err := os.MkdirAll(pkg, 0o750); err != nil {
		t.Fatal(err)
	}
	src := "package x\nimport \"testing\"\nfunc TestPresent(t *testing.T) {}\nfunc helper() {}\nfunc (s S) TestMethod() {}\ntype S struct{}\n"
	if err := os.WriteFile(filepath.Join(pkg, "x_test.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, problems := parseInventory(strings.Join([]string{
		"apps/api/src/a.test.ts | internal/x: TestPresent",
		"apps/api/src/b.test.ts | internal/x: TestAbsent, helper",
		"apps/api/src/c.test.ts | internal/x: TestMethod",
		"apps/api/src/d.test.ts | internal/nowhere: TestPresent",
		"apps/api/src/e.test.ts | moved: internal/x - the rule moved to a package that exists",
		"apps/api/src/f.test.ts | moved: internal/gone - the rule moved to a package that is not there",
	}, "\n"))
	if len(problems) != 1 { // "helper" is not a test name
		t.Fatalf("parse problems = %v", problems)
	}

	got := checkTargets(root, entries)

	want := []string{"TestAbsent", "TestMethod", "internal/nowhere", "internal/gone"}
	if len(got) != len(want) {
		t.Fatalf("problems = %v, want %d about %v", got, len(want), want)
	}
	for i, w := range want {
		if !strings.Contains(got[i], w) {
			t.Errorf("problem %d = %q, want it to name %s", i, got[i], w)
		}
	}
}

func TestCompareFilesFlagsBothDirections(t *testing.T) {
	entries, _ := parseInventory("apps/api/src/a.test.ts | internal/x: TestA\napps/api/src/gone.test.ts | internal/x: TestA")

	got := compareFiles([]string{"apps/api/src/a.test.ts", "apps/api/src/new.test.ts"}, entries)

	if len(got) != 2 || !strings.Contains(got[0], "gone.test.ts does not exist") && !strings.Contains(got[1], "gone.test.ts does not exist") {
		t.Fatalf("problems = %v", got)
	}
	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "new.test.ts has no line") {
		t.Fatalf("problems = %v", got)
	}
}

// With apps/api/src gone (after T15) the walk reports it and compares nothing.
func TestTypeScriptTestsReportsAMissingSourceDirectory(t *testing.T) {
	files, exists, err := typeScriptTests(t.TempDir())

	if err != nil || exists || len(files) != 0 {
		t.Fatalf("files = %v, exists = %v, err = %v", files, exists, err)
	}
}
