package provider

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// planUnchangedExceptUnconfiguredUnknowns reports whether every top-level attribute
// of plan equals the state, apart from unknowns on attributes the configuration
// omits. Those are the computed attributes the framework marked unknown because the
// plan differed from the state, which the stored config now explains away. An
// unknown the configuration sets (a reference not yet known) is a change.
func planUnchangedExceptUnconfiguredUnknowns(config, plan, state tftypes.Value) (bool, error) {
	var configured, planned, stored map[string]tftypes.Value
	if err := asAll(config, &configured, plan, &planned, state, &stored); err != nil {
		return false, err
	}
	for name, p := range planned {
		s, c := stored[name], configured[name]
		if p.Equal(s) {
			continue
		}
		if !p.IsKnown() && c.IsNull() {
			continue
		}
		return false, nil
	}
	return true, nil
}

// planPriorStateWhenOnlyUnconfiguredUnknowns plans the prior state when, after
// every attribute plan modifier has run, the plan differs from it only by
// unknown attributes that the configuration omits.
//
// The framework (v1.19.0, internal/fwserver/server_planresourcechange.go)
// applies the schema Default of every attribute whose configuration is null
// before the plan modifiers run. When that default differs from the stored
// value (a default data_window of "reportInterval" next to a stored rolling
// window), the plan differs from the prior state, and the framework marks every
// computed attribute with a null configuration unknown (MarkComputedNilsAsUnknown)
// (etag, update_time). A plan modifier that then restores the stored value
// cannot undo that, so a configuration the API already satisfies would plan an
// update on every run. Call it first in ModifyPlan, before
// planVolatileAttributesUnknownOnUpdate.
//
// A change the configuration asks for stays a change: a differing known value is
// not an unknown, and an unknown the configuration sets (a reference not yet
// known) is a change too.
func planPriorStateWhenOnlyUnconfiguredUnknowns(req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || resp.Plan.Raw.Equal(req.State.Raw) {
		return // create, destroy, or no change
	}
	unchanged, err := planUnchangedExceptUnconfiguredUnknowns(req.Config.Raw, resp.Plan.Raw, req.State.Raw)
	if err != nil {
		resp.Diagnostics.AddError("Internal Error", fmt.Sprintf("Could not compare the plan with the prior state: %s", err))
		return
	}
	if unchanged {
		resp.Plan.Raw = req.State.Raw.Copy()
	}
}
