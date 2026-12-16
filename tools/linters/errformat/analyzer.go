// Package errformat ensures generic HTTP errors include the checked response's
// status and body. Specific statuses (==), lookup misses and transport failures
// may use semantic messages.
package errformat

import (
	"go/ast"
	"go/token"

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
	insp.Preorder([]ast.Node{(*ast.IfStmt)(nil)}, func(n ast.Node) {
		stmt := n.(*ast.IfStmt)
		cmp := httpresponse.FindComparison(pass, stmt.Cond)
		if cmp.Op != token.NEQ {
			return
		}
		ast.Inspect(stmt.Body, func(n ast.Node) bool {
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "AddError" {
				checkAddErrorArgs(pass, call, cmp.Response)
			}
			return true
		})
	})
	return nil, nil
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
