package provider_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccReport(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReport(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
			},
			// Drift detection: re-apply same config, expect no changes.
			{
				Config: testAccReport(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				Config: testAccReportUpdate(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("description"),
						knownvalue.StringExact("test report updated")),
				},
			},
		},
	})
}

func TestAccReport_Minimal(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportMinimal(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-minimal-%d", n))),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportMinimal(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccReport_OmittedOptionalComputed verifies that omitting all Optional+Computed
// fields doesn't cause drift. This is the core plan-first validation: Unknown fields
// must resolve correctly on Create and match what Read returns on refresh.
func TestAccReport_OmittedOptionalComputed(t *testing.T) {
	n := acctest.RandInt()

	// Shared state checks for omitted list fields — they should resolve to empty lists
	// or API-defaulted lists, not null. The useNullForUnknownListWhenConfigNull modifier
	// plans [] (not null) when config is omitted, so the overlay and Read paths stay simple.
	// Note: dimensions and metrics are API-defaulted (the API populates defaults when
	// omitted), so we don't assert their exact size — just that they exist (not null).
	listSizeChecks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(
			"doit_report.this",
			tfjsonpath.New("labels"),
			knownvalue.ListSizeExact(0)),
		statecheck.ExpectKnownValue(
			"doit_report.this",
			tfjsonpath.New("config").AtMapKey("filters"),
			knownvalue.ListSizeExact(0)),
		statecheck.ExpectKnownValue(
			"doit_report.this",
			tfjsonpath.New("config").AtMapKey("group"),
			knownvalue.ListSizeExact(0)),
		statecheck.ExpectKnownValue(
			"doit_report.this",
			tfjsonpath.New("config").AtMapKey("splits"),
			knownvalue.ListSizeExact(0)),
		// dimensions and metrics are API-defaulted — assert they are known (not null)
		// without asserting exact size since the API populates defaults when omitted.
		statecheck.ExpectKnownValue(
			"doit_report.this",
			tfjsonpath.New("config").AtMapKey("dimensions"),
			knownvalue.NotNull()),
		statecheck.ExpectKnownValue(
			"doit_report.this",
			tfjsonpath.New("config").AtMapKey("metrics"),
			knownvalue.NotNull()),
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            testAccReportMinimal(n),
				ConfigStateChecks: listSizeChecks,
			},
			// Verify no drift on re-apply
			{
				Config:            testAccReportMinimal(n),
				ConfigStateChecks: listSizeChecks,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccReport_Import(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportMinimal(n),
			},
			{
				ResourceName:      "doit_report.this",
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
				ResourceName:    "doit_report.this",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

func TestAccReport_Attributions(t *testing.T) {
	attrID := os.Getenv("TEST_ATTRIBUTION")
	groupID := os.Getenv("TEST_ATTRIBUTION_GROUP")
	if attrID == "" || groupID == "" {
		t.Skip("TEST_ATTRIBUTION and TEST_ATTRIBUTION_GROUP must be set for this test")
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 testAccPreCheckFunc(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		Steps: []resource.TestStep{
			{
				Config: testAccReportAttributions(attrID, groupID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_report.this", "config.filters.#", "1"),
					resource.TestCheckResourceAttr("doit_report.this", "config.filters.0.id", "attribution"),
					// Check logic ensures values contains the ID
					resource.TestCheckResourceAttr("doit_report.this", "config.filters.0.values.0", attrID),
					resource.TestCheckResourceAttr("doit_report.this", "config.group.#", "2"),
					resource.TestCheckResourceAttr("doit_report.this", "config.group.0.type", "attribution_group"),
					resource.TestCheckResourceAttr("doit_report.this", "config.group.0.id", groupID),
				),
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportAttributions(attrID, groupID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportAttributions(attrID, groupID string) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
  name        = "test_report_attributions"
  description = "test_report_attributions"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation   = "total"
    time_interval = "month"
    filters = [
      {
        inverse = false
        id      = "attribution"
        type    = "attribution"
        values = [
          "%s"
        ]
        mode = "is"
      }
    ]
    group = [
      {
        id   = "%s"
        type = "attribution_group"
      },
      {
        id   = "cloud_provider"
        type = "fixed"
      }
    ]
    data_source    = "billing"
    display_values = "actuals_only"
    currency       = "USD"
    layout         = "table"
  }
}
`, attrID, groupID)
}

// TestAccReport_AliasTypes verifies that using the new alias type names
// ("allocation" for "attribution_group", "allocation_rule" for "attribution")
// round-trips correctly without causing drift. The API returns canonical names
// but our normalizer preserves the user's alias choice in state.
func TestAccReport_AliasTypes(t *testing.T) {
	attrID := os.Getenv("TEST_ATTRIBUTION")
	groupID := os.Getenv("TEST_ATTRIBUTION_GROUP")
	if attrID == "" || groupID == "" {
		t.Skip("TEST_ATTRIBUTION and TEST_ATTRIBUTION_GROUP must be set for this test")
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 testAccPreCheckFunc(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		Steps: []resource.TestStep{
			{
				Config: testAccReportAliasTypes(attrID, groupID),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Verify alias types and ids are preserved in state
					resource.TestCheckResourceAttr("doit_report.alias_test", "config.filters.0.type", "allocation_rule"),
					resource.TestCheckResourceAttr("doit_report.alias_test", "config.filters.0.id", "allocation_rule"),
					resource.TestCheckResourceAttr("doit_report.alias_test", "config.group.0.type", "allocation"),
					resource.TestCheckResourceAttr("doit_report.alias_test", "config.group.0.id", groupID),
				),
			},
			// Verify no drift on re-apply - this is the critical test:
			// API returns "attribution"/"attribution_group" but normalizer
			// preserves user's "allocation_rule"/"allocation".
			{
				Config: testAccReportAliasTypes(attrID, groupID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportAliasTypes(attrID, groupID string) string {
	return fmt.Sprintf(`
resource "doit_report" "alias_test" {
  name        = "test_report_alias_types"
  description = "Test report using alias dimension types"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation   = "total"
    time_interval = "month"
    filters = [
      {
        inverse = false
        id      = "allocation_rule"
        type    = "allocation_rule"
        values = [
          "%s"
        ]
        mode = "is"
      }
    ]
    group = [
      {
        id   = "%s"
        type = "allocation"
      },
      {
        id   = "cloud_provider"
        type = "fixed"
      }
    ]
    data_source    = "billing"
    display_values = "actuals_only"
    currency       = "USD"
    layout         = "table"
  }
}
`, attrID, groupID)
}

func testAccReportMinimal(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-minimal-%d"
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

func TestAccReport_Full(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportFull(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-full-%d", n))),
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("custom_time_range").AtMapKey("from"),
						knownvalue.StringExact("2024-01-01T00:00:00Z")),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportFull(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportFull(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-full-%d"
	description = "Full report with splits and custom time"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		custom_time_range = {
		  from = "2024-01-01T00:00:00Z"
		  to   = "2024-02-01T00:00:00Z"
		}
		time_range = {
			mode = "custom"
		}
		advanced_analysis = {
		  trending_up   = true
		  trending_down = true
		  not_trending  = true
		  forecast      = true
		}

		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

func testAccReport(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-%d"
	description = "test report"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		metric_filter = {
			metric = {
				type = "basic"
				value = "cost"
			}
			operator = "nb"
			values = [-0.01, 0.01]
		}
		include_promotional_credits = false
		include_subtotals = false
		advanced_analysis = {
		  trending_up   = false
		  trending_down = false
		  not_trending  = false
		  forecast      = false
		}
		aggregation   = "total"
		time_interval = "month"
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
		time_range = {
		  mode            = "last"
		  amount          = 6
		  include_current = true
		  unit            = "month"
		}
		filters = [
		  {
			id      = "cloud_provider"
			type    = "fixed"
			inverse = false
			values = [
			  "google-cloud"
			]
			mode = "is"
		  },
		  {
			id = "service_description"
			type = "fixed"
			inverse = false
			values = ["Kubernetes Engine"]
			mode = "is"
		  }
		]
		group = [
		  {
			id   = "sku_description"
			type = "fixed"
			limit = {
				value = 15
				sort = "desc"
				metric = {
					type = "basic"
					value = "cost"
				}
			}
		  },
		  {
			id   = "region"
			type = "fixed"
		  }
		]
		layout         = "stacked_column_chart"
		display_values = "actuals_only"
		currency       = "USD"
		sort_groups    = "asc"
		sort_dimensions = "a_to_z"
		data_source    = "billing"
	  }
}

`, i)
}

func testAccReportUpdate(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-%d"
	description = "test report updated"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		metric_filter = {
			metric = {
				type = "basic"
				value = "cost"
			}
			operator = "nb"
			values = [-0.01, 0.01]
		}
		include_promotional_credits = false
		include_subtotals = false
		advanced_analysis = {
		  trending_up   = false
		  trending_down = false
		  not_trending  = false
		  forecast      = false
		}
		aggregation   = "total"
		time_interval = "month"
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
		time_range = {
		  mode            = "last"
		  amount          = 12
		  include_current = true
		  unit            = "month"
		}
		filters = [
		  {
			id      = "cloud_provider"
			type    = "fixed"
			inverse = false
			values = [
			  "google-cloud"
			]
			mode = "is"
		  },
		  {
			id = "service_description"
			type = "fixed"
			inverse = false
			values = ["Kubernetes Engine"]
			mode = "is"
		  }
		]
		group = [
		  {
			id   = "sku_description"
			type = "fixed"
			limit = {
				value = 15
				sort = "desc"
				metric = {
					type = "basic"
					value = "cost"
				}
			}
		  },
		  {
			id   = "region"
			type = "fixed"
		  }
		]
		layout         = "stacked_column_chart"
		display_values = "actuals_only"
		currency       = "USD"
		sort_groups    = "asc"
		sort_dimensions = "a_to_z"
		data_source    = "billing"
	  }
}
`, i)
}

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

// TestAccReport_WithSplits tests reports with splits configuration.
// Splits allow redistributing costs from one attribution to multiple targets.
//
// To run this test:
// 1. Set TEST_ATTRIBUTION_GROUP to an attribution group ID
// 2. Set TEST_ATTRIBUTION to an attribution ID that is a member of that group.
// TestAccReport_WithSplits covers splits in the legacy spelling
// ("attribution_group" / "attribution"): no drift, and an import reads them
// in the current spelling, which configuration generated from it uses.
func TestAccReport_WithSplits(t *testing.T) {
	n := acctest.RandInt()
	attrID := os.Getenv("TEST_ATTRIBUTION")
	attrGroupID := os.Getenv("TEST_ATTRIBUTION_GROUP")
	if attrID == "" || attrGroupID == "" {
		t.Skip("TEST_ATTRIBUTION and TEST_ATTRIBUTION_GROUP must be set for this test")
	}
	config := testAccReportWithSplits(n, attrID, attrGroupID, "attribution_group", "attribution")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("doit_report.splits", "id"),
					resource.TestCheckResourceAttr("doit_report.splits", "config.layout", "table"),
				),
				ConfigStateChecks: testAccReportSplitSpellingChecks(attrID, attrGroupID, "attribution_group", "attribution"),
			},
			// Verify no drift on re-apply
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Import has no prior state: the legacy types are read in the
			// current spelling, so they differ from this configuration by
			// design and are checked separately.
			{
				ResourceName:      "doit_report.splits",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"config.group.0.type",
					"config.splits.0.type",
					"config.splits.0.origin.type",
				},
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected 1 imported instance, got %d", len(states))
					}
					for attribute, want := range map[string]string{
						"config.group.0.type":         "allocation",
						"config.group.0.id":           attrGroupID,
						"config.splits.0.type":        "allocation",
						"config.splits.0.id":          attrGroupID,
						"config.splits.0.origin.type": "allocation_rule",
						"config.splits.0.origin.id":   attrID,
					} {
						if got := states[0].Attributes[attribute]; got != want {
							return fmt.Errorf("imported %s = %q, want %q", attribute, got, want)
						}
					}
					return nil
				},
			},
			{
				ResourceName:    "doit_report.splits",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// TestAccReport_SplitsAliasTypes covers splits in the current spelling
// ("allocation" / "allocation_rule"), which the API accepts since
// doiteng/omni#74645 and returns in the legacy spelling: the configured
// spelling stays in state, there is no drift, and an import matches the
// configuration exactly.
func TestAccReport_SplitsAliasTypes(t *testing.T) {
	n := acctest.RandInt()
	attrID := os.Getenv("TEST_ATTRIBUTION")
	attrGroupID := os.Getenv("TEST_ATTRIBUTION_GROUP")
	if attrID == "" || attrGroupID == "" {
		t.Skip("TEST_ATTRIBUTION and TEST_ATTRIBUTION_GROUP must be set for this test")
	}
	config := testAccReportWithSplits(n, attrID, attrGroupID, "allocation", "allocation_rule")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            config,
				ConfigStateChecks: testAccReportSplitSpellingChecks(attrID, attrGroupID, "allocation", "allocation_rule"),
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				ResourceName:      "doit_report.splits",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:    "doit_report.splits",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// testAccReportSplitSpellingChecks asserts the group and split types in the
// configured spelling.
func testAccReportSplitSpellingChecks(attrID, attrGroupID, groupType, ruleType string) []statecheck.StateCheck {
	config := tfjsonpath.New("config")
	return []statecheck.StateCheck{
		statecheck.ExpectKnownValue("doit_report.splits", config.AtMapKey("group"), knownvalue.ListExact([]knownvalue.Check{
			knownvalue.ObjectPartial(map[string]knownvalue.Check{
				"id":   knownvalue.StringExact(attrGroupID),
				"type": knownvalue.StringExact(groupType),
			}),
		})),
		statecheck.ExpectKnownValue("doit_report.splits", config.AtMapKey("splits"), knownvalue.ListExact([]knownvalue.Check{
			knownvalue.ObjectPartial(map[string]knownvalue.Check{
				"id":   knownvalue.StringExact(attrGroupID),
				"type": knownvalue.StringExact(groupType),
				"origin": knownvalue.ObjectExact(map[string]knownvalue.Check{
					"id":   knownvalue.StringExact(attrID),
					"type": knownvalue.StringExact(ruleType),
				}),
				"targets": knownvalue.ListExact([]knownvalue.Check{}),
			}),
		})),
	}
}

func testAccReportWithSplits(i int, attrID, attrGroupID, groupType, ruleType string) string {
	return fmt.Sprintf(`
resource "doit_report" "splits" {
    name = "test-splits-%[1]d"
    description = "Report with splits configuration"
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
        # group must include the attribution group used in splits
        group = [
            {
                id   = "%[2]s"
                type = "%[4]s"
            }
        ]
        splits = [
            {
                id   = "%[2]s"
                type = "%[4]s"
                mode = "even"
                include_origin = true
                origin = {
                    id   = "%[3]s"
                    type = "%[5]s"
                }
                targets = []
            }
        ]
    }
}
`, i, attrGroupID, attrID, groupType, ruleType)
}

// TestAccReport_WithSplitTargets tests reports with populated splits[].targets.
// This verifies that explicit targets within a split are correctly sent to the API,
// returned in the config, and cause no drift on subsequent plans.
// Uses a fixed-dimension split (cloud_provider) with custom mode to avoid
// attribution-specific constraints around origin/target uniqueness.
func TestAccReport_WithSplitTargets(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithSplitTargets(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.split_targets",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.split_targets",
						tfjsonpath.New("config").AtMapKey("splits").AtSliceIndex(0).AtMapKey("targets"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectExact(map[string]knownvalue.Check{
								"id":    knownvalue.StringExact("amazon-web-services"),
								"type":  knownvalue.StringExact("fixed"),
								"value": knownvalue.Float64Exact(1.0),
							}),
						})),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportWithSplitTargets(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithSplitTargets(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "split_targets" {
    name = "test-split-targets-%d"
    description = "Report with populated split targets"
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
        group = [
            {
                id   = "cloud_provider"
                type = "fixed"
            }
        ]
        splits = [
            {
                id   = "cloud_provider"
                type = "fixed"
                mode = "custom"
                include_origin = true
                origin = {
                    id   = "google-cloud"
                    type = "fixed"
                }
                targets = [
                    {
                        id    = "amazon-web-services"
                        type  = "fixed"
                        value = 1.0
                    }
                ]
            }
        ]
    }
}
`, i)
}

// TestAccReport_Disappears verifies that Terraform correctly handles
// resources that are deleted outside of Terraform (externally deleted).
// This tests the Read method's 404 handling and RemoveResource call.
func TestAccReport_Disappears(t *testing.T) {
	n := acctest.RandInt()
	var resourceId string

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create the resource and capture ID
			{
				Config: testAccReportMinimal(n),
				Check: resource.ComposeTestCheckFunc(
					// Capture the resource ID for later deletion
					resource.TestCheckResourceAttrWith("doit_report.this", "id", func(value string) error {
						if value == "" {
							return fmt.Errorf("resource ID is empty")
						}
						resourceId = value
						return nil
					}),
				),
			},
			// Step 2: Delete the resource via API, then verify Terraform detects the drift
			{
				PreConfig: func() {
					client := getAPIClient(t)
					resp, err := client.DeleteReportWithResponse(t.Context(), resourceId)
					if err != nil {
						t.Fatalf("Failed to delete report via API: %v", err)
					}
					if resp.StatusCode() != 200 && resp.StatusCode() != 204 && resp.StatusCode() != 404 {
						t.Fatalf("Expected 200, 204, or 404 from API, got %d: %s", resp.StatusCode(), string(resp.Body))
					}
				},
				Config:             testAccReportMinimal(n),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true, // Should detect deletion and plan to recreate
			},
		},
	})
}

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
    dimensions     = []
    filters        = []
    group          = []
  }
}
`, i)
}

// TestAccReport_WithFilterEmptyValues tests that a filter with values = [] is handled
// correctly. This exercises the report filter value handling logic where types.ListNull
// was used for filter values when the API returned nil.
func TestAccReport_WithFilterEmptyValues(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithFilterEmptyValues(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.filter_empty_values",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListSizeExact(1)),
				},
			},
			// Step 2: Re-apply - verify no drift
			{
				Config: testAccReportWithFilterEmptyValues(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithFilterEmptyValues(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "filter_empty_values" {
  name = "test-filter-empty-values-%d"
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
    filters = [
      {
        id      = "cloud_provider"
        type    = "fixed"
        inverse = false
        values  = []
        mode    = "is"
      }
    ]
  }
}
`, i)
}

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

// TestAccReport_IncludeNull tests that the include_null property on report filters
// round-trips correctly without causing drift.
func TestAccReport_IncludeNull(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithIncludeNull(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("country"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								"values":       knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("BE")}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportWithIncludeNull(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithIncludeNull(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-include-null-%d"
	description = "Report testing include_null filter property"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		filters = [
		  {
			id           = "country"
			type         = "fixed"
			inverse      = false
			include_null = true
			values       = ["BE"]
			mode         = "is"
		  }
		]
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_FilterValuesPreservedOnUpdate verifies that filter values survive
// a report update that modifies an unrelated field (labels). This reproduces the
// scenario where the API's ToFilter() normalization dropped filter values during
// an update, causing "element 0 has vanished" errors.
// See: https://github.com/doitintl/df-dci-automations/actions/runs/23549764622
func TestAccReport_FilterValuesPreservedOnUpdate(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create a report with filters and no labels
			{
				Config: testAccReportFilterValuesStep1(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.filter_update",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.filter_update",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("service_description"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								"values":       knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("Compute Engine")}),
							}),
						}),
					),
				},
			},
			// Step 2: Verify no drift before update
			{
				Config: testAccReportFilterValuesStep1(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Update by adding a label — filter values must survive
			{
				Config: testAccReportFilterValuesStep2(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.filter_update",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					// Verify labels were added
					statecheck.ExpectKnownValue(
						"doit_report.filter_update",
						tfjsonpath.New("labels"),
						knownvalue.ListSizeExact(1)),
					// Verify filter values survived the update
					statecheck.ExpectKnownValue(
						"doit_report.filter_update",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("service_description"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								"values":       knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("Compute Engine")}),
							}),
						}),
					),
				},
			},
			// Step 4: Verify no drift after update
			{
				Config: testAccReportFilterValuesStep2(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccReport_CaseInsensitive tests that the case_insensitive property on report filters
// round-trips correctly without causing drift. Uses mode="contains" with a lowercase
// value to exercise the case-insensitive matching path.
func TestAccReport_CaseInsensitive(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithCaseInsensitive(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":             knownvalue.StringExact("fixed"),
								"id":               knownvalue.StringExact("country"),
								"mode":             knownvalue.StringExact("contains"),
								"case_insensitive": knownvalue.Bool(true),
								"values":           knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("be")}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportWithCaseInsensitive(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// Step 1: Report with filter, no labels.
func testAccReportFilterValuesStep1(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "filter_update" {
    name = "test-filter-update-%d"
    description = "Report testing filter values survive update"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id           = "service_description"
            type         = "fixed"
            include_null = true
            values       = ["Compute Engine"]
            mode         = "is"
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

// Step 2: Same report but with a label added (triggers update).
func testAccReportFilterValuesStep2(i int) string {
	return fmt.Sprintf(`
resource "doit_label" "filter_test" {
  name  = "test-filter-update-label-%d"
  color = "blue"
}

resource "doit_report" "filter_update" {
    name = "test-filter-update-%d"
    description = "Report testing filter values survive update"
    labels = [doit_label.filter_test.id]
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id           = "service_description"
            type         = "fixed"
            include_null = true
            values       = ["Compute Engine"]
            mode         = "is"
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i, i)
}

func testAccReportWithCaseInsensitive(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-case-insensitive-%d"
	description = "Report testing case_insensitive filter property"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		filters = [
		  {
			id               = "country"
			type             = "fixed"
			inverse          = false
			case_insensitive = true
			values           = ["be"]
			mode             = "contains"
		  }
		]
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_FilterWithoutInverse verifies that a filter config omitting
// the optional `inverse` attribute creates successfully and produces no drift
// on re-apply. The `inverse` field uses ValueBoolPointer() so it is sent as
// nil (omitted via omitempty) when unset, matching alert/budget behaviour.
func TestAccReport_FilterWithoutInverse(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportFilterWithoutInverse(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.no_inverse",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.no_inverse",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":   knownvalue.StringExact("fixed"),
								"id":     knownvalue.StringExact("cloud_provider"),
								"mode":   knownvalue.StringExact("is"),
								"values": knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("google-cloud")}),
							}),
						}),
					),
				},
			},
			// Re-apply the same config and assert an empty plan,
			// confirming the omitted inverse field causes no state drift.
			{
				Config: testAccReportFilterWithoutInverse(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportFilterWithoutInverse(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "no_inverse" {
    name = "test-no-inverse-%d"
	description = "Report testing filter without inverse field set"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		filters = [
		  {
			id     = "cloud_provider"
			type   = "fixed"
			values = ["google-cloud"]
			mode   = "is"
		  }
		]
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_FilterValuesNAStripped reproduces the exact bug where using legacy
// "[... N/A]" filter values causes "Provider produced inconsistent result" errors.
// The DoIT API silently strips these values and converts them to includeNull: true.
// For example, sending values=["[Customer N/A]"] returns values=[] + includeNull=true.
// Without the defensive fix, the provider sees the values vanish and crashes.
// See: https://github.com/doitintl/df-dci-automations/actions/runs/23655331590
// See: https://doitintl.atlassian.net/browse/CMP-38116
func TestAccReport_FilterValuesNAStripped(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with [Customer N/A] — the API will strip this value
			// and return values=[] + includeNull=true. The provider must preserve
			// the user's configured values to avoid "element 0 has vanished".
			{
				Config: testAccReportFilterNAStrippedConfig(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.filter_na_stripped",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("[Customer N/A]"),
								}),
							}),
						}),
					),
				},
			},
			// Step 2: Verify no drift on re-plan — this is the critical check.
			// Without the fix, the provider would return values=[] from the API
			// response, causing Terraform to detect drift every time.
			{
				Config: testAccReportFilterNAStrippedConfig(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccReport_FilterValuesMixedWithNA covers the scenario where a filter
// contains BOTH a real value AND a legacy "[... N/A]" sentinel, e.g.:
//
//	values = ["Compute Engine", "[Service N/A]"]
//
// The API strips the sentinel and returns values=["Compute Engine"] + includeNull=true.
// Unlike the pure-NA case (where the API returns values=[] and the blunt fallback fires),
// here apiHasValues=true, and the provider must use include_null-based detection to
// restore the "[Service N/A]" sentinel so that state continues to match configuration
// and no perpetual drift is introduced.
// See: https://doitintl.atlassian.net/browse/CMP-38116
func TestAccReport_FilterValuesMixedWithNA(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with ["Compute Engine", "[Service N/A]"].
			// The API will return values=["Compute Engine"] + includeNull=true.
			// The provider must restore the "[Service N/A]" sentinel so that
			// the state matches the plan exactly.
			{
				Config: testAccReportFilterMixedNAConfig(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.filter_mixed_na",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"id":   knownvalue.StringExact("service_description"),
								"mode": knownvalue.StringExact("is"),
								// Both the real value and the sentinel must be present in state.
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("Compute Engine"),
									knownvalue.StringExact("[Service N/A]"),
								}),
							}),
						}),
					),
				},
			},
			// Step 2: Verify no drift on re-plan.
			// Without the smarter fix, the provider returns values=["Compute Engine"]
			// (API response, without the sentinel), causing perpetual drift.
			{
				Config: testAccReportFilterMixedNAConfig(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportFilterMixedNAConfig(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "filter_mixed_na" {
    name = "test-filter-mixed-na-%d"
    description = "Reproduces API-stripping of N/A sentinel when mixed with real values"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id      = "service_description"
            type    = "fixed"
            inverse = false
            values  = ["Compute Engine", "[Service N/A]"]
            mode    = "is"
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

func testAccReportFilterNAStrippedConfig(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "filter_na_stripped" {
    name = "test-filter-na-stripped-%d"
    description = "Reproduces API stripping N/A filter values"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id      = "csp_primary_domain"
            type    = "fixed"
            inverse = true
            values  = ["[Customer N/A]"]
            mode    = "is"
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

// TestAccReport_IncludeNullOnlyNoValues tests that a filter with include_null = true
// and NO values is accepted by the API and round-trips without drift.
//
// PR #51575 (fix(analytics): allow include_null and empty values public-api) is
// deployed and the report API accepts this configuration. This test verifies the
// full round-trip: the provider sends include_null=true with an empty values list,
// the API stores it, and the provider reads it back without drift.
//
// If this test fails with a provider inconsistency error, check that report.go
// correctly maps a nil/empty API values list to an empty Terraform list (not null)
// when includeNull=true is set in the filter.
func TestAccReport_IncludeNullOnlyNoValues(t *testing.T) {

	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportIncludeNullOnlyNoValues(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("service_description"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								// values must be empty — no sentinel needed
								"values": knownvalue.ListExact([]knownvalue.Check{}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccReportIncludeNullOnlyNoValues(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportIncludeNullOnlyNoValues(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name        = "test-report-include-null-only-%d"
    description = "Report testing include_null=true with no values (pending PR #51575)"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id           = "service_description"
            type         = "fixed"
            inverse      = false
            include_null = true
            values       = []
            mode         = "is"
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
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

// TestAccReport_DisplaySettings verifies that the display_settings block
// (including theme_id) round-trips without drift on create and update.
func TestAccReport_DisplaySettings(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with display_settings (default theme)
			{
				Config: testAccReportWithDisplaySettings(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.ds_test",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.ds_test",
						tfjsonpath.New("config").AtMapKey("display_settings").AtMapKey("axis_label_font_size"),
						knownvalue.StringExact("large")),
					statecheck.ExpectKnownValue(
						"doit_report.ds_test",
						tfjsonpath.New("config").AtMapKey("display_settings").AtMapKey("data_label_font_size"),
						knownvalue.StringExact("small")),
					statecheck.ExpectKnownValue(
						"doit_report.ds_test",
						tfjsonpath.New("config").AtMapKey("display_settings").AtMapKey("decimal_precision"),
						knownvalue.Int64Exact(2)),
					statecheck.ExpectKnownValue(
						"doit_report.ds_test",
						tfjsonpath.New("config").AtMapKey("display_settings").AtMapKey("number_scale"),
						knownvalue.StringExact("millions")),
					statecheck.ExpectKnownValue(
						"doit_report.ds_test",
						tfjsonpath.New("config").AtMapKey("display_settings").AtMapKey("theme_id"),
						knownvalue.StringExact("default")),
				},
			},
			// Step 2: Drift check
			{
				Config: testAccReportWithDisplaySettings(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithDisplaySettings(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "ds_test" {
    name        = "test-display-settings-%d"
    description = "Report testing display_settings block"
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
        display_settings = {
            axis_label_font_size = "large"
            data_label_font_size = "small"
            decimal_precision    = 2
            number_scale         = "millions"
        }
    }
}
`, i)
}

// TestAccReport_DisplaySettingsWithTheme verifies that a custom theme can be
// applied to a report via display_settings.theme_id and that the value
// round-trips without drift. Uses a custom_theme resource as the source.
func TestAccReport_DisplaySettingsWithTheme(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithTheme(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.themed",
							plancheck.ResourceActionCreate,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"doit_report.themed", "config.display_settings.theme_id",
						"doit_custom_theme.report_theme", "id"),
				),
			},
			// Drift check
			{
				Config: testAccReportWithTheme(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithTheme(i int) string {
	return fmt.Sprintf(`
resource "doit_custom_theme" "report_theme" {
  name          = "tf-acc-report-theme-%d"
  primary_color = "#FF5733"
  colors = {
    light = ["#FF5733", "#33FF57", "#3357FF"]
    dark  = ["#C70039", "#900C3F", "#581845"]
  }
}

resource "doit_report" "themed" {
    name        = "test-report-themed-%d"
    description = "Report with a custom theme applied"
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
        display_settings = {
            theme_id = doit_custom_theme.report_theme.id
        }
    }
}
`, i, i)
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

func TestAccReport_ClearFilterMode(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with mode explicitly set.
			{
				Config: testAccReportWithFilterMode(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.this",
						tfjsonpath.New("config").AtMapKey("filters"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":   knownvalue.StringExact("fixed"),
								"id":     knownvalue.StringExact("cloud_provider"),
								"mode":   knownvalue.StringExact("contains"),
								"values": knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("amazon")}),
							}),
						}),
					),
				},
			},
			// Step 2: Drift check.
			{
				Config: testAccReportWithFilterMode(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear mode by omitting it from config.
			{
				Config: testAccReportWithFilterModeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_report.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("doit_report.this", "config.filters.0.mode"),
				),
			},
			// Step 4: Drift check — cleared mode should produce no drift.
			{
				Config: testAccReportWithFilterModeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithFilterMode(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-clear-filter-mode-%d"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id      = "cloud_provider"
            type    = "fixed"
            inverse = false
            mode    = "contains"
            values  = ["amazon"]
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

func testAccReportWithFilterModeCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "this" {
    name = "test-clear-filter-mode-%d"
    config = {
        metrics = [{
          type  = "basic"
          value = "cost"
        }]
        aggregation   = "total"
        time_interval = "month"
        filters = [
          {
            id      = "cloud_provider"
            type    = "fixed"
            inverse = false
            values  = ["amazon"]
          }
        ]
        data_source    = "billing"
        display_values = "actuals_only"
        currency       = "USD"
        layout         = "table"
    }
}
`, i)
}

// =================================================================----------
// Forecast Settings Acceptance Tests
// =================================================================----------

// TestAccReport_ForecastSettings_Intervals tests forecast settings with intervals.
func TestAccReport_ForecastSettings_Intervals(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithForecastSettingsIntervals(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.forecast_intervals_test",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-forecast-intervals-%d", n))),
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("future_time_intervals"),
						knownvalue.Int64Exact(12)),
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("historical_time_intervals"),
						knownvalue.Int64Exact(12)),
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("mode"),
						knownvalue.StringExact("totals")),
				},
			},
			// Drift check: re-apply same config, expect no changes.
			{
				Config: testAccReportWithForecastSettingsIntervals(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithForecastSettingsIntervals(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "forecast_intervals_test" {
    name = "test-forecast-intervals-%d"
	description = "Report with forecast settings intervals"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		time_range = {
			mode = "last"
			unit = "month"
			value = 12
		}
		forecast_settings = {
			future_time_intervals = 12
			historical_time_intervals = 12
			mode = "totals"
		}
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_ForecastSettings_CustomRanges tests forecast settings with custom ranges and timezone offsets preservation.
func TestAccReport_ForecastSettings_CustomRanges(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithForecastSettingsCustomRanges(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_report.forecast_custom_test",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.forecast_custom_test",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-forecast-custom-%d", n))),
					// Verify original offset timezone strings are preserved perfectly
					statecheck.ExpectKnownValue(
						"doit_report.forecast_custom_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("future_custom_date_range").AtMapKey("from"),
						knownvalue.StringExact("2024-02-02T00:00:00+02:00")),
					statecheck.ExpectKnownValue(
						"doit_report.forecast_custom_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("future_custom_date_range").AtMapKey("to"),
						knownvalue.StringExact("2024-08-02T00:00:00+02:00")),
					statecheck.ExpectKnownValue(
						"doit_report.forecast_custom_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("historical_custom_date_range").AtMapKey("from"),
						knownvalue.StringExact("2023-01-01T00:00:00-05:00")),
					statecheck.ExpectKnownValue(
						"doit_report.forecast_custom_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("historical_custom_date_range").AtMapKey("to"),
						knownvalue.StringExact("2023-12-31T23:59:59-05:00")),
				},
			},
			// Drift check: re-apply same config, expect no changes.
			{
				Config: testAccReportWithForecastSettingsCustomRanges(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithForecastSettingsCustomRanges(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "forecast_custom_test" {
    name = "test-forecast-custom-%d"
	description = "Report with forecast settings custom date ranges"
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
			from = "2023-01-01T00:00:00-05:00"
			to   = "2023-12-31T23:59:59-05:00"
		}
		forecast_settings = {
			future_custom_date_range = {
				from = "2024-02-02T00:00:00+02:00"
				to   = "2024-08-02T00:00:00+02:00"
			}
			historical_custom_date_range = {
				from = "2023-01-01T00:00:00-05:00"
				to   = "2023-12-31T23:59:59-05:00"
			}
			mode = "totals"
		}
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_ForecastSettings_Lifecycle tests updating a forecast settings resource through its lifecycle (intervals -> custom -> intervals -> completely removed).
func TestAccReport_ForecastSettings_Lifecycle(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with intervals.
			{
				Config: testAccReportWithForecastSettingsIntervals(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("future_time_intervals"),
						knownvalue.Int64Exact(12)),
				},
			},
			// Drift check after Create.
			{
				Config: testAccReportWithForecastSettingsIntervals(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 2: Switch to custom date ranges.
			{
				Config: testAccReportWithForecastSettingsCustomRangesUpdate(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("future_custom_date_range").AtMapKey("from"),
						knownvalue.StringExact("2024-02-02T00:00:00+03:00")),
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("future_custom_date_range").AtMapKey("to"),
						knownvalue.StringExact("2024-08-02T00:00:00+03:00")),
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("historical_custom_date_range").AtMapKey("from"),
						knownvalue.StringExact("2023-01-01T00:00:00-08:00")),
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("historical_custom_date_range").AtMapKey("to"),
						knownvalue.StringExact("2023-12-31T23:59:59-08:00")),
				},
			},
			// Drift check after switching to custom.
			{
				Config: testAccReportWithForecastSettingsCustomRangesUpdate(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Switch back to intervals.
			{
				Config: testAccReportWithForecastSettingsIntervals(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("future_time_intervals"),
						knownvalue.Int64Exact(12)),
					// Switching back to intervals must clear the custom ranges; if retained
					// they would be sent to the API and take precedence over the intervals.
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("future_custom_date_range"),
						knownvalue.Null()),
					statecheck.ExpectKnownValue(
						"doit_report.forecast_intervals_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("historical_custom_date_range"),
						knownvalue.Null()),
				},
			},
			// Drift check after switching back to intervals.
			{
				Config: testAccReportWithForecastSettingsIntervals(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: Remove forecast_settings entirely.
			{
				Config: testAccReportWithForecastSettingsRemoved(n),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr("doit_report.forecast_intervals_test", "config.forecast_settings"),
				),
			},
			// Drift check after removal.
			{
				Config: testAccReportWithForecastSettingsRemoved(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithForecastSettingsCustomRangesUpdate(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "forecast_intervals_test" {
    name = "test-forecast-intervals-%d"
	description = "Report with forecast settings intervals updated to custom ranges"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		time_range = {
			mode = "last"
			unit = "month"
			value = 12
		}
		forecast_settings = {
			future_custom_date_range = {
				from = "2024-02-02T00:00:00+03:00"
				to   = "2024-08-02T00:00:00+03:00"
			}
			historical_custom_date_range = {
				from = "2023-01-01T00:00:00-08:00"
				to   = "2023-12-31T23:59:59-08:00"
			}
			mode = "totals"
		}
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

func testAccReportWithForecastSettingsRemoved(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "forecast_intervals_test" {
    name = "test-forecast-intervals-%d"
	description = "Report with forecast settings completely removed"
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
			from = "2023-01-01T00:00:00-05:00"
			to   = "2023-12-31T23:59:59-05:00"
		}
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_ForecastSettings_Invalid tests config validation for invalid forecast settings.
func TestAccReport_ForecastSettings_Invalid(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportWithForecastSettingsInvalidTimestamp(n),
				ExpectError: regexp.MustCompile(`Invalid RFC3339 Timestamp`),
			},
			{
				Config:      testAccReportWithForecastSettingsEmptyCustomDateRange(n),
				ExpectError: regexp.MustCompile(`Empty Future Custom Date Range`),
			},
		},
	})
}

func testAccReportWithForecastSettingsInvalidTimestamp(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "forecast_invalid" {
    name = "test-forecast-invalid-%d"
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
			from = "2023-01-01T00:00:00Z"
			to   = "2023-12-31T23:59:59Z"
		}
		forecast_settings = {
			future_custom_date_range = {
				from = "invalid-timestamp"
				to   = "2024-08-02T00:00:00Z"
			}
			historical_custom_date_range = {
				from = "2023-01-01T00:00:00Z"
				to   = "2023-12-31T23:59:59Z"
			}
			mode = "totals"
		}
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

func testAccReportWithForecastSettingsEmptyCustomDateRange(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "forecast_empty" {
    name = "test-forecast-empty-%d"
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
			from = "2023-01-01T00:00:00Z"
			to   = "2023-12-31T23:59:59Z"
		}
		forecast_settings = {
			future_custom_date_range = {}
			historical_custom_date_range = {
				from = "2023-01-01T00:00:00Z"
				to   = "2023-12-31T23:59:59Z"
			}
			mode = "totals"
		}
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_ForecastSettings_GroupingModeOnly tests that forecast_settings with mode = "grouping" only is preserved correctly.
func TestAccReport_ForecastSettings_GroupingModeOnly(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportWithForecastSettingsGroupingModeOnly(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.forecast_grouping_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("mode"),
						knownvalue.StringExact("grouping")),
				},
			},
			// Drift check.
			{
				Config: testAccReportWithForecastSettingsGroupingModeOnly(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportWithForecastSettingsGroupingModeOnly(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "forecast_grouping_test" {
    name = "test-forecast-grouping-%d"
	description = "Report with forecast settings grouping mode only"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		time_range = {
			mode = "last"
			unit = "month"
			value = 12
		}
		forecast_settings = {
			mode = "grouping"
		}
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

func TestAccReport_ForecastSettings_Conflict(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportWithForecastSettingsConflict(n),
				ExpectError: regexp.MustCompile(`Conflicting Forecast Configuration`),
			},
		},
	})
}

func testAccReportWithForecastSettingsConflict(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "forecast_conflict" {
    name = "test-forecast-conflict-%d"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		time_range = {
			mode = "last"
			unit = "month"
			value = 12
		}
		advanced_analysis = {
			forecast = false
		}
		forecast_settings = {
			future_time_intervals = 6
			mode = "totals"
		}
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

// TestAccReport_ForecastSettings_RetainedForecastFalse creates a non-forecast report
// (advanced_analysis set, forecast omitted so the API persists false), then adds
// forecast_settings while still omitting forecast. It verifies forecasting is enabled
// and the result is stable — no apply error and no drift.
func TestAccReport_ForecastSettings_RetainedForecastFalse(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: non-forecast report; forecast omitted from advanced_analysis.
			{
				Config: testAccReportRetainedForecastFalseNoSettings(n),
				ConfigStateChecks: []statecheck.StateCheck{
					// The API persists forecast=false for a non-forecast report; this is
					// what Optional+Computed then retains into the next plan.
					statecheck.ExpectKnownValue(
						"doit_report.retained_forecast_test",
						tfjsonpath.New("config").AtMapKey("advanced_analysis").AtMapKey("forecast"),
						knownvalue.Bool(false)),
				},
			},
			// Drift check after create.
			{
				Config: testAccReportRetainedForecastFalseNoSettings(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 2: add forecast_settings, still omitting forecast.
			{
				Config: testAccReportRetainedForecastFalseWithSettings(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_report.retained_forecast_test",
						tfjsonpath.New("config").AtMapKey("forecast_settings").AtMapKey("future_time_intervals"),
						knownvalue.Int64Exact(12)),
					// Adding forecast_settings enables forecasting: forecast resolves to true.
					statecheck.ExpectKnownValue(
						"doit_report.retained_forecast_test",
						tfjsonpath.New("config").AtMapKey("advanced_analysis").AtMapKey("forecast"),
						knownvalue.Bool(true)),
				},
			},
			// Drift check after adding settings.
			{
				Config: testAccReportRetainedForecastFalseWithSettings(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportRetainedForecastFalseNoSettings(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "retained_forecast_test" {
    name = "test-retained-forecast-%d"
	description = "Non-forecast report; forecast omitted from advanced_analysis"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		time_range = {
			mode = "last"
			unit = "month"
			value = 12
		}
		advanced_analysis = {
			not_trending = true
		}
		data_source    = "billing"
		display_values = "actuals_only"
		currency       = "USD"
		layout         = "table"
	}
}
`, i)
}

func testAccReportRetainedForecastFalseWithSettings(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "retained_forecast_test" {
    name = "test-retained-forecast-%d"
	description = "Forecast settings added while forecast still omitted"
	config = {
		metrics = [{
		  type  = "basic"
		  value = "cost"
		}]
		aggregation   = "total"
		time_interval = "month"
		time_range = {
			mode = "last"
			unit = "month"
			value = 12
		}
		advanced_analysis = {
			not_trending = true
		}
		forecast_settings = {
			future_time_intervals = 12
			mode = "totals"
		}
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

// TestAccReport_DisplaySettings_NotClearable proves config.display_settings
// cannot be cleared: removing it is silently preserved (idempotent, no drift) —
// the prior value sticks in state.
func TestAccReport_DisplaySettings_NotClearable(t *testing.T) {
	n := acctest.RandInt()

	present := statecheck.ExpectKnownValue(
		"doit_report.ds_test",
		tfjsonpath.New("config").AtMapKey("display_settings").AtMapKey("number_scale"),
		knownvalue.StringExact("millions"))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: create WITH display_settings.
			{
				Config:            testAccReportWithDisplaySettings(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 2: omit display_settings. The API silently preserves it, so the
			// removal applies idempotently (no error) and the value stays in state.
			{
				Config:            testAccReportDisplaySettingsCleared(n),
				ConfigStateChecks: []statecheck.StateCheck{present},
			},
			// Step 3: drift check — the retained value produces no diff, confirming
			// removal is silently ignored rather than causing a permadiff.
			{
				Config: testAccReportDisplaySettingsCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportDisplaySettingsCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "ds_test" {
    name        = "test-display-settings-%d"
    description = "Report testing display_settings block"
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

func TestAccReport_Layout_CumulativeComparison_Validation(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportCumulativeComparisonMissingSecondary(n),
				ExpectError: regexp.MustCompile(`Missing Secondary Time Range`),
			},
			{
				Config:      testAccReportCumulativeComparisonMissingDimensions(n),
				ExpectError: regexp.MustCompile(`Invalid Dimensions Configuration`),
			},
			{
				Config:      testAccReportCumulativeComparisonComparativeDisplayValues(n),
				ExpectError: regexp.MustCompile(`Conflicting Comparative Configuration`),
			},
		},
	})
}

func testAccReportCumulativeComparisonMissingSecondary(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "cc_missing_sec" {
  name = "test-cc-missing-sec-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation = "total"
    time_range = {
      mode            = "last"
      amount          = 1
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
      },
      {
        id   = "day"
        type = "datetime"
      }
    ]
    data_source = "billing"
    layout      = "cumulative_comparison"
  }
}
`, i)
}

func testAccReportCumulativeComparisonMissingDimensions(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "cc_missing_dims" {
  name = "test-cc-missing-dims-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation = "total"
    time_range = {
      mode            = "last"
      amount          = 1
      unit            = "month"
      include_current = true
    }
    secondary_time_range = {
      amount          = 1
      unit            = "month"
      include_current = false
    }
    data_source = "billing"
    layout      = "cumulative_comparison"
  }
}
`, i)
}

func testAccReportCumulativeComparisonComparativeDisplayValues(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "cc_comparative" {
  name = "test-cc-comparative-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation = "total"
    time_range = {
      mode            = "last"
      amount          = 1
      unit            = "month"
      include_current = true
    }
    secondary_time_range = {
      amount          = 1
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
      },
      {
        id   = "day"
        type = "datetime"
      }
    ]
    display_values  = "percentage_change"
    sort_dimensions = "a_to_z"
    data_source     = "billing"
    layout          = "cumulative_comparison"
  }
}
`, i)
}

func TestAccReport_Layout_CumulativeComparison(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportCumulativeComparisonValid(n),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("doit_report.cc_valid", "config.layout", "cumulative_comparison"),
					resource.TestCheckResourceAttr("doit_report.cc_valid", "config.aggregation", "total"),
					resource.TestCheckResourceAttr("doit_report.cc_valid", "config.dimensions.#", "3"),
					resource.TestCheckResourceAttr("doit_report.cc_valid", "config.dimensions.0.id", "year"),
					resource.TestCheckResourceAttr("doit_report.cc_valid", "config.dimensions.1.id", "month"),
					resource.TestCheckResourceAttr("doit_report.cc_valid", "config.dimensions.2.id", "day"),
				),
			},
			// Drift check: ensure re-applying same configuration produces empty plan
			{
				Config: testAccReportCumulativeComparisonValid(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccReport_Layout_CumulativeComparison_UpdateInheritedValidation verifies that
// when an existing resource with layout = "cumulative_comparison" is updated and
// layout is omitted from config, ModifyPlan still catches configuration violations
// (e.g., changing dimensions to invalid set) at plan time rather than failing at apply.
func TestAccReport_Layout_CumulativeComparison_UpdateInheritedValidation(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create report with layout = "cumulative_comparison"
			{
				Config: testAccReportCumulativeComparisonValid(n),
			},
			// Step 2: Update config omitting layout and setting only 2 dimensions.
			// ModifyPlan must reject this at plan time.
			{
				Config:      testAccReportCumulativeComparisonOmittedLayoutInvalidDimensions(n),
				ExpectError: regexp.MustCompile(`Invalid Dimensions Configuration`),
			},
		},
	})
}

func testAccReportCumulativeComparisonOmittedLayoutInvalidDimensions(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "cc_valid" {
  name = "test-cc-valid-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation = "total"
    time_range = {
      mode            = "last"
      amount          = 1
      unit            = "month"
      include_current = true
    }
    secondary_time_range = {
      amount          = 1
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
    data_source = "billing"
    # layout is intentionally omitted
  }
}
`, i)
}

func testAccReportCumulativeComparisonValid(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "cc_valid" {
  name = "test-cc-valid-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation = "total"
    time_range = {
      mode            = "last"
      amount          = 1
      unit            = "month"
      include_current = true
    }
    secondary_time_range = {
      amount          = 1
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
      },
      {
        id   = "day"
        type = "datetime"
      }
    ]
    data_source = "billing"
    layout      = "cumulative_comparison"
  }
}
`, i)
}

// TestAccReport_Layout_CumulativeComparison_DynamicTransition asserts that updating a report
// from layout = "cumulative_comparison" to a dynamic layout (e.g. from terraform_data)
// with fewer dimensions defers validation instead of incorrectly inheriting cumulative_comparison
// from prior state and failing at plan time.
func TestAccReport_Layout_CumulativeComparison_DynamicTransition(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create report with layout = "cumulative_comparison"
			{
				Config: testAccReportCumulativeComparisonValid(n),
			},
			// Step 2: Transition layout dynamically to "table" with 2 dimensions.
			{
				Config: testAccReportDynamicTransitionToTable(n),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_report.cc_valid", "config.layout", "table"),
					resource.TestCheckResourceAttr("doit_report.cc_valid", "config.dimensions.#", "2"),
				),
			},
			// Step 3: Verify subsequent plan produces no diff
			{
				Config: testAccReportDynamicTransitionToTable(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportDynamicTransitionToTable(i int) string {
	return fmt.Sprintf(`
resource "terraform_data" "target_layout" {
  input = "table"
}

resource "doit_report" "cc_valid" {
  name = "test-cc-valid-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation = "total"
    time_range = {
      mode            = "last"
      amount          = 1
      unit            = "month"
      include_current = true
    }
    secondary_time_range = {
      amount          = 1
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
    data_source = "billing"
    layout      = terraform_data.target_layout.output
  }
}
`, i)
}

// TestAccReport_Layout_CumulativeComparison_DynamicMetric asserts that configuring a report
// with an unknown metrics list (from terraform_data) when layout = "cumulative_comparison"
// defers validation instead of incorrectly counting 0 metrics and failing at plan time.
func TestAccReport_Layout_CumulativeComparison_DynamicMetric(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportDynamicMetric(n),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_report.cc_dynamic_metric", "config.layout", "cumulative_comparison"),
					resource.TestCheckResourceAttr("doit_report.cc_dynamic_metric", "config.metrics.0.value", "cost"),
				),
			},
			// Step 2: Verify subsequent plan produces no diff
			{
				Config: testAccReportDynamicMetric(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportDynamicMetric(i int) string {
	return fmt.Sprintf(`
resource "terraform_data" "metric" {
  input = [{
    type  = "basic"
    value = "cost"
  }]
}

resource "doit_report" "cc_dynamic_metric" {
  name = "test-cc-dyn-metric-%d"
  config = {
    metrics     = terraform_data.metric.output
    aggregation = "total"
    time_range = {
      mode            = "last"
      amount          = 1
      unit            = "month"
      include_current = true
    }
    secondary_time_range = {
      amount          = 1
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
      },
      {
        id   = "day"
        type = "datetime"
      }
    ]
    data_source = "billing"
    layout      = "cumulative_comparison"
  }
}
`, i)
}

// TestAccReport_Layout_CumulativeComparison_SecondaryTimeRange_NotClearable asserts that
// under Category B semantics, removing secondary_time_range on update preserves the prior
// state value idempotently, even when layout = "cumulative_comparison" is explicitly kept in config.
func TestAccReport_Layout_CumulativeComparison_SecondaryTimeRange_NotClearable(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create report with layout = "cumulative_comparison" and secondary_time_range
			{
				Config: testAccReportCumulativeComparisonValid(n),
			},
			// Step 2: Remove secondary_time_range from config, keeping layout = "cumulative_comparison".
			// Should succeed and preserve the prior secondary_time_range value.
			{
				Config: testAccReportCumulativeComparisonOmittedSecondaryTimeRange(n),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_report.cc_valid", "config.layout", "cumulative_comparison"),
					resource.TestCheckResourceAttr("doit_report.cc_valid", "config.secondary_time_range.amount", "1"),
				),
			},
			// Step 3: Verify subsequent plan produces no diff
			{
				Config: testAccReportCumulativeComparisonOmittedSecondaryTimeRange(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportCumulativeComparisonOmittedSecondaryTimeRange(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "cc_valid" {
  name = "test-cc-valid-%d"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation = "total"
    time_range = {
      mode            = "last"
      amount          = 1
      unit            = "month"
      include_current = true
    }
    # secondary_time_range omitted on update (Category B: preserved from state)
    dimensions = [
      {
        id   = "year"
        type = "datetime"
      },
      {
        id   = "month"
        type = "datetime"
      },
      {
        id   = "day"
        type = "datetime"
      }
    ]
    data_source = "billing"
    layout      = "cumulative_comparison"
  }
}
`, i)
}

// TestAccReport_Layout_CumulativeComparison_UnknownMetric_StillValidatesOtherAttributes asserts that
// when metric is unknown during plan, independent known violations (such as forecast)
// are still diagnosed at plan time.
func TestAccReport_Layout_CumulativeComparison_UnknownMetric_StillValidatesOtherAttributes(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccReportUnknownMetricForecastConflict(n),
				ExpectError: regexp.MustCompile(`does not support forecasting`),
			},
		},
	})
}

func testAccReportUnknownMetricForecastConflict(i int) string {
	return fmt.Sprintf(`
resource "terraform_data" "metric" {
  input = [{
    type  = "basic"
    value = "cost"
  }]
}

resource "doit_report" "cc_unknown_metric_forecast" {
  name = "test-cc-dyn-metric-fc-%d"
  config = {
    metrics     = terraform_data.metric.output
    aggregation = "total"
    time_range = {
      mode            = "last"
      amount          = 1
      unit            = "month"
      include_current = true
    }
    secondary_time_range = {
      amount          = 1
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
      },
      {
        id   = "day"
        type = "datetime"
      }
    ]
    advanced_analysis = {
      forecast = true
    }
    data_source = "billing"
    layout      = "cumulative_comparison"
  }
}
`, i)
}

// chartOptionsReportConfig renders a column_chart report whose display_settings
// carries the given extra attribute lines (for example the chart options).
func chartOptionsReportConfig(i int, displaySettings string) string {
	return fmt.Sprintf(`
resource "doit_report" "chart_options" {
    name        = "test-chart-options-%d"
    description = "Report testing the display_settings chart options"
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
        layout         = "column_chart"
        display_settings = {
%s
        }
    }
}
`, i, displaySettings)
}

func expectChartOptions(showDataLabels, logarithmicScale, showTotalsPanel bool) []statecheck.StateCheck {
	check := func(attrName string, want bool) statecheck.StateCheck {
		return statecheck.ExpectKnownValue(
			"doit_report.chart_options",
			tfjsonpath.New("config").AtMapKey("display_settings").AtMapKey(attrName),
			knownvalue.Bool(want))
	}
	return []statecheck.StateCheck{
		check("show_data_labels", showDataLabels),
		check("logarithmic_scale", logarithmicScale),
		check("show_totals_panel", showTotalsPanel),
	}
}

// TestAccReport_DisplaySettings_ChartOptions covers the three chart options
// (show_data_labels, logarithmic_scale, show_totals_panel): create, flip,
// change one option on its own, import, and clearing.
//
// The options are Category A: false is the API's stored default and a PATCH
// that omits a field keeps the stored value, so removing an option from the
// configuration must send an explicit false.
func TestAccReport_DisplaySettings_ChartOptions(t *testing.T) {
	n := acctest.RandInt()

	allTrue := `
            show_data_labels  = true
            logarithmic_scale = true
            show_totals_panel = true`
	allFalse := `
            show_data_labels  = false
            logarithmic_scale = false
            show_totals_panel = false`
	onlyLog := `
            show_data_labels  = false
            logarithmic_scale = true
            show_totals_panel = false`
	// number_scale keeps the block present while the three options are removed.
	cleared := `
            number_scale = "millions"`

	noDrift := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Create with every option on.
			{
				Config:            chartOptionsReportConfig(n, allTrue),
				ConfigStateChecks: expectChartOptions(true, true, true),
			},
			{Config: chartOptionsReportConfig(n, allTrue), ConfigPlanChecks: noDrift},
			// Import: Read builds the options with no prior state.
			{
				ResourceName:      "doit_report.chart_options",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:    "doit_report.chart_options",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			// Flip all to false (explicit false is sent, not dropped).
			{
				Config:            chartOptionsReportConfig(n, allFalse),
				ConfigStateChecks: expectChartOptions(false, false, false),
			},
			{Config: chartOptionsReportConfig(n, allFalse), ConfigPlanChecks: noDrift},
			// Change one option; the others keep their values.
			{
				Config:            chartOptionsReportConfig(n, onlyLog),
				ConfigStateChecks: expectChartOptions(false, true, false),
			},
			{Config: chartOptionsReportConfig(n, onlyLog), ConfigPlanChecks: noDrift},
			// Set everything again, then clear by removing the three options.
			{
				Config:            chartOptionsReportConfig(n, allTrue),
				ConfigStateChecks: expectChartOptions(true, true, true),
			},
			{
				Config: chartOptionsReportConfig(n, cleared),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_report.chart_options", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: expectChartOptions(false, false, false),
			},
			{Config: chartOptionsReportConfig(n, cleared), ConfigPlanChecks: noDrift},
		},
	})
}

// TestAccReport_DisplaySettings_ChartOptionsOmitted pins what an omitted option
// reads back as: a known false, not null or unknown.
func TestAccReport_DisplaySettings_ChartOptionsOmitted(t *testing.T) {
	n := acctest.RandInt()
	cfg := chartOptionsReportConfig(n, `            number_scale = "millions"`)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            cfg,
				ConfigStateChecks: expectChartOptions(false, false, false),
			},
			{
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccReport_DisplaySettings_ChartOptionsBlockRemoved pins removing the
// whole display_settings block. The other display_settings leaves are silently
// preserved (Category B, see TestAccReport_DisplaySettings_NotClearable), but
// the chart options are Category A: their clearing modifiers still run, so the
// update sends false and they read back false without drift.
func TestAccReport_DisplaySettings_ChartOptionsBlockRemoved(t *testing.T) {
	n := acctest.RandInt()
	withOptions := chartOptionsReportConfig(n, `            show_data_labels = true`)
	withoutBlock := fmt.Sprintf(`
resource "doit_report" "chart_options" {
    name        = "test-chart-options-%d"
    description = "Report testing the display_settings chart options"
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
        layout         = "column_chart"
    }
}
`, n)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: withOptions,
				ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(
					"doit_report.chart_options",
					tfjsonpath.New("config").AtMapKey("display_settings").AtMapKey("show_data_labels"),
					knownvalue.Bool(true))},
			},
			{
				Config: withoutBlock,
				ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(
					"doit_report.chart_options",
					tfjsonpath.New("config").AtMapKey("display_settings").AtMapKey("show_data_labels"),
					knownvalue.Bool(false))},
			},
			{
				Config: withoutBlock,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccReport_DisplaySettings_ChartOptionsBlockRemovedWithSiblingChange removes
// the whole display_settings block in the same update that changes another
// config attribute. The planned display_settings is then unknown, so the
// modifiers of its children do not run; the options must still end up false in
// one apply, with no follow-up diff.
func TestAccReport_DisplaySettings_ChartOptionsBlockRemovedWithSiblingChange(t *testing.T) {
	n := acctest.RandInt()
	withOptions := chartOptionsReportConfig(n, `            show_data_labels = true`)
	withoutBlock := strings.Replace(
		chartOptionsReportConfigWithoutBlock(n), `currency       = "USD"`, `currency       = "EUR"`, 1)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            withOptions,
				ConfigStateChecks: expectChartOptions(true, false, false),
			},
			{
				Config:            withoutBlock,
				ConfigStateChecks: expectChartOptions(false, false, false),
			},
			{
				Config: withoutBlock,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func chartOptionsReportConfigWithoutBlock(i int) string {
	return fmt.Sprintf(`
resource "doit_report" "chart_options" {
    name        = "test-chart-options-%d"
    description = "Report testing the display_settings chart options"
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
        layout         = "column_chart"
    }
}
`, i)
}

// TestAccReport_DisplaySettings_ChartOptionsConfigOmitted pins that a report
// declared without config keeps chart options that were set outside Terraform.
// config is Category B (preserved on omission), so the clearing modifiers of its
// descendants must not plan false for options the user never configured.
func TestAccReport_DisplaySettings_ChartOptionsConfigOmitted(t *testing.T) {
	n := acctest.RandInt()
	var reportID string
	cfg := fmt.Sprintf(`
resource "doit_report" "chart_options" {
    name        = "test-chart-options-%d"
    description = "Report testing the display_settings chart options"
}
`, n)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.TestCheckResourceAttrWith("doit_report.chart_options", "id", func(v string) error {
					reportID = v
					return nil
				}),
			},
			// Turn an option on outside Terraform (the console), then plan the same
			// configuration: the refreshed state holds true and config is still omitted.
			{
				PreConfig: func() {
					resp, err := getAPIClient(t).UpdateReportWithResponse(t.Context(), reportID, models.UpdateReportJSONRequestBody{
						Config: &models.ExternalConfigWrite{
							DisplaySettings: &models.ExternalDisplaySettings{ShowDataLabels: new(true)},
						},
					})
					if err != nil || resp.StatusCode() != 200 {
						t.Fatalf("PATCH report: err=%v resp=%v", err, resp)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectKnownValue(
					"doit_report.chart_options",
					tfjsonpath.New("config").AtMapKey("display_settings").AtMapKey("show_data_labels"),
					knownvalue.Bool(true))},
			},
		},
	})
}

// A comparative display_values needs sort_dimensions = "a_to_z": the API rejects it
// otherwise at apply. Plan-only: the configuration fails before any request is sent.
func TestAccReport_ComparativeSortRequiresAlphabetical(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				// sort_dimensions omitted plans its default "desc".
				Config:             testAccReportComparativeSort(n, ""),
				PlanOnly:           true,
				ExpectError:        regexp.MustCompile(`Comparative Report Needs Alphabetical\s+Sorting`),
				ExpectNonEmptyPlan: true,
			},
			{
				Config:             testAccReportComparativeSort(n, `sort_dimensions = "asc"`),
				PlanOnly:           true,
				ExpectError:        regexp.MustCompile(`Comparative Report Needs Alphabetical\s+Sorting`),
				ExpectNonEmptyPlan: true,
			},
			{
				Config:             testAccReportComparativeSort(n, `sort_dimensions = "a_to_z"`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccReportComparativeSort(i int, sortDimensions string) string {
	return fmt.Sprintf(`
resource "doit_report" "comparative_sort" {
  name = "test-comparative-sort-%d"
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
  }
}
`, i, sortDimensions)
}
