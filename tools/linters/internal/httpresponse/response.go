// Package httpresponse recognizes HTTP response checks shared by delete404 and errformat.
package httpresponse

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// Response identifies the variable being checked, including across shadowing.
type Response struct {
	Var    *types.Var
	Shared bool // the provider's etagDeleteResponse
}

// SharedType returns the package's ETag DELETE response type, if declared.
func SharedType(pass *analysis.Pass) types.Type {
	if obj, ok := pass.Pkg.Scope().Lookup("etagDeleteResponse").(*types.TypeName); ok {
		return obj.Type()
	}
	return nil
}

// Status returns the response accessed by x.StatusCode() or x.status.
func Status(pass *analysis.Pass, expr ast.Expr) Response {
	var sel *ast.SelectorExpr
	var shared bool
	switch e := ast.Unparen(expr).(type) {
	case *ast.CallExpr:
		sel, _ = e.Fun.(*ast.SelectorExpr)
		if sel == nil || sel.Sel.Name != "StatusCode" || len(e.Args) != 0 {
			return Response{}
		}
	case *ast.SelectorExpr:
		if e.Sel.Name != "status" {
			return Response{}
		}
		// Only the package's shared DELETE type gives lowercase fields HTTP semantics.
		if t := SharedType(pass); t == nil || !types.Identical(pass.TypesInfo.TypeOf(e.X), t) {
			return Response{}
		}
		sel, shared = e, true
	default:
		return Response{}
	}
	id, ok := ast.Unparen(sel.X).(*ast.Ident)
	if !ok {
		return Response{}
	}
	v, _ := pass.TypesInfo.Uses[id].(*types.Var)
	return Response{Var: v, Shared: shared}
}

// Comparison describes a status comparison with the status on either side.
type Comparison struct {
	Response
	Op    token.Token
	Value ast.Expr
}

// FindComparison returns the first status comparison in a compound condition.
func FindComparison(pass *analysis.Pass, expr ast.Expr) Comparison {
	bin, ok := ast.Unparen(expr).(*ast.BinaryExpr)
	if !ok {
		return Comparison{}
	}
	switch bin.Op {
	case token.LAND, token.LOR:
		if left := FindComparison(pass, bin.X); left.Var != nil {
			return left
		}
		return FindComparison(pass, bin.Y)
	case token.NEQ, token.EQL, token.GTR, token.GEQ, token.LSS, token.LEQ:
		if r := Status(pass, bin.X); r.Var != nil {
			return Comparison{r, bin.Op, bin.Y}
		}
		if r := Status(pass, bin.Y); r.Var != nil {
			return Comparison{r, bin.Op, bin.X}
		}
	}
	return Comparison{}
}
