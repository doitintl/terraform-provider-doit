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
