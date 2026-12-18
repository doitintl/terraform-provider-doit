package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccBudget_FractionalValues(t *testing.T) {
	name := fmt.Sprintf("test-budget-fractional-%d", acctest.RandInt())
	config := testAccBudgetLifecycleConfig(name, `  amount            = 1234.56
  growth_per_period = 2.1
  alerts = [
    { percentage = 80.1 }
  ]`)

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders:        budgetTimeProvider(),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			driftStep(config),
			importGeneratedConfigStep("doit_budget.this"),
		},
	})
}

func TestAccBudget_SeasonalFractionalValues(t *testing.T) {
	name := fmt.Sprintf("test-seasonal-fractional-%d", acctest.RandInt())
	config := testAccBudgetLifecycleConfig(name,
		"  seasonal_amounts = [10.1, 20.2, 30.3, 40.4, 50.5, 60.6, 70.7, 80.8, 90.9, 100.1, 110.11, 120.12]")

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders:        budgetTimeProvider(),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			driftStep(config),
			importGeneratedConfigStep("doit_budget.this"),
		},
	})
}
