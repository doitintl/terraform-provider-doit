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

// TestAccAllocation_ComponentFlags tests the include_null and inverse boolean
// flags on allocation rule components.
func TestAccAllocation_ComponentFlags(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAllocationComponentFlags(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("doit_allocation.flags", "id"),
					resource.TestCheckResourceAttr("doit_allocation.flags", "rules.0.components.0.include_null", "true"),
					resource.TestCheckResourceAttr("doit_allocation.flags", "rules.0.components.0.inverse", "true"),
				),
			},
			// Verify no drift on re-apply
			{
				Config: testAccAllocationComponentFlags(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationComponentFlags(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "flags" {
    name = "%s-flags"
    description = "Test allocation with component flags"
    unallocated_costs = "%s-other"
    rules = [
        {
            action = "create"
            name   = "%s-flag-rule"
            formula = "A"
            components = [
                {
                    key          = "country"
                    mode         = "is"
                    type         = "fixed"
                    values       = ["JP"]
                    include_null = true
                    inverse      = true
                }
            ]
        }
    ]
}
`, rName, rName, rName)
}

// TestAccAllocation_CaseInsensitive tests the case_insensitive flag on
// allocation rule components. Requires mode=contains|starts_with|ends_with.
func TestAccAllocation_CaseInsensitive(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAllocationCaseInsensitive(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("doit_allocation.ci", "id"),
					resource.TestCheckResourceAttr("doit_allocation.ci", "rules.0.components.0.case_insensitive", "true"),
					resource.TestCheckResourceAttr("doit_allocation.ci", "rules.0.components.0.mode", "contains"),
				),
			},
			// Verify no drift on re-apply
			{
				Config: testAccAllocationCaseInsensitive(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationCaseInsensitive(rName string) string {
	return fmt.Sprintf(`
resource "doit_allocation" "ci" {
    name = "%s-ci"
    description = "Test allocation with case-insensitive filter"
    unallocated_costs = "%s-other"
    rules = [
        {
            action = "create"
            name   = "%s-ci-rule"
            formula = "A"
            components = [
                {
                    key              = "country"
                    mode             = "contains"
                    type             = "fixed"
                    values           = ["jp"]
                    case_insensitive = true
                }
            ]
        }
    ]
}
`, rName, rName, rName)
}

// TestAccAllocation_DimensionsTypeAlias tests that the DimensionsType alias
// normalization preserves the user's configured type when the API returns
// the canonical equivalent. The alias pair tested: allocation_rule ↔ attribution.
func TestAccAllocation_DimensionsTypeAlias(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create a single-rule allocation with type "allocation_rule".
			// The API returns the canonical "attribution" in responses.
			// The normalizer should preserve "allocation_rule" in state.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "alias_src" {
    name = "%s-alias-src"
    description = "source allocation for alias test"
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

resource "doit_allocation" "alias_test" {
    name = "%s-alias"
    description = "test dimensions type alias"
    rule = {
       formula = "A"
       components = [
        {
           key    = "allocation_rule"
           mode   = "is"
           type   = "allocation_rule"
           values = [doit_allocation.alias_src.id]
         }
       ]
    }
}
`, rName, rName),
			},
			// Step 2: Drift check — verify the alias type is preserved.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "alias_src" {
    name = "%s-alias-src"
    description = "source allocation for alias test"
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

resource "doit_allocation" "alias_test" {
    name = "%s-alias"
    description = "test dimensions type alias"
    rule = {
       formula = "A"
       components = [
        {
           key    = "allocation_rule"
           mode   = "is"
           type   = "allocation_rule"
           values = [doit_allocation.alias_src.id]
         }
       ]
    }
}
`, rName, rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccAllocation_AddRemoveComponents tests adding and removing components
// to an existing allocation during an update. This exercises the index-based
// state matching in the Read path (sentinel merge, boolean flag preservation).
func TestAccAllocation_AddRemoveComponents(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with 1 component.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "comp_change" {
    name = "%s-comp-change"
    description = "test add/remove components"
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
			},
			// Step 2: Update to 2 components — add project_id.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "comp_change" {
    name = "%s-comp-change"
    description = "test add/remove components"
    rule = {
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
}
`, rName, testProject()),
			},
			// Step 3: Drift check after adding component.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "comp_change" {
    name = "%s-comp-change"
    description = "test add/remove components"
    rule = {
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
}
`, rName, testProject()),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: Back to 1 component — remove project_id.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "comp_change" {
    name = "%s-comp-change"
    description = "test add/remove components"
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
			},
			// Step 5: Drift check after removing component.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "comp_change" {
    name = "%s-comp-change"
    description = "test add/remove components"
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
		},
	})
}

// TestAccAllocation_MultipleValues tests creating a component with multiple
// values in the values list. This exercises the values list mapping more
// thoroughly than single-value tests.
func TestAccAllocation_MultipleValues(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "multi_val" {
    name = "%s-multi-val"
    description = "test multiple values"
    rule = {
       formula = "A"
       components = [
        {
           key    = "country"
           mode   = "is"
           type   = "fixed"
           values = ["JP", "US", "DE", "FR"]
         }
       ]
    }
}
`, rName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.multi_val",
						tfjsonpath.New("rule").AtMapKey("components"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("JP"),
									knownvalue.StringExact("US"),
									knownvalue.StringExact("DE"),
									knownvalue.StringExact("FR"),
								}),
							}),
						}),
					),
				},
			},
			// Drift check.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "multi_val" {
    name = "%s-multi-val"
    description = "test multiple values"
    rule = {
       formula = "A"
       components = [
        {
           key    = "country"
           mode   = "is"
           type   = "fixed"
           values = ["JP", "US", "DE", "FR"]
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
		},
	})
}

// TestAccAllocation_IncludeNullEmptyValues tests creating a component with
// include_null=true and an empty values list. This verifies the base case
// for null-inclusion without sentinel values.
func TestAccAllocation_IncludeNullEmptyValues(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "incl_null" {
    name = "%s-incl-null"
    description = "test include_null with empty values"
    rule = {
       formula = "A"
       components = [
        {
           key          = "service_description"
           mode         = "is"
           type         = "fixed"
           values       = []
           include_null = true
         }
       ]
    }
}
`, rName),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.incl_null",
						tfjsonpath.New("rule").AtMapKey("components"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"include_null": knownvalue.Bool(true),
								"values":       knownvalue.ListExact([]knownvalue.Check{}),
							}),
						}),
					),
				},
			},
			// Drift check.
			{
				Config: fmt.Sprintf(`
resource "doit_allocation" "incl_null" {
    name = "%s-incl-null"
    description = "test include_null with empty values"
    rule = {
       formula = "A"
       components = [
        {
           key          = "service_description"
           mode         = "is"
           type         = "fixed"
           values       = []
           include_null = true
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
		},
	})
}
