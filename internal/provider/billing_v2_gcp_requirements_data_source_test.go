package provider_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccOnboardingGcpBillingRequirements reads the requirements of the
// onboarding tenant. It runs in the onboarding acceptance workflow (see
// testAccOnboardingPreCheck): the first read for a customer reserves its DoiT
// service account, which belongs to the tenant that connects billing.
func TestAccOnboardingGcpBillingRequirements(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccOnboardingPreCheck(t, "Gcp"),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `data "doit_billing_v2_gcp_requirements" "this" {}`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_billing_v2_gcp_requirements.this", tfjsonpath.New("service_account_email"),
						knownvalue.StringRegexp(regexp.MustCompile(`^[^@\s]+@[^@\s]+\.iam\.gserviceaccount\.com$`))),
					// The roles are DoiT's to change; where each is granted is documented.
					statecheck.ExpectKnownValue("data.doit_billing_v2_gcp_requirements.this", tfjsonpath.New("grants"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{"target": knownvalue.StringExact("billing_account")}),
							knownvalue.ObjectPartial(map[string]knownvalue.Check{"target": knownvalue.StringExact("export_dataset")}),
						})),
					statecheck.ExpectKnownValue("data.doit_billing_v2_gcp_requirements.this", tfjsonpath.New("prerequisites"), nonEmptyList{}),
				},
			},
		},
	})
}
