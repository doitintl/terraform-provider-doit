package provider

import (
	"testing"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_report"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestReportDataSource_APIDefaults(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	api := &models.ExternalReport{
		Id: new("report-1"),
		Config: &models.ExternalConfig{
			DisplaySettings:  &models.ExternalDisplaySettings{},
			AdvancedAnalysis: &models.AdvancedAnalysis{Forecast: new(true)},
			Filters: &[]models.ExternalConfigFilter{
				{Id: "team", Type: "label"},
				{Id: "env", Type: "label", IncludeNull: new(false), CaseInsensitive: new(true)},
			},
		},
	}

	var data reportDataSourceModel
	readDataSourceFixture(t, NewReportDataSource(), "report-1", api, &data)
	if !data.FolderId.IsNull() || data.Config.DisplaySettings.IsNull() || !data.Config.DisplaySettings.ThemeId.IsNull() {
		t.Errorf("want null folder and theme, got %s and %s", data.FolderId, data.Config.DisplaySettings.ThemeId)
	}
	if !data.Config.AdvancedAnalysis.Forecast.Equal(types.BoolValue(true)) || !data.Config.ForecastSettings.IsNull() {
		t.Errorf("forecast enabled with no settings should keep forecast_settings null")
	}

	var filters []datasource_report.FiltersValue
	requireNoDiags(t, "filters", data.Config.Filters.ElementsAs(ctx, &filters, false))
	if len(filters) != 2 || !filters[0].IncludeNull.IsNull() || !filters[0].CaseInsensitive.IsNull() ||
		!filters[1].IncludeNull.Equal(types.BoolValue(false)) || !filters[1].CaseInsensitive.Equal(types.BoolValue(true)) {
		t.Errorf("omitted and explicit flags were not preserved: %s", data.Config.Filters)
	}

	var resource reportResourceModel
	requireNoDiags(t, "resource", mapReportToModel(ctx, api, &resource))
	if resource.FolderId.ValueString() != "root" || resource.Config.DisplaySettings.ThemeId.ValueString() != "default" ||
		resource.Config.ForecastSettings.Mode.ValueString() != "totals" {
		t.Error("resource import should still apply folder, theme and forecast defaults")
	}
}

// A fresh data source read must keep the API metrics even though resource
// refresh can suppress them when the prior configuration had an empty list.
func TestReportDataSource_MetricsAndLimits(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	cost := models.ExternalMetric{Type: "basic", Value: "cost"}
	custom := models.ExternalMetric{Type: "custom", Value: "metric-1"}
	api := &models.ExternalReport{
		Id: new("report-1"),
		Config: &models.ExternalConfig{
			Metrics: &[]models.ExternalMetric{cost, custom},
			MetricFilter: valueToNullable(models.ExternalConfigMetricFilter{
				Metric: cost, Operator: "gt", Values: []float64{1.25},
			}),
			LimitByChange: valueToNullable(models.ExternalLimitByChange{
				Metric: custom, ChangeType: "percentage", Operator: "lt", Values: []float64{5},
			}),
			Group: &[]models.Group{{
				Id: new("team"), Type: new(models.DimensionsTypes("label")),
				Limit: &models.Limit{Metric: cost, Value: new(int64(3)), Sort: new(models.LimitSortDesc)},
			}},
			Count:              valueToNullable(models.ExternalConfigCount{Id: "env", Type: "label"}),
			SecondaryTimeRange: &models.TimeSettingsSecondary{Amount: new(int64(2)), Unit: new(models.TimeSettingsSecondaryUnitMonth)},
		},
	}
	var data reportDataSourceModel
	readDataSourceFixture(t, NewReportDataSource(), "report-1", api, &data)
	cfg := data.Config
	var metrics []datasource_report.MetricsValue
	requireNoDiags(t, "metrics", cfg.Metrics.ElementsAs(ctx, &metrics, false))
	if len(metrics) != 2 || metrics[0].Value.ValueString() != "cost" || metrics[1].MetricsType.ValueString() != "custom" || metrics[1].Value.ValueString() != "metric-1" {
		t.Errorf("metrics = %s", cfg.Metrics)
	}
	if f := cfg.MetricFilter; f.Metric.Value.ValueString() != "cost" || f.Operand.ValueString() != "single_value" ||
		len(f.Values.Elements()) != 1 || !f.Values.Elements()[0].Equal(types.Float64Value(1.25)) {
		t.Errorf("metric_filter = %s", f)
	}
	if l := cfg.LimitByChange; l.Metric.Value.ValueString() != "metric-1" || l.ChangeType.ValueString() != "percentage" ||
		len(l.Values.Elements()) != 1 || !l.Values.Elements()[0].Equal(types.Float64Value(5)) {
		t.Errorf("limit_by_change = %s", l)
	}
	var groups []datasource_report.GroupValue
	requireNoDiags(t, "group", cfg.Group.ElementsAs(ctx, &groups, false))
	if len(groups) != 1 || groups[0].Limit.Metric.Value.ValueString() != "cost" || groups[0].Limit.Value.ValueInt64() != 3 || groups[0].Limit.Sort.ValueString() != "desc" {
		t.Errorf("group = %s", cfg.Group)
	}
	if cfg.Count.Id.ValueString() != "env" || cfg.Count.CountType.ValueString() != "label" {
		t.Errorf("count = %s", cfg.Count)
	}
	if cfg.SecondaryTimeRange.Amount.ValueInt64() != 2 || cfg.SecondaryTimeRange.Unit.ValueString() != "month" {
		t.Errorf("secondary_time_range = %s", cfg.SecondaryTimeRange)
	}
}

func TestReportDataSource_ForecastSettings(t *testing.T) {
	t.Parallel()
	api := &models.ExternalReport{
		Id:       new("report-1"),
		FolderId: new("folder-1"),
		Config: &models.ExternalConfig{
			DisplaySettings:  &models.ExternalDisplaySettings{ThemeId: new("theme-1")},
			ForecastSettings: valueToNullable(models.ExternalForecastSettings{}),
		},
	}
	var data reportDataSourceModel
	readDataSourceFixture(t, NewReportDataSource(), "report-1", api, &data)
	if data.Config.ForecastSettings.Mode.ValueString() != "totals" || data.FolderId.ValueString() != "folder-1" || data.Config.DisplaySettings.ThemeId.ValueString() != "theme-1" {
		t.Error("expected an empty forecast_settings object to supply totals and the API folder and theme to be preserved")
	}

	from := time.Date(2026, 1, 2, 3, 4, 5, 123000000, time.FixedZone("offset", 3600))
	api.Config.CustomTimeRange.Set(models.ExternalConfigCustomTimeRange{From: &from})
	api.Config.ForecastSettings.Set(models.ExternalForecastSettings{FutureCustomDateRange: &models.ExternalForecastDateRange{From: &from}})
	readDataSourceFixture(t, NewReportDataSource(), "report-1", api, &data)
	if got := data.Config.CustomTimeRange.From.ValueString(); got != "2026-01-02T03:04:05.123+01:00" {
		t.Errorf("custom range start = %q, want API offset", got)
	}
	if got := data.Config.ForecastSettings.FutureCustomDateRange.From.ValueString(); got != "2026-01-02T02:04:05.123Z" {
		t.Errorf("forecast range start = %q, want UTC", got)
	}
}
