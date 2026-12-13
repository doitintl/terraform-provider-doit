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
