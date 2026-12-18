package provider_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const testBillingV2AwsAccountAddr = "doit_billing_v2_aws_account.this"

// testAccBillingV2AwsAccountVars are the variables of the billing account
// tests: a management account with the doitintl_cmp role and policy of
// doit_billing_v2_aws_requirements, and a Data Export writing to the bucket.
var testAccBillingV2AwsAccountVars = []string{"TEST_AWS_BILLING_ACCOUNT_ID", "TEST_AWS_BILLING_S3_BUCKET", "TEST_AWS_BILLING_EXPORT_NAME"}

func testAccBillingV2AwsAccountConfig(extra string) string {
	return fmt.Sprintf(`
resource "doit_billing_v2_aws_account" "this" {
  account_id  = %q
  s3bucket    = %q
  export_name = %q
%s
}
`, os.Getenv("TEST_AWS_BILLING_ACCOUNT_ID"), os.Getenv("TEST_AWS_BILLING_S3_BUCKET"), os.Getenv("TEST_AWS_BILLING_EXPORT_NAME"), extra)
}

// testAccCheckBillingV2AwsAccountDestroyed checks that the account's billing
// onboarding is gone after the test.
func testAccCheckBillingV2AwsAccountDestroyed(_ *terraform.State) error {
	accountID := os.Getenv("TEST_AWS_BILLING_ACCOUNT_ID")
	// The retry client has no elapsed-time limit of its own: bound the read.
	ctx, cancel := context.WithTimeout(context.Background(), provider.DefaultReadTimeout)
	defer cancel()
	exists, err := provider.BillingV2AwsAccountExistsForTest(ctx,
		os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"), os.Getenv("DOIT_CUSTOMER_CONTEXT"), accountID)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("the billing onboarding of AWS account %s still exists", accountID)
	}
	return nil
}

// testAccBillingV2AwsAccountPreCheck is the PreCheck of the tests that onboard
// the test account. It deletes an onboarding that an aborted run left behind on
// the onboarding tenant, including one whose activation failed, so the test
// starts from an account that is not onboarded there. An onboarding of the
// account by another DoiT customer is out of the token's reach: the create then
// fails with account_already_connected until that customer disconnects it.
func testAccBillingV2AwsAccountPreCheck(t *testing.T) func() {
	return func() {
		testAccOnboardingPreCheck(t, "Aws", testAccBillingV2AwsAccountVars...)()
		// The retry client has no elapsed-time limit of its own: bound the delete.
		ctx, cancel := context.WithTimeout(t.Context(), provider.DefaultDeleteTimeout)
		defer cancel()
		if err := provider.DeleteBillingV2AwsAccountForTest(ctx, os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"),
			os.Getenv("DOIT_CUSTOMER_CONTEXT"), os.Getenv("TEST_AWS_BILLING_ACCOUNT_ID")); err != nil {
			t.Fatalf("deleting the leftover onboarding of the test account: %v", err)
		}
	}
}

// TestAccOnboardingAwsBillingAccount onboards the test account with
// ready_to_activate, which activates billing within the create, then imports
// it and destroys it. Destroying deletes the account's DoiT assets on the
// onboarding tenant, so the test is sequential: the tests share one account.
func TestAccOnboardingAwsBillingAccount(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_BILLING_ACCOUNT_ID")
	active := testAccBillingV2AwsAccountConfig(`  ready_to_activate = true`)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one AWS billing account
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccBillingV2AwsAccountPreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		CheckDestroy:             testAccCheckBillingV2AwsAccountDestroyed,
		Steps: []resource.TestStep{
			// The API default (false) onboards with a CloudFormation stack,
			// which Terraform cannot complete: refused at plan time.
			{
				Config:      testAccBillingV2AwsAccountConfig(""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Stack Onboarding Is Not Supported`),
			},
			{
				Config: active,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testBillingV2AwsAccountAddr, plancheck.ResourceActionCreate),
						plancheck.ExpectUnknownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("export_version")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("id"), knownvalue.StringExact(accountID)),
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("state"), knownvalue.StringExact("active")),
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("next"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("ready_to_activate"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("export_version"), knownvalue.StringExact("2.0")),
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("stack").AtMapKey("state"), knownvalue.StringExact("skipped")),
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("activation").AtMapKey("asset_discovery"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("activate_time"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("errors"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("exports").AtMapKey("items"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"name":     knownvalue.StringExact(os.Getenv("TEST_AWS_BILLING_EXPORT_NAME")),
							"selected": knownvalue.Bool(true),
						})}),
					// Empty once billing is active.
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("exports").AtMapKey("invalid_items"),
						knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			{
				Config: active,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// Without export_name, as after an import of an account onboarded
			// elsewhere: the stored export stays.
			{
				Config: fmt.Sprintf(`
resource "doit_billing_v2_aws_account" "this" {
  account_id        = %q
  s3bucket          = %q
  ready_to_activate = true
}
`, accountID, os.Getenv("TEST_AWS_BILLING_S3_BUCKET")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				ResourceName:      testBillingV2AwsAccountAddr,
				ImportState:       true,
				ImportStateId:     accountID,
				ImportStateVerify: true,
				// Only the create response contains activation.
				ImportStateVerifyIgnore: []string{"activation", "activation.%", "activation.asset_discovery", "timeouts"},
			},
			{
				ResourceName:    testBillingV2AwsAccountAddr,
				ImportState:     true,
				ImportStateId:   accountID,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			// Only timeouts can change in place: the update reads the account
			// and writes nothing. The omitted export_version plans unknown
			// here, which must not replace the account.
			{
				Config: testAccBillingV2AwsAccountConfig(`  ready_to_activate = true
  timeouts = { create = "10m" }`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testBillingV2AwsAccountAddr, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					// activation is from the create; the update keeps it.
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("activation").AtMapKey("asset_discovery"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("state"), knownvalue.StringExact("active")),
					// The omitted export_version planned unknown and resolved from the API.
					statecheck.ExpectKnownValue(testBillingV2AwsAccountAddr, tfjsonpath.New("export_version"), knownvalue.StringExact("2.0")),
				},
			},
			{
				Config: testAccBillingV2AwsAccountConfig(`  ready_to_activate = true
  timeouts = { create = "10m" }`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				ResourceName:      testBillingV2AwsAccountAddr,
				ImportState:       true,
				ImportStateId:     accountID,
				ImportStateVerify: true,
				// activation is only in the create response, and timeouts are
				// configuration only.
				ImportStateVerifyIgnore: []string{"activation", "activation.%", "activation.asset_discovery", "timeouts", "timeouts.%", "timeouts.create"},
			},
			{
				ResourceName:    testBillingV2AwsAccountAddr,
				ImportState:     true,
				ImportStateId:   accountID,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}
