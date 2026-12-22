package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// RuleRBACLockOrder names the rule of D14 and N2: one function takes the RBAC advisory locks in the order
// DIVISION_TREE, then POSITION_ORDER, then RBAC_GRANT.
const RuleRBACLockOrder = "rbac-lock-order"

// lockRank gives the position of each lock in the order. A lock with a higher rank comes later.
var lockRank = map[string]int{
	"lockDivisionTree":  1,
	"LockDivisionTree":  1,
	"lockPositionOrder": 2,
	"LockPositionOrder": 2,
	"lockRbacGrant":     3,
	"LockRbacGrant":     3,
}

var lockLabel = map[int]string{1: "DIVISION_TREE", 2: "POSITION_ORDER", 3: "RBAC_GRANT"}

// CheckRBACLockOrder reads the Go files under root (test files and testdata trees are skipped, unless
// a testdata tree is root). It reports a function that takes a lock with a lower rank after a lock with a
// higher rank, for example RBAC_GRANT before DIVISION_TREE. It reads syntax only.
//
// A lock is taken by `takeLock(ctx, q, <lockName>)` or by a call to `LockDivisionTree`, `LockPositionOrder`
// (the platform/rbacadmin helpers), or `LockRbacGrant` (platform/accountadmin). The rule counts the calls of one function body in source order. A function
// literal is a function of its own.
func CheckRBACLockOrder(root string) ([]Violation, error) {
	fset := token.NewFileSet()
	var out []Violation
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (d.Name() == "testdata" || d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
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
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				out = append(out, checkLockScope(fset, fn.Name.Name, fn.Body)...)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].From < out[j].From })
	return out, nil
}

type lockCall struct {
	rank int
	at   token.Pos
}

// checkLockScope checks one function body. Nested function literals are checked as scopes of their own.
func checkLockScope(fset *token.FileSet, name string, body *ast.BlockStmt) []Violation {
	var calls []lockCall
	var out []Violation
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			out = append(out, checkLockScope(fset, name, n.Body)...)
			return false
		case *ast.CallExpr:
			if rank, ok := lockOf(n); ok {
				calls = append(calls, lockCall{rank: rank, at: n.Pos()})
			}
		}
		return true
	})
	sort.Slice(calls, func(i, j int) bool { return calls[i].at < calls[j].at })
	highest := 0
	for _, c := range calls {
		if c.rank < highest {
			p := fset.Position(c.at)
			out = append(out, Violation{
				Rule: RuleRBACLockOrder,
				From: fmt.Sprintf("%s:%d", filepath.ToSlash(p.Filename), p.Line),
				To:   fmt.Sprintf("%s takes %s after %s", name, lockLabel[c.rank], lockLabel[highest]),
			})
			continue
		}
		highest = c.rank
	}
	return out
}

// lockOf returns the rank of the lock that call takes.
func lockOf(call *ast.CallExpr) (int, bool) {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		if fun.Name == "takeLock" && len(call.Args) == 3 {
			if arg, ok := call.Args[2].(*ast.Ident); ok {
				rank, known := lockRank[arg.Name]
				return rank, known
			}
			return 0, false
		}
		if rank, ok := lockRank[fun.Name]; ok && fun.Name[0] == 'L' {
			return rank, true
		}
	case *ast.SelectorExpr:
		if rank, ok := lockRank[fun.Sel.Name]; ok && fun.Sel.Name[0] == 'L' {
			return rank, true
		}
	}
	return 0, false
}
