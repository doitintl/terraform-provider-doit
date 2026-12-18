package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccReport_WithEmptyLists tests that explicitly setting list fields to [] works correctly.
// Tests the provider fix: API returns null for empty lists, but provider normalizes to [].
func TestAccReport_WithEmptyLists(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithEmptyLists(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_report.this", tfjsonpath.New("config").AtMapKey("splits"), testAccEmptyList),
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("dimensions"),
						knownvalue.ListExact([]knownvalue.Check{})), // Empty list
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{})), // Empty list
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("group"),
						knownvalue.ListExact([]knownvalue.Check{})), // Empty list
				},
			},
			// Step 2: Re-apply same config - verify no drift.
			// If toExternalConfig returns null instead of [] for these lists,
			// Terraform will see config ([]) ≠ state (null) and produce a non-empty plan.
			{
				Config: testAccReportWithEmptyLists(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithEmptyLists(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
  name = "test-empty-lists-%d"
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
    splits         = []
    dimensions     = []
    filters        = []
    group          = []
  }
}
`, i)
}

// TestAccReport_WithoutDataSource verifies that the API accepts report creation
// without the data_source field. In v0.26.0 the field didn't exist in the provider
// at all (never sent to the API). The OpenAPI spec marks it as optional.
// This test confirms no regression when omitting data_source.
func TestAccReport_WithoutDataSource(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithoutDataSource(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.no_datasource",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.no_datasource",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-no-ds-%d", n))),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportWithoutDataSource(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithoutDataSource(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "no_datasource" {
    name = "test-no-ds-%d"
    description = "Report without data_source to verify it is truly optional"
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
    }
}
`, i)
}

// TestAccReport_DataSource tests that non-default dataSource values
// (specifically billing-datahub) work correctly after fixing the enum
// mismatch between the OpenAPI spec and actual API.
// See: https://github.com/doitintl/terraform-provider-doit/issues/74
func TestAccReport_DataSource(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with billing-datahub data source
			{
				Config: testAccReportDataSource(n, "billing-datahub"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.datasource_test",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.datasource_test",
						tfjsonpath.New("config").AtMapKey("data_source"),
						knownvalue.StringExact("billing-datahub")),
				},
			},
			// Step 2: Update to bqlens data source
			{
				Config: testAccReportDataSource(n, "bqlens"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.datasource_test",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.datasource_test",
						tfjsonpath.New("config").AtMapKey("data_source"),
						knownvalue.StringExact("bqlens")),
				},
			},
			// Step 3: Verify no drift on re-apply
			{
				Config: testAccReportDataSource(n, "bqlens"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportDataSource(i int, dataSource string) string {
	return fmt.Sprintf(`
resource "doit_report" "datasource_test" {
    name = "test-datasource-%d"
    description = "Report testing dataSource enum values"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation    = "total"
        time_interval  = "month"
        data_source    = "%s"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i, dataSource)
}

// TestAccReport_WithOmittedLabels tests that omitting the labels attribute
// results in an empty list in state with no drift on re-apply.
func TestAccReport_WithOmittedLabels(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithOmittedLabels(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("labels"),
						knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportWithOmittedLabels(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithOmittedLabels(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
  name   = "test-omitted-labels-%d"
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

// TestAccReport_WithLabels tests that labels can be assigned to reports,
// verified uniquely, updated, and removed (set to []).
func TestAccReport_WithLabels(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create report with one label
			{
				Config: testAccReportWithLabel(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("labels"),
						knownvalue.ListSizeExact(1)),
				},
			},
			// Step 2: Verify no drift on re-apply
			{
				Config: testAccReportWithLabel(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Remove labels (set to [])
			{
				Config: testAccReportWithNoLabels(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("labels"),
						knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Step 4: Verify no drift after removing labels
			{
				Config: testAccReportWithNoLabels(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithLabel(i int) string {
	return fmt.Sprintf(`
resource "doit_label" "test" {
  name  = "test-report-label-%d"
  color = "blue"
}

resource "doit_report" "this" {
  name   = "test-labels-%d"
  labels = [doit_label.test.id]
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
`, i, i)
}

func testAccReportWithNoLabels(i int) string {
	return fmt.Sprintf(`
resource "doit_label" "test" {
  name  = "test-report-label-%d"
  color = "blue"
}

resource "doit_report" "this" {
  name   = "test-labels-%d"
  labels = []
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
`, i, i)
}

// TestAccReport_DriftDetection_CustomerPattern tests for drift using the
// customer's exact pattern from ticket 300568: uses metrics (plural list)
// instead of metric (singular), and does NOT set custom_time_range, metric,
// or secondary_time_range. These are the attributes the customer had to add
// ignore_changes blocks for.
func TestAccReport_DriftDetection_CustomerPattern(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportCustomerPattern(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.drift_test",
							plancheck.ResourceActionCreate,
						),
					},
				},
			},
			// Drift detection: re-apply same config, expect no changes.
			// This catches drift from API-computed fields like custom_time_range,
			// metric (singular), and secondary_time_range being returned by the
			// API even when the user didn't set them.
			{
				Config: testAccReportCustomerPattern(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportCustomerPattern(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "drift_test" {
    name        = "test-drift-customer-pattern-%d"
    description = "Mirrors customer pattern: uses metrics (plural) and omits optional computed fields"
    config = {
        # Uses metrics (plural list) — NOT metric (singular)
        metrics = [{
            type  = "extended"
            value = "amortized_cost"
        }]
        include_promotional_credits = false
        advanced_analysis = {
            trending_up   = false
            trending_down = false
            not_trending  = false
        }
        aggregation    = "total"
        time_interval  = "month"
        # Intentionally NOT setting: custom_time_range, metric, secondary_time_range
        # These are the attributes the customer had to add ignore_changes for
        data_source    = "billing"
        display_values = "actuals_only"
        layout         = "table"
        currency       = "USD"
    }
}
`, i)
}

// TestAccReport_FolderId verifies that reports can be created inside a folder,
// the folder_id is persisted in state, the report can be moved to root, and
// that re-applying produces no drift.
func TestAccReport_FolderId(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create report inside a folder
			{
				Config: testAccReportInFolder(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.folder_test",
							plancheck.ResourceActionCreate,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"doit_report.folder_test", "folder_id",
						"doit_folder.test", "id"),
				),
			},
			// Step 2: Drift check — re-apply same config, expect no changes
			{
				Config: testAccReportInFolder(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Move report to root (folder_id = "root")
			{
				Config: testAccReportInRoot(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.folder_test",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.folder_test",
						tfjsonpath.New("folder_id"),
						knownvalue.StringExact("root")),
				},
			},
			// Step 4: Drift check after move
			{
				Config: testAccReportInRoot(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportInFolder(i int) string {
	return fmt.Sprintf(`
resource "doit_folder" "test" {
    name = "tf-acc-report-folder-%d"
}

resource "doit_report" "folder_test" {
    name      = "test-in-folder-%d"
    folder_id = doit_folder.test.id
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
`, i, i)
}

func testAccReportInRoot(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "folder_test" {
    name      = "test-in-folder-%d"
    folder_id = "root"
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

// TestAccReport_ClearDescription tests that setting a description and then
// removing it from config results in no drift. Validates the
// useEmptyForUnknownWhenConfigNull() plan modifier for issue #233.
func TestAccReport_ClearDescription(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with description set.
			{
				Config: testAccReportWithDescription(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("description"),
						knownvalue.StringExact("initial description")),
				},
			},
			// Step 2: Drift check.
			{
				Config: testAccReportWithDescription(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear description by omitting from config.
			{
				Config: testAccReportClearedDescription(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			// Step 4: Drift check — cleared description should produce no drift.
			{
				Config: testAccReportClearedDescription(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithDescription(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name        = "test-minimal-%d"
    description = "initial description"
    labels      = []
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

// testAccReportClearedDescription is the same as testAccReportWithDescription but
// without the description field. All other fields remain identical to isolate the
// clearing behavior to just description.
func testAccReportClearedDescription(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name   = "test-minimal-%d"
    labels = []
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

// -----------------------------------------------------------------------------
// clearableattr (issue #233 & CMP-48763): removal behavior for the nested
// Optional+Computed objects the linter flags in config.
//
// Cleared in place via explicit JSON null (Category A — null-preserving plan
// modifier + nullable.Nullable[T].SetNull() in toExternalConfig):
//   - count, custom_time_range, limit_by_change, metric_filter
//   - forecast_settings (via useNullOrDefaultForForecastSettings)
//
// Silently preserved (Category B behavior — removal is idempotent, the prior value
// sticks with no drift and no error; left as-is, forcing a replace would be
// gratuitously destructive):
//   - advanced_analysis, display_settings, time_range, secondary_time_range
//   - metric (deprecated): mirrors metrics[0] rather than clearing
//   - forecast_settings.future/historical_custom_date_range: retained when dropped
//     while keeping forecast_settings (they only clear when time_intervals are
//     supplied instead, via the API's server-side mutual exclusion — see
//     TestAccReport_ForecastSettings_Lifecycle)
// -----------------------------------------------------------------------------

// TestAccReport_AdvancedAnalysis_NotClearable proves config.advanced_analysis
// cannot be cleared: removing it is silently preserved (idempotent, no drift) —
// the prior value sticks in state.
func TestAccReport_AdvancedAnalysis_NotClearable(t *testing.T) {
	n := acctest.RandInt()

	present := statecheck.ExpectKnownValue(
		"doit_report.aa_clear",
		tfjsonpath.New("config").AtMapKey("advanced_analysis").AtMapKey("trending_up"),
		knownvalue.Bool(true))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create WITH advanced_analysis.
			{
				Config:            testAccReportWithAdvancedAnalysis(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 2: omit advanced_analysis. The API silently preserves it, so the
			// removal applies idempotently (no error) and the value stays in state.
			{
				Config:            testAccReportAdvancedAnalysisCleared(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 3: drift check — the retained value produces no diff, confirming
			// removal is silently ignored rather than causing a permadiff.
			{
				Config: testAccReportAdvancedAnalysisCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithAdvancedAnalysis(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "aa_clear" {
    name = "test-aa-clear-%d"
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
        advanced_analysis = {
            trending_up   = true
            trending_down = true
            not_trending  = true
            forecast      = false
        }
    }
}
`, i)
}

func testAccReportAdvancedAnalysisCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "aa_clear" {
    name = "test-aa-clear-%d"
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

// TestAccReport_Config_NotClearable proves the top-level config wrapper cannot be
// cleared: removing the entire config block is silently preserved (idempotent, no
// drift) — the API PATCH-merge keeps the stored config and Terraform copies the
// prior state. This documents the Category B classification of the top-level
// config object (clearableattr issue #233).
func TestAccReport_Config_NotClearable(t *testing.T) {
	n := acctest.RandInt()

	present := statecheck.ExpectKnownValue(
		"doit_report.cfg_clear",
		tfjsonpath.New("config").AtMapKey("aggregation"),
		knownvalue.StringExact("total"))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create WITH config.
			{
				Config:            testAccReportWithConfigForClear(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 2: omit the entire config block. The API silently preserves it, so
			// the removal applies idempotently (no error) and config stays in state.
			{
				Config:            testAccReportConfigCleared(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 3: drift check — the retained config produces no diff, confirming
			// removal is silently ignored rather than causing a permadiff.
			{
				Config: testAccReportConfigCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithConfigForClear(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "cfg_clear" {
    name = "test-cfg-clear-%d"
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

func testAccReportConfigCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "cfg_clear" {
    name = "test-cfg-clear-%d"
}
`, i)
}
