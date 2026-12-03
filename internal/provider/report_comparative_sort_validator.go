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
// sorted "desc" too, so a comparative configuration must set it. The rule holds for
// report create, report update and inline queries.
const (
	reportComparativeSortSummary = "Comparative Report Needs Alphabetical Sorting"
	reportAlphabeticalSort       = "a_to_z"
	reportDefaultSortDimensions  = "desc"
)

func reportIsComparative(displayValues string) bool {
	return displayValues != "" && displayValues != "actuals_only"
}

func reportDisplayValuesPath() path.Path {
	return path.Root("config").AtName("display_values")
}

func reportSortDimensionsPath() path.Path {
	return path.Root("config").AtName("sort_dimensions")
}

// reportComparativeSortDataSourceValidator applies the rule to the configuration of
// doit_report_query. The doit_report resource checks the planned values in
// ModifyPlan instead (validateReportComparativeSortOnPlan).
type reportComparativeSortDataSourceValidator struct{}

var _ datasource.ConfigValidator = reportComparativeSortDataSourceValidator{}

func (v reportComparativeSortDataSourceValidator) Description(_ context.Context) string {
	return "Validates that a comparative display_values has sort_dimensions = \"a_to_z\""
}

func (v reportComparativeSortDataSourceValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that a comparative `display_values` has `sort_dimensions = \"a_to_z\"`"
}

func (v reportComparativeSortDataSourceValidator) ValidateDataSource(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var configWrapper resource_report.ConfigValue
	d := req.Config.GetAttribute(ctx, path.Root("config"), &configWrapper)
	resp.Diagnostics.Append(d...)
	if d.HasError() {
		return
	}
	if configWrapper.IsNull() || configWrapper.IsUnknown() {
		return
	}
	validateReportComparativeSort(ctx, req.Config, &resp.Diagnostics)
}

// validateReportComparativeSortOnPlan checks the values the create or update request
// sends. It reads the plan, not the configuration, because the request is not what the
// configuration shows: an omitted display_values is the stored one on update (the API
// keeps it, so a report made comparative in the console stays comparative), and
// lifecycle.ignore_changes keeps a stored value in the plan.
//
// Call it only after the config checks have ended for a report declared without
// `config`: such a report sends no configuration and its stored one is not managed.
func validateReportComparativeSortOnPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var getter attributeGetter = resp.Plan
	if !req.State.Raw.IsNull() {
		getter = plannedOrStoredGetter{plan: resp.Plan, config: req.Config, state: req.State}
	}
	validateReportComparativeSort(ctx, getter, &resp.Diagnostics)
}

// validateReportComparativeSort rejects a comparative display_values with a
// sort_dimensions other than "a_to_z". A null sort_dimensions is "desc": the
// resource's schema default, and what the API sorts an inline query by. Unknown
// values are deferred.
func validateReportComparativeSort(ctx context.Context, getter attributeGetter, diags *diag.Diagnostics) {
	var displayValues types.String
	d := getter.GetAttribute(ctx, reportDisplayValuesPath(), &displayValues)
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
	if !reportIsComparative(displayValues.ValueString()) {
		return
	}
	sort := reportDefaultSortDimensions
	if !sortDimensions.IsNull() {
		sort = sortDimensions.ValueString()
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

func omittedSortNote(sortDimensions types.String) string {
	if sortDimensions.IsNull() {
		return " (an omitted `sort_dimensions` is \"desc\")"
	}
	return ""
}
