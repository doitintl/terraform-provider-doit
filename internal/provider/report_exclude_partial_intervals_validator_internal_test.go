package provider

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// excludePartialTimeRange builds a time_range with every field given explicitly.
func excludePartialTimeRange(ctx context.Context, mode, unit types.String, amount types.Int64, includeCurrent types.Bool) resource_report.TimeRangeValue {
	return resource_report.NewTimeRangeValueMust(resource_report.TimeRangeValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"amount":          amount,
		"include_current": includeCurrent,
		"mode":            mode,
		"unit":            unit,
	})
}

// excludePartialConfig builds a report config with the three attributes the
// validator reads. Everything else is the shared valid map with no secondary range.
func excludePartialConfig(ctx context.Context, t *testing.T, interval types.String, exclude types.Bool, tr resource_report.TimeRangeValue) tfsdk.Config {
	t.Helper()
	return excludePartialConfigWithSecondary(ctx, t, interval, exclude, tr, resource_report.NewSecondaryTimeRangeValueNull())
}

// excludePartialConfigWithSecondary is excludePartialConfig with a secondary range.
func excludePartialConfigWithSecondary(ctx context.Context, t *testing.T, interval types.String, exclude types.Bool, tr resource_report.TimeRangeValue, secondary resource_report.SecondaryTimeRangeValue) tfsdk.Config {
	t.Helper()
	cfgMap := validCumulativeComparisonConfigMap(ctx, t)
	cfgMap["layout"] = types.StringValue("table")
	cfgMap["secondary_time_range"] = secondary
	cfgMap["exclude_partial_intervals"] = exclude
	cfgMap["time_interval"] = interval
	cfgMap["time_range"] = tr
	return buildReportConfigWithMap(ctx, t, cfgMap)
}

func TestReportCurrentRangeHasNoCompleteInterval(t *testing.T) {
	// Combinations the API rejects on every day (measured on the CI tenant:
	// 404 no_complete_interval_found, 400 with a secondary_time_range).
	rejected := map[[2]string]bool{
		{"day", "hour"}: true, {"day", "day"}: true, {"day", "week"}: true,
		{"day", "month"}: true, {"day", "quarter"}: true, {"day", "year"}: true,
		{"week", "week"}:       true,
		{"month", "month"}:     true,
		{"month", "quarter"}:   true,
		{"month", "year"}:      true,
		{"quarter", "quarter"}: true,
		{"quarter", "year"}:    true,
		{"year", "year"}:       true,
	}
	units := []string{"day", "week", "month", "quarter", "year"}
	intervals := []string{"hour", "day", "week", "month", "quarter", "year"}
	for _, unit := range units {
		for _, interval := range intervals {
			want := rejected[[2]string{unit, interval}]
			if got := reportCurrentRangeHasNoCompleteInterval(unit, interval); got != want {
				t.Errorf("unit %q, interval %q: got %v, want %v", unit, interval, got, want)
			}
		}
	}

	// Calendar-dependent combinations: the API fails them only on some days
	// (week/quarter, week/year and month/week returned 404 on 2026-12-02 but
	// succeed when the week or month starts inside the previous interval).
	for _, c := range [][2]string{{"week", "month"}, {"week", "quarter"}, {"week", "year"}, {"month", "week"}, {"month", "day"}, {"month", "hour"}, {"quarter", "month"}, {"year", "quarter"}} {
		if reportCurrentRangeHasNoCompleteInterval(c[0], c[1]) {
			t.Errorf("unit %q, interval %q is calendar-dependent and must not be rejected", c[0], c[1])
		}
	}

	// Legacy intervals ignore the option; unknown spellings are left to the API.
	for _, interval := range []string{"dayCumSum", "isoweek", "week_day", "", "fortnight"} {
		if reportCurrentRangeHasNoCompleteInterval("day", interval) {
			t.Errorf("interval %q must not be rejected", interval)
		}
	}
	if reportCurrentRangeHasNoCompleteInterval("hour", "year") || reportCurrentRangeHasNoCompleteInterval("", "year") {
		t.Error("an unsupported unit must not be rejected")
	}
}

// excludePartialDiag is the diagnostic a row expects: none, a warning or an error.
type excludePartialDiag int

const (
	excludePartialNone excludePartialDiag = iota
	excludePartialWarning
	excludePartialError
)

func assertExcludePartialDiag(t *testing.T, diagnostics diag.Diagnostics, want excludePartialDiag, summary string, wantIn ...string) {
	t.Helper()
	if want == excludePartialNone {
		if len(diagnostics) != 0 {
			t.Fatalf("diagnostics = %v, want none", diagnostics)
		}
		return
	}
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostic count = %d, want 1: %v", len(diagnostics), diagnostics)
	}
	d := diagnostics[0]
	wantSeverity := diag.SeverityError
	if want == excludePartialWarning {
		wantSeverity = diag.SeverityWarning
	}
	if d.Severity() != wantSeverity {
		t.Errorf("severity = %s, want %s", d.Severity(), wantSeverity)
	}
	if d.Summary() != summary {
		t.Errorf("summary = %q, want %q", d.Summary(), summary)
	}
	withPath, ok := d.(diag.DiagnosticWithPath)
	if !ok || !withPath.Path().Equal(reportExcludePartialIntervalsPath()) {
		t.Errorf("diagnostic path is not %s", reportExcludePartialIntervalsPath())
	}
	for _, s := range wantIn {
		if !strings.Contains(d.Detail(), s) {
			t.Errorf("detail %q does not contain %q", d.Detail(), s)
		}
	}
}

func TestValidateReportExcludePartialIntervalsRange(t *testing.T) {
	ctx := t.Context()
	s := types.StringValue
	i := types.Int64Value
	yes, no := types.BoolValue(true), types.BoolValue(false)

	current := func(unit string) resource_report.TimeRangeValue {
		return excludePartialTimeRange(ctx, s("current"), s(unit), types.Int64Null(), types.BoolNull())
	}
	last := func(amount int64, unit string, includeCurrent bool) resource_report.TimeRangeValue {
		return excludePartialTimeRange(ctx, s("last"), s(unit), i(amount), types.BoolValue(includeCurrent))
	}
	yearShift := resource_report.NewSecondaryTimeRangeValueMust(resource_report.SecondaryTimeRangeValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"amount":            i(1),
		"custom_time_range": resource_report.NewCustomTimeRangeValueNull(),
		"include_current":   no,
		"unit":              s("year"),
	})
	const E, W, N = excludePartialError, excludePartialWarning, excludePartialNone

	tests := []struct {
		name      string
		exclude   types.Bool
		interval  types.String
		tr        resource_report.TimeRangeValue
		secondary *resource_report.SecondaryTimeRangeValue
		// query is doit_report_query (it runs); otherwise doit_report (the API saves it).
		query  bool
		want   excludePartialDiag
		wantIn []string
	}{
		// The option is off, omitted or unknown: nothing to check.
		{name: "option false", exclude: no, interval: s("day"), tr: current("day"), query: true},
		{name: "option null", exclude: types.BoolNull(), interval: s("day"), tr: current("day"), query: true},
		{name: "option unknown", exclude: types.BoolUnknown(), interval: s("day"), tr: current("day"), query: true},

		// Always empty. A query runs: error. A saved report: warning, or error with a
		// secondary range, which the API rejects.
		{name: "query: current day, day interval", exclude: yes, interval: s("day"), tr: current("day"), query: true, want: E, wantIn: []string{"Running the query returns 404", "the current day is never complete"}},
		{name: "report: current day, day interval", exclude: yes, interval: s("day"), tr: current("day"), want: W, wantIn: []string{"The API saves the report", "404"}},
		{name: "report: current day, day interval, secondary range", exclude: yes, interval: s("day"), tr: current("day"), secondary: &yearShift, want: E, wantIn: []string{"400"}},
		{name: "query: current day, hour interval", exclude: yes, interval: s("hour"), tr: current("day"), query: true, want: E},
		{name: "query: current day, year interval", exclude: yes, interval: s("year"), tr: current("day"), query: true, want: E},
		{name: "query: current week, week interval", exclude: yes, interval: s("week"), tr: current("week"), query: true, want: E},
		{name: "query: current month, month interval", exclude: yes, interval: s("month"), tr: current("month"), query: true, want: E, wantIn: []string{"the current month starts inside the current month"}},
		{name: "report: current month, month interval", exclude: yes, interval: s("month"), tr: current("month"), want: W},
		{name: "query: current month, quarter interval", exclude: yes, interval: s("quarter"), tr: current("month"), query: true, want: E},
		{name: "query: current month, year interval", exclude: yes, interval: s("year"), tr: current("month"), query: true, want: E},
		{name: "query: current quarter, year interval", exclude: yes, interval: s("year"), tr: current("quarter"), query: true, want: E},
		{name: "query: current year, year interval", exclude: yes, interval: s("year"), tr: current("year"), query: true, want: E},
		{name: "report: current year, year interval", exclude: yes, interval: s("year"), tr: current("year"), want: W},
		{name: "report: current year, year interval, secondary range", exclude: yes, interval: s("year"), tr: current("year"), secondary: &yearShift, want: E},
		{name: "query: last 1 day including current is the current day", exclude: yes, interval: s("day"), tr: last(1, "day", true), query: true, want: E},
		{name: "query: last 1 month including current is the current month", exclude: yes, interval: s("month"), tr: last(1, "month", true), query: true, want: E},

		// With a secondary range, a month interval uses the day rule: calendar dependent.
		{name: "query: current month, month interval, secondary range", exclude: yes, interval: s("month"), tr: current("month"), secondary: &yearShift, query: true},
		{name: "report: current month, month interval, secondary range", exclude: yes, interval: s("month"), tr: current("month"), secondary: &yearShift},
		{name: "query: current month, month interval, secondary range unknown", exclude: yes, interval: s("month"), tr: current("month"), secondary: new(resource_report.NewSecondaryTimeRangeValueUnknown()), query: true},
		{name: "query: current day, month interval, secondary range (still always empty)", exclude: yes, interval: s("month"), tr: current("day"), secondary: &yearShift, query: true, want: E},
		// An unknown secondary range defers only what depends on it. A query fails with
		// or without one (404 or 400), so only the month interval rule and the severity
		// of a report wait for it.
		{name: "query: current year, year interval, secondary range unknown is still an error", exclude: yes, interval: s("year"), tr: current("year"), secondary: new(resource_report.NewSecondaryTimeRangeValueUnknown()), query: true, want: E},
		{name: "query: current day, day interval, secondary range unknown is still an error", exclude: yes, interval: s("day"), tr: current("day"), secondary: new(resource_report.NewSecondaryTimeRangeValueUnknown()), query: true, want: E},
		{name: "report: current year, year interval, secondary range unknown defers (warning or error)", exclude: yes, interval: s("year"), tr: current("year"), secondary: new(resource_report.NewSecondaryTimeRangeValueUnknown())},

		// Valid, or depends on today's date and is left to the API.
		{name: "current month, day interval", exclude: yes, interval: s("day"), tr: current("month"), query: true},
		{name: "current month, week interval (calendar dependent)", exclude: yes, interval: s("week"), tr: current("month"), query: true},
		{name: "current week, month interval (calendar dependent)", exclude: yes, interval: s("month"), tr: current("week"), query: true},
		{name: "current year, quarter interval", exclude: yes, interval: s("quarter"), tr: current("year"), query: true},
		{name: "last 1 month excluding current", exclude: yes, interval: s("month"), tr: last(1, "month", false), query: true},
		{name: "last 2 months including current", exclude: yes, interval: s("month"), tr: last(2, "month", true), query: true},
		// For "last" with include_current the API reduces the amount by one and clamps it at
		// zero: 0, 1 and none are the current period, 2 reaches back.
		{name: "query: last 0 quarters including current is the current quarter", exclude: yes, interval: s("quarter"), tr: last(0, "quarter", true), query: true, want: E},
		{name: "query: last 1 quarter including current", exclude: yes, interval: s("quarter"), tr: last(1, "quarter", true), query: true, want: E},
		{name: "query: last quarter including current, amount omitted", exclude: yes, interval: s("quarter"), tr: excludePartialTimeRange(ctx, s("last"), s("quarter"), types.Int64Null(), yes), query: true, want: E},
		{name: "report: last quarter including current, amount omitted: warning (the API saves it)", exclude: yes, interval: s("quarter"), tr: excludePartialTimeRange(ctx, s("last"), s("quarter"), types.Int64Null(), yes), want: W},
		{name: "report: last 0 quarters including current, secondary range: error (the API rejects it)", exclude: yes, interval: s("quarter"), tr: last(0, "quarter", true), secondary: &yearShift, want: E},
		{name: "query: last 2 quarters including current reaches back", exclude: yes, interval: s("quarter"), tr: last(2, "quarter", true), query: true},
		{name: "query: last quarter including current, amount unknown defers", exclude: yes, interval: s("quarter"), tr: excludePartialTimeRange(ctx, s("last"), s("quarter"), types.Int64Unknown(), yes), query: true},
		{name: "query: last 0 quarters excluding current is the previous quarter", exclude: yes, interval: s("quarter"), tr: last(0, "quarter", false), query: true},
		{name: "query: last quarter, amount and include_current omitted", exclude: yes, interval: s("quarter"), tr: excludePartialTimeRange(ctx, s("last"), s("quarter"), types.Int64Null(), types.BoolNull()), query: true},
		{name: "query: last 0 quarters, include_current unknown defers", exclude: yes, interval: s("quarter"), tr: excludePartialTimeRange(ctx, s("last"), s("quarter"), i(0), types.BoolUnknown()), query: true},
		{name: "custom mode", exclude: yes, interval: s("month"), tr: excludePartialTimeRange(ctx, s("custom"), types.StringNull(), types.Int64Null(), types.BoolNull()), query: true},
		{name: "legacy dayCumSum ignores the option", exclude: yes, interval: s("dayCumSum"), tr: current("day"), query: true},
		{name: "legacy isoweek ignores the option", exclude: yes, interval: s("isoweek"), tr: current("week"), query: true},

		// Null, unknown and partial inputs defer.
		// An omitted time_interval is the API default, "day" (a saved report stores it, a
		// query runs by it), so the current day is always empty and other units are not.
		{name: "query: current day, time_interval omitted defaults to day", exclude: yes, interval: types.StringNull(), tr: current("day"), query: true, want: E, wantIn: []string{`"day" (the default)`}},
		{name: "report: current day, time_interval omitted defaults to day", exclude: yes, interval: types.StringNull(), tr: current("day"), want: W, wantIn: []string{`"day" (the default)`}},
		{name: "query: current month, time_interval omitted is not empty by day", exclude: yes, interval: types.StringNull(), tr: current("month"), query: true},
		{name: "query: current year, time_interval omitted is not empty by day", exclude: yes, interval: types.StringNull(), tr: current("year"), query: true},
		{name: "time_interval unknown", exclude: yes, interval: types.StringUnknown(), tr: current("day"), query: true},
		{name: "time_range null", exclude: yes, interval: s("day"), tr: resource_report.NewTimeRangeValueNull(), query: true},
		{name: "time_range unknown", exclude: yes, interval: s("day"), tr: resource_report.NewTimeRangeValueUnknown(), query: true},
		{name: "mode null", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, types.StringNull(), s("day"), types.Int64Null(), types.BoolNull()), query: true},
		{name: "mode unknown", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, types.StringUnknown(), s("day"), types.Int64Null(), types.BoolNull()), query: true},
		{name: "unit null", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("current"), types.StringNull(), types.Int64Null(), types.BoolNull()), query: true},
		{name: "unit unknown", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("current"), types.StringUnknown(), types.Int64Null(), types.BoolNull()), query: true},
		{name: "last with amount unknown", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("last"), s("day"), types.Int64Unknown(), yes), query: true},
		{name: "last with include_current unknown", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("last"), s("day"), i(1), types.BoolUnknown()), query: true},

		// The message suggests the last complete interval, which works with and without
		// a secondary range (measured).
		{name: "message: current day, hour interval", exclude: yes, interval: s("hour"), tr: current("day"), query: true, want: E, wantIn: []string{`unit = "day", amount = 1, include_current = false`}},
		{name: "message: current month, year interval", exclude: yes, interval: s("year"), tr: current("month"), query: true, want: E, wantIn: []string{`unit = "year", amount = 1, include_current = false`}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			secondary := resource_report.NewSecondaryTimeRangeValueNull()
			if tt.secondary != nil {
				secondary = *tt.secondary
			}
			config := excludePartialConfigWithSecondary(ctx, t, tt.interval, tt.exclude, tt.tr, secondary)
			var diagnostics diag.Diagnostics
			validateReportExcludePartialIntervalsRange(ctx, config, !tt.query, &diagnostics)
			assertExcludePartialDiag(t, diagnostics, tt.want, reportNoCompleteIntervalSummary, tt.wantIn...)
		})
	}
}

func TestValidateReportExcludePartialIntervalsLegacyInterval(t *testing.T) {
	ctx := t.Context()
	s := types.StringValue
	yes, no := types.BoolValue(true), types.BoolValue(false)
	tr := excludePartialTimeRange(ctx, s("last"), s("month"), types.Int64Value(3), yes)

	tests := []struct {
		name     string
		exclude  types.Bool
		interval types.String
		want     bool
	}{
		{name: "dayCumSum", exclude: yes, interval: s("dayCumSum"), want: true},
		{name: "isoweek", exclude: yes, interval: s("isoweek"), want: true},
		{name: "week_day", exclude: yes, interval: s("week_day"), want: true},
		{name: "month", exclude: yes, interval: s("month")},
		{name: "option false", exclude: no, interval: s("isoweek")},
		{name: "option null", exclude: types.BoolNull(), interval: s("isoweek")},
		{name: "option unknown", exclude: types.BoolUnknown(), interval: s("isoweek")},
		{name: "interval null", exclude: yes, interval: types.StringNull()},
		{name: "interval unknown", exclude: yes, interval: types.StringUnknown()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diagnostics diag.Diagnostics
			validateReportExcludePartialIntervalsLegacyInterval(ctx, excludePartialConfig(ctx, t, tt.interval, tt.exclude, tr), &diagnostics)
			want := excludePartialNone
			if tt.want {
				want = excludePartialWarning
			}
			assertExcludePartialDiag(t, diagnostics, want, "Exclude Partial Intervals Has No Effect", tt.interval.ValueString())
		})
	}
}

// The doit_report checks run in ModifyPlan on the planned values: a value kept by
// lifecycle.ignore_changes is the planned one, and on update an attribute the plan
// holds as unknown because the configuration omits it is the stored one.
func TestValidateReportExcludePartialIntervalsPlan(t *testing.T) {
	ctx := t.Context()
	s := types.StringValue
	yes, no := types.BoolValue(true), types.BoolValue(false)
	resourceSchema := resource_report.ReportResourceSchema(ctx)
	current := func(unit string) resource_report.TimeRangeValue {
		return excludePartialTimeRange(ctx, s("current"), s(unit), types.Int64Null(), types.BoolNull())
	}
	yearShift := resource_report.NewSecondaryTimeRangeValueMust(resource_report.SecondaryTimeRangeValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"amount":            types.Int64Value(1),
		"custom_time_range": resource_report.NewCustomTimeRangeValueNull(),
		"include_current":   no,
		"unit":              s("year"),
	})
	nullSec := resource_report.NewSecondaryTimeRangeValueNull()
	unknownSec := resource_report.NewSecondaryTimeRangeValueUnknown()
	type values struct {
		interval  types.String
		exclude   types.Bool
		tr        resource_report.TimeRangeValue
		secondary resource_report.SecondaryTimeRangeValue
	}
	build := func(v values) tfsdk.Config {
		return excludePartialConfigWithSecondary(ctx, t, v.interval, v.exclude, v.tr, v.secondary)
	}

	tests := []struct {
		name         string
		config, plan values
		state        *values
		want         excludePartialDiag
		wantSummary  string
	}{
		// On create the framework plans an omitted secondary_time_range unknown (the
		// prior state is null, so MarkComputedNilsAsUnknown runs), while the
		// configuration is null: the check must read the configuration there.
		{
			name:   "create: always empty, secondary range omitted (plans unknown): warning (the API saves it)",
			config: values{s("year"), yes, current("year"), nullSec}, plan: values{s("year"), yes, current("year"), unknownSec},
			want: excludePartialWarning, wantSummary: reportNoCompleteIntervalSummary,
		},
		{
			name:   "create: always empty, secondary range set: error (the API rejects it)",
			config: values{s("year"), yes, current("year"), yearShift}, plan: values{s("year"), yes, current("year"), yearShift},
			want: excludePartialError, wantSummary: reportNoCompleteIntervalSummary,
		},
		{
			name:   "create: always empty, secondary range is an unknown reference: deferred",
			config: values{s("year"), yes, current("year"), unknownSec}, plan: values{s("year"), yes, current("year"), unknownSec},
		},
		{
			name:   "create: month/month, secondary range omitted (plans unknown): warning",
			config: values{s("month"), yes, current("month"), nullSec}, plan: values{s("month"), yes, current("month"), unknownSec},
			want: excludePartialWarning, wantSummary: reportNoCompleteIntervalSummary,
		},
		{
			name:   "create: month/month, secondary range set: calendar dependent, left to the API",
			config: values{s("month"), yes, current("month"), yearShift}, plan: values{s("month"), yes, current("month"), yearShift},
		},
		{
			name:   "create: time_interval omitted (plans unknown) is the default day: the current year is not empty",
			config: values{types.StringNull(), yes, current("year"), nullSec}, plan: values{types.StringUnknown(), yes, current("year"), unknownSec},
		},
		{
			name:   "create: time_interval omitted (plans unknown) is the default day: the current day is empty",
			config: values{types.StringNull(), yes, current("day"), nullSec}, plan: values{types.StringUnknown(), yes, current("day"), unknownSec},
			want: excludePartialWarning, wantSummary: reportNoCompleteIntervalSummary,
		},
		{
			name:   "create: time_interval is an unknown reference: deferred",
			config: values{types.StringUnknown(), yes, current("day"), nullSec}, plan: values{types.StringUnknown(), yes, current("day"), unknownSec},
		},
		{
			name:   "update: ignore_changes keeps the stored false, the configuration says true",
			config: values{s("year"), yes, current("year"), yearShift}, plan: values{s("year"), no, current("year"), yearShift},
			state: &values{s("year"), no, current("year"), yearShift},
		},
		{
			name:   "update: omitted secondary range is the stored one (month/month is then calendar dependent)",
			config: values{s("month"), yes, current("month"), nullSec}, plan: values{s("month"), yes, current("month"), unknownSec},
			state: &values{s("month"), no, current("month"), yearShift},
		},
		{
			name:   "update: omitted secondary range, none stored: warning",
			config: values{s("month"), yes, current("month"), nullSec}, plan: values{s("month"), yes, current("month"), unknownSec},
			state: &values{s("month"), no, current("month"), nullSec},
			want:  excludePartialWarning, wantSummary: reportNoCompleteIntervalSummary,
		},
		{
			name:   "update: omitted secondary range stored, current year: error",
			config: values{s("year"), yes, current("year"), nullSec}, plan: values{s("year"), yes, current("year"), unknownSec},
			state: &values{s("year"), no, current("year"), yearShift},
			want:  excludePartialError, wantSummary: reportNoCompleteIntervalSummary,
		},
		{
			name:   "update: omitted time_interval is the stored legacy one: warning",
			config: values{types.StringNull(), yes, excludePartialTimeRange(ctx, s("last"), s("month"), types.Int64Value(3), yes), nullSec},
			plan:   values{types.StringUnknown(), yes, excludePartialTimeRange(ctx, s("last"), s("month"), types.Int64Value(3), yes), nullSec},
			state:  &values{s("isoweek"), no, excludePartialTimeRange(ctx, s("last"), s("month"), types.Int64Value(3), yes), nullSec},
			want:   excludePartialWarning, wantSummary: "Exclude Partial Intervals Has No Effect",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := build(tt.config)
			plan := build(tt.plan)
			stateRaw := tftypes.NewValue(resourceSchema.Type().TerraformType(ctx), nil)
			if tt.state != nil {
				stateRaw = build(*tt.state).Raw
			}
			req := resource.ModifyPlanRequest{
				Config: config,
				Plan:   tfsdk.Plan{Schema: resourceSchema, Raw: plan.Raw},
				State:  tfsdk.State{Schema: resourceSchema, Raw: stateRaw},
			}
			resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: resourceSchema, Raw: plan.Raw.Copy()}}
			validateReportExcludePartialIntervalsPlan(ctx, req, resp)
			assertExcludePartialDiag(t, resp.Diagnostics, tt.want, tt.wantSummary)
		})
	}
}

// TestValidateReportExcludePartialIntervals_UnknownConfig verifies that an unknown
// config wrapper defers validation in both helpers.
func TestValidateReportExcludePartialIntervals_UnknownConfig(t *testing.T) {
	ctx := t.Context()
	var diagnostics diag.Diagnostics
	config := buildUnknownReportConfig(ctx, t)
	validateReportExcludePartialIntervalsRange(ctx, config, false, &diagnostics)
	validateReportExcludePartialIntervalsLegacyInterval(ctx, config, &diagnostics)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %v, want none", diagnostics)
	}
}

// The query data source validator reports the error and the warning from the
// configuration alone.
func TestReportExcludePartialIntervalsDataSourceValidator(t *testing.T) {
	ctx := t.Context()
	s := types.StringValue
	yes := types.BoolValue(true)

	failing := excludePartialConfig(ctx, t, s("month"), yes, excludePartialTimeRange(ctx, s("current"), s("month"), types.Int64Null(), types.BoolNull()))
	legacy := excludePartialConfig(ctx, t, s("isoweek"), yes, excludePartialTimeRange(ctx, s("last"), s("month"), types.Int64Value(3), yes))

	resp := &datasource.ValidateConfigResponse{}
	reportExcludePartialIntervalsDataSourceValidator{}.ValidateDataSource(ctx, datasource.ValidateConfigRequest{Config: failing}, resp)
	assertExcludePartialDiag(t, resp.Diagnostics, excludePartialError, reportNoCompleteIntervalSummary)

	resp = &datasource.ValidateConfigResponse{}
	reportExcludePartialIntervalsDataSourceValidator{}.ValidateDataSource(ctx, datasource.ValidateConfigRequest{Config: legacy}, resp)
	assertExcludePartialDiag(t, resp.Diagnostics, excludePartialWarning, "Exclude Partial Intervals Has No Effect")

	v := reportExcludePartialIntervalsDataSourceValidator{}
	if v.Description(ctx) == "" || v.MarkdownDescription(ctx) == "" {
		t.Error("the validator must describe itself")
	}
}

// With the option on and a primary range that ends today, the API rejects a custom
// secondary range that starts on or after the start of the interval its end falls in.
// The dates below were probed against the API: each row with an error returned 400 with the
// option on and 200 with it off, and each row without one returned 200 with it on.
func TestValidateReportExcludePartialIntervalsCustomSecondary(t *testing.T) {
	ctx := t.Context()
	s := types.StringValue
	yes, no := types.BoolValue(true), types.BoolValue(false)
	last := func(amount int64, unit string, includeCurrent bool) resource_report.TimeRangeValue {
		return excludePartialTimeRange(ctx, s("last"), s(unit), types.Int64Value(amount), types.BoolValue(includeCurrent))
	}
	current := func(unit string) resource_report.TimeRangeValue {
		return excludePartialTimeRange(ctx, s("current"), s(unit), types.Int64Null(), types.BoolNull())
	}
	custom := func(from, to string) resource_report.SecondaryTimeRangeValue {
		return secondaryTestCustom(ctx, secondaryTestCTR(ctx, s(from), s(to)))
	}
	day := func(d string) string { return "2026-03-" + d + "T00:00:00Z" }
	const E, N = true, false

	tests := []struct {
		name      string
		exclude   types.Bool
		interval  types.String
		tr        resource_report.TimeRangeValue
		secondary resource_report.SecondaryTimeRangeValue
		want      bool
	}{
		// One row of each interval inside one interval, and one crossing into the previous one.
		{name: "day: one day", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: custom(day("10"), day("10")), want: E},
		{name: "day: two days", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: custom(day("09"), day("10")), want: N},
		{name: "hour: one day", exclude: yes, interval: s("hour"), tr: last(7, "day", true), secondary: custom(day("10"), day("10")), want: E},
		{name: "week: inside one week", exclude: yes, interval: s("week"), tr: last(2, "week", true), secondary: custom(day("09"), day("11")), want: E},
		{name: "week: Sunday to Monday crosses the week", exclude: yes, interval: s("week"), tr: last(2, "week", true), secondary: custom(day("08"), day("09")), want: N},
		{name: "week: two weeks", exclude: yes, interval: s("week"), tr: last(2, "week", true), secondary: custom(day("02"), day("11")), want: N},
		{name: "month: the end day and the day before (daily rule)", exclude: yes, interval: s("month"), tr: last(2, "month", true), secondary: custom(day("09"), day("10")), want: E},
		{name: "month: three days", exclude: yes, interval: s("month"), tr: last(2, "month", true), secondary: custom(day("08"), day("10")), want: N},
		{name: "quarter: inside Q1", exclude: yes, interval: s("quarter"), tr: last(2, "quarter", true), secondary: custom("2026-02-01T00:00:00Z", "2026-03-15T00:00:00Z"), want: E},
		{name: "quarter: inside Q2", exclude: yes, interval: s("quarter"), tr: last(2, "quarter", true), secondary: custom("2026-04-01T00:00:00Z", "2026-04-20T00:00:00Z"), want: E},
		{name: "quarter: crosses into Q1", exclude: yes, interval: s("quarter"), tr: last(2, "quarter", true), secondary: custom("2026-03-15T00:00:00Z", "2026-04-10T00:00:00Z"), want: N},
		{name: "year: inside one year", exclude: yes, interval: s("year"), tr: last(2, "year", true), secondary: custom("2024-02-01T00:00:00Z", "2024-06-01T00:00:00Z"), want: E},
		{name: "year: crosses the year", exclude: yes, interval: s("year"), tr: last(2, "year", true), secondary: custom("2023-12-31T00:00:00Z", "2024-01-02T00:00:00Z"), want: N},
		// The primary range ends today in these two forms only.
		{name: "primary is the current day", exclude: yes, interval: s("day"), tr: current("day"), secondary: custom(day("10"), day("10")), want: E},
		{name: "primary is the last quarter including current", exclude: yes, interval: s("day"), tr: last(0, "quarter", true), secondary: custom(day("10"), day("10")), want: E},
		{name: "time_interval omitted is the default day", exclude: yes, interval: types.StringNull(), tr: last(7, "day", true), secondary: custom(day("10"), day("10")), want: E},
		// The API truncates both ends to UTC days.
		{name: "offsets: 2026-03-10T23:30-05:00 is 2026-03-11 UTC", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: custom("2026-03-10T23:30:00-05:00", "2026-03-11T01:00:00Z"), want: E},
		{name: "offsets: the same instants one UTC day apart", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: custom("2026-03-10T23:30:00Z", "2026-03-11T00:30:00Z"), want: N},

		// Other primary ranges end on a day that depends on the date: left to the API.
		{name: "primary excludes the current period", exclude: yes, interval: s("day"), tr: last(3, "month", false), secondary: custom(day("10"), day("10")), want: N},
		{name: "primary is the current month", exclude: yes, interval: s("day"), tr: current("month"), secondary: custom(day("10"), day("10")), want: N},
		{name: "primary is custom", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("custom"), types.StringNull(), types.Int64Null(), types.BoolNull()), secondary: custom(day("10"), day("10")), want: N},
		{name: "primary include_current omitted", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("last"), s("day"), types.Int64Value(7), types.BoolNull()), secondary: custom(day("10"), day("10")), want: N},

		// Nothing to check.
		{name: "option off", exclude: no, interval: s("day"), tr: last(7, "day", true), secondary: custom(day("10"), day("10")), want: N},
		{name: "option unknown", exclude: types.BoolUnknown(), interval: s("day"), tr: last(7, "day", true), secondary: custom(day("10"), day("10")), want: N},
		{name: "time_interval unknown", exclude: yes, interval: types.StringUnknown(), tr: last(7, "day", true), secondary: custom(day("10"), day("10")), want: N},
		{name: "legacy interval", exclude: yes, interval: s("isoweek"), tr: last(7, "day", true), secondary: custom(day("10"), day("10")), want: N},
		{name: "secondary null", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: resource_report.NewSecondaryTimeRangeValueNull(), want: N},
		{name: "secondary unknown", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: resource_report.NewSecondaryTimeRangeValueUnknown(), want: N},
		{name: "secondary is relative", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: secondaryTestRelative(ctx, types.Int64Value(1), s("month"), no), want: N},
		{name: "secondary from unknown", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: secondaryTestCustom(ctx, secondaryTestCTR(ctx, types.StringUnknown(), s(day("10")))), want: N},
		{name: "secondary to null", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: secondaryTestCustom(ctx, secondaryTestCTR(ctx, s(day("10")), types.StringNull())), want: N},
		{name: "secondary from is not a timestamp (left to the timestamp validator)", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: custom("2026-03-10", day("10")), want: N},
		{name: "secondary ends before it starts (left to the API)", exclude: yes, interval: s("day"), tr: last(7, "day", true), secondary: custom(day("11"), day("10")), want: N},
		{name: "time_range null", exclude: yes, interval: s("day"), tr: resource_report.NewTimeRangeValueNull(), secondary: custom(day("10"), day("10")), want: N},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := excludePartialConfigWithSecondary(ctx, t, tt.interval, tt.exclude, tt.tr, tt.secondary)
			var diagnostics diag.Diagnostics
			validateReportExcludePartialIntervalsCustomSecondary(ctx, config, &diagnostics)
			if !tt.want {
				if len(diagnostics) != 0 {
					t.Fatalf("diagnostics = %v, want none", diagnostics)
				}
				return
			}
			if len(diagnostics) != 1 {
				t.Fatalf("diagnostic count = %d, want 1: %v", len(diagnostics), diagnostics)
			}
			d := diagnostics[0]
			if d.Severity() != diag.SeverityError || d.Summary() != "No Complete Interval In Secondary Time Range" {
				t.Errorf("diagnostic = %s %q", d.Severity(), d.Summary())
			}
			withPath, ok := d.(diag.DiagnosticWithPath)
			if !ok || !withPath.Path().Equal(path.Root("config").AtName("secondary_time_range").AtName("custom_time_range")) {
				t.Errorf("diagnostic path is not secondary_time_range.custom_time_range")
			}
		})
	}
}

// reportCustomSecondaryHasNoCompleteInterval is the pure rule: from and to are cut to UTC
// days, and the range is rejected when it starts on or after the start of the interval its end
// is in (the day before for a month).
func TestReportCustomSecondaryHasNoCompleteInterval(t *testing.T) {
	at := func(v string) time.Time {
		parsed, err := time.Parse(time.RFC3339, v)
		if err != nil {
			t.Fatalf("parse %q: %v", v, err)
		}
		return parsed
	}
	tests := []struct {
		interval string
		from, to string
		want     bool
	}{
		{"day", "2026-03-10T00:00:00Z", "2026-03-10T23:59:59Z", true},
		{"day", "2026-03-09T23:59:59Z", "2026-03-10T00:00:00Z", false},
		{"week", "2026-03-09T00:00:00Z", "2026-03-15T00:00:00Z", true},  // Monday to Sunday
		{"week", "2026-03-08T00:00:00Z", "2026-03-15T00:00:00Z", false}, // Sunday to Sunday
		{"month", "2026-03-31T00:00:00Z", "2026-04-01T00:00:00Z", true}, // the day before crosses the month
		{"month", "2026-03-30T00:00:00Z", "2026-04-01T00:00:00Z", false},
		{"quarter", "2026-01-01T00:00:00Z", "2026-03-31T00:00:00Z", true},
		{"quarter", "2025-12-31T00:00:00Z", "2026-03-31T00:00:00Z", false},
		{"year", "2026-01-01T00:00:00Z", "2026-12-31T00:00:00Z", true},
		{"year", "2025-12-31T00:00:00Z", "2026-12-31T00:00:00Z", false},
		{"hour", "2026-03-10T05:00:00Z", "2026-03-10T06:00:00Z", true},
		{"dayCumSum", "2026-03-10T00:00:00Z", "2026-03-10T00:00:00Z", false},
		{"isoweek", "2026-03-10T00:00:00Z", "2026-03-10T00:00:00Z", false},
		{"", "2026-03-10T00:00:00Z", "2026-03-10T00:00:00Z", false},
		{"day", "2026-03-11T00:00:00Z", "2026-03-10T00:00:00Z", false},
	}
	for _, tt := range tests {
		if got := reportCustomSecondaryHasNoCompleteInterval(at(tt.from), at(tt.to), tt.interval); got != tt.want {
			t.Errorf("%s %s..%s: got %v, want %v", tt.interval, tt.from, tt.to, got, tt.want)
		}
	}
}

// With the option on the API checks the overlap of the primary and secondary ranges after it
// has clipped both, so the checks that compare the ranges as configured defer. With the option
// off, null or false they run as before. An amount that is not positive stays an error: it does
// not depend on the ranges.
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
		{name: "last 2 years with a year shift, option true", exclude: types.BoolValue(true), tr: last(2, "year"), ctr: nullCTR, sec: yearShift},
		{name: "last 2 years with a year shift, option unknown defers", exclude: types.BoolUnknown(), tr: last(2, "year"), ctr: nullCTR, sec: yearShift},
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
