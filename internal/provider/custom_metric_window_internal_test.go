package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_custom_metric"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// newTestCustomMetricVariableWith builds a variable as the configuration holds
// it: every optional attribute null unless overridden.
func newTestCustomMetricVariableWith(ctx context.Context, t *testing.T, overrides map[string]attr.Value) resource_custom_metric.VariablesValue {
	t.Helper()
	attrs := map[string]attr.Value{
		"allocation_id":   types.StringValue("alloc-a"),
		"combine_as":      types.StringNull(),
		"count_dimension": resource_custom_metric.NewCountDimensionValueNull(),
		"data_window":     types.StringNull(),
		"days_of_week":    types.ListNull(types.StringType),
		"letter":          types.StringNull(),
		"metric": resource_custom_metric.NewMetricValueMust(
			resource_custom_metric.MetricValue{}.AttributeTypes(ctx),
			map[string]attr.Value{"type": types.StringValue("basic"), "value": types.StringValue("cost")},
		),
		"window_length": types.Int64Null(),
		"window_unit":   types.StringNull(),
	}
	maps.Copy(attrs, overrides)
	return resource_custom_metric.NewVariablesValueMust(resource_custom_metric.VariablesValue{}.AttributeTypes(ctx), attrs)
}

func newTestStringList(values ...string) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, v := range values {
		elements = append(elements, types.StringValue(v))
	}
	return types.ListValueMust(types.StringType, elements)
}

func newTestCountDimension(ctx context.Context, t *testing.T, dimensionType, key string) resource_custom_metric.CountDimensionValue {
	t.Helper()
	return resource_custom_metric.NewCountDimensionValueMust(
		resource_custom_metric.CountDimensionValue{}.AttributeTypes(ctx),
		map[string]attr.Value{"type": types.StringValue(dimensionType), "key": types.StringValue(key)},
	)
}

func newTestVariablesList(ctx context.Context, variables ...resource_custom_metric.VariablesValue) types.List {
	elements := make([]attr.Value, 0, len(variables))
	for _, v := range variables {
		elements = append(elements, v)
	}
	return types.ListValueMust(resource_custom_metric.VariablesValue{}.Type(ctx), elements)
}

// TestBuildCustomMetricVariables_WindowAndCountFields covers the read shapes of
// the new variable fields, as the API returned them on the CI tenant.
func TestBuildCustomMetricVariables_WindowAndCountFields(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	combineAs := func(v models.CustomMetricVariableCombineAs) *models.CustomMetricVariableCombineAs { return &v }
	dataWindow := func(v models.CustomMetricVariableDataWindow) *models.CustomMetricVariableDataWindow { return &v }
	windowUnitDay := models.CustomMetricVariableWindowUnit("day")
	windowLength7 := 7
	days := func(v ...string) *[]models.CustomMetricVariableDayName {
		names := make([]models.CustomMetricVariableDayName, 0, len(v))
		for _, d := range v {
			names = append(names, models.CustomMetricVariableDayName(d))
		}
		return &names
	}

	cases := []struct {
		name string
		in   models.CustomMetricVariable
		want map[string]attr.Value
	}{
		{
			name: "response without the new fields falls back to the schema defaults",
			in:   models.CustomMetricVariable{},
			want: map[string]attr.Value{
				"combine_as":      types.StringValue("sum"),
				"data_window":     types.StringValue("reportInterval"),
				"days_of_week":    newTestStringList(),
				"count_dimension": resource_custom_metric.NewCountDimensionValueNull(),
				"window_length":   types.Int64Null(),
				"window_unit":     types.StringNull(),
			},
		},
		{
			name: "defaults as the API returns them",
			in: models.CustomMetricVariable{
				CombineAs:  combineAs(models.CustomMetricVariableCombineAsSum),
				DataWindow: dataWindow(models.CustomMetricVariableDataWindowReportInterval),
			},
			want: map[string]attr.Value{
				"combine_as":      types.StringValue("sum"),
				"data_window":     types.StringValue("reportInterval"),
				"days_of_week":    newTestStringList(),
				"count_dimension": resource_custom_metric.NewCountDimensionValueNull(),
				"window_length":   types.Int64Null(),
				"window_unit":     types.StringNull(),
			},
		},
		{
			name: "rolling window reads back with the pair",
			in: models.CustomMetricVariable{
				CombineAs:    combineAs(models.CustomMetricVariableCombineAsAverage),
				DataWindow:   dataWindow(models.CustomMetricVariableDataWindowRollingWindow),
				WindowLength: &windowLength7,
				WindowUnit:   &windowUnitDay,
			},
			want: map[string]attr.Value{
				"combine_as":    types.StringValue("average"),
				"data_window":   types.StringValue("rollingWindow"),
				"window_length": types.Int64Value(7),
				"window_unit":   types.StringValue("day"),
				"days_of_week":  newTestStringList(),
			},
		},
		{
			name: "day filter keeps the order it was sent in",
			in: models.CustomMetricVariable{
				DataWindow:   dataWindow(models.CustomMetricVariableDataWindowRollingWindow),
				WindowLength: &windowLength7,
				WindowUnit:   &windowUnitDay,
				DaysOfWeek:   days("sunday", "saturday"),
			},
			want: map[string]attr.Value{"days_of_week": newTestStringList("sunday", "saturday")},
		},
		{
			name: "count dimension keeps the key case",
			in: models.CustomMetricVariable{
				CombineAs: combineAs(models.CustomMetricVariableCombineAsCountAverageDaily),
				CountDimension: &models.CustomMetricVariableCountDimension{
					Type: models.CustomMetricVariableCountDimensionType("label"),
					Key:  "Env",
				},
			},
			want: map[string]attr.Value{
				"combine_as":      types.StringValue("countAverageDaily"),
				"count_dimension": newTestCountDimension(ctx, t, "label", "Env"),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.in.AllocationId = "alloc-a"
			tc.in.Metric = models.CustomMetricVariableMetric{Type: models.CustomMetricVariableMetricTypeBasic, Value: "cost"}

			list, d := buildCustomMetricVariables(ctx, []models.CustomMetricVariable{tc.in})
			if d.HasError() {
				t.Fatalf("buildCustomMetricVariables: %v", d)
			}
			var got []resource_custom_metric.VariablesValue
			if elementDiags := list.ElementsAs(ctx, &got, false); elementDiags.HasError() || len(got) != 1 {
				t.Fatalf("elements = %v, %v", got, elementDiags)
			}
			object, d := got[0].ToObjectValue(ctx)
			if d.HasError() {
				t.Fatalf("ToObjectValue: %v", d)
			}
			gotAttrs := object.Attributes()
			for name, want := range tc.want {
				if !gotAttrs[name].Equal(want) {
					t.Errorf("%s = %v, want %v", name, gotAttrs[name], want)
				}
			}
		})
	}
}

// TestToCustomMetricVariableInputs_WindowAndCountFields checks the JSON of each
// planned variable: a field planned null, empty or unknown is left out, which
// is what resets it on an update, and an empty day selection is never sent.
func TestToCustomMetricVariableInputs_WindowAndCountFields(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	planned := func(overrides map[string]attr.Value) resource_custom_metric.VariablesValue {
		base := map[string]attr.Value{
			"combine_as":   types.StringValue("sum"),
			"data_window":  types.StringValue("reportInterval"),
			"days_of_week": newTestStringList(),
		}
		maps.Copy(base, overrides)
		return newTestCustomMetricVariableWith(ctx, t, base)
	}
	const prefix = `{"allocationId":"alloc-a",`
	const metric = `"metric":{"type":"basic","value":"cost"}`

	cases := []struct {
		name string
		in   resource_custom_metric.VariablesValue
		want string
	}{
		{"defaults", planned(nil), prefix + `"combineAs":"sum","dataWindow":"reportInterval",` + metric + `}`},
		{
			"rolling window with the planned pair",
			planned(map[string]attr.Value{
				"data_window":   types.StringValue("rollingWindow"),
				"window_length": types.Int64Value(7),
				"window_unit":   types.StringValue("day"),
			}),
			prefix + `"combineAs":"sum","dataWindow":"rollingWindow",` + metric + `,"windowLength":7,"windowUnit":"day"}`,
		},
		{
			"rolling window whose pair is still unknown: the API derives it",
			planned(map[string]attr.Value{
				"data_window":   types.StringValue("rollingWindow"),
				"window_length": types.Int64Unknown(),
				"window_unit":   types.StringUnknown(),
			}),
			prefix + `"combineAs":"sum","dataWindow":"rollingWindow",` + metric + `}`,
		},
		{
			"day filter",
			planned(map[string]attr.Value{
				"data_window":  types.StringValue("rollingWindow"),
				"days_of_week": newTestStringList("saturday", "sunday"),
			}),
			prefix + `"combineAs":"sum","dataWindow":"rollingWindow","daysOfWeek":["saturday","sunday"],` + metric + `}`,
		},
		{
			"empty day selection is left out",
			planned(map[string]attr.Value{"data_window": types.StringValue("rollingWindow"), "days_of_week": newTestStringList()}),
			prefix + `"combineAs":"sum","dataWindow":"rollingWindow",` + metric + `}`,
		},
		{
			"unknown day selection is left out",
			planned(map[string]attr.Value{"days_of_week": types.ListUnknown(types.StringType)}),
			prefix + `"combineAs":"sum","dataWindow":"reportInterval",` + metric + `}`,
		},
		{
			"count dimension",
			planned(map[string]attr.Value{
				"combine_as":      types.StringValue("countDistinct"),
				"count_dimension": newTestCountDimension(ctx, t, "fixed", "project_id"),
			}),
			prefix + `"combineAs":"countDistinct","countDimension":{"key":"project_id","type":"fixed"},"dataWindow":"reportInterval",` + metric + `}`,
		},
		{
			"unknown count dimension is left out",
			planned(map[string]attr.Value{
				"combine_as":      types.StringValue("countDistinct"),
				"count_dimension": resource_custom_metric.NewCountDimensionValueUnknown(),
			}),
			prefix + `"combineAs":"countDistinct","dataWindow":"reportInterval",` + metric + `}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			inputs, d := toCustomMetricVariableInputs(ctx, newTestVariablesList(ctx, tc.in))
			if d.HasError() {
				t.Fatalf("toCustomMetricVariableInputs: %v", d)
			}
			if len(inputs) != 1 {
				t.Fatalf("inputs = %d, want 1", len(inputs))
			}
			got, err := json.Marshal(inputs[0])
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("JSON =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}

// TestOverlayCustomMetricVariable_ResolvesUnknownWindowFields checks that the
// overlay fills the Optional+Computed fields that the plan left unknown from
// the response and keeps every planned value.
func TestOverlayCustomMetricVariable_ResolvesUnknownWindowFields(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	resolved := newTestCustomMetricVariableWith(ctx, t, map[string]attr.Value{
		"letter":          types.StringValue("A"),
		"combine_as":      types.StringValue("countDistinct"),
		"data_window":     types.StringValue("rollingWindow"),
		"window_length":   types.Int64Value(7),
		"window_unit":     types.StringValue("day"),
		"days_of_week":    newTestStringList("monday"),
		"count_dimension": newTestCountDimension(ctx, t, "fixed", "project_id"),
	})

	unknown := newTestCustomMetricVariableWith(ctx, t, map[string]attr.Value{
		"letter":          types.StringUnknown(),
		"combine_as":      types.StringValue("countDistinct"),
		"data_window":     types.StringValue("rollingWindow"),
		"window_length":   types.Int64Unknown(),
		"window_unit":     types.StringUnknown(),
		"days_of_week":    types.ListUnknown(types.StringType),
		"count_dimension": resource_custom_metric.NewCountDimensionValueUnknown(),
	})
	if d := overlayCustomMetricVariable(ctx, &resolved, &unknown); d.HasError() {
		t.Fatalf("overlay: %v", d)
	}
	if !unknown.Equal(resolved) {
		t.Errorf("overlaid variable = %v, want %v", unknown, resolved)
	}

	// A planned value wins over the response.
	planned := newTestCustomMetricVariableWith(ctx, t, map[string]attr.Value{
		"letter":          types.StringValue("A"),
		"combine_as":      types.StringValue("countDistinct"),
		"data_window":     types.StringValue("reportInterval"),
		"window_length":   types.Int64Null(),
		"window_unit":     types.StringNull(),
		"days_of_week":    newTestStringList(),
		"count_dimension": resource_custom_metric.NewCountDimensionValueNull(),
	})
	before := planned
	if d := overlayCustomMetricVariable(ctx, &resolved, &planned); d.HasError() {
		t.Fatalf("overlay: %v", d)
	}
	if !planned.Equal(before) {
		t.Errorf("planned variable changed: %v, want %v", planned, before)
	}
}

// newTestWindowConfig builds the configuration of a variables list whose
// elements hold data_window, window_length and window_unit, the attributes the
// window modifiers read.
func newTestWindowConfig(variables ...[3]tftypes.Value) tfsdk.Config {
	s := schema.Schema{Attributes: map[string]schema.Attribute{
		"variables": schema.ListNestedAttribute{
			Optional: true,
			NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"data_window":   schema.StringAttribute{Optional: true},
				"window_length": schema.Int64Attribute{Optional: true},
				"window_unit":   schema.StringAttribute{Optional: true},
			}},
		},
	}}
	elementType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"data_window": tftypes.String, "window_length": tftypes.Number, "window_unit": tftypes.String,
	}}
	elements := make([]tftypes.Value, 0, len(variables))
	for _, v := range variables {
		elements = append(elements, tftypes.NewValue(elementType, map[string]tftypes.Value{
			"data_window": v[0], "window_length": v[1], "window_unit": v[2],
		}))
	}
	rootType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"variables": tftypes.List{ElementType: elementType}}}
	return tfsdk.Config{
		Schema: s,
		Raw: tftypes.NewValue(rootType, map[string]tftypes.Value{
			"variables": tftypes.NewValue(tftypes.List{ElementType: elementType}, elements),
		}),
	}
}

// Configuration values of the window attributes.
var (
	testNullString    = tftypes.NewValue(tftypes.String, nil)
	testUnknownString = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	testNullNumber    = tftypes.NewValue(tftypes.Number, nil)
	testUnknownNumber = tftypes.NewValue(tftypes.Number, tftypes.UnknownValue)
)

func testConfigString(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
func testConfigNumber(v int) tftypes.Value    { return tftypes.NewValue(tftypes.Number, v) }

// TestCustomMetricWindowModifiers is the decision table of the three modifiers
// that plan the window of a variable from its configuration. Each row gives the
// configuration of one variable and what each attribute plans; the
// configured attributes are left as the framework planned them (their config
// value), and an omitted data_window starts from its schema default.
func TestCustomMetricWindowModifiers(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	cases := []struct {
		name         string
		dataWindow   tftypes.Value
		windowLength tftypes.Value
		windowUnit   tftypes.Value

		wantDataWindow types.String
		wantLength     types.Int64
		wantUnit       types.String
	}{
		{
			name:       "nothing configured: report interval",
			dataWindow: testNullString, windowLength: testNullNumber, windowUnit: testNullString,
			wantDataWindow: types.StringValue("reportInterval"), wantLength: types.Int64Null(), wantUnit: types.StringNull(),
		},
		{
			name:       "report interval configured",
			dataWindow: testConfigString("reportInterval"), windowLength: testNullNumber, windowUnit: testNullString,
			wantDataWindow: types.StringValue("reportInterval"), wantLength: types.Int64Null(), wantUnit: types.StringNull(),
		},
		{
			name:       "rolling window configured: the pair follows",
			dataWindow: testConfigString("rollingWindow"), windowLength: testNullNumber, windowUnit: testNullString,
			wantDataWindow: types.StringValue("rollingWindow"), wantLength: types.Int64Value(7), wantUnit: types.StringValue("day"),
		},
		{
			name:       "window_length configured: data_window and the unit follow",
			dataWindow: testNullString, windowLength: testConfigNumber(7), windowUnit: testNullString,
			wantDataWindow: types.StringValue("rollingWindow"), wantLength: types.Int64Value(7), wantUnit: types.StringValue("day"),
		},
		{
			name:       "window_unit configured: data_window and the length follow",
			dataWindow: testNullString, windowLength: testNullNumber, windowUnit: testConfigString("day"),
			wantDataWindow: types.StringValue("rollingWindow"), wantLength: types.Int64Value(7), wantUnit: types.StringValue("day"),
		},
		// An unknown pair attribute may resolve to null, so the window is not
		// decided yet: planning rollingWindow/7/day now could contradict the
		// applied value.
		{
			name:       "window_length unknown: the window is deferred",
			dataWindow: testNullString, windowLength: testUnknownNumber, windowUnit: testNullString,
			wantDataWindow: types.StringUnknown(), wantLength: types.Int64Unknown(), wantUnit: types.StringUnknown(),
		},
		{
			name:       "window_unit unknown: the window is deferred",
			dataWindow: testNullString, windowLength: testNullNumber, windowUnit: testUnknownString,
			wantDataWindow: types.StringUnknown(), wantLength: types.Int64Unknown(), wantUnit: types.StringUnknown(),
		},
		{
			name:       "both pair attributes unknown: the window is deferred",
			dataWindow: testNullString, windowLength: testUnknownNumber, windowUnit: testUnknownString,
			wantDataWindow: types.StringUnknown(), wantLength: types.Int64Unknown(), wantUnit: types.StringUnknown(),
		},
		{
			name:       "window_length known, window_unit unknown: the known value selects the rolling window",
			dataWindow: testNullString, windowLength: testConfigNumber(7), windowUnit: testUnknownString,
			wantDataWindow: types.StringValue("rollingWindow"), wantLength: types.Int64Value(7), wantUnit: types.StringUnknown(),
		},
		{
			name:       "window_unit known, window_length unknown: the known value selects the rolling window",
			dataWindow: testNullString, windowLength: testUnknownNumber, windowUnit: testConfigString("day"),
			wantDataWindow: types.StringValue("rollingWindow"), wantLength: types.Int64Unknown(), wantUnit: types.StringValue("day"),
		},
		{
			name:       "rolling window configured, window_length unknown: the rolling window stands",
			dataWindow: testConfigString("rollingWindow"), windowLength: testUnknownNumber, windowUnit: testNullString,
			wantDataWindow: types.StringValue("rollingWindow"), wantLength: types.Int64Unknown(), wantUnit: types.StringValue("day"),
		},
		{
			name:       "report interval configured, window_length unknown: the pair is deferred",
			dataWindow: testConfigString("reportInterval"), windowLength: testUnknownNumber, windowUnit: testNullString,
			wantDataWindow: types.StringValue("reportInterval"), wantLength: types.Int64Unknown(), wantUnit: types.StringUnknown(),
		},
		{
			name:       "data_window unknown: the pair is deferred",
			dataWindow: testUnknownString, windowLength: testNullNumber, windowUnit: testNullString,
			wantDataWindow: types.StringUnknown(), wantLength: types.Int64Unknown(), wantUnit: types.StringUnknown(),
		},
		{
			name:       "pair next to an explicit report interval: left to the validator",
			dataWindow: testConfigString("reportInterval"), windowLength: testConfigNumber(7), windowUnit: testNullString,
			wantDataWindow: types.StringValue("reportInterval"), wantLength: types.Int64Value(7), wantUnit: types.StringValue("day"),
		},
	}

	// The variable under test is the second element; the first one selects the
	// other window, so reading the wrong element fails every row.
	other := [3]tftypes.Value{testConfigString("rollingWindow"), testNullNumber, testNullString}
	otherNot := [3]tftypes.Value{testNullString, testNullNumber, testNullString}

	for _, tc := range cases {
		for _, index := range []int{0, 1} {
			t.Run(fmt.Sprintf("%s (element %d)", tc.name, index), func(t *testing.T) {
				t.Parallel()
				variable := [3]tftypes.Value{tc.dataWindow, tc.windowLength, tc.windowUnit}
				var config tfsdk.Config
				if index == 0 {
					config = newTestWindowConfig(variable, other)
				} else {
					config = newTestWindowConfig(otherNot, variable)
				}
				elementPath := path.Root("variables").AtListIndex(index)

				stringConfig := func(v tftypes.Value) types.String {
					if v.IsNull() {
						return types.StringNull()
					}
					if !v.IsKnown() {
						return types.StringUnknown()
					}
					var s string
					if err := v.As(&s); err != nil {
						t.Fatal(err)
					}
					return types.StringValue(s)
				}
				int64Config := func(v tftypes.Value) types.Int64 {
					if v.IsNull() {
						return types.Int64Null()
					}
					if !v.IsKnown() {
						return types.Int64Unknown()
					}
					var n big.Float
					if err := v.As(&n); err != nil {
						t.Fatal(err)
					}
					value, _ := n.Int64()
					return types.Int64Value(value)
				}

				// data_window: the framework plans the default when it is omitted.
				dwConfig := stringConfig(tc.dataWindow)
				dwPlan := dwConfig
				if dwConfig.IsNull() {
					dwPlan = types.StringValue("reportInterval")
				}
				dwResp := &planmodifier.StringResponse{PlanValue: dwPlan}
				customMetricDataWindowFromWindowPair().PlanModifyString(ctx, planmodifier.StringRequest{
					Path: elementPath.AtName("data_window"), Config: config, ConfigValue: dwConfig, PlanValue: dwPlan,
				}, dwResp)
				assertWindowPlan(t, "data_window", dwResp.Diagnostics, dwResp.PlanValue, tc.wantDataWindow)

				// window_length: Optional+Computed without default plans unknown.
				wlConfig := int64Config(tc.windowLength)
				wlPlan := wlConfig
				if wlConfig.IsNull() {
					wlPlan = types.Int64Unknown()
				}
				wlResp := &planmodifier.Int64Response{PlanValue: wlPlan}
				customMetricWindowLengthFromDataWindow().PlanModifyInt64(ctx, planmodifier.Int64Request{
					Path: elementPath.AtName("window_length"), Config: config, ConfigValue: wlConfig, PlanValue: wlPlan,
				}, wlResp)
				assertWindowPlan(t, "window_length", wlResp.Diagnostics, wlResp.PlanValue, tc.wantLength)

				wuConfig := stringConfig(tc.windowUnit)
				wuPlan := wuConfig
				if wuConfig.IsNull() {
					wuPlan = types.StringUnknown()
				}
				wuResp := &planmodifier.StringResponse{PlanValue: wuPlan}
				customMetricWindowUnitFromDataWindow().PlanModifyString(ctx, planmodifier.StringRequest{
					Path: elementPath.AtName("window_unit"), Config: config, ConfigValue: wuConfig, PlanValue: wuPlan,
				}, wuResp)
				assertWindowPlan(t, "window_unit", wuResp.Diagnostics, wuResp.PlanValue, tc.wantUnit)
			})
		}
	}
}

func assertWindowPlan(t *testing.T, name string, diags diag.Diagnostics, got, want attr.Value) {
	t.Helper()
	if diags.HasError() {
		t.Fatalf("%s: unexpected diagnostics: %v", name, diags)
	}
	if !got.Equal(want) {
		t.Errorf("%s plan = %v, want %v", name, got, want)
	}
}

// TestUseNullForUnknownCustomMetricDaysOfWeekWhenConfigNull: an omitted
// days_of_week plans [] whatever the plan and state hold, and a configured one
// is left alone.
func TestUseNullForUnknownCustomMetricDaysOfWeekWhenConfigNull(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	cases := []struct {
		name   string
		config types.List
		plan   types.List
		state  types.List
		want   types.List
	}{
		{"omitted on create", types.ListNull(types.StringType), types.ListUnknown(types.StringType), types.ListNull(types.StringType), newTestStringList()},
		{"omitted, prior days", types.ListNull(types.StringType), newTestStringList("monday"), newTestStringList("monday"), newTestStringList()},
		{"omitted, no change", types.ListNull(types.StringType), newTestStringList(), newTestStringList(), newTestStringList()},
		{"configured", newTestStringList("saturday"), newTestStringList("saturday"), newTestStringList("monday"), newTestStringList("saturday")},
		{"configured empty", newTestStringList(), newTestStringList(), newTestStringList("monday"), newTestStringList()},
		{"unknown reference", types.ListUnknown(types.StringType), types.ListUnknown(types.StringType), newTestStringList(), types.ListUnknown(types.StringType)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			resp := &planmodifier.ListResponse{PlanValue: tc.plan}
			useNullForUnknownCustomMetricDaysOfWeekWhenConfigNull().PlanModifyList(ctx, planmodifier.ListRequest{
				Path: path.Root("variables").AtListIndex(0).AtName("days_of_week"), ConfigValue: tc.config, PlanValue: tc.plan, StateValue: tc.state,
			}, resp)
			assertWindowPlan(t, "days_of_week", resp.Diagnostics, resp.PlanValue, tc.want)
		})
	}
}

type validatorWant struct {
	summary string
	path    path.Path
}

func assertValidatorDiagnostics(t *testing.T, got diag.Diagnostics, want []validatorWant) {
	t.Helper()
	if len(got) != len(want) || got.ErrorsCount() != len(want) {
		t.Fatalf("diagnostics = %v, want %d errors", got, len(want))
	}
	for i, w := range want {
		withPath, ok := got[i].(diag.DiagnosticWithPath)
		if got[i].Summary() != w.summary || !ok || !withPath.Path().Equal(w.path) {
			t.Errorf("diagnostic %d = %q at %v, want %q at %v", i, got[i].Summary(), got[i], w.summary, w.path)
		}
	}
}

func TestCustomMetricVariablesValidator(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	str := types.StringValue
	variable := func(overrides map[string]attr.Value) resource_custom_metric.VariablesValue {
		return newTestCustomMetricVariableWith(ctx, t, overrides)
	}
	at := func(i int, name string) path.Path { return path.Root("variables").AtListIndex(i).AtName(name) }
	dataWindowConflict := "Conflicting Data Window"
	dayFilter := "Day Filter Without Rolling Window"
	countDimension := "Count Dimension Without Counting"
	dimension := newTestCountDimension(ctx, t, "fixed", "project_id")

	cases := []struct {
		name      string
		variables []resource_custom_metric.VariablesValue
		want      []validatorWant
	}{
		{"defaults", []resource_custom_metric.VariablesValue{variable(nil)}, nil},
		{
			"report interval with window_length",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"data_window": str("reportInterval"), "window_length": types.Int64Value(7)})},
			[]validatorWant{{dataWindowConflict, at(0, "data_window")}},
		},
		{
			"report interval with window_unit",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"data_window": str("reportInterval"), "window_unit": str("day")})},
			[]validatorWant{{dataWindowConflict, at(0, "data_window")}},
		},
		{
			"report interval with the whole pair reports both",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"data_window": str("reportInterval"), "window_length": types.Int64Value(7), "window_unit": str("day")})},
			[]validatorWant{{dataWindowConflict, at(0, "data_window")}, {dataWindowConflict, at(0, "data_window")}},
		},
		{
			"report interval with an unknown window_length is deferred",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"data_window": str("reportInterval"), "window_length": types.Int64Unknown()})},
			nil,
		},
		{
			"unknown data_window with the pair is deferred",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"data_window": types.StringUnknown(), "window_length": types.Int64Value(7)})},
			nil,
		},
		{
			"rolling window with the pair",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"data_window": str("rollingWindow"), "window_length": types.Int64Value(7), "window_unit": str("day")})},
			nil,
		},
		{
			"days without a rolling window",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"days_of_week": newTestStringList("monday")})},
			[]validatorWant{{dayFilter, at(0, "days_of_week")}},
		},
		{
			"days next to an explicit report interval",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"data_window": str("reportInterval"), "days_of_week": newTestStringList("monday")})},
			[]validatorWant{{dayFilter, at(0, "days_of_week")}},
		},
		{
			"days with a rolling window",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"data_window": str("rollingWindow"), "days_of_week": newTestStringList("monday")})},
			nil,
		},
		{
			"days with the pair and no data_window",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"window_length": types.Int64Value(7), "days_of_week": newTestStringList("monday")})},
			nil,
		},
		{
			"days with an unknown data_window are deferred",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"data_window": types.StringUnknown(), "days_of_week": newTestStringList("monday")})},
			nil,
		},
		{
			"empty days need no rolling window",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"days_of_week": newTestStringList()})},
			nil,
		},
		{
			"unknown days are deferred",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"days_of_week": types.ListUnknown(types.StringType)})},
			nil,
		},
		{
			"count dimension on the default combine_as",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"count_dimension": dimension})},
			[]validatorWant{{countDimension, at(0, "count_dimension")}},
		},
		{
			"count dimension on average",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"combine_as": str("average"), "count_dimension": dimension})},
			[]validatorWant{{countDimension, at(0, "count_dimension")}},
		},
		{
			"count dimension on countDistinct",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"combine_as": str("countDistinct"), "count_dimension": dimension})},
			nil,
		},
		{
			"count dimension on countAverageDaily",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"combine_as": str("countAverageDaily"), "count_dimension": dimension})},
			nil,
		},
		{
			"count dimension with an unknown combine_as is deferred",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"combine_as": types.StringUnknown(), "count_dimension": dimension})},
			nil,
		},
		{
			"unknown count dimension is deferred",
			[]resource_custom_metric.VariablesValue{variable(map[string]attr.Value{"count_dimension": resource_custom_metric.NewCountDimensionValueUnknown()})},
			nil,
		},
		{
			// A configured pair selects the rolling window, so the day-filter
			// rule and the conflict rule cannot fire on one variable: spread
			// the three rules over two variables.
			"every rule, over two variables",
			[]resource_custom_metric.VariablesValue{
				variable(map[string]attr.Value{"data_window": str("reportInterval"), "window_length": types.Int64Value(7)}),
				variable(map[string]attr.Value{
					"days_of_week":    newTestStringList("monday"),
					"count_dimension": dimension,
				}),
			},
			[]validatorWant{{dataWindowConflict, at(0, "data_window")}, {dayFilter, at(1, "days_of_week")}, {countDimension, at(1, "count_dimension")}},
		},
		{
			"a valid first variable does not hide errors in the second",
			[]resource_custom_metric.VariablesValue{
				variable(nil),
				variable(map[string]attr.Value{"days_of_week": newTestStringList("monday")}),
			},
			[]validatorWant{{dayFilter, at(1, "days_of_week")}},
		},
		{
			"an unknown variable is skipped",
			[]resource_custom_metric.VariablesValue{resource_custom_metric.NewVariablesValueUnknown(), variable(nil)},
			nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			resp := &validator.ListResponse{}
			customMetricVariablesValidator{}.ValidateList(ctx, validator.ListRequest{
				Path:        path.Root("variables"),
				ConfigValue: newTestVariablesList(ctx, tc.variables...),
			}, resp)
			assertValidatorDiagnostics(t, resp.Diagnostics, tc.want)
		})
	}

	for name, value := range map[string]types.List{
		"null list":    types.ListNull(resource_custom_metric.VariablesValue{}.Type(ctx)),
		"unknown list": types.ListUnknown(resource_custom_metric.VariablesValue{}.Type(ctx)),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resp := &validator.ListResponse{}
			customMetricVariablesValidator{}.ValidateList(ctx, validator.ListRequest{Path: path.Root("variables"), ConfigValue: value}, resp)
			assertValidatorDiagnostics(t, resp.Diagnostics, nil)
		})
	}
}

func TestCustomMetricDaysOfWeekValidator(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	allDays := []string{"friday", "monday", "tuesday", "wednesday", "thursday", "saturday", "sunday"}
	daysPath := path.Root("variables").AtListIndex(0).AtName("days_of_week")
	allSelected := []validatorWant{{"All Days Selected", daysPath}}

	withElements := func(elements ...attr.Value) types.List { return types.ListValueMust(types.StringType, elements) }
	strings := func(values ...string) []attr.Value {
		out := make([]attr.Value, 0, len(values))
		for _, v := range values {
			out = append(out, types.StringValue(v))
		}
		return out
	}

	cases := []struct {
		name  string
		value types.List
		want  []validatorWant
	}{
		{"null", types.ListNull(types.StringType), nil},
		{"unknown", types.ListUnknown(types.StringType), nil},
		{"empty", withElements(), nil},
		{"weekend", withElements(strings("saturday", "sunday")...), nil},
		{"six days", withElements(strings(allDays[:6]...)...), nil},
		{"all seven days, in any order", withElements(strings(allDays...)...), allSelected},
		{"all seven days, with a repeat", withElements(strings(append([]string{"monday"}, allDays...)...)...), allSelected},
		{"six days and an unknown element are deferred", withElements(append(strings(allDays[:6]...), types.StringUnknown())...), nil},
		{"all seven days and an unknown element are deferred", withElements(append(strings(allDays...), types.StringUnknown())...), nil},
		{"six days and a null element", withElements(append(strings(allDays[:6]...), types.StringNull())...), nil},
		{"seven entries that repeat days", withElements(strings("monday", "monday", "monday", "monday", "monday", "monday", "monday")...), nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			resp := &validator.ListResponse{}
			customMetricDaysOfWeekValidator{}.ValidateList(ctx, validator.ListRequest{Path: daysPath, ConfigValue: tc.value}, resp)
			assertValidatorDiagnostics(t, resp.Diagnostics, tc.want)
		})
	}
}

// TestCustomMetricDayNamesMatchSpec keeps the day list of the all-seven-days
// validator equal to the CustomMetricVariableDayName enum of the spec.
func TestCustomMetricDayNamesMatchSpec(t *testing.T) {
	t.Parallel()
	got := slices.Sorted(slices.Values(customMetricDayNameValues))
	assertSameValues(t, "customMetricDayNameValues", got, modelsEnumValues(t, "CustomMetricVariableDayName"))
}
