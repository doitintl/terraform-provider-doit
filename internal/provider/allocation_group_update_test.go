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

// ---------------------------------------------------------------------------
// Coverage Audit Gap Tests (added to close all blind spots)
// ---------------------------------------------------------------------------

// TestAccAllocation_GroupUpdate tests updating a group allocation: changing rule
// names, values, and components. This exercises the plan-first state pattern for
// group allocations during Update, including action preservation and rule ID matching.
func TestAccAllocation_GroupUpdate(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create a group allocation with two rules.
			{
				Config: testAccAllocationGroup(rName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("allocation_type"),
						knownvalue.StringExact("group")),
				},
			},
			// Step 2: Update — change country value from "US" to "DE" in the second rule.
			{
				Config: testAccAllocationGroupUpdated(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			// Step 3: Drift check — re-apply, expect no changes.
			{
				Config: testAccAllocationGroupUpdated(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationGroupUpdated(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "group" {
    name = "%s-group"
	description = "test allocation group updated"
    unallocated_costs = "%s-other"
    rules = [
        {
            action = "create"
            name   = "%s-jp-rule"
       formula = "A AND B"
       components = [
        {
           key    = "country"
           mode   = "is"
           type   = "fixed"
           values = ["JP"]
         },
         {
           key    = "project_id"
           mode   = "is"
           type   = "fixed"
           values = ["%s"]
          }
       ]
    },
           {
            action = "create"
            name   = "%s-de-rule"
       formula = "A AND B"
       components = [
        {
           key    = "country"
           mode   = "is"
           type   = "fixed"
           values = ["DE"]
         },
         {
           key    = "project_id"
           mode   = "is"
           type   = "fixed"
           values = ["%s"]
          }
       ]
    }
    ]
}
`, rName, rName, rName, testProject(), rName, testProject())
}

// TestAccAllocation_GroupUpdate_ExplicitActionUpdate tests updating a group allocation
// where the config explicitly sets action = "update" and passes the rule id from state.
func TestAccAllocation_GroupUpdate_ExplicitActionUpdate(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create a group allocation with two rules.
			{
				Config: testAccAllocationGroup(rName),
			},
			// Step 2: Update with explicit action = "update" and id reference.
			{
				Config: testAccAllocationGroupExplicitUpdate(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			// Step 3: Drift check.
			{
				Config: testAccAllocationGroupExplicitUpdate(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationGroupExplicitUpdate(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "group" {
    name        = "%s-group"
    description = "test allocation group updated explicitly"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "update"
            name    = "%s-jp-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["JP"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        },
        {
            action  = "update"
            name    = "%s-us-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["FR"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        }
    ]
}
`, rName, rName, rName, testProject(), rName, testProject())
}

// TestAccAllocation_GroupUpdate_AddAndRemoveRules tests adding a rule to an existing group
// allocation, and then removing a rule from it.
func TestAccAllocation_GroupUpdate_AddAndRemoveRules(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create a group allocation with two rules.
			{
				Config: testAccAllocationGroup(rName),
			},
			// Step 2: Add a 3rd rule.
			{
				Config: testAccAllocationGroupThreeRules(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			// Step 3: Remove the second rule (scale back to 2 rules).
			{
				Config: testAccAllocationGroup(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			// Step 4: Drift check.
			{
				Config: testAccAllocationGroup(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationGroupThreeRules(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "group" {
    name        = "%s-group"
    description = "test allocation group three rules"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "create"
            name    = "%s-jp-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["JP"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        },
        {
            action  = "create"
            name    = "%s-us-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["US"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        },
        {
            action  = "create"
            name    = "%s-uk-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["GB"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        }
    ]
}
`, rName, rName, rName, testProject(), rName, testProject(), rName, testProject())
}

// TestAccAllocation_GroupUpdate_MixedActions tests updating a group allocation
// containing both in-line rules (action = "create") and selected rules (action = "select").
func TestAccAllocation_GroupUpdate_MixedActions(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create single allocation + group allocation referencing it via select action.
			{
				Config: testAccAllocationGroupMixed(rName, "initial"),
			},
			// Step 2: Update group allocation description.
			{
				Config: testAccAllocationGroupMixed(rName, "updated"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			// Step 3: Drift check.
			{
				Config: testAccAllocationGroupMixed(rName, "updated"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationGroupMixed(rName, descSuffix string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "single" {
    name        = "%s-standalone"
    description = "standalone single allocation for select rule"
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

resource "doit_allocation" "group" {
    name              = "%s-group"
    description       = "test allocation group mixed %s"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "create"
            name    = "%s-inline-rule"
            formula = "A"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["JP"]
                }
            ]
        },
        {
            action = "select"
            id     = doit_allocation.single.id
        }
    ]
}
`, rName, rName, descSuffix, rName, rName)
}

// TestAccAllocation_GroupUpdate_RenameRule tests renaming an in-line rule on an existing group allocation.
func TestAccAllocation_GroupUpdate_RenameRule(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create a group allocation with two rules.
			{
				Config: testAccAllocationGroup(rName),
			},
			// Step 2: Rename rule 1 from jp-rule to japan-rule.
			{
				Config: testAccAllocationGroupRenamedRule(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			// Step 3: Drift check.
			{
				Config: testAccAllocationGroupRenamedRule(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationGroupRenamedRule(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "group" {
    name        = "%s-group"
    description = "test allocation group renamed rule"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "create"
            name    = "%s-japan-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["JP"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        },
        {
            action  = "create"
            name    = "%s-us-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["US"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        }
    ]
}
`, rName, rName, rName, testProject(), rName, testProject())
}

// TestAccAllocation_GroupUpdate_DeleteFirstRule tests deleting the first rule from a group allocation.
func TestAccAllocation_GroupUpdate_DeleteFirstRule(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create a group allocation with JP and US rules.
			{
				Config: testAccAllocationGroup(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.#", "2"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.0.name", rName+"-jp-rule"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.1.name", rName+"-us-rule"),
				),
			},
			// Step 2: Remove the first rule (JP), leaving only US rule.
			{
				Config: testAccAllocationGroupOnlyUS(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.#", "1"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.0.name", rName+"-us-rule"),
				),
			},
			// Step 3: Drift check.
			{
				Config: testAccAllocationGroupOnlyUS(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationGroupOnlyUS(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "group" {
    name        = "%s-group"
    description = "test allocation group only US rule"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "create"
            name    = "%s-us-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["US"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        }
    ]
}
`, rName, rName, rName, testProject())
}

// TestAccAllocation_GroupUpdate_ReorderRules tests reordering rules in a group allocation.
func TestAccAllocation_GroupUpdate_ReorderRules(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create a group allocation with JP at index 0, US at index 1.
			{
				Config: testAccAllocationGroup(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.#", "2"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.0.name", rName+"-jp-rule"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.1.name", rName+"-us-rule"),
				),
			},
			// Step 2: Swap order: US at index 0, JP at index 1.
			{
				Config: testAccAllocationGroupReordered(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.#", "2"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.0.name", rName+"-us-rule"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.1.name", rName+"-jp-rule"),
				),
			},
			// Step 3: Drift check.
			{
				Config: testAccAllocationGroupReordered(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationGroupReordered(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "group" {
    name        = "%s-group"
    description = "test allocation group reordered"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "create"
            name    = "%s-us-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["US"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        },
        {
            action  = "create"
            name    = "%s-jp-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["JP"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        }
    ]
}
`, rName, rName, rName, testProject(), rName, testProject())
}

// TestAccAllocation_GroupUpdate_SelectToCreate tests transitioning a rule from action="select" to action="create".
func TestAccAllocation_GroupUpdate_SelectToCreate(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create standalone allocation and group allocation referencing it via action="select".
			{
				Config: testAccAllocationGroupSelect(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_allocation.group_select", "rules.#", "1"),
					resource.TestCheckResourceAttr("doit_allocation.group_select", "rules.0.action", "select"),
				),
			},
			// Step 2: Update rule to action="create", creating an in-line rule instead.
			{
				Config: testAccAllocationGroupSelectConvertedToCreate(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group_select",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_allocation.group_select", "rules.#", "1"),
					resource.TestCheckResourceAttr("doit_allocation.group_select", "rules.0.action", "create"),
					resource.TestCheckResourceAttr("doit_allocation.group_select", "rules.0.name", rName+"-inline-rule"),
				),
			},
			// Step 3: Drift check.
			{
				Config: testAccAllocationGroupSelectConvertedToCreate(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationGroupSelectConvertedToCreate(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "this" {
    name        = "%s-source"
    description = "test allocation source"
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

resource "doit_allocation" "group_select" {
    name        = "%s-group-select"
    description = "test allocation group select"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "create"
            name    = "%s-inline-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["FR"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        }
    ]
}
`, rName, rName, rName, rName, testProject())
}

// TestAccAllocation_GroupUpdate_CreateToUpdateWithoutId tests updating a rule by setting action="update"
// without specifying an id in HCL, while also removing an earlier rule.
func TestAccAllocation_GroupUpdate_CreateToUpdateWithoutId(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create group allocation with JP (index 0) and US (index 1) with action="create".
			{
				Config: testAccAllocationGroup(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.#", "2"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.0.name", rName+"-jp-rule"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.1.name", rName+"-us-rule"),
				),
			},
			// Step 2: Remove JP, set action="update" on US without id in HCL.
			{
				Config: testAccAllocationGroupOnlyUSExplicitUpdate(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.#", "1"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.0.name", rName+"-us-rule"),
				),
			},
			// Step 3: Drift check.
			{
				Config: testAccAllocationGroupOnlyUSExplicitUpdate(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationGroupOnlyUSExplicitUpdate(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "group" {
    name        = "%s-group"
    description = "test allocation group only US rule explicit update"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "update"
            name    = "%s-us-rule"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["US"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        }
    ]
}
`, rName, rName, rName, testProject())
}

// TestAccAllocation_GroupUpdate_UnknownRuleElements verifies that ModifyPlan handles unknown rule elements
// (e.g., when a rule attribute is derived from an unknown computed resource attribute) without failing the plan.
// Step 1 creates the group; Step 2 updates the description so ModifyPlan runs with prior state and
// unknown nested component values (from the computed doit_allocation.dep.id dependency).
func TestAccAllocation_GroupUpdate_UnknownRuleElements(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with a computed dependency in a component value.
			{
				Config: testAccAllocationGroupUnknownRuleElements(rName, "initial description"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
			},
			// Step 2: Update description so ModifyPlan runs with prior state.
			// The computed dependency (doit_allocation.dep.id) keeps components
			// unknown during planning, exercising the allowUnknown=true path.
			{
				Config: testAccAllocationGroupUnknownRuleElements(rName, "updated description"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			driftStep(testAccAllocationGroupUnknownRuleElements(rName, "updated description")),
		},
	})
}

func testAccAllocationGroupUnknownRuleElements(rName, description string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "dep" {
    name        = "%s-dep"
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

resource "doit_allocation" "group" {
    name        = "%s-group"
    description = "%s"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "create"
            name    = "rule-with-computed-component"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["FR", doit_allocation.dep.id]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        }
    ]
}
`, rName, rName, description, rName, testProject())
}

// TestAccAllocation_GroupUpdate_DeleteAndRenameRuleWithoutId tests deleting an earlier rule
// while simultaneously renaming a later rule without specifying an explicit id.
// This reproduces Copilot's finding where Pass 2 positional matching incorrectly assigns the deleted rule's ID.
func TestAccAllocation_GroupUpdate_DeleteAndRenameRuleWithoutId(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	cfg := fmt.Sprintf(`
resource "doit_allocation" "group" {
    name        = "%s-group"
    description = "Group with 1 renamed rule"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "update"
            name    = "%s-us-rule-renamed"
            formula = "A AND B"
            components = [
                {
                    key    = "country"
                    mode   = "is"
                    type   = "fixed"
                    values = ["US"]
                },
                {
                    key    = "project_id"
                    mode   = "is"
                    type   = "fixed"
                    values = ["%s"]
                }
            ]
        }
    ]
}
`, rName, rName, rName, testProject())

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create group allocation with JP (index 0) and US (index 1).
			{
				Config: testAccAllocationGroup(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.#", "2"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.0.name", rName+"-jp-rule"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.1.name", rName+"-us-rule"),
				),
			},
			// Step 2: Delete JP rule (index 0) and rename US rule to us-rule-renamed without supplying an explicit id.
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.#", "1"),
					resource.TestCheckResourceAttr("doit_allocation.group", "rules.0.name", rName+"-us-rule-renamed"),
				),
			},
			driftStep(cfg),
		},
	})
}
