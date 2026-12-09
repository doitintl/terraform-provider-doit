package provider_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccPs4cAwsOrganizationDataSource_Basic(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				// Chain: list organizations -> pick the first -> get it by ID.
				// No dedicated test env var; the test tenant's only PS4C AWS
				// organization is discovered live instead.
				Config: testAccPs4cAwsOrganizationDataSourceConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_ps4c_aws_organization.test", "management_account_id"),
					resource.TestCheckResourceAttrPair(
						"data.doit_ps4c_aws_organization.test", "management_account_id",
						"data.doit_ps4c_aws_organizations.list", "items.0.management_account_id",
					),
				),
				// The test tenant's only organization is not onboarded to PS4C,
				// so every onboarding-dependent nested object is expected to
				// resolve to null rather than erroring — this is the one
				// live-known fact about the test data and directly exercises
				// the nil-handling path in the mapping code.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_ps4c_aws_organization.test", tfjsonpath.New("onboarding_status"), knownvalue.Null()),
					statecheck.ExpectKnownValue("data.doit_ps4c_aws_organization.test", tfjsonpath.New("stats30d"), knownvalue.Null()),
					statecheck.ExpectKnownValue("data.doit_ps4c_aws_organization.test", tfjsonpath.New("savings_totals"), knownvalue.Null()),
					statecheck.ExpectKnownValue("data.doit_ps4c_aws_organization.test", tfjsonpath.New("monthly_potential_savings"), knownvalue.Null()),
					statecheck.ExpectKnownValue("data.doit_ps4c_aws_organization.test", tfjsonpath.New("monthly_stats"), knownvalue.Null()),
					statecheck.ExpectKnownValue("data.doit_ps4c_aws_organization.test", tfjsonpath.New("daily_coverage"), knownvalue.Null()),
				},
			},
			// Drift verification: re-apply the same config should produce an empty plan.
			{
				Config: testAccPs4cAwsOrganizationDataSourceConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccPs4cAwsOrganizationDataSource_DiscountView sends every accepted
// discount_view value to the API and checks that state keeps what was
// configured (the API never returns it). A probe on the test tenant (2026-12-09)
// found that its only organization, which is not onboarded, accepts all four
// values and returns the same body as without the parameter, so the nested
// monthly_stats and daily_coverage are null here and the discount's effect on
// their figures is covered only by the unit tests of the request.
func TestAccPs4cAwsOrganizationDataSource_DiscountView(t *testing.T) {
	const addr = "data.doit_ps4c_aws_organization.test"

	for _, view := range []string{"none", "edp", "ppa", "edp_ppa"} {
		t.Run(view, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps: []resource.TestStep{
					{
						Config: testAccPs4cAwsOrganizationDataSourceConfigWithDiscountView(view),
						ConfigStateChecks: []statecheck.StateCheck{
							statecheck.ExpectKnownValue(addr, tfjsonpath.New("discount_view"), knownvalue.StringExact(view)),
						},
					},
					// Drift verification: re-apply the same config should produce an empty plan.
					{
						Config: testAccPs4cAwsOrganizationDataSourceConfigWithDiscountView(view),
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PreApply: []plancheck.PlanCheck{
								plancheck.ExpectEmptyPlan(),
							},
						},
					},
				},
			})
		})
	}
}

// TestAccPs4cAwsOrganizationDataSource_DiscountViewOmitted pins that an omitted
// discount_view stays null in state, although the API applies the account's
// saved selection.
func TestAccPs4cAwsOrganizationDataSource_DiscountViewOmitted(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccPs4cAwsOrganizationDataSourceConfig(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_ps4c_aws_organization.test", tfjsonpath.New("discount_view"), knownvalue.Null()),
				},
			},
		},
	})
}

// TestAccPs4cAwsOrganizationDataSource_DiscountViewInvalid pins that the
// provider rejects a value outside the enum at plan time. The API matches
// case-insensitively, but the schema validator is case-sensitive, so an
// uppercase value is rejected as well. The read never reaches the API.
func TestAccPs4cAwsOrganizationDataSource_DiscountViewInvalid(t *testing.T) {
	for _, view := range []string{"EDP", "bogus"} {
		t.Run(view, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps: []resource.TestStep{
					{
						Config:      testAccPs4cAwsOrganizationDataSourceConfigDirectWithDiscountView("123456789012", view),
						PlanOnly:    true,
						ExpectError: regexp.MustCompile(`(?s)discount_view.*value must be one of`),
					},
				},
			})
		})
	}
}

func TestAccPs4cAwsOrganizationDataSource_NotFound(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccPs4cAwsOrganizationDataSourceConfigDirect("999999999999"),
				ExpectError: regexp.MustCompile(`(?i)not found`),
			},
		},
	})
}

func testAccPs4cAwsOrganizationDataSourceConfig() string {
	return testAccPs4cAwsOrganizationDataSourceConfigWithDiscountView("")
}

// testAccPs4cAwsOrganizationDataSourceConfigWithDiscountView chains the list
// data source into the single organization read. An empty discountView omits
// the attribute.
func testAccPs4cAwsOrganizationDataSourceConfigWithDiscountView(discountView string) string {
	discountViewLine := ""
	if discountView != "" {
		discountViewLine = `discount_view         = "` + discountView + `"`
	}
	return `
data "doit_ps4c_aws_organizations" "list" {}

locals {
  organizations = data.doit_ps4c_aws_organizations.list.items
  # A conditional fallback avoids indexing an empty list directly (Terraform
  # "check" blocks don't short-circuit other expressions, so a raw items[0]
  # here would still panic with an opaque index error even with a check
  # block asserting non-emptiness elsewhere in the config). The lifecycle
  # precondition below is what actually raises the clear error message,
  # before doit_ps4c_aws_organization.test is ever read.
  first_management_account_id = length(local.organizations) > 0 ? local.organizations[0].management_account_id : "000000000000"
}

data "doit_ps4c_aws_organization" "test" {
  management_account_id = local.first_management_account_id
  ` + discountViewLine + `

  lifecycle {
    precondition {
      condition     = length(local.organizations) > 0
      error_message = "No PS4C AWS organizations returned; cannot run doit_ps4c_aws_organization tests."
    }
  }
}
`
}

func testAccPs4cAwsOrganizationDataSourceConfigDirect(managementAccountID string) string {
	return `
data "doit_ps4c_aws_organization" "test" {
  management_account_id = "` + managementAccountID + `"
}
`
}

func testAccPs4cAwsOrganizationDataSourceConfigDirectWithDiscountView(managementAccountID, discountView string) string {
	return `
data "doit_ps4c_aws_organization" "test" {
  management_account_id = "` + managementAccountID + `"
  discount_view         = "` + discountView + `"
}
`
}
