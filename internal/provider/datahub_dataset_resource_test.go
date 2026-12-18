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

func TestAccDatahubDataset(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-dataset")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create without display_name (minimal config)
			{
				Config: testAccDatahubDatasetResource(rName, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "name", rName),
					resource.TestCheckResourceAttrSet("doit_datahub_dataset.test", "last_updated"),
					resource.TestCheckNoResourceAttr("doit_datahub_dataset.test", "display_name"),
				),
				// A new dataset has nothing materialized: the create response has no
				// dimensions or metrics and both read back as empty lists, not null.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_datahub_dataset.test", tfjsonpath.New("dimensions"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue("doit_datahub_dataset.test", tfjsonpath.New("metrics"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Step 2: Drift check (minimal config)
			{
				Config: testAccDatahubDatasetResource(rName, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				ResourceName:                         "doit_datahub_dataset.test",
				ImportState:                          true,
				ImportStateId:                        rName,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "name",
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    "doit_datahub_dataset.test",
				ImportStateId:   rName,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			// Step 3: Set display_name, description, logo_name
			{
				Config: testAccDatahubDatasetResourceComplete(rName, "Updated description", "aws", "Initial Display"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "name", rName),
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "description", "Updated description"),
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "display_name", "Initial Display"),
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "logo_name", "aws"),
				),
			},
			// Step 4: Drift check
			{
				Config: testAccDatahubDatasetResourceComplete(rName, "Updated description", "aws", "Initial Display"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 5: Update display_name and logo_name
			{
				Config: testAccDatahubDatasetResourceComplete(rName, "Updated description", "gcp", "Updated Display"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "name", rName),
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "description", "Updated description"),
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "display_name", "Updated Display"),
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "logo_name", "gcp"),
				),
			},
			// Step 6: Drift check
			{
				Config: testAccDatahubDatasetResourceComplete(rName, "Updated description", "gcp", "Updated Display"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 7: Clear display_name by omitting it
			{
				Config: testAccDatahubDatasetResourceFull(rName, "Updated description", "gcp"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "name", rName),
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "description", "Updated description"),
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "logo_name", "gcp"),
				),
			},
			// Step 8: Drift check on cleared display_name
			{
				Config: testAccDatahubDatasetResourceFull(rName, "Updated description", "gcp"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 9: Restore display_name
			{
				Config: testAccDatahubDatasetResourceComplete(rName, "Updated description", "gcp", "Restored Display"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "name", rName),
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "display_name", "Restored Display"),
				),
			},
			// Step 10: Drift check
			{
				Config: testAccDatahubDatasetResourceComplete(rName, "Updated description", "gcp", "Restored Display"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 11: Import verification with display_name present
			{
				ResourceName:                         "doit_datahub_dataset.test",
				ImportState:                          true,
				ImportStateId:                        rName,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "name",
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    "doit_datahub_dataset.test",
				ImportStateId:   rName,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

func TestAccDatahubDataset_NameChangeTriggersReplace(t *testing.T) {
	originalName := acctest.RandomWithPrefix("tf-acc-dataset")
	newName := acctest.RandomWithPrefix("tf-acc-dataset")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccDatahubDatasetResource(originalName, "original"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "name", originalName),
				),
			},
			{
				Config: testAccDatahubDatasetResource(newName, "original"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_datahub_dataset.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "name", newName),
				),
			},
			driftStep(testAccDatahubDatasetResource(newName, "original")),
		},
	})
}

func TestAccDatahubDataset_Disappears(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-dataset")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccDatahubDatasetResource(rName, "will be deleted"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "name", rName),
				),
			},
			{
				PreConfig: func() {
					client := getAPIClient(t)
					resp, err := client.DeleteDatahubDatasetWithResponse(t.Context(), rName)
					if err != nil {
						t.Fatalf("Failed to delete dataset via API: %v", err)
					}
					if resp.StatusCode() != 200 && resp.StatusCode() != 204 && resp.StatusCode() != 404 {
						t.Fatalf("Expected 200, 204 or 404 from API, got %d: %s", resp.StatusCode(), string(resp.Body))
					}
				},
				Config:             testAccDatahubDatasetResource(rName, "will be deleted"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccDatahubDatasetResource(name, description string) string {
	return testAccDatahubDatasetResourceComplete(name, description, "", "")
}

func testAccDatahubDatasetResourceFull(name, description, logoName string) string {
	return testAccDatahubDatasetResourceComplete(name, description, logoName, "")
}

func testAccDatahubDatasetResourceComplete(name, description, logoName, displayName string) string {
	var body string
	if description != "" {
		body += fmt.Sprintf("  description  = %q\n", description)
	}
	if displayName != "" {
		body += fmt.Sprintf("  display_name = %q\n", displayName)
	}
	if logoName != "" {
		body += fmt.Sprintf("  logo_name    = %q\n", logoName)
	}

	return fmt.Sprintf(`
resource "doit_datahub_dataset" "test" {
  name = %[1]q
%[2]s}
`, name, body)
}

// testAccDatahubDatasetClearOnlyUpdateChecks checks the plan of an update whose
// only change comes from a clearing plan modifier (Terraform proposed the
// stored value): the server-maintained attributes must still be unknown.
func testAccDatahubDatasetClearOnlyUpdateChecks() []plancheck.PlanCheck {
	const addr = "doit_datahub_dataset.test"
	return []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
		plancheck.ExpectUnknownValue(addr, tfjsonpath.New("records")),
		plancheck.ExpectUnknownValue(addr, tfjsonpath.New("updated_by")),
		plancheck.ExpectUnknownValue(addr, tfjsonpath.New("last_updated")),
		plancheck.ExpectUnknownValue(addr, tfjsonpath.New("dimensions")),
		plancheck.ExpectUnknownValue(addr, tfjsonpath.New("metrics")),
	}
}

// TestAccDatahubDataset_ClearDescription tests that setting a description
// and then removing it from config results in no drift. This is a diagnostic test
// for https://github.com/doitintl/terraform-provider-doit/issues/233.
func TestAccDatahubDataset_ClearDescription(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-dataset")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with description set
			{
				Config: testAccDatahubDatasetResource(rName, "initial description"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "description", "initial description"),
				),
			},
			// Step 2: Drift check
			{
				Config: testAccDatahubDatasetResource(rName, "initial description"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear description by omitting it
			{
				Config: testAccDatahubDatasetResource(rName, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: testAccDatahubDatasetClearOnlyUpdateChecks(),
				},
			},
			// Step 4: Drift check — cleared value should produce no drift
			{
				Config: testAccDatahubDatasetResource(rName, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccDatahubDataset_ClearLogoName tests that setting logo_name
// and then removing it from config clears the value with no drift (Category A).
func TestAccDatahubDataset_ClearLogoName(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-dataset")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with logo_name set
			{
				Config: testAccDatahubDatasetResourceFull(rName, "some description", "aws"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "logo_name", "aws"),
				),
			},
			// Step 2: Drift check
			{
				Config: testAccDatahubDatasetResourceFull(rName, "some description", "aws"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear logo_name by omitting it
			{
				Config: testAccDatahubDatasetResource(rName, "some description"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: testAccDatahubDatasetClearOnlyUpdateChecks(),
				},
			},
			// Step 4: Drift check — cleared value should produce no drift
			{
				Config: testAccDatahubDatasetResource(rName, "some description"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccDatahubDataset_ClearDisplayName tests that setting display_name
// and then removing it from config clears the value with no drift (Category A).
func TestAccDatahubDataset_ClearDisplayName(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-dataset")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with display_name set
			{
				Config: testAccDatahubDatasetResourceComplete(rName, "some description", "aws", "Custom Display Name"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "name", rName),
					resource.TestCheckResourceAttr("doit_datahub_dataset.test", "display_name", "Custom Display Name"),
				),
			},
			// Step 2: Drift check
			{
				Config: testAccDatahubDatasetResourceComplete(rName, "some description", "aws", "Custom Display Name"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear display_name by omitting it
			{
				Config: testAccDatahubDatasetResourceFull(rName, "some description", "aws"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: testAccDatahubDatasetClearOnlyUpdateChecks(),
				},
			},
			// Step 4: Drift check — cleared value should produce no drift
			{
				Config: testAccDatahubDatasetResourceFull(rName, "some description", "aws"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// testAccDatahubDatasetAnomalyDetection renders a dataset with the given
// description and anomaly_detection; nil omits the attribute.
func testAccDatahubDatasetAnomalyDetection(name, description string, anomalyDetection *bool) string {
	body := fmt.Sprintf("  description = %q\n", description)
	if anomalyDetection != nil {
		body += fmt.Sprintf("  anomaly_detection = %t\n", *anomalyDetection)
	}
	return fmt.Sprintf(`
resource "doit_datahub_dataset" "test" {
  name = %[1]q
%[2]s}
`, name, body)
}

// anomalyDetectionStep returns a step that applies the configuration and expects
// anomaly_detection to hold want afterwards.
func anomalyDetectionStep(name, description string, configured *bool, action plancheck.ResourceActionType, want bool) resource.TestStep {
	const addr = "doit_datahub_dataset.test"
	return resource.TestStep{
		Config: testAccDatahubDatasetAnomalyDetection(name, description, configured),
		ConfigPlanChecks: resource.ConfigPlanChecks{
			PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, action)},
		},
		ConfigStateChecks: []statecheck.StateCheck{
			statecheck.ExpectKnownValue(addr, tfjsonpath.New("anomaly_detection"), knownvalue.Bool(want)),
		},
	}
}

func anomalyDetectionDriftStep(name, description string, configured *bool) resource.TestStep {
	return resource.TestStep{
		Config: testAccDatahubDatasetAnomalyDetection(name, description, configured),
		ConfigPlanChecks: resource.ConfigPlanChecks{
			PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
		},
	}
}

// TestAccDatahubDataset_AnomalyDetectionLifecycle covers the Category A
// lifecycle of anomaly_detection. The API ignores a null anomalyDetection and an
// omitted field keeps the stored value, so turning detection off takes an explicit
// false; omitting the attribute must plan and apply false, not stay on or go null.
func TestAccDatahubDataset_AnomalyDetectionLifecycle(t *testing.T) {
	const addr = "doit_datahub_dataset.test"
	rName := acctest.RandomWithPrefix("tf-acc-dataset")
	on, off := true, false

	clearOnly := anomalyDetectionStep(rName, "ad lifecycle", nil, plancheck.ResourceActionUpdate, false)
	clearOnly.ConfigPlanChecks.PreApply = testAccDatahubDatasetClearOnlyUpdateChecks()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Create with detection on.
			anomalyDetectionStep(rName, "ad lifecycle", &on, plancheck.ResourceActionCreate, true),
			anomalyDetectionDriftStep(rName, "ad lifecycle", &on),
			// Explicit false.
			anomalyDetectionStep(rName, "ad lifecycle", &off, plancheck.ResourceActionUpdate, false),
			anomalyDetectionDriftStep(rName, "ad lifecycle", &off),
			// Back on, so the clear below is a real transition.
			anomalyDetectionStep(rName, "ad lifecycle", &on, plancheck.ResourceActionUpdate, true),
			// Omit the attribute: the clearing modifier is the only change.
			clearOnly,
			anomalyDetectionDriftStep(rName, "ad lifecycle", nil),
			// Import reads the stored value; the generated configuration validates
			// and plans no change.
			{
				ResourceName:                         addr,
				ImportState:                          true,
				ImportStateId:                        rName,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "name",
			},
			{
				ResourceName:    addr,
				ImportStateId:   rName,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// TestAccDatahubDataset_AnomalyDetectionOmittedOnCreate checks that an
// omitted attribute resolves to the API default (off) with no drift, and that
// switching it on and changing the description in one apply works.
func TestAccDatahubDataset_AnomalyDetectionOmittedOnCreate(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-dataset")
	on := true

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			anomalyDetectionStep(rName, "omitted", nil, plancheck.ResourceActionCreate, false),
			anomalyDetectionDriftStep(rName, "omitted", nil),
			// An update that does not touch anomaly_detection keeps it off.
			anomalyDetectionStep(rName, "omitted, new description", nil, plancheck.ResourceActionUpdate, false),
			anomalyDetectionDriftStep(rName, "omitted, new description", nil),
			// Turn on while another attribute changes.
			anomalyDetectionStep(rName, "on with description change", &on, plancheck.ResourceActionUpdate, true),
			anomalyDetectionDriftStep(rName, "on with description change", &on),
			// Clear in the same apply as a sibling change: off after one apply.
			anomalyDetectionStep(rName, "cleared with description change", nil, plancheck.ResourceActionUpdate, false),
			anomalyDetectionDriftStep(rName, "cleared with description change", nil),
		},
	})
}
