package provider_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"uuid"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const testCustomMetricAddr = "doit_custom_metric.this"

// customMetricVariable is one entry of variables in a test configuration.
type customMetricVariable struct {
	metricType string
	value      string
	allocation string // "a" or "b": the test allocation the variable measures
	attrs      string // extra attribute lines of the variable (combine_as, data_window, ...)
}

// with returns the variable with extra attribute lines.
func (v customMetricVariable) with(attrs string) customMetricVariable {
	v.attrs = attrs
	return v
}

// testAccCustomMetricConfig returns two single allocations and a custom metric
// with the given attributes. extra holds optional attribute lines
// (description, unit_type, decimals) and may be empty.
func testAccCustomMetricConfig(name, formula string, variables []customMetricVariable, extra string) string {
	var vars strings.Builder
	for _, v := range variables {
		fmt.Fprintf(&vars, `    {
      metric        = { type = %q, value = %q }
      allocation_id = doit_allocation.%s.id
%s    },
`, v.metricType, v.value, v.allocation, v.attrs)
	}

	return fmt.Sprintf(`
resource "doit_allocation" "a" {
  name        = "%[1]s-a"
  description = "custom metric test allocation"
  rule = {
    formula = "A"
    components = [
      { key = "country", mode = "is", type = "fixed", values = ["JP"] },
    ]
  }
}

resource "doit_allocation" "b" {
  name        = "%[1]s-b"
  description = "custom metric test allocation"
  rule = {
    formula = "A"
    components = [
      { key = "country", mode = "is", type = "fixed", values = ["DE"] },
    ]
  }
}

resource "doit_custom_metric" "this" {
  name    = %[1]q
  formula = %[2]q
  variables = [
%[3]s  ]
%[4]s
}
`, name, formula, vars.String(), extra)
}

var (
	testCustomMetricCostA     = customMetricVariable{metricType: "basic", value: "cost", allocation: "a"}
	testCustomMetricUsageB    = customMetricVariable{metricType: "basic", value: "usage", allocation: "b"}
	testCustomMetricExtendedB = customMetricVariable{metricType: "extended", value: "amortized_cost", allocation: "b"}
	testCustomMetricSavingsA  = customMetricVariable{metricType: "basic", value: "savings", allocation: "a"}
)

// knownVariable checks one variables element: its letter, metric and the
// allocation it measures.
func knownVariable(letter, metricType, value string) knownvalue.Check {
	return knownvalue.ObjectPartial(map[string]knownvalue.Check{
		"letter": knownvalue.StringExact(letter),
		"metric": knownvalue.ObjectExact(map[string]knownvalue.Check{
			"type":  knownvalue.StringExact(metricType),
			"value": knownvalue.StringExact(value),
		}),
		"allocation_id": knownvalue.NotNull(),
	})
}

// TestAccCustomMetric_Basic creates a metric with every attribute set, then
// reorders, adds and removes variables. The letters follow the list order and
// are known at plan time.
func TestAccCustomMetric_Basic(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-cm")

	create := testAccCustomMetricConfig(rName, "A / B",
		[]customMetricVariable{testCustomMetricCostA, testCustomMetricExtendedB},
		`  description = "Cost per amortized cost"
  unit_type   = "percentage"
  decimals    = { min = 0, max = 2 }`)
	reordered := testAccCustomMetricConfig(rName+"-upd", "B / A",
		[]customMetricVariable{testCustomMetricExtendedB, testCustomMetricCostA},
		`  description = "Updated"
  unit_type   = "currency"
  decimals    = { min = 1, max = 3 }`)
	added := testAccCustomMetricConfig(rName+"-upd", "(B - C) / A",
		[]customMetricVariable{testCustomMetricExtendedB, testCustomMetricCostA, testCustomMetricSavingsA},
		`  description = "Updated"
  unit_type   = "currency"
  decimals    = { min = 1, max = 3 }`)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create
			{
				Config: create,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionCreate),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(0).AtMapKey("letter"), knownvalue.StringExact("A")),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(1).AtMapKey("letter"), knownvalue.StringExact("B")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("name"), knownvalue.StringExact(rName)),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("description"), knownvalue.StringExact("Cost per amortized cost")),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("formula"), knownvalue.StringExact("A / B")),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("unit_type"), knownvalue.StringExact("percentage")),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("decimals"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"min": knownvalue.Int64Exact(0),
						"max": knownvalue.Int64Exact(2),
					})),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables"), knownvalue.ListExact([]knownvalue.Check{
						knownVariable("A", "basic", "cost"),
						knownVariable("B", "extended", "amortized_cost"),
					})),
					statecheck.CompareValuePairs(
						testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(0).AtMapKey("allocation_id"),
						"doit_allocation.a", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("etag"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("owner"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("create_time"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("update_time"), knownvalue.NotNull()),
				},
				Check: testAccCheckCustomMetricEtagCurrent(t),
			},
			// Step 2: Drift check
			expectEmptyPlanStep(create),
			// Step 3: Rename, reorder the variables and change every optional attribute
			{
				Config: reordered,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables"), knownvalue.ListExact([]knownvalue.Check{
							knownVariable("A", "extended", "amortized_cost"),
							knownVariable("B", "basic", "cost"),
						})),
						plancheck.ExpectUnknownValue(testCustomMetricAddr, tfjsonpath.New("etag")),
						plancheck.ExpectUnknownValue(testCustomMetricAddr, tfjsonpath.New("update_time")),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("id"), knownvalue.NotNull()),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("owner"), knownvalue.NotNull()),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("create_time"), knownvalue.NotNull()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("name"), knownvalue.StringExact(rName+"-upd")),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("formula"), knownvalue.StringExact("B / A")),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("unit_type"), knownvalue.StringExact("currency")),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("decimals"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"min": knownvalue.Int64Exact(1),
						"max": knownvalue.Int64Exact(3),
					})),
					statecheck.CompareValuePairs(
						testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(1).AtMapKey("allocation_id"),
						"doit_allocation.a", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
				},
				Check: testAccCheckCustomMetricEtagCurrent(t),
			},
			// Step 4: Drift check
			expectEmptyPlanStep(reordered),
			// Step 5: Add a third variable
			{
				Config: added,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(2).AtMapKey("letter"), knownvalue.StringExact("C")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables"), knownvalue.ListExact([]knownvalue.Check{
						knownVariable("A", "extended", "amortized_cost"),
						knownVariable("B", "basic", "cost"),
						knownVariable("C", "basic", "savings"),
					})),
				},
			},
			// Step 6: Drift check
			expectEmptyPlanStep(added),
			// Step 7: Remove it again
			{
				Config: reordered,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables"), knownvalue.ListExact([]knownvalue.Check{
						knownVariable("A", "extended", "amortized_cost"),
						knownVariable("B", "basic", "cost"),
					})),
				},
			},
			// Step 8: Drift check
			expectEmptyPlanStep(reordered),
		},
	})
}

// TestAccCustomMetric_OmittedOptional omits description, unit_type and
// decimals: they resolve to "", "number" and null without drift.
func TestAccCustomMetric_OmittedOptional(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-cm-omit")
	config := testAccCustomMetricConfig(rName, "A", []customMetricVariable{testCustomMetricCostA}, "")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("description"), knownvalue.StringExact("")),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("unit_type"), knownvalue.StringExact("number")),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("decimals"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables"), knownvalue.ListExact([]knownvalue.Check{
						knownVariable("A", "basic", "cost"),
					})),
				},
			},
			expectEmptyPlanStep(config),
		},
	})
}

// TestAccCustomMetric_DecimalsLifecycle sets decimals, removes it on its own,
// then sets it again and removes it in the same step as a name change.
func TestAccCustomMetric_DecimalsLifecycle(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-cm-dec")
	vars := []customMetricVariable{testCustomMetricCostA}
	withDecimals := testAccCustomMetricConfig(rName, "A", vars, `  decimals = { min = 2, max = 2 }`)
	without := testAccCustomMetricConfig(rName, "A", vars, "")
	withDecimalsRenamed := testAccCustomMetricConfig(rName+"-2", "A", vars, `  decimals = { min = 0, max = 4 }`)
	withoutRenamed := testAccCustomMetricConfig(rName+"-3", "A", vars, "")

	decimalsNull := statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("decimals"), knownvalue.Null())

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with decimals
			{
				Config: withDecimals,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("decimals"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"min": knownvalue.Int64Exact(2),
						"max": knownvalue.Int64Exact(2),
					})),
				},
			},
			// Step 2: Drift check
			expectEmptyPlanStep(withDecimals),
			// Step 3: Remove decimals
			{
				Config: without,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("decimals"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{decimalsNull},
				Check:             testAccCheckCustomMetricDecimalsNullInAPI(t),
			},
			// Step 4: Drift check
			expectEmptyPlanStep(without),
			// Step 5: Set decimals again together with a rename
			{
				Config: withDecimalsRenamed,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("decimals"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"min": knownvalue.Int64Exact(0),
						"max": knownvalue.Int64Exact(4),
					})),
				},
			},
			// Step 6: Remove decimals together with a rename
			{
				Config: withoutRenamed,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("decimals"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					decimalsNull,
					statecheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("name"), knownvalue.StringExact(rName+"-3")),
				},
				Check: testAccCheckCustomMetricDecimalsNullInAPI(t),
			},
			// Step 7: Drift check
			expectEmptyPlanStep(withoutRenamed),
		},
	})
}

// An update whose only change comes from the decimals clearing modifier
// (Terraform proposed the stored value) must still plan etag and update_time
// unknown, or state keeps the old etag and the next update without refresh
// fails with 412.
func TestAccCustomMetric_ClearOnlyUpdateRefreshesEtag(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-cm-etag")
	vars := []customMetricVariable{testCustomMetricCostA}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: testAccCustomMetricConfig(rName, "A", vars, `  decimals = { min = 0, max = 2 }`)},
			{
				Config: testAccCustomMetricConfig(rName, "A", vars, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(testCustomMetricAddr, tfjsonpath.New("etag")),
						plancheck.ExpectUnknownValue(testCustomMetricAddr, tfjsonpath.New("update_time")),
					},
				},
				Check: testAccCheckCustomMetricEtagCurrent(t),
			},
			driftStep(testAccCustomMetricConfig(rName, "A", vars, "")),
		},
	})
}

// testAccCustomMetricVariableAttr checks one attribute of the first variable.
func testAccCustomMetricVariableAttr(index int, name string, check knownvalue.Check) statecheck.StateCheck {
	return statecheck.ExpectKnownValue(testCustomMetricAddr,
		tfjsonpath.New("variables").AtSliceIndex(index).AtMapKey(name), check)
}

// TestAccCustomMetric_RollingWindowLifecycle sets a rolling window with a day
// filter, changes and clears the filter (alone and together with a sibling
// change), switches to the window_length/window_unit spelling and back to the
// report interval. The pair follows data_window, and nothing drifts.
func TestAccCustomMetric_RollingWindowLifecycle(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-cm-win")
	config := func(name, attrs string) string {
		return testAccCustomMetricConfig(name, "A", []customMetricVariable{testCustomMetricCostA.with(attrs)}, "")
	}

	weekend := config(rName, `      data_window  = "rollingWindow"
      days_of_week = ["saturday", "sunday"]
`)
	monday := config(rName, `      data_window  = "rollingWindow"
      days_of_week = ["monday"]
`)
	noDays := config(rName, `      data_window = "rollingWindow"
`)
	pairOnly := config(rName, `      window_length = 7
      window_unit   = "day"
`)
	mondayRenamed := config(rName+"-2", `      data_window  = "rollingWindow"
      days_of_week = ["monday"]
`)
	noDaysRenamed := config(rName+"-3", `      data_window = "rollingWindow"
`)
	reportInterval := config(rName+"-3", "")

	rolling := []statecheck.StateCheck{
		testAccCustomMetricVariableAttr(0, "data_window", knownvalue.StringExact("rollingWindow")),
		testAccCustomMetricVariableAttr(0, "window_length", knownvalue.Int64Exact(7)),
		testAccCustomMetricVariableAttr(0, "window_unit", knownvalue.StringExact("day")),
	}
	noDaysChecks := append([]statecheck.StateCheck{
		testAccCustomMetricVariableAttr(0, "days_of_week", knownvalue.ListExact([]knownvalue.Check{})),
	}, rolling...)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: rolling window with a weekend filter. The pair is known at plan time.
			{
				Config: weekend,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(0).AtMapKey("window_length"), knownvalue.Int64Exact(7)),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(0).AtMapKey("window_unit"), knownvalue.StringExact("day")),
					},
				},
				ConfigStateChecks: append([]statecheck.StateCheck{
					testAccCustomMetricVariableAttr(0, "days_of_week", knownvalue.ListExact([]knownvalue.Check{
						knownvalue.StringExact("saturday"), knownvalue.StringExact("sunday"),
					})),
					testAccCustomMetricVariableAttr(0, "combine_as", knownvalue.StringExact("sum")),
				}, rolling...),
			},
			// Step 2: drift check
			expectEmptyPlanStep(weekend),
			// Step 3: change the days
			{
				Config: monday,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCustomMetricVariableAttr(0, "days_of_week", knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("monday")})),
				},
			},
			// Step 4: remove the day filter on its own
			{
				Config: noDays,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(0).AtMapKey("days_of_week"), knownvalue.ListExact([]knownvalue.Check{})),
					},
				},
				ConfigStateChecks: noDaysChecks,
			},
			// Step 5: drift check
			expectEmptyPlanStep(noDays),
			// An explicitly empty filter is equivalent to omitting it.
			expectEmptyPlanStep(config(rName, `      data_window = "rollingWindow"
      days_of_week = []
`)),
			// Step 6: the window_length/window_unit spelling is the same window
			expectEmptyPlanStep(pairOnly),
			// Step 7: set a filter together with a rename
			{
				Config:            mondayRenamed,
				ConfigStateChecks: []statecheck.StateCheck{testAccCustomMetricVariableAttr(0, "days_of_week", knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("monday")}))},
			},
			// Step 8: remove the filter together with a rename: cleared after one apply
			{
				Config:            noDaysRenamed,
				ConfigStateChecks: noDaysChecks,
			},
			// Step 9: drift check
			expectEmptyPlanStep(noDaysRenamed),
			// Step 10: back to the report interval: the pair clears with data_window
			{
				Config: reportInterval,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(0).AtMapKey("window_length"), knownvalue.Null()),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(0).AtMapKey("window_unit"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCustomMetricVariableAttr(0, "data_window", knownvalue.StringExact("reportInterval")),
					testAccCustomMetricVariableAttr(0, "window_length", knownvalue.Null()),
					testAccCustomMetricVariableAttr(0, "window_unit", knownvalue.Null()),
					testAccCustomMetricVariableAttr(0, "days_of_week", knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Step 11: drift check
			expectEmptyPlanStep(reportInterval),
		},
	})
}

// TestAccCustomMetric_CountDimensionLifecycle counts distinct values of a
// dimension, switches the variable back to a sum with the dimension removed in
// the same step, and adds a variable next to a configured one: the new
// variable plans its omitted attributes as known values.
func TestAccCustomMetric_CountDimensionLifecycle(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-cm-cnt")

	counting := testAccCustomMetricConfig(rName, "A",
		[]customMetricVariable{testCustomMetricCostA.with(`      combine_as      = "countDistinct"
      count_dimension = { type = "fixed", key = "project_id" }
`)}, "")
	perDay := testAccCustomMetricConfig(rName, "A",
		[]customMetricVariable{testCustomMetricCostA.with(`      combine_as      = "countAverageDaily"
      count_dimension = { type = "label", key = "Env" }
`)}, "")
	summed := testAccCustomMetricConfig(rName, "A", []customMetricVariable{testCustomMetricCostA}, "")
	withSecond := testAccCustomMetricConfig(rName, "A + B",
		[]customMetricVariable{testCustomMetricCostA, testCustomMetricUsageB.with(`      combine_as = "average"
`)}, "")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: count distinct projects
			{
				Config: counting,
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCustomMetricVariableAttr(0, "combine_as", knownvalue.StringExact("countDistinct")),
					testAccCustomMetricVariableAttr(0, "count_dimension", knownvalue.ObjectExact(map[string]knownvalue.Check{
						"type": knownvalue.StringExact("fixed"),
						"key":  knownvalue.StringExact("project_id"),
					})),
					testAccCustomMetricVariableAttr(0, "data_window", knownvalue.StringExact("reportInterval")),
				},
			},
			// Step 2: drift check
			expectEmptyPlanStep(counting),
			// Step 3: another dimension and combine_as, key case kept
			{
				Config: perDay,
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCustomMetricVariableAttr(0, "combine_as", knownvalue.StringExact("countAverageDaily")),
					testAccCustomMetricVariableAttr(0, "count_dimension", knownvalue.ObjectExact(map[string]knownvalue.Check{
						"type": knownvalue.StringExact("label"),
						"key":  knownvalue.StringExact("Env"),
					})),
				},
			},
			// Step 4: drift check
			expectEmptyPlanStep(perDay),
			// Step 5: back to a sum: combine_as resets and the dimension clears in one step
			{
				Config: summed,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(0).AtMapKey("count_dimension"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCustomMetricVariableAttr(0, "combine_as", knownvalue.StringExact("sum")),
					testAccCustomMetricVariableAttr(0, "count_dimension", knownvalue.Null()),
				},
			},
			// Step 6: drift check
			expectEmptyPlanStep(summed),
			// Step 7: add a variable: the omitted attributes of both plan as known values
			{
				Config: withSecond,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCustomMetricAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(1).AtMapKey("window_length"), knownvalue.Null()),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(1).AtMapKey("count_dimension"), knownvalue.Null()),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(1).AtMapKey("days_of_week"), knownvalue.ListExact([]knownvalue.Check{})),
						plancheck.ExpectKnownValue(testCustomMetricAddr, tfjsonpath.New("variables").AtSliceIndex(1).AtMapKey("data_window"), knownvalue.StringExact("reportInterval")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					testAccCustomMetricVariableAttr(1, "combine_as", knownvalue.StringExact("average")),
				},
			},
			// Step 8: drift check
			expectEmptyPlanStep(withSecond),
		},
	})
}

// TestAccCustomMetric_Import imports a metric with every attribute set and a
// minimal one, and checks that configuration generated for each plans no change.
func TestAccCustomMetric_Import(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-cm-import")
	full := testAccCustomMetricConfig(rName, "(A + 100) / B",
		[]customMetricVariable{
			testCustomMetricCostA.with(`      combine_as   = "average"
      data_window  = "rollingWindow"
      days_of_week = ["saturday", "sunday"]
`),
			testCustomMetricUsageB.with(`      combine_as      = "countDistinct"
      count_dimension = { type = "fixed", key = "project_id" }
`),
		},
		`  description = "Import test"
  unit_type   = "currency"
  decimals    = { min = 1, max = 2 }`)
	minimal := testAccCustomMetricConfig(rName+"-min", "A", []customMetricVariable{testCustomMetricCostA}, "")

	importSteps := func(config string) []resource.TestStep {
		return []resource.TestStep{
			{Config: config},
			{
				ResourceName:      testCustomMetricAddr,
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    testCustomMetricAddr,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			expectEmptyPlanStep(config),
		}
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps:                    append(importSteps(full), importSteps(minimal)...),
	})
}

func TestAccCustomMetric_Disappears(t *testing.T) {
	rName := acctest.RandomWithPrefix("tfacc-cm-gone")
	config := testAccCustomMetricConfig(rName, "A", []customMetricVariable{testCustomMetricCostA}, "")
	var id, etag string

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create the resource and capture its ID and ETag
			{
				Config: config,
				Check: func(s *terraform.State) error {
					rs, ok := s.RootModule().Resources[testCustomMetricAddr]
					if !ok {
						return fmt.Errorf("%s not found in state", testCustomMetricAddr)
					}
					id, etag = rs.Primary.ID, rs.Primary.Attributes["etag"]
					return nil
				},
			},
			// Step 2: Delete it via the API, then verify Terraform plans to recreate it
			{
				PreConfig: func() {
					resp, err := getAPIClient(t).DeleteCustomMetricWithResponse(t.Context(), id, &models.DeleteCustomMetricParams{
						IfMatch:        etag,
						IdempotencyKey: uuid.NewV4().String(),
					})
					if err != nil {
						t.Fatalf("Failed to delete custom metric via API: %v", err)
					}
					if resp.StatusCode() != 204 && resp.StatusCode() != 404 {
						t.Fatalf("Expected 204 or 404 from API, got %d: %s", resp.StatusCode(), string(resp.Body))
					}
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccCustomMetric_Validation(t *testing.T) {
	config := func(variables int, metricType, decimals string) string {
		var vars strings.Builder
		for range variables {
			fmt.Fprintf(&vars, "    { metric = { type = %q, value = \"cost\" }, allocation_id = \"alloc\" },\n", metricType)
		}
		return fmt.Sprintf(`
resource "doit_custom_metric" "this" {
  name      = "validation"
  formula   = "A"
  variables = [
%s  ]
%s
}
`, vars.String(), decimals)
	}

	// variableConfig is a valid metric with one variable carrying the given
	// attributes.
	variableConfig := func(attrs string) string {
		return fmt.Sprintf(`
resource "doit_custom_metric" "this" {
  name      = "validation"
  formula   = "A"
  variables = [
    { metric = { type = "basic", value = "cost" }, allocation_id = "alloc", %s },
  ]
}
`, attrs)
	}

	cases := []struct {
		name   string
		config string
		err    string
	}{
		{"decimals min greater than max", config(1, "basic", "  decimals = { min = 3, max = 1 }"), `Invalid Decimals Range`},
		{"six variables", config(6, "basic", ""), `list must contain at least 1 elements and at most 5`},
		{"no variables", config(0, "basic", ""), `list must contain at least 1 elements and at most 5`},
		{"custom metric as variable", config(1, "custom", ""), `value must be one of`},
		{"decimals above 5", config(1, "basic", "  decimals = { min = 0, max = 6 }"), `must be between 0 and 5`},
		{"report interval with window_length", variableConfig(`data_window = "reportInterval", window_length = 7`), `Conflicting Data Window`},
		{"days without a rolling window", variableConfig(`days_of_week = ["monday"]`), `Day Filter Without Rolling Window`},
		{"all seven days", variableConfig(`data_window = "rollingWindow", days_of_week = ["monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"]`), `All Days Selected`},
		{"repeated day", variableConfig(`data_window = "rollingWindow", days_of_week = ["monday", "monday"]`), `(?i)duplicate|unique`},
		{"unknown day name", variableConfig(`data_window = "rollingWindow", days_of_week = ["funday"]`), `value must be one of`},
		{"count dimension without counting", variableConfig(`count_dimension = { type = "fixed", key = "project_id" }`), `Count Dimension Without Counting`},
		{"count dimension type outside the list", variableConfig(`combine_as = "countDistinct", count_dimension = { type = "gke_label", key = "x" }`), `value must be one of`},
		{"window_length 0", variableConfig(`window_length = 0`), `must be at least 1`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps: []resource.TestStep{
					{
						Config:      tc.config,
						PlanOnly:    true,
						ExpectError: regexp.MustCompile(tc.err),
					},
				},
			})
		})
	}
}

// testAccCheckCustomMetricEtagCurrent checks that the etag in state is the one
// the API returns now, so the next update's If-Match succeeds without refresh.
func testAccCheckCustomMetricEtagCurrent(t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		metric, err := testAccGetCustomMetric(t, s)
		if err != nil {
			return err
		}
		if got := s.RootModule().Resources[testCustomMetricAddr].Primary.Attributes["etag"]; metric.Etag == nil || got != *metric.Etag {
			return fmt.Errorf("etag in state %q, API returns %v", got, metric.Etag)
		}
		return nil
	}
}

// testAccCheckCustomMetricDecimalsNullInAPI checks that the API stores no
// display precision, not only that state says so.
func testAccCheckCustomMetricDecimalsNullInAPI(t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		metric, err := testAccGetCustomMetric(t, s)
		if err != nil {
			return err
		}
		if d, err := metric.Decimals.Get(); err == nil {
			return fmt.Errorf("API still returns decimals %+v", d)
		}
		return nil
	}
}

func testAccGetCustomMetric(t *testing.T, s *terraform.State) (*models.CustomMetric, error) {
	rs, ok := s.RootModule().Resources[testCustomMetricAddr]
	if !ok {
		return nil, fmt.Errorf("%s not found in state", testCustomMetricAddr)
	}
	resp, err := getAPIClient(t).GetCustomMetricWithResponse(t.Context(), rs.Primary.ID, &models.GetCustomMetricParams{})
	if err != nil {
		return nil, fmt.Errorf("reading custom metric: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("reading custom metric: status %d, body: %s", resp.StatusCode(), string(resp.Body))
	}
	return resp.JSON200, nil
}
