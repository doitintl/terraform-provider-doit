package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
)

// planExcludePartialIntervalsWhenConfigOmitted makes the switch-off of a report
// declared without a config block visible in the plan.
//
// config.exclude_partial_intervals has a schema Default (false), which the framework
// applies wherever the configuration is null, below an omitted config block too. A
// stored true therefore differs from the plan, the framework marks every computed
// attribute unknown, and the plan shows config as "known after apply" with no hint
// that the option is switched off. This plans the stored config with the option
// false instead, so the plan shows the one change that is made.
//
// It acts only when the configuration omits config, the planned config is unknown
// and the stored option is true. Every other plan is left to the framework.
func planExcludePartialIntervalsWhenConfigOmitted(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	configPath := path.Root("config")

	var configured resource_report.ConfigValue
	diags := req.Config.GetAttribute(ctx, configPath, &configured)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if !configured.IsNull() {
		return
	}

	var planned resource_report.ConfigValue
	diags = resp.Plan.GetAttribute(ctx, configPath, &planned)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if !planned.IsUnknown() {
		return
	}

	var stored resource_report.ConfigValue
	diags = req.State.GetAttribute(ctx, configPath, &stored)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if stored.IsNull() || stored.IsUnknown() {
		return
	}
	if stored.ExcludePartialIntervals.IsNull() || stored.ExcludePartialIntervals.IsUnknown() {
		return
	}
	if !stored.ExcludePartialIntervals.ValueBool() {
		return
	}

	stored.ExcludePartialIntervals = types.BoolValue(false)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, configPath, stored)...)
}

// switchOffExcludePartialIntervalsRequest replaces the config of an update request for
// a report declared without a config block. Such a report sends no config at all,
// except for the switch-off planned by planExcludePartialIntervalsWhenConfigOmitted:
// the plan then holds the whole stored config, and sending it all would rewrite
// attributes the configuration never mentioned. Only the option is sent, with an
// explicit false because a PATCH that leaves it out keeps the stored true.
func switchOffExcludePartialIntervalsRequest(ctx context.Context, req resource.UpdateRequest, plan, state reportResourceModel, update *models.ExternalUpdateReport) {
	var configured resource_report.ConfigValue
	if diags := req.Config.GetAttribute(ctx, path.Root("config"), &configured); diags.HasError() {
		return
	}
	if !configured.IsNull() {
		return
	}
	update.Config = nil
	if plan.Config.IsNull() || plan.Config.IsUnknown() || state.Config.IsNull() || state.Config.IsUnknown() {
		return
	}
	if state.Config.ExcludePartialIntervals.IsNull() || state.Config.ExcludePartialIntervals.IsUnknown() {
		return
	}
	if !state.Config.ExcludePartialIntervals.ValueBool() {
		return
	}
	// The option has a schema Default, so a known planned config never holds it unknown.
	if plan.Config.ExcludePartialIntervals.IsNull() {
		return
	}
	if plan.Config.ExcludePartialIntervals.ValueBool() {
		return
	}
	update.Config = &models.ExternalConfigWrite{ExcludePartialIntervals: new(false)}
}
