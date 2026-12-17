package provider

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_allocation"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_allocation"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/oapi-codegen/nullable"
)

func TestAllocationDataSource_ChildDetails(t *testing.T) {
	t.Parallel()
	const group = `{"id":"group","allocationType":"group","rules":[
        {"id":"child","name":"from group"},
        {"id":"complete","formula":"","components":[],"validityPeriods":null,"valueExtraction":null}
    ]}`
	// The child's description fills the one the group rule leaves out, while
	// the group's name wins. The component type reads back in the current
	// spelling whichever spelling the API returns.
	child := func(componentType string) string {
		return `{
        "name":"from child","description":"child only",
        "rule":{
            "formula":"A",
            "components":[{"type":"` + componentType + `","key":"k","values":["v"]}],
            "validityPeriods":[{"startDate":"2026-01-01"}],
            "valueExtraction":{"sources":[{"key":"k","type":"label"}]}
        }
    }`
	}
	for _, tt := range []struct {
		name      string
		status    int
		body      string
		wantError string
	}{
		{"fill missing fields, API attribution", http.StatusOK, child("attribution"), ""},
		{"fill missing fields, API allocation_rule", http.StatusOK, child("allocation_rule"), ""},
		{"missing child", http.StatusNotFound, `{"error":"not found"}`, "status: 404"},
		{"server error", http.StatusInternalServerError, `{"message":"boom"}`, "500"},
		{"malformed extraction", http.StatusOK, `{"rule":{"formula":"A","components":[],"valueExtraction":{"sources":"invalid-not-an-array"}}}`, "cannot unmarshal"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/analytics/v1/allocations/group":
					writeJSON(w, http.StatusOK, group)
				case "/analytics/v1/allocations/child":
					calls.Add(1)
					writeJSON(w, tt.status, tt.body)
				default:
					t.Errorf("unexpected request: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			ctx := t.Context()
			state, diags := readTestDataSource(t, NewAllocationDataSource(), server, map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "group")})
			// Only "child" is read: "complete" has every rule detail in the group
			// response, and a missing description alone does not trigger a read.
			if calls.Load() != 1 {
				t.Fatalf("child GETs = %d, want 1", calls.Load())
			}
			if tt.wantError != "" {
				if !diags.HasError() || diags.Errors()[0].Summary() != "Error Reading Allocation Rule Details" || !strings.Contains(diags.Errors()[0].Detail(), tt.wantError) || !state.Raw.IsNull() {
					t.Fatalf("want child error containing %q with no state, got %v, %s", tt.wantError, diags, state.Raw)
				}
				return
			}
			requireNoDiags(t, "read", diags)
			var data allocationDataSourceModel
			requireNoDiags(t, "state", state.Get(ctx, &data))
			var rules []datasource_allocation.RulesValue
			requireNoDiags(t, "rules", data.Rules.ElementsAs(ctx, &rules, false))
			if len(rules) != 2 || rules[0].Action.ValueString() != "select" || rules[0].Formula.ValueString() != "A" || rules[0].Name.ValueString() != "from group" ||
				rules[0].Description.ValueString() != "child only" || !rules[1].Description.IsNull() || !rules[1].Formula.Equal(types.StringValue("")) || !rules[1].ValueExtraction.IsNull() {
				t.Fatalf("unexpected rules: %s", data.Rules)
			}
			var periods []datasource_allocation.ValidityPeriodsValue
			requireNoDiags(t, "periods", rules[0].ValidityPeriods.ElementsAs(ctx, &periods, false))
			if len(periods) != 1 || periods[0].StartDate.ValueString() != "2026-01-01" {
				t.Errorf("periods = %s", rules[0].ValidityPeriods)
			}
			var sources []datasource_allocation.SourcesValue
			requireNoDiags(t, "sources", rules[0].ValueExtraction.Sources.ElementsAs(ctx, &sources, false))
			if len(sources) != 1 || sources[0].Key.ValueString() != "k" || !sources[0].Providers.Equal(testStrings(t)) {
				t.Errorf("sources = %s", rules[0].ValueExtraction.Sources)
			}
			var components []datasource_allocation.ComponentsValue
			requireNoDiags(t, "components", rules[0].Components.ElementsAs(ctx, &components, false))
			if len(components) != 1 || components[0].ComponentsType.ValueString() != "allocation_rule" || !components[0].IncludeNull.IsNull() ||
				!components[0].CaseInsensitive.IsNull() || !components[0].Inverse.IsNull() || !components[0].Values.Equal(testStrings(t, "v")) {
				t.Errorf("components = %s", rules[0].Components)
			}
		})
	}
}

func TestAllocationDataSource_SingleRuleEmptyLists(t *testing.T) {
	ctx := t.Context()

	ve := models.AllocationValueExtraction{
		Sources: []models.AllocationValueExtractionSource{
			{
				Key:       "label-key",
				Type:      models.AllocationValueExtractionSourceTypeLabel,
				Providers: nullable.NewNullNullable[[]string](),
			},
		},
	}

	var data allocationDataSourceModel
	readDataSourceFixture(t, NewAllocationDataSource(), "single", &models.Allocation{
		Id: new("single"), Rule: valueToNullable(models.AllocationRule{Formula: "A", ValueExtraction: valueToNullable(ve)}),
	}, &data)
	if !data.FolderId.IsNull() {
		t.Errorf("folder_id = %s, want null", data.FolderId)
	}
	for name, list := range map[string]types.List{"rules": data.Rules, "splits": data.Splits, "components": data.Rule.Components, "periods": data.Rule.ValidityPeriods} {
		if list.IsNull() || list.IsUnknown() || len(list.Elements()) != 0 {
			t.Errorf("%s = %s, want []", name, list)
		}
	}

	var sources []datasource_allocation.SourcesValue
	diags := data.Rule.ValueExtraction.Sources.ElementsAs(ctx, &sources, false)
	if diags.HasError() {
		t.Fatalf("failed to unpack sources: %v", diags)
	}
	if len(sources) != 1 {
		t.Fatalf("expected 1 source, got %d", len(sources))
	}
	if sources[0].Providers.IsNull() {
		t.Fatalf("expected non-null providers list for empty/null API providers, got null")
	}
	if len(sources[0].Providers.Elements()) != 0 {
		t.Fatalf("expected empty providers list (length 0), got %d elements", len(sources[0].Providers.Elements()))
	}
}

func TestAllocationDataSource_Splits(t *testing.T) {
	ctx := t.Context()
	apiSplits := splitTestAPISplits()
	empty := []models.AllocationSplit{}

	tests := []struct {
		name   string
		splits *[]models.AllocationSplit
		want   func(t *testing.T) types.List // in resource types, which share the Terraform shape
	}{
		{"splits are mapped in order", &apiSplits, func(t *testing.T) types.List {
			custom, proportional := splitTestPlans(t)
			return splitTestList(t, custom, proportional)
		}},
		{"absent splits read as []", nil, func(t *testing.T) types.List {
			return types.ListValueMust(resource_allocation.SplitsValue{}.Type(t.Context()), []attr.Value{})
		}},
		{"empty splits read as []", &empty, func(t *testing.T) types.List {
			return types.ListValueMust(resource_allocation.SplitsValue{}.Type(t.Context()), []attr.Value{})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var data allocationDataSourceModel
			readDataSourceFixture(t, NewAllocationDataSource(), "group", &models.Allocation{Id: new("group"), Splits: tt.splits}, &data)
			gotTF, err := data.Splits.ToTerraformValue(ctx)
			if err != nil {
				t.Fatal(err)
			}
			wantTF, err := tt.want(t).ToTerraformValue(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !gotTF.Equal(wantTF) {
				t.Errorf("splits = %s, want %s", gotTF, wantTF)
			}
		})
	}
}

func TestAllocationDataSource_ExplicitComponentFlags(t *testing.T) {
	t.Parallel()
	api := &models.Allocation{
		Id: new("single"), FolderId: new("folder"),
		Rule: valueToNullable(models.AllocationRule{
			Formula: "A",
			Components: []models.AllocationComponent{{
				Key: "team", Type: "label", CaseInsensitive: new(false), IncludeNull: new(true), Inverse: new(false),
			}},
		}),
	}
	var data allocationDataSourceModel
	readDataSourceFixture(t, NewAllocationDataSource(), "single", api, &data)
	var components []datasource_allocation.ComponentsValue
	requireNoDiags(t, "components", data.Rule.Components.ElementsAs(t.Context(), &components, false))
	if data.FolderId.ValueString() != "folder" || len(components) != 1 || !components[0].CaseInsensitive.Equal(types.BoolValue(false)) ||
		!components[0].IncludeNull.Equal(types.BoolValue(true)) || !components[0].Inverse.Equal(types.BoolValue(false)) {
		t.Errorf("unexpected folder or component flags: %s, %s", data.FolderId, data.Rule.Components)
	}
}
