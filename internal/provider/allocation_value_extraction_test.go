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

func TestAccAllocation_GroupValueExtraction_UseFallback(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	fallback1 := "Unassigned"
	fallback2 := "UnknownEnv"

	sources1 := []testAccExtractionSource{
		{
			Type:      "tag",
			Key:       "Environment",
			Providers: []string{"amazon-web-services"},
		},
	}
	sources2 := []testAccExtractionSource{
		{
			Type:      "tag",
			Key:       "Environment",
			Providers: []string{"amazon-web-services"},
		},
		{
			Type:      "label",
			Key:       "env",
			Providers: []string{"google-cloud-platform"},
		},
	}

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create group with value_extraction (useFallback).
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallback1, sources1),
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
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("on_missing"),
						knownvalue.StringExact("useFallback"),
					),
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("fallback"),
						knownvalue.StringExact("Unassigned"),
					),
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("sources"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type": knownvalue.StringExact("tag"),
								"key":  knownvalue.StringExact("Environment"),
								"providers": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("amazon-web-services"),
								}),
							}),
						}),
					),
				},
			},
			// Step 2: Drift check.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallback1, sources1),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Update fallback and add second source.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallback2, sources2),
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
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("fallback"),
						knownvalue.StringExact("UnknownEnv"),
					),
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("sources"),
						knownvalue.ListSizeExact(2),
					),
				},
			},
			// Step 4: Drift check after update.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallback2, sources2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 5: Import verification.
			{
				ResourceName:      "doit_allocation.group",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"update_time",
					"rules",
				},
			},
			importGeneratedConfigStep("doit_allocation.group"),
		},
	})
}

func TestAccAllocation_GroupValueExtraction_ProvidersClearable(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)
	fallback := "DefaultVal"

	sourcesWithProv := []testAccExtractionSource{
		{
			Type:      "tag",
			Key:       "Environment",
			Providers: []string{"amazon-web-services"},
		},
	}
	sourcesWithoutProv := []testAccExtractionSource{
		{
			Type: "tag",
			Key:  "Environment",
		},
	}

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with providers populated.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallback, sourcesWithProv),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("sources").AtSliceIndex(0).AtMapKey("providers"),
						knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("amazon-web-services")}),
					),
				},
			},
			// Step 2: Clear providers by omitting it.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallback, sourcesWithoutProv),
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
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("sources").AtSliceIndex(0).AtMapKey("providers"),
						knownvalue.Null(),
					),
				},
			},
			// Step 3: Drift check after clearing.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallback, sourcesWithoutProv),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: Re-populate providers.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallback, sourcesWithProv),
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
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("sources").AtSliceIndex(0).AtMapKey("providers"),
						knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("amazon-web-services")}),
					),
				},
			},
			// Step 5: Drift check after re-populating.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallback, sourcesWithProv),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccAllocation_GroupValueExtraction_NextRule(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	fallbackVal := "DefaultVal"

	sources := []testAccExtractionSource{
		{
			Type: "tag",
			Key:  "Team",
		},
	}

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with on_missing = "useFallback" and fallback populated.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallbackVal, sources),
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
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("on_missing"),
						knownvalue.StringExact("useFallback"),
					),
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("fallback"),
						knownvalue.StringExact("DefaultVal"),
					),
				},
			},
			// Step 2: Drift check.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallbackVal, sources),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Update to on_missing = "nextRule" and clear fallback (omitted).
			{
				Config: testAccAllocationGroupValueExtraction(rName, "nextRule", nil, sources),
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
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("on_missing"),
						knownvalue.StringExact("nextRule"),
					),
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("fallback"),
						knownvalue.Null(),
					),
				},
			},
			// Step 4: Drift check after clearing fallback.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "nextRule", nil, sources),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 5: Update back to on_missing = "useFallback" and set fallback again.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallbackVal, sources),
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
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("fallback"),
						knownvalue.StringExact("DefaultVal"),
					),
				},
			},
			// Step 6: Drift check.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallbackVal, sources),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 7: Clear value_extraction completely.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "", nil, nil),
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
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction"),
						knownvalue.Null(),
					),
				},
			},
			// Step 8: Drift check after clearing value_extraction.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "", nil, nil),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 9: Re-add value_extraction.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallbackVal, sources),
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
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("on_missing"),
						knownvalue.StringExact("useFallback"),
					),
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("fallback"),
						knownvalue.StringExact("DefaultVal"),
					),
				},
			},
			// Step 10: Drift check after re-adding value_extraction.
			{
				Config: testAccAllocationGroupValueExtraction(rName, "useFallback", &fallbackVal, sources),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

type testAccExtractionSource struct {
	Type      string
	Key       string
	Providers []string
}

func testAccAllocationGroupValueExtraction(rName string, onMissing string, fallback *string, sources []testAccExtractionSource) string {
	veBlock := ""
	if onMissing != "" || len(sources) > 0 {
		veBlock = "      value_extraction = {\n"
		if onMissing != "" {
			veBlock += fmt.Sprintf("        on_missing = %q\n", onMissing)
		}
		if fallback != nil {
			veBlock += fmt.Sprintf("        fallback = %q\n", *fallback)
		}
		veBlock += "        sources = [\n"
		for _, s := range sources {
			veBlock += "          {\n"
			veBlock += fmt.Sprintf("            type = %q\n", s.Type)
			veBlock += fmt.Sprintf("            key  = %q\n", s.Key)
			if s.Providers != nil {
				if len(s.Providers) == 0 {
					veBlock += "            providers = []\n"
				} else {
					veBlock += "            providers = ["
					for j, p := range s.Providers {
						if j > 0 {
							veBlock += ", "
						}
						veBlock += fmt.Sprintf("%q", p)
					}
					veBlock += "]\n"
				}
			}
			veBlock += "          },\n"
		}
		veBlock += "        ]\n"
		veBlock += "      }\n"
	}

	return fmt.Sprintf(`
resource "doit_allocation" "group" {
  name              = "%s-group"
  description       = "test allocation group with value extraction"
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
`, rName, rName, rName, veBlock)
}

func TestAccAllocation_ValueExtraction_MissingFallback(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	sources := []testAccExtractionSource{
		{
			Type: "tag",
			Key:  "Team",
		},
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationGroupValueExtraction(rName, "useFallback", nil, sources),
				ExpectError: regexp.MustCompile(`fallback is required when on_missing is 'useFallback'`),
			},
		},
	})
}

func TestAccAllocation_ValueExtraction_NextRuleWithFallback(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	fallbackVal := "illegalFallback"
	sources := []testAccExtractionSource{
		{
			Type: "tag",
			Key:  "Team",
		},
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationGroupValueExtraction(rName, "nextRule", &fallbackVal, sources),
				ExpectError: regexp.MustCompile(`fallback is not allowed when on_missing is 'nextRule'`),
			},
		},
	})
}

func TestAccAllocation_GroupValueExtraction_EmptyFallback(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	emptyFallback := ""
	sources := []testAccExtractionSource{
		{
			Type:      "tag",
			Key:       "Environment",
			Providers: []string{"amazon-web-services"},
		},
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAllocationGroupValueExtraction(rName, "useFallback", &emptyFallback, sources),
				ExpectError: regexp.MustCompile(`fallback is required when on_missing is 'useFallback'`),
			},
		},
	})
}

func TestAccAllocation_GroupValueExtraction_OmittedOnMissing(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	fallbackVal := "defaultFallback"
	sources := []testAccExtractionSource{
		{
			Type:      "tag",
			Key:       "Environment",
			Providers: []string{"amazon-web-services"},
		},
	}

	resource.ParallelTest(t, resource.TestCase{
		CheckDestroy:             testAccCheckAllocationDestroy(t),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create group with omitted on_missing (onMissing = "")
			{
				Config: testAccAllocationGroupValueExtraction(rName, "", &fallbackVal, sources),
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
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("on_missing"),
						knownvalue.StringExact("useFallback"),
					),
					statecheck.ExpectKnownValue(
						"doit_allocation.group",
						tfjsonpath.New("rules").AtSliceIndex(0).AtMapKey("value_extraction").AtMapKey("fallback"),
						knownvalue.StringExact("defaultFallback"),
					),
				},
			},
			// Step 2: Drift check (re-apply same config)
			{
				Config: testAccAllocationGroupValueExtraction(rName, "", &fallbackVal, sources),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccAllocation_GroupValueExtraction_Sources_NullElement(t *testing.T) {
	rName := acctest.RandomWithPrefix(testAllocPrefix)

	config := fmt.Sprintf(`
resource "doit_allocation" "group" {
  name              = "%s-group"
  description       = "test null source element"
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
      value_extraction = {
        on_missing = "useFallback"
        fallback   = "prod"
        sources    = [null]
      }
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
