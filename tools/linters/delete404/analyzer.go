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
			checkHandler(pass, cursor.Child(fn.Body), direct)
		}
	}
	return nil, nil
}

func checkHandler(pass *analysis.Pass, body inspector.Cursor, direct bool) {
	// Preserve the direct-method fallback for nonstandard StatusCode checks.
	// A nil entry means this response already has a guard or a checked branch.
	fallback := make(map[httpresponse.Response]*ast.IfStmt)
	body.Inspect([]ast.Node{(*ast.IfStmt)(nil), (*ast.FuncLit)(nil)}, func(c inspector.Cursor) bool {
		if lit, ok := c.Node().(*ast.FuncLit); ok {
			checkHandler(pass, c.Child(lit.Body), direct)
			return false
		}
		stmt := c.Node().(*ast.IfStmt)
		cmp := httpresponse.FindComparison(pass, stmt.Cond)
		if (!direct && !cmp.Shared) || (cmp.Shared && cmp.Op == token.EQL) {
			return true
		}

		// Neither a 412 retry nor an early success return (e.g. < 300)
		// establishes how a direct Delete handles 404. Keep the fallback
		// until we see the response's 404 guard or final error check.
		if !cmp.Shared && (cmp.Var == nil || cmp.Op == token.EQL || rangeReturn(stmt, cmp)) {
			if cmp.Var != nil && returnsOn404(pass, stmt, cmp.Response) {
				fallback[cmp.Response] = nil
			} else if resp, ok := directStatus(pass, stmt.Cond); ok {
				if _, seen := fallback[resp]; !seen {
					fallback[resp] = stmt
				}
			}
			return true
		}
		fallback[cmp.Response] = nil
		if matches404(pass, stmt.Cond, cmp.Response, token.NEQ) ||
			leadingReturn(pass, stmt.Body, cmp.Response) || guarded404(pass, c, cmp.Response) {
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
	for _, stmt := range fallback {
		if stmt != nil {
			pass.Reportf(stmt.Pos(), "Delete method must treat 404 as success (resource already gone)")
		}
	}
}

func rangeReturn(stmt *ast.IfStmt, cmp httpresponse.Comparison) bool {
	if cmp.Op == token.NEQ || len(stmt.Body.List) != 1 {
		return false
	}
	_, ok := stmt.Body.List[0].(*ast.ReturnStmt)
	return ok
}

func directStatus(pass *analysis.Pass, expr ast.Expr) (httpresponse.Response, bool) {
	var resp httpresponse.Response
	var found bool
	ast.Inspect(expr, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok || found {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "StatusCode" {
				resp, found = httpresponse.Status(pass, call), true
			}
		}
		return !found
	})
	return resp, found
}

// A single && term can exclude 404 from an error branch. For a successful
// early return, look for an explicit == 404 among the || terms.
func matches404(pass *analysis.Pass, expr ast.Expr, resp httpresponse.Response, op token.Token) bool {
	bin, ok := ast.Unparen(expr).(*ast.BinaryExpr)
	if !ok {
		return false
	}
	if (op == token.NEQ && bin.Op == token.LAND) || (op == token.EQL && bin.Op == token.LOR) {
		return matches404(pass, bin.X, resp, op) || matches404(pass, bin.Y, resp, op)
	}
	cmp := httpresponse.FindComparison(pass, bin)
	if cmp.Response != resp || cmp.Op != bin.Op {
		return false
	}
	if op == token.EQL && bin.Op != token.EQL {
		return false
	}
	v := pass.TypesInfo.Types[cmp.Value].Value
	if v == nil || v.Kind() != constant.Int {
		return false
	}
	// Evaluate constant bounds in source order, including 400 <= resp.status.
	left, right := constant.MakeInt64(404), v
	if cmp.Value == bin.X {
		left, right = right, left
	}
	return constant.Compare(left, bin.Op, right) == (op == token.EQL)
}

func leadingReturn(pass *analysis.Pass, body *ast.BlockStmt, resp httpresponse.Response) bool {
	if len(body.List) == 0 {
		return false
	}
	guard, ok := body.List[0].(*ast.IfStmt)
	return ok && guard.Init == nil && returnsOn404(pass, guard, resp)
}

// Follow the enclosing if bodies while the same response value is in use.
// A retry assignment in any intervening branch invalidates earlier guards.
func guarded404(pass *analysis.Pass, c inspector.Cursor, resp httpresponse.Response) bool {
	for {
		if init := c.Node().(*ast.IfStmt).Init; init != nil && writesResponse(pass, init, resp) {
			return false
		}
		for prev, ok := c.PrevSibling(); ok; prev, ok = prev.PrevSibling() {
			if stmt, ok := prev.Node().(*ast.IfStmt); ok && returnsOn404(pass, stmt, resp) {
				return true
			}
			if writesResponse(pass, prev.Node(), resp) {
				return false
			}
		}
		body := c.Parent()
		c = body.Parent()
		outer, ok := c.Node().(*ast.IfStmt)
		if !ok || outer.Body != body.Node() {
			return false
		}
		if matches404(pass, outer.Cond, resp, token.NEQ) {
			return true
		}
	}
}

func writesResponse(pass *analysis.Pass, node ast.Node, resp httpresponse.Response) bool {
	writes := func(expr ast.Expr) bool {
		if expr == nil {
			return false
		}
		expr = ast.Unparen(expr)
		if resp.Shared && httpresponse.Status(pass, expr) == resp {
			return true
		}
		id, ok := expr.(*ast.Ident)
		return ok && pass.TypesInfo.Uses[id] == resp.Var
	}
	for n := range ast.Preorder(node) {
		switch stmt := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range stmt.Lhs {
				if writes(lhs) {
					return true
				}
			}
		case *ast.RangeStmt:
			if writes(stmt.Key) || writes(stmt.Value) {
				return true
			}
		case *ast.IncDecStmt:
			if writes(stmt.X) {
				return true
			}
		}
	}
	return false
}

func returnsOn404(pass *analysis.Pass, stmt *ast.IfStmt, resp httpresponse.Response) bool {
	if !matches404(pass, stmt.Cond, resp, token.EQL) || len(stmt.Body.List) == 0 {
		return false
	}
	if _, ok := stmt.Body.List[len(stmt.Body.List)-1].(*ast.ReturnStmt); !ok {
		return false
	}
	// Allow logging before the return. Reject errors added to the accumulator
	// or constructed inline in the returned diagnostics.
	for n := range ast.Preorder(stmt.Body) {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			continue
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			switch sel.Sel.Name {
			case "AddError", "AddAttributeError", "NewErrorDiagnostic", "NewAttributeErrorDiagnostic":
				return false
			}
		}
	}
	return true
}
