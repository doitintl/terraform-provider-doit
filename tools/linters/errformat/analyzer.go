// Package errformat ensures generic HTTP errors include the checked response's
// status and body. Specific statuses (==), lookup misses and transport failures
// may use semantic messages.
package errformat

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/doitintl/terraform-provider-doit/tools/linters/internal/httpresponse"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer is the go/analysis Analyzer for errformat.
var Analyzer = &analysis.Analyzer{
	Name:     "errformat",
	Doc:      "Ensures generic HTTP errors include status and body for direct and shared responses.",
	Run:      run,
	Requires: []*analysis.Analyzer{inspect.Analyzer},
}

func run(pass *analysis.Pass) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	for cursor := range insp.Root().Preorder((*ast.CallExpr)(nil)) {
		call := cursor.Node().(*ast.CallExpr)
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "AddError" || len(call.Args) < 2 {
			continue
		}
		if cmp := enclosingStatus(pass, cursor); cmp.Var != nil && cmp.Op != token.EQL {
			checkAddErrorArgs(pass, call, cmp.Response)
		}
	}
	return nil, nil
}

// The nearest status condition whose then-branch contains the call wins.
// A specific status overrides an outer generic check, even for the same response.
func enclosingStatus(pass *analysis.Pass, call inspector.Cursor) httpresponse.Comparison {
	for parent := range call.Enclosing((*ast.IfStmt)(nil), (*ast.FuncLit)(nil)) {
		stmt, ok := parent.Node().(*ast.IfStmt)
		if !ok {
			break // A callback does not inherit its caller's status condition.
		}
		if !parent.Child(stmt.Body).Contains(call) {
			continue
		}
		if transportError(pass, stmt.Cond) {
			break
		}
		if cmp := httpresponse.FindComparison(pass, stmt.Cond); cmp.Var != nil {
			return cmp
		}
	}
	return httpresponse.Comparison{}
}

// A retry can fail before it has a response. Only an error value checked
// against nil interrupts the enclosing status check, not e.g. resp.body != nil.
func transportError(pass *analysis.Pass, cond ast.Expr) bool {
	bin, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || bin.Op != token.NEQ {
		return false
	}
	value, other := bin.X, bin.Y
	if pass.TypesInfo.Types[value].IsNil() {
		value, other = other, value
	}
	return pass.TypesInfo.Types[other].IsNil() &&
		types.Identical(pass.TypesInfo.TypeOf(value), types.Universe.Lookup("error").Type())
}

func checkAddErrorArgs(pass *analysis.Pass, call *ast.CallExpr, resp httpresponse.Response) {
	status, body := "StatusCode()", "Body"
	if resp.Shared {
		status, body = "status", "body"
	}

	// Only the detail argument counts, including references inside formatters.
	var hasStatus, hasBody bool
	for n := range ast.Preorder(call.Args[1]) {
		if expr, ok := n.(ast.Expr); ok && httpresponse.Status(pass, expr) == resp {
			hasStatus = true
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == body {
			id, ok := ast.Unparen(sel.X).(*ast.Ident)
			if ok && pass.TypesInfo.Uses[id] == resp.Var {
				hasBody = true
			}
		}
	}

	name := resp.Var.Name()
	switch {
	case !hasStatus && !hasBody:
		pass.Reportf(call.Pos(), "HTTP error message must include both %s.%s and %s.%s (include both status code and body)", name, status, name, body)
	case !hasStatus:
		pass.Reportf(call.Pos(), "HTTP error message includes body but is missing %s.%s (include both status code and body)", name, status)
	case !hasBody:
		pass.Reportf(call.Pos(), "HTTP error message includes status but is missing %s.%s (include both status code and body)", name, body)
	}
}
