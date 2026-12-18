package provider

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budgets"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Check only the flat, hand-written provider package. Generated subpackages
// and test helpers don't define provider conventions.
func visitProviderSources(t *testing.T, check func(*token.FileSet, string, *ast.File)) {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("listing provider sources: %v", err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "_gen.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if !ast.IsGenerated(file) {
			check(fset, name, file)
		}
	}
}

func TestValidatorFileNaming(t *testing.T) {
	t.Parallel()
	visitProviderSources(t, func(fset *token.FileSet, name string, file *ast.File) {
		if pos := misplacedValidator(name, file); pos.IsValid() {
			t.Errorf("%s: use a singular <entity>_validator.go or <entity>_<topic>_validator.go filename", fset.Position(pos))
		}
	})
}

func misplacedValidator(name string, file *ast.File) token.Pos {
	if strings.HasSuffix(name, "_validators.go") {
		return file.Pos()
	}
	if strings.HasSuffix(name, "_validator.go") {
		return token.NoPos
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		// ValidateConfig belongs to the resource or data source itself.
		if !ok || fn.Recv == nil {
			continue
		}
		switch fn.Name.Name {
		case "ValidateResource", "ValidateDataSource", "ValidateProvider",
			"ValidateBool", "ValidateDynamic", "ValidateFloat32", "ValidateFloat64",
			"ValidateInt32", "ValidateInt64", "ValidateList", "ValidateMap",
			"ValidateNumber", "ValidateObject", "ValidateSet", "ValidateString":
			return fn.Name.Pos()
		}
	}
	return token.NoPos
}

func TestValidatorFileNamingCases(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		file, method string
		invalid      bool
	}{
		{"thing_validator.go", "ValidateString", false},
		{"thing_topic_validator.go", "ValidateResource", false},
		{"thing_validators.go", "helper", true},
		{"thing.go", "ValidateList", true},
		{"thing_data_source.go", "ValidateDataSource", true},
		{"thing_data_source.go", "ValidateConfig", false},
		{"thing.go", "ValidateResponse", false},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), tc.file, "package provider; func (v V) "+tc.method+"() {}", parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if got := misplacedValidator(tc.file, f).IsValid(); got != tc.invalid {
			t.Errorf("%s, %s: invalid = %t, want %t", tc.file, tc.method, got, tc.invalid)
		}
	}
}

// Singular cases are keyed by data source name. Nested and list types carry
// their own generated package and type name, even for irregular plurals.
func parityTargets(cases map[string]schemaParityCase) map[string]bool {
	covered := make(map[string]bool)
	add := func(target attr.Type) {
		if list, ok := target.(types.ListType); ok {
			target = list.ElemType
		}
		if target != nil {
			typ := reflect.TypeOf(target)
			covered[path.Base(typ.PkgPath())+"."+typ.Name()] = true
		}
	}
	for name, tc := range cases {
		if tc.singular != nil {
			covered["datasource_"+name] = true
		}
		add(tc.items)
		for _, target := range tc.nested {
			add(target)
		}
	}
	return covered
}

func TestGeneratedConversionCoverage(t *testing.T) {
	t.Parallel()
	covered := parityTargets(schemaParityCases(t))
	visitProviderSources(t, func(fset *token.FileSet, _ string, file *ast.File) {
		for pos, target := range conversionTargets(file) {
			if !covered[target] {
				t.Errorf("%s: add schema parity for %s to schemaParityCases (TestDataSourceSchemasMatchResource)", fset.Position(pos), target)
			}
		}
	})
}

// Resolve the destination argument only. The same call often refers to the
// source schema in another argument. Never silently skip an unfamiliar shape.
func conversionTargets(file *ast.File) map[token.Pos]string {
	packages := make(map[string]string)
	for _, imp := range file.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if !strings.Contains(p, "/internal/provider/datasource_") {
			continue
		}
		alias := path.Base(p)
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		packages[alias] = path.Base(p)
	}
	targets := make(map[token.Pos]string)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		// Some lists bind the generated value locally to reuse it for
		// both Type and AttributeTypes (e.g. the users data source).
		locals := make(map[string]ast.Expr)
		for node := range ast.Preorder(fn.Body) {
			switch n := node.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) == 1 && len(n.Rhs) == 1 {
					if id, ok := n.Lhs[0].(*ast.Ident); ok {
						locals[id.Name] = n.Rhs[0]
					}
				}
			case *ast.CallExpr:
				fun := n.Fun
				if index, ok := fun.(*ast.IndexExpr); ok {
					fun = index.X
				}
				id, ok := fun.(*ast.Ident)
				if !ok {
					continue
				}
				switch id.Name {
				case "convertGeneratedModel":
					targets[n.Pos()] = modelDestination(n.Args[2], packages, locals)
				case "convertGeneratedList", "convertGeneratedAttrValue", "convertGeneratedValue":
					// These helpers perform the actual conversion on behalf of
					// their callers. Check the concrete destination at the caller.
					if id.Name == "convertGeneratedValue" && (fn.Name.Name == "convertGeneratedModel" ||
						fn.Name.Name == "convertGeneratedAttrValue" || fn.Name.Name == "convertGeneratedList") {
						continue
					}
					targets[n.Pos()] = generatedDestination(n.Args[2], packages, locals)
				}
			}
		}
	}
	return targets
}

// A model gets its types from the target schema, sometimes via a local
// variable. The v2 adapters wrap that schema in a package-local helper.
func modelDestination(expr ast.Expr, packages map[string]string, locals map[string]ast.Expr) string {
	if id, ok := expr.(*ast.Ident); ok && locals[id.Name] != nil {
		expr = locals[id.Name]
	}
	for node := range ast.Preorder(expr) {
		if sel, ok := node.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && packages[id.Name] != "" {
				return packages[id.Name]
			}
		}
	}
	if len(packages) == 1 {
		for _, pkg := range packages {
			return pkg
		}
	}
	return "unresolved model destination"
}

func generatedDestination(expr ast.Expr, packages map[string]string, locals map[string]ast.Expr) string {
	for node := range ast.Preorder(expr) {
		sel, ok := node.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			continue
		}
		if pkg := packages[id.Name]; pkg != "" {
			name := sel.Sel.Name
			if stem, ok := strings.CutSuffix(name, "Value"); ok {
				name = stem + "Type"
			}
			return pkg + "." + name
		}
		if init, ok := locals[id.Name].(*ast.CompositeLit); ok && sel.Sel.Name == "Type" {
			return generatedDestination(init.Type, packages, nil)
		}
	}
	return "unresolved generated destination"
}

// Exercise the guard independently of the live inventory. A parity case for
// the singular data source must not also acknowledge a list or a nested type.
func TestGeneratedConversionCoverageCases(t *testing.T) {
	t.Parallel()
	const source = `package provider
import (
    src "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budget"
    dst "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budgets"
)
func mapSummary() {
    attrs := schemaAttrTypes(src.BudgetDataSourceSchema(ctx).Attributes)
    convertGeneratedModel(ctx, value, attrs, target)
    convertGeneratedList(ctx, items, dst.BudgetsValue{}.Type(ctx), src.BudgetDataSourceSchema(ctx), mapper)
    convertGeneratedAttrValue[types.List](ctx, values, types.ListType{ElemType: dst.ScopesValue{}.Type(ctx)})
    convertGeneratedValue[dst.NewValue](ctx, tv, dst.NewValue{}.Type(ctx))
}`
	const singular = `package provider
import dst "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budget"
func read() { convertGeneratedModel(ctx, value, attrs, target) }`
	ctx := t.Context()
	cases := map[string]schemaParityCase{"budget": {
		singular: map[string]attr.Type{},
		nested:   map[string]attr.Type{"scopes": types.ListType{ElemType: datasource_budgets.ScopesValue{}.Type(ctx)}},
	}}
	for _, tc := range []struct {
		src  string
		want map[string]bool
	}{
		{singular, map[string]bool{"datasource_budget": true}},
		{source, map[string]bool{
			"datasource_budget":              true,
			"datasource_budgets.BudgetsType": false, // summaries share scopes only
			"datasource_budgets.ScopesType":  true,
			"datasource_budgets.NewType":     false,
		}},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "companion.go", tc.src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		targets := conversionTargets(file)
		if len(targets) != len(tc.want) {
			t.Fatalf("detected %v, want %v", targets, tc.want)
		}
		covered := parityTargets(cases)
		for _, target := range targets {
			if want, ok := tc.want[target]; !ok || covered[target] != want {
				t.Errorf("target %q covered = %t, want %v", target, covered[target], tc.want)
			}
		}
	}
	cases["budget"] = schemaParityCase{items: datasource_budgets.BudgetsValue{}.Type(ctx)}
	if covered := parityTargets(cases); !covered["datasource_budgets.BudgetsType"] || covered["datasource_budget"] || covered["datasource_budgets.ScopesType"] {
		t.Errorf("list-only case covers %v", covered)
	}
	delete(cases, "budget")
	if covered := parityTargets(cases); len(covered) != 0 {
		t.Errorf("deleted budget case still covers %v", covered)
	}
}
