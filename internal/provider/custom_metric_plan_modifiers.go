package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// customMetricVariableLetters are the letters the API assigns to the variables,
// in list order.
const customMetricVariableLetters = "ABCDE"

// useNullForUnknownCustomMetricDecimalsWhenConfigNull proposes null for decimals
// when it is omitted from configuration (config is null). This makes omitting
// the block clear it in the API via req.Decimals.SetNull().
func useNullForUnknownCustomMetricDecimalsWhenConfigNull() planmodifier.Object {
	return useNullForUnknownCustomMetricDecimalsWhenConfigNullModifier{}
}

type useNullForUnknownCustomMetricDecimalsWhenConfigNullModifier struct{}

func (m useNullForUnknownCustomMetricDecimalsWhenConfigNullModifier) Description(_ context.Context) string {
	return "Proposes null when decimals is null so that omitting the block clears it."
}

func (m useNullForUnknownCustomMetricDecimalsWhenConfigNullModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m useNullForUnknownCustomMetricDecimalsWhenConfigNullModifier) PlanModifyObject(_ context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
	if req.ConfigValue.IsNull() {
		resp.PlanValue = req.ConfigValue
	}
}

// customMetricVariableLetterFromPosition plans variables[*].letter from the
// variable's position: the API assigns A to the first variable, B to the
// second, up to E. The letter is known at plan time, so changing the variables
// never shows it as "(known after apply)".
//
// The framework (v1.19.0, internal/fwserver/attribute_plan_modification.go)
// runs the modifiers of a list element's attributes with the element path
// req.AttributePath.AtListIndex(idx), so the index is the second-to-last step
// of req.Path.
func customMetricVariableLetterFromPosition() planmodifier.String {
	return customMetricVariableLetterFromPositionModifier{}
}

type customMetricVariableLetterFromPositionModifier struct{}

func (m customMetricVariableLetterFromPositionModifier) Description(_ context.Context) string {
	return "Plans the letter from the variable's position in the list: A for the first, up to E."
}

func (m customMetricVariableLetterFromPositionModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m customMetricVariableLetterFromPositionModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	step, _ := req.Path.ParentPath().Steps().LastStep()
	index, ok := step.(path.PathStepElementKeyInt)
	if !ok || index < 0 || int(index) >= len(customMetricVariableLetters) {
		// More variables than letters: the list validator rejects the
		// configuration, so leave the plan to it.
		return
	}
	resp.PlanValue = types.StringValue(string(customMetricVariableLetters[index]))
}

// useNullForUnknownCustomMetricDaysOfWeekWhenConfigNull plans an empty list for
// days_of_week when it is omitted from the configuration, whatever the prior
// state holds: the API leaves daysOfWeek out for a variable without a day
// filter, which Read maps to []. Omitting the attribute removes the filter (an
// update replaces the variable in full), and the request leaves the field out
// for an empty list.
//
// The shared useNullForUnknownListWhenConfigNull only plans [] when a prior
// value exists at the same list index, so a variable added to the list would
// plan days_of_week as "(known after apply)".
func useNullForUnknownCustomMetricDaysOfWeekWhenConfigNull() planmodifier.List {
	return useNullForUnknownCustomMetricDaysOfWeekWhenConfigNullModifier{}
}

type useNullForUnknownCustomMetricDaysOfWeekWhenConfigNullModifier struct{}

func (m useNullForUnknownCustomMetricDaysOfWeekWhenConfigNullModifier) Description(_ context.Context) string {
	return "Plans an empty list when days_of_week is omitted, so that omitting it removes the day filter."
}

func (m useNullForUnknownCustomMetricDaysOfWeekWhenConfigNullModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m useNullForUnknownCustomMetricDaysOfWeekWhenConfigNullModifier) PlanModifyList(_ context.Context, req planmodifier.ListRequest, resp *planmodifier.ListResponse) {
	if !req.ConfigValue.IsNull() {
		return
	}
	empty, diags := types.ListValue(types.StringType, []attr.Value{})
	resp.Diagnostics.Append(diags...)
	resp.PlanValue = empty
}

// customMetricWindow is what the configuration of one variable says about its
// window.
type customMetricWindow int

const (
	// customMetricWindowReportInterval: the variable measures the report interval.
	customMetricWindowReportInterval customMetricWindow = iota
	// customMetricWindowRolling: the variable measures a rolling window.
	customMetricWindowRolling
	// customMetricWindowUnknown: it depends on a value that is not known yet.
	customMetricWindowUnknown
)

// customMetricVariableWindowFromConfig reads data_window, window_length and
// window_unit of the variable at the given path from the configuration. The API
// treats the pair and data_window = "rollingWindow" as one window (a rolling window
// reads back with all three, probed on the CI tenant), so a configured pair
// selects the rolling window even when data_window is omitted, and the other
// way round. The plan holds the default of an omitted data_window, so only the
// configuration tells whether the user set it.
func customMetricVariableWindowFromConfig(ctx context.Context, config tfsdk.Config, variable path.Path) (customMetricWindow, diag.Diagnostics) {
	var dataWindow, windowUnit types.String
	var windowLength types.Int64

	diags := config.GetAttribute(ctx, variable.AtName("data_window"), &dataWindow)
	if diags.HasError() {
		return customMetricWindowReportInterval, diags
	}
	d := config.GetAttribute(ctx, variable.AtName("window_length"), &windowLength)
	diags.Append(d...)
	if d.HasError() {
		return customMetricWindowReportInterval, diags
	}
	d = config.GetAttribute(ctx, variable.AtName("window_unit"), &windowUnit)
	diags.Append(d...)
	if d.HasError() {
		return customMetricWindowReportInterval, diags
	}

	// Only a known, non-null selector decides the window: an unknown one may
	// still resolve to null, which would contradict a planned rolling window.
	switch {
	case (!windowLength.IsNull() && !windowLength.IsUnknown()) || (!windowUnit.IsNull() && !windowUnit.IsUnknown()):
		return customMetricWindowRolling, diags
	case !dataWindow.IsNull() && !dataWindow.IsUnknown() && dataWindow.ValueString() == customMetricRollingWindow:
		return customMetricWindowRolling, diags
	case dataWindow.IsUnknown() || windowLength.IsUnknown() || windowUnit.IsUnknown():
		return customMetricWindowUnknown, diags
	default:
		return customMetricWindowReportInterval, diags
	}
}

const (
	customMetricRollingWindow       = "rollingWindow"
	customMetricRollingWindowLength = 7
	customMetricRollingWindowUnit   = "day"
)

// customMetricDataWindowFromWindowPair plans data_window = "rollingWindow" when
// the configuration sets window_length or window_unit and omits data_window,
// and unknown while that depends on an unknown window_length or window_unit.
// The schema default "reportInterval" would otherwise be planned and sent next
// to the pair, which the API rejects (conflicting_data_window). A configured
// data_window is left alone, so an explicit "reportInterval" next to the pair
// reaches the resource validator.
func customMetricDataWindowFromWindowPair() planmodifier.String {
	return customMetricDataWindowFromWindowPairModifier{}
}

type customMetricDataWindowFromWindowPairModifier struct{}

func (m customMetricDataWindowFromWindowPairModifier) Description(_ context.Context) string {
	return "Plans a rolling window when window_length or window_unit is set and data_window is omitted."
}

func (m customMetricDataWindowFromWindowPairModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m customMetricDataWindowFromWindowPairModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.ConfigValue.IsNull() {
		return
	}
	window, diags := customMetricVariableWindowFromConfig(ctx, req.Config, req.Path.ParentPath())
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	switch window {
	case customMetricWindowRolling:
		resp.PlanValue = types.StringValue(customMetricRollingWindow)
	case customMetricWindowUnknown:
		resp.PlanValue = types.StringUnknown()
	}
}

// customMetricWindowLengthFromDataWindow plans window_length from the window
// the configuration selects when it is omitted: 7 for a rolling window, which
// the API fills in and reads back, and null for the report interval. It plans
// unknown while data_window is an unknown reference.
func customMetricWindowLengthFromDataWindow() planmodifier.Int64 {
	return customMetricWindowLengthFromDataWindowModifier{}
}

type customMetricWindowLengthFromDataWindowModifier struct{}

func (m customMetricWindowLengthFromDataWindowModifier) Description(_ context.Context) string {
	return "Plans 7 for a rolling window and null for the report interval when window_length is omitted."
}

func (m customMetricWindowLengthFromDataWindowModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m customMetricWindowLengthFromDataWindowModifier) PlanModifyInt64(ctx context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	if !req.ConfigValue.IsNull() {
		return
	}
	window, diags := customMetricVariableWindowFromConfig(ctx, req.Config, req.Path.ParentPath())
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	switch window {
	case customMetricWindowRolling:
		resp.PlanValue = types.Int64Value(customMetricRollingWindowLength)
	case customMetricWindowUnknown:
		resp.PlanValue = types.Int64Unknown()
	default:
		resp.PlanValue = types.Int64Null()
	}
}

// customMetricWindowUnitFromDataWindow is the window_unit counterpart of
// customMetricWindowLengthFromDataWindow: "day" for a rolling window.
func customMetricWindowUnitFromDataWindow() planmodifier.String {
	return customMetricWindowUnitFromDataWindowModifier{}
}

type customMetricWindowUnitFromDataWindowModifier struct{}

func (m customMetricWindowUnitFromDataWindowModifier) Description(_ context.Context) string {
	return "Plans day for a rolling window and null for the report interval when window_unit is omitted."
}

func (m customMetricWindowUnitFromDataWindowModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m customMetricWindowUnitFromDataWindowModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.ConfigValue.IsNull() {
		return
	}
	window, diags := customMetricVariableWindowFromConfig(ctx, req.Config, req.Path.ParentPath())
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	switch window {
	case customMetricWindowRolling:
		resp.PlanValue = types.StringValue(customMetricRollingWindowUnit)
	case customMetricWindowUnknown:
		resp.PlanValue = types.StringUnknown()
	default:
		resp.PlanValue = types.StringNull()
	}
}
