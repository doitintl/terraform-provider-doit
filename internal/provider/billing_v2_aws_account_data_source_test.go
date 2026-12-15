package provider_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	testBillingV2AwsDataSourceAddr     = "data.doit_billing_v2_aws_account.this"
	testBillingV2AwsListDataSourceAddr = "data.doit_billing_v2_aws_accounts.all"
)

// TestAccOnboardingAwsBillingAccountDataSources onboards the test account and
// reads it by its account ID and through the list. The list depends on the
// resource, so it is read after it. The test is sequential: the tests share
// one AWS billing account (see TestAccOnboardingAwsBillingAccount).
func TestAccOnboardingAwsBillingAccountDataSources(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_BILLING_ACCOUNT_ID")
	config := testAccBillingV2AwsAccountConfig(`  ready_to_activate = true`) + fmt.Sprintf(`
data "doit_billing_v2_aws_account" "this" {
  id = %[1]s.id
}

data "doit_billing_v2_aws_accounts" "all" {
  depends_on = [%[1]s]
}
`, testBillingV2AwsAccountAddr)

	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(testBillingV2AwsDataSourceAddr, tfjsonpath.New("id"), knownvalue.StringExact(accountID)),
		statecheck.ExpectKnownValue(testBillingV2AwsDataSourceAddr, tfjsonpath.New("state"), knownvalue.StringExact("active")),
		statecheck.ExpectKnownValue(testBillingV2AwsDataSourceAddr, tfjsonpath.New("next"), knownvalue.Null()),
		statecheck.ExpectKnownValue(testBillingV2AwsDataSourceAddr, tfjsonpath.New("errors"), knownvalue.ListExact([]knownvalue.Check{})),
		// An active account has no invalid exports.
		statecheck.ExpectKnownValue(testBillingV2AwsDataSourceAddr, tfjsonpath.New("exports").AtMapKey("invalid_items"), knownvalue.ListExact([]knownvalue.Check{})),
		statecheck.ExpectKnownValue(testBillingV2AwsListDataSourceAddr, tfjsonpath.New("items"),
			anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
				"id":                knownvalue.StringExact(accountID),
				"account_id":        knownvalue.StringExact(accountID),
				"state":             knownvalue.StringExact("active"),
				"ready_to_activate": knownvalue.Bool(true),
				"exports": knownvalue.ObjectPartial(map[string]knownvalue.Check{
					"invalid_items": knownvalue.ListExact([]knownvalue.Check{}),
				}),
			})}),
		statecheck.ExpectKnownValue(testBillingV2AwsListDataSourceAddr, tfjsonpath.New("page_token"), knownvalue.Null()),
		statecheck.ExpectKnownValue(testBillingV2AwsListDataSourceAddr, tfjsonpath.New("max_results"), knownvalue.Null()),
	}
	// The data source reads what the resource stored. etag, activate_time and
	// the errors can change in the background, so they are not compared.
	for _, name := range []string{"id", "account_id", "s3bucket", "export_name", "export_version", "ready_to_activate", "state", "next", "stack", "exports"} {
		checks = append(checks, statecheck.CompareValuePairs(
			testBillingV2AwsAccountAddr, tfjsonpath.New(name),
			testBillingV2AwsDataSourceAddr, tfjsonpath.New(name),
			compare.ValuesSame(),
		))
	}

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one AWS billing account
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccBillingV2AwsAccountPreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		CheckDestroy:             testAccCheckBillingV2AwsAccountDestroyed,
		Steps: []resource.TestStep{
			{
				Config:            config,
				ConfigStateChecks: checks,
				// Every page read: the API's total and the accounts fetched agree.
				Check: resource.TestCheckResourceAttrPair(testBillingV2AwsListDataSourceAddr, "row_count", testBillingV2AwsListDataSourceAddr, "items.#"),
			},
			expectEmptyPlanStep(config),
		},
	})
}
