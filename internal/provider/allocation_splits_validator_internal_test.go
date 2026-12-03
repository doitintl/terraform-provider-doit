package provider

import (
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_allocation"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type splitValidatorWant struct {
	summary string
	path    path.Path
}

func TestAllocationSplitsValidator(t *testing.T) {
	ctx := t.Context()
	root := path.Root("splits")
	at := func(i int) path.Path { return root.AtListIndex(i) }
	noDriver := resource_allocation.NewDriverValueNull()

	// split builds a split whose mode, origin id and target fields may be unknown.
	split := func(t *testing.T, mode types.String, driver resource_allocation.DriverValue, origin resource_allocation.OriginValue, targets types.List) attr.Value {
		t.Helper()
		return resource_allocation.NewSplitsValueMust(resource_allocation.SplitsValue{}.AttributeTypes(t.Context()), map[string]attr.Value{
			"driver": driver, "mode": mode, "origin": origin, "targets": targets,
		})
	}
	target := func(t *testing.T, targetType types.String, id types.String, value types.Float64) attr.Value {
		t.Helper()
		return resource_allocation.NewTargetsValueMust(resource_allocation.TargetsValue{}.AttributeTypes(t.Context()), map[string]attr.Value{
			"id": id, "type": targetType, "value": value,
		})
	}
	targets := func(t *testing.T, elems ...attr.Value) types.List {
		t.Helper()
		return types.ListValueMust(resource_allocation.TargetsValue{}.Type(t.Context()), elems)
	}
	origin := func(t *testing.T, originType, id types.String) resource_allocation.OriginValue {
		t.Helper()
		return resource_allocation.NewOriginValueMust(resource_allocation.OriginValue{}.AttributeTypes(t.Context()), map[string]attr.Value{
			"id": id, "type": originType,
		})
	}
	str := types.StringValue
	ruleType, unallocType := str("allocation_rule"), str("unallocated")
	null, unknown := types.StringNull(), types.StringUnknown()
	noValue := types.Float64Null()

	validCustom := func(t *testing.T) attr.Value {
		return split(t, str("custom"), noDriver, origin(t, unallocType, null),
			targets(t, target(t, ruleType, str("a"), types.Float64Value(0.3)), target(t, ruleType, str("b"), types.Float64Value(0.7))))
	}
	validProportional := func(t *testing.T) attr.Value {
		return split(t, str("proportional"), splitTestDriver(t, "basic", "usage"), origin(t, ruleType, str("a")),
			targets(t, target(t, ruleType, str("b"), noValue), target(t, unallocType, null, noValue)))
	}
	// driverOnEven is invalid only because of its driver.
	driverOnEven := func(t *testing.T) attr.Value {
		return split(t, str("even"), splitTestDriver(t, "basic", "cost"), origin(t, unallocType, null),
			targets(t, target(t, ruleType, str("b"), noValue)))
	}

	tests := []struct {
		name   string
		splits func(t *testing.T) types.List
		want   []splitValidatorWant
	}{
		{"null list", func(t *testing.T) types.List {
			return types.ListNull(resource_allocation.SplitsValue{}.Type(t.Context()))
		}, nil},
		{"unknown list", func(t *testing.T) types.List {
			return types.ListUnknown(resource_allocation.SplitsValue{}.Type(t.Context()))
		}, nil},
		{"empty list", func(t *testing.T) types.List {
			return types.ListValueMust(resource_allocation.SplitsValue{}.Type(t.Context()), []attr.Value{})
		}, nil},
		{"valid custom and proportional", func(t *testing.T) types.List { return splitsOf(t, validCustom(t), validProportional(t)) }, nil},
		{"valid even with an unallocated target", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, ruleType, str("a")),
				targets(t, target(t, unallocType, null, noValue), target(t, ruleType, str("b"), noValue))))
		}, nil},
		{"driver on an even split", func(t *testing.T) types.List { return splitsOf(t, driverOnEven(t)) },
			[]splitValidatorWant{{"Invalid Allocation Split", at(0).AtName("driver")}}},
		{"driver on a custom split", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("custom"), splitTestDriver(t, "basic", "cost"), origin(t, unallocType, null),
				targets(t, target(t, ruleType, str("b"), types.Float64Value(1)))))
		}, []splitValidatorWant{{"Invalid Allocation Split", at(0).AtName("driver")}}},
		{"allocation_rule origin without id", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, ruleType, null), targets(t, target(t, ruleType, str("b"), noValue))))
		}, []splitValidatorWant{{"Missing Allocation Split Rule ID", at(0).AtName("origin").AtName("id")}}},
		{"allocation_rule origin with an empty id", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, ruleType, str("")), targets(t, target(t, ruleType, str("b"), noValue))))
		}, []splitValidatorWant{{"Missing Allocation Split Rule ID", at(0).AtName("origin").AtName("id")}}},
		{"allocation_rule target with an empty id, after a valid one", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, unallocType, null),
				targets(t, target(t, ruleType, str("a"), noValue), target(t, ruleType, str(""), noValue))))
		}, []splitValidatorWant{{"Missing Allocation Split Rule ID", at(0).AtName("targets").AtListIndex(1).AtName("id")}}},
		{"allocation_rule target with an empty id, before a valid one", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, unallocType, null),
				targets(t, target(t, ruleType, str(""), noValue), target(t, ruleType, str("a"), noValue))))
		}, []splitValidatorWant{{"Missing Allocation Split Rule ID", at(0).AtName("targets").AtListIndex(0).AtName("id")}}},
		{"unallocated origin with id", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, unallocType, str("a")), targets(t, target(t, ruleType, str("b"), noValue))))
		}, []splitValidatorWant{{"Invalid Allocation Split Rule ID", at(0).AtName("origin").AtName("id")}}},
		{"empty id counts as set", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, unallocType, str("")), targets(t, target(t, ruleType, str("b"), noValue))))
		}, []splitValidatorWant{{"Invalid Allocation Split Rule ID", at(0).AtName("origin").AtName("id")}}},
		{"allocation_rule target without id", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, unallocType, null), targets(t, target(t, ruleType, null, noValue))))
		}, []splitValidatorWant{{"Missing Allocation Split Rule ID", at(0).AtName("targets").AtListIndex(0).AtName("id")}}},
		{"unallocated target with id", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, ruleType, str("a")),
				targets(t, target(t, ruleType, str("b"), noValue), target(t, unallocType, str("c"), noValue))))
		}, []splitValidatorWant{{"Invalid Allocation Split Rule ID", at(0).AtName("targets").AtListIndex(1).AtName("id")}}},
		{"custom target without value", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("custom"), noDriver, origin(t, unallocType, null),
				targets(t, target(t, ruleType, str("a"), types.Float64Value(1)), target(t, ruleType, str("b"), noValue))))
		}, []splitValidatorWant{{"Missing Allocation Split Target Value", at(0).AtName("targets").AtListIndex(1).AtName("value")}}},
		{"zero value is a value", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, unallocType, null), targets(t, target(t, ruleType, str("b"), types.Float64Value(0)))))
		}, []splitValidatorWant{{"Invalid Allocation Split Target Value", at(0).AtName("targets").AtListIndex(0).AtName("value")}}},
		{"proportional target with value", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("proportional"), noDriver, origin(t, unallocType, null), targets(t, target(t, ruleType, str("b"), types.Float64Value(1)))))
		}, []splitValidatorWant{{"Invalid Allocation Split Target Value", at(0).AtName("targets").AtListIndex(0).AtName("value")}}},

		// Unknown values defer only the checks that depend on them.
		{"unknown mode defers driver and value checks, not id checks", func(t *testing.T) types.List {
			return splitsOf(t, split(t, types.StringUnknown(), splitTestDriver(t, "basic", "cost"), origin(t, ruleType, null),
				targets(t, target(t, ruleType, str("b"), types.Float64Value(1)))))
		}, []splitValidatorWant{{"Missing Allocation Split Rule ID", at(0).AtName("origin").AtName("id")}}},
		{"unknown driver defers the driver check", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), resource_allocation.NewDriverValueUnknown(), origin(t, unallocType, null),
				targets(t, target(t, ruleType, str("b"), noValue))))
		}, nil},
		{"unknown ids and types defer the id checks", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, unknown, str("a")),
				targets(t, target(t, ruleType, unknown, noValue), target(t, unknown, str("c"), noValue))))
		}, nil},
		{"unknown target value defers the value check", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, unallocType, null),
				targets(t, target(t, ruleType, str("b"), types.Float64Unknown()))))
		}, nil},
		{"unknown origin and targets are skipped", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("custom"), noDriver, resource_allocation.NewOriginValueUnknown(),
				types.ListUnknown(resource_allocation.TargetsValue{}.Type(t.Context()))))
		}, nil},
		{"unknown target element is skipped, the others are checked", func(t *testing.T) types.List {
			return splitsOf(t, split(t, str("even"), noDriver, origin(t, unallocType, null),
				targets(t, target(t, ruleType, null, noValue), resource_allocation.NewTargetsValueUnknown(), target(t, ruleType, null, noValue))))
		}, []splitValidatorWant{
			{"Missing Allocation Split Rule ID", at(0).AtName("targets").AtListIndex(0).AtName("id")},
			{"Missing Allocation Split Rule ID", at(0).AtName("targets").AtListIndex(2).AtName("id")},
		}},
		{"unknown split before and after an invalid one", func(t *testing.T) types.List {
			return splitsOf(t, resource_allocation.NewSplitsValueUnknown(), driverOnEven(t), resource_allocation.NewSplitsValueUnknown())
		}, []splitValidatorWant{{"Invalid Allocation Split", at(1).AtName("driver")}}},
		{"every independent error is reported", func(t *testing.T) types.List {
			return splitsOf(t,
				split(t, str("even"), splitTestDriver(t, "basic", "cost"), origin(t, ruleType, null),
					targets(t, target(t, unallocType, str("c"), types.Float64Value(1)))),
				split(t, str("custom"), noDriver, origin(t, unallocType, str("a")),
					targets(t, target(t, ruleType, null, noValue))),
			)
		}, []splitValidatorWant{
			{"Invalid Allocation Split", at(0).AtName("driver")},
			{"Missing Allocation Split Rule ID", at(0).AtName("origin").AtName("id")},
			{"Invalid Allocation Split Rule ID", at(0).AtName("targets").AtListIndex(0).AtName("id")},
			{"Invalid Allocation Split Target Value", at(0).AtName("targets").AtListIndex(0).AtName("value")},
			{"Invalid Allocation Split Rule ID", at(1).AtName("origin").AtName("id")},
			{"Missing Allocation Split Rule ID", at(1).AtName("targets").AtListIndex(0).AtName("id")},
			{"Missing Allocation Split Target Value", at(1).AtName("targets").AtListIndex(0).AtName("value")},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &validator.ListResponse{}
			allocationSplitsValidator{}.ValidateList(ctx, validator.ListRequest{Path: root, ConfigValue: tt.splits(t)}, resp)
			assertSplitValidatorDiags(t, resp.Diagnostics, tt.want)
		})
	}
}

func splitsOf(t *testing.T, elems ...attr.Value) types.List {
	t.Helper()
	return types.ListValueMust(resource_allocation.SplitsValue{}.Type(t.Context()), elems)
}

func assertSplitValidatorDiags(t *testing.T, diags diag.Diagnostics, want []splitValidatorWant) {
	t.Helper()
	if len(diags) != len(want) {
		t.Fatalf("got %d diagnostics, want %d: %v", len(diags), len(want), diags)
	}
	for i, d := range diags {
		if d.Severity() != diag.SeverityError {
			t.Errorf("diagnostic %d severity = %v, want error", i, d.Severity())
		}
		if d.Summary() != want[i].summary {
			t.Errorf("diagnostic %d summary = %q, want %q", i, d.Summary(), want[i].summary)
		}
		withPath, ok := d.(diag.DiagnosticWithPath)
		if !ok {
			t.Errorf("diagnostic %d has no path", i)
			continue
		}
		if !withPath.Path().Equal(want[i].path) {
			t.Errorf("diagnostic %d path = %s, want %s", i, withPath.Path(), want[i].path)
		}
	}
}
