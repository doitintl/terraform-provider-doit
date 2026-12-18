package provider_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccReport_ForecastSettings_Dynamic(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportDynamicForecast(n),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("doit_report.forecast_test", "config.advanced_analysis.forecast", "true"),
					resource.TestCheckResourceAttr("doit_report.forecast_test", "config.forecast_settings.mode", "totals"),
				),
			},
			// Drift check.
			{
				Config: testAccReportDynamicForecast(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccReport_ForecastSettings_Import(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithForecastEnabledButSettingsOmitted(n),
			},
			{
				ResourceName:      "doit_report.forecast_import_test",
				ImportState:       true,
				ImportStateVerify: true,
				// Import has no prior state, so it cannot know that metrics was
				// omitted from configuration; it stores what the API returns while
				// a configured resource holds an empty list. The trailing dot keeps
				// config.metric_filter.* out of the prefix match.
				ImportStateVerifyIgnore: []string{"config.metrics."},
			},
			importGeneratedConfigStep("doit_report.forecast_import_test"),
		},
	})
}

func TestAccReport_ForecastSettings_ImportWithIntervals(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithIntervals(n),
			},
			{
				ResourceName:      "doit_report.intervals_test",
				ImportState:       true,
				ImportStateVerify: true,
				// Import has no prior state, so it cannot know that metrics was
				// omitted from configuration; it stores what the API returns while
				// a configured resource holds an empty list. The trailing dot keeps
				// config.metric_filter.* out of the prefix match.
				ImportStateVerifyIgnore: []string{"config.metrics."},
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    "doit_report.intervals_test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

func TestAccReport_ForecastSettings_IntervalsToCustomTransition(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithIntervals(n),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("doit_report.intervals_test", "config.forecast_settings.future_time_intervals", "12"),
				),
			},
			// Drift check after Create.
			{
				Config: testAccReportWithIntervals(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Switch to custom dates.
			{
				Config: testAccReportWithCustomDates(n),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("doit_report.intervals_test", "config.forecast_settings.future_custom_date_range.from"),
					resource.TestCheckResourceAttrSet("doit_report.intervals_test", "config.forecast_settings.future_custom_date_range.to"),
				),
			},
			// Drift check after switching to custom.
			{
				Config: testAccReportWithCustomDates(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Switch back to intervals.
			{
				Config: testAccReportWithIntervals(n),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("doit_report.intervals_test", "config.forecast_settings.future_time_intervals", "12"),
				),
			},
			// Drift check after switching back.
			{
				Config: testAccReportWithIntervals(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportDynamicForecast(n int) string {
	return fmt.Sprintf(`
resource "doit_report" "dep" {
  name        = "dep-%d"
  description = "dependency report"
}

resource "doit_report" "forecast_test" {
  name        = "test-forecast-dynamic-%d"
  description = "report testing dynamic unknown forecast"
  config = {
    advanced_analysis = {
      forecast = doit_report.dep.id != ""
    }
  }
}
`, n, n)
}

func testAccReportWithForecastEnabledButSettingsOmitted(n int) string {
	return fmt.Sprintf(`
resource "doit_report" "forecast_import_test" {
  name        = "test-forecast-import-%d"
  description = "report testing import drift"
  config = {
    advanced_analysis = {
      forecast = true
    }
  }
}
`, n)
}

func testAccReportWithIntervals(n int) string {
	return fmt.Sprintf(`
resource "doit_report" "intervals_test" {
  name        = "test-intervals-transition-%d"
  description = "report testing intervals transition"
  config = {
    advanced_analysis = {
      forecast = true
    }
    forecast_settings = {
      future_time_intervals = 12
      mode                  = "totals"
    }
  }
}
`, n)
}

func testAccReportWithCustomDates(n int) string {
	return fmt.Sprintf(`
resource "doit_report" "intervals_test" {
  name        = "test-intervals-transition-%d"
  description = "report testing intervals transition"
  config = {
    advanced_analysis = {
      forecast = true
    }
    forecast_settings = {
      future_custom_date_range = {
        from = "2026-08-01T00:00:00Z"
        to   = "2026-09-01T00:00:00Z"
      }
      mode = "totals"
    }
  }
}
`, n)
}

func TestAccReport_ForecastSettings_MixedMode(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Future intervals + historical custom date range.
			{
				Config: testAccReportWithMixedForecastSettings(n),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("doit_report.mixed_forecast_test", "config.forecast_settings.future_time_intervals", "10"),
					resource.TestCheckResourceAttrSet("doit_report.mixed_forecast_test", "config.forecast_settings.historical_custom_date_range.from"),
					resource.TestCheckResourceAttrSet("doit_report.mixed_forecast_test", "config.forecast_settings.historical_custom_date_range.to"),
				),
			},
			// Drift check.
			{
				Config: testAccReportWithMixedForecastSettings(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithMixedForecastSettings(n int) string {
	return fmt.Sprintf(`
resource "doit_report" "mixed_forecast_test" {
  name        = "test-mixed-forecast-%d"
  description = "report testing mixed forecast mode"
  config = {
    advanced_analysis = {
      forecast = true
    }
    forecast_settings = {
      future_time_intervals = 10
      historical_custom_date_range = {
        from = "2025-01-01T00:00:00Z"
        to   = "2025-12-31T00:00:00Z"
      }
      mode = "totals"
    }
  }
}
`, n)
}

func TestAccReport_DataSourceDefault(t *testing.T) {
	n := acctest.RandInt()
	path := tfjsonpath.New("config").AtMapKey("data_source")
	const addr = "doit_report.this"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			dataSourceStep(testAccReportDefaultDataSource(n, ""), addr, path, billingDataSourceResolved),
			driftStep(testAccReportDefaultDataSource(n, "")),
			// Removing an explicit value keeps the saved one (PATCH omission preserves it).
			dataSourceStep(testAccReportDefaultDataSource(n, "billing"), addr, path, knownvalue.StringExact("billing")),
			driftStep(testAccReportDefaultDataSource(n, "billing")),
			dataSourceStep(testAccReportDefaultDataSource(n, ""), addr, path, knownvalue.StringExact("billing")),
			driftStep(testAccReportDefaultDataSource(n, "")),
		},
	})
}

func testAccReportDefaultDataSource(i int, dataSource string) string {
	line := ""
	if dataSource != "" {
		line = fmt.Sprintf("data_source    = %q", dataSource)
	}
	return fmt.Sprintf(`
resource "doit_report" "this" {
  name = "test-report-ds-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation    = "total"
    time_interval  = "month"
    display_values = "actuals_only"
    currency       = "USD"
    layout         = "table"
    %s
  }
}
`, i, line)
}

// TestAccReport_FractionalValues uses fractional values that have no exact
// binary form (0.1, 12.34) so Read must produce decimal values rather than float64.
func TestAccReport_FractionalValues(t *testing.T) {
	n := acctest.RandInt()
	config := fmt.Sprintf(`
locals {
  report_config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation    = "total"
    time_interval  = "month"
    data_source    = "billing"
    display_values = "actuals_only"
    currency       = "USD"
    layout         = "table"
  }
}

resource "doit_report" "metric_filter" {
  name = "test-fractional-mf-%[1]d"
  config = merge(local.report_config, {
    metric_filter = {
      metric = {
        type  = "basic"
        value = "cost"
      }
      operator = "b"
      values   = [0.1, 12.34]
    }
  })
}

resource "doit_report" "limit_by_change" {
  name = "test-fractional-lbc-%[1]d"
  config = merge(local.report_config, {
    limit_by_change = {
      metric = {
        type  = "basic"
        value = "cost"
      }
      change_type             = "absolute"
      operator                = "b"
      values                  = [0.1, 12.34]
      include_incomplete_data = false
    }
  })
}

resource "doit_report" "split_targets" {
  name = "test-fractional-split-%[1]d"
  config = merge(local.report_config, {
    group = [
      {
        id   = "cloud_provider"
        type = "fixed"
      }
    ]
    splits = [
      {
        id             = "cloud_provider"
        type           = "fixed"
        mode           = "custom"
        include_origin = true
        origin = {
          id   = "google-cloud"
          type = "fixed"
        }
        targets = [
          { id = "amazon-web-services", type = "fixed", value = 0.3 },
          { id = "azure", type = "fixed", value = 0.7 },
        ]
      }
    ]
  })
}

`, n)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			driftStep(config),
			importGeneratedConfigStep("doit_report.metric_filter"),
			importGeneratedConfigStep("doit_report.limit_by_change"),
			importGeneratedConfigStep("doit_report.split_targets"),
		},
	})
}

// TestAccReport_CustomTimeRangeUnitRejected asserts
// reportCustomTimeRangeUnitValidator refuses a unit alongside mode = "custom"
// at plan time, so no request is made.
func TestAccReport_CustomTimeRangeUnitRejected(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportCustomTimeRangeWithUnit(acctest.RandInt()),
				ExpectError: regexp.MustCompile(`unit.*must not be set when|Invalid Time Range Configuration`),
			},
		},
	})
}

// TestAccReport_CustomTimeRangeWithoutUnit asserts a report with a custom range
// and no unit is created, that the unit the API omits from its response reads
// back as null, and that the pair round-trips without drift.
func TestAccReport_CustomTimeRangeWithoutUnit(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportCustomTimeRangeWithoutUnit(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.custom_range",
						tfjsonpath.New("config").AtMapKey("time_range").AtMapKey("mode"),
						knownvalue.StringExact("custom")),
					// The API omits unit for a custom range; the mapper records
					// the absent field as null rather than dereferencing it.
					statecheck.ExpectKnownValue(
						"doit_report.custom_range",
						tfjsonpath.New("config").AtMapKey("time_range").AtMapKey("unit"),
						knownvalue.Null()),
					statecheck.ExpectKnownValue(
						"doit_report.custom_range",
						tfjsonpath.New("config").AtMapKey("custom_time_range").AtMapKey("from"),
						knownvalue.StringExact("2026-07-27T00:00:00Z")),
				},
			},
			// Drift check.
			{
				Config: testAccReportCustomTimeRangeWithoutUnit(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// testAccReportCustomTimeRangeWithUnit is the config the validator must refuse:
// a custom range with a unit set.
func testAccReportCustomTimeRangeWithUnit(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "custom_range_unit" {
    name        = "test-custom-range-with-unit-%d"
    description = "custom time range with a unit that must be rejected at plan time"
    config = {
        metrics = [{ type = "basic", value = "cost" }]
        aggregation    = "total"
        time_interval  = "day"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        custom_time_range = {
          from = "2026-07-27T00:00:00Z"
          to   = "2026-07-29T00:00:00Z"
        }
        time_range = {
          mode = "custom"
          unit = "day"
        }
    }
}
`, i)
}

func testAccReportCustomTimeRangeWithoutUnit(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "custom_range" {
    name        = "test-custom-range-no-unit-%d"
    description = "custom time range with no unit in time_range"
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation    = "total"
        time_interval  = "day"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        custom_time_range = {
          from = "2026-07-27T00:00:00Z"
          to   = "2026-07-29T00:00:00Z"
        }
        # unit deliberately omitted — it is meaningless for a custom range.
        time_range = {
          mode = "custom"
        }
    }
}
`, i)
}
