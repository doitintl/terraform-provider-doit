package provider

import (
	"strings"
	"testing"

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
		{name: "absolute_and_percentage with desc", displayValues: s("absolute_and_percentage"), sort: s("desc"), want: true},
		{name: "comparative with sort omitted is desc", displayValues: s("absolute_and_percentage"), sort: types.StringNull(), want: true, wantIn: []string{"an omitted `sort_dimensions` is \"desc\""}},
		{name: "comparative with sort unknown defers", displayValues: s("absolute_change"), sort: types.StringUnknown()},
		{name: "actuals only with desc", displayValues: s("actuals_only"), sort: s("desc")},
		{name: "actuals only with sort omitted", displayValues: s("actuals_only"), sort: types.StringNull()},
		{name: "display_values omitted", displayValues: types.StringNull(), sort: s("desc")},
		{name: "display_values unknown", displayValues: types.StringUnknown(), sort: s("desc")},
		{name: "display_values unknown, sort unknown", displayValues: types.StringUnknown(), sort: types.StringUnknown()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diagnostics diag.Diagnostics
			validateReportComparativeSort(t.Context(), comparativeConfig(t, tt.displayValues, tt.sort), &diagnostics)
			assertComparativeSortError(t, diagnostics, tt.want, tt.wantIn...)
		})
	}
}

// The data source validator checks the configuration and ends when the config wrapper
// is omitted or unknown.
func TestReportComparativeSortDataSourceValidator(t *testing.T) {
	ctx := t.Context()
	s := types.StringValue
	validate := func(cfg tfsdk.Config) diag.Diagnostics {
		resp := &datasource.ValidateConfigResponse{}
		reportComparativeSortDataSourceValidator{}.ValidateDataSource(ctx, datasource.ValidateConfigRequest{Config: cfg}, resp)
		return resp.Diagnostics
	}

	assertComparativeSortError(t, validate(comparativeConfig(t, s("absolute_change"), types.StringNull())), true)
	assertComparativeSortError(t, validate(comparativeConfig(t, s("absolute_change"), s("asc"))), true)
	assertComparativeSortError(t, validate(comparativeConfig(t, s("absolute_change"), s("a_to_z"))), false)
	assertComparativeSortError(t, validate(comparativeConfig(t, s("actuals_only"), types.StringNull())), false)
	assertComparativeSortError(t, validate(buildUnknownReportConfig(ctx, t)), false)

	resourceSchema := resource_report.ReportResourceSchema(ctx)
	configType := resource_report.ConfigValue{}.Type(ctx).TerraformType(ctx)
	omitted := tfsdk.Config{Schema: resourceSchema, Raw: omittedConfigRaw(t, tftypes.NewValue(configType, nil))}
	assertComparativeSortError(t, validate(omitted), false)
}

// validateReportComparativeSortOnPlan judges the values the request sends: the planned
// ones, with an omitted attribute resolved to the stored value on update.
func TestValidateReportComparativeSortOnPlan(t *testing.T) {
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
	storedComparative := config(s("absolute_change"), s("a_to_z"))
	storedActuals := config(s("actuals_only"), s("desc"))
	null, unk := types.StringNull(), types.StringUnknown()

	tests := []struct {
		name   string
		config tftypes.Value
		plan   tftypes.Value
		state  *tftypes.Value
		want   bool
		wantIn string
	}{
		// Create: the plan carries the schema default "desc" for an omitted sort_dimensions.
		{name: "create: comparative, default sort", config: config(s("absolute_change"), null), plan: config(s("absolute_change"), s("desc")), want: true},
		{name: "create: comparative, asc", config: config(s("absolute_change"), s("asc")), plan: config(s("absolute_change"), s("asc")), want: true},
		{name: "create: comparative, a_to_z", config: config(s("absolute_change"), s("a_to_z")), plan: config(s("absolute_change"), s("a_to_z"))},
		{name: "create: actuals only, default sort", config: config(s("actuals_only"), null), plan: config(s("actuals_only"), s("desc"))},
		{name: "create: display_values omitted (unknown in plan)", config: config(null, null), plan: config(unk, s("desc"))},
		{name: "create: display_values unknown", config: config(unk, s("desc")), plan: config(unk, s("desc"))},
		{name: "create: sort unknown", config: config(s("absolute_change"), unk), plan: config(s("absolute_change"), unk)},

		// Update.
		{name: "update: display_values kept from stored comparative, default sort", config: config(null, null), plan: config(unk, s("desc")), state: &storedComparative, want: true, wantIn: `"absolute_change"`},
		{name: "update: display_values kept from stored comparative, a_to_z", config: config(null, s("a_to_z")), plan: config(unk, s("a_to_z")), state: &storedComparative},
		{name: "update: display_values kept from stored actuals only", config: config(null, null), plan: config(unk, s("desc")), state: &storedActuals},
		{name: "update: configured comparative, default sort", config: config(s("percentage_change"), null), plan: config(s("percentage_change"), s("desc")), state: &storedActuals, want: true},
		{name: "update: configured actuals only over stored comparative", config: config(s("actuals_only"), null), plan: config(s("actuals_only"), s("desc")), state: &storedComparative},
		// ignore_changes keeps the stored comparative display_values in the plan although
		// the configuration says actuals_only: the update sends the planned value.
		{name: "update: ignore_changes keeps comparative, config says actuals only", config: config(s("actuals_only"), null), plan: config(s("absolute_change"), s("desc")), state: &storedComparative, want: true},
		// ignore_changes keeps a_to_z while the configuration asks for another sort.
		{name: "update: ignore_changes keeps a_to_z", config: config(s("absolute_change"), s("desc")), plan: config(s("absolute_change"), s("a_to_z")), state: &storedComparative},
		{name: "update: display_values unknown in config defers", config: config(unk, s("desc")), plan: config(unk, s("desc")), state: &storedComparative},
		{name: "update: sort unknown defers", config: config(null, unk), plan: config(unk, unk), state: &storedComparative},
		{name: "update: planned config unknown", config: unknown, plan: unknown, state: &storedComparative},
		{name: "update: config omitted and planned config omitted", config: omitted, plan: omitted, state: &storedComparative},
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
			validateReportComparativeSortOnPlan(ctx, req, resp)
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

// ModifyPlan ends the config checks for a report declared without `config` before the
// comparative check: such a report sends no configuration, so its stored comparative
// report with the default sort is not an error. With a `config` block, the same state
// fails.
func TestReportModifyPlanComparativeSort(t *testing.T) {
	ctx := t.Context()
	s := types.StringValue
	resourceSchema := resource_report.ReportResourceSchema(ctx)
	configType := resource_report.ConfigValue{}.Type(ctx).TerraformType(ctx)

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
	omitted := tftypes.NewValue(configType, nil)

	run := func(t *testing.T, cfg, plan tftypes.Value) diag.Diagnostics {
		t.Helper()
		planRaw := omittedConfigRaw(t, plan)
		req := resource.ModifyPlanRequest{
			Config: tfsdk.Config{Schema: resourceSchema, Raw: omittedConfigRaw(t, cfg)},
			Plan:   tfsdk.Plan{Schema: resourceSchema, Raw: planRaw.Copy()},
			State:  tfsdk.State{Schema: resourceSchema, Raw: omittedConfigRaw(t, stored)},
		}
		resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: resourceSchema, Raw: planRaw.Copy()}}
		(&reportResource{}).ModifyPlan(ctx, req, resp)
		return resp.Diagnostics
	}

	t.Run("config omitted is not checked", func(t *testing.T) {
		diagnostics := run(t, omitted, config(s("absolute_change"), s("desc")))
		for _, d := range diagnostics {
			if d.Summary() == reportComparativeSortSummary {
				t.Fatalf("a report declared without config must not be checked: %v", diagnostics)
			}
		}
	})

	t.Run("config declared is checked", func(t *testing.T) {
		diagnostics := run(t, config(types.StringNull(), types.StringNull()), config(types.StringUnknown(), s("desc")))
		found := false
		for _, d := range diagnostics {
			if d.Summary() == reportComparativeSortSummary {
				found = true
			}
		}
		if !found {
			t.Fatalf("diagnostics = %v, want %q", diagnostics, reportComparativeSortSummary)
		}
	})
}
