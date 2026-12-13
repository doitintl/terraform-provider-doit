package provider

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// isGoTestFunc reports whether name matches Go's testing package test-function
// naming rule ("Test" optionally followed by a non-lowercase rune).
func isGoTestFunc(name string) bool {
	if !strings.HasPrefix(name, "Test") {
		return false
	}
	if len(name) == len("Test") {
		return true
	}
	r, _ := utf8.DecodeRuneInString(name[len("Test"):])
	return !unicode.IsLower(r)
}

type parsedTestFile struct {
	name       string
	pkgName    string
	isInternal bool
	file       *ast.File
}

// collectInternalDecls records top-level non-Test* declarations (func, type,
// var, const) from *_internal_test.go files, keyed by package name -> symbol ->
// declaring filename.
func collectInternalDecls(files []parsedTestFile) map[string]map[string]string {
	decls := make(map[string]map[string]string)
	add := func(pkgName, sym, fileName string) {
		if sym == "_" || sym == "init" || isGoTestFunc(sym) {
			return
		}
		if decls[pkgName] == nil {
			decls[pkgName] = make(map[string]string)
		}
		decls[pkgName][sym] = fileName
	}

	for _, pf := range files {
		if !pf.isInternal {
			continue
		}
		for _, decl := range pf.file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					add(pf.pkgName, d.Name.Name, pf.name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						add(pf.pkgName, s.Name.Name, pf.name)
					case *ast.ValueSpec:
						for _, ident := range s.Names {
							add(pf.pkgName, ident.Name, pf.name)
						}
					}
				}
			}
		}
	}
	return decls
}

// collectTopLevelTypes records top-level type definitions and aliases across
// parsed Go files, keyed by package name -> type name -> RHS type expression.
func collectTopLevelTypes(files []*ast.File) map[string]map[string]ast.Expr {
	typesByPkg := make(map[string]map[string]ast.Expr)
	for _, file := range files {
		pkgName := file.Name.Name
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name.Name == "_" {
					continue
				}
				if typesByPkg[pkgName] == nil {
					typesByPkg[pkgName] = make(map[string]ast.Expr)
				}
				typesByPkg[pkgName][ts.Name.Name] = ts.Type
			}
		}
	}
	return typesByPkg
}

// isMajorVersionSegment reports whether seg is a Go module major-version path
// suffix such as "v2" or "v10".
func isMajorVersionSegment(seg string) bool {
	if len(seg) < 2 || seg[0] != 'v' || seg[1] == '0' {
		return false
	}
	n, err := strconv.Atoi(seg[1:])
	return err == nil && n >= 2
}

// defaultImportName returns the implicit local package identifier for an
// unaliased Go import path, stripping any trailing major-version suffix (/v2+).
func defaultImportName(importPath string) string {
	before, after, ok := strings.CutLast(importPath, "/")
	if !ok {
		return importPath
	}
	if !isMajorVersionSegment(after) {
		return after
	}
	if _, prev, hasPrev := strings.CutLast(before, "/"); hasPrev {
		return prev
	}
	return before
}

// basePackageImports returns the local identifier(s) under which file imports
// basePkg (for example "provider" when pkgName is "provider_test") and whether
// file dot-imports basePkg.
func basePackageImports(file *ast.File, basePkg string) (aliases map[string]bool, dotImported bool) {
	aliases = make(map[string]bool)
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if defaultImportName(importPath) != basePkg {
			continue
		}
		if imp.Name != nil {
			switch imp.Name.Name {
			case "_":
			case ".":
				dotImported = true
			default:
				aliases[imp.Name.Name] = true
			}
			continue
		}
		aliases[basePkg] = true
	}
	return aliases, dotImported
}

// internalRefWalker walks a non-*_internal_test.go AST with lexical scope
// tracking and reports references to symbols declared in *_internal_test.go
// files (same-package or cross-package via the base package import).
type internalRefWalker struct {
	fileName           string
	samePkgDecls       map[string]string
	basePkgDecls       map[string]string
	samePkgTypes       map[string]ast.Expr
	basePkgTypes       map[string]ast.Expr
	basePkgAliases     map[string]bool
	basePkgDotImported bool
	scopes             []map[string]bool
	typeScopes         []map[string]ast.Expr
	seen               map[string]bool
	violations         []string
}

func (w *internalRefWalker) pushScope() {
	w.scopes = append(w.scopes, make(map[string]bool))
	w.typeScopes = append(w.typeScopes, make(map[string]ast.Expr))
}

func (w *internalRefWalker) popScope() {
	w.scopes = w.scopes[:len(w.scopes)-1]
	w.typeScopes = w.typeScopes[:len(w.typeScopes)-1]
}

func (w *internalRefWalker) declare(name string) {
	if name == "" || name == "_" || len(w.scopes) == 0 {
		return
	}
	w.scopes[len(w.scopes)-1][name] = true
}

func (w *internalRefWalker) declareType(name string, rhs ast.Expr) {
	if name == "" || name == "_" || len(w.typeScopes) == 0 {
		return
	}
	w.typeScopes[len(w.typeScopes)-1][name] = rhs
}

func (w *internalRefWalker) lookupType(name string) (ast.Expr, bool) {
	for _, scope := range slices.Backward(w.typeScopes) {
		if rhs, ok := scope[name]; ok {
			return rhs, true
		}
	}
	if rhs, ok := w.samePkgTypes[name]; ok {
		return rhs, true
	}
	if w.basePkgDotImported && ast.IsExported(name) {
		if rhs, ok := w.basePkgTypes[name]; ok {
			return rhs, true
		}
	}
	return nil, false
}

// isCollectionType resolves named types, aliases, and generic instantiations
// to determine whether a composite literal's keys are value expressions (map,
// array, or slice) rather than struct field names.
func (w *internalRefWalker) isCollectionType(expr ast.Expr) bool {
	visited := make(map[string]bool)
	inBasePkg := false

	for {
		switch t := expr.(type) {
		case nil:
			return false
		case *ast.MapType, *ast.ArrayType:
			return true
		case *ast.ParenExpr:
			expr = t.X
		case *ast.IndexExpr:
			expr = t.X
		case *ast.IndexListExpr:
			expr = t.X
		case *ast.Ident:
			var key string
			var rhs ast.Expr
			var ok bool
			if inBasePkg {
				key = "base:" + t.Name
				rhs, ok = w.basePkgTypes[t.Name]
			} else {
				key = "same:" + t.Name
				rhs, ok = w.lookupType(t.Name)
			}
			if !ok || visited[key] {
				return false
			}
			visited[key] = true
			expr = rhs
		case *ast.SelectorExpr:
			if inBasePkg {
				return false
			}
			pkgIdent, ok := t.X.(*ast.Ident)
			if !ok || !w.basePkgAliases[pkgIdent.Name] || w.isShadowedInInnerScope(pkgIdent.Name) {
				return false
			}
			key := "base:" + t.Sel.Name
			if visited[key] {
				return false
			}
			rhs, ok := w.basePkgTypes[t.Sel.Name]
			if !ok {
				return false
			}
			visited[key] = true
			inBasePkg = true
			expr = rhs
		default:
			return false
		}
	}
}

func (w *internalRefWalker) declareFields(fl *ast.FieldList) {
	if fl == nil {
		return
	}
	for _, field := range fl.List {
		for _, name := range field.Names {
			w.declare(name.Name)
		}
	}
}

func (w *internalRefWalker) isShadowed(name string) bool {
	for _, scope := range slices.Backward(w.scopes) {
		if scope[name] {
			return true
		}
	}
	return false
}

// isShadowedInInnerScope reports whether name is bound in any scope nested
// inside the file-level scope (used to distinguish package aliases from local
// variables of the same name).
func (w *internalRefWalker) isShadowedInInnerScope(name string) bool {
	if len(w.scopes) <= 1 {
		return false
	}
	for _, scope := range slices.Backward(w.scopes[1:]) {
		if scope[name] {
			return true
		}
	}
	return false
}

func (w *internalRefWalker) recordViolation(sym, declFile string) {
	key := sym + "\x00" + declFile
	if w.seen[key] {
		return
	}
	w.seen[key] = true
	w.violations = append(w.violations, fmt.Sprintf(
		"%s: references helper %s declared in %s (move shared acceptance helpers out of *_internal_test.go)",
		w.fileName, sym, declFile,
	))
}

func (w *internalRefWalker) walkFile(file *ast.File) {
	w.pushScope()
	defer w.popScope()

	// Import bindings belong to file scope and shadow package-block symbols of
	// the same name in this file.
	for _, imp := range file.Imports {
		if imp.Name != nil {
			if imp.Name.Name != "_" && imp.Name.Name != "." {
				w.declare(imp.Name.Name)
			}
			continue
		}
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		w.declare(defaultImportName(importPath))
	}

	// Declare file-level top-level symbols in file scope so references within
	// the same file never collide with another package's declarations.
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				w.declare(d.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					w.declare(s.Name.Name)
					w.declareType(s.Name.Name, s.Type)
				case *ast.ValueSpec:
					for _, ident := range s.Names {
						w.declare(ident.Name)
					}
				}
			}
		}
	}

	for _, decl := range file.Decls {
		w.walkNode(decl)
	}
}

func (w *internalRefWalker) walkFieldListTypes(fl *ast.FieldList) {
	if fl == nil {
		return
	}
	for _, field := range fl.List {
		w.walkNode(field.Type)
	}
}

func (w *internalRefWalker) walkNode(node ast.Node) {
	if node == nil {
		return
	}

	switch n := node.(type) {
	case *ast.Ident:
		if !w.isShadowed(n.Name) {
			if declFile, ok := w.samePkgDecls[n.Name]; ok {
				w.recordViolation(n.Name, declFile)
			} else if w.basePkgDotImported && ast.IsExported(n.Name) {
				if declFile, found := w.basePkgDecls[n.Name]; found {
					w.recordViolation(n.Name, declFile)
				}
			}
		}

	case *ast.SelectorExpr:
		if pkgIdent, ok := n.X.(*ast.Ident); ok &&
			w.basePkgAliases[pkgIdent.Name] &&
			!w.isShadowedInInnerScope(pkgIdent.Name) {
			if ast.IsExported(n.Sel.Name) {
				if declFile, found := w.basePkgDecls[n.Sel.Name]; found {
					w.recordViolation(pkgIdent.Name+"."+n.Sel.Name, declFile)
				}
			}
			return
		}
		w.walkNode(n.X)

	case *ast.FuncDecl:
		w.pushScope()
		defer w.popScope()
		if n.Type.TypeParams != nil {
			w.declareFields(n.Type.TypeParams)
			w.walkFieldListTypes(n.Type.TypeParams)
		}
		w.walkFieldListTypes(n.Recv)
		w.declareFields(n.Recv)
		w.walkFieldListTypes(n.Type.Params)
		w.walkFieldListTypes(n.Type.Results)
		w.declareFields(n.Type.Params)
		w.declareFields(n.Type.Results)
		if n.Body != nil {
			for _, stmt := range n.Body.List {
				w.walkNode(stmt)
			}
		}

	case *ast.FuncLit:
		w.pushScope()
		defer w.popScope()
		w.walkFieldListTypes(n.Type.Params)
		w.walkFieldListTypes(n.Type.Results)
		w.declareFields(n.Type.Params)
		w.declareFields(n.Type.Results)
		if n.Body != nil {
			for _, stmt := range n.Body.List {
				w.walkNode(stmt)
			}
		}

	case *ast.FuncType:
		w.pushScope()
		defer w.popScope()
		if n.TypeParams != nil {
			w.declareFields(n.TypeParams)
			w.walkFieldListTypes(n.TypeParams)
		}
		w.walkFieldListTypes(n.Params)
		w.walkFieldListTypes(n.Results)

	case *ast.StructType:
		w.walkFieldListTypes(n.Fields)

	case *ast.InterfaceType:
		w.walkFieldListTypes(n.Methods)

	case *ast.CompositeLit:
		w.walkNode(n.Type)
		exprKeys := w.isCollectionType(n.Type)
		for _, elt := range n.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if exprKeys {
					w.walkNode(kv.Key)
				} else if _, bareIdent := kv.Key.(*ast.Ident); !bareIdent {
					w.walkNode(kv.Key)
				}
				w.walkNode(kv.Value)
				continue
			}
			w.walkNode(elt)
		}

	case *ast.BlockStmt:
		w.pushScope()
		defer w.popScope()
		for _, stmt := range n.List {
			w.walkNode(stmt)
		}

	case *ast.IfStmt:
		w.pushScope()
		defer w.popScope()
		w.walkNode(n.Init)
		w.walkNode(n.Cond)
		w.walkNode(n.Body)
		w.walkNode(n.Else)

	case *ast.ForStmt:
		w.pushScope()
		defer w.popScope()
		w.walkNode(n.Init)
		w.walkNode(n.Cond)
		w.walkNode(n.Post)
		w.walkNode(n.Body)

	case *ast.RangeStmt:
		w.pushScope()
		defer w.popScope()
		w.walkNode(n.X)
		if n.Tok == token.DEFINE {
			if id, ok := n.Key.(*ast.Ident); ok {
				w.declare(id.Name)
			}
			if id, ok := n.Value.(*ast.Ident); ok {
				w.declare(id.Name)
			}
		} else {
			w.walkNode(n.Key)
			w.walkNode(n.Value)
		}
		w.walkNode(n.Body)

	case *ast.SwitchStmt:
		w.pushScope()
		defer w.popScope()
		w.walkNode(n.Init)
		w.walkNode(n.Tag)
		w.walkNode(n.Body)

	case *ast.TypeSwitchStmt:
		w.pushScope()
		defer w.popScope()
		w.walkNode(n.Init)
		w.walkNode(n.Assign)
		w.walkNode(n.Body)

	case *ast.CaseClause:
		w.pushScope()
		defer w.popScope()
		for _, expr := range n.List {
			w.walkNode(expr)
		}
		for _, stmt := range n.Body {
			w.walkNode(stmt)
		}

	case *ast.CommClause:
		w.pushScope()
		defer w.popScope()
		w.walkNode(n.Comm)
		for _, stmt := range n.Body {
			w.walkNode(stmt)
		}

	case *ast.AssignStmt:
		for _, rhs := range n.Rhs {
			w.walkNode(rhs)
		}
		if n.Tok == token.DEFINE {
			for _, lhs := range n.Lhs {
				if id, ok := lhs.(*ast.Ident); ok {
					w.declare(id.Name)
				} else {
					w.walkNode(lhs)
				}
			}
		} else {
			for _, lhs := range n.Lhs {
				w.walkNode(lhs)
			}
		}

	case *ast.GenDecl:
		for _, spec := range n.Specs {
			switch s := spec.(type) {
			case *ast.ValueSpec:
				w.walkNode(s.Type)
				for _, val := range s.Values {
					w.walkNode(val)
				}
				if len(w.scopes) > 1 {
					for _, ident := range s.Names {
						w.declare(ident.Name)
					}
				}
			case *ast.TypeSpec:
				if len(w.scopes) > 1 {
					w.declare(s.Name.Name)
					w.declareType(s.Name.Name, s.Type)
				}
				w.pushScope()
				if s.TypeParams != nil {
					w.declareFields(s.TypeParams)
					w.walkFieldListTypes(s.TypeParams)
				}
				w.walkNode(s.Type)
				w.popScope()
			}
		}

	case *ast.LabeledStmt:
		w.walkNode(n.Stmt)

	case *ast.BranchStmt:
		// Label identifier is not a value/type reference.

	default:
		ast.Inspect(node, func(child ast.Node) bool {
			if child == nil || child == node {
				return true
			}
			w.walkNode(child)
			return false
		})
	}
}

// checkTestFileSeparation parses every Go file in dir and returns convention
// violations on *_test.go files:
//   - *_internal_test.go files must not define any TestAcc* function.
//   - non-*_internal_test.go test files must not define any non-TestAcc* Test*
//     function (except TestMain in provider_test.go).
//   - non-*_internal_test.go test files must not reference helpers (functions,
//     types, vars, or consts) declared in *_internal_test.go files.
func checkTestFileSeparation(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	var allFiles []*ast.File
	var parsed []parsedTestFile
	var violations []string

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}

		file, parseErr := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if parseErr != nil {
			return nil, fmt.Errorf("parse %s: %w", name, parseErr)
		}
		allFiles = append(allFiles, file)

		if !strings.HasSuffix(name, "_test.go") {
			continue
		}

		isInternal := strings.HasSuffix(name, "_internal_test.go")
		parsed = append(parsed, parsedTestFile{
			name:       name,
			pkgName:    file.Name.Name,
			isInternal: isInternal,
			file:       file,
		})

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			fnName := fn.Name.Name
			if !isGoTestFunc(fnName) {
				continue
			}

			isAcc := strings.HasPrefix(fnName, "TestAcc")
			if isInternal {
				if isAcc {
					violations = append(violations, fmt.Sprintf(
						"%s: acceptance test %s must not be in a *_internal_test.go file (move to a *_test.go file)",
						name, fnName,
					))
				}
				continue
			}

			if fnName == "TestMain" && name == "provider_test.go" {
				continue
			}
			if !isAcc {
				violations = append(violations, fmt.Sprintf(
					"%s: unit test %s must be in a *_internal_test.go file",
					name, fnName,
				))
			}
		}
	}

	internalDecls := collectInternalDecls(parsed)
	typesByPkg := collectTopLevelTypes(allFiles)

	for _, pf := range parsed {
		if pf.isInternal {
			continue
		}

		var basePkgDecls map[string]string
		var basePkgTypes map[string]ast.Expr
		var basePkgAliases map[string]bool
		var basePkgDotImported bool
		if basePkg, isExternal := strings.CutSuffix(pf.pkgName, "_test"); isExternal {
			basePkgDecls = internalDecls[basePkg]
			basePkgTypes = typesByPkg[basePkg]
			basePkgAliases, basePkgDotImported = basePackageImports(pf.file, basePkg)
		}

		walker := &internalRefWalker{
			fileName:           pf.name,
			samePkgDecls:       internalDecls[pf.pkgName],
			basePkgDecls:       basePkgDecls,
			samePkgTypes:       typesByPkg[pf.pkgName],
			basePkgTypes:       basePkgTypes,
			basePkgAliases:     basePkgAliases,
			basePkgDotImported: basePkgDotImported,
			seen:               make(map[string]bool),
		}
		walker.walkFile(pf.file)
		violations = append(violations, walker.violations...)
	}

	return violations, nil
}

// TestTestFileSeparation enforces the strict filename boundary between unit
// tests (*_internal_test.go) and acceptance tests (*_test.go) in
// internal/provider/.
func TestTestFileSeparation(t *testing.T) {
	t.Parallel()

	violations, err := checkTestFileSeparation(".")
	if err != nil {
		t.Fatalf("checkTestFileSeparation failed: %v", err)
	}
	if len(violations) > 0 {
		t.Errorf("test file separation violations (%d):\n  %s",
			len(violations), strings.Join(violations, "\n  "))
	}
}

func TestCheckTestFileSeparation_DetectsViolations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "valid separation including local shadowing",
			files: map[string]string{
				"provider_test.go": `package provider_test
import "testing"
func TestMain(m *testing.M) {}
`,
				"foo_resource_test.go": `package provider_test
import (
	"testing"
	"example.com/provider"
)
type helper struct{ internalOnly int }
func (helper) TestMethod() {}
func TestAccFoo_Basic(t *testing.T) {
	// Local variable shadowing an internal_test helper is allowed.
	internalOnly := 1
	_ = helper{internalOnly: internalOnly}
	// Local variable shadowing the imported provider package is allowed.
	provider := struct{ ExportedInternal func() }{}
	_ = provider.ExportedInternal
}
func TestingHelper() {}
`,
				"foo_internal_test.go": `package provider
import "testing"
func ExportedInternal() {}
func TestFoo_Unit(t *testing.T) {}
`,
				"foo_acc_helper_internal_test.go": `package provider_test
import "testing"
func internalOnly() {}
func TestFooHelper(t *testing.T) { internalOnly() }
`,
				"acc_helpers_test.go": `package provider_test
func helperFunc() {}
`,
				"foo.go": `package provider
func TestNotATestFile() {}
`,
			},
			want: nil,
		},
		{
			name: "acceptance test in _internal_test.go",
			files: map[string]string{
				"foo_internal_test.go": `package provider
import "testing"
func TestAccFoo_Bad(t *testing.T) {}
`,
			},
			want: []string{
				"foo_internal_test.go: acceptance test TestAccFoo_Bad must not be in a *_internal_test.go file (move to a *_test.go file)",
			},
		},
		{
			name: "unit-only test in non-internal _test.go",
			files: map[string]string{
				"foo_test.go": `package provider
import "testing"
func TestFoo_Unit(t *testing.T) {}
`,
			},
			want: []string{
				"foo_test.go: unit test TestFoo_Unit must be in a *_internal_test.go file",
			},
		},
		{
			name: "mixed acceptance and unit tests in _test.go",
			files: map[string]string{
				"mixed_test.go": `package provider_test
import "testing"
func TestAccMixed(t *testing.T) {}
func TestMixed_Unit(t *testing.T) {}
`,
			},
			want: []string{
				"mixed_test.go: unit test TestMixed_Unit must be in a *_internal_test.go file",
			},
		},
		{
			name: "TestMain outside provider_test.go",
			files: map[string]string{
				"other_test.go": `package provider_test
import "testing"
func TestMain(m *testing.M) {}
`,
			},
			want: []string{
				"other_test.go: unit test TestMain must be in a *_internal_test.go file",
			},
		},
		{
			name: "same-package acceptance test calling helper in _internal_test.go",
			files: map[string]string{
				"foo_test.go": `package provider_test
import "testing"
func TestAccFoo(t *testing.T) { sharedAccHelper() }
`,
				"foo_internal_test.go": `package provider_test
import "testing"
func sharedAccHelper() {}
func TestSharedAccHelper(t *testing.T) { sharedAccHelper() }
`,
			},
			want: []string{
				"foo_test.go: references helper sharedAccHelper declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
			},
		},
		{
			name: "acceptance helper chain referencing helper in _internal_test.go",
			files: map[string]string{
				"acc_helpers_test.go": `package provider_test
func outerHelper() { innerHelper() }
`,
				"foo_test.go": `package provider_test
import "testing"
func TestAccFoo(t *testing.T) { outerHelper() }
`,
				"foo_internal_test.go": `package provider_test
import "testing"
func innerHelper() {}
func TestInnerHelper(t *testing.T) { innerHelper() }
`,
			},
			want: []string{
				"acc_helpers_test.go: references helper innerHelper declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
			},
		},
		{
			name: "export_test.go referencing helper in package provider _internal_test.go",
			files: map[string]string{
				"export_test.go": `package provider
func ExportedForAcc() { unitOnlyHelper() }
`,
				"foo_internal_test.go": `package provider
import "testing"
func unitOnlyHelper() {}
func TestUnitOnly(t *testing.T) { unitOnlyHelper() }
`,
			},
			want: []string{
				"export_test.go: references helper unitOnlyHelper declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
			},
		},
		{
			name: "cross-package acceptance test calling exported helper in _internal_test.go",
			files: map[string]string{
				"foo_test.go": `package provider_test
import (
	"testing"
	"example.com/provider"
)
func TestAccFoo(t *testing.T) { provider.ExportedHelper() }
`,
				"foo_internal_test.go": `package provider
import "testing"
func ExportedHelper() {}
func TestFoo(t *testing.T) { ExportedHelper() }
`,
			},
			want: []string{
				"foo_test.go: references helper provider.ExportedHelper declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
			},
		},
		{
			name: "dot-import calling exported helper in _internal_test.go",
			files: map[string]string{
				"foo_test.go": `package provider_test
import (
	"testing"
	. "example.com/provider"
)
func TestAccFoo(t *testing.T) {
	ExportedHelper()
	// Local shadowing of a dot-imported helper is still allowed.
	ShadowedExported := 1
	_ = ShadowedExported
}
`,
				"foo_internal_test.go": `package provider
import "testing"
func ExportedHelper() {}
func ShadowedExported() {}
func TestFoo(t *testing.T) { ExportedHelper(); ShadowedExported() }
`,
			},
			want: []string{
				"foo_test.go: references helper ExportedHelper declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
			},
		},
		{
			name: "aliased and default imports shadowing same-package internal helpers are allowed",
			files: map[string]string{
				"foo_test.go": `package provider_test
import (
	helper "strings"
	"fmt"
	"testing"
)
func TestAccFoo(t *testing.T) {
	_ = helper.Contains("abc", "a")
	_ = fmt.Sprintf("ok")
}
`,
				"foo_internal_test.go": `package provider_test
import "testing"
func helper() {}
func fmt() {}
func TestHelper(t *testing.T) { helper(); fmt() }
`,
			},
			want: nil,
		},
		{
			name: "named map, array, slice, alias, and cross-package collection literal keys referencing internal consts",
			files: map[string]string{
				"types.go": `package provider
type prodMap map[string]int
type ProdCounts = prodMap
`,
				"acc_types_test.go": `package provider_test
type sharedCounts map[string]int
`,
				"foo_test.go": `package provider_test
import (
	"testing"
	"example.com/provider"
)
type counts map[string]int
type countsAlias = counts
type table [2]int
type entries []int
func TestAccFoo(t *testing.T) {
	type localMap map[string]int
	_ = counts{internalMapKey: 1}
	_ = countsAlias{internalAliasKey: 2}
	_ = table{internalArrayIdx: 3}
	_ = entries{internalSliceIdx: 4}
	_ = sharedCounts{internalCrossFileKey: 5}
	_ = localMap{internalLocalTypeKey: 6}
	_ = provider.ProdCounts{internalProdTypeKey: 7}
}
`,
				"foo_internal_test.go": `package provider_test
import "testing"
const (
	internalMapKey       = "k"
	internalAliasKey     = "a"
	internalArrayIdx     = 0
	internalSliceIdx     = 1
	internalCrossFileKey = "c"
	internalLocalTypeKey = "l"
	internalProdTypeKey  = "p"
)
func TestConsts(t *testing.T) {
	_, _, _, _, _, _, _ = internalMapKey, internalAliasKey, internalArrayIdx, internalSliceIdx, internalCrossFileKey, internalLocalTypeKey, internalProdTypeKey
}
`,
			},
			want: []string{
				"foo_test.go: references helper internalMapKey declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
				"foo_test.go: references helper internalAliasKey declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
				"foo_test.go: references helper internalArrayIdx declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
				"foo_test.go: references helper internalSliceIdx declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
				"foo_test.go: references helper internalCrossFileKey declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
				"foo_test.go: references helper internalLocalTypeKey declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
				"foo_test.go: references helper internalProdTypeKey declared in foo_internal_test.go (move shared acceptance helpers out of *_internal_test.go)",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			for filename, content := range tc.files {
				if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o600); err != nil {
					t.Fatalf("write %s: %v", filename, err)
				}
			}

			got, err := checkTestFileSeparation(dir)
			if err != nil {
				t.Fatalf("checkTestFileSeparation failed: %v", err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("violations =\n  %v\nwant:\n  %v", got, tc.want)
			}
		})
	}
}
