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

// reportExcludePartialIntervalsValidator fails early on the configurations the API
// rejects when `config.exclude_partial_intervals` is true, and warns about the ones
// where it has no effect.
//
// With the flag on, the API ends the time range at the last complete interval of
// `time_interval`. A range whose start lies inside the current interval has no
// complete interval left: running the report or query returns 404
// (`no_complete_interval_found`), and creating, updating or querying with a
// `secondary_time_range` returns 400. Only the cases that fail on every day are
// validated. Whether a `week` range fits into a `month`, `quarter` or `year`, or a
// longer `last` range into its interval, depends on today's date and is left to the
// API. Measured on the CI tenant in 2026-12 (see reportCurrentRangeHasNoCompleteInterval).
type reportExcludePartialIntervalsValidator struct{}

var _ resource.ConfigValidator = reportExcludePartialIntervalsValidator{}

func (v reportExcludePartialIntervalsValidator) Description(_ context.Context) string {
	return "Validates that exclude_partial_intervals leaves a complete interval in the time range"
}

func (v reportExcludePartialIntervalsValidator) MarkdownDescription(_ context.Context) string {
	return "Validates that `exclude_partial_intervals` leaves a complete interval in the time range"
}

func (v reportExcludePartialIntervalsValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	validateReportExcludePartialIntervalsLegacyInterval(ctx, req.Config, nil, &resp.Diagnostics)
	// The configuration alone cannot tell whether an omitted secondary_time_range is
	// stored (an update keeps it), so that check is left to ModifyPlan.
	validateReportExcludePartialIntervalsRange(ctx, req.Config, nil, true, &resp.Diagnostics)
}

// reportExcludePartialIntervalsDataSourceValidator applies the same rules to the
// report_query data source, whose config reuses the report resource types. An
// inline query always runs, so every rejected configuration fails the read.
type reportExcludePartialIntervalsDataSourceValidator struct{}

var _ datasource.ConfigValidator = reportExcludePartialIntervalsDataSourceValidator{}

func (v reportExcludePartialIntervalsDataSourceValidator) Description(ctx context.Context) string {
	return reportExcludePartialIntervalsValidator{}.Description(ctx)
}

func (v reportExcludePartialIntervalsDataSourceValidator) MarkdownDescription(ctx context.Context) string {
	return reportExcludePartialIntervalsValidator{}.MarkdownDescription(ctx)
}

func (v reportExcludePartialIntervalsDataSourceValidator) ValidateDataSource(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	validateReportExcludePartialIntervalsLegacyInterval(ctx, req.Config, nil, &resp.Diagnostics)
	validateReportExcludePartialIntervalsRange(ctx, req.Config, nil, false, &resp.Diagnostics)
}

// reportExcludePartialIntervalsPath is the attribute the diagnostics point at.
func reportExcludePartialIntervalsPath() path.Path {
	return path.Root("config").AtName("exclude_partial_intervals")
}

// reportExcludePartialIntervalsEnabled reports whether the configuration turns the
// option on. It is false when the configuration omits it (the schema default is false)
// or leaves it unknown, and the second result carries the diagnostics of the read.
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
// CI tenant), so this is a warning, not an error.
//
// Without priorState (ValidateConfig) it checks a configured time_interval. With
// priorState (ModifyPlan on update) it checks only a stored one that the
// configuration omits, which the API keeps: a configured one was already checked,
// and checking it twice would warn twice.
func validateReportExcludePartialIntervalsLegacyInterval(ctx context.Context, getter, priorState attributeGetter, diags *diag.Diagnostics) {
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
	if priorState != nil {
		if !interval.IsNull() {
			return
		}
		d = priorState.GetAttribute(ctx, path.Root("config").AtName("time_interval"), &interval)
		diags.Append(d...)
		if d.HasError() {
			return
		}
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

// validateReportExcludePartialIntervalsRange rejects `exclude_partial_intervals = true`
// together with a time range that is always inside the current interval.
//
// priorState, when non-nil, supplies time_interval, time_range and
// secondary_time_range when the config omits them: they are Optional+Computed and the
// API keeps the stored value on update, then validates the merged config. A null
// time_interval on create is the API default, which is unknown here, so the check
// defers.
//
// secondaryMayBeStored is true for the resource's ConfigValidator, which has no state:
// an omitted secondary_time_range may be a stored one there, so a check that needs it
// absent defers to ModifyPlan. The query data source and ModifyPlan pass false.
func validateReportExcludePartialIntervalsRange(ctx context.Context, getter, priorState attributeGetter, secondaryMayBeStored bool, diags *diag.Diagnostics) {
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
	if interval.IsNull() && priorState != nil {
		d = priorState.GetAttribute(ctx, path.Root("config").AtName("time_interval"), &interval)
		diags.Append(d...)
		if d.HasError() {
			return
		}
	}

	var timeRange resource_report.TimeRangeValue
	d = getter.GetAttribute(ctx, path.Root("config").AtName("time_range"), &timeRange)
	diags.Append(d...)
	if d.HasError() {
		return
	}
	if timeRange.IsNull() && priorState != nil {
		d = priorState.GetAttribute(ctx, path.Root("config").AtName("time_range"), &timeRange)
		diags.Append(d...)
		if d.HasError() {
			return
		}
	}

	if interval.IsNull() || interval.IsUnknown() {
		return
	}
	if timeRange.IsNull() || timeRange.IsUnknown() {
		return
	}
	if timeRange.Mode.IsNull() || timeRange.Mode.IsUnknown() {
		return
	}
	if timeRange.Unit.IsNull() || timeRange.Unit.IsUnknown() {
		return
	}

	// Only the current period of `unit` is certain to start inside the current
	// interval. "last 1 <unit>" with include_current is the same range.
	if !reportTimeRangeIsCurrentPeriod(timeRange) {
		return
	}

	unit := timeRange.Unit.ValueString()
	if !reportCurrentRangeHasNoCompleteInterval(unit, interval.ValueString()) {
		return
	}
	// With a secondary range set, a month interval uses the API's "day" rule: the
	// range is rejected only when it starts on or after the start of yesterday, so
	// the current month fails on its first two days only (omni
	// querytypes.isExclusionRangeIncorrect, reached through
	// ProcessTimeRangesForQuery for queries and for report validation).
	if unit == "month" && interval.ValueString() == "month" {
		var secondary resource_report.SecondaryTimeRangeValue
		d = getter.GetAttribute(ctx, path.Root("config").AtName("secondary_time_range"), &secondary)
		diags.Append(d...)
		if d.HasError() {
			return
		}
		if secondary.IsNull() && priorState != nil {
			d = priorState.GetAttribute(ctx, path.Root("config").AtName("secondary_time_range"), &secondary)
			diags.Append(d...)
			if d.HasError() {
				return
			}
		}
		if !secondary.IsNull() {
			return
		}
		if secondaryMayBeStored {
			return
		}
	}
	reason := fmt.Sprintf("the current %s starts inside the current %s", unit, interval.ValueString())
	if unit == "day" {
		reason = "the current day is never complete: the range ends at yesterday at the latest " +
			"(the day before yesterday before 18:00 UTC for `hour` and `day` intervals, the end of the previous period for longer ones)"
	}
	fixUnit := interval.ValueString()
	if fixUnit == "hour" {
		fixUnit = "day"
	}
	diags.AddAttributeError(
		reportExcludePartialIntervalsPath(),
		"No Complete Interval In Time Range",
		fmt.Sprintf("`exclude_partial_intervals = true` ends the time range at the last complete `time_interval` (%q), "+
			"but the time range is the current %s and %s, so no complete interval is left. "+
			"The API rejects this: running the report or query returns 404 (`no_complete_interval_found`), and creating, "+
			"updating or querying with a `secondary_time_range` returns 400. "+
			"Use `time_range = { mode = \"last\", unit = %q, amount = 2, include_current = true }`, or set `exclude_partial_intervals = false`.",
			interval.ValueString(), unit, reason, fixUnit),
	)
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

// reportTimeRangeIsCurrentPeriod reports whether the time range is the current period
// of its unit: mode "current", or mode "last" with an amount of 1 that includes the
// current period (the API treats both alike). A null or unknown field is not enough to
// say so.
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
	if timeRange.Amount.IsNull() || timeRange.Amount.IsUnknown() {
		return false
	}
	if timeRange.IncludeCurrent.IsNull() || timeRange.IncludeCurrent.IsUnknown() {
		return false
	}
	return timeRange.Amount.ValueInt64() == 1 && timeRange.IncludeCurrent.ValueBool()
}
