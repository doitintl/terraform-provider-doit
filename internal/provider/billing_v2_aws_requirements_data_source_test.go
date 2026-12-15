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

var testBillingV2AwsRequirementsDataExport = tfjsonpath.New("export").AtMapKey("data_export")

// TestAccOnboardingAwsBillingRequirements resolves the requirements for the
// billing test account. Every AWS billing route answers 403
// onboarding.billing_customer_type_unsupported for customers of a reseller
// (MTS), so the test runs with the credentials of a direct-customer tenant, in
// the onboarding acceptance workflow (see testAccOnboardingPreCheck).
// The endpoint only reads, so it runs in parallel. It asserts the shape of the
// result, not the policy contents, which DoiT may change.
func TestAccOnboardingAwsBillingRequirements(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_BILLING_ACCOUNT_ID")
	bucket := os.Getenv("TEST_AWS_BILLING_S3_BUCKET")
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccOnboardingPreCheck(t, "Aws", "TEST_AWS_BILLING_ACCOUNT_ID", "TEST_AWS_BILLING_S3_BUCKET"),
		TerraformVersionChecks:   testAccTFVersionChecks,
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
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("role_path"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("role_description"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("external_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("trust_policy_document"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("policies"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"name":     knownvalue.NotNull(),
							"path":     knownvalue.NotNull(),
							"document": knownvalue.NotNull(),
						})}),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("export").AtMapKey("s3encryption"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, testBillingV2AwsRequirementsDataExport.AtMapKey("table"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, testBillingV2AwsRequirementsDataExport.AtMapKey("supported_formats"),
						anyListElement{knownvalue.ObjectExact(map[string]knownvalue.Check{
							"format":      knownvalue.NotNull(),
							"compression": knownvalue.NotNull(),
						})}),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, testBillingV2AwsRequirementsDataExport.AtMapKey("recommended_format"),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							"format":      knownvalue.NotNull(),
							"compression": knownvalue.NotNull(),
						})),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, testBillingV2AwsRequirementsDataExport.AtMapKey("table_configurations"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, testBillingV2AwsRequirementsDataExport.AtMapKey("required_columns"),
						anyListElement{knownvalue.StringExact("identity_line_item_id")}),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, testBillingV2AwsRequirementsDataExport.AtMapKey("recommended_columns"),
						anyListElement{knownvalue.StringExact("line_item_resource_id")}),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, testBillingV2AwsRequirementsDataExport.AtMapKey("s3bucket_policy_document"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsRequirementsAddr, tfjsonpath.New("prerequisites"), nonEmptyList{}),
				},
			},
		},
	})
}
