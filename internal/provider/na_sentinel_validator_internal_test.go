package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// The two validators read different scope paths. Exercise each through its
// resource schema so a warning on the wrong nested attribute fails the test.
func TestScopeSentinelWarnings(t *testing.T) {
	for _, site := range []struct {
		name      string
		resource  resource.Resource
		validator resource.ConfigValidator
		config    string
		scopes    path.Path
	}{
		{"alert", NewAlertResource(), alertScopeNAValidator{}, `{"config":{"scopes":%s}}`, path.Root("config").AtName("scopes")},
		{"budget", NewBudgetResource(), budgetScopeNAValidator{}, `{"scopes":%s}`, path.Root("scopes")},
	} {
		for _, tc := range []struct {
			name, scopes string
			warn         bool
		}{
			{"omitted", "null", false},
			{"empty", "[]", false},
			{"omitted values", `[{"id":"service_description","type":"fixed","mode":"is","include_null":true}]`, false},
			{"empty values", `[{"id":"service_description","type":"fixed","mode":"is","values":[]}]`, false},
			{"second scope", `[{"id":"country","type":"fixed","mode":"is","values":["JP"]},{"id":"service_description","type":"fixed","mode":"is","values":["Compute","[Service N/A]"]}]`, true},
		} {
			t.Run(site.name+"/"+tc.name, func(t *testing.T) {
				ctx := t.Context()
				schema := resourceSchemaForTest(ctx, site.resource)
				raw, err := tfprotov6.DynamicValue{JSON: []byte(fmt.Sprintf(site.config, tc.scopes))}.Unmarshal(schema.Type().TerraformType(ctx))
				if err != nil {
					t.Fatal(err)
				}
				var resp resource.ValidateConfigResponse
				site.validator.ValidateResource(ctx, resource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: raw}}, &resp)
				if !tc.warn {
					if len(resp.Diagnostics) != 0 {
						t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
					}
					return
				}
				if len(resp.Diagnostics) != 1 {
					t.Fatalf("expected one warning, got %v", resp.Diagnostics)
				}
				got, ok := resp.Diagnostics[0].(diag.DiagnosticWithPath)
				want := site.scopes.AtListIndex(1).AtName("values")
				if !ok || got.Severity() != diag.SeverityWarning || got.Summary() != "Deprecated Value Syntax" || !got.Path().Equal(want) {
					t.Errorf("expected deprecated syntax warning at %s, got %v", want, resp.Diagnostics)
				}
			})
		}
	}
}
