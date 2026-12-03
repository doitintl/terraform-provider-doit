package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
)

// With config.exclude_partial_intervals true, the API ends the time range at the last
// complete interval of time_interval. A range that starts inside the current interval
// has no complete interval left (omni querytypes.isExclusionRangeIncorrect). Measured
// on the CI tenant (2026-12-02):
//
//   - running such a report or query returns 404 (no_complete_interval_found);
//   - with a secondary_time_range, creating, updating or querying returns 400;
//   - without one, creating and updating succeed: the API saves the report.
//
// Only the ranges that fail on every day are checked (reportCurrentRangeHasNoCompleteInterval);
// the rest depends on today's date and is left to the API.
//
// doit_report_query always runs, so it gets an error. doit_report gets an error only
// when the API rejects the write (a secondary range); otherwise a warning, because
// the API saves the report and Read writes it back, which a validator must accept
// (an import with generated configuration). The resource check runs in ModifyPlan on
// the planned values: the plan holds what the update sends, including a value kept
// by lifecycle.ignore_changes and a stored one the configuration omits.

const reportNoCompleteIntervalSummary = "No Complete Interval In Time Range"

// reportExcludePartialIntervalsDataSourceValidator applies the rules to the
// report_query data source, whose config reuses the report resource types.
type reportExcludePartialIntervalsDataSourceValidator struct{}

var _ datasource.ConfigValidator = reportExcludePartialIntervalsDataSourceValidator{}

func (v reportExcludePartialIntervalsDataSourceValidator) Description(_ context.Context) string {
	return "Validates that exclude_partial_intervals leaves a complete interval in the time range"
}

func (v reportExcludePartialIntervalsDataSourceValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that `exclude_partial_intervals` leaves a complete interval in the time range"
}

func (v reportExcludePartialIntervalsDataSourceValidator) ValidateDataSource(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	validateReportExcludePartialIntervalsLegacyInterval(ctx, req.Config, &resp.Diagnostics)
	validateReportExcludePartialIntervalsRange(ctx, req.Config, false, &resp.Diagnostics)
	validateReportExcludePartialIntervalsCustomSecondary(ctx, req.Config, &resp.Diagnostics)
}

// validateReportExcludePartialIntervalsPlan runs the checks for doit_report in
// ModifyPlan.
//
// On create it reads the configuration: the framework plans every omitted
// Optional+Computed attribute unknown there (the prior state is null, so
// MarkComputedNilsAsUnknown runs; terraform-plugin-framework v1.19.0
// internal/fwserver/server_planresourcechange.go), so an omitted secondary_time_range
// would read as unknown and defer a check that needs it absent. An omitted attribute
// has no stored value to keep on create.
//
// On update it reads the planned values: the plan holds what the update sends, a value
// kept by lifecycle.ignore_changes included, and an attribute the plan holds as
// unknown because the configuration omits it is the stored one (plannedOrStoredGetter):
// the API keeps it.
func validateReportExcludePartialIntervalsPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var getter attributeGetter = req.Config
	if !req.State.Raw.IsNull() {
		getter = plannedOrStoredGetter{plan: resp.Plan, config: req.Config, state: req.State}
	}
	validateReportExcludePartialIntervalsLegacyInterval(ctx, getter, &resp.Diagnostics)
	validateReportExcludePartialIntervalsRange(ctx, getter, true, &resp.Diagnostics)
	validateReportExcludePartialIntervalsCustomSecondary(ctx, getter, &resp.Diagnostics)
}

// reportExcludePartialIntervalsPath is the attribute the diagnostics point at.
func reportExcludePartialIntervalsPath() path.Path {
	return path.Root("config").AtName("exclude_partial_intervals")
}

// reportExcludePartialIntervalsEnabled reports whether the option is on. It is false
// when the value is null or unknown, and the second result carries the diagnostics of
// the read.
func reportExcludePartialIntervalsEnabled(ctx context.Context, getter attributeGetter) (bool, diag.Diagnostics) {
	var configWrapper resource_report.ConfigValue
	diags := getter.GetAttribute(ctx, path.Root("config"), &configWrapper)
	if diags.HasError() {
		return false, diags
	}
	if configWrapper.IsNull() || configWrapper.IsUnknown() {
		return false, diags
	}

	var exclude types.Bool
	diags.Append(getter.GetAttribute(ctx, reportExcludePartialIntervalsPath(), &exclude)...)
	if diags.HasError() {
		return false, diags
	}
	if exclude.IsNull() || exclude.IsUnknown() {
		return false, diags
	}
	return exclude.ValueBool(), diags
}

// reportLegacyTimeIntervals are the `time_interval` values the console never sets.
// The API accepts them with `exclude_partial_intervals` and ignores the option.
var reportLegacyTimeIntervals = map[string]struct{}{
	"dayCumSum": {},
	"isoweek":   {},
	"week_day":  {},
}

// validateReportExcludePartialIntervalsLegacyInterval warns that
// `exclude_partial_intervals = true` does nothing with a legacy `time_interval`.
// The result of such a query is the same with the option on and off (measured on the
// CI tenant, and the API's code falls through for them), so this is a warning.
func validateReportExcludePartialIntervalsLegacyInterval(ctx context.Context, getter attributeGetter, diags *diag.Diagnostics) {
	enabled, d := reportExcludePartialIntervalsEnabled(ctx, getter)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	if !enabled {
		return
	}

	var interval types.String
	d = getter.GetAttribute(ctx, path.Root("config").AtName("time_interval"), &interval)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	if interval.IsNull() || interval.IsUnknown() {
		return
	}
	if _, legacy := reportLegacyTimeIntervals[interval.ValueString()]; !legacy {
		return
	}
	diags.AddAttributeWarning(
		reportExcludePartialIntervalsPath(),
		"Exclude Partial Intervals Has No Effect",
		fmt.Sprintf("`exclude_partial_intervals = true` has no effect with `time_interval = %q`: the API returns the same result with the option off. "+
			"Use `hour`, `day`, `week`, `month`, `quarter` or `year`, or set `exclude_partial_intervals = false`.", interval.ValueString()),
	)
}

// validateReportExcludePartialIntervalsRange reports `exclude_partial_intervals = true`
// together with a time range that is always inside the current interval. A null or
// unknown time_interval or time_range defers: on create a null one is the API default,
// which is unknown here.
//
// saved is true for doit_report: without a secondary_time_range the API saves such a
// report, so the result is a warning; with one, the API rejects the write. For
// doit_report_query (false) it is always an error, because the query runs and fails
// with or without a secondary range. An unknown secondary_time_range therefore
// defers only what depends on it: the severity for doit_report, and the month interval
// rule.
func validateReportExcludePartialIntervalsRange(ctx context.Context, getter attributeGetter, saved bool, diags *diag.Diagnostics) {
	enabled, d := reportExcludePartialIntervalsEnabled(ctx, getter)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	if !enabled {
		return
	}

	var interval types.String
	d = getter.GetAttribute(ctx, path.Root("config").AtName("time_interval"), &interval)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	var timeRange resource_report.TimeRangeValue
	d = getter.GetAttribute(ctx, path.Root("config").AtName("time_range"), &timeRange)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	var secondary resource_report.SecondaryTimeRangeValue
	d = getter.GetAttribute(ctx, path.Root("config").AtName("secondary_time_range"), &secondary)
	diags.Append(d...)
	if d.HasError() {
		return
	}

	if interval.IsUnknown() {
		return
	}
	if timeRange.IsNull() || timeRange.IsUnknown() {
		return
	}
	if timeRange.Unit.IsNull() || timeRange.Unit.IsUnknown() {
		return
	}
	effectiveInterval := reportEffectiveTimeInterval(interval)
	// Only the current period of `unit` is certain to start inside the current
	// interval. "last 1 <unit>" with include_current is the same range.
	if !reportTimeRangeIsCurrentPeriod(timeRange) {
		return
	}

	unit := timeRange.Unit.ValueString()
	if !reportCurrentRangeHasNoCompleteInterval(unit, effectiveInterval) {
		return
	}
	// With a secondary range set, a month interval uses the API's "day" rule: the
	// range is rejected only when it starts on or after the start of yesterday, so
	// the current month fails on its first two days only.
	if unit == "month" && effectiveInterval == "month" {
		if secondary.IsUnknown() {
			return
		}
		if !secondary.IsNull() {
			return
		}
	}

	reason := fmt.Sprintf("the current %s starts inside the current %s", unit, effectiveInterval)
	if unit == "day" {
		reason = "the current day is never complete"
	}
	fixUnit := effectiveInterval
	if fixUnit == "hour" {
		fixUnit = "day"
	}
	intervalNote := ""
	if interval.IsNull() {
		intervalNote = " (the default)"
	}
	detail := fmt.Sprintf("`exclude_partial_intervals = true` ends the time range at the last complete `time_interval` (%q%s), "+
		"but the time range is the current %s and %s, so no complete interval is left. ",
		effectiveInterval, intervalNote, unit, reason)
	fix := fmt.Sprintf("Use `time_range = { mode = \"last\", unit = %q, amount = 1, include_current = false }` "+
		"(the last complete %s), or set `exclude_partial_intervals = false`.", fixUnit, fixUnit)

	if !secondary.IsUnknown() && !secondary.IsNull() {
		diags.AddAttributeError(
			reportExcludePartialIntervalsPath(),
			reportNoCompleteIntervalSummary,
			detail+"With a `secondary_time_range`, the API rejects this with a 400. "+fix,
		)
		return
	}
	if !saved {
		// A query fails with or without a secondary range, so an unknown one does not
		// change the result.
		diags.AddAttributeError(
			reportExcludePartialIntervalsPath(),
			reportNoCompleteIntervalSummary,
			detail+"Running the query returns 404 (`no_complete_interval_found`), or 400 with a `secondary_time_range`. "+fix,
		)
		return
	}
	// A report: the severity depends on whether the secondary range resolves to a value.
	if secondary.IsUnknown() {
		return
	}
	diags.AddAttributeWarning(
		reportExcludePartialIntervalsPath(),
		reportNoCompleteIntervalSummary,
		detail+"The API saves the report, but running it (in the console or with `doit_report_result`) returns 404 (`no_complete_interval_found`). "+fix,
	)
}

// validateReportExcludePartialIntervalsCustomSecondary rejects a custom
// secondary_time_range that lies inside one interval of the shifted baseline, when the
// primary range ends today.
//
// With the option on, the API shifts "now" back by the distance between the end of the
// primary range and the end of the secondary range, and then requires the secondary range
// to start before the current interval of that shifted day (omni
// querytypes.calculateTimeShiftedBaselineNow and isExclusionRangeIncorrect). A primary
// range that ends today (mode "last" with include_current, or the current day) shifts
// "now" onto the end of the custom range, so the result depends on the custom range alone
// and not on the date: a secondary range that starts on or after the start of the
// interval its end falls in has no complete interval, and create, update and query return
// 400. Other primary ranges end on a day that depends on the date, so they are left to
// the API.
func validateReportExcludePartialIntervalsCustomSecondary(ctx context.Context, getter attributeGetter, diags *diag.Diagnostics) {
	enabled, d := reportExcludePartialIntervalsEnabled(ctx, getter)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	if !enabled {
		return
	}

	var interval types.String
	d = getter.GetAttribute(ctx, path.Root("config").AtName("time_interval"), &interval)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	var timeRange resource_report.TimeRangeValue
	d = getter.GetAttribute(ctx, path.Root("config").AtName("time_range"), &timeRange)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	var secondary resource_report.SecondaryTimeRangeValue
	d = getter.GetAttribute(ctx, path.Root("config").AtName("secondary_time_range"), &secondary)
	diags.Append(d...)
	if d.HasError() {
		return
	}

	if interval.IsUnknown() {
		return
	}
	if timeRange.IsNull() || timeRange.IsUnknown() {
		return
	}
	if secondary.IsNull() || secondary.IsUnknown() {
		return
	}
	if secondary.CustomTimeRange.IsNull() || secondary.CustomTimeRange.IsUnknown() {
		return
	}
	if secondary.CustomTimeRange.From.IsNull() || secondary.CustomTimeRange.From.IsUnknown() {
		return
	}
	if secondary.CustomTimeRange.To.IsNull() || secondary.CustomTimeRange.To.IsUnknown() {
		return
	}
	if !reportPrimaryRangeEndsToday(timeRange) {
		return
	}

	from, err := time.Parse(time.RFC3339Nano, secondary.CustomTimeRange.From.ValueString())
	if err != nil {
		return
	}
	to, err := time.Parse(time.RFC3339Nano, secondary.CustomTimeRange.To.ValueString())
	if err != nil {
		return
	}
	effectiveInterval := reportEffectiveTimeInterval(interval)
	if !reportCustomSecondaryHasNoCompleteInterval(from, to, effectiveInterval) {
		return
	}
	diags.AddAttributeError(
		path.Root("config").AtName("secondary_time_range").AtName("custom_time_range"),
		"No Complete Interval In Secondary Time Range",
		fmt.Sprintf("`exclude_partial_intervals = true` ends the secondary time range at the last complete `time_interval` (%q), "+
			"but the primary time range ends today, so the API compares the secondary range with the day it ends on (%s): "+
			"the secondary range %s, so no complete interval is left. "+
			"The API rejects this with a 400. Start the secondary range earlier, or set `exclude_partial_intervals = false`.",
			effectiveInterval, to.UTC().Format("2006-01-02"), reportSecondaryStartDescription(effectiveInterval)),
	)
}

// reportPrimaryRangeEndsToday reports whether the primary range ends today whatever the
// date: mode "last" with include_current (the API ends it today, whatever the amount),
// or the current day.
func reportPrimaryRangeEndsToday(timeRange resource_report.TimeRangeValue) bool {
	if timeRange.Mode.IsNull() || timeRange.Mode.IsUnknown() {
		return false
	}
	mode := timeRange.Mode.ValueString()
	if mode == "last" {
		if timeRange.IncludeCurrent.IsNull() || timeRange.IncludeCurrent.IsUnknown() {
			return false
		}
		return timeRange.IncludeCurrent.ValueBool()
	}
	if mode != "current" {
		return false
	}
	if timeRange.Unit.IsNull() || timeRange.Unit.IsUnknown() {
		return false
	}
	return timeRange.Unit.ValueString() == "day"
}

// reportCustomSecondaryHasNoCompleteInterval reports whether the API rejects a custom
// secondary range from..to once the primary range ends today. The API truncates both
// ends to UTC days, and rejects the range when its start is on or after the start of the
// current interval of the day its end falls in. With a secondary range, a month interval
// uses the start of the day before (the API's day rule), as for the primary range.
// Legacy intervals and unknown spellings never reject.
func reportCustomSecondaryHasNoCompleteInterval(from, to time.Time, interval string) bool {
	fromDay := from.UTC().Truncate(24 * time.Hour)
	toDay := to.UTC().Truncate(24 * time.Hour)
	if toDay.Before(fromDay) {
		return false
	}
	var start time.Time
	switch interval {
	case "hour", "day":
		start = toDay
	case "week":
		start = toDay.AddDate(0, 0, -((int(toDay.Weekday()) + 6) % 7))
	case "month":
		start = toDay.AddDate(0, 0, -1)
	case "quarter":
		start = time.Date(toDay.Year(), toDay.Month()-(toDay.Month()-1)%3, 1, 0, 0, 0, 0, time.UTC)
	case "year":
		start = time.Date(toDay.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	default:
		return false
	}
	return !fromDay.Before(start)
}

// reportSecondaryStartDescription says where the rejected secondary range starts, for
// a message.
func reportSecondaryStartDescription(interval string) string {
	switch interval {
	case "week":
		return "starts in the same week as that day"
	case "month":
		return "starts on that day or the day before (a monthly interval with a secondary range uses the daily rule)"
	case "quarter":
		return "starts in the same quarter as that day"
	case "year":
		return "starts in the same year as that day"
	default:
		return "starts on that day"
	}
}

// reportCurrentRangeHasNoCompleteInterval reports whether the current period of unit
// always starts inside the current time interval, so that no complete interval is
// left once partial intervals are excluded. Only combinations that fail on every day
// are listed, as measured against the API (inline query, with and without a
// secondary range), and in the API's code (omni querytypes.isExclusionRangeIncorrect:
// a range fails when it starts on or after the start of the current interval).
// month/month fails on every day only without a secondary range: with one, the
// current interval of a month interval is the day (the caller checks that):
//
//   - a day, whatever the interval: the interval ends at the latest yesterday;
//   - a period as long as the interval: week/week, month/month, quarter/quarter,
//     year/year;
//   - a period nested in a longer interval: month in quarter or year, quarter in year.
//
// A week in a month, quarter or year, or a month in a week, only fails when the
// week or month happens to start inside the current interval (the API fails
// week/quarter, week/year and month/week on some days only), so they are not listed.
// Legacy intervals are never listed: the API ignores the option for them.
func reportCurrentRangeHasNoCompleteInterval(unit, interval string) bool {
	switch interval {
	case "hour", "day", "week", "month", "quarter", "year":
	default:
		return false
	}
	switch unit {
	case "day":
		return true
	case "week":
		return interval == "week"
	case "month":
		return interval == "month" || interval == "quarter" || interval == "year"
	case "quarter":
		return interval == "quarter" || interval == "year"
	case "year":
		return interval == "year"
	default:
		return false
	}
}

// reportTimeRangeIsCurrentPeriod reports whether the time range starts at the beginning
// of the current period of its unit and ends today: mode "current", or mode "last" with
// include_current. For "last" the API reduces the amount by one when it includes the
// current period and clamps it at zero (omni querytypes.getTimeSettingsLastInterval), so
// an amount of 0, 1 or none is the current period, and 2 or more reaches back. A null
// amount is the API's 0. A null or unknown field is not enough to say so, except a null
// amount.
func reportTimeRangeIsCurrentPeriod(timeRange resource_report.TimeRangeValue) bool {
	if timeRange.Mode.IsNull() || timeRange.Mode.IsUnknown() {
		return false
	}
	mode := timeRange.Mode.ValueString()
	if mode == "current" {
		return true
	}
	if mode != "last" {
		return false
	}
	if timeRange.IncludeCurrent.IsNull() || timeRange.IncludeCurrent.IsUnknown() {
		return false
	}
	if !timeRange.IncludeCurrent.ValueBool() {
		return false
	}
	if timeRange.Amount.IsUnknown() {
		return false
	}
	if timeRange.Amount.IsNull() {
		return true
	}
	return timeRange.Amount.ValueInt64() <= 1
}

// reportDefaultTimeInterval is the time_interval the API uses when none is given: a
// report created without one stores "day" whatever its time range, and a query without
// one runs by day (measured on the CI tenant; the spec states no default).
const reportDefaultTimeInterval = "day"

// reportEffectiveTimeInterval is the configured time_interval, or the API default when
// it is null. An unknown one has no interval ("") and matches no rule.
func reportEffectiveTimeInterval(interval types.String) string {
	if interval.IsUnknown() {
		return ""
	}
	if interval.IsNull() {
		return reportDefaultTimeInterval
	}
	return interval.ValueString()
}
