// Package testseparation enforces strict separation between unit tests
// (*_internal_test.go) and acceptance tests (*_test.go):
//
//   - *_internal_test.go files must not define TestAcc* functions, init(), or
//     methods on non-internal receiver types (exported methods in package foo;
//     any method in package foo_test) that could alter interface satisfaction.
//   - TestMain may be defined only in provider_test.go.
//   - Non-*_internal_test.go *_test.go files must not define non-TestAcc* Test*
//     functions (except TestMain in provider_test.go).
//   - Non-*_internal_test.go *_test.go files must not reference any declaration
//     (func, method, type, var, const) defined in a *_internal_test.go file,
//     whether in the same package or imported across package foo -> foo_test.
package testseparation

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
)

// internalTestDeclFact marks an exported object declared in a *_internal_test.go
// file so external test packages (package foo_test) can detect cross-package
// references to it.
type internalTestDeclFact struct {
	File string
}

func (*internalTestDeclFact) AFact() {}

func (f *internalTestDeclFact) String() string {
	return "internal_test:" + f.File
}

// Analyzer is the go/analysis Analyzer for testseparation.
var Analyzer = &analysis.Analyzer{
	Name:      "testseparation",
	Doc:       "Enforces strict _internal_test.go (unit) vs _test.go (acceptance) separation, including helper references.",
	Run:       run,
	FactTypes: []analysis.Fact{new(internalTestDeclFact)},
}

func run(pass *analysis.Pass) (any, error) {
	exportInternalTestFacts(pass)

	for _, file := range pass.Files {
		tf := pass.Fset.File(file.Pos())
		if tf == nil {
			continue
		}
		base := filepath.Base(tf.Name())
		if !strings.HasSuffix(base, "_test.go") {
			continue
		}

		isInternal := strings.HasSuffix(base, "_internal_test.go")
		checkTopLevelFuncs(pass, file, base, isInternal)
		if isInternal {
			checkInternalMethodDecls(pass, file)
		} else {
			checkInternalReferences(pass, file)
		}
	}

	return nil, nil
}

// exportInternalTestFacts exports an object fact for every exported
// package-level symbol or method declared in a *_internal_test.go file so that
// an external test package (package foo_test) importing this package sees them.
func exportInternalTestFacts(pass *analysis.Pass) {
	if pass.TypesInfo == nil || strings.HasSuffix(pass.Pkg.Name(), "_test") {
		return
	}
	exported := make(map[types.Object]bool)
	for _, obj := range pass.TypesInfo.Defs {
		if obj == nil || exported[obj] || obj.Pkg() != pass.Pkg || !isExportableFactObj(obj) {
			continue
		}
		defFile := pass.Fset.File(obj.Pos())
		if defFile == nil {
			continue
		}
		defBase := filepath.Base(defFile.Name())
		if !strings.HasSuffix(defBase, "_internal_test.go") {
			continue
		}
		exported[obj] = true
		pass.ExportObjectFact(obj, &internalTestDeclFact{File: defBase})
	}
}

func isExportableFactObj(obj types.Object) bool {
	if !obj.Exported() {
		return false
	}
	if obj.Parent() == obj.Pkg().Scope() {
		return true
	}
	if fn, ok := obj.(*types.Func); ok {
		if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
			return true
		}
	}
	return false
}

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

func checkTopLevelFuncs(pass *analysis.Pass, file *ast.File, base string, isInternal bool) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		fnName := fn.Name.Name
		if isInternal && fnName == "init" {
			pass.Reportf(fn.Name.Pos(), "init() must not be defined in a *_internal_test.go file")
			continue
		}
		if !isGoTestFunc(fnName) {
			continue
		}

		if fnName == "TestMain" {
			if base != "provider_test.go" {
				pass.Reportf(fn.Name.Pos(), "TestMain must be defined only in provider_test.go")
			}
			continue
		}

		isAcc := strings.HasPrefix(fnName, "TestAcc")
		if isInternal {
			if isAcc {
				pass.Reportf(fn.Name.Pos(),
					"acceptance test %s must not be in a *_internal_test.go file (move to a *_test.go file)",
					fnName)
			}
			continue
		}

		if !isAcc {
			pass.Reportf(fn.Name.Pos(),
				"unit test %s must be in a *_internal_test.go file",
				fnName)
		}
	}
}

// checkInternalMethodDecls flags methods declared in *_internal_test.go on
// receiver types defined outside *_internal_test.go when those methods could
// satisfy interfaces observed by production code or acceptance tests (any
// exported method, or any method in an external *_test package).
func checkInternalMethodDecls(pass *analysis.Pass, file *ast.File) {
	if pass.TypesInfo == nil {
		return
	}
	isExternalTestPkg := strings.HasSuffix(pass.Pkg.Name(), "_test")

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil {
			continue
		}
		obj, ok := pass.TypesInfo.Defs[fn.Name].(*types.Func)
		if !ok {
			continue
		}
		if !obj.Exported() && !isExternalTestPkg {
			continue
		}
		sig, ok := obj.Type().(*types.Signature)
		if !ok || sig.Recv() == nil {
			continue
		}
		recvType := sig.Recv().Type()
		if ptr, ok := recvType.(*types.Pointer); ok {
			recvType = ptr.Elem()
		}
		named, ok := recvType.(*types.Named)
		if !ok {
			continue
		}
		recvObj := named.Obj()
		if recvObj == nil || recvObj.Pos() == token.NoPos {
			continue
		}
		recvFile := pass.Fset.File(recvObj.Pos())
		if recvFile == nil {
			continue
		}
		if !strings.HasSuffix(filepath.Base(recvFile.Name()), "_internal_test.go") {
			pass.Reportf(fn.Name.Pos(),
				"method %s on non-internal type %s must not be defined in a *_internal_test.go file",
				fn.Name.Name, recvObj.Name())
		}
	}
}

func checkInternalReferences(pass *analysis.Pass, file *ast.File) {
	if pass.TypesInfo == nil {
		return
	}
	ast.Inspect(file, func(n ast.Node) bool {
		ident, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		obj := pass.TypesInfo.Uses[ident]
		if obj == nil {
			return true
		}
		if defBase := internalDeclFile(pass, obj); defBase != "" {
			pass.Reportf(ident.Pos(),
				"references %s declared in %s (move shared acceptance helpers out of *_internal_test.go)",
				obj.Name(), defBase)
		}
		return true
	})
}

// internalDeclFile returns the basename of the *_internal_test.go file where
// obj was declared, or "" if obj was not declared in a *_internal_test.go file.
func internalDeclFile(pass *analysis.Pass, obj types.Object) string {
	// Same-package reference: obj.Pos() resolves directly in pass.Fset.
	if obj.Pkg() == pass.Pkg && obj.Pos() != token.NoPos {
		if defFile := pass.Fset.File(obj.Pos()); defFile != nil {
			defBase := filepath.Base(defFile.Name())
			if strings.HasSuffix(defBase, "_internal_test.go") {
				return defBase
			}
		}
		return ""
	}

	// Cross-package reference (e.g. package provider_test -> package provider):
	// look up the exported fact attached when the base package was analyzed.
	var fact internalTestDeclFact
	if pass.ImportObjectFact(obj, &fact) {
		return fact.File
	}
	return ""
}
