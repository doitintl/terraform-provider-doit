package provider_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccDatahubDatasetsDataSource_Basic tests basic DataHub datasets list retrieval.
// Creates a dataset with a logo and display name via the resource, then verifies the plural data source includes it.
func TestAccDatahubDatasetsDataSource_Basic(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-ds-list")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccDatahubDatasetsDataSourceBasicConfig(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_datahub_datasets.test", "datasets.#"),
					testCheckDatahubDatasetsContains("data.doit_datahub_datasets.test", rName, "aws", "Datasets List Test Display Name", "true"),
				),
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccDatahubDatasetsDataSourceBasicConfig(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testCheckDatahubDatasetsContains(dataSourceName, datasetName, expectedLogoName, expectedDisplayName, expectedAnomalyDetection string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[dataSourceName]
		if !ok {
			return fmt.Errorf("data source not found: %s", dataSourceName)
		}

		for key, val := range rs.Primary.Attributes {
			if strings.HasPrefix(key, "datasets.") && strings.HasSuffix(key, ".name") && val == datasetName {
				prefix := strings.TrimSuffix(key, ".name")
				logoKey := prefix + ".logo_name"
				actualLogo, ok := rs.Primary.Attributes[logoKey]
				if !ok {
					return fmt.Errorf("attribute %s not found in state", logoKey)
				}
				if actualLogo != expectedLogoName {
					return fmt.Errorf("expected %s to be %q, got %q", logoKey, expectedLogoName, actualLogo)
				}
				adKey := prefix + ".anomaly_detection"
				if actualAD := rs.Primary.Attributes[adKey]; actualAD != expectedAnomalyDetection {
					return fmt.Errorf("expected %s to be %q, got %q", adKey, expectedAnomalyDetection, actualAD)
				}
				if expectedDisplayName != "" {
					dnKey := prefix + ".display_name"
					actualDN, ok := rs.Primary.Attributes[dnKey]
					if !ok {
						return fmt.Errorf("attribute %s not found in state", dnKey)
					}
					if actualDN != expectedDisplayName {
						return fmt.Errorf("expected %s to be %q, got %q", dnKey, expectedDisplayName, actualDN)
					}
				}
				return nil
			}
		}
		return fmt.Errorf("dataset %q not found in %s attributes", datasetName, dataSourceName)
	}
}

func testAccDatahubDatasetsDataSourceBasicConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_datahub_dataset" "dep" {
  name         = %[1]q
  description  = "Created by acceptance test for datasets list verification"
  display_name = "Datasets List Test Display Name"
  logo_name    = "aws"

  anomaly_detection = true
}

data "doit_datahub_datasets" "test" {
  depends_on = [doit_datahub_dataset.dep]
}
`, name)
}

// TestAccDatahubDatasetDataSource_Basic tests fetching a specific dataset by name.
// Creates a dataset via the resource, then reads it back via the data source.
func TestAccDatahubDatasetDataSource_Basic(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-ds")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccDatahubDatasetDataSourceConfig(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_datahub_dataset.test", "name", rName),
					resource.TestCheckResourceAttr("data.doit_datahub_dataset.test", "description", "Created by acceptance test for data source verification"),
					resource.TestCheckResourceAttr("data.doit_datahub_dataset.test", "display_name", "Single Dataset Test Display Name"),
					resource.TestCheckResourceAttr("data.doit_datahub_dataset.test", "logo_name", "aws"),
					resource.TestCheckResourceAttr("data.doit_datahub_dataset.test", "anomaly_detection", "true"),
					resource.TestCheckResourceAttrSet("data.doit_datahub_dataset.test", "last_updated"),
				),
				// Nothing is materialized for a dataset created in this test.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_datahub_dataset.test", tfjsonpath.New("dimensions"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue("data.doit_datahub_dataset.test", tfjsonpath.New("metrics"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccDatahubDatasetDataSourceConfig(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccDatahubDatasetDataSourceConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_datahub_dataset" "dep" {
  name         = %[1]q
  description  = "Created by acceptance test for data source verification"
  display_name = "Single Dataset Test Display Name"
  logo_name    = "aws"

  anomaly_detection = true
}

data "doit_datahub_dataset" "test" {
  name = doit_datahub_dataset.dep.name
}
`, name)
}
