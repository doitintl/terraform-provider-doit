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

func TestAccAllocation_Validation(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationValidation(rName),
				ExpectError: regexp.MustCompile("Invalid Attribute Combination"),
			},
		},
	})
}

func TestAccAllocation_InverseRulesPath(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with inverse=true via rules[]
			{
				Config: testAccAllocationInverseRulesPath(rName, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("doit_allocation.inv_rules", "id"),
					resource.TestCheckResourceAttr("doit_allocation.inv_rules", "rules.0.components.0.inverse", "true"),
				),
			},
			// Step 2: Drift check — plan should be empty
			{
				Config: testAccAllocationInverseRulesPath(rName, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationInverseRulesPath(rName string, inverse bool) string {
	return fmt.Sprintf(`
resource "doit_allocation" "inv_rules" {
    name              = "%s-inv-rules"
    description       = "test allocation group with inverse via rules path"
    unallocated_costs = "%s-other"
    rules = [
        {
            action  = "create"
            name    = "%s-inv-rule"
            formula = "A"
            components = [
                {
                    key     = "country"
                    mode    = "is"
                    type    = "fixed"
                    values  = ["JP"]
                    inverse = %t
                }
            ]
        }
    ]
}
`, rName, rName, rName, inverse)
}

func TestAccAllocation_UnallocatedCosts_RequiredWithRules(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationGroupMissingUnallocatedCosts(rName),
				ExpectError: regexp.MustCompile("Invalid Attribute Combination"),
			},
		},
	})
}

func TestAccAllocation_UnallocatedCosts_ConflictsWithRule(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationSingleWithUnallocatedCosts(rName),
				ExpectError: regexp.MustCompile("Invalid Attribute Combination"),
			},
		},
	})
}

func testAccAllocationValidation(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "validation" {
    name = "%s-validation"
	description = "test allocation validation"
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
    rules = [
        {
            action = "create"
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
    ]
}
`, rName)
}

func testAccAllocationGroupMissingUnallocatedCosts(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "group_missing_unallocated" {
    name = "%s-group-missing"
	description = "test allocation group missing unallocated_costs"
    rules = [
        {
            action = "create"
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
`, rName)
}

func testAccAllocationSingleWithUnallocatedCosts(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "single_with_unallocated" {
    name = "%s-single-unallocated"
	description = "test allocation single with unallocated_costs"
    unallocated_costs = "Other"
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
}

// TestAccAllocation_MissingNameInCreateAction tests that rules with action="create"
// are rejected at plan time if they don't have a "name" field.
func TestAccAllocation_MissingNameInCreateAction(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationGroupMissingName(rName),
				ExpectError: regexp.MustCompile(`'name' is required when action is 'create'`),
			},
		},
	})
}

func testAccAllocationGroupMissingName(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "missing_name" {
    name = "%s-missing-name"
	description = "test allocation group missing name in rule"
    unallocated_costs = "Other"
    rules = [
        {
            action = "create"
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
`, rName)
}

// TestAccAllocation_InverseLifecycle comprehensively tests the "inverse" attribute
// through its full lifecycle: create with true, drift check, toggle to false, toggle
// back to true, and import + drift check. This verifies that:
//   - The provider correctly sends inverse=true to the API.
//   - The Read path detects real API values (no masking from prior state).
//   - No "Provider produced inconsistent result" errors occur in any transition.
func TestAccAllocation_InverseLifecycle(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with inverse=true.
			{
				Config: testAccAllocationInverseLifecycle(rName, true),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.inv_lifecycle",
						tfjsonpath.New("rule").AtMapKey("components"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"inverse": knownvalue.Bool(true),
							}),
						}),
					),
				},
			},
			// Step 2: Drift check — re-apply same config, expect no changes.
			{
				Config: testAccAllocationInverseLifecycle(rName, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Update to inverse=false.
			{
				Config: testAccAllocationInverseLifecycle(rName, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.inv_lifecycle",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.inv_lifecycle",
						tfjsonpath.New("rule").AtMapKey("components"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"inverse": knownvalue.Bool(false),
							}),
						}),
					),
				},
			},
			// Step 4: Drift check after update to false.
			{
				Config: testAccAllocationInverseLifecycle(rName, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 5: Update back to inverse=true.
			{
				Config: testAccAllocationInverseLifecycle(rName, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.inv_lifecycle",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.inv_lifecycle",
						tfjsonpath.New("rule").AtMapKey("components"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"inverse": knownvalue.Bool(true),
							}),
						}),
					),
				},
			},
			// Step 6: Drift check after update to true.
			{
				Config: testAccAllocationInverseLifecycle(rName, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 7: Import + verify state.
			{
				ResourceName:      "doit_allocation.inv_lifecycle",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"update_time", // Computed field that changes on each modification
				},
			},
			importGeneratedConfigStep("doit_allocation.inv_lifecycle"),
			// Step 8: Drift check after import.
			{
				Config: testAccAllocationInverseLifecycle(rName, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationInverseLifecycle(rName string, inverse bool) string {
	return fmt.Sprintf(`
resource "doit_allocation" "inv_lifecycle" {
    name        = "%s-inv-lifecycle"
    description = "Test allocation inverse lifecycle"
    rule = {
       formula = "A"
       components = [
        {
           key     = "country"
           mode    = "is"
           type    = "fixed"
           values  = ["JP"]
           inverse = %t
         }
       ]
    }
}
`, rName, inverse)
}

// TestAccAllocation_ListAttributes_EmptyRules tests that an empty rules list
// is blocked by the validator. The provider correctly handles empty lists
// (returns empty list even when API returns nil), but the validator guides
// users toward omitting the attribute instead, which is cleaner.
func TestAccAllocation_ListAttributes_EmptyRules(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationWithEmptyRules(rName),
				ExpectError: regexp.MustCompile(`Invalid Rules Configuration|rules cannot be empty`),
			},
		},
	})
}

func testAccAllocationWithEmptyRules(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "this" {
    name        = "%s-empty-rules"
    description = "test allocation with empty rules"
    unallocated_costs = "Other"
    rules = []
}
`, rName)
}

// TestAccAllocation_ListAttributes_EmptyComponents tests that an empty components list
// in a rule is rejected - the formula validation fails without valid components.
func TestAccAllocation_ListAttributes_EmptyComponents(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationWithEmptyComponents(rName),
				ExpectError: regexp.MustCompile(`formula validation failed|components|required|empty`),
			},
		},
	})
}

func testAccAllocationWithEmptyComponents(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "this" {
    name        = "%s-empty-components"
    description = "test allocation with empty components"
    rule = {
       formula = "A"
       components = []
    }
}
`, rName)
}

// TestAccAllocation_ListAttributes_OmittedRulesAndRule tests that omitting both
// rule and rules produces an error.
func TestAccAllocation_ListAttributes_OmittedRulesAndRule(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationWithOmittedRulesAndRule(rName),
				ExpectError: regexp.MustCompile(`rule|required|expected`),
			},
		},
	})
}

func testAccAllocationWithOmittedRulesAndRule(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "this" {
    name        = "%s-no-rules"
    description = "test allocation with no rule or rules"
    # Both rule and rules omitted - should fail
}
`, rName)
}

// TestAccAllocation_NestedAllocationRule tests that an allocation can reference
// another allocation using the "allocation_rule" dimension type. This creates
// a base allocation, then a second allocation whose rule references the first.
func TestAccAllocation_NestedAllocationRule(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAllocationNestedRule(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.nested",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.nested",
						tfjsonpath.New("allocation_type"),
						knownvalue.StringExact("single")),
				},
			},
			// Step 2: Re-apply - verify no drift
			{
				Config: testAccAllocationNestedRule(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				ResourceName:      "doit_allocation.nested",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"update_time", // Computed field that changes on each modification
				},
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    "doit_allocation.nested",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

func testAccAllocationNestedRule(rName string) string {
	return fmt.Sprintf(`
# Base allocation that will be referenced by the nested allocation
resource "doit_allocation" "base" {
    name        = "%s-base"
    description = "base allocation for nesting test"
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

# Nested allocation that references the base allocation using allocation_rule type
resource "doit_allocation" "nested" {
    name        = "%s-nested"
    description = "nested allocation referencing base"
    rule = {
       formula = "A"
       components = [
        {
           key    = "allocation_rule"
           mode   = "is"
           type   = "allocation_rule"
           values = [doit_allocation.base.id]
         }
       ]
    }
}
`, rName, testProject(), rName)
}

// TestAccAllocation_NestedAllocationRule_InvalidMode tests that using an unsupported
// mode with type="allocation_rule" is rejected at plan time by the validator.
func TestAccAllocation_NestedAllocationRule_InvalidMode(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationNestedRuleInvalidMode(rName),
				ExpectError: regexp.MustCompile(`Invalid Allocation Rule Component`),
			},
		},
	})
}

func testAccAllocationNestedRuleInvalidMode(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "invalid_nested" {
    name        = "%s-invalid-nested"
    description = "nested allocation with invalid mode"
    rule = {
       formula = "A"
       components = [
        {
           key    = "allocation_rule"
           mode   = "starts_with"
           type   = "allocation_rule"
           values = ["some-allocation-id"]
         }
       ]
    }
}
`, rName)
}

// TestAccAllocation_InverseWithMultipleComponents tests that a single allocation
// carrying several components resolves each component's inverse flag
// independently, with no cross-contamination between them.
func TestAccAllocation_InverseWithMultipleComponents(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with 3 components:
			//   A: no inverse (default false)
			//   B: inverse = true
			//   C: inverse = true on a different dimension
			{
				Config: testAccAllocationInverseMultiComponent(rName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.inv_multi",
						tfjsonpath.New("rule").AtMapKey("components"),
						knownvalue.ListExact([]knownvalue.Check{
							// A: default inverse=false
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"key":     knownvalue.StringExact("country"),
								"inverse": knownvalue.Bool(false),
							}),
							// B: inverse=true
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"key":     knownvalue.StringExact("service_description"),
								"inverse": knownvalue.Bool(true),
							}),
							// C: inverse=true on a different dimension
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"key":     knownvalue.StringExact("project_id"),
								"inverse": knownvalue.Bool(true),
							}),
						}),
					),
				},
			},
			// Step 2: Drift check.
			{
				Config: testAccAllocationInverseMultiComponent(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationInverseMultiComponent(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "inv_multi" {
    name        = "%s-inv-multi"
    description = "Test allocation with multiple inverse components"
    rule = {
       formula = "A AND B AND C"
       components = [
        {
           key    = "country"
           mode   = "is"
           type   = "fixed"
           values = ["JP"]
        },
        {
           key     = "service_description"
           mode    = "is"
           type    = "fixed"
           values  = ["AmazonCloudWatch"]
           inverse = true
        },
        {
           key     = "project_id"
           mode    = "is"
           type    = "fixed"
           values  = ["%s"]
           inverse = true
        }
       ]
    }
}
`, rName, testProject())
}
