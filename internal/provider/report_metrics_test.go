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

// TestAccReport_WithMetricFilterEmptyValues tests that a metric_filter with values = []
// is rejected by the API. Unlike filter.values (which accepts []), the API requires
// at least one value for metric_filter.
// The code fix in report.go (returning empty list instead of null) is still correct
// defensively for when the API returns nil on read, but users can't trigger the
// inconsistent result bug from HCL because the API blocks it.
func TestAccReport_WithMetricFilterEmptyValues(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportWithMetricFilterEmptyValues(n),
				ExpectError: regexp.MustCompile(`invalid number of values`),
			},
		},
	})
}

func testAccReportWithMetricFilterEmptyValues(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "metric_filter_empty" {
  name = "test-mf-empty-values-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    metric_filter = {
      metric = {
        type  = "basic"
        value = "cost"
      }
      operator = "nb"
      values   = []
    }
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

// TestAccReport_WithMetrics tests reports using the new metrics list (replaces deprecated singular metric).
// This validates that multiple metrics (up to 4) work correctly.
func TestAccReport_WithMetrics(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithMetrics(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.metrics_test",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.metrics_test",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-metrics-%d", n))),
					statecheck.ExpectKnownValue(
						"doit_report.metrics_test",
						tfjsonpath.New("config").AtMapKey("metrics"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectExact(map[string]knownvalue.Check{
								"type":  knownvalue.StringExact("basic"),
								"value": knownvalue.StringExact("cost"),
							}),
							knownvalue.ObjectExact(map[string]knownvalue.Check{
								"type":  knownvalue.StringExact("basic"),
								"value": knownvalue.StringExact("usage"),
							}),
						})),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportWithMetrics(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithMetrics(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "metrics_test" {
    name = "test-metrics-%d"
    description = "Report using new metrics list (multiple metrics)"
    config = {
        # Use new metrics list instead of deprecated singular metric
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
    }
}
`, i)
}

// TestAccReport_MetricFilterOperand covers the full lifecycle of the new
// config.metric_filter.operand attribute (Optional+Computed, Default "single_value").
func TestAccReport_MetricFilterOperand(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create with operand = series_total.
			{
				Config: testAccReportOperand(n, `operand = "series_total"`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.operand",
						tfjsonpath.New("config").AtMapKey("metric_filter").AtMapKey("operand"),
						knownvalue.StringExact("series_total")),
				},
			},
			// Step 2: drift check.
			{
				Config: testAccReportOperand(n, `operand = "series_total"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// Step 3: import while operand is at its non-default value, verifying
			// import reconstructs series_total.
			{
				ResourceName:      "doit_report.operand",
				ImportState:       true,
				ImportStateVerify: true,
				// Import has no prior state, so it cannot know that metrics was
				// omitted from configuration; it stores what the API returns while
				// a configured resource holds an empty list. The trailing dot keeps
				// config.metric_filter.* out of the prefix match.
				ImportStateVerifyIgnore: []string{"config.metrics."},
			},
			importGeneratedConfigStep("doit_report.operand"),
			// Step 4: omit operand -> resolves to the schema default single_value (Update).
			{
				Config: testAccReportOperand(n, ``),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_report.operand", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.operand",
						tfjsonpath.New("config").AtMapKey("metric_filter").AtMapKey("operand"),
						knownvalue.StringExact("single_value")),
				},
			},
			// Step 5: drift check on the defaulted value.
			{
				Config: testAccReportOperand(n, ``),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func testAccReportOperand(i int, operandLine string) string {
	return fmt.Sprintf(`
resource "doit_report" "operand" {
    name = "test-operand-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        metric_filter = {
            metric = {
                type  = "basic"
                value = "cost"
            }
            operator = "gt"
            values   = [100]
            %s
        }
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i, operandLine)
}

// TestAccReport_MetricFieldsRequired asserts that every metric object must set
// both type and value. Both are Required in the schema, so Terraform's config
// decoder rejects the omission before the provider runs. Covers the shared
// metric handling across limit_by_change.metric, metric_filter.metric and the
// top-level metric.
func TestAccReport_MetricFieldsRequired(t *testing.T) {
	// HCL's diagnostic renderer word-wraps the message, so "attribute" and the
	// quoted field name can land on different lines — match across the wrap.
	missingRequiredField := regexp.MustCompile(`attribute\s+"(type|value)" is required`)

	cases := []struct {
		name   string
		config func(int) string
	}{
		// limit_by_change.metric omitting type.
		{"limit_by_change_metric_missing_type", testAccReportLimitByChangeMetricMissingType},
		// metric_filter.metric omitting type — same shared metric handling.
		{"metric_filter_metric_missing_type", testAccReportMetricFilterMetricMissingType},
		// top-level metric omitting value — asserts value is required too.
		{"metric_missing_value", testAccReportMetricMissingValue},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := acctest.RandInt()
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps: []resource.TestStep{
					{
						Config:      tc.config(n),
						ExpectError: missingRequiredField,
					},
				},
			})
		})
	}
}

func testAccReportLimitByChangeMetricMissingType(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "lbc_no_type" {
    name = "test-lbc-no-type-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        limit_by_change = {
            metric = {
                value = "cost"
            }
            change_type             = "percentage"
            operator                = "gte"
            values                  = [50]
            include_incomplete_data = false
        }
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

func testAccReportMetricFilterMetricMissingType(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "mf_no_type" {
    name = "test-mf-no-type-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        metric_filter = {
            metric = {
                value = "cost"
            }
            operator = "gt"
            values   = [100]
        }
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

func testAccReportMetricMissingValue(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "metric_no_value" {
    name = "test-metric-no-value-%d"
    config = {
        metrics = [{
            type = "basic"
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

// TestAccReport_GroupClearing covers the clearing lifecycle for config.group
// using a group that carries a top/bottom limit, which is the case that both
// requires the API to prune the limit's server-side filter and, since
// group[*].limit.metric is Required, would otherwise permanently diff.
func TestAccReport_GroupClearing(t *testing.T) {
	n := acctest.RandInt()

	groupPresent := statecheck.ExpectKnownValue(
		"doit_report.grp_clear",
		tfjsonpath.New("config").AtMapKey("group").AtSliceIndex(0).AtMapKey("limit").AtMapKey("value"),
		knownvalue.Int64Exact(5))
	groupCleared := statecheck.ExpectKnownValue(
		"doit_report.grp_clear",
		tfjsonpath.New("config").AtMapKey("group"),
		knownvalue.ListExact([]knownvalue.Check{}))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create WITH a limited group.
			{
				Config:            testAccReportWithLimitedGroup(n),
				ConfigStateChecks: []statecheck.StateCheck{groupPresent},
			},
			// Step 2: drift check.
			{
				Config: testAccReportWithLimitedGroup(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// Step 3: omit the group block — it is actually cleared, not preserved.
			{
				Config:            testAccReportGroupCleared(n),
				ConfigStateChecks: []statecheck.StateCheck{groupCleared},
			},
			// Step 4: drift check — this is what permanently diffed before.
			{
				Config: testAccReportGroupCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func testAccReportWithLimitedGroup(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "grp_clear" {
    name = "test-grp-clear-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        group = [{
            id   = "cloud_provider"
            type = "fixed"
            limit = {
                value  = 5
                sort   = "desc"
                metric = { type = "basic", value = "cost" }
            }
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

func testAccReportGroupCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "grp_clear" {
    name = "test-grp-clear-%d"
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

func TestAccReport_NestedMetricOmitted(t *testing.T) {
	// Terraform's own config decoder rejects these now, before the provider is
	// called. HCL word-wraps diagnostics, so tolerate a wrap before the name.
	missingRequiredField := regexp.MustCompile(`attribute\s+"(metric|operator|values)" is required`)

	cases := []struct {
		name   string
		config func(int) string
	}{
		{"metric_filter_metric_omitted", testAccReportMetricFilterMetricOmitted},
		{"group_limit_metric_omitted", testAccReportGroupLimitMetricOmitted},
		{"metric_filter_operator_omitted", testAccReportMetricFilterOperatorOmitted},
		{"metric_filter_values_omitted", testAccReportMetricFilterValuesOmitted},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := acctest.RandInt()
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps: []resource.TestStep{
					{
						Config:      tc.config(n),
						ExpectError: missingRequiredField,
					},
				},
			})
		})
	}
}

func testAccReportMetricFilterMetricOmitted(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "mf_metric_omitted" {
    name = "test-mf-metric-omitted-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        metric_filter = {
            operator = "gt"
            values   = [1]
        }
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

func testAccReportMetricFilterOperatorOmitted(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "mf_operator_omitted" {
    name = "test-mf-operator-omitted-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        metric_filter = {
            metric = {
                type  = "basic"
                value = "cost"
            }
            values = [1]
        }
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

func testAccReportMetricFilterValuesOmitted(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "mf_values_omitted" {
    name = "test-mf-values-omitted-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        metric_filter = {
            metric = {
                type  = "basic"
                value = "cost"
            }
            operator = "gt"
        }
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

func testAccReportGroupLimitMetricOmitted(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "grp_limit_metric_omitted" {
    name = "test-grp-limit-metric-omitted-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        group = [{
            id   = "cloud_provider"
            type = "fixed"
            limit = {
                value = 5
                sort  = "desc"
            }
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

// TestAccReport_MetricFilter_ClearedInPlace proves config.metric_filter can be
// cleared in place on update (Category A: useNullForMetricFilter + SetNull()),
// and re-added in place without replacement or drift.
func TestAccReport_MetricFilter_ClearedInPlace(t *testing.T) {
	n := acctest.RandInt()

	present := statecheck.ExpectKnownValue(
		"doit_report.mf_clear",
		tfjsonpath.New("config").AtMapKey("metric_filter").AtMapKey("operator"),
		knownvalue.StringExact("gt"))
	presentNested := statecheck.ExpectKnownValue(
		"doit_report.mf_clear",
		tfjsonpath.New("config").AtMapKey("metric_filter").AtMapKey("metric").AtMapKey("value"),
		knownvalue.StringExact("cost"))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create WITH metric_filter (including its nested metric).
			{
				Config:            testAccReportWithMetricFilter(n),
				ConfigStateChecks: []statecheck.StateCheck{present, presentNested},
			},
			// Step 2: omit metric_filter — cleared in place via PATCH null.
			{
				Config: testAccReportMetricFilterCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.mf_clear",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.mf_clear",
						tfjsonpath.New("config").AtMapKey("metric_filter"),
						knownvalue.Null()),
				},
			},
			// Step 3: drift check after clearing.
			{
				Config: testAccReportMetricFilterCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: re-add metric_filter in place.
			{
				Config: testAccReportWithMetricFilter(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.mf_clear",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{present, presentNested},
			},
			// Step 5: drift check after re-adding.
			{
				Config: testAccReportWithMetricFilter(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithMetricFilter(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "mf_clear" {
    name = "test-mf-clear-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        metric_filter = {
            metric = {
                type  = "basic"
                value = "cost"
            }
            operator = "gt"
            values   = [100]
        }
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

func testAccReportMetricFilterCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "mf_clear" {
    name = "test-mf-clear-%d"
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
