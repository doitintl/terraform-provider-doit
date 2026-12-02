package provider

import (
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func comparativeConfig(t *testing.T, displayValues, sortDimensions types.String) tfsdk.Config {
	t.Helper()
	ctx := t.Context()
	cfgMap := validCumulativeComparisonConfigMap(ctx, t)
	cfgMap["layout"] = types.StringValue("table")
	cfgMap["display_values"] = displayValues
	cfgMap["sort_dimensions"] = sortDimensions
	return buildReportConfigWithMap(ctx, t, cfgMap)
}

func assertComparativeSortError(t *testing.T, diagnostics diag.Diagnostics, want bool, wantIn ...string) {
	t.Helper()
	if !want {
		if len(diagnostics) != 0 {
			t.Fatalf("diagnostics = %v, want none", diagnostics)
		}
		return
	}
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostic count = %d, want 1: %v", len(diagnostics), diagnostics)
	}
	d := diagnostics[0]
	if d.Severity() != diag.SeverityError || d.Summary() != reportComparativeSortSummary {
		t.Errorf("diagnostic = %s %q, want error %q", d.Severity(), d.Summary(), reportComparativeSortSummary)
	}
	withPath, ok := d.(diag.DiagnosticWithPath)
	if !ok || !withPath.Path().Equal(reportSortDimensionsPath()) {
		t.Errorf("diagnostic path is not %s", reportSortDimensionsPath())
	}
	for _, s := range wantIn {
		if !strings.Contains(d.Detail(), s) {
			t.Errorf("detail %q does not contain %q", d.Detail(), s)
		}
	}
}

// The API rejects a comparative display_values unless sort_dimensions is "a_to_z"; an
// omitted sort_dimensions is "desc" (schema default, and the API's default for a query).
func TestValidateReportComparativeSort(t *testing.T) {
	s := types.StringValue
	tests := []struct {
		name          string
		displayValues types.String
		sort          types.String
		want          bool
		wantIn        []string
	}{
		{name: "comparative with a_to_z", displayValues: s("absolute_change"), sort: s("a_to_z")},
		{name: "comparative with desc", displayValues: s("absolute_change"), sort: s("desc"), want: true, wantIn: []string{`"absolute_change"`, `"desc"`}},
		{name: "comparative with asc", displayValues: s("percentage_change"), sort: s("asc"), want: true},
		{name: "comparative with sort omitted is desc", displayValues: s("absolute_and_percentage"), sort: types.StringNull(), want: true, wantIn: []string{"an omitted `sort_dimensions` is \"desc\""}},
		{name: "comparative with sort unknown defers", displayValues: s("absolute_change"), sort: types.StringUnknown()},
		{name: "actuals only with desc", displayValues: s("actuals_only"), sort: s("desc")},
		{name: "display_values omitted", displayValues: types.StringNull(), sort: s("desc")},
		{name: "display_values unknown", displayValues: types.StringUnknown(), sort: s("desc")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diagnostics diag.Diagnostics
			validateReportComparativeSort(t.Context(), comparativeConfig(t, tt.displayValues, tt.sort), &diagnostics)
			assertComparativeSortError(t, diagnostics, tt.want, tt.wantIn...)
		})
	}

	t.Run("config unknown defers", func(t *testing.T) {
		var diagnostics diag.Diagnostics
		validateReportComparativeSort(t.Context(), buildUnknownReportConfig(t.Context(), t), &diagnostics)
		assertComparativeSortError(t, diagnostics, false)
	})

	t.Run("resource and data source validators", func(t *testing.T) {
		ctx := t.Context()
		cfg := comparativeConfig(t, s("absolute_change"), types.StringNull())
		resp := &resource.ValidateConfigResponse{}
		reportComparativeSortValidator{}.ValidateResource(ctx, resource.ValidateConfigRequest{Config: cfg}, resp)
		assertComparativeSortError(t, resp.Diagnostics, true)
		dsResp := &datasource.ValidateConfigResponse{}
		reportComparativeSortDataSourceValidator{}.ValidateDataSource(ctx, datasource.ValidateConfigRequest{Config: cfg}, dsResp)
		assertComparativeSortError(t, dsResp.Diagnostics, true)
	})
}

// On update, an omitted display_values is the stored one. A report made comparative
// outside Terraform fails once the plan sends a sort_dimensions other than "a_to_z",
// including a report without a config block whose sort_dimensions plans its default.
func TestValidateReportComparativeSortOnUpdate(t *testing.T) {
	ctx := t.Context()
	s := types.StringValue
	resourceSchema := resource_report.ReportResourceSchema(ctx)
	configType := resource_report.ConfigValue{}.Type(ctx).TerraformType(ctx)
	omitted := tftypes.NewValue(configType, nil)
	unknown := tftypes.NewValue(configType, tftypes.UnknownValue)

	config := func(displayValues, sort types.String) tftypes.Value {
		cfgMap := validCumulativeComparisonConfigMap(ctx, t)
		cfgMap["layout"] = s("table")
		cfgMap["display_values"] = displayValues
		cfgMap["sort_dimensions"] = sort
		value, diags := resource_report.NewConfigValue(resource_report.ConfigValue{}.AttributeTypes(ctx), cfgMap)
		if diags.HasError() {
			t.Fatalf("NewConfigValue: %v", diags)
		}
		return omittedConfigTF(ctx, t, value)
	}
	stored := config(s("absolute_change"), s("a_to_z"))
	storedActuals := config(s("actuals_only"), s("a_to_z"))

	tests := []struct {
		name   string
		config tftypes.Value
		plan   tftypes.Value
		state  *tftypes.Value
		want   bool
		wantIn string
	}{
		{name: "config omitted, stored comparative, planned desc", config: omitted, plan: config(s("absolute_change"), s("desc")), state: &stored, want: true, wantIn: "no `config` block"},
		{name: "config omitted, stored comparative, planned a_to_z", config: omitted, plan: stored, state: &stored},
		{name: "config omitted, planned config unknown", config: omitted, plan: unknown, state: &stored},
		{name: "config omitted, stored actuals only", config: omitted, plan: config(s("actuals_only"), s("desc")), state: &storedActuals},
		{name: "display_values omitted, stored comparative, planned default desc", config: config(types.StringNull(), types.StringNull()), plan: config(types.StringUnknown(), s("desc")), state: &stored, want: true, wantIn: "Set `sort_dimensions = \"a_to_z\"` and `display_values`"},
		{name: "display_values omitted, stored comparative, planned a_to_z", config: config(types.StringNull(), s("a_to_z")), plan: config(types.StringUnknown(), s("a_to_z")), state: &stored},
		{name: "display_values configured: left to the config validator", config: config(s("absolute_change"), types.StringNull()), plan: config(s("absolute_change"), s("desc")), state: &stored},
		{name: "planned sort unknown defers", config: config(types.StringNull(), types.StringUnknown()), plan: config(types.StringUnknown(), types.StringUnknown()), state: &stored},
		{name: "config unknown defers", config: unknown, plan: unknown, state: &stored},
		{name: "create: no state", config: config(types.StringNull(), types.StringNull()), plan: config(types.StringUnknown(), s("desc")), state: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateRaw := tftypes.NewValue(resourceSchema.Type().TerraformType(ctx), nil)
			if tt.state != nil {
				stateRaw = omittedConfigRaw(t, *tt.state)
			}
			planRaw := omittedConfigRaw(t, tt.plan)
			req := resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: resourceSchema, Raw: omittedConfigRaw(t, tt.config)},
				Plan:   tfsdk.Plan{Schema: resourceSchema, Raw: planRaw.Copy()},
				State:  tfsdk.State{Schema: resourceSchema, Raw: stateRaw},
			}
			resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: resourceSchema, Raw: planRaw.Copy()}}
			validateReportComparativeSortOnUpdate(ctx, req, resp)
			if tt.wantIn != "" {
				assertComparativeSortError(t, resp.Diagnostics, tt.want, tt.wantIn)
			} else {
				assertComparativeSortError(t, resp.Diagnostics, tt.want)
			}
			if !resp.Plan.Raw.Equal(planRaw) {
				t.Error("the check must not change the plan")
			}
		})
	}
}

// Read maps a nil API value of a defaulted config attribute to its schema default, in
// the resource and the data source mapper.
func TestMapReportToModel_DefaultedAttributesNil(t *testing.T) {
	ctx := t.Context()
	resp := &models.ExternalReport{Config: &models.ExternalConfig{}}

	state := &reportResourceModel{}
	if diags := mapReportToModel(ctx, resp, state); diags.HasError() {
		t.Fatalf("mapReportToModel: %v", diags)
	}
	dsState := &reportDataSourceModel{}
	if diags := (&reportDataSource{}).populateState(ctx, dsState, resp); diags.HasError() {
		t.Fatalf("populateState: %v", diags)
	}

	wantBool := map[string][2]types.Bool{
		"include_subtotals":         {state.Config.IncludeSubtotals, dsState.Config.IncludeSubtotals},
		"exclude_partial_intervals": {state.Config.ExcludePartialIntervals, dsState.Config.ExcludePartialIntervals},
	}
	for name, got := range wantBool {
		for i, v := range got {
			if !v.Equal(types.BoolValue(false)) {
				t.Errorf("%s (mapper %d) = %v, want false", name, i, v)
			}
		}
	}
	wantString := map[string]struct {
		got  [2]types.String
		want string
	}{
		"sort_dimensions":   {[2]types.String{state.Config.SortDimensions, dsState.Config.SortDimensions}, "desc"},
		"sort_groups":       {[2]types.String{state.Config.SortGroups, dsState.Config.SortGroups}, "asc"},
		"limit_aggregation": {[2]types.String{state.Config.LimitAggregation, dsState.Config.LimitAggregation}, "none"},
	}
	for name, c := range wantString {
		for i, v := range c.got {
			if !v.Equal(types.StringValue(c.want)) {
				t.Errorf("%s (mapper %d) = %v, want %q", name, i, v, c.want)
			}
		}
	}
}
