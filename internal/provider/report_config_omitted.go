package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
)

// config is Optional+Computed and Category B: a report declared without a config
// block does not manage its configuration, so the stored one is kept, changes made
// in the console included.
//
// The framework does not plan it that way (terraform-plugin-framework v1.19.0,
// internal/fwserver/server_planresourcechange.go):
//
//   - It applies the schema Default of every leaf below config
//     (exclude_partial_intervals, include_subtotals, sort_dimensions, ...) wherever the
//     configuration is null, below an omitted config block too (TransformDefaults).
//   - Terraform Core plans the Required leaves of a stored list (metrics[*].type) as
//     null below an omitted block, which is what a removed config block leaves.
//   - When the plan then differs from the prior state, it marks every computed
//     attribute whose configuration is null unknown (MarkComputedNilsAsUnknown), so
//     config plans "known after apply" on every run, and the update, which sends no
//     config, never resolves it.
//
// TestAccReport_ExcludePartialIntervalsConfigOmitted, ...ConfigRemoved and
// TestAccReport_ConfigOmittedKeepsStoredConfig fail with that plan when this step is
// removed, and TestPlanStoredReportConfigWhenOmitted uses its shape.

// planStoredReportConfigWhenOmitted plans the stored config for a report declared
// without a config block. When nothing else changes, the whole plan is the state,
// so the plan is empty.
func planStoredReportConfigWhenOmitted(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	configPath := path.Root("config")

	omitted, diags := reportConfigOmitted(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() || !omitted {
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
	var planned resource_report.ConfigValue
	diags = resp.Plan.GetAttribute(ctx, configPath, &planned)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	if planned.Equal(stored) {
		return
	}

	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, configPath, stored)...)
	if resp.Diagnostics.HasError() {
		return
	}

	unchanged, err := planUnchangedExceptUnconfiguredUnknowns(req.Config.Raw, resp.Plan.Raw, req.State.Raw)
	if err != nil {
		resp.Diagnostics.AddError("Internal Error", fmt.Sprintf("Could not compare the report plan with its state: %s", err))
		return
	}
	if unchanged {
		resp.Plan.Raw = req.State.Raw.Copy()
	}
}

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

// reportConfigOmitted reports whether the configuration declares the report without
// a config block. Update then sends no config, so the stored one is kept.
func reportConfigOmitted(ctx context.Context, config tfsdk.Config) (bool, diag.Diagnostics) {
	var configured resource_report.ConfigValue
	diags := config.GetAttribute(ctx, path.Root("config"), &configured)
	if diags.HasError() {
		return false, diags
	}
	return configured.IsNull(), diags
}
