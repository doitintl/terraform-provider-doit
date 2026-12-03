package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// useNullForUnknownStringWhenConfigNull is a null-based String equivalent of
// the clearing modifier. Unlike useEmptyForUnknownWhenConfigNull (which proposes ""),
// this modifier proposes StringNull. Use it when the API returns nil (not "")
// after clearing, e.g. POST-replace endpoints that clear fields by omission.
func useNullForUnknownStringWhenConfigNull() planmodifier.String {
	return useNullForUnknownStringWhenConfigNullModifier{}
}

type useNullForUnknownStringWhenConfigNullModifier struct{}

func (m useNullForUnknownStringWhenConfigNullModifier) Description(_ context.Context) string {
	return "Proposes null when the config value is null (omitted or explicitly set) " +
		"and a prior state value exists, allowing the attribute to be cleared."
}

func (m useNullForUnknownStringWhenConfigNullModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m useNullForUnknownStringWhenConfigNullModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		resp.PlanValue = types.StringNull()
	}
}

// useNullForUnknownInt64WhenConfigNull is the Int64 equivalent of
// useNullForUnknownStringWhenConfigNull: it proposes Int64Null when the config
// value is null and a prior state value exists.
func useNullForUnknownInt64WhenConfigNull() planmodifier.Int64 {
	return useNullForUnknownInt64WhenConfigNullModifier{}
}

type useNullForUnknownInt64WhenConfigNullModifier struct{}

func (m useNullForUnknownInt64WhenConfigNullModifier) Description(_ context.Context) string {
	return "Proposes null when the config value is null (omitted or explicitly set) " +
		"and a prior state value exists, allowing the attribute to be cleared."
}

func (m useNullForUnknownInt64WhenConfigNullModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m useNullForUnknownInt64WhenConfigNullModifier) PlanModifyInt64(_ context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		resp.PlanValue = types.Int64Null()
	}
}

// useNullForUnknownFloat64WhenConfigNull is the Float64 equivalent of
// useNullForUnknownStringWhenConfigNull: it proposes Float64Null when the config
// value is null and a prior state value exists.
func useNullForUnknownFloat64WhenConfigNull() planmodifier.Float64 {
	return useNullForUnknownFloat64WhenConfigNullModifier{}
}

type useNullForUnknownFloat64WhenConfigNullModifier struct{}

func (m useNullForUnknownFloat64WhenConfigNullModifier) Description(_ context.Context) string {
	return "Proposes null when the config value is null (omitted or explicitly set) " +
		"and a prior state value exists, allowing the attribute to be cleared."
}

func (m useNullForUnknownFloat64WhenConfigNullModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m useNullForUnknownFloat64WhenConfigNullModifier) PlanModifyFloat64(_ context.Context, req planmodifier.Float64Request, resp *planmodifier.Float64Response) {
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		resp.PlanValue = types.Float64Null()
	}
}

// useNullForUnknownListNullWhenConfigNull is a null-based List equivalent of
// the clearing modifier. Unlike useNullForUnknownListWhenConfigNull (which proposes []),
// this modifier proposes ListNull. Use it when the API returns nil (not [])
// after clearing, e.g. for nested list attributes whose absence represents unrestricted/unbounded.
func useNullForUnknownListNullWhenConfigNull(elemType attr.Type) planmodifier.List {
	return useNullForUnknownListNullWhenConfigNullModifier{elemType: elemType}
}

type useNullForUnknownListNullWhenConfigNullModifier struct {
	elemType attr.Type
}

func (m useNullForUnknownListNullWhenConfigNullModifier) Description(_ context.Context) string {
	return "Proposes null when the config value is null (omitted or explicitly set) " +
		"and a prior state value exists, allowing the attribute to be cleared."
}

func (m useNullForUnknownListNullWhenConfigNullModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m useNullForUnknownListNullWhenConfigNullModifier) PlanModifyList(_ context.Context, req planmodifier.ListRequest, resp *planmodifier.ListResponse) {
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		resp.PlanValue = types.ListNull(m.elemType)
	}
}

// clearedValue implements configNullClearer for planSetNestedAttributesFromState.
func (m useNullForUnknownStringWhenConfigNullModifier) clearedValue(t tftypes.Type) tftypes.Value {
	return tftypes.NewValue(t, nil)
}

// clearedValue implements configNullClearer for planSetNestedAttributesFromState.
func (m useNullForUnknownListNullWhenConfigNullModifier) clearedValue(t tftypes.Type) tftypes.Value {
	return tftypes.NewValue(t, nil)
}

// clearedValue implements configNullClearer for planSetNestedAttributesFromState.
func (m useNullForUnknownInt64WhenConfigNullModifier) clearedValue(t tftypes.Type) tftypes.Value {
	return tftypes.NewValue(t, nil)
}

// clearedValue implements configNullClearer for planSetNestedAttributesFromState.
func (m useNullForUnknownFloat64WhenConfigNullModifier) clearedValue(t tftypes.Type) tftypes.Value {
	return tftypes.NewValue(t, nil)
}
