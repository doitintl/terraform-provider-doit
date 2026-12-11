package provider_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	testBillingV2AzureDataSourceAddr      = "data.doit_billing_v2_azure_subscription.this"
	testBillingV2AzureUpperDataSourceAddr = "data.doit_billing_v2_azure_subscription.upper"
	testBillingV2AzureListDataSourceAddr  = "data.doit_billing_v2_azure_subscriptions.all"
	testBillingV2AzurePageDataSourceAddr  = "data.doit_billing_v2_azure_subscriptions.page"
)

// TestAccOnboardingAzureBillingSubscriptionDataSources connects the test
// subscription and reads it by its id, by its id in upper case, through the
// list, and through a single page of the list. The lists depend on the
// resource, so they are read after it. The test is sequential: the tests
// share one Azure subscription (see TestAccOnboardingAzureBillingSubscription).
//
// The onboarding tenant has no other Azure billing connection, so there is no
// test that pages through two connections; the shared unit tests of
// list_data_source_pagination_internal_test.go cover the pagination.
func TestAccOnboardingAzureBillingSubscriptionDataSources(t *testing.T) {
	subscriptionID := strings.ToLower(os.Getenv("TEST_AZURE_BILLING_SUBSCRIPTION_ID"))
	config := testAccBillingV2AzureSubscriptionConfig(subscriptionID, "") + fmt.Sprintf(`
data "doit_billing_v2_azure_subscription" "this" {
  id = %[1]s.id
}

data "doit_billing_v2_azure_subscription" "upper" {
  id = upper(%[1]s.id)
}

data "doit_billing_v2_azure_subscriptions" "all" {
  depends_on = [%[1]s]
}

data "doit_billing_v2_azure_subscriptions" "page" {
  max_results = 1
  depends_on  = [%[1]s]
}
`, testBillingV2AzureSubscriptionAddr)

	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(testBillingV2AzureDataSourceAddr, tfjsonpath.New("id"), knownvalue.StringExact(subscriptionID)),
		// The API matches the id without case; id keeps the configured
		// spelling and subscription_id is the API's lower-case one.
		statecheck.ExpectKnownValue(testBillingV2AzureUpperDataSourceAddr, tfjsonpath.New("id"), knownvalue.StringExact(strings.ToUpper(subscriptionID))),
		statecheck.ExpectKnownValue(testBillingV2AzureUpperDataSourceAddr, tfjsonpath.New("subscription_id"), knownvalue.StringExact(subscriptionID)),
		statecheck.ExpectKnownValue(testBillingV2AzureListDataSourceAddr, tfjsonpath.New("items"),
			anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
				"id":              knownvalue.StringExact(subscriptionID),
				"subscription_id": knownvalue.StringExact(subscriptionID),
				"storage_account": knownvalue.StringExact(os.Getenv("TEST_AZURE_BILLING_STORAGE_ACCOUNT")),
			})}),
		statecheck.ExpectKnownValue(testBillingV2AzureListDataSourceAddr, tfjsonpath.New("page_token"), knownvalue.Null()),
		statecheck.ExpectKnownValue(testBillingV2AzureListDataSourceAddr, tfjsonpath.New("max_results"), knownvalue.Null()),
		statecheck.ExpectKnownValue(testBillingV2AzurePageDataSourceAddr, tfjsonpath.New("items"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue(testBillingV2AzurePageDataSourceAddr, tfjsonpath.New("max_results"), knownvalue.Int64Exact(1)),
		// rowCount is the total across all pages, so a single page reports
		// the same count as the full read.
		statecheck.CompareValuePairs(
			testBillingV2AzurePageDataSourceAddr, tfjsonpath.New("row_count"),
			testBillingV2AzureListDataSourceAddr, tfjsonpath.New("row_count"),
			compare.ValuesSame(),
		),
	}
	// The data source reads what the resource stored. is_billing_ingested
	// changes in the background, so it is not compared.
	for _, name := range []string{
		"id", "subscription_id", "resource_group", "storage_account", "container", "directory_prefix",
		"directory", "focus_directory", "amortized_cost_enabled", "etag", "create_time",
	} {
		checks = append(checks, statecheck.CompareValuePairs(
			testBillingV2AzureSubscriptionAddr, tfjsonpath.New(name),
			testBillingV2AzureDataSourceAddr, tfjsonpath.New(name),
			compare.ValuesSame(),
		))
	}

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one Azure billing subscription
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccOnboardingPreCheck(t, "Azure", testAccBillingV2AzureSubscriptionVars...),
		TerraformVersionChecks:   testAccTFVersionChecks,
		CheckDestroy:             testAccCheckBillingV2AzureSubscriptionDestroyed,
		Steps: []resource.TestStep{
			{
				Config:            config,
				ConfigStateChecks: checks,
				// Every page read: the API's total and the connections fetched agree.
				Check: resource.TestCheckResourceAttrPair(testBillingV2AzureListDataSourceAddr, "row_count", testBillingV2AzureListDataSourceAddr, "items.#"),
			},
			expectEmptyPlanStep(config),
		},
	})
}
