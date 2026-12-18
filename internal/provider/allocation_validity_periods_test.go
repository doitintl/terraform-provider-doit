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

func TestAccAllocation_SingleRuleValidityPeriods(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	initialPeriods := []map[string]string{
		{
			"start_date": "2025-01-01",
			"end_date":   "2025-06-30",
		},
	}
	clearedEndDatePeriods := []map[string]string{
		{
			"start_date": "2025-01-01",
		},
	}
	clearedStartDatePeriods := []map[string]string{
		{
			"end_date": "2025-12-31",
		},
	}
	multiPeriodsOpenBounds := []map[string]string{
		{
			"end_date": "2025-03-31",
		},
		{
			"start_date": "2025-04-01",
			"end_date":   "2025-09-30",
		},
		{
			"start_date": "2025-10-01",
		},
	}
	emptyPeriods := []map[string]string{}

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with validity_periods populated (both bounded).
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &initialPeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.this",
						tfjsonpath.New("rule").AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.StringExact("2025-01-01"),
								"end_date":   knownvalue.StringExact("2025-06-30"),
							}),
						}),
					),
				},
			},
			// Step 2: Drift check.
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &initialPeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear end_date (leaving only start_date -> open-ended future).
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &clearedEndDatePeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.this",
						tfjsonpath.New("rule").AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.StringExact("2025-01-01"),
								"end_date":   knownvalue.Null(),
							}),
						}),
					),
				},
			},
			// Step 4: Drift check after clearing end_date.
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &clearedEndDatePeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 5: Clear start_date and set end_date (leaving only end_date -> open-ended past).
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &clearedStartDatePeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.this",
						tfjsonpath.New("rule").AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.Null(),
								"end_date":   knownvalue.StringExact("2025-12-31"),
							}),
						}),
					),
				},
			},
			// Step 6: Drift check after clearing start_date.
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &clearedStartDatePeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 7: Multi-period configuration with open outer boundaries.
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &multiPeriodsOpenBounds),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.this",
						tfjsonpath.New("rule").AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.Null(),
								"end_date":   knownvalue.StringExact("2025-03-31"),
							}),
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.StringExact("2025-04-01"),
								"end_date":   knownvalue.StringExact("2025-09-30"),
							}),
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.StringExact("2025-10-01"),
								"end_date":   knownvalue.Null(),
							}),
						}),
					),
				},
			},
			// Step 8: Drift check after multi-period with open boundaries.
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &multiPeriodsOpenBounds),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 9: Import verification with open outer boundaries.
			{
				ResourceName:      "doit_allocation.this",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"update_time",
				},
			},
			importGeneratedConfigStep("doit_allocation.this"),
			// Step 10: Explicit empty list validity_periods = [].
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &emptyPeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.this",
						tfjsonpath.New("rule").AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{}),
					),
				},
			},
			// Step 11: Drift check after explicit empty list.
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &emptyPeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 12: Re-populate validity_periods.
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &initialPeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			// Step 13: Drift check.
			{
				Config: testAccAllocationSingleValidityPeriods(rName, &initialPeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 14: Clear by omitting validity_periods (clearing lifecycle modifier).
			{
				Config: testAccAllocationSingleValidityPeriods(rName, nil),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.this",
						tfjsonpath.New("rule").AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{}),
					),
				},
			},
			// Step 15: Drift check after clearing.
			{
				Config: testAccAllocationSingleValidityPeriods(rName, nil),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccAllocation_GroupValidityPeriods(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	initialPeriods := []map[string]string{
		{
			"start_date": "2025-01-01",
			"end_date":   "2025-06-30",
		},
	}
	clearedEndDatePeriods := []map[string]string{
		{
			"start_date": "2025-01-01",
		},
	}
	clearedStartDatePeriods := []map[string]string{
		{
			"end_date": "2025-12-31",
		},
	}
	multiPeriodsOpenBounds := []map[string]string{
		{
			"end_date": "2025-03-31",
		},
		{
			"start_date": "2025-04-01",
			"end_date":   "2025-09-30",
		},
		{
			"start_date": "2025-10-01",
		},
	}

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create group with validity_periods on inline rule.
			{
				Config: testAccAllocationGroupValidityPeriods(rName, &initialPeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.StringExact("2025-01-01"),
								"end_date":   knownvalue.StringExact("2025-06-30"),
							}),
						}),
					),
				},
			},
			// Step 2: Drift check.
			{
				Config: testAccAllocationGroupValidityPeriods(rName, &initialPeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear end_date on inline rule. The clearing modifier is the only
			// change, so update_time must still be unknown.
			{
				Config: testAccAllocationGroupValidityPeriods(rName, &clearedEndDatePeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
						plancheck.ExpectUnknownValue("doit_allocation.group", tfjsonpath.New("update_time")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.StringExact("2025-01-01"),
								"end_date":   knownvalue.Null(),
							}),
						}),
					),
				},
			},
			// Step 4: Drift check after clearing end_date.
			{
				Config: testAccAllocationGroupValidityPeriods(rName, &clearedEndDatePeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 5: Clear start_date and set end_date on inline rule.
			{
				Config: testAccAllocationGroupValidityPeriods(rName, &clearedStartDatePeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.Null(),
								"end_date":   knownvalue.StringExact("2025-12-31"),
							}),
						}),
					),
				},
			},
			// Step 6: Drift check after clearing start_date.
			{
				Config: testAccAllocationGroupValidityPeriods(rName, &clearedStartDatePeriods),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 7: Multi-period configuration with open outer bounds on inline rule.
			{
				Config: testAccAllocationGroupValidityPeriods(rName, &multiPeriodsOpenBounds),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.Null(),
								"end_date":   knownvalue.StringExact("2025-03-31"),
							}),
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.StringExact("2025-04-01"),
								"end_date":   knownvalue.StringExact("2025-09-30"),
							}),
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"start_date": knownvalue.StringExact("2025-10-01"),
								"end_date":   knownvalue.Null(),
							}),
						}),
					),
				},
			},
			// Step 8: Drift check after multi-period with open boundaries.
			{
				Config: testAccAllocationGroupValidityPeriods(rName, &multiPeriodsOpenBounds),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 9: Clear validity_periods by omitting it. The clearing modifier is the only
			// change, so update_time must still be unknown.
			{
				Config: testAccAllocationGroupValidityPeriods(rName, nil),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_allocation.group",
							plancheck.ResourceActionUpdate,
						),
						plancheck.ExpectUnknownValue("doit_allocation.group", tfjsonpath.New("update_time")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{}),
					),
				},
			},
			// Step 10: Drift check after clearing.
			{
				Config: testAccAllocationGroupValidityPeriods(rName, nil),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAllocationSingleValidityPeriods(rName string, periods *[]map[string]string) string {
	vpBlock := ""
	if periods != nil {
		if len(*periods) == 0 {
			vpBlock = "    validity_periods = []\n"
		} else {
			vpBlock = "    validity_periods = [\n"
			for _, p := range *periods {
				vpBlock += "      {\n"
				if s, ok := p["start_date"]; ok && s != "" {
					vpBlock += fmt.Sprintf("        start_date = %q\n", s)
				}
				if e, ok := p["end_date"]; ok && e != "" {
					vpBlock += fmt.Sprintf("        end_date = %q\n", e)
				}
				vpBlock += "      },\n"
			}
			vpBlock += "    ]\n"
		}
	}
	return fmt.Sprintf(`
resource "doit_allocation" "this" {
  name        = "%s"
  description = "test allocation with validity periods"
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
%s  }
}
`, rName, vpBlock)
}

func testAccAllocationGroupValidityPeriods(rName string, periods *[]map[string]string) string {
	vpBlock := ""
	if periods != nil {
		if len(*periods) == 0 {
			vpBlock = "      validity_periods = []\n"
		} else {
			vpBlock = "      validity_periods = [\n"
			for _, p := range *periods {
				vpBlock += "        {\n"
				if s, ok := p["start_date"]; ok && s != "" {
					vpBlock += fmt.Sprintf("          start_date = %q\n", s)
				}
				if e, ok := p["end_date"]; ok && e != "" {
					vpBlock += fmt.Sprintf("          end_date = %q\n", e)
				}
				vpBlock += "        },\n"
			}
			vpBlock += "      ]\n"
		}
	}
	return fmt.Sprintf(`
resource "doit_allocation" "group" {
  name              = "%s-group"
  description       = "test allocation group with validity periods"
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
%s    }
  ]
}
`, rName, rName, rName, vpBlock)
}

func TestAccAllocation_ValidityPeriods_IntermediateMissingStartDate(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	periods := []map[string]string{
		{"start_date": "2026-01-01", "end_date": "2026-03-14"},
		{"end_date": "2026-06-15"},
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationGroupValidityPeriods(rName, &periods),
				ExpectError: regexp.MustCompile(`only the first period in the list may omit start_date`),
			},
		},
	})
}

func TestAccAllocation_ValidityPeriods_IntermediateMissingEndDate(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	periods := []map[string]string{
		{"start_date": "2026-01-01"},
		{"start_date": "2026-06-16", "end_date": "2026-08-01"},
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationGroupValidityPeriods(rName, &periods),
				ExpectError: regexp.MustCompile(`only the last period in the list may omit end_date`),
			},
		},
	})
}

func TestAccAllocation_ValidityPeriods_StartDateAfterEndDate(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	periods := []map[string]string{
		{"start_date": "2026-02-01", "end_date": "2026-01-01"},
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationSingleValidityPeriods(rName, &periods),
				ExpectError: regexp.MustCompile(`start_date.*must be on or before end_date`),
			},
		},
	})
}

func TestAccAllocation_ValidityPeriods_OverlappingPeriods(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	periods := []map[string]string{
		{"start_date": "2026-01-01", "end_date": "2026-03-15"},
		{"start_date": "2026-03-15", "end_date": "2026-06-15"},
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationGroupValidityPeriods(rName, &periods),
				ExpectError: regexp.MustCompile(`must be after previous period's`),
			},
		},
	})
}

func TestAccAllocation_ValidityPeriods_InvalidDateFormat(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	periods := []map[string]string{
		{"start_date": "invalid-date", "end_date": "2026-03-15"},
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationSingleValidityPeriods(rName, &periods),
				ExpectError: regexp.MustCompile(`Value must be a date in yyyy-mm-dd format`),
			},
		},
	})
}

// TestAccAllocation_Group_SelectMemberWithValidityPeriods_NoDrift verifies that when a group
// allocation references a member allocation (action = "select") that has validity_periods
// configured on the child allocation, the group allocation rule does not inherit or duplicate
// child metadata into parent state, keeps validity_periods empty and value_extraction null,
// and produces an empty plan (no drift) on subsequent applies and imports.
func TestAccAllocation_Group_SelectMemberWithValidityPeriods_NoDrift(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAllocationGroupSelectWithValidityPeriods(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_allocation.group_select",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.this",
						tfjsonpath.New("rule").AtMapKey("validity_periods").AtSliceIndex(0).AtMapKey("start_date"),
						knownvalue.StringExact("2026-01-01"),
					),
					statecheck.ExpectKnownValue(
						"doit_allocation.group_select",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("action"),
						knownvalue.StringExact("select"),
					),
					statecheck.ExpectKnownValue(
						"doit_allocation.group_select",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("validity_periods"),
						knownvalue.ListExact([]knownvalue.Check{}),
					),
					statecheck.ExpectKnownValue(
						"doit_allocation.group_select",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction"),
						knownvalue.Null(),
					),
				},
			},
			// Step 2: Re-apply to verify zero drift.
			{
				Config: testAccAllocationGroupSelectWithValidityPeriods(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Import verification.
			{
				ResourceName:      "doit_allocation.group_select",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"update_time",
					"rules",
				},
			},
			importGeneratedConfigStep("doit_allocation.group_select"),
		},
	})
}

func testAccAllocationGroupSelectWithValidityPeriods(rName string) string {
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
    validity_periods = [
      {
        start_date = "2026-01-01"
        end_date   = "2026-03-15"
      }
    ]
  }
}

resource "doit_allocation" "group_select" {
  name              = "%s-group-select"
  description       = "test allocation group select"
  unallocated_costs = "%s-other"
  rules = [
    {
      action = "select"
      id     = doit_allocation.this.id
    }
  ]
}
`, rName, rName, rName)
}

func TestAccAllocation_ValidityPeriods_NullElement(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	config := fmt.Sprintf(`
resource "doit_allocation" "this" {
  name        = "%s"
  description = "test null validity period element"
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
    validity_periods = [null]
  }
}
`, rName)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      config,
				ExpectError: regexp.MustCompile(`null element is not permitted`),
			},
		},
	})
}

func TestAccAllocation_GroupValidityPeriods_NullElement(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	config := fmt.Sprintf(`
resource "doit_allocation" "group" {
  name              = "%s-group"
  description       = "test null validity period element in group rule"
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
      validity_periods = [null]
    }
  ]
}
`, rName, rName, rName)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      config,
				ExpectError: regexp.MustCompile(`null element is not permitted`),
			},
		},
	})
}
