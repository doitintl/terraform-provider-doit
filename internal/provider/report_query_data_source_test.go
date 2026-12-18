package provider_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccReportQueryDataSource verifies that an ad-hoc query can be executed
// and results are returned as JSON.
func TestAccReportQueryDataSource(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceConfig(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("cache_hit"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("row_count"),
						positiveInt64()),
				},
			},
		},
	})
}

// manyReportsInOneConfigCount is how many distinct report queries one
// configuration reads at once: more than the API allows a user to run at a time.
const manyReportsInOneConfigCount = 8

// TestAccReportQueryDataSource_ManyReportsInOneConfig reads more distinct
// reports in one configuration than the API lets a user run at once, with the
// default read timeout and no help from other tests: it takes the whole report
// cap of its test binary (testAccExclusiveReportPreCheckFunc), so the provider's
// own queue is what keeps the reports within the cap. Report tests of another
// CI run's parallel job can still hold operations; the provider waits out the
// API's 429 for them.
//
// The acceptance suite cannot see a 429 the retry client absorbed, so this
// proves the configuration works end to end, and TestRunAsyncReport_OneClientNeverExceedsTheCap
// proves that the provider never made the API turn a run away.
func TestAccReportQueryDataSource_ManyReportsInOneConfig(t *testing.T) {
	checks := make([]statecheck.StateCheck, 0, 2*manyReportsInOneConfigCount)
	for i := range manyReportsInOneConfigCount {
		address := fmt.Sprintf("data.doit_report_query.q%d", i)
		checks = append(checks,
			statecheck.ExpectKnownValue(address, tfjsonpath.New("result_json"), knownvalue.NotNull()),
			statecheck.ExpectKnownValue(address, tfjsonpath.New("row_count"), positiveInt64()),
		)
	}

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: takes the whole report cap; in CI only report tests of other runs' parallel jobs can still delay it
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccExclusiveReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            testAccReportQueryDataSourceManyReportsConfig(manyReportsInOneConfigCount),
				ConfigStateChecks: checks,
			},
		},
	})
}

// testAccReportQueryDataSourceManyReportsConfig declares n report queries that
// differ in their time range, so none of them is the same run as another and
// the API starts a separate operation for each.
func testAccReportQueryDataSourceManyReportsConfig(n int) string {
	var config strings.Builder
	for i := range n {
		fmt.Fprintf(&config, `
data "doit_report_query" "q%d" {
  config = {
    metrics = [
      {
        type  = "basic"
        value = "cost"
      }
    ]
    aggregation   = "total"
    time_interval = "day"
    time_range = {
      mode            = "last"
      amount          = %d
      unit            = "day"
      include_current = true
    }
    dimensions = [
      {
        id   = "year"
        type = "datetime"
      }
    ]
  }
}
`, i, 10+i)
	}
	return config.String()
}

func TestAccReportQueryDataSource_FileOutput(t *testing.T) {
	config := strings.Replace(testAccReportQueryDataSourceConfig(),
		"data \"doit_report_query\" \"test\" {", "data \"doit_report_query\" \"test\" {\n    file_output = \"png\"", 1)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.doit_report_query.test", tfjsonpath.New("file_output_url"), knownvalue.StringRegexp(regexp.MustCompile(`^https://`))),
				statecheck.ExpectKnownValue("data.doit_report_query.test", tfjsonpath.New("result_json"), knownvalue.NotNull()),
				// The rows are in the file, so the inline row count is unknown.
				statecheck.ExpectKnownValue("data.doit_report_query.test", tfjsonpath.New("row_count"), knownvalue.Null()),
			},
		}},
	})
}

// testAccDownloadFileOutput downloads the file_output_url of the data source at
// addr. Tests validate the body in a Check rather than writing it to a managed
// resource, so a byte difference between two reads cannot produce a plan diff.
func testAccDownloadFileOutput(s *terraform.State, addr string) ([]byte, error) {
	rs, ok := s.RootModule().Resources[addr]
	if !ok {
		return nil, fmt.Errorf("%s not found in state", addr)
	}
	url := rs.Primary.Attributes["file_output_url"]
	if url == "" {
		return nil, fmt.Errorf("%s has no file_output_url", addr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading file_output_url: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading file_output_url: unexpected status %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// parseDownloadedCSV parses a CSV export from the API. Exports start with a
// UTF-8 byte-order mark so Excel detects the encoding; it is stripped so the
// first header cell compares equal to its column name.
func parseDownloadedCSV(content []byte) ([][]string, error) {
	content = bytes.TrimPrefix(content, []byte("\xEF\xBB\xBF"))
	records, err := csv.NewReader(bytes.NewReader(content)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("downloaded file is not valid CSV: %w", err)
	}
	return records, nil
}

func TestAccReportQueryDataSource_FileOutputCSV(t *testing.T) {
	config := strings.Replace(testAccReportQueryDataSourceConfig(),
		"data \"doit_report_query\" \"test\" {", "data \"doit_report_query\" \"test\" {\n    file_output = \"csv\"", 1)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.doit_report_query.test", tfjsonpath.New("file_output_url"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.doit_report_query.test", tfjsonpath.New("result_json"), knownvalue.NotNull()),
				// The rows are in the CSV file, so the inline row count is unknown.
				statecheck.ExpectKnownValue("data.doit_report_query.test", tfjsonpath.New("row_count"), knownvalue.Null()),
			},
			Check: func(s *terraform.State) error {
				content, err := testAccDownloadFileOutput(s, "data.doit_report_query.test")
				if err != nil {
					return err
				}
				records, err := parseDownloadedCSV(content)
				if err != nil {
					return err
				}
				if len(records) < 2 {
					return fmt.Errorf("downloaded CSV has %d rows, want header plus at least one data row", len(records))
				}
				for _, wantCol := range []string{"Year", "Month", "Cost"} {
					if !slices.Contains(records[0], wantCol) {
						return fmt.Errorf("downloaded CSV header %v does not contain %q", records[0], wantCol)
					}
				}
				return nil
			},
		}},
	})
}

func TestAccReportQueryDataSource_FileOutputJSON(t *testing.T) {
	config := strings.Replace(testAccReportQueryDataSourceConfig(),
		"data \"doit_report_query\" \"test\" {", "data \"doit_report_query\" \"test\" {\n    file_output = \"json\"", 1)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.doit_report_query.test", tfjsonpath.New("file_output_url"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.doit_report_query.test", tfjsonpath.New("result_json"), knownvalue.NotNull()),
				// The full result is in the file, so the inline row count is unknown.
				statecheck.ExpectKnownValue("data.doit_report_query.test", tfjsonpath.New("row_count"), knownvalue.Null()),
			},
			Check: func(s *terraform.State) error {
				content, err := testAccDownloadFileOutput(s, "data.doit_report_query.test")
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

func TestAccReportQueryDataSource_InvalidFileOutput(t *testing.T) {
	config := strings.Replace(testAccReportQueryDataSourceConfig(),
		"data \"doit_report_query\" \"test\" {", "data \"doit_report_query\" \"test\" {\n    file_output = \"xlsx\"", 1)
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

// TestAccReportQueryDataSource_ReApply verifies that re-applying the same
// config does not produce unexpected errors.
func TestAccReportQueryDataSource_ReApply(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceConfig(),
			},
			{
				Config: testAccReportQueryDataSourceConfig(),
			},
		},
	})
}

// TestAccReportQueryDataSource_InvalidConfig verifies that an invalid config
// produces a meaningful error from the API.
func TestAccReportQueryDataSource_InvalidConfig(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportQueryDataSourceInvalidConfig(),
				ExpectError: regexp.MustCompile(`(?i)Could not execute report query|invalid|secondaryTimeRange`),
			},
		},
	})
}

// TestAccReportQueryDataSource_SecondaryTimeRangeOverlapRejected verifies that a
// custom secondary range sharing a UTC day with the custom primary range is
// rejected at plan time instead of failing the query.
func TestAccReportQueryDataSource_SecondaryTimeRangeOverlapRejected(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_report_query" "test" {
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation   = "total"
        time_interval = "month"
        time_range = {
          mode = "custom"
        }
        custom_time_range = {
          from = "2024-01-01T00:00:00Z"
          to   = "2024-12-31T23:59:59Z"
        }
        secondary_time_range = {
          custom_time_range = {
            from = "2023-01-01T00:00:00Z"
            to   = "2024-01-01T00:00:00Z"
          }
        }
    }
}
`,
				ExpectError: regexp.MustCompile(`Overlapping Secondary Time Range`),
			},
		},
	})
}

// TestAccReportQueryDataSource_TimeRangeMissingFieldsRejected verifies that
// report_query rejects time range blocks missing a field the API requires at plan
// time.
func TestAccReportQueryDataSource_TimeRangeMissingFieldsRejected(t *testing.T) {
	config := func(timeRanges string) string {
		return `
data "doit_report_query" "test" {
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation   = "total"
        time_interval = "month"
` + timeRanges + `
    }
}
`
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config(`
        time_range = {
          mode   = "last"
          amount = 3
        }`),
				ExpectError: regexp.MustCompile("Missing Time Range Field[\\s\\S]*`unit` is required"),
			},
			{
				Config: config(`
        secondary_time_range = {
          amount          = 1
          unit            = "year"
          include_current = false
        }`),
				ExpectError: regexp.MustCompile("Missing Time Range[\\s\\S]*`time_range` is required when"),
			},
		},
	})
}

// TestAccReportQueryDataSource_MetricFieldsRequired verifies that report_query
// enforces the same metric-field requirement as the resource: a metric object
// missing type/value is rejected at plan time (not sent to the API as a bad
// request). report_query's config schema is derived from the report resource
// schema (convertResourceAttrsToDataSource), which now marks metric type/value
// Required, so Terraform's config decoder rejects the omission itself.
func TestAccReportQueryDataSource_MetricFieldsRequired(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportQueryDataSourceMissingMetricType(),
				ExpectError: regexp.MustCompile(`attribute "type" is required`),
			},
		},
	})
}

func testAccReportQueryDataSourceMissingMetricType() string {
	return `
data "doit_report_query" "test" {
    config = {
        metrics = [
          {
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
    }
}
`
}

// TestAccReportQueryDataSource_LimitByChange_InvalidOperator verifies that
// report_query inherits the report resource schema's nested attribute validator
// (via convertResourceAttrsToDataSource) and rejects deprecated SQL-style
// operators (e.g. ">=", "between") at plan time.
func TestAccReportQueryDataSource_LimitByChange_InvalidOperator(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportQueryDataSourceLimitByChangeOperator(">="),
				ExpectError: regexp.MustCompile(`Attribute config\.limit_by_change\.operator value must be one of:`),
			},
			{
				Config:      testAccReportQueryDataSourceLimitByChangeOperator("between"),
				ExpectError: regexp.MustCompile(`Attribute config\.limit_by_change\.operator value must be one of:`),
			},
		},
	})
}

func testAccReportQueryDataSourceLimitByChangeOperator(op string) string {
	return fmt.Sprintf(`
data "doit_report_query" "test" {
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
        limit_by_change = {
          metric = {
            type  = "basic"
            value = "cost"
          }
          change_type             = "percentage"
          operator                = %q
          values                  = [50]
          include_incomplete_data = false
        }
    }
}
`, op)
}

// TestAccReportQueryDataSource_WithTimeout verifies the timeouts block is wired
// up and a generous read timeout is honored. Queries run asynchronously, so this
// timeout bounds the whole poll loop — exceeding it cancels the operation. The
// expiry path itself is covered deterministically by the unit tests in
// report_async_internal_test.go.
func TestAccReportQueryDataSource_WithTimeout(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceConfigWithTimeout(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_query.with_timeout",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_query.with_timeout",
						tfjsonpath.New("row_count"),
						knownvalue.NotNull()),
				},
			},
		},
	})
}

func testAccReportQueryDataSourceConfigWithTimeout() string {
	return `
data "doit_report_query" "with_timeout" {
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation    = "total"
        time_interval  = "month"
        time_range = {
          mode            = "last"
          amount          = 1
          unit            = "month"
          include_current = false
        }
    }

    timeouts = {
      read = "10m"
    }
}
`
}

func testAccReportQueryDataSourceConfig() string {
	return `
data "doit_report_query" "test" {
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
        dimensions = [
          {
            id   = "year"
            type = "datetime"
          },
          {
            id   = "month"
            type = "datetime"
          }
        ]
    }
}
`
}

func testAccReportQueryDataSourceInvalidConfig() string {
	return `
data "doit_report_query" "test" {
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation    = "total"
        time_interval  = "month"
        currency       = "USD"
        time_range = {
          mode            = "last"
          amount          = 12
          unit            = "month"
          include_current = true
        }
        secondary_time_range = {
          amount          = 12
          unit            = "month"
          include_current = false
        }
    }
}
`
}

// TestAccReportQueryDataSource_WithComputedInput verifies that the data source
// correctly defers execution when config contains unknown values (computed from
// another resource). During plan, the computed value is unknown and the query
// should return unknown outputs. During apply, the value resolves and the query
// executes successfully.
func TestAccReportQueryDataSource_WithComputedInput(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceWithComputedInputConfig(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("row_count"),
						knownvalue.NotNull()),
				},
			},
		},
	})
}

func testAccReportQueryDataSourceWithComputedInputConfig() string {
	return `
# terraform_data provides a computed output that is unknown during plan.
# We use it to inject "USD" as a computed value for the currency field.
resource "terraform_data" "currency" {
    input = "USD"
}

data "doit_report_query" "test" {
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation    = "total"
        time_interval  = "month"
        currency       = terraform_data.currency.output
        time_range = {
          mode            = "last"
          amount          = 3
          unit            = "month"
          include_current = false
        }
        dimensions = [
          {
            id   = "year"
            type = "datetime"
          },
          {
            id   = "month"
            type = "datetime"
          }
        ]
    }
}
`
}

// TestAccReportQueryDataSource_FilterWithoutMode verifies that the query
// data source works when a filter omits mode (optional field).
func TestAccReportQueryDataSource_FilterWithoutMode(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceFilterNoMode(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("row_count"),
						knownvalue.NotNull()),
				},
			},
		},
	})
}

func testAccReportQueryDataSourceFilterNoMode() string {
	return `
data "doit_report_query" "test" {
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
        filters = [
          {
            id      = "cloud_provider"
            type    = "fixed"
            values  = ["amazon-web-services"]
          }
        ]
    }
}
`
}

func TestAccReportQueryDataSource_ForecastSettings(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceForecastSettingsConfig(),
				ConfigStateChecks: []statecheck.StateCheck{
					// result_json must contain non-empty forecastRows, proving forecast_settings is
					// applied rather than silently ignored.
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("result_json"),
						knownvalue.StringRegexp(regexp.MustCompile(`"forecastRows"\s*:\s*\[\s*\[`))),
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("row_count"),
						knownvalue.NotNull()),
				},
			},
		},
	})
}

// TestAccReportQueryDataSource_ForecastFileOutput verifies that an ad-hoc query with
// forecast_settings and file_output returns both a valid signed download URL and non-empty forecastRows,
// and that the URL downloads a valid PNG file.
func TestAccReportQueryDataSource_ForecastFileOutput(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceForecastFileOutputConfig(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("file_output_url"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("result_json"),
						knownvalue.StringRegexp(regexp.MustCompile(`"forecastRows"\s*:\s*\[\s*\[`))),
					// Only rows move to the file; forecastRows stay inline.
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("row_count"),
						knownvalue.Null()),
				},
				Check: func(s *terraform.State) error {
					content, err := testAccDownloadFileOutput(s, "data.doit_report_query.test")
					if err != nil {
						return err
					}
					if !bytes.HasPrefix(content, []byte("\x89PNG\r\n\x1a\n")) {
						return fmt.Errorf("downloaded file does not have a PNG header")
					}
					if len(content) < 1024 {
						return fmt.Errorf("downloaded PNG is only %d bytes, want a rendered chart", len(content))
					}
					return nil
				},
			},
		},
	})
}

// TestAccReportQueryDataSource_ForecastConflict verifies that forecast=false plus
// forecast_settings is accepted by the query: the API enables forecasting from the
// presence of forecast_settings and still returns forecast rows.
func TestAccReportQueryDataSource_ForecastConflict(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceForecastConflictConfig(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("result_json"),
						knownvalue.StringRegexp(regexp.MustCompile(`"forecastRows"\s*:\s*\[\s*\[`))),
				},
			},
		},
	})
}

// TestAccReportQueryDataSource_EmptyForecastRange verifies an empty forecast custom
// date range is rejected at plan time (matching the report resource) rather than
// only failing at the API.
func TestAccReportQueryDataSource_EmptyForecastRange(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportQueryDataSourceEmptyForecastRangeConfig(),
				ExpectError: regexp.MustCompile(`Empty Future Custom Date Range`),
			},
		},
	})
}

func testAccReportQueryDataSourceForecastSettingsConfig() string {
	return `
data "doit_report_query" "test" {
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
        forecast_settings = {
            future_time_intervals     = 3
            historical_time_intervals = 12
            mode                      = "totals"
        }
    }
}
`
}

func testAccReportQueryDataSourceForecastFileOutputConfig() string {
	return `
data "doit_report_query" "test" {
    file_output = "png"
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
            future_time_intervals     = 3
            historical_time_intervals = 12
            mode                      = "totals"
        }
    }
}
`
}

func testAccReportQueryDataSourceForecastConflictConfig() string {
	return `
data "doit_report_query" "test" {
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
        advanced_analysis = {
            forecast = false
        }
        forecast_settings = {
            future_time_intervals = 3
            mode                  = "totals"
        }
    }
}
`
}

func testAccReportQueryDataSourceEmptyForecastRangeConfig() string {
	return `
data "doit_report_query" "test" {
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
        forecast_settings = {
            future_custom_date_range = {}
            mode                     = "totals"
        }
    }
}
`
}

// TestAccReportQueryDataSource_Count verifies an ad-hoc count-aggregation query
// with a count field executes and returns results.
func TestAccReportQueryDataSource_Count(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceCountConfig(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("row_count"),
						knownvalue.NotNull()),
				},
			},
		},
	})
}

// TestAccReportQueryDataSource_CountInvalidAggregation verifies the shared
// count/aggregation validator also fires for the query data source.
func TestAccReportQueryDataSource_CountInvalidAggregation(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportQueryDataSourceCountInvalidConfig(),
				ExpectError: regexp.MustCompile(`Invalid Count Configuration`),
			},
		},
	})
}

func testAccReportQueryDataSourceCountConfig() string {
	return `
data "doit_report_query" "test" {
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation    = "count"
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
        dimensions = [
          {
            id   = "year"
            type = "datetime"
          },
          {
            id   = "month"
            type = "datetime"
          }
        ]
        count = {
            id   = "service_description"
            type = "fixed"
        }
    }
}
`
}

func testAccReportQueryDataSourceCountInvalidConfig() string {
	return `
data "doit_report_query" "test" {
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
        count = {
            id   = "service_description"
            type = "fixed"
        }
    }
}
`
}

// TestAccReportQueryDataSource_CountNoAggregation verifies the shared
// count/aggregation validator rejects count with an omitted aggregation for the
// query data source too (aggregation does not default to "count").
func TestAccReportQueryDataSource_CountNoAggregation(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportQueryDataSourceCountNoAggregationConfig(),
				ExpectError: regexp.MustCompile(`Invalid Count Configuration`),
			},
		},
	})
}

func testAccReportQueryDataSourceCountNoAggregationConfig() string {
	return `
data "doit_report_query" "test" {
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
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
        count = {
            id   = "service_description"
            type = "fixed"
        }
    }
}
`
}

// TestAccReportQueryDataSource_CountRequiredWhenAggregationCount verifies the
// shared validator also rejects aggregation = "count" without a count block for
// the query data source.
func TestAccReportQueryDataSource_CountRequiredWhenAggregationCount(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportQueryDataSourceCountAggNoBlockConfig(),
				ExpectError: regexp.MustCompile(`Missing Count Configuration`),
			},
		},
	})
}

func testAccReportQueryDataSourceCountAggNoBlockConfig() string {
	return `
data "doit_report_query" "test" {
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation    = "count"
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
`
}

// TestAccReportQueryDataSource_AllocationSchemaFieldID verifies that when a query
// is configured with an allocation dimension, the returned schema contains the
// allocation's id.
func TestAccReportQueryDataSource_AllocationSchemaFieldID(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-rq-alloc")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceAllocationConfig(rName),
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

func testAccReportQueryDataSourceAllocationConfig(name string) string {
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

data "doit_report_query" "test" {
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

locals {
  query_result = jsondecode(data.doit_report_query.test.result_json)
  allocation_fields = [
    for field in local.query_result.schema : field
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

// TestAccReportQueryDataSource_SchemaFieldMetadata verifies that executing a query
// returns column metadata (name, type, unit, currency, aggregation) in result_json.schema.
func TestAccReportQueryDataSource_SchemaFieldMetadata(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceSchemaFieldMetadataConfig(),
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

func testAccReportQueryDataSourceSchemaFieldMetadataConfig() string {
	return `
data "doit_report_query" "test" {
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

locals {
  query_result = jsondecode(data.doit_report_query.test.result_json)
  cost_fields = [
    for field in local.query_result.schema : field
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
`
}

// TestAccReportQueryDataSource_DetailsValueAliases verifies that when a DataHub
// dataset has been renamed, report query results include the details object with
// valueAliases mapping the dimension ID and dataset name to the display name.
func TestAccReportQueryDataSource_DetailsValueAliases(t *testing.T) {
	dataset := os.Getenv("TEST_DATAHUB_DATASET")
	if dataset == "" {
		t.Skip("TEST_DATAHUB_DATASET environment variable not set")
	}

	client := getAPIClient(t)

	// Fetch current dataset so we can ensure expectedDisplayName is set
	origResp, err := client.GetDatahubDatasetWithResponse(t.Context(), dataset)
	if err != nil {
		t.Fatalf("Failed to fetch %s dataset: %v", dataset, err)
	}
	if origResp.StatusCode() != 200 || origResp.JSON200 == nil {
		t.Fatalf("%s dataset not found (status %d): %s", dataset, origResp.StatusCode(), string(origResp.Body))
	}
	expectedDisplayName := "Test Manual Display"
	if origResp.JSON200.DisplayName != nil && *origResp.JSON200.DisplayName != "" {
		expectedDisplayName = *origResp.JSON200.DisplayName
	} else {
		patchResp, err := client.UpdateDatahubDatasetWithResponse(t.Context(), dataset, models.UpdateDatahubDatasetJSONRequestBody{
			DisplayName: &expectedDisplayName,
		})
		if err != nil {
			t.Fatalf("Failed to update %s display name: %v", dataset, err)
		}
		if patchResp.StatusCode() != 200 {
			t.Fatalf("Update %s failed with status %d: %s", dataset, patchResp.StatusCode(), string(patchResp.Body))
		}
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryDataSourceConfigDetails(dataset),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckOutput("dataset_alias", expectedDisplayName),
				),
			},
		},
	})
}

func testAccReportQueryDataSourceConfigDetails(dataset string) string {
	return fmt.Sprintf(`
data "doit_report_query" "test" {
    config = {
        metrics = [
          {
            type  = "basic"
            value = "cost"
          }
        ]
        aggregation   = "total"
        time_interval = "month"
        data_source   = "billing"
        custom_time_range = {
          from = "2026-03-01T00:00:00Z"
          to   = "2026-03-31T23:59:59Z"
        }
        time_range = {
          mode = "custom"
        }
        dimensions = [
          {
            id   = "cloud_provider"
            type = "fixed"
          }
        ]
    }
}

locals {
  query_result  = jsondecode(data.doit_report_query.test.result_json)
  details       = lookup(local.query_result, "details", {})
  value_aliases = lookup(local.details, "valueAliases", {})
  cloud_aliases = lookup(local.value_aliases, "fixed:cloud_provider", {})
}

output "dataset_alias" {
  value = lookup(local.cloud_aliases, %q, "")
}
`, dataset)
}

// positiveInt64 passes for a known int64 greater than zero. A bare NotNull
// cannot tell a real row count from the zero fallback used when rows are absent.
func positiveInt64() knownvalue.Check {
	return knownvalue.Int64Func(func(v int64) error {
		if v <= 0 {
			return fmt.Errorf("expected a positive value, got %d", v)
		}
		return nil
	})
}

// A comparative display_values needs sort_dimensions = "a_to_z" (an omitted one is "desc"):
// the API rejects the query otherwise, so the configuration fails at plan time.
func TestAccReportQueryDataSource_ComparativeSortRequiresAlphabetical(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportQueryDataSourceComparativeSort(""),
				ExpectError: regexp.MustCompile(`Comparative Report Needs Alphabetical\s+Sorting`),
			},
			{
				Config:      testAccReportQueryDataSourceComparativeSort(`sort_dimensions = "asc"`),
				ExpectError: regexp.MustCompile(`Comparative Report Needs Alphabetical\s+Sorting`),
			},
		},
	})
}

func testAccReportQueryDataSourceComparativeSort(sortDimensions string) string {
	return fmt.Sprintf(`
data "doit_report_query" "test" {
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "absolute_change"
        layout         = "table"
        %s
        time_range = {
          mode            = "last"
          amount          = 3
          unit            = "month"
          include_current = false
        }
    }
}
`, sortDimensions)
}

const attributionTestQueryConfig = `
data "doit_report_query" "this" {
  config = {
    %s
    time_interval = "day"
    time_range = {
      mode            = "last"
      amount          = 7
      unit            = "day"
      include_current = true
    }
    group = [%s]
  }
}
`

func TestAccReportQueryDataSource_AttributionValidation(t *testing.T) {
	steps := []struct {
		dataSource string
		group      string
		wantError  string
	}{
		{
			// Tier dimensions without the attribution data source.
			group:     `{ id = "set_a", type = "attribution_tier_1" }`,
			wantError: `require\s+` + "`" + `data_source = "attribution"` + "`",
		},
		{
			// Attribution data source without a tier dimension.
			dataSource: `data_source = "attribution"`,
			group:      `{ id = "service_description", type = "fixed" }`,
			wantError:  `requires at least one\s+` + "`" + `attribution_tier_1` + "`",
		},
		{
			// Tier dimensions of two attributions.
			dataSource: `data_source = "attribution"`,
			group:      `{ id = "set_a", type = "attribution_tier_1" }, { id = "set_b", type = "attribution_tier_2" }`,
			wantError:  `must belong to the same\s+attribution`,
		},
		{
			// An empty id is an id too, wherever it appears in the list.
			dataSource: `data_source = "attribution"`,
			group:      `{ id = "", type = "attribution_tier_1" }, { id = "set_a", type = "attribution_tier_1" }`,
			wantError:  `must belong to the same\s+attribution`,
		},
	}

	testSteps := make([]resource.TestStep, 0, len(steps))
	for _, step := range steps {
		testSteps = append(testSteps, resource.TestStep{
			Config:      fmt.Sprintf(attributionTestQueryConfig, step.dataSource, step.group),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid Attribution Query Configuration(.|\n)*` + step.wantError),
		})
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps:                    testSteps,
	})
}

// TestAccReportQueryDataSource_AttributionReachesAPI checks that a valid
// attribution query passes provider validation and is sent to the API, which
// rejects it because the CI tenant has no Attribute plan. If the CI tenant ever
// gets one, replace this with a test that reads real attribution results.
func TestAccReportQueryDataSource_AttributionReachesAPI(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(attributionTestQueryConfig,
				`data_source = "attribution"`,
				`{ id = "set_a", type = "attribution_tier_1" }`),
			ExpectError: regexp.MustCompile(`(?i)entitlement_not_enabled|enable\s+Attribute`),
		}},
	})
}

// excludePartialQueryRows reads the (year, month) of every row of a query over the
// year and month dimensions from result_json.
func excludePartialQueryRows(s *terraform.State, address string) ([][2]int, error) {
	rs, ok := s.RootModule().Resources[address]
	if !ok {
		return nil, fmt.Errorf("%s not found in state", address)
	}
	var result struct {
		Rows [][]any `json:"rows"`
	}
	if err := json.Unmarshal([]byte(rs.Primary.Attributes["result_json"]), &result); err != nil {
		return nil, fmt.Errorf("%s result_json: %w", address, err)
	}
	rows := make([][2]int, 0, len(result.Rows))
	for _, row := range result.Rows {
		if len(row) < 2 {
			return nil, fmt.Errorf("%s: row %v has fewer than two columns", address, row)
		}
		year, err1 := strconv.Atoi(fmt.Sprint(row[0]))
		month, err2 := strconv.Atoi(fmt.Sprint(row[1]))
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("%s: row %v does not start with year and month", address, row)
		}
		rows = append(rows, [2]int{year, month})
	}
	return rows, nil
}

// TestAccReportQueryDataSource_ExcludePartialIntervals runs the same monthly query
// with and without the option. The control holds a row for the current month, which
// is what the option removes, so the assertion can fail.
func TestAccReportQueryDataSource_ExcludePartialIntervals(t *testing.T) {
	query := func(name, excludeLine string) string {
		return fmt.Sprintf(`
data "doit_report_query" %q {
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
          mode            = "last"
          amount          = 3
          unit            = "month"
          include_current = true
        }
        dimensions = [
          {
            id   = "year"
            type = "datetime"
          },
          {
            id   = "month"
            type = "datetime"
          }
        ]
        %s
    }
}
`, name, excludeLine)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: query("excluded", "exclude_partial_intervals = true") + query("control", ""),
				// An omitted attribute stays null in the data source's config, like the
				// other omitted config attributes.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_report_query.control",
						tfjsonpath.New("config").AtMapKey("exclude_partial_intervals"), knownvalue.Null()),
					statecheck.ExpectKnownValue("data.doit_report_query.excluded",
						tfjsonpath.New("config").AtMapKey("exclude_partial_intervals"), knownvalue.Bool(true)),
				},
				Check: func(s *terraform.State) error {
					now := time.Now().UTC()
					current := [2]int{now.Year(), int(now.Month())}

					control, err := excludePartialQueryRows(s, "data.doit_report_query.control")
					if err != nil {
						return err
					}
					if !slices.Contains(control, current) {
						t.Skipf("the control query has no row for the current month %v (rows %v), so it cannot show the option's effect", current, control)
					}

					excluded, err := excludePartialQueryRows(s, "data.doit_report_query.excluded")
					if err != nil {
						return err
					}
					if len(excluded) == 0 {
						return fmt.Errorf("the query with exclude_partial_intervals returned no rows")
					}
					if slices.Contains(excluded, current) {
						return fmt.Errorf("exclude_partial_intervals = true still returned the current month %v (rows %v)", current, excluded)
					}
					return nil
				},
			},
		},
	})
}

// TestAccReportQueryDataSource_CustomTimeRangeWithoutUnit asserts an ad-hoc
// query over an explicit date range succeeds with only mode = "custom" set, no
// unit configured.
func TestAccReportQueryDataSource_CustomTimeRangeWithoutUnit(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryCustomTimeRangeConfig(""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("result_json"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"data.doit_report_query.test",
						tfjsonpath.New("row_count"),
						knownvalue.NotNull()),
				},
			},
		},
	})
}

// TestAccReportQueryDataSource_CustomTimeRangeUnitRejected asserts
// reportCustomTimeRangeUnitValidator refuses a unit alongside mode = "custom"
// at plan time, so no request is made.
func TestAccReportQueryDataSource_CustomTimeRangeUnitRejected(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportQueryCustomTimeRangeConfig(`unit = "day"`),
				ExpectError: regexp.MustCompile(`Invalid Time Range Configuration`),
			},
		},
	})
}

// TestAccReportQueryDataSource_MultiMetricReturnsAllColumns asserts every
// requested metric reaches the result. The schema for this config is
// [year, month, cost, usage, timestamp], the trailing timestamp column being
// appended for the datetime dimensions, so row width is compared against the
// schema rather than a literal.
func TestAccReportQueryDataSource_MultiMetricReturnsAllColumns(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportQueryMultiMetricConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Both metric columns present, in the order requested.
					resource.TestCheckOutput("query_metric_columns", "cost,usage"),
					// Row width matches the schema, so a schema column without a
					// corresponding cell fails. "no_rows" marks the check
					// inconclusive rather than passing it.
					resource.TestCheckOutput("query_row_matches_schema", "true"),
				),
			},
		},
	})
}

// testAccReportQueryCustomTimeRangeConfig builds a custom-range query.
// extraTimeRange is injected into the time_range block so one config serves both
// the unit-less and unit-present cases.
func testAccReportQueryCustomTimeRangeConfig(extraTimeRange string) string {
	return fmt.Sprintf(`
data "doit_report_query" "test" {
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
        time_range = {
          mode = "custom"
          %s
        }
    }
}
`, extraTimeRange)
}

func testAccReportQueryMultiMetricConfig() string {
	return `
data "doit_report_query" "test" {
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
        dimensions = [
          {
            id   = "year"
            type = "datetime"
          },
          {
            id   = "month"
            type = "datetime"
          }
        ]
    }
}

locals {
  query_result = jsondecode(data.doit_report_query.test.result_json)
}

output "query_metric_columns" {
  value = join(",", [
    for field in local.query_result.schema : field.name
    if contains(["cost", "usage"], field.name)
  ])
}

output "query_row_matches_schema" {
  value = length(local.query_result.rows) == 0 ? "no_rows" : tostring(
    length(local.query_result.rows[0]) == length(local.query_result.schema)
  )
}
`
}

// TestAccReportQueryDataSource_LimitByChange_Rejected verifies the report_query
// data source applies the same limit_by_change rules at plan time.
func TestAccReportQueryDataSource_LimitByChange_Rejected(t *testing.T) {
	countSpec := lbcSpec{aggregation: "count", count: true, secondary: true, limitByChange: true, metrics: []string{lbcCostMetric}, limitMetric: "cost"}
	notListedSpec := lbcSpec{aggregation: "total", secondary: true, limitByChange: true, metrics: []string{lbcCostMetric}, limitMetric: "usage"}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccReportPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      countSpec.query(),
				ExpectError: regexp.MustCompile(lbcCountError),
			},
			{
				Config:      notListedSpec.query(),
				ExpectError: regexp.MustCompile(lbcMetricError),
			},
		},
	})
}
