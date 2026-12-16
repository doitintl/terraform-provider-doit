// Package delete404 ensures direct Delete methods and shared ETag DELETE
// handling treat HTTP 404 as success. The resource is already gone.
package delete404

import (
	"go/ast"
	"go/constant"
	"go/token"

	"github.com/doitintl/terraform-provider-doit/tools/linters/internal/httpresponse"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer is the go/analysis Analyzer for delete404.
var Analyzer = &analysis.Analyzer{
	Name:     "delete404",
	Doc:      "Ensures direct and shared DELETE handlers treat HTTP 404 as success (resource already gone).",
	Run:      run,
	Requires: []*analysis.Analyzer{inspect.Analyzer},
}

func run(pass *analysis.Pass) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	hasShared := httpresponse.SharedType(pass) != nil
	for cursor := range insp.Root().Preorder((*ast.FuncDecl)(nil)) {
		fn := cursor.Node().(*ast.FuncDecl)
		direct := fn.Recv != nil && fn.Name.Name == "Delete"
		if fn.Body != nil && (direct || hasShared) {
			checkHandler(pass, cursor, direct)
		}
	}
	return nil, nil
}

func checkHandler(pass *analysis.Pass, fn inspector.Cursor, direct bool) {
	// Keep the original direct-method check for nonstandard conditions such
	// as StatusCode() >= 400, even when there's no generic != branch.
	var first *ast.IfStmt
	var directHandled bool
	fn.Inspect([]ast.Node{(*ast.IfStmt)(nil), (*ast.FuncLit)(nil)}, func(c inspector.Cursor) bool {
		stmt, ok := c.Node().(*ast.IfStmt)
		if !ok {
			return false // callbacks run separately from the handler
		}
		if direct && first == nil && containsStatusCodeCall(stmt.Cond) {
			first = stmt
		}
		cmp := httpresponse.FindComparison(pass, stmt.Cond)
		if cmp.Var == nil || (!direct && !cmp.Shared) {
			return true
		}
		if !cmp.Shared && (cmp.Op == token.NEQ || returnsOn404(pass, stmt, cmp.Response)) {
			directHandled = true
		}
		if cmp.Op != token.NEQ {
			return true
		}
		if matches404(pass, stmt.Cond, cmp.Response, token.NEQ) || earlierReturn(pass, c, cmp.Response) {
			return true
		}

		if cmp.Shared {
			pass.Reportf(stmt.Pos(), "Shared DELETE handler must treat 404 as success (resource already gone); "+
				"add '&& %s.status != http.StatusNotFound' to the error condition", cmp.Var.Name())
		} else {
			pass.Reportf(stmt.Pos(), "Delete method must treat 404 as success (resource already gone); "+
				"add '&& %s.StatusCode() != 404' to the error condition", cmp.Var.Name())
		}
		return true
	})
	if first != nil && !directHandled {
		pass.Reportf(first.Pos(), "Delete method must treat 404 as success (resource already gone)")
	}
}

func containsStatusCodeCall(expr ast.Expr) bool {
	for n := range ast.Preorder(expr) {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "StatusCode" {
				return true
			}
		}
	}
	return false
}

// For an error branch, look for "!= 404" among && terms. For an early
// success return, look for "== 404" among || terms.
func matches404(pass *analysis.Pass, expr ast.Expr, resp httpresponse.Response, op token.Token) bool {
	bin, ok := ast.Unparen(expr).(*ast.BinaryExpr)
	if !ok {
		return false
	}
	if (op == token.NEQ && bin.Op == token.LAND) || (op == token.EQL && bin.Op == token.LOR) {
		return matches404(pass, bin.X, resp, op) || matches404(pass, bin.Y, resp, op)
	}
	if bin.Op != op {
		return false
	}
	cmp := httpresponse.FindComparison(pass, bin)
	if cmp.Response != resp {
		return false
	}
	v := pass.TypesInfo.Types[cmp.Value].Value
	return v != nil && v.Kind() == constant.Int && constant.Compare(v, token.EQL, constant.MakeInt64(404))
}

// A guard in another branch or after the error check can't protect it.
func earlierReturn(pass *analysis.Pass, c inspector.Cursor, resp httpresponse.Response) bool {
	for prev, ok := c.PrevSibling(); ok; prev, ok = prev.PrevSibling() {
		if stmt, ok := prev.Node().(*ast.IfStmt); ok && returnsOn404(pass, stmt, resp) {
			return true
		}
	}
	return false
}

func returnsOn404(pass *analysis.Pass, stmt *ast.IfStmt, resp httpresponse.Response) bool {
	if len(stmt.Body.List) != 1 {
		return false
	}
	_, returns := stmt.Body.List[0].(*ast.ReturnStmt)
	return returns && matches404(pass, stmt.Cond, resp, token.EQL)
}
