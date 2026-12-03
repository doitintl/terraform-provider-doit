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

const splitGroupAddr = "doit_allocation.split_group"

// testAccAllocationSplitsConfig declares three single allocations and a group that
// selects the given ones (by resource name: "a", "b", "c"), with the given extra
// group attributes (splits, description) as raw HCL.
func testAccAllocationSplitsConfig(rName string, members []string, groupBody string) string {
	rules := ""
	for _, m := range members {
		rules += fmt.Sprintf("    { action = \"select\", id = doit_allocation.%s.id },\n", m)
	}
	return fmt.Sprintf(`
resource "doit_allocation" "a" {
  name        = "%[1]s-split-a"
  description = "split member a"
  rule = {
    formula    = "A"
    components = [{ key = "country", mode = "is", type = "fixed", values = ["JP"] }]
  }
}

resource "doit_allocation" "b" {
  name        = "%[1]s-split-b"
  description = "split member b"
  rule = {
    formula    = "A"
    components = [{ key = "country", mode = "is", type = "fixed", values = ["US"] }]
  }
}

resource "doit_allocation" "c" {
  name        = "%[1]s-split-c"
  description = "split member c"
  rule = {
    formula    = "A"
    components = [{ key = "country", mode = "is", type = "fixed", values = ["DE"] }]
  }
}

resource "doit_allocation" "split_group" {
  name              = "%[1]s-split-group"
  unallocated_costs = "Other"
  rules = [
%[2]s  ]
%[3]s
}
`, rName, rules, groupBody)
}

// Proportional split of a (weighted by usage) to b and c, and a custom split of the
// unallocated costs to b and c.
const testAccSplitsInitial = `
  description = "split group"
  splits = [
    {
      mode   = "proportional"
      driver = { type = "basic", value = "usage" }
      origin = { type = "allocation_rule", id = doit_allocation.a.id }
      targets = [
        { type = "allocation_rule", id = doit_allocation.b.id },
        { type = "allocation_rule", id = doit_allocation.c.id },
      ]
    },
    {
      mode   = "custom"
      origin = { type = "unallocated" }
      targets = [
        { type = "allocation_rule", id = doit_allocation.b.id, value = 0.3 },
        { type = "allocation_rule", id = doit_allocation.c.id, value = 0.7 },
      ]
    },
  ]
`

// One split at index 0 that drops the driver and the origin id and adds values,
// so the clearing modifiers must plan the stored driver and id as null.
const testAccSplitsCustomFromUnallocated = `
  description = "split group"
  splits = [
    {
      mode   = "custom"
      origin = { type = "unallocated" }
      targets = [
        { type = "allocation_rule", id = doit_allocation.b.id, value = 0.5 },
        { type = "allocation_rule", id = doit_allocation.c.id, value = 0.5 },
      ]
    },
  ]
`

// The same targets without values (even mode), and an unallocated target.
const testAccSplitsEvenFromA = `
  description = "split group"
  splits = [
    {
      mode   = "even"
      origin = { type = "allocation_rule", id = doit_allocation.a.id }
      targets = [
        { type = "allocation_rule", id = doit_allocation.b.id },
        { type = "unallocated" },
      ]
    },
  ]
`

func splitsState(path ...any) tfjsonpath.Path {
	p := tfjsonpath.New("splits")
	for _, step := range path {
		switch s := step.(type) {
		case int:
			p = p.AtSliceIndex(s)
		case string:
			p = p.AtMapKey(s)
		}
	}
	return p
}

func expectSplit(path []any, check knownvalue.Check) statecheck.StateCheck {
	return statecheck.ExpectKnownValue(splitGroupAddr, splitsState(path...), check)
}

func emptyPlanStep(config string) resource.TestStep {
	return resource.TestStep{
		Config: config,
		ConfigPlanChecks: resource.ConfigPlanChecks{
			PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
		},
	}
}

func TestAccAllocation_Splits(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	all := []string{"a", "b", "c"}
	initial := testAccAllocationSplitsConfig(rName, all, testAccSplitsInitial)
	customFromUnallocated := testAccAllocationSplitsConfig(rName, all, testAccSplitsCustomFromUnallocated)
	evenFromA := testAccAllocationSplitsConfig(rName, all, testAccSplitsEvenFromA)
	removed := testAccAllocationSplitsConfig(rName, all, `  description = "split group"`)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Create the group with its rules and splits in one request.
			{
				Config: initial,
				ConfigStateChecks: []statecheck.StateCheck{
					expectSplit([]any{0, "mode"}, knownvalue.StringExact("proportional")),
					expectSplit([]any{0, "driver"}, knownvalue.ObjectExact(map[string]knownvalue.Check{
						"type": knownvalue.StringExact("basic"), "value": knownvalue.StringExact("usage"),
					})),
					expectSplit([]any{0, "targets", 0, "value"}, knownvalue.Null()),
					expectSplit([]any{1, "driver"}, knownvalue.Null()),
					expectSplit([]any{1, "origin"}, knownvalue.ObjectExact(map[string]knownvalue.Check{
						"type": knownvalue.StringExact("unallocated"), "id": knownvalue.Null(),
					})),
					expectSplit([]any{1, "targets", 0, "value"}, knownvalue.Float64Exact(0.3)),
					expectSplit([]any{1, "targets", 1, "value"}, knownvalue.Float64Exact(0.7)),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(splitGroupAddr, "splits.0.origin.id", "doit_allocation.a", "id"),
					resource.TestCheckResourceAttrPair(splitGroupAddr, "splits.0.targets.1.id", "doit_allocation.c", "id"),
					resource.TestCheckResourceAttrPair(splitGroupAddr, "splits.1.targets.0.id", "doit_allocation.b", "id"),
				),
			},
			emptyPlanStep(initial),
			// The data source reads the same splits.
			{
				Config: initial + `
data "doit_allocation" "split_group" {
  id = doit_allocation.split_group.id
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_allocation.split_group", tfjsonpath.New("splits"), knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"mode": knownvalue.StringExact("proportional"),
							"driver": knownvalue.ObjectExact(map[string]knownvalue.Check{
								"type": knownvalue.StringExact("basic"), "value": knownvalue.StringExact("usage"),
							}),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"mode":   knownvalue.StringExact("custom"),
							"driver": knownvalue.Null(),
							"targets": knownvalue.ListExact([]knownvalue.Check{
								knownvalue.ObjectPartial(map[string]knownvalue.Check{"value": knownvalue.Float64Exact(0.3)}),
								knownvalue.ObjectPartial(map[string]knownvalue.Check{"value": knownvalue.Float64Exact(0.7)}),
							}),
						}),
					})),
				},
				Check: resource.TestCheckResourceAttrPair("data.doit_allocation.split_group", "splits.0.origin.id", "doit_allocation.a", "id"),
			},
			{
				ResourceName:            splitGroupAddr,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"update_time", "rules"},
			},
			{
				ResourceName:    splitGroupAddr,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			// Drop the driver, the origin id and the second split; add values.
			{
				Config: customFromUnallocated,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(splitGroupAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(splitGroupAddr, splitsState(0, "driver"), knownvalue.Null()),
						plancheck.ExpectKnownValue(splitGroupAddr, splitsState(0, "origin", "id"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(splitGroupAddr, tfjsonpath.New("splits"), knownvalue.ListSizeExact(1)),
					expectSplit([]any{0, "driver"}, knownvalue.Null()),
					expectSplit([]any{0, "origin", "id"}, knownvalue.Null()),
					expectSplit([]any{0, "targets", 0, "value"}, knownvalue.Float64Exact(0.5)),
				},
			},
			emptyPlanStep(customFromUnallocated),
			// Drop the values (even mode) and name an allocation_rule origin again.
			{
				Config: evenFromA,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(splitGroupAddr, splitsState(0, "targets", 0, "value"), knownvalue.Null()),
						plancheck.ExpectKnownValue(splitGroupAddr, splitsState(0, "targets", 1, "id"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					expectSplit([]any{0, "mode"}, knownvalue.StringExact("even")),
					expectSplit([]any{0, "targets", 0, "value"}, knownvalue.Null()),
					expectSplit([]any{0, "targets", 1}, knownvalue.ObjectExact(map[string]knownvalue.Check{
						"type": knownvalue.StringExact("unallocated"), "id": knownvalue.Null(), "value": knownvalue.Null(),
					})),
				},
				Check: resource.TestCheckResourceAttrPair(splitGroupAddr, "splits.0.origin.id", "doit_allocation.a", "id"),
			},
			emptyPlanStep(evenFromA),
			// Removing the attribute removes the splits.
			{
				Config: removed,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(splitGroupAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(splitGroupAddr, tfjsonpath.New("splits"), knownvalue.ListExact([]knownvalue.Check{})),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(splitGroupAddr, tfjsonpath.New("splits"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			emptyPlanStep(removed),
		},
	})
}

// Removing splits in the same step as another change still removes them, and a
// rule can leave the group together with the splits that reference it, or join it
// together with a split that targets it.
func TestAccAllocation_Splits_WithOtherChanges(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	all := []string{"a", "b", "c"}
	initial := testAccAllocationSplitsConfig(rName, all, testAccSplitsInitial)
	removedWithDescription := testAccAllocationSplitsConfig(rName, all, `  description = "split group, changed"`)
	withoutC := testAccAllocationSplitsConfig(rName, []string{"a", "b"}, `
  description = "split group, changed"
  splits = [
    {
      mode    = "even"
      origin  = { type = "allocation_rule", id = doit_allocation.a.id }
      targets = [{ type = "allocation_rule", id = doit_allocation.b.id }]
    },
  ]
`)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: initial},
			{
				Config: removedWithDescription,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(splitGroupAddr, tfjsonpath.New("splits"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(splitGroupAddr, tfjsonpath.New("description"), knownvalue.StringExact("split group, changed")),
				},
			},
			emptyPlanStep(removedWithDescription),
			// Restore the splits, which reference c.
			{Config: initial},
			// Remove c from the group and replace the splits that reference it in one update.
			{
				Config: withoutC,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(splitGroupAddr, tfjsonpath.New("rules"), knownvalue.ListSizeExact(2)),
					statecheck.ExpectKnownValue(splitGroupAddr, tfjsonpath.New("splits"), knownvalue.ListSizeExact(1)),
				},
			},
			emptyPlanStep(withoutC),
			// Add c back together with splits that target it.
			{Config: initial},
			emptyPlanStep(initial),
		},
	})
}

// A group without splits reads as [], an explicit [] plans no change, and a single
// allocation keeps splits null (so its generated configuration has none).
func TestAccAllocation_Splits_OmittedAndEmpty(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	all := []string{"a", "b"}
	omitted := testAccAllocationSplitsConfig(rName, all, `  description = "split group"`)
	empty := testAccAllocationSplitsConfig(rName, all, `
  description = "split group"
  splits      = []
`)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: omitted,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(splitGroupAddr, tfjsonpath.New("splits"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue("doit_allocation.a", tfjsonpath.New("splits"), knownvalue.Null()),
				},
			},
			emptyPlanStep(omitted),
			emptyPlanStep(empty),
			{
				ResourceName:    splitGroupAddr,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			{
				ResourceName:    "doit_allocation.a",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// Configuration the API would reject fails at plan time.
func TestAccAllocation_Splits_Validation(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	single := func(body string) string {
		return fmt.Sprintf(`
resource "doit_allocation" "single" {
  name        = "%s-split-single"
  description = "split validation"
  rule = {
    formula    = "A"
    components = [{ key = "country", mode = "is", type = "fixed", values = ["JP"] }]
  }
%s
}
`, rName, body)
	}
	group := func(splits string) string {
		return fmt.Sprintf(`
resource "doit_allocation" "group" {
  name              = "%s-split-group-invalid"
  description       = "split validation"
  unallocated_costs = "Other"
  rules             = [{ action = "select", id = "member-a" }, { action = "select", id = "member-b" }]
  splits            = [%s]
}
`, rName, splits)
	}

	steps := []resource.TestStep{
		{Config: single(`  splits = []`), ExpectError: regexp.MustCompile(`Invalid Attribute Combination`)},
		{
			Config:      group(`{ mode = "even", driver = { type = "basic", value = "cost" }, origin = { type = "unallocated" }, targets = [{ type = "allocation_rule", id = "member-a" }] }`),
			ExpectError: regexp.MustCompile(`Invalid Allocation Split\n`),
		},
		{
			Config:      group(`{ mode = "even", origin = { type = "allocation_rule" }, targets = [{ type = "allocation_rule", id = "member-a" }] }`),
			ExpectError: regexp.MustCompile(`Missing Allocation Split Rule ID`),
		},
		{
			Config:      group(`{ mode = "even", origin = { type = "unallocated" }, targets = [{ type = "unallocated", id = "member-a" }] }`),
			ExpectError: regexp.MustCompile(`Invalid Allocation Split Rule ID`),
		},
		{
			Config:      group(`{ mode = "custom", origin = { type = "unallocated" }, targets = [{ type = "allocation_rule", id = "member-a" }] }`),
			ExpectError: regexp.MustCompile(`Missing Allocation Split Target Value`),
		},
		{
			Config:      group(`{ mode = "proportional", origin = { type = "unallocated" }, targets = [{ type = "allocation_rule", id = "member-a", value = 1 }] }`),
			ExpectError: regexp.MustCompile(`Invalid Allocation Split Target Value`),
		},
	}
	// The API treats an empty id as no id and rejects it on an allocation_rule target.
	steps = append(steps, resource.TestStep{
		Config:      group(`{ mode = "even", origin = { type = "unallocated" }, targets = [{ type = "allocation_rule", id = "" }] }`),
		ExpectError: regexp.MustCompile(`Missing Allocation Split Rule ID`),
	})
	// A null split or target never reaches the request builder: the framework rejects
	// the element's missing required attributes at plan time.
	steps = append(steps,
		resource.TestStep{
			Config:      group(`null`),
			ExpectError: regexp.MustCompile(`Missing Configuration for Required Attribute`),
		},
		resource.TestStep{
			Config:      group(`{ mode = "even", origin = { type = "unallocated" }, targets = [null] }`),
			ExpectError: regexp.MustCompile(`Missing Configuration for Required Attribute`),
		},
	)
	for i := range steps {
		steps[i].PlanOnly = true
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps:                    steps,
	})
}

// Required split fields that are unknown at plan time (here from terraform_data) are
// known when the update is sent: the validator defers them at plan time, and the
// group is created with the resolved values.
func TestAccAllocation_Splits_UnknownAtPlan(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	cfg := `
resource "terraform_data" "mode" {
  input = "even"
}

resource "terraform_data" "origin_type" {
  input = "unallocated"
}
` + testAccAllocationSplitsConfig(rName, []string{"a", "b"}, `
  description = "split group"
  splits = [{
    mode    = terraform_data.mode.output
    origin  = { type = terraform_data.origin_type.output }
    targets = [{ type = "allocation_rule", id = doit_allocation.b.id }]
  }]
`)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue(splitGroupAddr, splitsState(0, "mode")),
						plancheck.ExpectUnknownValue(splitGroupAddr, splitsState(0, "origin", "type")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					expectSplit([]any{0, "mode"}, knownvalue.StringExact("even")),
					expectSplit([]any{0, "origin"}, knownvalue.ObjectExact(map[string]knownvalue.Check{
						"type": knownvalue.StringExact("unallocated"), "id": knownvalue.Null(),
					})),
				},
			},
			emptyPlanStep(cfg),
		},
	})
}
