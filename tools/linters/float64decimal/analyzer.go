// Package float64decimal flags the framework constructors that build a Float64
// from a Go float64, in provider code.
//
// types.Float64Value, types.Float64PointerValue and their basetypes
// counterparts keep the binary float64, and so do types.ListValueFrom,
// SetValueFrom and MapValueFrom with a Float64 element type. Terraform holds a
// number literal (and the state file a number) as a 512-bit decimal, and the
// framework compares Float64 values at full precision: 0.3 from Read is not the
// 0.3 of a configuration. The plan that imports a resource then marks every
// omitted Optional+Computed attribute unknown and shows an update.
//
// Map API floats with float64Decimal, float64DecimalPointer and
// float64DecimalList (internal/provider/float64_decimal.go) instead.
package float64decimal

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer is the go/analysis Analyzer for float64decimal.
var Analyzer = &analysis.Analyzer{
	Name:     "float64decimal",
	Doc:      "Flags Float64 constructors that keep the binary float64; use the float64Decimal helpers.",
	Run:      run,
	Requires: []*analysis.Analyzer{inspect.Analyzer},
}

const (
	typesPkg     = "github.com/hashicorp/terraform-plugin-framework/types"
	basetypesPkg = "github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// scalarConstructors maps package path and function name to the helper that
// replaces it.
var scalarConstructors = map[string]map[string]string{
	typesPkg: {
		"Float64Value":        "float64Decimal",
		"Float64PointerValue": "float64DecimalPointer",
	},
	basetypesPkg: {
		"NewFloat64Value":        "float64Decimal",
		"NewFloat64PointerValue": "float64DecimalPointer",
	},
}

// collectionConstructors maps package path to the From constructors whose
// element type is their second argument (after the context).
var collectionConstructors = map[string]map[string]bool{
	typesPkg: {
		"ListValueFrom": true,
		"SetValueFrom":  true,
		"MapValueFrom":  true,
	},
	basetypesPkg: {
		"NewListValueFrom": true,
		"NewSetValueFrom":  true,
		"NewMapValueFrom":  true,
	},
}

func run(pass *analysis.Pass) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	insp.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
		call := n.(*ast.CallExpr)
		fn := calledFunc(pass, call)
		if fn == nil || fn.Pkg() == nil {
			return
		}
		pkg, name := fn.Pkg().Path(), fn.Name()

		if helper, ok := scalarConstructors[pkg][name]; ok {
			pass.Reportf(call.Pos(),
				"%s keeps the binary float64, which differs from the decimal Terraform holds for the same literal; use %s",
				name, helper)
			return
		}

		if collectionConstructors[pkg][name] && len(call.Args) >= 2 && isFloat64Type(pass.TypesInfo.TypeOf(call.Args[1])) {
			pass.Reportf(call.Pos(),
				"%s with a Float64 element type keeps the binary float64 of each element; use float64DecimalList or build the elements with float64Decimal",
				name)
		}
	})

	return nil, nil
}

// calledFunc returns the package-level function a call invokes, or nil.
func calledFunc(pass *analysis.Pass, call *ast.CallExpr) *types.Func {
	var ident *ast.Ident
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		ident = fun
	case *ast.SelectorExpr:
		ident = fun.Sel
	default:
		return nil
	}
	fn, ok := pass.TypesInfo.Uses[ident].(*types.Func)
	if !ok {
		return nil
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		return nil
	}
	return fn
}

// isFloat64Type reports whether t is basetypes.Float64Type, the type of
// types.Float64Type.
func isFloat64Type(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == basetypesPkg && obj.Name() == "Float64Type"
}
