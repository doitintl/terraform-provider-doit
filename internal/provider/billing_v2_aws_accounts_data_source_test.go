package provider_test

import (
	"os"
	"sync"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// This test reads the onboarding tenant's existing AWS billing accounts and
// does not assert their contents. It is parallel: Go starts parallel tests
// only after every sequential one has finished, so it does not overlap the
// tests that onboard and delete TEST_AWS_BILLING_ACCOUNT_ID.

type billingV2AwsAccountsProbe struct {
	count    int
	apiTotal bool
}

var (
	billingV2AwsAccountsProbeResult billingV2AwsAccountsProbe
	billingV2AwsAccountsProbeOnce   sync.Once
)

// getBillingV2AwsAccountsProbe probes the tenant once, so the pagination test
// skips when there is nothing to page through and knows whether row_count is
// a total. Call it after testAccOnboardingPreCheck, which skips outside the
// onboarding run: the main tenant answers 403.
func getBillingV2AwsAccountsProbe(t *testing.T) billingV2AwsAccountsProbe {
	t.Helper()
	billingV2AwsAccountsProbeOnce.Do(func() {
		count, apiTotal, err := provider.BillingV2AwsAccountsProbeForTest(t.Context(),
			os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"), os.Getenv("DOIT_CUSTOMER_CONTEXT"))
		if err != nil {
			t.Fatalf("Failed to list AWS billing accounts: %v", err)
		}
		billingV2AwsAccountsProbeResult = billingV2AwsAccountsProbe{count: count, apiTotal: apiTotal}
	})
	return billingV2AwsAccountsProbeResult
}

// TestAccOnboardingAwsBillingAccounts_Pagination reads one account and
// continues from its page token.
func TestAccOnboardingAwsBillingAccounts_Pagination(t *testing.T) {
	preCheck := testAccOnboardingPreCheck(t, "Aws")
	preCheck()
	probe := getBillingV2AwsAccountsProbe(t)
	if probe.count < 2 {
		t.Skipf("Need at least 2 AWS billing accounts to test pagination, got %d", probe.count)
	}
	const (
		first = "data.doit_billing_v2_aws_accounts.first_page"
		next  = "data.doit_billing_v2_aws_accounts.from_token"
	)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 preCheck,
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				// With at least two accounts the first page has a token, so
				// the second read cannot start over at the first page.
				Config: `
data "doit_billing_v2_aws_accounts" "first_page" {
  max_results = 1
}

data "doit_billing_v2_aws_accounts" "from_token" {
  max_results = 1
  page_token  = data.doit_billing_v2_aws_accounts.first_page.page_token
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(first, tfjsonpath.New("items"), knownvalue.ListSizeExact(1)),
					statecheck.ExpectKnownValue(first, tfjsonpath.New("max_results"), knownvalue.Int64Exact(1)),
					statecheck.ExpectKnownValue(first, tfjsonpath.New("page_token"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(next, tfjsonpath.New("items"), knownvalue.ListSizeExact(1)),
					// Accounts are ordered by account ID, so the token's read
					// starts at another one.
					statecheck.CompareValuePairs(
						first, tfjsonpath.New("items").AtSliceIndex(0).AtMapKey("id"),
						next, tfjsonpath.New("items").AtSliceIndex(0).AtMapKey("id"),
						compare.ValuesDiffer(),
					),
				},
				Check: testCheckListPaginationRowCounts(first, next, probe.apiTotal),
			},
		},
	})
}
