package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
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
	nullTR := resource_report.NewTimeRangeValueNull()

	nullSec := resource_report.NewSecondaryTimeRangeValueNull()
	yearShift := resource_report.NewSecondaryTimeRangeValueMust(resource_report.SecondaryTimeRangeValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"amount":            i(1),
		"custom_time_range": resource_report.NewCustomTimeRangeValueNull(),
		"include_current":   no,
		"unit":              s("year"),
	})

	type prior struct {
		interval  types.String
		tr        resource_report.TimeRangeValue
		secondary *resource_report.SecondaryTimeRangeValue
	}

	tests := []struct {
		name      string
		exclude   types.Bool
		interval  types.String
		tr        resource_report.TimeRangeValue
		secondary *resource_report.SecondaryTimeRangeValue
		prior     *prior
		// stateless is the resource's ConfigValidator: an omitted secondary range may be stored.
		stateless bool
		wantError bool
		wantIn    []string
	}{
		// The option is off, omitted or unknown: nothing to check.
		{name: "option false", exclude: no, interval: s("day"), tr: current("day")},
		{name: "option null (schema default false)", exclude: types.BoolNull(), interval: s("day"), tr: current("day")},
		{name: "option unknown", exclude: types.BoolUnknown(), interval: s("day"), tr: current("day")},

		// Rejected on every day.
		{name: "current day, day interval", exclude: yes, interval: s("day"), tr: current("day"), wantError: true, wantIn: []string{`"day"`, "current day", "404", "400"}},
		{name: "current day, hour interval", exclude: yes, interval: s("hour"), tr: current("day"), wantError: true},
		{name: "current day, year interval", exclude: yes, interval: s("year"), tr: current("day"), wantError: true},
		{name: "current week, week interval", exclude: yes, interval: s("week"), tr: current("week"), wantError: true},
		{name: "current month, month interval", exclude: yes, interval: s("month"), tr: current("month"), wantError: true, wantIn: []string{"current month", "inside the current month"}},
		{name: "current month, quarter interval", exclude: yes, interval: s("quarter"), tr: current("month"), wantError: true},
		{name: "current month, year interval", exclude: yes, interval: s("year"), tr: current("month"), wantError: true},
		{name: "current quarter, year interval", exclude: yes, interval: s("year"), tr: current("quarter"), wantError: true},
		{name: "current year, year interval", exclude: yes, interval: s("year"), tr: current("year"), wantError: true},
		{name: "last 1 day including current is the current day", exclude: yes, interval: s("day"), tr: last(1, "day", true), wantError: true},
		{name: "last 1 month including current is the current month", exclude: yes, interval: s("month"), tr: last(1, "month", true), wantError: true},

		// Valid, or depends on today's date and is left to the API.
		{name: "current month, day interval", exclude: yes, interval: s("day"), tr: current("month")},
		{name: "current month, week interval (calendar dependent)", exclude: yes, interval: s("week"), tr: current("month")},
		{name: "current week, month interval (calendar dependent)", exclude: yes, interval: s("month"), tr: current("week")},
		{name: "current year, quarter interval", exclude: yes, interval: s("quarter"), tr: current("year")},
		{name: "last 1 month excluding current", exclude: yes, interval: s("month"), tr: last(1, "month", false)},
		{name: "last 2 months including current", exclude: yes, interval: s("month"), tr: last(2, "month", true)},
		{name: "last 3 months including current", exclude: yes, interval: s("month"), tr: last(3, "month", true)},
		{name: "last 0 months including current", exclude: yes, interval: s("month"), tr: last(0, "month", true)},
		{name: "custom mode", exclude: yes, interval: s("month"), tr: excludePartialTimeRange(ctx, s("custom"), types.StringNull(), types.Int64Null(), types.BoolNull())},
		{name: "legacy dayCumSum ignores the option", exclude: yes, interval: s("dayCumSum"), tr: current("day")},
		{name: "legacy isoweek ignores the option", exclude: yes, interval: s("isoweek"), tr: current("week")},
		{name: "legacy week_day ignores the option", exclude: yes, interval: s("week_day"), tr: current("day")},

		// Null, unknown and partial inputs defer.
		{name: "time_interval null on create (API default)", exclude: yes, interval: types.StringNull(), tr: current("day")},
		{name: "time_interval unknown", exclude: yes, interval: types.StringUnknown(), tr: current("day")},
		{name: "time_range null", exclude: yes, interval: s("day"), tr: nullTR},
		{name: "time_range unknown", exclude: yes, interval: s("day"), tr: resource_report.NewTimeRangeValueUnknown()},
		{name: "mode null", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, types.StringNull(), s("day"), types.Int64Null(), types.BoolNull())},
		{name: "mode unknown", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, types.StringUnknown(), s("day"), types.Int64Null(), types.BoolNull())},
		{name: "unit null", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("current"), types.StringNull(), types.Int64Null(), types.BoolNull())},
		{name: "unit unknown", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("current"), types.StringUnknown(), types.Int64Null(), types.BoolNull())},
		{name: "last with amount null", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("last"), s("day"), types.Int64Null(), yes)},
		{name: "last with amount unknown", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("last"), s("day"), types.Int64Unknown(), yes)},
		{name: "last with include_current null", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("last"), s("day"), i(1), types.BoolNull())},
		{name: "last with include_current unknown", exclude: yes, interval: s("day"), tr: excludePartialTimeRange(ctx, s("last"), s("day"), i(1), types.BoolUnknown())},

		// With a secondary range, a month interval ends at the last complete day, so
		// the current month has a complete interval after its first day.
		{name: "current month, month interval, secondary range set", exclude: yes, interval: s("month"), tr: current("month"), secondary: &yearShift},
		{name: "current month, month interval, secondary range unknown", exclude: yes, interval: s("month"), tr: current("month"), secondary: new(resource_report.NewSecondaryTimeRangeValueUnknown())},
		{name: "current month, month interval, secondary range null", exclude: yes, interval: s("month"), tr: current("month"), secondary: &nullSec, wantError: true},
		{name: "current day, month interval, secondary range set (still always empty)", exclude: yes, interval: s("month"), tr: current("day"), secondary: &yearShift, wantError: true},
		{name: "current month, quarter interval, secondary range set (quarter rule)", exclude: yes, interval: s("quarter"), tr: current("month"), secondary: &yearShift, wantError: true},
		{name: "current year, year interval, secondary range set", exclude: yes, interval: s("year"), tr: current("year"), secondary: &yearShift, wantError: true},
		{
			name: "omitted secondary range inherited from state: current month, month interval", exclude: yes, interval: s("month"), tr: current("month"),
			prior: &prior{interval: s("month"), tr: current("month"), secondary: &yearShift},
		},
		{
			name: "omitted secondary range, none stored: current month, month interval", exclude: yes, interval: s("month"), tr: current("month"),
			prior: &prior{interval: s("month"), tr: current("month"), secondary: &nullSec}, wantError: true,
		},
		// Without state, an omitted secondary range may be a stored one: defer to ModifyPlan.
		{name: "stateless: current month, month interval, secondary omitted defers", exclude: yes, interval: s("month"), tr: current("month"), stateless: true},
		{name: "stateless: current month, month interval, secondary unknown defers", exclude: yes, interval: s("month"), tr: current("month"), secondary: new(resource_report.NewSecondaryTimeRangeValueUnknown()), stateless: true},
		{name: "stateless: other combinations do not depend on the secondary range", exclude: yes, interval: s("year"), tr: current("year"), stateless: true, wantError: true},
		{name: "stateless: current day, month interval", exclude: yes, interval: s("month"), tr: current("day"), stateless: true, wantError: true},

		// The message gives the reason and a range that has a complete interval.
		{name: "message: current day, hour interval", exclude: yes, interval: s("hour"), tr: current("day"), wantError: true, wantIn: []string{"the current day is never complete", `unit = "day", amount = 2`}},
		{name: "message: current month, year interval", exclude: yes, interval: s("year"), tr: current("month"), wantError: true, wantIn: []string{"the current month starts inside the current year", `unit = "year", amount = 2`}},

		// Prior state supplies the omitted Category B attributes on update.
		{
			name: "omitted time_range inherited from state: current month, month interval", exclude: yes, interval: s("month"), tr: nullTR,
			prior: &prior{interval: s("month"), tr: current("month")}, wantError: true,
		},
		{
			name: "omitted time_interval inherited from state: current month, quarter", exclude: yes, interval: types.StringNull(), tr: current("month"),
			prior: &prior{interval: s("quarter"), tr: current("year")}, wantError: true,
		},
		{
			name: "both omitted and inherited", exclude: yes, interval: types.StringNull(), tr: nullTR,
			prior: &prior{interval: s("year"), tr: current("year")}, wantError: true,
		},
		{
			name: "both omitted, stored values are valid", exclude: yes, interval: types.StringNull(), tr: nullTR,
			prior: &prior{interval: s("day"), tr: last(3, "month", true)},
		},
		{
			name: "configured values replace the failing stored ones", exclude: yes, interval: s("day"), tr: last(3, "month", true),
			prior: &prior{interval: s("year"), tr: current("year")},
		},
		{
			name: "option turned off while the stored range would fail", exclude: no, interval: types.StringNull(), tr: nullTR,
			prior: &prior{interval: s("year"), tr: current("year")},
		},
		{
			name: "nothing configured or stored", exclude: yes, interval: types.StringNull(), tr: nullTR,
			prior: &prior{interval: types.StringNull(), tr: nullTR},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			secondary := nullSec
			if tt.secondary != nil {
				secondary = *tt.secondary
			}
			config := excludePartialConfigWithSecondary(ctx, t, tt.interval, tt.exclude, tt.tr, secondary)
			var priorState attributeGetter
			if tt.prior != nil {
				priorSecondary := nullSec
				if tt.prior.secondary != nil {
					priorSecondary = *tt.prior.secondary
				}
				priorState = tfsdk.State(excludePartialConfigWithSecondary(ctx, t, tt.prior.interval, no, tt.prior.tr, priorSecondary))
			}

			var diagnostics diag.Diagnostics
			validateReportExcludePartialIntervalsRange(ctx, config, priorState, tt.stateless, &diagnostics)

			if !tt.wantError {
				if len(diagnostics) != 0 {
					t.Fatalf("diagnostics = %v, want none", diagnostics)
				}
				return
			}
			if len(diagnostics) != 1 {
				t.Fatalf("diagnostic count = %d, want 1: %v", len(diagnostics), diagnostics)
			}
			d := diagnostics[0]
			if d.Severity() != diag.SeverityError {
				t.Errorf("severity = %s, want error", d.Severity())
			}
			if d.Summary() != "No Complete Interval In Time Range" {
				t.Errorf("summary = %q", d.Summary())
			}
			withPath, ok := d.(diag.DiagnosticWithPath)
			if !ok {
				t.Fatalf("diagnostic %T has no path", d)
			}
			if got := withPath.Path(); !got.Equal(reportExcludePartialIntervalsPath()) {
				t.Errorf("path = %s, want %s", got, reportExcludePartialIntervalsPath())
			}
			for _, want := range tt.wantIn {
				if !strings.Contains(d.Detail(), want) {
					t.Errorf("detail %q does not contain %q", d.Detail(), want)
				}
			}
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
		// prior, when set, is the stored interval: the ModifyPlan call on update.
		prior *types.String
		want  bool
	}{
		{name: "dayCumSum", exclude: yes, interval: s("dayCumSum"), want: true},
		{name: "isoweek", exclude: yes, interval: s("isoweek"), want: true},
		{name: "week_day", exclude: yes, interval: s("week_day"), want: true},
		{name: "month", exclude: yes, interval: s("month")},
		{name: "day", exclude: yes, interval: s("day")},
		{name: "option false", exclude: no, interval: s("isoweek")},
		{name: "option null", exclude: types.BoolNull(), interval: s("isoweek")},
		{name: "option unknown", exclude: types.BoolUnknown(), interval: s("isoweek")},
		{name: "interval null", exclude: yes, interval: types.StringNull()},
		{name: "interval unknown", exclude: yes, interval: types.StringUnknown()},

		// On update the API keeps an omitted interval, so the stored one decides.
		{name: "update: omitted interval, stored isoweek", exclude: yes, interval: types.StringNull(), prior: new(s("isoweek")), want: true},
		{name: "update: omitted interval, stored month", exclude: yes, interval: types.StringNull(), prior: new(s("month"))},
		{name: "update: omitted interval, nothing stored", exclude: yes, interval: types.StringNull(), prior: new(types.StringNull())},
		{name: "update: configured legacy interval is left to ValidateConfig (no double warning)", exclude: yes, interval: s("isoweek"), prior: new(s("isoweek"))},
		{name: "update: option off, stored isoweek", exclude: no, interval: types.StringNull(), prior: new(s("isoweek"))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := excludePartialConfig(ctx, t, tt.interval, tt.exclude, tr)
			var priorState attributeGetter
			wantInterval := tt.interval
			if tt.prior != nil {
				priorState = tfsdk.State(excludePartialConfig(ctx, t, *tt.prior, yes, tr))
				wantInterval = *tt.prior
			}
			var diagnostics diag.Diagnostics
			validateReportExcludePartialIntervalsLegacyInterval(ctx, config, priorState, &diagnostics)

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
			if d.Severity() != diag.SeverityWarning {
				t.Errorf("severity = %s, want warning", d.Severity())
			}
			if d.Summary() != "Exclude Partial Intervals Has No Effect" {
				t.Errorf("summary = %q", d.Summary())
			}
			if !strings.Contains(d.Detail(), wantInterval.ValueString()) {
				t.Errorf("detail %q does not name the interval", d.Detail())
			}
			withPath, ok := d.(diag.DiagnosticWithPath)
			if !ok || !withPath.Path().Equal(reportExcludePartialIntervalsPath()) {
				t.Errorf("diagnostic path is not %s", reportExcludePartialIntervalsPath())
			}
		})
	}
}

// TestValidateReportExcludePartialIntervals_UnknownConfig verifies that an unknown
// or null config wrapper defers validation in both helpers.
func TestValidateReportExcludePartialIntervals_UnknownConfig(t *testing.T) {
	ctx := t.Context()
	var diagnostics diag.Diagnostics
	config := buildUnknownReportConfig(ctx, t)
	validateReportExcludePartialIntervalsRange(ctx, config, nil, false, &diagnostics)
	validateReportExcludePartialIntervalsLegacyInterval(ctx, config, nil, &diagnostics)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %v, want none", diagnostics)
	}
}

// TestReportExcludePartialIntervalsValidators verifies the resource and data source
// ConfigValidators report the error and the warning from the configuration alone.
func TestReportExcludePartialIntervalsValidators(t *testing.T) {
	ctx := t.Context()
	s := types.StringValue
	yes := types.BoolValue(true)

	failing := excludePartialConfig(ctx, t, s("year"), yes,
		excludePartialTimeRange(ctx, s("current"), s("year"), types.Int64Null(), types.BoolNull()))
	// month/month fails only without a secondary range, which the resource validator
	// cannot see in state: it defers, the query validator (no state) rejects it.
	monthly := excludePartialConfig(ctx, t, s("month"), yes,
		excludePartialTimeRange(ctx, s("current"), s("month"), types.Int64Null(), types.BoolNull()))
	legacy := excludePartialConfig(ctx, t, s("isoweek"), yes,
		excludePartialTimeRange(ctx, s("last"), s("month"), types.Int64Value(3), yes))

	check := func(t *testing.T, name string, diagnostics diag.Diagnostics, wantSummary string, wantSeverity diag.Severity) {
		t.Helper()
		if len(diagnostics) != 1 || diagnostics[0].Summary() != wantSummary || diagnostics[0].Severity() != wantSeverity {
			t.Fatalf("%s diagnostics = %v, want one %s with summary %q", name, diagnostics, wantSeverity, wantSummary)
		}
	}

	resp := &resource.ValidateConfigResponse{}
	reportExcludePartialIntervalsValidator{}.ValidateResource(ctx, resource.ValidateConfigRequest{Config: failing}, resp)
	check(t, "resource error", resp.Diagnostics, "No Complete Interval In Time Range", diag.SeverityError)

	resp = &resource.ValidateConfigResponse{}
	reportExcludePartialIntervalsValidator{}.ValidateResource(ctx, resource.ValidateConfigRequest{Config: legacy}, resp)
	check(t, "resource warning", resp.Diagnostics, "Exclude Partial Intervals Has No Effect", diag.SeverityWarning)

	resp = &resource.ValidateConfigResponse{}
	reportExcludePartialIntervalsValidator{}.ValidateResource(ctx, resource.ValidateConfigRequest{Config: monthly}, resp)
	if len(resp.Diagnostics) != 0 {
		t.Fatalf("resource month/month diagnostics = %v, want none (deferred to ModifyPlan)", resp.Diagnostics)
	}

	dsResp := &datasource.ValidateConfigResponse{}
	reportExcludePartialIntervalsDataSourceValidator{}.ValidateDataSource(ctx, datasource.ValidateConfigRequest{Config: monthly}, dsResp)
	check(t, "data source month/month error", dsResp.Diagnostics, "No Complete Interval In Time Range", diag.SeverityError)

	dsResp = &datasource.ValidateConfigResponse{}
	reportExcludePartialIntervalsDataSourceValidator{}.ValidateDataSource(ctx, datasource.ValidateConfigRequest{Config: failing}, dsResp)
	check(t, "data source error", dsResp.Diagnostics, "No Complete Interval In Time Range", diag.SeverityError)

	dsResp = &datasource.ValidateConfigResponse{}
	reportExcludePartialIntervalsDataSourceValidator{}.ValidateDataSource(ctx, datasource.ValidateConfigRequest{Config: legacy}, dsResp)
	check(t, "data source warning", dsResp.Diagnostics, "Exclude Partial Intervals Has No Effect", diag.SeverityWarning)

	resourceValidator := reportExcludePartialIntervalsValidator{}
	dataSourceValidator := reportExcludePartialIntervalsDataSourceValidator{}
	if resourceValidator.Description(ctx) == "" || dataSourceValidator.MarkdownDescription(ctx) == "" {
		t.Error("validators must describe themselves")
	}
}
