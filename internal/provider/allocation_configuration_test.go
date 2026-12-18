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

// TestAccAllocation_GroupOmittedDefaults tests creating a group allocation where
// the Optional+Computed field "description" is omitted from the config.
// The provider must correctly resolve the unknown to the API default to avoid
// perpetual drift.
func TestAccAllocation_GroupOmittedDefaults(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with description omitted from the rule.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "defaults" {
    name = "%s-defaults"
    description = "test omitted defaults"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "create"
            name    = "%s-rule"
            formula = "A"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["JP"]
                }
            ]
        }
    ]
}
`, rName, rName, rName),
			},
			// Step 2: Drift check — verify no drift from the API's defaults.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "defaults" {
    name = "%s-defaults"
    description = "test omitted defaults"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "create"
            name    = "%s-rule"
            formula = "A"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["JP"]
                }
            ]
        }
    ]
}
`, rName, rName, rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccAllocation_SingleMinimal tests creating a single allocation with the
// absolute minimum required fields, exercising the overlay code's handling of
// all Optional+Computed fields defaulting to unknown.
func TestAccAllocation_SingleMinimal(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with only required fields, omitting all optional booleans.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "minimal" {
    name = "%s-minimal"
    description = "test minimal config"
    rule = {
       formula = "A"
       components = [
        {
           key    = "country"
           mode   = "is"
           type   = "fixed"
           values = ["JP"]
         }
       ]
    }
}
`, rName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.minimal",
						tfjsonpath.New("rule").AtMapKey("components"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"case_insensitive": knownvalue.Bool(false),
								"include_null":     knownvalue.Bool(false),
								"inverse":          knownvalue.Bool(false),
							}),
						}),
					),
				},
			},
			// Step 2: Drift check.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "minimal" {
    name = "%s-minimal"
    description = "test minimal config"
    rule = {
       formula = "A"
       components = [
        {
           key    = "country"
           mode   = "is"
           type   = "fixed"
           values = ["JP"]
         }
       ]
    }
}
`, rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{ResourceName: "doit_allocation.minimal", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"update_time"}},
			importGeneratedConfigStep("doit_allocation.minimal"),
		},
	})
}

// TestAccAllocation_FolderId verifies that allocations can be created inside a
// folder, the folder_id is persisted in state, the allocation can be moved to
// root, and that re-applying produces no drift.
func TestAccAllocation_FolderId(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create allocation inside a folder
			{
				Config: testAccAllocationInFolder(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.folder_test",
							plancheck.ResourceActionCreate,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"doit_allocation.folder_test", "folder_id",
						"doit_folder.alloc_test", "id"),
				),
			},
			// Step 2: Drift check — re-apply same config, expect no changes
			{
				Config: testAccAllocationInFolder(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Move allocation to root (folder_id = "root")
			{
				Config: testAccAllocationInRoot(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.folder_test",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.folder_test",
						tfjsonpath.New("folder_id"),
						knownvalue.StringExact("root")),
				},
			},
			// Step 4: Drift check after move
			{
				Config: testAccAllocationInRoot(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationInFolder(rName string) string {
	return fmt.Sprintf(`
resource "doit_folder" "alloc_test" {
    name = "%s-alloc-folder"
}

resource "doit_allocation" "folder_test" {
    name        = "%s-in-folder"
    description = "Folder test allocation"
    folder_id   = doit_folder.alloc_test.id
    rule = {
       formula = "A"
       components = [
        {
           key    = "project_id"
           mode   = "is"
           type   = "fixed"
           values = ["%s"]
         }
       ]
    }
}
`, rName, rName, testProject())
}

func testAccAllocationInRoot(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "folder_test" {
    name        = "%s-in-folder"
    description = "Folder test allocation"
    folder_id   = "root"
    rule = {
       formula = "A"
       components = [
        {
           key    = "project_id"
           mode   = "is"
           type   = "fixed"
           values = ["%s"]
         }
       ]
    }
}
`, rName, testProject())
}

// TestAccAllocation_Computed_Required_Fields tests that using a computed value
// (like an ID from another resource) for a required field (like name or description)
// works correctly and does not trigger any Unknown pointer bugs during Create.
func TestAccAllocation_Computed_Required_Fields(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	cfg := fmt.Sprintf(`
resource "doit_allocation" "dependency" {
    name = "%s-dep"
    description = "Dependency allocation"
    rule = {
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
}

resource "doit_allocation" "dependent" {
    // These required fields will be Unknown at plan time
    name = doit_allocation.dependency.id
    description = "Dependent on ${doit_allocation.dependency.id}"
    rule = {
       formula = "A"
       components = [
         {
           key    = "country"
           mode   = "is"
           type   = "fixed"
           values = ["JP"]
         }
       ]
    }
}
`, rName)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_allocation.dependent", tfjsonpath.New("name"), knownvalue.NotNull()),
				},
			},
			driftStep(cfg),
		},
	})
}

// TestAccAllocation_TypeSwitchForcesReplace proves that switching the allocation
// type between single (rule) and group (rules) is not an in-place update — the API
// rejects it (rule->rules: 400, rules->rule: 500) — so ModifyPlan forces a
// destroy+create in both directions (Category C). Within-type edits are unaffected
// (covered by the other update tests).
func TestAccAllocation_TypeSwitchForcesReplace(t *testing.T) {
	t.Run("rule_to_rules", func(t *testing.T) {
		rName := acctest.RandomWithPrefix("tf-acc-alloc-switch")
		resource.ParallelTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
			PreCheck:                 testAccPreCheckFunc(t),
			TerraformVersionChecks:   testAccTFVersionChecks,
			Steps: []resource.TestStep{
				// Step 1: create as single (rule).
				{Config: testAccAllocationSwitchRule(rName)},
				// Step 2: switch to group (rules) — forces replacement; recreated
				// resource has no rule and the configured rules.
				{
					Config: testAccAllocationSwitchRules(rName),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(
								"doit_allocation.switch",
								plancheck.ResourceActionDestroyBeforeCreate,
							),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("doit_allocation.switch",
							tfjsonpath.New("rule"), knownvalue.Null()),
						statecheck.ExpectKnownValue("doit_allocation.switch",
							tfjsonpath.New("rules"), knownvalue.ListSizeExact(1)),
					},
				},
				// Step 3: drift check after replacement.
				{
					Config: testAccAllocationSwitchRules(rName),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					},
				},
			},
		})
	})

	// Verifies that a prior true anomaly_detection value doesn't leak into the
	// group create request on a rule->rules switch: the API rejects the field
	// unconditionally on group allocations, regardless of its value.
	t.Run("rule_with_anomaly_detection_to_rules", func(t *testing.T) {
		rName := acctest.RandomWithPrefix("tf-acc-alloc-switch")
		resource.ParallelTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
			PreCheck:                 testAccPreCheckFunc(t),
			TerraformVersionChecks:   testAccTFVersionChecks,
			Steps: []resource.TestStep{
				// Step 1: create as single (rule) with anomaly_detection explicitly true.
				{
					Config: testAccAllocationSwitchRuleWithAnomalyDetection(rName),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("doit_allocation.switch",
							tfjsonpath.New("anomaly_detection"), knownvalue.Bool(true)),
					},
				},
				// Step 2: switch to group (rules), omitting anomaly_detection — forces
				// replacement. Must succeed (no API 400), and the pre-apply plan must
				// show anomaly_detection as unknown rather than a value carried
				// forward from the destroyed single allocation.
				{
					Config: testAccAllocationSwitchRules(rName),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(
								"doit_allocation.switch",
								plancheck.ResourceActionDestroyBeforeCreate,
							),
							plancheck.ExpectUnknownValue(
								"doit_allocation.switch",
								tfjsonpath.New("anomaly_detection"),
							),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("doit_allocation.switch",
							tfjsonpath.New("rules"), knownvalue.ListSizeExact(1)),
					},
				},
				// Step 3: drift check after replacement.
				{
					Config: testAccAllocationSwitchRules(rName),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					},
				},
			},
		})
	})

	// Same as above, but under lifecycle { create_before_destroy = true }, where
	// the new instance is created while the old one still exists. Names differ
	// (-single/-group) so the test isn't confounded by a possible
	// allocation-name-uniqueness constraint on the API side.
	t.Run("rule_with_anomaly_detection_to_rules_create_before_destroy", func(t *testing.T) {
		rName := acctest.RandomWithPrefix("tf-acc-alloc-switch")
		resource.ParallelTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
			PreCheck:                 testAccPreCheckFunc(t),
			TerraformVersionChecks:   testAccTFVersionChecks,
			Steps: []resource.TestStep{
				// Step 1: create as single (rule) with anomaly_detection explicitly true.
				{
					Config: testAccAllocationSwitchRuleWithAnomalyDetectionCBD(rName),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("doit_allocation.switch",
							tfjsonpath.New("anomaly_detection"), knownvalue.Bool(true)),
					},
				},
				// Step 2: switch to group (rules) with create_before_destroy — forces
				// replacement, new instance created before the old one is destroyed.
				// Must succeed (no API 400) and the pre-apply plan must show
				// anomaly_detection as Unknown, not a copied-forward Known value.
				{
					Config: testAccAllocationSwitchRulesCBD(rName),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(
								"doit_allocation.switch",
								plancheck.ResourceActionCreateBeforeDestroy,
							),
							plancheck.ExpectUnknownValue(
								"doit_allocation.switch",
								tfjsonpath.New("anomaly_detection"),
							),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("doit_allocation.switch",
							tfjsonpath.New("rules"), knownvalue.ListSizeExact(1)),
					},
				},
				// Step 3: drift check after replacement.
				{
					Config: testAccAllocationSwitchRulesCBD(rName),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					},
				},
			},
		})
	})

	t.Run("rules_to_rule", func(t *testing.T) {
		rName := acctest.RandomWithPrefix("tf-acc-alloc-switch")
		resource.ParallelTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
			PreCheck:                 testAccPreCheckFunc(t),
			TerraformVersionChecks:   testAccTFVersionChecks,
			Steps: []resource.TestStep{
				// Step 1: create as group (rules).
				{Config: testAccAllocationSwitchRules(rName)},
				// Step 2: switch to single (rule) — forces replacement; recreated
				// resource has the rule set.
				{
					Config: testAccAllocationSwitchRule(rName),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(
								"doit_allocation.switch",
								plancheck.ResourceActionDestroyBeforeCreate,
							),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("doit_allocation.switch",
							tfjsonpath.New("rule").AtMapKey("formula"), knownvalue.StringExact("A")),
					},
				},
				// Step 3: drift check after replacement.
				{
					Config: testAccAllocationSwitchRule(rName),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					},
				},
			},
		})
	})
}

func testAccAllocationSwitchRule(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "switch" {
  name        = "%s"
  description = "type switch test"
  rule = {
    formula = "A"
    components = [{
      key    = "country"
      mode   = "is"
      type   = "fixed"
      values = ["JP"]
    }]
  }
}
`, rName)
}

func testAccAllocationSwitchRuleWithAnomalyDetection(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "switch" {
  name              = "%s"
  description       = "type switch test"
  anomaly_detection = true
  rule = {
    formula = "A"
    components = [{
      key    = "country"
      mode   = "is"
      type   = "fixed"
      values = ["JP"]
    }]
  }
}
`, rName)
}

func testAccAllocationSwitchRuleWithAnomalyDetectionCBD(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "switch" {
  name              = "%s-single"
  description       = "type switch test (create_before_destroy)"
  anomaly_detection = true
  rule = {
    formula = "A"
    components = [{
      key    = "country"
      mode   = "is"
      type   = "fixed"
      values = ["JP"]
    }]
  }
  lifecycle {
    create_before_destroy = true
  }
}
`, rName)
}

func testAccAllocationSwitchRulesCBD(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "switch" {
  name              = "%s-group"
  description       = "type switch test (create_before_destroy)"
  unallocated_costs = "%s-other"
  rules = [{
    action  = "create"
    name    = "%s-r1"
    formula = "A"
    components = [{
      key    = "country"
      mode   = "is"
      type   = "fixed"
      values = ["JP"]
    }]
  }]
  lifecycle {
    create_before_destroy = true
  }
}
`, rName, rName, rName)
}

func testAccAllocationSwitchRules(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "switch" {
  name              = "%s"
  description       = "type switch test"
  unallocated_costs = "%s-other"
  rules = [{
    action  = "create"
    name    = "%s-r1"
    formula = "A"
    components = [{
      key    = "country"
      mode   = "is"
      type   = "fixed"
      values = ["JP"]
    }]
  }]
}
`, rName, rName, rName)
}
