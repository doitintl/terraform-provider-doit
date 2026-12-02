package provider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// omittedConfigLeaves are the leaves of a stored config the tests vary. Every other
// leaf is the shared valid config (validCumulativeComparisonConfigMap).
type omittedConfigLeaves struct {
	exclude, subtotals types.Bool
	sortGroups         types.String
	theme              types.String
	caseInsensitive    types.Bool
	metrics            bool // a stored, non-empty metrics mirror
	dataSource         types.String
}

// defaultLeaves are the schema defaults of the leaves above, with an empty metrics list.
func defaultLeaves() omittedConfigLeaves {
	return omittedConfigLeaves{
		exclude:         types.BoolValue(false),
		subtotals:       types.BoolValue(false),
		sortGroups:      types.StringValue("asc"),
		theme:           types.StringValue("default"),
		caseInsensitive: types.BoolValue(false),
		dataSource:      types.StringValue("billing"),
	}
}

func omittedConfigValue(ctx context.Context, t *testing.T, leaves omittedConfigLeaves) resource_report.ConfigValue {
	t.Helper()
	cfgMap := validCumulativeComparisonConfigMap(ctx, t)
	cfgMap["layout"] = types.StringValue("table")
	cfgMap["secondary_time_range"] = resource_report.NewSecondaryTimeRangeValueNull()
	cfgMap["exclude_partial_intervals"] = leaves.exclude
	cfgMap["include_subtotals"] = leaves.subtotals
	cfgMap["sort_groups"] = leaves.sortGroups
	cfgMap["sort_dimensions"] = types.StringValue("desc")
	cfgMap["limit_aggregation"] = types.StringValue("none")
	cfgMap["data_source"] = leaves.dataSource
	cfgMap["display_settings"] = resource_report.NewDisplaySettingsValueMust(resource_report.DisplaySettingsValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"axis_label_font_size": types.StringNull(),
		"data_label_font_size": types.StringNull(),
		"decimal_precision":    types.Int64Value(2),
		"number_scale":         types.StringNull(),
		"show_data_labels":     types.BoolValue(true),
		"logarithmic_scale":    types.BoolValue(false),
		"show_totals_panel":    types.BoolValue(false),
		"theme_id":             leaves.theme,
	})
	filter := resource_report.NewFiltersValueMust(resource_report.FiltersValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"case_insensitive": leaves.caseInsensitive,
		"id":               types.StringValue("cloud_provider"),
		"include_null":     types.BoolValue(false),
		"inverse":          types.BoolValue(false),
		"mode":             types.StringValue("is"),
		"type":             types.StringValue("fixed"),
		"values":           types.ListValueMust(types.StringType, []attr.Value{types.StringValue("google-cloud")}),
	})
	cfgMap["filters"] = types.ListValueMust(resource_report.FiltersValue{}.Type(ctx), []attr.Value{filter})
	if !leaves.metrics {
		cfgMap["metrics"] = types.ListValueMust(resource_report.MetricsValue{}.Type(ctx), []attr.Value{})
	}
	value, diags := resource_report.NewConfigValue(resource_report.ConfigValue{}.AttributeTypes(ctx), cfgMap)
	if diags.HasError() {
		t.Fatalf("NewConfigValue: %v", diags)
	}
	return value
}

func omittedConfigTF(ctx context.Context, t *testing.T, value resource_report.ConfigValue) tftypes.Value {
	t.Helper()
	tfValue, err := value.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("ToTerraformValue: %v", err)
	}
	return tfValue
}

// omittedConfigRaw is a report resource whose config is the given value and whose
// other attributes are null.
func omittedConfigRaw(t *testing.T, config tftypes.Value) tftypes.Value {
	t.Helper()
	ctx := t.Context()
	schemaType := resource_report.ReportResourceSchema(ctx).Type().TerraformType(ctx)
	objType, ok := schemaType.(tftypes.Object)
	if !ok {
		t.Fatalf("expected schema to be tftypes.Object, got %T", schemaType)
	}
	attrValues := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, attrType := range objType.AttributeTypes {
		attrValues[name] = tftypes.NewValue(attrType, nil)
	}
	attrValues["config"] = config
	return tftypes.NewValue(schemaType, attrValues)
}

// resetToSchemaDefaults sets every defaulted leaf below config to its default:
// top-level leaves, leaves of single nested objects and of list elements. Leaves
// already at their default, and leaves without a default, are left as they are.
func TestResetToSchemaDefaults(t *testing.T) {
	ctx := t.Context()
	configAttrs := resource_report.ReportResourceSchema(ctx).Attributes["config"].(schema.SingleNestedAttribute).Attributes

	with := func(change func(*omittedConfigLeaves)) omittedConfigLeaves {
		leaves := defaultLeaves()
		leaves.metrics = true
		change(&leaves)
		return leaves
	}
	allDefault := with(func(*omittedConfigLeaves) {})

	tests := []struct {
		name        string
		stored      omittedConfigLeaves
		wantChanged bool
	}{
		{name: "everything at its default", stored: allDefault},
		{name: "top-level bool (exclude_partial_intervals)", stored: with(func(l *omittedConfigLeaves) { l.exclude = types.BoolValue(true) }), wantChanged: true},
		{name: "top-level bool (include_subtotals)", stored: with(func(l *omittedConfigLeaves) { l.subtotals = types.BoolValue(true) }), wantChanged: true},
		{name: "top-level string (sort_groups)", stored: with(func(l *omittedConfigLeaves) { l.sortGroups = types.StringValue("desc") }), wantChanged: true},
		{name: "nested object leaf (display_settings.theme_id)", stored: with(func(l *omittedConfigLeaves) { l.theme = types.StringValue("custom-theme") }), wantChanged: true},
		{name: "list element leaf (filters[*].case_insensitive)", stored: with(func(l *omittedConfigLeaves) { l.caseInsensitive = types.BoolValue(true) }), wantChanged: true},
		{name: "several at once", stored: with(func(l *omittedConfigLeaves) {
			l.exclude, l.subtotals, l.sortGroups = types.BoolValue(true), types.BoolValue(true), types.StringValue("a_to_z")
		}), wantChanged: true},
		{name: "a leaf without a default is not touched", stored: with(func(l *omittedConfigLeaves) { l.dataSource = types.StringValue("billing-datahub") })},
		{name: "a null defaulted leaf is not touched", stored: with(func(l *omittedConfigLeaves) { l.exclude = types.BoolNull() })},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stored := omittedConfigTF(ctx, t, omittedConfigValue(ctx, t, tt.stored))
			got, changed, err := resetToSchemaDefaults(ctx, configAttrs, stored)
			if err != nil {
				t.Fatalf("resetToSchemaDefaults: %v", err)
			}
			if changed != tt.wantChanged {
				t.Errorf("changed = %v, want %v", changed, tt.wantChanged)
			}

			// Expected: the stored leaves, with each defaulted one at its default
			// (null stays null); everything else as stored. Built fresh.
			want := tt.stored
			if !want.exclude.IsNull() {
				want.exclude = types.BoolValue(false)
			}
			want.subtotals, want.sortGroups, want.theme, want.caseInsensitive = types.BoolValue(false), types.StringValue("asc"), types.StringValue("default"), types.BoolValue(false)
			wantTF := omittedConfigTF(ctx, t, omittedConfigValue(ctx, t, want))
			if !got.Equal(wantTF) {
				t.Errorf("reset config differs\n got: %v\nwant: %v", got, wantTF)
			}
		})
	}

	t.Run("null and unknown values are returned as they are", func(t *testing.T) {
		configType := resource_report.ConfigValue{}.Type(ctx).TerraformType(ctx)
		for _, v := range []tftypes.Value{tftypes.NewValue(configType, nil), tftypes.NewValue(configType, tftypes.UnknownValue)} {
			got, changed, err := resetToSchemaDefaults(ctx, configAttrs, v)
			if err != nil || changed || !got.Equal(v) {
				t.Errorf("resetToSchemaDefaults(%v) = %v, %v, %v; want it unchanged", v, got, changed, err)
			}
		}
	})
}

// Decision table of the ModifyPlan step: a report declared without a config block
// whose stored defaulted leaves differ from their defaults plans the stored config
// with them reset and an empty metrics list. Every other plan is left as it is.
func TestPlanReportConfigDefaultsWhenConfigOmitted(t *testing.T) {
	ctx := t.Context()
	resourceSchema := resource_report.ReportResourceSchema(ctx)
	configType := resource_report.ConfigValue{}.Type(ctx).TerraformType(ctx)
	omitted := tftypes.NewValue(configType, nil)
	unknown := tftypes.NewValue(configType, tftypes.UnknownValue)

	leaves := func(change func(*omittedConfigLeaves)) omittedConfigLeaves {
		l := defaultLeaves()
		l.metrics = true
		change(&l)
		return l
	}
	tf := func(l omittedConfigLeaves) tftypes.Value {
		return omittedConfigTF(ctx, t, omittedConfigValue(ctx, t, l))
	}

	changedStored := leaves(func(l *omittedConfigLeaves) {
		l.exclude, l.subtotals, l.dataSource = types.BoolValue(true), types.BoolValue(true), types.StringValue("billing")
	})
	// What the plan holds afterwards: the stored config with the defaults and no metrics.
	resetPlanned := leaves(func(l *omittedConfigLeaves) { l.metrics = false })
	atDefaults := leaves(func(*omittedConfigLeaves) {})

	tests := []struct {
		name   string
		config tftypes.Value
		plan   tftypes.Value
		state  *tftypes.Value
		want   tftypes.Value
	}{
		{name: "stored leaves differ, plan unknown: stored config with defaults planned", config: omitted, plan: unknown, state: new(tf(changedStored)), want: tf(resetPlanned)},
		{name: "stored leaves at their defaults: left to the framework", config: omitted, plan: unknown, state: new(tf(atDefaults)), want: unknown},
		{name: "no stored config: left to the framework", config: omitted, plan: unknown, state: new(omitted), want: unknown},
		{name: "plan holds the stored config: nothing to do", config: omitted, plan: tf(changedStored), state: new(tf(changedStored)), want: tf(changedStored)},
		{name: "configured config block: left to the framework", config: tf(atDefaults), plan: unknown, state: new(tf(changedStored)), want: unknown},
		{name: "unknown config block: left to the framework", config: unknown, plan: unknown, state: new(tf(changedStored)), want: unknown},
		{name: "create: no state", config: omitted, plan: unknown, state: nil, want: unknown},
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

			planReportConfigDefaultsWhenConfigOmitted(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if wantRaw := omittedConfigRaw(t, tt.want); !resp.Plan.Raw.Equal(wantRaw) {
				t.Errorf("planned value differs\n got: %v\nwant: %v", resp.Plan.Raw, wantRaw)
			}
		})
	}
}

// The update of a report declared without a config block sends only the top-level
// keys whose planned value differs from the stored one, plus the stored dataSource
// (a config PATCH without it resets the data source to the tenant default). A
// configured report keeps the request built from its plan.
func TestReportConfigOmittedUpdateConfig(t *testing.T) {
	ctx := t.Context()
	resourceSchema := resource_report.ReportResourceSchema(ctx)
	configType := resource_report.ConfigValue{}.Type(ctx).TerraformType(ctx)

	leaves := func(change func(*omittedConfigLeaves)) omittedConfigLeaves {
		l := defaultLeaves()
		l.metrics = true
		change(&l)
		return l
	}
	model := func(l omittedConfigLeaves) reportResourceModel {
		return reportResourceModel{Config: omittedConfigValue(ctx, t, l)}
	}
	stored := leaves(func(l *omittedConfigLeaves) {
		l.exclude, l.subtotals, l.theme = types.BoolValue(true), types.BoolValue(true), types.StringValue("custom-theme")
	})
	reset := leaves(func(l *omittedConfigLeaves) { l.metrics = false })
	omitted := tftypes.NewValue(configType, nil)
	configured := omittedConfigTF(ctx, t, omittedConfigValue(ctx, t, reset))

	// The expected display settings: as stored, with the default theme.
	wantDisplay := `{"decimalPrecision":2,"logarithmicScale":false,"showDataLabels":true,"showTotalsPanel":false,"themeId":"default"}`

	tests := []struct {
		name       string
		config     tftypes.Value
		plan       reportResourceModel
		state      reportResourceModel
		wantOK     bool
		wantConfig string // JSON of the request config; "" for none
	}{
		{
			name: "defaulted leaves reset: only the changed keys and the stored data source", config: omitted,
			plan: model(reset), state: model(stored), wantOK: true,
			wantConfig: `{"dataSource":"billing","displaySettings":` + wantDisplay + `,"excludePartialIntervals":false,"includeSubtotals":false}`,
		},
		{name: "nothing changed: no config", config: omitted, plan: model(reset), state: model(reset), wantOK: true},
		{name: "only the metrics mirror dropped: no config", config: omitted, plan: model(reset), state: model(leaves(func(*omittedConfigLeaves) {})), wantOK: true},
		{name: "plan unknown: no config", config: omitted, plan: reportResourceModel{Config: resource_report.NewConfigValueUnknown()}, state: model(stored), wantOK: true},
		{name: "stored config unknown: no config", config: omitted, plan: model(reset), state: reportResourceModel{Config: resource_report.NewConfigValueUnknown()}, wantOK: true},
		{name: "configured config block: request built from the plan is kept", config: configured, plan: model(reset), state: model(stored), wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := resource.UpdateRequest{Config: tfsdk.Config{Schema: resourceSchema, Raw: omittedConfigRaw(t, tt.config)}}
			got, ok, diags := reportConfigOmittedUpdateConfig(ctx, req, tt.plan, tt.state)
			if diags.HasError() {
				t.Fatalf("diagnostics: %v", diags)
			}
			if ok != tt.wantOK {
				t.Errorf("ok = %v, want %v", ok, tt.wantOK)
			}
			if tt.wantConfig == "" {
				if got != nil {
					raw, _ := json.Marshal(got)
					t.Errorf("config = %s, want none", raw)
				}
				return
			}
			raw, err := json.Marshal(got)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(raw) != tt.wantConfig {
				t.Errorf("request config\n got: %s\nwant: %s", raw, tt.wantConfig)
			}
		})
	}
}
