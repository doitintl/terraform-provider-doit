package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_custom_metric"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// customMetricDayNameValues are the days of the week, in the API's spelling.
// The generated schema validates each element against the enum; this list lets
// customMetricDaysOfWeekValidator tell that all seven days are selected, and
// TestCustomMetricDayNamesMatchSpec keeps it equal to the spec's enum.
var customMetricDayNameValues = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

var _ validator.Object = customMetricDecimalsRangeValidator{}

// customMetricDecimalsRangeValidator rejects a decimals block whose min is
// greater than its max, which the API answers with issue out_of_range.
type customMetricDecimalsRangeValidator struct{}

func (v customMetricDecimalsRangeValidator) Description(_ context.Context) string {
	return "min must not be greater than max"
}

func (v customMetricDecimalsRangeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v customMetricDecimalsRangeValidator) ValidateObject(ctx context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	var minValue, maxValue types.Int64
	diags := req.Config.GetAttribute(ctx, req.Path.AtName("min"), &minValue)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	diags = req.Config.GetAttribute(ctx, req.Path.AtName("max"), &maxValue)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	if minValue.IsUnknown() || maxValue.IsUnknown() {
		return
	}
	if minValue.IsNull() || maxValue.IsNull() {
		return
	}

	if minValue.ValueInt64() > maxValue.ValueInt64() {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Decimals Range",
			fmt.Sprintf("decimals.min (%d) must not be greater than decimals.max (%d).", minValue.ValueInt64(), maxValue.ValueInt64()),
		)
	}
}

var _ validator.List = customMetricVariablesValidator{}

// customMetricVariablesValidator checks the combinations of window and count
// attributes of each variable that the API rejects whatever the data: a
// rolling-window setting next to the report interval, a day filter without a
// rolling window, and a count dimension on a variable that does not count.
// Which dimensions are countable, and which window lengths are supported, are
// left to the API.
type customMetricVariablesValidator struct{}

func (v customMetricVariablesValidator) Description(_ context.Context) string {
	return "window and count attributes of each variable must be used in the combinations the API accepts"
}

func (v customMetricVariablesValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v customMetricVariablesValidator) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	var variables []resource_custom_metric.VariablesValue
	diags := req.ConfigValue.ElementsAs(ctx, &variables, false)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	for i, variable := range variables {
		if variable.IsUnknown() || variable.IsNull() {
			continue
		}
		elementPath := req.Path.AtListIndex(i)
		validateCustomMetricReportIntervalWindow(elementPath, variable, resp)
		validateCustomMetricDaysOfWeekWindow(elementPath, variable, resp)
		validateCustomMetricCountDimensionCombine(elementPath, variable, resp)
	}
}

// validateCustomMetricReportIntervalWindow rejects an explicit
// data_window = "reportInterval" next to window_length or window_unit
// (API: conflicting_data_window).
func validateCustomMetricReportIntervalWindow(elementPath path.Path, variable resource_custom_metric.VariablesValue, resp *validator.ListResponse) {
	if variable.DataWindow.IsNull() || variable.DataWindow.IsUnknown() {
		return
	}
	if variable.DataWindow.ValueString() != "reportInterval" {
		return
	}

	if !variable.WindowLength.IsUnknown() && !variable.WindowLength.IsNull() {
		resp.Diagnostics.AddAttributeError(
			elementPath.AtName("data_window"),
			"Conflicting Data Window",
			"data_window = \"reportInterval\" cannot be combined with window_length. Omit data_window, or set it to \"rollingWindow\".",
		)
	}
	if !variable.WindowUnit.IsUnknown() && !variable.WindowUnit.IsNull() {
		resp.Diagnostics.AddAttributeError(
			elementPath.AtName("data_window"),
			"Conflicting Data Window",
			"data_window = \"reportInterval\" cannot be combined with window_unit. Omit data_window, or set it to \"rollingWindow\".",
		)
	}
}

// validateCustomMetricDaysOfWeekWindow rejects days_of_week on a variable that
// definitely has no rolling window (API: day_filter_conflict). The
// configuration decides: an omitted data_window plans its default.
func validateCustomMetricDaysOfWeekWindow(elementPath path.Path, variable resource_custom_metric.VariablesValue, resp *validator.ListResponse) {
	if variable.DaysOfWeek.IsNull() || variable.DaysOfWeek.IsUnknown() {
		return
	}
	if len(variable.DaysOfWeek.Elements()) == 0 {
		return
	}
	if variable.DataWindow.IsUnknown() {
		return
	}
	if !variable.DataWindow.IsNull() && variable.DataWindow.ValueString() == customMetricRollingWindow {
		return
	}
	if !variable.WindowLength.IsNull() || !variable.WindowUnit.IsNull() {
		return
	}

	resp.Diagnostics.AddAttributeError(
		elementPath.AtName("days_of_week"),
		"Day Filter Without Rolling Window",
		"days_of_week filters the days of a rolling window. Set data_window = \"rollingWindow\", or remove days_of_week.",
	)
}

// validateCustomMetricCountDimensionCombine rejects count_dimension on a
// variable that does not count (API: invalid_count_dimension). An omitted
// combine_as is "sum".
func validateCustomMetricCountDimensionCombine(elementPath path.Path, variable resource_custom_metric.VariablesValue, resp *validator.ListResponse) {
	if variable.CountDimension.IsNull() || variable.CountDimension.IsUnknown() {
		return
	}
	if variable.CombineAs.IsUnknown() {
		return
	}
	if !variable.CombineAs.IsNull() {
		combineAs := variable.CombineAs.ValueString()
		if combineAs == "countDistinct" || combineAs == "countAverageDaily" {
			return
		}
	}

	resp.Diagnostics.AddAttributeError(
		elementPath.AtName("count_dimension"),
		"Count Dimension Without Counting",
		"count_dimension is only valid when combine_as is \"countDistinct\" or \"countAverageDaily\".",
	)
}

var _ validator.List = customMetricDaysOfWeekValidator{}

// customMetricDaysOfWeekValidator rejects a selection of all seven days. The API
// stores it as a plain rolling window and reads it back without daysOfWeek, so
// the configuration would never match the state. The day names and their
// uniqueness are checked by the element validators.
type customMetricDaysOfWeekValidator struct{}

func (v customMetricDaysOfWeekValidator) Description(_ context.Context) string {
	return "must not select all seven days: omit days_of_week to count every day"
}

func (v customMetricDaysOfWeekValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v customMetricDaysOfWeekValidator) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	var days []types.String
	diags := req.ConfigValue.ElementsAs(ctx, &days, false)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	selected := map[string]struct{}{}
	hasUnknown := false
	for _, day := range days {
		if day.IsUnknown() {
			hasUnknown = true
			continue
		}
		if day.IsNull() {
			continue
		}
		selected[day.ValueString()] = struct{}{}
	}
	if hasUnknown {
		return
	}

	for _, name := range customMetricDayNameValues {
		if _, ok := selected[name]; !ok {
			return
		}
	}

	resp.Diagnostics.AddAttributeError(
		req.Path,
		"All Days Selected",
		"days_of_week selects all seven days, which the API stores as a plain rolling window and reads back without days_of_week. Omit days_of_week to count every day.",
	)
}
