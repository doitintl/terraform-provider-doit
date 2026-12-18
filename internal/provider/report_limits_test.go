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

// TestAccReport_LimitAggregation covers the full lifecycle of the new
// config.limit_aggregation attribute (Optional+Computed, Default "none").
func TestAccReport_LimitAggregation(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create with limit_aggregation = top (a group limit is active).
			{
				Config: testAccReportLimitAggregation(n, `limit_aggregation = "top"`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.limitagg",
						tfjsonpath.New("config").AtMapKey("limit_aggregation"),
						knownvalue.StringExact("top")),
				},
			},
			// Step 2: drift check.
			{
				Config: testAccReportLimitAggregation(n, `limit_aggregation = "top"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// Step 3: import while limit_aggregation is at its non-default value,
			// verifying import reconstructs top.
			{
				ResourceName:      "doit_report.limitagg",
				ImportState:       true,
				ImportStateVerify: true,
				// Import has no prior state, so it cannot know that metrics was
				// omitted from configuration; it stores what the API returns while
				// a configured resource holds an empty list. The trailing dot keeps
				// config.metric_filter.* out of the prefix match.
				ImportStateVerifyIgnore: []string{"config.metrics."},
			},
			importGeneratedConfigStep("doit_report.limitagg"),
			// Step 4: update to none.
			{
				Config: testAccReportLimitAggregation(n, `limit_aggregation = "none"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_report.limitagg", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.limitagg",
						tfjsonpath.New("config").AtMapKey("limit_aggregation"),
						knownvalue.StringExact("none")),
				},
			},
			// Step 5: omit limit_aggregation -> resolves to the default none; no drift
			// versus the explicit none from step 4.
			{
				Config: testAccReportLimitAggregation(n, ``),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.limitagg",
						tfjsonpath.New("config").AtMapKey("limit_aggregation"),
						knownvalue.StringExact("none")),
				},
			},
		},
	})
}

// TestAccReport_LimitAggregationInvalidDisplayValues verifies the API constraint
// that limit_aggregation must be none when display_values is not actuals_only.
func TestAccReport_LimitAggregationInvalidDisplayValues(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportLimitAggregationBadView(n),
				ExpectError: regexp.MustCompile(`INVALID_REMAINING_RESULTS_MODE`),
			},
		},
	})
}

// TestAccReport_LimitByChange covers the full lifecycle of the new
// config.limit_by_change nested object: create, drift, import, and update.
func TestAccReport_LimitByChange(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create with a percentage/gte/[50] filter.
			{
				Config: testAccReportLimitByChange(n, "percentage", "gte", "[50]", "false"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_report.lbc",
						tfjsonpath.New("config").AtMapKey("limit_by_change").AtMapKey("change_type"),
						knownvalue.StringExact("percentage")),
					statecheck.ExpectKnownValue("doit_report.lbc",
						tfjsonpath.New("config").AtMapKey("limit_by_change").AtMapKey("operator"),
						knownvalue.StringExact("gte")),
					statecheck.ExpectKnownValue("doit_report.lbc",
						tfjsonpath.New("config").AtMapKey("limit_by_change").AtMapKey("include_incomplete_data"),
						knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("doit_report.lbc",
						tfjsonpath.New("config").AtMapKey("limit_by_change").AtMapKey("values").AtSliceIndex(0),
						knownvalue.Float64Exact(50)),
					statecheck.ExpectKnownValue("doit_report.lbc",
						tfjsonpath.New("config").AtMapKey("limit_by_change").AtMapKey("metric").AtMapKey("value"),
						knownvalue.StringExact("cost")),
				},
			},
			// Step 2: drift check.
			{
				Config: testAccReportLimitByChange(n, "percentage", "gte", "[50]", "false"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// Step 3: import + verify.
			{
				ResourceName:      "doit_report.lbc",
				ImportState:       true,
				ImportStateVerify: true,
				// Import has no prior state, so it cannot know that metrics was
				// omitted from configuration; it stores what the API returns while
				// a configured resource holds an empty list. The trailing dot keeps
				// config.metric_filter.* out of the prefix match.
				ImportStateVerifyIgnore: []string{"config.metrics."},
			},
			importGeneratedConfigStep("doit_report.lbc"),
			// Step 4: update to absolute/b/[10,90], include_incomplete_data = true.
			{
				Config: testAccReportLimitByChange(n, "absolute", "b", "[10, 90]", "true"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_report.lbc", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_report.lbc",
						tfjsonpath.New("config").AtMapKey("limit_by_change").AtMapKey("change_type"),
						knownvalue.StringExact("absolute")),
					statecheck.ExpectKnownValue("doit_report.lbc",
						tfjsonpath.New("config").AtMapKey("limit_by_change").AtMapKey("operator"),
						knownvalue.StringExact("b")),
					statecheck.ExpectKnownValue("doit_report.lbc",
						tfjsonpath.New("config").AtMapKey("limit_by_change").AtMapKey("include_incomplete_data"),
						knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("doit_report.lbc",
						tfjsonpath.New("config").AtMapKey("limit_by_change").AtMapKey("values"),
						knownvalue.ListSizeExact(2)),
				},
			},
			// Step 5: drift check after update.
			{
				Config: testAccReportLimitByChange(n, "absolute", "b", "[10, 90]", "true"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccReport_LimitByChangeOmitted verifies that omitting limit_by_change yields
// a null value that is stable across re-apply (matches the metric_filter precedent).
func TestAccReport_LimitByChangeOmitted(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportMinimal(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_report.this",
						tfjsonpath.New("config").AtMapKey("limit_by_change"),
						knownvalue.Null()),
				},
			},
			{
				Config: testAccReportMinimal(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccReport_LimitByChange_InvalidOperator verifies that deprecated SQL-style operators
// (e.g. ">=", "between") are rejected at plan time by the schema validator.
func TestAccReport_LimitByChange_InvalidOperator(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportLimitByChange(n, "percentage", ">=", "[50]", "false"),
				ExpectError: regexp.MustCompile(`Attribute config\.limit_by_change\.operator value must be one of:`),
			},
			{
				Config:      testAccReportLimitByChange(n, "percentage", "between", "[10, 50]", "false"),
				ExpectError: regexp.MustCompile(`Attribute config\.limit_by_change\.operator value must be one of:`),
			},
		},
	})
}

// TestAccReport_ThreeLimitsNotAllowed verifies the API constraint that a report
// may configure at most two of metric_filter, limit_by_change and a group limit.
func TestAccReport_ThreeLimitsNotAllowed(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportThreeLimits(n),
				ExpectError: regexp.MustCompile(`THREE_LIMITS_NOT_ALLOWED`),
			},
		},
	})
}

func testAccReportLimitAggregation(i int, limitAggLine string) string {
	return fmt.Sprintf(`
resource "doit_report" "limitagg" {
    name = "test-limitagg-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        %s
        group = [
            {
                id   = "sku_description"
                type = "fixed"
                limit = {
                    value  = 5
                    sort   = "desc"
                    metric = {
                        type  = "basic"
                        value = "cost"
                    }
                }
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
`, i, limitAggLine)
}

func testAccReportLimitAggregationBadView(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "limitagg_badview" {
    name = "test-limitagg-badview-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        limit_aggregation = "top"
        group = [
            {
                id   = "sku_description"
                type = "fixed"
                limit = {
                    value  = 5
                    sort   = "desc"
                    metric = {
                        type  = "basic"
                        value = "cost"
                    }
                }
            }
        ]
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "absolute_and_percentage"
        sort_dimensions = "a_to_z"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

func testAccReportLimitByChange(i int, changeType, operator, values, includeIncomplete string) string {
	return fmt.Sprintf(`
resource "doit_report" "lbc" {
    name = "test-lbc-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        limit_by_change = {
            metric = {
                type  = "basic"
                value = "cost"
            }
            change_type             = %q
            operator                = %q
            values                  = %s
            include_incomplete_data = %s
        }
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i, changeType, operator, values, includeIncomplete)
}

func testAccReportThreeLimits(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "three_limits" {
    name = "test-three-limits-%d"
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
            values   = [1]
        }
        limit_by_change = {
            metric = {
                type  = "basic"
                value = "cost"
            }
            change_type             = "percentage"
            operator                = "gte"
            values                  = [50]
            include_incomplete_data = false
        }
        group = [
            {
                id   = "sku_description"
                type = "fixed"
                limit = {
                    value  = 5
                    sort   = "desc"
                    metric = {
                        type  = "basic"
                        value = "cost"
                    }
                }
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

// TestAccReport_LimitByChange_ClearedInPlace proves config.limit_by_change can be
// cleared in place on update (Category A: useNullForLimitByChange + SetNull()),
// and re-added in place without replacement or drift.
func TestAccReport_LimitByChange_ClearedInPlace(t *testing.T) {
	n := acctest.RandInt()

	present := statecheck.ExpectKnownValue(
		"doit_report.lbc",
		tfjsonpath.New("config").AtMapKey("limit_by_change").AtMapKey("operator"),
		knownvalue.StringExact("gte"))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create WITH limit_by_change.
			{
				Config:            testAccReportLimitByChange(n, "percentage", "gte", "[50]", "false"),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 2: omit limit_by_change — cleared in place via PATCH null.
			{
				Config: testAccReportLimitByChangeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.lbc",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.lbc",
						tfjsonpath.New("config").AtMapKey("limit_by_change"),
						knownvalue.Null()),
				},
			},
			// Step 3: drift check after clearing.
			{
				Config: testAccReportLimitByChangeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: re-add limit_by_change in place.
			{
				Config: testAccReportLimitByChange(n, "percentage", "gte", "[50]", "false"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.lbc",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 5: drift check after re-adding.
			{
				Config: testAccReportLimitByChange(n, "percentage", "gte", "[50]", "false"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// testAccReportLimitByChangeCleared is testAccReportLimitByChange with the
// limit_by_change block removed but the same resource address and name, so it can
// be used as a follow-up step to test omitting the attribute.
func testAccReportLimitByChangeCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "lbc" {
    name = "test-lbc-%d"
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
