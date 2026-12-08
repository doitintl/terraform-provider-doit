// Package configuretype detects the common scaffold bug where a resource's
// Configure method is written for a data source, or the reverse.
//
// Two checks:
//
//   - a string literal "Unexpected Data Source Configure Type" in a resource's
//     Configure method, or "Unexpected Resource Configure Type" in a data
//     source's;
//   - a call of the provider data helper of the other kind: dataSourceClients
//     in a resource's Configure method, resourceClients in a data source's.
//     The helpers (internal/provider/provider_data.go) hold the diagnostic
//     summary, so a copied call reports the wrong kind to the user.
//
// The kind comes from the type of the request parameter (resource. or
// datasource.ConfigureRequest), else from the file name.
package configuretype

import (
	"go/ast"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer is the go/analysis Analyzer for configuretype.
var Analyzer = &analysis.Analyzer{
	Name:     "configuretype",
	Doc:      "Detects resource Configure methods written for a data source (summary string or provider data helper), and the reverse.",
	Run:      run,
	Requires: []*analysis.Analyzer{inspect.Analyzer},
}

func run(pass *analysis.Pass) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	nodeFilter := []ast.Node{(*ast.FuncDecl)(nil)}
	insp.Preorder(nodeFilter, func(n ast.Node) {
		fn := n.(*ast.FuncDecl)
		if fn.Name == nil || fn.Name.Name != "Configure" || fn.Body == nil {
			return
		}
		if fn.Recv == nil || len(fn.Recv.List) == 0 {
			return
		}

		// Determine if this is a resource or data source from the request
		// parameter's package, else from the file name.
		isResource, isDataSource := kindFromRequest(fn.Type)
		if !isResource && !isDataSource {
			pos := pass.Fset.Position(fn.Pos())
			isResource = isResourceFile(pos.Filename)
			isDataSource = isDataSourceFile(pos.Filename)
		}

		if !isResource && !isDataSource {
			return
		}

		// Walk the function body looking for string literals in AddError calls
		// and for calls of the provider data helpers.
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok {
				if ident, ok := call.Fun.(*ast.Ident); ok {
					if isResource && ident.Name == "dataSourceClients" {
						pass.Reportf(ident.Pos(),
							"resource Configure method calls dataSourceClients; should call resourceClients")
					}
					if isDataSource && ident.Name == "resourceClients" {
						pass.Reportf(ident.Pos(),
							"data source Configure method calls resourceClients; should call dataSourceClients")
					}
				}
				return true
			}
			lit, ok := node.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}

			val := lit.Value
			if isResource && strings.Contains(val, "Data Source Configure Type") {
				pass.Reportf(lit.Pos(),
					"resource Configure method uses \"Data Source Configure Type\"; "+
						"should be \"Resource Configure Type\"")
			}
			if isDataSource && strings.Contains(val, "Resource Configure Type") &&
				!strings.Contains(val, "Data Source") {
				pass.Reportf(lit.Pos(),
					"data source Configure method uses \"Resource Configure Type\"; "+
						"should be \"Data Source Configure Type\"")
			}

			return true
		})
	})

	return nil, nil
}

// kindFromRequest reports whether fn's parameters include a
// resource.ConfigureRequest or a datasource.ConfigureRequest.
func kindFromRequest(fn *ast.FuncType) (isResource, isDataSource bool) {
	if fn.Params == nil {
		return false, false
	}
	for _, field := range fn.Params.List {
		sel, ok := field.Type.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "ConfigureRequest" {
			continue
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok {
			continue
		}
		switch pkg.Name {
		case "resource":
			return true, false
		case "datasource":
			return false, true
		}
	}
	return false, false
}

// isResourceFile checks if a filename matches the resource naming pattern.
// Resources are *_resource.go but NOT *_data_source.go.
func isResourceFile(filename string) bool {
	if len(filename) < 12 {
		return false
	}
	return strings.HasSuffix(filename, "_resource.go")
}

// isDataSourceFile checks if a filename matches the data source naming pattern.
func isDataSourceFile(filename string) bool {
	return strings.HasSuffix(filename, "_data_source.go")
}
