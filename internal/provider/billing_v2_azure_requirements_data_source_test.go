package provider_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const testBillingV2AzureRequirementsAddr = "data.doit_billing_v2_azure_requirements.this"

// TestAccOnboardingAzureBillingRequirements resolves the Azure billing
// requirements of the onboarding tenant. The data source has no inputs, so
// the test needs no variables beyond the credentials. It runs in the
// onboarding acceptance workflow with the other billing tests (see
// testAccOnboardingPreCheck). The endpoint only reads, so it runs in
// parallel. It asserts the shape of the result, not values DoiT may change.
func TestAccOnboardingAzureBillingRequirements(t *testing.T) {
	uuid := regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccOnboardingPreCheck(t, "Azure"),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `data "doit_billing_v2_azure_requirements" "this" {}`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testBillingV2AzureRequirementsAddr, tfjsonpath.New("storage_account_name"),
						knownvalue.StringRegexp(regexp.MustCompile(`^[a-z0-9]{3,24}$`))),
					statecheck.ExpectKnownValue(testBillingV2AzureRequirementsAddr, tfjsonpath.New("required_storage_account_tags"),
						knownvalue.MapPartial(map[string]knownvalue.Check{"doit-customer-id": knownvalue.NotNull()})),
					statecheck.ExpectKnownValue(testBillingV2AzureRequirementsAddr, tfjsonpath.New("lighthouse").AtMapKey("managed_by_tenant_id"),
						knownvalue.StringRegexp(uuid)),
					statecheck.ExpectKnownValue(testBillingV2AzureRequirementsAddr, tfjsonpath.New("lighthouse").AtMapKey("msp_offer_name"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AzureRequirementsAddr, tfjsonpath.New("lighthouse").AtMapKey("authorizations"),
						anyListElement{knownvalue.ObjectExact(map[string]knownvalue.Check{
							"principal_id":       knownvalue.StringRegexp(uuid),
							"role_definition_id": knownvalue.StringRegexp(uuid),
							"display_name":       knownvalue.NotNull(),
						})}),
					statecheck.ExpectKnownValue(testBillingV2AzureRequirementsAddr, tfjsonpath.New("defaults"),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							"resource_group":      knownvalue.NotNull(),
							"container":           knownvalue.NotNull(),
							"directory_prefix":    knownvalue.NotNull(),
							"blob_retention_days": knownvalue.NotNull(),
						})),
					statecheck.ExpectKnownValue(testBillingV2AzureRequirementsAddr, tfjsonpath.New("export_settings").AtMapKey("required_export_type"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AzureRequirementsAddr, tfjsonpath.New("export_settings").AtMapKey("optional_export_types"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AzureRequirementsAddr, tfjsonpath.New("prerequisites"), nonEmptyList{}),
				},
			},
		},
	})
}
