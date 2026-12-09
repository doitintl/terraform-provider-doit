package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// useNullForUnknownObjectWhenConfigNull is the clearing modifier for an
// Optional+Computed single nested object (Category A): when the configuration
// leaves the object null, it plans null, and the request builder sends an
// explicit JSON null (<Field>.SetNull()) so that removing the block clears it.
//
// Unlike the scalar and list clearing modifiers, it also plans null when there
// is no prior state (create). The objects it is meant for have Required leaves:
// for a stored object the configuration omits, Terraform proposes null, and
// the framework then turns that into unknown because the attribute is Computed
// (MarkComputedNilsAsUnknown, v1.19.0). An unknown object is left out of the
// request, so the stored object would survive. Planning null on create as well
// keeps the plan free of an unknown object for resources that never set it.
// useNullForOmittedBudgetRollover does the same for doit_budget.rollover.
func useNullForUnknownObjectWhenConfigNull() planmodifier.Object {
	return useNullForUnknownObjectWhenConfigNullModifier{}
}

type useNullForUnknownObjectWhenConfigNullModifier struct{}

func (m useNullForUnknownObjectWhenConfigNullModifier) Description(_ context.Context) string {
	return "Proposes null when the config value is null (omitted or explicitly set), " +
		"so removing the block clears it."
}

func (m useNullForUnknownObjectWhenConfigNullModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m useNullForUnknownObjectWhenConfigNullModifier) PlanModifyObject(_ context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
	if req.ConfigValue.IsNull() {
		resp.PlanValue = req.ConfigValue
	}
}

// clearedValue implements configNullClearer for planSetNestedAttributesFromState.
func (m useNullForUnknownObjectWhenConfigNullModifier) clearedValue(t tftypes.Type) tftypes.Value {
	return tftypes.NewValue(t, nil)
}
