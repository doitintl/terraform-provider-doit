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

// TestAccReport_Count_Lifecycle exercises the full lifecycle of the config.count
// nested object: create with aggregation="count", drift, update the counted field,
// drift, import, then transition aggregation away and drop count.
func TestAccReport_Count_Lifecycle(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with count.
			{
				Config: testAccReportCount(n, "service_description", "fixed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.count_test",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.count_test",
						tfjsonpath.New("config").AtMapKey("count").AtMapKey("id"),
						knownvalue.StringExact("service_description")),
					statecheck.ExpectKnownValue(
						"doit_report.count_test",
						tfjsonpath.New("config").AtMapKey("count").AtMapKey("type"),
						knownvalue.StringExact("fixed")),
				},
			},
			// Drift check after Create.
			{
				Config: testAccReportCount(n, "service_description", "fixed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 2: Update the counted field.
			{
				Config: testAccReportCount(n, "sku_description", "fixed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.count_test",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.count_test",
						tfjsonpath.New("config").AtMapKey("count").AtMapKey("id"),
						knownvalue.StringExact("sku_description")),
				},
			},
			// Drift check after Update.
			{
				Config: testAccReportCount(n, "sku_description", "fixed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Import mid-lifecycle.
			{
				ResourceName:      "doit_report.count_test",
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
				ResourceName:    "doit_report.count_test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// TestAccReport_Count_Omitted verifies that omitting count (non-count aggregation)
// leaves config.count null and produces no drift.
func TestAccReport_Count_Omitted(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportCountOmitted(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.count_test",
						tfjsonpath.New("config").AtMapKey("count"),
						knownvalue.Null()),
				},
			},
			// Drift check.
			{
				Config: testAccReportCountOmitted(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccReport_Count_InvalidAggregation verifies the cross-field validator rejects
// count when aggregation is not "count".
func TestAccReport_Count_InvalidAggregation(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportCountInvalidAggregation(n),
				ExpectError: regexp.MustCompile(`Invalid Count Configuration`),
			},
		},
	})
}

func testAccReportCount(i int, id, ctype string) string {
	return fmt.Sprintf(`
resource "doit_report" "count_test" {
    name = "test-count-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        aggregation    = "count"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        count = {
            id   = %q
            type = %q
        }
    }
}
`, i, id, ctype)
}

func testAccReportCountOmitted(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "count_test" {
    name = "test-count-%d"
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

func testAccReportCountInvalidAggregation(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "count_invalid" {
    name = "test-count-invalid-%d"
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
        count = {
            id   = "service_description"
            type = "fixed"
        }
    }
}
`, i)
}

// TestAccReport_Count_NoAggregation verifies that count with an omitted aggregation
// is rejected at plan time. The API does not default aggregation to "count" when
// omitted (verified: it returns 400 "count field is only valid when aggregation is
// 'count'"), so the validator must catch this before apply.
func TestAccReport_Count_NoAggregation(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportCountNoAggregation(n),
				ExpectError: regexp.MustCompile(`Invalid Count Configuration`),
			},
		},
	})
}

func testAccReportCountNoAggregation(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "count_noagg" {
    name = "test-count-noagg-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        count = {
            id   = "service_description"
            type = "fixed"
        }
    }
}
`, i)
}

// TestAccReport_Count_ClearedInPlace verifies that removing count from config
// (while switching aggregation away from "count") clears count in place via
// PATCH null (Category A: useNullForCount + SetNull()), and that count can be
// re-added in place without replacement or drift.
func TestAccReport_Count_ClearedInPlace(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with count (aggregation = "count").
			{
				Config: testAccReportCount(n, "service_description", "fixed"),
			},
			// Step 2: Remove count and switch aggregation to "total": cleared in place.
			{
				Config: testAccReportCountOmitted(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.count_test",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.count_test",
						tfjsonpath.New("config").AtMapKey("count"),
						knownvalue.Null()),
				},
			},
			// Step 3: Drift check after clearing.
			{
				Config: testAccReportCountOmitted(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: Re-add count and switch aggregation back to "count" in place.
			{
				Config: testAccReportCount(n, "service_description", "fixed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.count_test",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.count_test",
						tfjsonpath.New("config").AtMapKey("count").AtMapKey("id"),
						knownvalue.StringExact("service_description")),
				},
			},
			// Step 5: Drift check after re-adding.
			{
				Config: testAccReportCount(n, "service_description", "fixed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 6: Keep count while omitting aggregation (aggregation = "count"
			// is preserved via Category B / UseStateForUnknown).
			{
				Config: testAccReportCountOmitAggregation(n, "service_description", "fixed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.count_test",
						tfjsonpath.New("config").AtMapKey("count").AtMapKey("id"),
						knownvalue.StringExact("service_description")),
					statecheck.ExpectKnownValue(
						"doit_report.count_test",
						tfjsonpath.New("config").AtMapKey("aggregation"),
						knownvalue.StringExact("count")),
				},
			},
		},
	})
}

func testAccReportCountOmitAggregation(i int, id, ctype string) string {
	return fmt.Sprintf(`
resource "doit_report" "count_test" {
    name = "test-count-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
        count = {
            id   = %q
            type = %q
        }
    }
}
`, i, id, ctype)
}

// TestAccReport_Count_RequiredWhenAggregationCount verifies that aggregation =
// "count" without a count block is rejected at plan time (the API has no default
// counted field and returns a 400 otherwise).
func TestAccReport_Count_RequiredWhenAggregationCount(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportCountAggNoBlock(n),
				ExpectError: regexp.MustCompile(`Missing Count Configuration`),
			},
		},
	})
}

func testAccReportCountAggNoBlock(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "count_aggnoblock" {
    name = "test-count-aggnoblock-%d"
    config = {
        metrics = [{
            type  = "basic"
            value = "cost"
        }]
        aggregation    = "count"
        time_interval  = "month"
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}
