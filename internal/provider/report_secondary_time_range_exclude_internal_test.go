package provider

import (
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// With the option on, the API checks the overlap of the primary and secondary ranges after it has
// clipped both, so the two checks that compare the ranges as configured are left to the API. With
// the option off, null or false they run as before. Two checks do not depend on the option and run
// always: a secondary amount that is not positive, and a relative secondary range on a primary range
// longer than a year (the API refuses that before it looks at any date).
func TestValidateReportSecondaryTimeRange_ExcludePartialIntervals(t *testing.T) {
	ctx := t.Context()
	s := types.StringValue
	i := types.Int64Value
	nullCTR := resource_report.NewCustomTimeRangeValueNull()
	trCustom := secondaryTestTimeRange(ctx, s("custom"), types.StringNull(), types.Int64Null())
	primary := secondaryTestCTR(ctx, s("2024-01-01T00:00:00Z"), s("2024-12-31T23:59:59Z"))
	overlapping := secondaryTestCustom(ctx, secondaryTestCTR(ctx, s("2024-12-30T00:00:00Z"), s("2025-01-05T00:00:00Z")))
	yearShift := secondaryTestRelative(ctx, i(1), s("year"), types.BoolValue(false))
	zeroShift := secondaryTestRelative(ctx, i(0), s("day"), types.BoolValue(false))
	build := func(exclude types.Bool, tr resource_report.TimeRangeValue, ctr resource_report.CustomTimeRangeValue, sec resource_report.SecondaryTimeRangeValue) tfsdk.Config {
		cfgMap := validCumulativeComparisonConfigMap(ctx, t)
		cfgMap["layout"] = s("table")
		cfgMap["time_range"] = tr
		cfgMap["custom_time_range"] = ctr
		cfgMap["secondary_time_range"] = sec
		cfgMap["exclude_partial_intervals"] = exclude
		return buildReportConfigWithMap(ctx, t, cfgMap)
	}
	last := func(amount int64, unit string) resource_report.TimeRangeValue {
		return secondaryTestTimeRange(ctx, s("last"), s(unit), i(amount))
	}

	tests := []struct {
		name      string
		exclude   types.Bool
		tr        resource_report.TimeRangeValue
		ctr       resource_report.CustomTimeRangeValue
		sec       resource_report.SecondaryTimeRangeValue
		wantError bool
	}{
		{name: "custom ranges that overlap, option null", exclude: types.BoolNull(), tr: trCustom, ctr: primary, sec: overlapping, wantError: true},
		{name: "custom ranges that overlap, option false", exclude: types.BoolValue(false), tr: trCustom, ctr: primary, sec: overlapping, wantError: true},
		{name: "custom ranges that overlap, option true: the API clips them first", exclude: types.BoolValue(true), tr: trCustom, ctr: primary, sec: overlapping},
		{name: "custom ranges that overlap, option unknown defers", exclude: types.BoolUnknown(), tr: trCustom, ctr: primary, sec: overlapping},
		{name: "last 2 years with a year shift, option false", exclude: types.BoolValue(false), tr: last(2, "year"), ctr: nullCTR, sec: yearShift, wantError: true},
		// The API rejects a relative secondary range on a primary range longer than a year before it
		// looks at any date, so this check does not depend on the option.
		{name: "last 2 years with a year shift, option true", exclude: types.BoolValue(true), tr: last(2, "year"), ctr: nullCTR, sec: yearShift, wantError: true},
		{name: "last 2 years with a year shift, option unknown", exclude: types.BoolUnknown(), tr: last(2, "year"), ctr: nullCTR, sec: yearShift, wantError: true},
		{name: "13-month custom primary with a year shift, option true", exclude: types.BoolValue(true), tr: trCustom, ctr: secondaryTestCTR(ctx, s("2023-12-01T00:00:00Z"), s("2024-12-31T00:00:00Z")), sec: yearShift},
		{name: "13-month custom primary with a year shift, option false", exclude: types.BoolValue(false), tr: trCustom, ctr: secondaryTestCTR(ctx, s("2023-12-01T00:00:00Z"), s("2024-12-31T00:00:00Z")), sec: yearShift, wantError: true},
		{name: "a zero amount does not depend on the ranges, option true", exclude: types.BoolValue(true), tr: last(7, "day"), ctr: nullCTR, sec: zeroShift, wantError: true},
		{name: "a zero amount, option false", exclude: types.BoolValue(false), tr: last(7, "day"), ctr: nullCTR, sec: zeroShift, wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diagnostics diag.Diagnostics
			validateReportSecondaryTimeRange(ctx, build(tt.exclude, tt.tr, tt.ctr, tt.sec), nil, &diagnostics)
			if got := diagnostics.HasError(); got != tt.wantError {
				t.Fatalf("error = %v, want %v: %v", got, tt.wantError, diagnostics)
			}
		})
	}
}
