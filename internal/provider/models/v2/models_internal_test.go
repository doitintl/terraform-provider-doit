package modelsv2

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Each list operation overrides the description of the shared Filter parameter.
// A loader that mutates the referenced parameter gives every client the same
// filter keys and example, even though each endpoint accepts different keys.
func TestListFilterDescriptions(t *testing.T) {
	spec, err := os.ReadFile("../../../../OpenAPI/openapi_spec_v2_processed.yml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]struct {
			Get struct {
				OperationID string `yaml:"operationId"`
				Parameters  []struct {
					Ref         string `yaml:"$ref"`
					Description string
				}
			}
		}
	}
	if err = yaml.Unmarshal(spec, &doc); err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "models_gen.go", nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}

	filters := map[string]string{}
	for typ := range ast.Preorder(file) {
		decl, ok := typ.(*ast.TypeSpec)
		if !ok {
			continue
		}
		st, ok := decl.Type.(*ast.StructType)
		if !ok {
			continue
		}
		for _, f := range st.Fields.List {
			if len(f.Names) == 1 && f.Names[0].Name == "Filter" {
				filters[strings.ToLower(decl.Name.Name)] = strings.TrimPrefix(f.Doc.Text(), "Filter ")
			}
		}
	}

	checked := map[string]bool{}
	for path, route := range doc.Paths {
		op := route.Get
		for _, param := range op.Parameters {
			if param.Ref != "#/components/parameters/Filter" || param.Description == "" {
				continue
			}
			name := strings.ToLower(op.OperationID + "Params")
			got := strings.Join(strings.Fields(filters[name]), " ")
			want := strings.Join(strings.Fields(param.Description), " ")
			if got != want {
				t.Errorf("GET %s: generated Filter documents %q, want %q", path, got, want)
			}
			checked[op.OperationID] = true
		}
	}
	if !checked["listDatahubWarehouseIntegrations"] || len(checked) < 2 {
		t.Fatal("expected warehouse integrations and another operation sharing the Filter parameter")
	}
}
