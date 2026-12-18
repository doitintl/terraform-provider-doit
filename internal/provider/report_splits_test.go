package provider_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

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
