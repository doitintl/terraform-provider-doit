package provider_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const testBillingV2AwsRequirementsAddr = "data.doit_billing_v2_aws_requirements.this"

// TestAccBillingV2AwsRequirements resolves the requirements for the billing
// test account. Every AWS billing route answers 403
// onboarding.billing_customer_type_unsupported for customers of a reseller
// (MTS), so the test needs credentials of a direct-customer tenant and skips
// unless TEST_AWS_BILLING_ACCOUNT_ID and TEST_AWS_BILLING_S3_BUCKET are set.
// The endpoint only reads, so it runs in parallel. It asserts the shape of the
// result, not the policy contents, which DoiT may change.
func TestAccBillingV2AwsRequirements(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_BILLING_ACCOUNT_ID")
	bucket := os.Getenv("TEST_AWS_BILLING_S3_BUCKET")
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccPreCheckFunc(t)()
			if accountID == "" || bucket == "" {
				t.Skip("TEST_AWS_BILLING_ACCOUNT_ID and TEST_AWS_BILLING_S3_BUCKET must be set (direct-customer tenant only)")
			}
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "doit_billing_v2_aws_requirements" "this" {
  account_id = %q
  s3_bucket  = %q
}
`, accountID, bucket),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("account_id"), knownvalue.StringExact(accountID)),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("s3_bucket"), knownvalue.StringExact(bucket)),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("role_name"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("external_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("trust_policy_document"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("policies"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"name":     knownvalue.NotNull(),
							"document": knownvalue.NotNull(),
						})}),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("prerequisites"), nonEmptyList{}),
				},
			},
		},
	})
}
