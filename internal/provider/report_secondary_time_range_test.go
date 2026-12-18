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

// TestAccReport_SecondaryTimeRange tests reports with a relative secondary time range
// (e.g., compare to last year). Validates create and drift-free re-apply.
func TestAccReport_SecondaryTimeRange(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithSecondaryTimeRange(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.secondary_tr",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.secondary_tr",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("amount"),
						knownvalue.Int64Exact(1)),
					statecheck.ExpectKnownValue(
						"doit_report.secondary_tr",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("unit"),
						knownvalue.StringExact("year")),
					statecheck.ExpectKnownValue(
						"doit_report.secondary_tr",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("include_current"),
						knownvalue.Bool(false)),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportWithSecondaryTimeRange(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithSecondaryTimeRange(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "secondary_tr" {
    name = "test-sec-tr-%d"
    description = "Report with secondary time range (relative)"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        time_range = {
          mode            = "last"
          amount          = 3
          include_current = true
          unit            = "month"
        }
        secondary_time_range = {
          amount          = 1
          unit            = "year"
          include_current = false
        }
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

// TestAccReport_SecondaryTimeRangeCustom tests a secondary time range with
// an explicit custom date range, verifying timestamps are preserved in state.
func TestAccReport_SecondaryTimeRangeCustom(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithSecondaryTimeRangeCustom(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.secondary_custom",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.secondary_custom",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("custom_time_range").AtMapKey("from"),
						knownvalue.StringExact("2023-01-01T00:00:00Z")),
					statecheck.ExpectKnownValue(
						"doit_report.secondary_custom",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("custom_time_range").AtMapKey("to"),
						knownvalue.StringExact("2023-12-31T23:59:59Z")),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportWithSecondaryTimeRangeCustom(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithSecondaryTimeRangeCustom(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "secondary_custom" {
    name = "test-sec-custom-%d"
    description = "Report with secondary time range using custom dates"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        custom_time_range = {
          from = "2024-01-01T00:00:00Z"
          to   = "2024-12-31T23:59:59Z"
        }
        time_range = {
          mode = "custom"
        }
        secondary_time_range = {
          custom_time_range = {
            from = "2023-01-01T00:00:00Z"
            to   = "2023-12-31T23:59:59Z"
          }
        }
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

// TestAccReport_SecondaryCustomTimeRangeTimezonePreservation round-trips
// secondary_time_range.custom_time_range with a non-UTC offset (-05:00) and
// drift-checks, verifying the offset is preserved with no drift. The secondary
// range ends at 2023-12-31T23:59:59Z, the last UTC day before the primary range
// starts: the API compares UTC days and rejects a secondary range that overlaps.
func TestAccReport_SecondaryCustomTimeRangeTimezonePreservation(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithSecondaryTimeRangeOffset(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.secondary_offset",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("custom_time_range").AtMapKey("from"),
						knownvalue.StringExact("2023-01-01T00:00:00-05:00")),
					statecheck.ExpectKnownValue(
						"doit_report.secondary_offset",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("custom_time_range").AtMapKey("to"),
						knownvalue.StringExact("2023-12-31T18:59:59-05:00")),
				},
			},
			// Drift check — exercises the secondary Read path (time.Time.Equal).
			{
				Config: testAccReportWithSecondaryTimeRangeOffset(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithSecondaryTimeRangeOffset(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "secondary_offset" {
    name = "test-sec-offset-%d"
    description = "Report with secondary custom time range using non-UTC offset"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        custom_time_range = {
          from = "2024-01-01T00:00:00Z"
          to   = "2024-12-31T23:59:59Z"
        }
        time_range = {
          mode = "custom"
        }
        secondary_time_range = {
          custom_time_range = {
            from = "2023-01-01T00:00:00-05:00"
            to   = "2023-12-31T18:59:59-05:00"
          }
        }
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

// Primary and secondary time range HCL fragments for the overlap tests.
const (
	secOverlapCustomPrimary2024 = `
        time_range = {
          mode = "custom"
        }
        custom_time_range = {
          from = "2024-01-01T00:00:00Z"
          to   = "2024-12-31T23:59:59Z"
        }`
	secOverlapCustomSecondary2023 = `
        secondary_time_range = {
          custom_time_range = {
            from = "2023-01-01T00:00:00Z"
            to   = "2023-12-31T23:59:59Z"
          }
        }`
	secOverlapYearShift = `
        secondary_time_range = {
          amount          = 1
          unit            = "year"
          include_current = false
        }`
	secOverlapError = `Overlapping Secondary Time Range`
)

func testAccReportTimeRanges(i int, timeRanges string) string {
	return fmt.Sprintf(`
resource "doit_report" "time_ranges" {
    name = "test-time-ranges-%d"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
%s
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i, timeRanges)
}

// TestAccReport_SecondaryTimeRange_OverlapRejected verifies that secondary ranges
// the API rejects for overlapping the primary range are rejected at plan time.
func TestAccReport_SecondaryTimeRange_OverlapRejected(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Custom secondary ending at 2024-01-01T04:59:59Z, the primary's first UTC day.
			{
				Config: testAccReportTimeRanges(n, secOverlapCustomPrimary2024+`
        secondary_time_range = {
          custom_time_range = {
            from = "2023-01-01T00:00:00-05:00"
            to   = "2023-12-31T23:59:59-05:00"
          }
        }`),
				ExpectError: regexp.MustCompile(secOverlapError),
			},
			// One-year shift of a custom primary spanning more than a year.
			{
				Config: testAccReportTimeRanges(n, `
        time_range = {
          mode = "custom"
        }
        custom_time_range = {
          from = "2023-12-01T00:00:00Z"
          to   = "2024-12-31T00:00:00Z"
        }`+secOverlapYearShift),
				ExpectError: regexp.MustCompile(secOverlapError),
			},
			// Relative secondary on a "last" primary longer than one year.
			{
				Config:      testAccReportTimeRanges(n, secOverlapLast2Years+secOverlapYearShift),
				ExpectError: regexp.MustCompile(secOverlapError),
			},
			{
				Config: testAccReportTimeRanges(n, `
        time_range = {
          mode            = "last"
          amount          = 7
          unit            = "day"
          include_current = false
        }
        secondary_time_range = {
          amount          = 0
          unit            = "day"
          include_current = false
        }`),
				ExpectError: regexp.MustCompile(`Invalid Secondary Time Range Amount`),
			},
		},
	})
}

// TestAccReport_SecondaryTimeRange_InheritedOverlapRejected verifies that an update
// moving the primary range onto a secondary range kept from the existing report
// (secondary_time_range omitted from config) is rejected at plan time: the API
// validates the merged config and would reject the update.
func TestAccReport_SecondaryTimeRange_InheritedOverlapRejected(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportTimeRanges(n, secOverlapCustomPrimary2024+secOverlapCustomSecondary2023),
			},
			{
				Config: testAccReportTimeRanges(n, `
        time_range = {
          mode = "custom"
        }
        custom_time_range = {
          from = "2023-06-01T00:00:00Z"
          to   = "2024-12-31T23:59:59Z"
        }`),
				ExpectError: regexp.MustCompile(`(?s)` + secOverlapError + `.*kept from the existing report`),
			},
		},
	})
}

// TestAccReport_SecondaryTimeRange_CustomOnLongPrimary verifies that a custom
// secondary range remains allowed on a "last" primary range longer than one year,
// where a relative secondary range is rejected.
func TestAccReport_SecondaryTimeRange_CustomOnLongPrimary(t *testing.T) {
	n := acctest.RandInt()
	config := testAccReportTimeRanges(n, secOverlapLast2Years+secOverlapCustomSecondary2020)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            config,
				ConfigStateChecks: []statecheck.StateCheck{secOverlapCustom2020From},
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

const secOverlapLast2Years = `
        time_range = {
          mode            = "last"
          amount          = 2
          unit            = "year"
          include_current = false
        }`

const secOverlapCustomSecondary2020 = `
        secondary_time_range = {
          custom_time_range = {
            from = "2020-01-01T00:00:00Z"
            to   = "2020-12-31T23:59:59Z"
          }
        }`

var secOverlapCustom2020From = statecheck.ExpectKnownValue(
	"doit_report.time_ranges",
	tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("custom_time_range").AtMapKey("from"),
	knownvalue.StringExact("2020-01-01T00:00:00Z"))

// TestAccReport_SecondaryTimeRange_SwitchCustomToRelative verifies that setting a
// relative secondary range (amount and unit) without custom_time_range replaces a
// stored custom secondary range rather than keeping it. The overlap checks rely on
// this: a configured amount and unit are what the API validates, whatever is stored.
func TestAccReport_SecondaryTimeRange_SwitchCustomToRelative(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            testAccReportTimeRanges(n, secOverlapCustomPrimary2024+secOverlapCustomSecondary2020),
				ConfigStateChecks: []statecheck.StateCheck{secOverlapCustom2020From},
			},
			{
				Config: testAccReportTimeRanges(n, secOverlapCustomPrimary2024+secOverlapYearShift),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_report.time_ranges", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.time_ranges",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("custom_time_range"),
						knownvalue.Null()),
					statecheck.ExpectKnownValue(
						"doit_report.time_ranges",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("unit"),
						knownvalue.StringExact("year")),
				},
			},
			{
				Config: testAccReportTimeRanges(n, secOverlapCustomPrimary2024+secOverlapYearShift),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccReport_SecondaryTimeRangeUpdate tests updating a report's secondary time range
// from a relative comparison (year-over-year) to a custom date range in a multi-step test.
func TestAccReport_SecondaryTimeRangeUpdate(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with relative secondary time range (year-over-year)
			{
				Config: testAccReportSecondaryTimeRangeStep1(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.secondary_update",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("amount"),
						knownvalue.Int64Exact(1)),
					statecheck.ExpectKnownValue(
						"doit_report.secondary_update",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("unit"),
						knownvalue.StringExact("year")),
				},
			},
			// Verify no drift
			{
				Config: testAccReportSecondaryTimeRangeStep1(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 2: Update to a custom date range secondary time range
			{
				Config: testAccReportSecondaryTimeRangeStep2(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.secondary_update",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.secondary_update",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("custom_time_range").AtMapKey("from"),
						knownvalue.StringExact("2023-01-01T00:00:00Z")),
					statecheck.ExpectKnownValue(
						"doit_report.secondary_update",
						tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("custom_time_range").AtMapKey("to"),
						knownvalue.StringExact("2023-12-31T23:59:59Z")),
				},
			},
			// Verify no drift after update
			{
				Config: testAccReportSecondaryTimeRangeStep2(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportSecondaryTimeRangeStep1(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "secondary_update" {
    name = "test-sec-update-%d"
    description = "Report testing secondary time range updates"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        time_range = {
          mode            = "last"
          amount          = 3
          include_current = true
          unit            = "month"
        }
        secondary_time_range = {
          amount          = 1
          unit            = "year"
          include_current = false
        }
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

func testAccReportSecondaryTimeRangeStep2(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "secondary_update" {
    name = "test-sec-update-%d"
    description = "Report testing secondary time range updates"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        custom_time_range = {
          from = "2024-01-01T00:00:00Z"
          to   = "2024-12-31T23:59:59Z"
        }
        time_range = {
          mode = "custom"
        }
        secondary_time_range = {
          custom_time_range = {
            from = "2023-01-01T00:00:00Z"
            to   = "2023-12-31T23:59:59Z"
          }
        }
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

// TestAccReport_InvalidSecondaryTimestamp verifies that invalid RFC3339 timestamps
// in secondary_time_range.custom_time_range.to are also caught at plan time.
func TestAccReport_InvalidSecondaryTimestamp(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportInvalidSecondaryTimestamp(n),
				ExpectError: regexp.MustCompile(`Invalid RFC3339 Timestamp`),
			},
		},
	})
}

func testAccReportInvalidSecondaryTimestamp(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "invalid_sec_ts" {
  name = "test-invalid-sec-ts-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation   = "total"
    time_interval = "month"
    custom_time_range = {
      from = "2024-01-01T00:00:00Z"
      to   = "2024-12-31T23:59:59Z"
    }
    time_range = {
      mode = "custom"
    }
    secondary_time_range = {
      custom_time_range = {
        from = "2023-01-01T00:00:00Z"
        to   = "2023-31-12"
      }
    }
    data_source    = "billing"
    display_values = "actuals_only"
    currency       = "USD"
    layout         = "table"
  }
}
`, i)
}

// TestAccReport_SecondaryTimeRange_NotClearable proves config.secondary_time_range
// (and its nested config.secondary_time_range.custom_time_range) cannot be cleared:
// removing the block is silently preserved (idempotent, no drift) — the prior
// value sticks in state.
func TestAccReport_SecondaryTimeRange_NotClearable(t *testing.T) {
	n := acctest.RandInt()

	present := statecheck.ExpectKnownValue(
		"doit_report.str_clear",
		tfjsonpath.New("config").AtMapKey("secondary_time_range").AtMapKey("custom_time_range").AtMapKey("from"),
		knownvalue.StringExact("2023-01-01T00:00:00Z"))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create WITH a secondary time range (custom dates).
			{
				Config:            testAccReportWithSecondaryCustom(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 2: omit secondary_time_range. The API silently preserves it, so the
			// removal applies idempotently (no error) and the value stays in state.
			{
				Config:            testAccReportSecondaryCleared(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 3: drift check — the retained value produces no diff, confirming
			// removal is silently ignored rather than causing a permadiff.
			{
				Config: testAccReportSecondaryCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithSecondaryCustom(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "str_clear" {
    name = "test-str-clear-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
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
                to   = "2023-12-31T23:59:59Z"
            }
        }
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

func testAccReportSecondaryCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "str_clear" {
    name = "test-str-clear-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        time_range = {
            mode = "custom"
        }
        custom_time_range = {
            from = "2024-01-01T00:00:00Z"
            to   = "2024-12-31T23:59:59Z"
        }
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}
