package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// RuleSettingsKeyDeclared names the rule of BR35: every settings key that code reads is declared in a catalog.
const RuleSettingsKeyDeclared = "settings-key-declared"

// settingsPackageDir is the package that defines settings.NewKey. Its own tests call NewKey with
// arbitrary names to test the key format, so the rule skips it.
const settingsPackageDir = "internal/platform/settings"

// CheckSettingsKeys applies BR35 and ADR 0036 §3 to the Go files under root. It reads syntax only.
//
// A key is made by `settings.NewKey("<literal>")`. A key is declared when the literal reaches the
// `Key` field of a `settings.Parameter` literal: written inline, or through a variable whose
// initializer is `settings.NewKey("<literal>")`. Every NewKey literal that no catalog entry declares
// is a violation that names the key. A NewKey argument that is not a string literal is a violation
// too, because the rule cannot read it. A directory named testdata is skipped, unless it is root.
func CheckSettingsKeys(root string) ([]Violation, error) {
	scan := &keyScan{fset: token.NewFileSet(), declared: map[string]bool{}, variables: map[string]map[string][]string{}, refs: map[string][]string{}}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			slash := filepath.ToSlash(path)
			if path != root && (d.Name() == "testdata" || d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			if strings.HasSuffix(slash, "/"+settingsPackageDir) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := parser.ParseFile(scan.fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("archtest: parse %s: %w", path, err)
		}
		scan.visit(file, filepath.Dir(path))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return scan.violations(), nil
}

type keyUse struct {
	at      string
	literal string // empty when the argument is not a string literal
}

type keyScan struct {
	fset      *token.FileSet
	uses      []keyUse
	declared  map[string]bool                // literals declared by a Parameter's Key field
	variables map[string]map[string][]string // package dir -> variable name -> literals of its NewKey initializers
	refs      map[string][]string            // package dir -> identifiers in a Parameter's Key field

	selectorRefs []string // names after the dot of pkg.Name in a Parameter's Key field

	// names holds the local names of platform/settings in the file that visit reads. The rule matches the import
	// path, so `platformsettings.NewKey` counts as much as `settings.NewKey`.
	names map[string]bool
}

// settingsImportPath is the import path of the package that defines Key, NewKey, and Parameter.
const settingsImportPath = "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

// settingsNames returns the names under which the file imports platform/settings. A blank or dot import adds none.
func settingsNames(file *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path != settingsImportPath {
			continue
		}
		switch {
		case imp.Name == nil:
			names["settings"] = true
		case imp.Name.Name != "_" && imp.Name.Name != ".":
			names[imp.Name.Name] = true
		}
	}
	return names
}

// visit reads one file. dir is the directory of the file: one directory is one Go package, so a
// variable name resolves only inside its own directory.
func (s *keyScan) visit(file *ast.File, dir string) {
	s.names = settingsNames(file)
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if lit, ok := s.newKeyCall(n); ok {
				s.uses = append(s.uses, keyUse{at: s.position(n), literal: lit})
			}
		case *ast.ValueSpec:
			for i, v := range n.Values {
				if call, ok := v.(*ast.CallExpr); ok && i < len(n.Names) {
					if lit, isNewKey := s.newKeyCall(call); isNewKey && lit != "" {
						if s.variables[dir] == nil {
							s.variables[dir] = map[string][]string{}
						}
						s.variables[dir][n.Names[i].Name] = append(s.variables[dir][n.Names[i].Name], lit)
					}
				}
			}
		case *ast.CompositeLit:
			if s.isParameterType(n.Type) {
				s.parameterKeys(n, dir)
			}
			// []settings.Parameter{{Key: ...}}: the element literals have no type of their own.
			if list, ok := n.Type.(*ast.ArrayType); ok && s.isParameterType(list.Elt) {
				for _, elt := range n.Elts {
					if inner, ok := elt.(*ast.CompositeLit); ok && inner.Type == nil {
						s.parameterKeys(inner, dir)
					}
				}
			}
		}
		return true
	})
}

// parameterKeys records the value of the Key field of one Parameter literal found in package dir.
func (s *keyScan) parameterKeys(lit *ast.CompositeLit, dir string) {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if name, ok := kv.Key.(*ast.Ident); !ok || name.Name != "Key" {
			continue
		}
		switch v := kv.Value.(type) {
		case *ast.CallExpr:
			if l, isNewKey := s.newKeyCall(v); isNewKey && l != "" {
				s.declared[l] = true
			}
		case *ast.Ident:
			s.refs[dir] = append(s.refs[dir], v.Name)
		case *ast.SelectorExpr:
			// pkg.KeyX names a variable of another package: resolve it in every package.
			s.selectorRefs = append(s.selectorRefs, v.Sel.Name)
		}
	}
}

func (s *keyScan) position(n ast.Node) string {
	p := s.fset.Position(n.Pos())
	return fmt.Sprintf("%s:%d", filepath.ToSlash(p.Filename), p.Line)
}

func (s *keyScan) violations() []Violation {
	for dir, names := range s.refs {
		for _, name := range names {
			for _, lit := range s.variables[dir][name] {
				s.declared[lit] = true
			}
		}
	}
	for _, name := range s.selectorRefs {
		for _, vars := range s.variables {
			for _, lit := range vars[name] {
				s.declared[lit] = true
			}
		}
	}
	var out []Violation
	for _, use := range s.uses {
		switch {
		case use.literal == "":
			out = append(out, Violation{RuleSettingsKeyDeclared, use.at, "the argument of settings.NewKey must be a string literal"})
		case !s.declared[use.literal]:
			out = append(out, Violation{RuleSettingsKeyDeclared, use.at, use.literal})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out
}

// newKeyCall reports whether call is `<name>.NewKey(...)`, where name is an import name of platform/settings in
// the file. The literal is the unquoted argument, or "" when the argument is not a string literal.
func (s *keyScan) newKeyCall(call *ast.CallExpr) (literal string, ok bool) {
	sel, isSel := call.Fun.(*ast.SelectorExpr)
	if !isSel || sel.Sel.Name != "NewKey" {
		return "", false
	}
	if pkg, isIdent := sel.X.(*ast.Ident); !isIdent || !s.names[pkg.Name] {
		return "", false
	}
	if len(call.Args) != 1 {
		return "", true
	}
	arg, isLit := call.Args[0].(*ast.BasicLit)
	if !isLit || arg.Kind != token.STRING {
		return "", true
	}
	value, err := strconv.Unquote(arg.Value)
	if err != nil {
		return "", true
	}
	return value, true
}

// isParameterType reports whether the type expression is `<name>.Parameter` for an import name of platform/settings.
func (s *keyScan) isParameterType(t ast.Expr) bool {
	sel, ok := t.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Parameter" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && s.names[pkg.Name]
}
