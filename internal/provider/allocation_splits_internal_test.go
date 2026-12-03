package provider

import (
	"encoding/json"
	"math/big"
	"strconv"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_allocation"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// splitTestTarget builds a target; nil id or value means null. A value is held the
// way a configuration literal is (decimal), which is what Read must produce too.
func splitTestTarget(t *testing.T, targetType string, id *string, value *float64) resource_allocation.TargetsValue {
	t.Helper()
	return resource_allocation.NewTargetsValueMust(resource_allocation.TargetsValue{}.AttributeTypes(t.Context()), map[string]attr.Value{
		"id":    types.StringPointerValue(id),
		"type":  types.StringValue(targetType),
		"value": configFloat64(t, value),
	})
}

// configFloat64 is the Float64 a configuration literal of v decodes to: Terraform
// parses number literals at 512-bit precision, not as a float64.
func configFloat64(t *testing.T, v *float64) types.Float64 {
	t.Helper()
	if v == nil {
		return types.Float64Null()
	}
	bf, _, err := big.ParseFloat(strconv.FormatFloat(*v, 'g', -1, 64), 10, 512, big.ToNearestEven)
	if err != nil {
		t.Fatal(err)
	}
	val, err := types.Float64Type.ValueFromTerraform(t.Context(), tftypes.NewValue(tftypes.Number, bf))
	if err != nil {
		t.Fatal(err)
	}
	return val.(types.Float64)
}

func TestFloat64DecimalValue(t *testing.T) {
	for _, v := range []float64{0.3, 0.7, 0.1, 0.2, 0.5, 1, 0, 0.3333333333333333} {
		t.Run(strconv.FormatFloat(v, 'g', -1, 64), func(t *testing.T) {
			got, diags := float64DecimalValue(t.Context(), &v)
			if diags.HasError() {
				t.Fatalf("float64DecimalValue: %v", diags)
			}
			if want := configFloat64(t, &v); !got.Equal(want) {
				t.Errorf("got %s, want the configuration form %s", got, want)
			}
			if got.ValueFloat64() != v {
				t.Errorf("ValueFloat64() = %v, want %v", got.ValueFloat64(), v)
			}
		})
	}
	// The binary float64 is a different number unless it is exact in binary.
	binary := types.Float64Value(0.3)
	if decimal := configFloat64(t, new(0.3)); binary.Equal(decimal) {
		t.Fatal("types.Float64Value(0.3) equals the configuration 0.3; the helper would not be needed")
	}
	got, diags := float64DecimalValue(t.Context(), nil)
	if diags.HasError() || !got.IsNull() {
		t.Errorf("nil: got %s, %v; want null", got, diags)
	}
}

func splitTestOrigin(t *testing.T, originType string, id attr.Value) resource_allocation.OriginValue {
	t.Helper()
	return resource_allocation.NewOriginValueMust(resource_allocation.OriginValue{}.AttributeTypes(t.Context()), map[string]attr.Value{
		"id":   id,
		"type": types.StringValue(originType),
	})
}

func splitTestDriver(t *testing.T, driverType, value string) resource_allocation.DriverValue {
	t.Helper()
	return resource_allocation.NewDriverValueMust(resource_allocation.DriverValue{}.AttributeTypes(t.Context()), map[string]attr.Value{
		"type":  types.StringValue(driverType),
		"value": types.StringValue(value),
	})
}

func splitTestSplit(t *testing.T, mode string, driver resource_allocation.DriverValue, origin resource_allocation.OriginValue, targets ...resource_allocation.TargetsValue) resource_allocation.SplitsValue {
	t.Helper()
	ctx := t.Context()
	elems := make([]attr.Value, len(targets))
	for i, target := range targets {
		elems[i] = target
	}
	return resource_allocation.NewSplitsValueMust(resource_allocation.SplitsValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"driver":  driver,
		"mode":    types.StringValue(mode),
		"origin":  origin,
		"targets": types.ListValueMust(resource_allocation.TargetsValue{}.Type(ctx), elems),
	})
}

func splitTestList(t *testing.T, splits ...resource_allocation.SplitsValue) types.List {
	t.Helper()
	elems := make([]attr.Value, len(splits))
	for i, split := range splits {
		elems[i] = split
	}
	return types.ListValueMust(resource_allocation.SplitsValue{}.Type(t.Context()), elems)
}

// splitTestPlans returns the two splits used by the request and mapping tests, built
// fresh on every call so an expectation never shares a value with the input.
func splitTestPlans(t *testing.T) (custom, proportional resource_allocation.SplitsValue) {
	t.Helper()
	custom = splitTestSplit(t, "custom", resource_allocation.NewDriverValueNull(),
		splitTestOrigin(t, "unallocated", types.StringNull()),
		splitTestTarget(t, "allocation_rule", new("rule-a"), new(0.3)),
		splitTestTarget(t, "allocation_rule", new("rule-b"), new(0.7)),
	)
	proportional = splitTestSplit(t, "proportional", splitTestDriver(t, "basic", "usage"),
		splitTestOrigin(t, "allocation_rule", types.StringValue("rule-a")),
		splitTestTarget(t, "allocation_rule", new("rule-b"), nil),
		splitTestTarget(t, "unallocated", nil, nil),
	)
	return custom, proportional
}

// splitTestAPISplits is the API form of splitTestPlans.
func splitTestAPISplits() []models.AllocationSplit {
	return []models.AllocationSplit{
		{
			Mode:   models.AllocationSplitModeCustom,
			Origin: models.AllocationSplitOrigin{Type: models.AllocationSplitOriginTypeUnallocated},
			Targets: []models.AllocationSplitTarget{
				{Type: models.AllocationSplitTargetTypeAllocationRule, Id: new("rule-a"), Value: new(0.3)},
				{Type: models.AllocationSplitTargetTypeAllocationRule, Id: new("rule-b"), Value: new(0.7)},
			},
		},
		{
			Mode:   models.AllocationSplitModeProportional,
			Driver: &models.AllocationSplitDriver{Type: models.AllocationSplitDriverTypeBasic, Value: "usage"},
			Origin: models.AllocationSplitOrigin{Type: models.AllocationSplitOriginTypeAllocationRule, Id: new("rule-a")},
			Targets: []models.AllocationSplitTarget{
				{Type: models.AllocationSplitTargetTypeAllocationRule, Id: new("rule-b")},
				{Type: models.AllocationSplitTargetTypeUnallocated},
			},
		},
	}
}

// splitTestGroupPlan is a group plan with one select rule and the given splits.
func splitTestGroupPlan(t *testing.T, splits types.List) *allocationResourceModel {
	t.Helper()
	rule := modifyPlanTestRule(t, map[string]attr.Value{
		"action":      types.StringValue("select"),
		"name":        types.StringNull(),
		"description": types.StringNull(),
		"formula":     types.StringNull(),
		"components":  types.ListNull(resource_allocation.ComponentsValue{}.Type(t.Context())),
		"id":          types.StringValue("rule-a"),
	})
	plan := modifyPlanTestModel(t, []attr.Value{rule}, modifyPlanTestTimeouts(t, modifyPlanTestSchema(t)))
	plan.UnallocatedCosts = types.StringValue("Other")
	plan.Splits = splits
	return &plan
}

// requestSplitsJSON returns the "splits" member of the JSON body, and whether it is present.
func requestSplitsJSON(t *testing.T, body any) (json.RawMessage, bool) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	v, ok := fields["splits"]
	return v, ok
}

func TestAllocationSplits_UpdateRequest(t *testing.T) {
	ctx := t.Context()
	elemType := resource_allocation.SplitsValue{}.Type(ctx)
	wantFull, err := json.Marshal(splitTestAPISplits())
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		splits      func(t *testing.T) types.List
		wantPresent bool
		wantJSON    string
	}{
		{
			name: "known splits are sent in order with only the fields that are set",
			splits: func(t *testing.T) types.List {
				custom, proportional := splitTestPlans(t)
				return splitTestList(t, custom, proportional)
			},
			wantPresent: true,
			wantJSON:    string(wantFull),
		},
		{
			name:        "empty list clears",
			splits:      func(*testing.T) types.List { return types.ListValueMust(elemType, []attr.Value{}) },
			wantPresent: true,
			wantJSON:    `[]`,
		},
		{
			// The API keeps the stored splits for an explicit null, so null clears with [].
			name:        "null plan clears with an empty list",
			splits:      func(*testing.T) types.List { return types.ListNull(elemType) },
			wantPresent: true,
			wantJSON:    `[]`,
		},
		{
			name:        "unknown plan is left out (keep)",
			splits:      func(*testing.T) types.List { return types.ListUnknown(elemType) },
			wantPresent: false,
		},
		{
			name: "unknown origin id and target value are left out, not sent as zero values",
			splits: func(t *testing.T) types.List {
				ctx := t.Context()
				split := resource_allocation.NewSplitsValueMust(resource_allocation.SplitsValue{}.AttributeTypes(ctx), map[string]attr.Value{
					"driver": resource_allocation.NewDriverValueUnknown(),
					"mode":   types.StringValue("even"),
					"origin": splitTestOrigin(t, "unallocated", types.StringUnknown()),
					"targets": types.ListValueMust(resource_allocation.TargetsValue{}.Type(ctx), []attr.Value{
						resource_allocation.NewTargetsValueMust(resource_allocation.TargetsValue{}.AttributeTypes(ctx), map[string]attr.Value{
							"id":    types.StringValue("rule-b"),
							"type":  types.StringValue("allocation_rule"),
							"value": types.Float64Unknown(),
						}),
					}),
				})
				return splitTestList(t, split)
			},
			wantPresent: true,
			wantJSON:    `[{"mode":"even","origin":{"type":"unallocated"},"targets":[{"id":"rule-b","type":"allocation_rule"}]}]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := splitTestGroupPlan(t, tt.splits(t))
			req, diags := plan.toUpdateRequest(t.Context())
			if diags.HasError() {
				t.Fatalf("toUpdateRequest: %v", diags)
			}
			got, present := requestSplitsJSON(t, req)
			if present != tt.wantPresent {
				t.Fatalf("splits present = %v, want %v (body splits: %s)", present, tt.wantPresent, got)
			}
			if !tt.wantPresent {
				return
			}
			assertJSONEqual(t, got, tt.wantJSON)
		})
	}
}

func TestAllocationSplits_SingleNeverSendsSplits(t *testing.T) {
	ctx := t.Context()
	elemType := resource_allocation.SplitsValue{}.Type(ctx)
	custom, _ := splitTestPlans(t)
	for name, splits := range map[string]types.List{
		"null":    types.ListNull(elemType),
		"empty":   types.ListValueMust(elemType, []attr.Value{}),
		"unknown": types.ListUnknown(elemType),
		"known":   splitTestList(t, custom),
	} {
		t.Run(name, func(t *testing.T) {
			plan := singleRulePlan(t, resource_allocation.NewValueExtractionValueNull(), types.ListNull(resource_allocation.ValidityPeriodsValue{}.Type(t.Context())))
			plan.Splits = splits
			req, diags := plan.toUpdateRequest(t.Context())
			if diags.HasError() {
				t.Fatalf("toUpdateRequest: %v", diags)
			}
			if got, present := requestSplitsJSON(t, req); present {
				t.Errorf("single allocation update sends splits %s; the API rejects the field on singles", got)
			}
		})
	}
}

func TestAllocationSplits_CreateRequest(t *testing.T) {
	ctx := t.Context()
	elemType := resource_allocation.SplitsValue{}.Type(ctx)
	wantFull, err := json.Marshal(splitTestAPISplits())
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		splits      func(t *testing.T) types.List
		wantPresent bool
	}{
		{"known splits are sent", func(t *testing.T) types.List {
			custom, proportional := splitTestPlans(t)
			return splitTestList(t, custom, proportional)
		}, true},
		{"empty list is left out", func(*testing.T) types.List { return types.ListValueMust(elemType, []attr.Value{}) }, false},
		{"unknown is left out", func(*testing.T) types.List { return types.ListUnknown(elemType) }, false},
		{"null is left out", func(*testing.T) types.List { return types.ListNull(elemType) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := splitTestGroupPlan(t, tt.splits(t))
			req, diags := plan.toCreateRequest(t.Context())
			if diags.HasError() {
				t.Fatalf("toCreateRequest: %v", diags)
			}
			got, present := requestSplitsJSON(t, req)
			if present != tt.wantPresent {
				t.Fatalf("splits present = %v, want %v (body splits: %s)", present, tt.wantPresent, got)
			}
			if tt.wantPresent {
				assertJSONEqual(t, got, string(wantFull))
			}
		})
	}
}

func TestAllocationSplits_MapToModel(t *testing.T) {
	ctx := t.Context()
	elemType := resource_allocation.SplitsValue{}.Type(ctx)
	apiSplits := splitTestAPISplits()
	emptySplits := []models.AllocationSplit{}

	tests := []struct {
		name    string
		splits  *[]models.AllocationSplit
		isGroup bool
		want    func(t *testing.T) types.List
	}{
		{"group with splits", &apiSplits, true, func(t *testing.T) types.List {
			custom, proportional := splitTestPlans(t)
			return splitTestList(t, custom, proportional)
		}},
		{"group without splits reads as []", nil, true, func(*testing.T) types.List { return types.ListValueMust(elemType, []attr.Value{}) }},
		{"group with an empty list reads as []", &emptySplits, true, func(*testing.T) types.List { return types.ListValueMust(elemType, []attr.Value{}) }},
		{"single reads as null", nil, false, func(*testing.T) types.List { return types.ListNull(elemType) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, diags := toAllocationSplitsListValue(t.Context(), tt.splits, tt.isGroup)
			if diags.HasError() {
				t.Fatalf("toAllocationSplitsListValue: %v", diags)
			}
			if want := tt.want(t); !got.Equal(want) {
				t.Errorf("splits = %s, want %s", got, want)
			}
		})
	}

	// mapAllocationToModel decides group vs single from the response.
	t.Run("mapAllocationToModel", func(t *testing.T) {
		groupType := models.AllocationAllocationTypeGroup
		singleType := models.AllocationAllocationTypeSingle
		for name, tc := range map[string]struct {
			resp *models.Allocation
			want types.List
		}{
			"group without splits": {&models.Allocation{Id: new("g"), AllocationType: &groupType}, types.ListValueMust(elemType, []attr.Value{})},
			"single":               {&models.Allocation{Id: new("s"), AllocationType: &singleType, Rule: valueToNullable(models.AllocationRule{Formula: "A", Components: []models.AllocationComponent{}})}, types.ListNull(elemType)},
			"single without type":  {&models.Allocation{Id: new("s"), Rule: valueToNullable(models.AllocationRule{Formula: "A", Components: []models.AllocationComponent{}})}, types.ListNull(elemType)},
		} {
			t.Run(name, func(t *testing.T) {
				var state allocationResourceModel
				state.Rules = types.ListNull(resource_allocation.RulesValue{}.Type(t.Context()))
				state.Rule = resource_allocation.NewRuleValueNull()
				if diags := mapAllocationToModel(t.Context(), nil, tc.resp, &state); diags.HasError() {
					t.Fatalf("mapAllocationToModel: %v", diags)
				}
				if !state.Splits.Equal(tc.want) {
					t.Errorf("splits = %s, want %s", state.Splits, tc.want)
				}
			})
		}
	})
}

func TestAllocationSplits_Overlay(t *testing.T) {
	ctx := t.Context()
	elemType := resource_allocation.SplitsValue{}.Type(ctx)
	apiSplits := splitTestAPISplits()
	resp := ownershipGroupResponse("rule-a")
	resp.Id = new("group-123")
	resp.Splits = &apiSplits

	t.Run("unknown splits resolve from the response", func(t *testing.T) {
		plan := splitTestGroupPlan(t, types.ListUnknown(elemType))
		if diags := (&allocationResource{}).overlayAllocationComputedFields(t.Context(), resp, plan); diags.HasError() {
			t.Fatalf("overlay: %v", diags)
		}
		custom, proportional := splitTestPlans(t)
		if want := splitTestList(t, custom, proportional); !plan.Splits.Equal(want) {
			t.Errorf("splits = %s, want %s", plan.Splits, want)
		}
	})

	t.Run("unknown element fields resolve, known ones are kept", func(t *testing.T) {
		ctx := t.Context()
		// The planned proportional split leaves its driver, origin id and target
		// value unknown; a known configured value must survive the overlay even
		// where it differs from the response.
		planned := resource_allocation.NewSplitsValueMust(resource_allocation.SplitsValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"driver": resource_allocation.NewDriverValueUnknown(),
			"mode":   types.StringValue("proportional"),
			"origin": splitTestOrigin(t, "allocation_rule", types.StringUnknown()),
			"targets": types.ListValueMust(resource_allocation.TargetsValue{}.Type(ctx), []attr.Value{
				resource_allocation.NewTargetsValueMust(resource_allocation.TargetsValue{}.AttributeTypes(ctx), map[string]attr.Value{
					"id":    types.StringValue("rule-b"),
					"type":  types.StringValue("allocation_rule"),
					"value": types.Float64Unknown(),
				}),
				splitTestTarget(t, "unallocated", nil, nil),
			}),
		})
		custom, _ := splitTestPlans(t)
		plan := splitTestGroupPlan(t, splitTestList(t, custom, planned))
		if diags := (&allocationResource{}).overlayAllocationComputedFields(ctx, resp, plan); diags.HasError() {
			t.Fatalf("overlay: %v", diags)
		}
		wantCustom, wantProportional := splitTestPlans(t)
		if want := splitTestList(t, wantCustom, wantProportional); !plan.Splits.Equal(want) {
			t.Errorf("splits = %s, want %s", plan.Splits, want)
		}
	})

	t.Run("known empty list is kept", func(t *testing.T) {
		plan := splitTestGroupPlan(t, types.ListValueMust(elemType, []attr.Value{}))
		if diags := (&allocationResource{}).overlayAllocationComputedFields(t.Context(), resp, plan); diags.HasError() {
			t.Fatalf("overlay: %v", diags)
		}
		if want := types.ListValueMust(elemType, []attr.Value{}); !plan.Splits.Equal(want) {
			t.Errorf("splits = %s, want %s", plan.Splits, want)
		}
	})
}
