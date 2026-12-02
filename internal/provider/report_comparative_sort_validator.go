package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
)

// The API rejects a comparative report (display_values other than "actuals_only")
// whose sort_dimensions is not "a_to_z": "400 comparative mode requires alphabetical
// sorting". sort_dimensions defaults to "desc", and an inline query that omits it is
// sorted "desc" too, so a comparative configuration must set it. Measured on the CI
// tenant for report create, update and inline query.
const (
	reportComparativeSortSummary = "Comparative Report Needs Alphabetical Sorting"
	reportAlphabeticalSort       = "a_to_z"
	reportDefaultSortDimensions  = "desc"
)

func reportIsComparative(displayValues string) bool {
	return displayValues != "" && displayValues != "actuals_only"
}

func reportSortDimensionsPath() path.Path {
	return path.Root("config").AtName("sort_dimensions")
}

// reportComparativeSortValidator checks a configured comparative display_values.
type reportComparativeSortValidator struct{}

var _ resource.ConfigValidator = reportComparativeSortValidator{}

func (v reportComparativeSortValidator) Description(_ context.Context) string {
	return "Validates that a comparative display_values has sort_dimensions = \"a_to_z\""
}

func (v reportComparativeSortValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that a comparative `display_values` has `sort_dimensions = \"a_to_z\"`"
}

func (v reportComparativeSortValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	validateReportComparativeSort(ctx, req.Config, &resp.Diagnostics)
}

// reportComparativeSortDataSourceValidator applies the rule to doit_report_query.
type reportComparativeSortDataSourceValidator struct{}

var _ datasource.ConfigValidator = reportComparativeSortDataSourceValidator{}

func (v reportComparativeSortDataSourceValidator) Description(ctx context.Context) string {
	return reportComparativeSortValidator{}.Description(ctx)
}

func (v reportComparativeSortDataSourceValidator) MarkdownDescription(ctx context.Context) string {
	return reportComparativeSortValidator{}.MarkdownDescription(ctx)
}

func (v reportComparativeSortDataSourceValidator) ValidateDataSource(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	validateReportComparativeSort(ctx, req.Config, &resp.Diagnostics)
}

// validateReportComparativeSort rejects a configured comparative display_values with a
// sort_dimensions other than "a_to_z". An omitted sort_dimensions is "desc": the
// resource's schema default, and what the API sorts an inline query by.
func validateReportComparativeSort(ctx context.Context, getter attributeGetter, diags *diag.Diagnostics) {
	var configWrapper resource_report.ConfigValue
	d := getter.GetAttribute(ctx, path.Root("config"), &configWrapper)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	if configWrapper.IsNull() || configWrapper.IsUnknown() {
		return
	}

	var displayValues types.String
	d = getter.GetAttribute(ctx, path.Root("config").AtName("display_values"), &displayValues)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	var sortDimensions types.String
	d = getter.GetAttribute(ctx, reportSortDimensionsPath(), &sortDimensions)
	diags.Append(d...)
	if d.HasError() {
		return
	}

	if displayValues.IsNull() || displayValues.IsUnknown() {
		return
	}
	if sortDimensions.IsUnknown() {
		return
	}
	sort := reportDefaultSortDimensions
	if !sortDimensions.IsNull() {
		sort = sortDimensions.ValueString()
	}
	if !reportIsComparative(displayValues.ValueString()) {
		return
	}
	if sort == reportAlphabeticalSort {
		return
	}
	diags.AddAttributeError(
		reportSortDimensionsPath(),
		reportComparativeSortSummary,
		fmt.Sprintf("`display_values = %q` makes this a comparative report, which the API only accepts with `sort_dimensions = \"a_to_z\"`; "+
			"it rejects `sort_dimensions = %q`%s. Set `sort_dimensions = \"a_to_z\"`, or set `display_values = \"actuals_only\"`.",
			displayValues.ValueString(), sort, omittedSortNote(sortDimensions)),
	)
}

// validateReportComparativeSortOnUpdate covers what the configuration alone cannot
// show: on update, a display_values that the configuration omits is the stored one
// (the API keeps it), so a report made comparative outside Terraform fails once the
// plan sends a sort_dimensions other than "a_to_z" (an omitted one plans the default
// "desc"). That includes a report declared without a config block, whose defaulted
// attributes are planned back to their defaults (planReportConfigDefaultsWhenConfigOmitted).
//
// A configured display_values is left to validateReportComparativeSort, so the error
// is not reported twice.
func validateReportComparativeSortOnUpdate(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	displayValuesPath := path.Root("config").AtName("display_values")

	var configWrapper resource_report.ConfigValue
	d := req.Config.GetAttribute(ctx, path.Root("config"), &configWrapper)
	resp.Diagnostics.Append(d...)
	if d.HasError() {
		return
	}
	if configWrapper.IsUnknown() {
		return
	}
	if !configWrapper.IsNull() {
		var configured types.String
		d = req.Config.GetAttribute(ctx, displayValuesPath, &configured)
		resp.Diagnostics.Append(d...)
		if d.HasError() {
			return
		}
		if !configured.IsNull() {
			return
		}
	}

	var plannedWrapper resource_report.ConfigValue
	d = resp.Plan.GetAttribute(ctx, path.Root("config"), &plannedWrapper)
	resp.Diagnostics.Append(d...)
	if d.HasError() {
		return
	}
	if plannedWrapper.IsNull() || plannedWrapper.IsUnknown() {
		return
	}
	var planned types.String
	d = resp.Plan.GetAttribute(ctx, reportSortDimensionsPath(), &planned)
	resp.Diagnostics.Append(d...)
	if d.HasError() {
		return
	}
	var stored types.String
	d = req.State.GetAttribute(ctx, displayValuesPath, &stored)
	resp.Diagnostics.Append(d...)
	if d.HasError() {
		return
	}

	if planned.IsNull() || planned.IsUnknown() {
		return
	}
	if stored.IsNull() || stored.IsUnknown() {
		return
	}
	if !reportIsComparative(stored.ValueString()) {
		return
	}
	if planned.ValueString() == reportAlphabeticalSort {
		return
	}

	fix := "Set `sort_dimensions = \"a_to_z\"` and `display_values` in the configuration, or set the report back to actuals only."
	if configWrapper.IsNull() {
		fix = "This resource has no `config` block, so `sort_dimensions` plans its default. Add a `config` block with " +
			"`display_values` and `sort_dimensions = \"a_to_z\"`, or set the report back to actuals only."
	}
	resp.Diagnostics.AddAttributeError(
		reportSortDimensionsPath(),
		reportComparativeSortSummary,
		fmt.Sprintf("The stored report is comparative (`display_values = %q`, set outside Terraform), and the API only accepts a "+
			"comparative report with `sort_dimensions = \"a_to_z\"`. This plan sets `sort_dimensions = %q`, which the API rejects. %s",
			stored.ValueString(), planned.ValueString(), fix),
	)
}

func omittedSortNote(sortDimensions types.String) string {
	if sortDimensions.IsNull() {
		return " (an omitted `sort_dimensions` is \"desc\")"
	}
	return ""
}
