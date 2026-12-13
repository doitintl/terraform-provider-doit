package provider_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccReportResultDataSource verifies that a report's results can be
// fetched as a JSON string. It creates a report resource, then reads
// its results via the data source.
func TestAccReportResultDataSource(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-ds")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportResultDataSourceConfig(rName),
				ConfigStateChecks: []statecheck.StateCheck{
					// Verify result_json is populated (non-empty)
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
					// Verify report_name matches
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("report_name"),
						knownvalue.StringExact(rName)),
					// Verify cache_hit is known (either true or false)
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("cache_hit"),
						knownvalue.NotNull()),
					// Verify row_count is a real count, not the zero fallback
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("row_count"),
						positiveInt64()),
				},
			},
		},
	})
}

func TestAccReportResultDataSource_FileOutput(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-file")
	config := strings.Replace(testAccReportResultDataSourceConfig(rName),
		"id = doit_report.test.id", "id = doit_report.test.id\n    file_output = \"pdf\"", 1)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("file_output_url"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("result_json"), knownvalue.NotNull()),
				// The rows are in the file, so the inline row count is unknown.
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("row_count"), knownvalue.Null()),
			},
			Check: func(s *terraform.State) error {
				content, err := testAccDownloadFileOutput(s, "data.doit_report_result.test")
				if err != nil {
					return err
				}
				if !bytes.HasPrefix(content, []byte("%PDF-")) {
					return fmt.Errorf("downloaded file does not have a PDF header")
				}
				return nil
			},
		}},
	})
}

func TestAccReportResultDataSource_FileOutputCSV(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-csv")
	config := strings.Replace(testAccReportResultDataSourceConfig(rName),
		"id = doit_report.test.id", "id = doit_report.test.id\n    file_output = \"csv\"", 1)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("file_output_url"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("result_json"), knownvalue.NotNull()),
				// The rows are in the file, so the inline row count is unknown.
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("row_count"), knownvalue.Null()),
			},
			Check: func(s *terraform.State) error {
				content, err := testAccDownloadFileOutput(s, "data.doit_report_result.test")
				if err != nil {
					return err
				}
				records, err := parseDownloadedCSV(content)
				if err != nil {
					return err
				}
				if len(records) < 1 {
					return fmt.Errorf("downloaded CSV has no rows")
				}
				if !slices.Contains(records[0], "Cost") {
					return fmt.Errorf("downloaded CSV header %v does not contain \"Cost\"", records[0])
				}
				return nil
			},
		}},
	})
}

func TestAccReportResultDataSource_FileOutputJSON(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-json")
	config := strings.Replace(testAccReportResultDataSourceConfig(rName),
		"id = doit_report.test.id", "id = doit_report.test.id\n    file_output = \"json\"", 1)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("file_output_url"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("result_json"), knownvalue.NotNull()),
				// The full result is in the file, so the inline row count is unknown.
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("row_count"), knownvalue.Null()),
			},
			Check: func(s *terraform.State) error {
				content, err := testAccDownloadFileOutput(s, "data.doit_report_result.test")
				if err != nil {
					return err
				}
				var result struct {
					Schema []json.RawMessage   `json:"schema"`
					Rows   [][]json.RawMessage `json:"rows"`
				}
				if err := json.Unmarshal(content, &result); err != nil {
					return fmt.Errorf("downloaded file is not valid JSON: %w", err)
				}
				if len(result.Schema) == 0 {
					return fmt.Errorf("downloaded JSON has no schema")
				}
				if len(result.Rows) == 0 {
					return fmt.Errorf("downloaded JSON has no rows")
				}
				return nil
			},
		}},
	})
}

func TestAccReportResultDataSource_InvalidFileOutput(t *testing.T) {
	config := strings.Replace(testAccReportResultDataSourceNotFoundConfig(),
		"id = \"non-existent-report-id\"", "id = \"non-existent-report-id\"\n    file_output = \"xlsx\"", 1)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config:      config,
			ExpectError: regexp.MustCompile(`(?i)file_output|one of`),
		}},
	})
}

// TestAccReportResultDataSource_WithDateRange verifies the start_date/end_date
// time range override parameters.
func TestAccReportResultDataSource_WithDateRange(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-ds-dr")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportResultDataSourceWithDateRangeConfig(rName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("report_name"),
						knownvalue.StringExact(rName)),
				},
			},
		},
	})
}

// TestAccReportResultDataSource_ReApply verifies that re-applying the same
// config does not produce unexpected errors. Report results may or may not
// change between runs depending on caching and data ingestion timing.
func TestAccReportResultDataSource_ReApply(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-ds-ra")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportResultDataSourceConfig(rName),
			},
			// Re-apply the same config — should succeed regardless of
			// whether data has changed (empty or non-empty plan is fine).
			{
				Config: testAccReportResultDataSourceConfig(rName),
			},
		},
	})
}

// TestAccReportResultDataSource_NotFound verifies proper error handling
// when fetching results for a non-existent report.
func TestAccReportResultDataSource_NotFound(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportResultDataSourceNotFoundConfig(),
				ExpectError: regexp.MustCompile(`(not found|404|Not Found)`),
			},
		},
	})
}

// --- Test config helpers ---

// TestAccReportResultDataSource_WithTimeout verifies the timeouts block is
// wired up and a generous read timeout is honored. Reports run asynchronously,
// so this timeout is what bounds the whole poll loop — exceeding it cancels the
// operation. The expiry path itself is covered deterministically by the unit
// tests in report_async_internal_test.go; a real report can finish faster than any
// deadline worth setting here.
func TestAccReportResultDataSource_WithTimeout(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-ds-to")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportResultDataSourceConfigWithTimeout(rName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_result.with_timeout",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_result.with_timeout",
						tfjsonpath.New("report_name"),
						knownvalue.StringExact(rName)),
				},
			},
		},
	})
}

func testAccReportResultDataSourceConfigWithTimeout(name string) string {
	return testAccReportResultDataSourceConfig(name) + `

data "doit_report_result" "with_timeout" {
    id = doit_report.test.id

    timeouts = {
      read = "10m"
    }
}
`
}

func testAccReportResultDataSourceConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_report" "test" {
    name        = %q
    description = "test report for result data source"
    config = {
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
        time_range = {
          mode           = "last"
          amount         = 3
          unit           = "month"
          include_current = false
        }
    }
}

data "doit_report_result" "test" {
    id = doit_report.test.id
}
`, name)
}

func testAccReportResultDataSourceWithDateRangeConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_report" "test" {
    name        = %q
    description = "test report for result data source with date range"
    config = {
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
        time_range = {
          mode           = "last"
          amount         = 3
          unit           = "month"
          include_current = false
        }
    }
}

data "doit_report_result" "test" {
    id         = doit_report.test.id
    start_date = "2026-01-01"
    end_date   = "2026-01-31"
}
`, name)
}

// TestAccReportResultDataSource_WithTimeRange verifies the time_range
// ISO 8601 duration override parameter.
func TestAccReportResultDataSource_WithTimeRange(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-ds-tr")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportResultDataSourceWithTimeRangeConfig(rName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("report_name"),
						knownvalue.StringExact(rName)),
				},
			},
		},
	})
}

func testAccReportResultDataSourceWithTimeRangeConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_report" "test" {
    name        = %q
    description = "test report for result data source with time range"
    config = {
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
        time_range = {
          mode           = "last"
          amount         = 3
          unit           = "month"
          include_current = false
        }
    }
}

data "doit_report_result" "test" {
    id         = doit_report.test.id
    time_range = "P1M"
}
`, name)
}

func testAccReportResultDataSourceNotFoundConfig() string {
	return `
data "doit_report_result" "test" {
    id = "non-existent-report-id"
}
`
}

// TestAccReportResultDataSource_AllocationSchemaFieldID verifies that when a saved
// report is configured with an allocation dimension, reading its results via the
// data source returns the allocation's id in the schema metadata.
func TestAccReportResultDataSource_AllocationSchemaFieldID(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-rr-alloc")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportResultDataSourceAllocationConfig(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("doit_allocation.group", "id"),
					resource.TestCheckOutput("schema_id_matches_allocation", "true"),
					func(s *terraform.State) error {
						allocRes, ok := s.RootModule().Resources["doit_allocation.group"]
						if !ok {
							return fmt.Errorf("resource doit_allocation.group not found")
						}
						schemaID := s.RootModule().Outputs["allocation_schema_id"].Value.(string)
						if schemaID != allocRes.Primary.ID {
							return fmt.Errorf("expected schema id %q, got %q", allocRes.Primary.ID, schemaID)
						}
						return nil
					},
				),
			},
		},
	})
}

func testAccReportResultDataSourceAllocationConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "group" {
    name              = "%[1]s-group"
    description       = "test allocation group"
    unallocated_costs = "%[1]s-other"
    rules = [
        {
            action  = "create"
            name    = "%[1]s-rule"
            formula = "A"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["US"]
                }
            ]
        }
    ]
}

resource "doit_report" "test" {
    name        = "%[1]s-report"
    description = "test report with allocation dimension read through report_result"
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        time_range = {
          mode            = "last"
          amount          = 3
          unit            = "month"
          include_current = false
        }
        group = [
          {
            id   = doit_allocation.group.id
            type = "allocation"
          }
        ]
    }
}

data "doit_report_result" "test" {
    id = doit_report.test.id
}

locals {
  result_payload = jsondecode(data.doit_report_result.test.result_json)
  allocation_fields = [
    for field in local.result_payload.schema : field
    if lookup(field, "id", "") == doit_allocation.group.id
  ]
}

output "allocation_schema_id" {
  value = length(local.allocation_fields) > 0 ? lookup(local.allocation_fields[0], "id", "") : ""
}

output "schema_id_matches_allocation" {
  value = tostring(length(local.allocation_fields) > 0 && lookup(local.allocation_fields[0], "id", "") == doit_allocation.group.id)
}
`, name)
}

// TestAccReportResultDataSource_SchemaFieldMetadata verifies that reading a report's
// results returns column metadata (name, type, unit, currency, aggregation) in result_json.schema.
func TestAccReportResultDataSource_SchemaFieldMetadata(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-rr-meta")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportResultDataSourceSchemaFieldMetadataConfig(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckOutput("cost_field_name", "cost"),
					resource.TestCheckOutput("cost_field_type", "float"),
					resource.TestCheckOutput("cost_field_unit", "currency"),
					resource.TestCheckOutput("cost_field_currency", "USD"),
					resource.TestCheckOutput("cost_field_aggregation", "total"),
				),
			},
		},
	})
}

func testAccReportResultDataSourceSchemaFieldMetadataConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_report" "test" {
    name        = "%[1]s-report"
    description = "test report schema field metadata"
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        time_range = {
          mode            = "last"
          amount          = 1
          unit            = "month"
          include_current = false
        }
    }
}

data "doit_report_result" "test" {
    id = doit_report.test.id
}

locals {
  result_payload = jsondecode(data.doit_report_result.test.result_json)
  cost_fields = [
    for field in local.result_payload.schema : field
    if lookup(field, "name", "") == "cost"
  ]
  cost_field = length(local.cost_fields) > 0 ? local.cost_fields[0] : {}
}

output "cost_field_name" {
  value = lookup(local.cost_field, "name", "")
}

output "cost_field_type" {
  value = lookup(local.cost_field, "type", "")
}

output "cost_field_unit" {
  value = lookup(local.cost_field, "unit", "")
}

output "cost_field_currency" {
  value = lookup(local.cost_field, "currency", "")
}

output "cost_field_aggregation" {
  value = lookup(local.cost_field, "aggregation", "")
}
`, name)
}

// TestAccReportResultDataSource_ForecastSettings verifies that reading a report configured
// with forecast_settings returns forecastRows in result_json.
func TestAccReportResultDataSource_ForecastSettings(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-forecast")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportResultDataSourceForecastSettingsConfig(rName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("result_json"),
						knownvalue.StringRegexp(regexp.MustCompile(`"forecastRows"\s*:\s*\[\s*\[`))),
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("report_name"),
						knownvalue.StringExact(rName)),
					statecheck.ExpectKnownValue(
						"data.doit_report_result.test",
						tfjsonpath.New("row_count"),
						knownvalue.NotNull()),
				},
			},
		},
	})
}

// TestAccReportResultDataSource_ForecastFileOutput verifies that requesting a PDF export
// for a report configured with forecast_settings succeeds, returning both forecastRows
// in result_json and a downloadable PDF via file_output_url.
func TestAccReportResultDataSource_ForecastFileOutput(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-fc-file")
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: testAccReportResultDataSourceForecastFileOutputConfig(rName),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("file_output_url"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("result_json"), knownvalue.StringRegexp(regexp.MustCompile(`"forecastRows"\s*:\s*\[\s*\[`))),
				// The rows are in the file, so the inline row count is unknown.
				statecheck.ExpectKnownValue("data.doit_report_result.test", tfjsonpath.New("row_count"), knownvalue.Null()),
			},
			Check: func(s *terraform.State) error {
				content, err := testAccDownloadFileOutput(s, "data.doit_report_result.test")
				if err != nil {
					return err
				}
				if !bytes.HasPrefix(content, []byte("%PDF-")) {
					return fmt.Errorf("downloaded file does not have a PDF header")
				}
				return nil
			},
		}},
	})
}

func testAccReportResultDataSourceForecastSettingsConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_report" "test" {
    name        = %q
    description = "test report with forecast settings for result data source"
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "column_and_line_chart"
        time_range = {
          mode            = "last"
          amount          = 12
          unit            = "month"
          include_current = true
        }
        dimensions = [
          { id = "year", type = "datetime" },
          { id = "month", type = "datetime" }
        ]
        forecast_settings = {
            mode                      = "totals"
            historical_time_intervals = 12
            future_time_intervals     = 3
        }
    }
}

data "doit_report_result" "test" {
    id = doit_report.test.id
}
`, name)
}

func testAccReportResultDataSourceForecastFileOutputConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_report" "test" {
    name        = %[1]q
    description = "test report with forecast settings and file output for result data source"
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "column_and_line_chart"
        time_range = {
          mode            = "last"
          amount          = 12
          unit            = "month"
          include_current = true
        }
        dimensions = [
          { id = "year", type = "datetime" },
          { id = "month", type = "datetime" }
        ]
        forecast_settings = {
            mode                      = "totals"
            historical_time_intervals = 12
            future_time_intervals     = 3
        }
    }
}

data "doit_report_result" "test" {
    id          = doit_report.test.id
    file_output = "pdf"
}
`, name)
}

// TestAccReportResultDataSource_MultiMetricReturnsAllColumns asserts every
// requested metric reaches the result for a saved report read through
// doit_report_result. Only the metric column names are checked: the config pins
// no dimensions, so the API supplies its own and the total column count is not
// predictable.
func TestAccReportResultDataSource_MultiMetricReturnsAllColumns(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-rr-multimetric")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportResultMultiMetricConfig(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckOutput("result_metric_columns", "cost,usage"),
				),
			},
		},
	})
}

func testAccReportResultMultiMetricConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_report" "multi_metric" {
    name        = %q
    description = "two-metric report read back through report_result"
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          },
          {
            type  = "basic"
            value = "usage"
          }
        ]
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        time_range = {
          mode            = "last"
          amount          = 3
          unit            = "month"
          include_current = false
        }
    }
}

data "doit_report_result" "multi_metric" {
    id = doit_report.multi_metric.id
}

locals {
  result_payload = jsondecode(data.doit_report_result.multi_metric.result_json)
}

output "result_metric_columns" {
  value = join(",", [
    for field in local.result_payload.schema : field.name
    if contains(["cost", "usage"], field.name)
  ])
}
`, name)
}
