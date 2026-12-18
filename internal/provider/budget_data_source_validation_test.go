package provider_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccBudget_DataSourceInvalid verifies the enum validator rejects a value
// that is valid for reports but not for budgets.
func TestAccBudget_DataSourceInvalid(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {
				Source:            "hashicorp/time",
				VersionConstraint: "~> 0.13",
			},
		},
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccBudgetDataSource(n, "bqlens"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`data_source`),
			},
		},
	})
}

// TestAccBudget_DataSourcePreservedOnUpdate verifies that an update changing
// another field, with data_source omitted, keeps the saved data source.
func TestAccBudget_DataSourcePreservedOnUpdate(t *testing.T) {
	n := acctest.RandInt()
	cfg := testAccBudgetDataSource(n, "")
	updated := strings.Replace(cfg, "amount        = 100", "amount        = 200", 1)
	path := tfjsonpath.New("data_source")

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {
				Source:            "hashicorp/time",
				VersionConstraint: "~> 0.13",
			},
		},
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			dataSourceStep(cfg, "doit_budget.this", path, billingDataSourceResolved),
			{
				Config: updated,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_budget.this", plancheck.ResourceActionUpdate),
					},
				},
			},
			dataSourceStep(updated, "doit_budget.this", path, billingDataSourceResolved),
			driftStep(updated),
		},
	})
}

func TestAccBudget_DataSourceDefault(t *testing.T) {
	n := acctest.RandInt()
	path := tfjsonpath.New("data_source")
	const addr = "doit_budget.this"

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {
				Source:            "hashicorp/time",
				VersionConstraint: "~> 0.13",
			},
		},
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			dataSourceStep(testAccBudgetDataSource(n, ""), addr, path, billingDataSourceResolved),
			driftStep(testAccBudgetDataSource(n, "")),
			{
				ResourceName:      addr,
				ImportState:       true,
				ImportStateVerify: true,
			},
			importGeneratedConfigStep(addr),
			dataSourceStep(testAccBudgetDataSource(n, "billing"), addr, path, knownvalue.StringExact("billing")),
			driftStep(testAccBudgetDataSource(n, "billing")),
			dataSourceStep(testAccBudgetDataSource(n, "billing-datahub"), addr, path, knownvalue.StringExact("billing-datahub")),
			driftStep(testAccBudgetDataSource(n, "billing-datahub")),
			// Removing the attribute keeps the saved value (not clearable).
			dataSourceStep(testAccBudgetDataSource(n, ""), addr, path, knownvalue.StringExact("billing-datahub")),
			driftStep(testAccBudgetDataSource(n, "")),
		},
	})
}

func testAccBudgetDataSource(i int, dataSource string) string {
	line := ""
	if dataSource != "" {
		line = fmt.Sprintf("data_source   = %q", dataSource)
	}
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-budget-ds-%d"
  amount        = 100
  currency      = "EUR"
  time_interval = "month"
  type          = "recurring"
  start_period  = local.start_period
  %s
  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
      mode   = "is"
      values = ["%s"]
    }
  ]
  collaborators = [
    {
      email = "%s"
      role  = "owner"
    },
  ]
}
`, budgetStartPeriod(), i, line, testAttribution(), testUser())
}
