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

// TestAccReport_CustomTimeRangeTimezonePreservation tests that custom_time_range timestamps
// with non-UTC timezone offsets are preserved correctly, avoiding "Provider produced inconsistent result" errors.
func TestAccReport_CustomTimeRangeTimezonePreservation(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithTimezoneOffset(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.timezone_test",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.timezone_test",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-timezone-%d", n))),
					// Verify the timestamp is preserved with the original timezone offset
					statecheck.ExpectKnownValue(
						"doit_report.timezone_test",
						tfjsonpath.New("config").AtMapKey("custom_time_range").AtMapKey("from"),
						knownvalue.StringExact("2024-01-01T00:00:00-05:00")),
					statecheck.ExpectKnownValue(
						"doit_report.timezone_test",
						tfjsonpath.New("config").AtMapKey("custom_time_range").AtMapKey("to"),
						knownvalue.StringExact("2024-02-01T00:00:00-05:00")),
				},
			},
			// Re-apply must produce no plan: the -05:00 offset survives the Read-path
			// comparison (time.Time.Equal) for primary custom_time_range.
			{
				Config: testAccReportWithTimezoneOffset(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithTimezoneOffset(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "timezone_test" {
    name = "test-timezone-%d"
	description = "Report with non-UTC timezone to test timestamp preservation"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		custom_time_range = {
		  # Use EST timezone offset (-05:00) instead of UTC
		  from = "2024-01-01T00:00:00-05:00"
		  to   = "2024-02-01T00:00:00-05:00"
		}
		time_range = {
			mode = "custom"
		}
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_TimeRange_MissingFieldsRejected verifies that time range blocks
// missing a field the API requires are rejected at plan time. A configured
// time_range or secondary_time_range replaces the stored object as a whole, so an
// omitted field would otherwise fail at apply.
func TestAccReport_TimeRange_MissingFieldsRejected(t *testing.T) {
	n := acctest.RandInt()
	const relativeSecondary = `
        secondary_time_range = {
          amount          = 1
          unit            = "year"
          include_current = false
        }`

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportTimeRanges(n, `
        time_range = {
          amount = 3
          unit   = "month"
        }`),
				ExpectError: regexp.MustCompile("Missing Time Range Field[\\s\\S]*`mode` is required"),
			},
			{
				Config: testAccReportTimeRanges(n, `
        time_range = {
          mode   = "last"
          amount = 3
        }`),
				ExpectError: regexp.MustCompile("Missing Time Range Field[\\s\\S]*`unit` is required"),
			},
			{
				Config: testAccReportTimeRanges(n, secOverlapLast2Years+`
        secondary_time_range = {}`),
				ExpectError: regexp.MustCompile("Missing Secondary Time Range Field[\\s\\S]*`include_current` is required"),
			},
			{
				Config: testAccReportTimeRanges(n, secOverlapLast2Years+`
        secondary_time_range = {
          custom_time_range = {
            from = "2020-01-01T00:00:00Z"
          }
        }`),
				ExpectError: regexp.MustCompile("Missing Custom Time Range Field[\\s\\S]*`to` is required"),
			},
			{
				Config:      testAccReportTimeRanges(n, relativeSecondary),
				ExpectError: regexp.MustCompile("Missing Time Range[\\s\\S]*`time_range` is required when"),
			},
		},
	})
}

// TestAccReport_TimeRange_OmittedAmountAndIncludeCurrent verifies that amount and
// include_current omitted from a changed time_range are planned as the 0 and false
// the API stores, not kept from the existing report.
func TestAccReport_TimeRange_OmittedAmountAndIncludeCurrent(t *testing.T) {
	n := acctest.RandInt()
	timeRangePath := tfjsonpath.New("config").AtMapKey("time_range")
	currentMonth := testAccReportTimeRanges(n, `
        time_range = {
          mode = "current"
          unit = "month"
        }`)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportTimeRanges(n, `
        time_range = {
          mode            = "last"
          amount          = 3
          unit            = "month"
          include_current = true
        }`),
			},
			{
				Config: currentMonth,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_report.time_ranges", plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue("doit_report.time_ranges", timeRangePath.AtMapKey("amount"), knownvalue.Int64Exact(0)),
						plancheck.ExpectKnownValue("doit_report.time_ranges", timeRangePath.AtMapKey("include_current"), knownvalue.Bool(false)),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_report.time_ranges", timeRangePath.AtMapKey("amount"), knownvalue.Int64Exact(0)),
					statecheck.ExpectKnownValue("doit_report.time_ranges", timeRangePath.AtMapKey("include_current"), knownvalue.Bool(false)),
				},
			},
			{
				Config: currentMonth,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccReport_CustomTimeRange_ComputedTimestamps asserts
// reportTimestampValidator defers on unknown from/to rather than treating them
// as empty, so a custom_time_range derived from another resource or data source
// validates once its values resolve.
func TestAccReport_CustomTimeRange_ComputedTimestamps(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportComputedCustomTimeRange(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.computed_range",
						tfjsonpath.New("config").AtMapKey("custom_time_range").AtMapKey("from"),
						knownvalue.StringExact("2026-07-27T00:00:00Z")),
				},
			},
			// Drift check.
			{
				Config: testAccReportComputedCustomTimeRange(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportComputedCustomTimeRange(i int) string {
	return fmt.Sprintf(`
# terraform_data yields values that are unknown during plan, mirroring
# timestamps derived from another resource or data source.
resource "terraform_data" "range_%[1]d" {
    input = {
        from = "2026-07-27T00:00:00Z"
        to   = "2026-07-29T00:00:00Z"
    }
}

resource "doit_report" "computed_range" {
    name        = "test-computed-range-%[1]d"
    description = "custom_time_range built from computed values"
    config = {
        metrics = [{ type = "basic", value = "cost" }]
        aggregation    = "total"
        time_interval  = "day"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        custom_time_range = {
            from = terraform_data.range_%[1]d.output.from
            to   = terraform_data.range_%[1]d.output.to
        }
        time_range = {
            mode = "custom"
        }
    }
}
`, i)
}

// TestAccReport_InvalidTimestamp verifies that invalid RFC3339 timestamps in
// custom_time_range.from are caught at plan time by the reportTimestampValidator,
// rather than waiting for API rejection at apply time.
func TestAccReport_InvalidTimestamp(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportInvalidTimestamp(n),
				ExpectError: regexp.MustCompile(`Invalid RFC3339 Timestamp`),
			},
		},
	})
}

func testAccReportInvalidTimestamp(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "invalid_ts" {
  name = "test-invalid-ts-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation   = "total"
    time_interval = "month"
    custom_time_range = {
      from = "not-a-valid-timestamp"
      to   = "2024-12-31T23:59:59Z"
    }
    time_range = {
      mode = "custom"
    }
    data_source    = "billing"
    display_values = "actuals_only"
    currency       = "USD"
    layout         = "table"
  }
}
`, i)
}

// TestAccReport_PartialTimeRange verifies that omitting Optional+Computed
// subfields (here include_current) within a user-specified time_range object
// does not cause errors on Create and does not produce drift on re-apply.
func TestAccReport_PartialTimeRange(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportPartialTimeRange(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("time_range").AtMapKey("mode"),
						knownvalue.StringExact("last")),
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("time_range").AtMapKey("amount"),
						knownvalue.Int64Exact(3)),
					// include_current is omitted — verify it resolves to a known value.
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("time_range").AtMapKey("include_current"),
						knownvalue.NotNull()),
				},
			},
			// Drift check: re-apply same config, expect no changes.
			{
				Config: testAccReportPartialTimeRange(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportPartialTimeRange(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-partial-tr-%d"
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
          mode   = "last"
          amount = 3
          unit   = "month"
        }
    }
}
`, i)
}

// TestAccReport_EmptyCustomTimeRange verifies that setting custom_time_range = {}
// (both from and to omitted) is rejected at plan time by the config validator.
func TestAccReport_EmptyCustomTimeRange(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportEmptyCustomTimeRange(n),
				ExpectError: regexp.MustCompile(`Missing Custom Time Range Field`),
			},
		},
	})
}

func testAccReportEmptyCustomTimeRange(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-empty-ctr-%d"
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
        custom_time_range = {}
    }
}
`, i)
}

// TestAccReport_CustomTimeRange_ClearedInPlace proves config.custom_time_range
// can be cleared in place on update (Category A: useNullForCustomTimeRange +
// SetNull()) when switching time_range.mode away from "custom", and re-added
// in place without replacement or drift.
func TestAccReport_CustomTimeRange_ClearedInPlace(t *testing.T) {
	n := acctest.RandInt()

	present := statecheck.ExpectKnownValue(
		"doit_report.ctr_clear",
		tfjsonpath.New("config").AtMapKey("custom_time_range").AtMapKey("from"),
		knownvalue.StringExact("2024-01-01T00:00:00Z"))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create WITH a custom time range.
			{
				Config:            testAccReportWithCustomTimeRange(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 2: switch to a relative range and drop custom_time_range —
			// cleared in place via PATCH null.
			{
				Config: testAccReportCustomTimeRangeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.ctr_clear",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.ctr_clear",
						tfjsonpath.New("config").AtMapKey("custom_time_range"),
						knownvalue.Null()),
				},
			},
			// Step 3: drift check after clearing.
			{
				Config: testAccReportCustomTimeRangeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: re-add custom_time_range and switch mode back to "custom" in place.
			{
				Config: testAccReportWithCustomTimeRange(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.ctr_clear",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 5: drift check after re-adding.
			{
				Config: testAccReportWithCustomTimeRange(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 6: keep custom_time_range while omitting time_range (time_range.mode =
			// "custom" is preserved via Category B / UseStateForUnknown).
			{
				Config: testAccReportWithCustomTimeRangeOmitTimeRange(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					present,
					statecheck.ExpectKnownValue(
						"doit_report.ctr_clear",
						tfjsonpath.New("config").AtMapKey("time_range").AtMapKey("mode"),
						knownvalue.StringExact("custom")),
				},
			},
			// Step 7: update to a name-only config omitting the top-level config
			// wrapper altogether (config wrapper and custom_time_range are preserved).
			{
				Config: testAccReportCustomTimeRangeNameOnly(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.ctr_clear",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 8: drift check on the name-only config.
			{
				Config: testAccReportCustomTimeRangeNameOnly(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithCustomTimeRangeOmitTimeRange(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "ctr_clear" {
    name = "test-ctr-clear-%d"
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
        custom_time_range = {
            from = "2024-01-01T00:00:00Z"
            to   = "2024-02-01T00:00:00Z"
        }
    }
}
`, i)
}

func testAccReportCustomTimeRangeNameOnly(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "ctr_clear" {
    name = "test-ctr-clear-renamed-%d"
}
`, i)
}

// TestAccReport_CustomTimeRange_ModeValidation verifies the plan-time validator
// rejects time_range.mode = "custom" without custom_time_range, and rejects
// custom_time_range when time_range.mode is not "custom".
func TestAccReport_CustomTimeRange_ModeValidation(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportCustomModeWithoutRange(n),
				ExpectError: regexp.MustCompile(`Missing Custom Time Range`),
			},
			{
				Config:      testAccReportCustomRangeWithLastMode(n),
				ExpectError: regexp.MustCompile(`Invalid Custom Time Range Configuration`),
			},
		},
	})
}

func testAccReportCustomModeWithoutRange(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "ctr_invalid" {
    name = "test-ctr-invalid-%d"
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
            mode = "custom"
        }
    }
}
`, i)
}

func testAccReportCustomRangeWithLastMode(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "ctr_invalid" {
    name = "test-ctr-invalid-%d"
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
            mode   = "last"
            amount = 3
            unit   = "month"
        }
        custom_time_range = {
            from = "2024-01-01T00:00:00Z"
            to   = "2024-02-01T00:00:00Z"
        }
    }
}
`, i)
}

func testAccReportWithCustomTimeRange(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "ctr_clear" {
    name = "test-ctr-clear-%d"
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
            mode = "custom"
        }
        custom_time_range = {
            from = "2024-01-01T00:00:00Z"
            to   = "2024-02-01T00:00:00Z"
        }
    }
}
`, i)
}

func testAccReportCustomTimeRangeCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "ctr_clear" {
    name = "test-ctr-clear-%d"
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
            mode   = "last"
            amount = 3
            unit   = "month"
        }
    }
}
`, i)
}

// TestAccReport_TimeRange_NotClearable proves config.time_range cannot be cleared:
// removing the explicit block is silently preserved (idempotent, no drift) — the
// stored range sticks in state.
func TestAccReport_TimeRange_NotClearable(t *testing.T) {
	n := acctest.RandInt()

	present := statecheck.ExpectKnownValue(
		"doit_report.tr_clear",
		tfjsonpath.New("config").AtMapKey("time_range").AtMapKey("amount"),
		knownvalue.Int64Exact(3))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create WITH an explicit relative time range.
			{
				Config:            testAccReportWithExplicitTimeRange(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 2: omit time_range. The API silently preserves the stored range, so
			// the removal applies idempotently (no error) and the value stays in state.
			{
				Config:            testAccReportTimeRangeCleared(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 3: drift check — the retained value produces no diff, confirming
			// removal is silently ignored rather than causing a permadiff.
			{
				Config: testAccReportTimeRangeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithExplicitTimeRange(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "tr_clear" {
    name = "test-tr-clear-%d"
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
            mode   = "last"
            amount = 3
            unit   = "month"
        }
    }
}
`, i)
}

func testAccReportTimeRangeCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "tr_clear" {
    name = "test-tr-clear-%d"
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
    }
}
`, i)
}
