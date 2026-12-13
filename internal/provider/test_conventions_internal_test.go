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

// basePackageImportAliases returns the local identifier(s) under which file
// imports basePkg (for example "provider" when pkgName is "provider_test").
func basePackageImportAliases(file *ast.File, basePkg string) map[string]bool {
	aliases := make(map[string]bool)
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		lastSeg := importPath
		if _, after, ok := strings.CutLast(importPath, "/"); ok {
			lastSeg = after
		}
		if lastSeg != basePkg {
			continue
		}
		if imp.Name != nil {
			if imp.Name.Name != "_" && imp.Name.Name != "." {
				aliases[imp.Name.Name] = true
			}
			continue
		}
		aliases[basePkg] = true
	}
	return aliases
}

// internalRefWalker walks a non-*_internal_test.go AST with lexical scope
// tracking and reports references to symbols declared in *_internal_test.go
// files (same-package or cross-package via the base package import).
type internalRefWalker struct {
	fileName       string
	samePkgDecls   map[string]string
	basePkgDecls   map[string]string
	basePkgAliases map[string]bool
	scopes         []map[string]bool
	seen           map[string]bool
	violations     []string
}

func (w *internalRefWalker) pushScope() {
	w.scopes = append(w.scopes, make(map[string]bool))
}

func (w *internalRefWalker) popScope() {
	w.scopes = w.scopes[:len(w.scopes)-1]
}

func (w *internalRefWalker) declare(name string) {
	if name == "" || name == "_" || len(w.scopes) == 0 {
		return
	}
	w.scopes[len(w.scopes)-1][name] = true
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
		_, isMap := n.Type.(*ast.MapType)
		_, isArray := n.Type.(*ast.ArrayType)
		exprKeys := isMap || isArray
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

// checkTestFileSeparation parses every *_test.go file in dir and returns
// convention violations:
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
	var parsed []parsedTestFile
	var violations []string

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, parseErr := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if parseErr != nil {
			return nil, fmt.Errorf("parse %s: %w", name, parseErr)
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
	for _, pf := range parsed {
		if pf.isInternal {
			continue
		}

		var basePkgDecls map[string]string
		var basePkgAliases map[string]bool
		if basePkg, isExternal := strings.CutSuffix(pf.pkgName, "_test"); isExternal {
			basePkgDecls = internalDecls[basePkg]
			basePkgAliases = basePackageImportAliases(pf.file, basePkg)
		}

		walker := &internalRefWalker{
			fileName:       pf.name,
			samePkgDecls:   internalDecls[pf.pkgName],
			basePkgDecls:   basePkgDecls,
			basePkgAliases: basePkgAliases,
			seen:           make(map[string]bool),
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
