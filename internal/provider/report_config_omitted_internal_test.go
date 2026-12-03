package provider

import (
	"context"
	"maps"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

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
	return reportResourceRaw(t, map[string]tftypes.Value{"config": config})
}

// reportResourceRaw is a report resource with the given top-level values; every
// other attribute is null.
func reportResourceRaw(t *testing.T, values map[string]tftypes.Value) tftypes.Value {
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
	for name, value := range values {
		if _, ok := objType.AttributeTypes[name]; !ok {
			t.Fatalf("no attribute %q", name)
		}
		attrValues[name] = value
	}
	return tftypes.NewValue(schemaType, attrValues)
}

// A report declared without a config block keeps its stored config: the plan holds
// it, and when nothing else changes the plan is the state (an empty plan). The
// framework's plan here is the one measured on the CI tenant: config and every
// unconfigured computed attribute unknown.
func TestPlanStoredReportConfigWhenOmitted(t *testing.T) {
	ctx := t.Context()
	resourceSchema := resource_report.ReportResourceSchema(ctx)
	objType := resourceSchema.Type().TerraformType(ctx).(tftypes.Object)
	str := func(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
	unknownOf := func(name string) tftypes.Value {
		return tftypes.NewValue(objType.AttributeTypes[name], tftypes.UnknownValue)
	}
	nullOf := func(name string) tftypes.Value { return tftypes.NewValue(objType.AttributeTypes[name], nil) }
	labels := tftypes.NewValue(objType.AttributeTypes["labels"], []tftypes.Value{})

	storedConfigMap := validCumulativeComparisonConfigMap(ctx, t)
	storedConfigMap["layout"] = types.StringValue("table")
	storedConfigMap["exclude_partial_intervals"] = types.BoolValue(true) // set in the console
	storedConfigMap["include_subtotals"] = types.BoolValue(true)
	storedValue, diags := resource_report.NewConfigValue(resource_report.ConfigValue{}.AttributeTypes(ctx), storedConfigMap)
	if diags.HasError() {
		t.Fatalf("NewConfigValue: %v", diags)
	}
	// A function, so that the expected values below are built apart from the inputs.
	storedConfig := func() tftypes.Value { return omittedConfigTF(ctx, t, storedValue) }
	stored := storedConfig()

	// Stored report: config as stored, the computed attributes known.
	state := func(description string) map[string]tftypes.Value {
		return map[string]tftypes.Value{
			"id": str("r1"), "name": str("report"), "description": str(description), "folder_id": str("root"),
			"type": str("custom"), "labels": labels, "config": storedConfig(),
		}
	}
	// The configuration sets name and description and omits config.
	configuration := func(description tftypes.Value, config tftypes.Value) map[string]tftypes.Value {
		return map[string]tftypes.Value{"name": str("report"), "description": description, "config": config}
	}
	// The framework's plan when it marks computed attributes unknown.
	marked := func(description tftypes.Value) map[string]tftypes.Value {
		return map[string]tftypes.Value{
			"id": str("r1"), "name": str("report"), "description": description, "folder_id": str("root"),
			"type": str("custom"), "labels": unknownOf("labels"), "config": unknownOf("config"),
		}
	}
	with := func(base map[string]tftypes.Value, overrides map[string]tftypes.Value) map[string]tftypes.Value {
		out := maps.Clone(base)
		maps.Copy(out, overrides)
		return out
	}

	tests := []struct {
		name   string
		config map[string]tftypes.Value
		plan   map[string]tftypes.Value
		state  map[string]tftypes.Value // nil: create
		want   map[string]tftypes.Value
	}{
		{
			name:   "config omitted, nothing else changes: the plan is the state",
			config: configuration(str("d"), nullOf("config")), plan: marked(str("d")), state: state("d"),
			want: state("d"),
		},
		{
			name:   "config omitted, description changes: stored config, the change and the unknowns kept",
			config: configuration(str("new"), nullOf("config")), plan: marked(str("new")), state: state("d"),
			want: with(marked(str("new")), map[string]tftypes.Value{"config": storedConfig()}),
		},
		{
			name:   "config omitted, description is an unknown reference: that is a change",
			config: configuration(tftypes.NewValue(tftypes.String, tftypes.UnknownValue), nullOf("config")),
			plan:   marked(tftypes.NewValue(tftypes.String, tftypes.UnknownValue)), state: state("d"),
			want: with(marked(tftypes.NewValue(tftypes.String, tftypes.UnknownValue)), map[string]tftypes.Value{"config": storedConfig()}),
		},
		{
			name:   "config omitted, plan already holds the stored config: unchanged",
			config: configuration(str("d"), nullOf("config")), plan: state("d"), state: state("d"),
			want: state("d"),
		},
		{
			name:   "config configured: left to the framework",
			config: configuration(str("d"), stored), plan: marked(str("d")), state: state("d"),
			want: marked(str("d")),
		},
		{
			name:   "config unknown: left to the framework",
			config: configuration(str("d"), unknownOf("config")), plan: marked(str("d")), state: state("d"),
			want: marked(str("d")),
		},
		{
			name:   "no stored config: left to the framework",
			config: configuration(str("d"), nullOf("config")), plan: marked(str("d")), state: with(state("d"), map[string]tftypes.Value{"config": nullOf("config")}),
			want: marked(str("d")),
		},
		{
			name:   "create: no state",
			config: configuration(str("d"), nullOf("config")), plan: marked(str("d")), state: nil,
			want: marked(str("d")),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateRaw := tftypes.NewValue(objType, nil)
			if tt.state != nil {
				stateRaw = reportResourceRaw(t, tt.state)
			}
			planRaw := reportResourceRaw(t, tt.plan)
			req := resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: resourceSchema, Raw: reportResourceRaw(t, tt.config)},
				Plan:   tfsdk.Plan{Schema: resourceSchema, Raw: planRaw.Copy()},
				State:  tfsdk.State{Schema: resourceSchema, Raw: stateRaw},
			}
			resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: resourceSchema, Raw: planRaw.Copy()}}

			planStoredReportConfigWhenOmitted(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if want := reportResourceRaw(t, tt.want); !resp.Plan.Raw.Equal(want) {
				t.Errorf("plan differs\n got: %v\nwant: %v", resp.Plan.Raw, want)
			}
		})
	}
}

func TestReportConfigOmitted(t *testing.T) {
	ctx := t.Context()
	resourceSchema := resource_report.ReportResourceSchema(ctx)
	configType := resource_report.ConfigValue{}.Type(ctx).TerraformType(ctx)
	storedValue, diags := resource_report.NewConfigValue(resource_report.ConfigValue{}.AttributeTypes(ctx), validCumulativeComparisonConfigMap(ctx, t))
	if diags.HasError() {
		t.Fatalf("NewConfigValue: %v", diags)
	}

	for name, tt := range map[string]struct {
		config tftypes.Value
		want   bool
	}{
		"omitted":    {config: tftypes.NewValue(configType, nil), want: true},
		"configured": {config: omittedConfigTF(ctx, t, storedValue), want: false},
		"unknown":    {config: tftypes.NewValue(configType, tftypes.UnknownValue), want: false},
	} {
		t.Run(name, func(t *testing.T) {
			got, diags := reportConfigOmitted(ctx, tfsdk.Config{Schema: resourceSchema, Raw: omittedConfigRaw(t, tt.config)})
			if diags.HasError() {
				t.Fatalf("diagnostics: %v", diags)
			}
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// An attribution report declared without config whose stored option is true: the
// framework plans config unknown because of the nested default. The full ModifyPlan
// must reconcile the stored config before the read-only guard decides, so the plan
// is empty and not rejected.
func TestReportResource_ModifyPlan_AttributionReportConfigOmitted(t *testing.T) {
	ctx := t.Context()
	var schemaResp resource.SchemaResponse
	(&reportResource{}).Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	s := schemaResp.Schema
	objType := s.Type().TerraformType(ctx).(tftypes.Object)
	raw := func(values map[string]tftypes.Value) tftypes.Value {
		m := map[string]tftypes.Value{}
		for name, typ := range objType.AttributeTypes {
			m[name] = tftypes.NewValue(typ, nil)
		}
		maps.Copy(m, values)
		return tftypes.NewValue(objType, m)
	}
	str := func(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }

	cfgMap := validCumulativeComparisonConfigMap(ctx, t)
	cfgMap["layout"] = types.StringValue("table")
	cfgMap["data_source"] = types.StringValue(attributionReportDataSource)
	cfgMap["exclude_partial_intervals"] = types.BoolValue(true)
	stored, diags := resource_report.NewConfigValue(resource_report.ConfigValue{}.AttributeTypes(ctx), cfgMap)
	if diags.HasError() {
		t.Fatalf("NewConfigValue: %v", diags)
	}
	// Built twice, so the expected value is not the object handed to ModifyPlan.
	buildState := func() tftypes.Value {
		return raw(map[string]tftypes.Value{"id": str("r1"), "name": str("attr"), "description": str(""), "folder_id": str("root"), "type": str("custom"),
			"labels": tftypes.NewValue(objType.AttributeTypes["labels"], []tftypes.Value{}), "config": omittedConfigTF(ctx, t, stored)})
	}
	state := buildState()

	tests := []struct {
		name        string
		description string
		wantErr     bool
	}{
		{name: "nothing else changes: empty plan, no error", description: ""},
		{name: "the description changes: the update is rejected as before", description: "new", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := raw(map[string]tftypes.Value{"name": str("attr"), "description": str(tt.description)})
			plan := raw(map[string]tftypes.Value{"id": str("r1"), "name": str("attr"), "description": str(tt.description), "folder_id": str("root"), "type": str("custom"),
				"labels": tftypes.NewValue(objType.AttributeTypes["labels"], tftypes.UnknownValue),
				"config": tftypes.NewValue(objType.AttributeTypes["config"], tftypes.UnknownValue)})
			req := resource.ModifyPlanRequest{Config: tfsdk.Config{Schema: s, Raw: config}, Plan: tfsdk.Plan{Schema: s, Raw: plan}, State: tfsdk.State{Schema: s, Raw: state}}
			resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: plan.Copy()}}
			(&reportResource{}).ModifyPlan(ctx, req, resp)

			if tt.wantErr {
				if !resp.Diagnostics.HasError() || resp.Diagnostics[0].Summary() != attributionReportReadOnlySummary {
					t.Fatalf("diagnostics = %v, want %q", resp.Diagnostics, attributionReportReadOnlySummary)
				}
				return
			}
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics = %v, want none", resp.Diagnostics)
			}
			if want := buildState(); !resp.Plan.Raw.Equal(want) {
				t.Errorf("plan differs from the stored report\n got: %v\nwant: %v", resp.Plan.Raw, want)
			}
		})
	}
}

// A report declared without a config block whose stored config is a valid
// cumulative comparison (set in the console) plans no change and no error, even
// though Read keeps the empty metrics mirror it had before the console change: the
// configuration does not manage that config, so the API-valid stored layout is not
// validated against the mirror.
func TestReportResource_ModifyPlan_ConfigOmittedStoredCumulativeComparison(t *testing.T) {
	ctx := t.Context()
	var schemaResp resource.SchemaResponse
	(&reportResource{}).Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	s := schemaResp.Schema
	objType := s.Type().TerraformType(ctx).(tftypes.Object)
	raw := func(values map[string]tftypes.Value) tftypes.Value {
		m := map[string]tftypes.Value{}
		for name, typ := range objType.AttributeTypes {
			m[name] = tftypes.NewValue(typ, nil)
		}
		maps.Copy(m, values)
		return tftypes.NewValue(objType, m)
	}
	str := func(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }

	build := func() tftypes.Value {
		cfgMap := validCumulativeComparisonConfigMap(ctx, t)
		cfgMap["layout"] = types.StringValue("cumulative_comparison")
		emptyMetrics, d := types.ListValueFrom(ctx, resource_report.MetricsValue{}.Type(ctx), []resource_report.MetricsValue{})
		if d.HasError() {
			t.Fatalf("ListValueFrom: %v", d)
		}
		cfgMap["metrics"] = emptyMetrics
		stored, diags := resource_report.NewConfigValue(resource_report.ConfigValue{}.AttributeTypes(ctx), cfgMap)
		if diags.HasError() {
			t.Fatalf("NewConfigValue: %v", diags)
		}
		return raw(map[string]tftypes.Value{"id": str("r1"), "name": str("n"), "description": str(""), "folder_id": str("root"), "type": str("custom"),
			"labels": tftypes.NewValue(objType.AttributeTypes["labels"], []tftypes.Value{}), "config": omittedConfigTF(ctx, t, stored)})
	}
	state := build()
	config := raw(map[string]tftypes.Value{"name": str("n"), "description": str("")})
	plan := raw(map[string]tftypes.Value{"id": str("r1"), "name": str("n"), "description": str(""), "folder_id": str("root"), "type": str("custom"),
		"labels": tftypes.NewValue(objType.AttributeTypes["labels"], tftypes.UnknownValue),
		"config": tftypes.NewValue(objType.AttributeTypes["config"], tftypes.UnknownValue)})
	req := resource.ModifyPlanRequest{Config: tfsdk.Config{Schema: s, Raw: config}, Plan: tfsdk.Plan{Schema: s, Raw: plan}, State: tfsdk.State{Schema: s, Raw: state}}
	resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: plan.Copy()}}
	(&reportResource{}).ModifyPlan(ctx, req, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("diagnostics = %v, want none", resp.Diagnostics)
	}
	if want := build(); !resp.Plan.Raw.Equal(want) {
		t.Errorf("plan differs from the stored report\n got: %v\nwant: %v", resp.Plan.Raw, want)
	}
}
