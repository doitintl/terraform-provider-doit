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

// These tests read the tenant's existing AWS connections and do not assert
// their contents. The connection of TEST_AWS_ACCOUNT_ID, which other tests
// create and delete, is one of them, so the list can change while they run.
// They use resource.Test, so they never overlap those tests: in one process Go
// runs sequential tests one at a time, and CI runs them all in the serial job.

type cloudconnectV2AwsAccountsProbe struct {
	count    int
	apiTotal bool
}

var (
	cloudconnectV2AwsAccountsProbeResult cloudconnectV2AwsAccountsProbe
	cloudconnectV2AwsAccountsProbeOnce   sync.Once
)

// getCloudconnectV2AwsAccountsProbe probes the tenant once, so the pagination
// test skips when there is nothing to page through and knows whether
// row_count is a total.
func getCloudconnectV2AwsAccountsProbe(t *testing.T) cloudconnectV2AwsAccountsProbe {
	t.Helper()
	requireAccEnv(t)
	cloudconnectV2AwsAccountsProbeOnce.Do(func() {
		count, apiTotal, err := provider.CloudconnectV2AwsAccountsProbeForTest(t.Context(),
			os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"), os.Getenv("DOIT_CUSTOMER_CONTEXT"))
		if err != nil {
			t.Fatalf("Failed to list AWS connections: %v", err)
		}
		cloudconnectV2AwsAccountsProbeResult = cloudconnectV2AwsAccountsProbe{count: count, apiTotal: apiTotal}
	})
	return cloudconnectV2AwsAccountsProbeResult
}

// TestAccCloudconnectV2AwsAccountsDataSource_All reads every page.
func TestAccCloudconnectV2AwsAccountsDataSource_All(t *testing.T) {
	const addr = "data.doit_cloudconnect_v2_aws_accounts.all"
	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: reads the connection of TEST_AWS_ACCOUNT_ID that serial tests create and delete
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `data "doit_cloudconnect_v2_aws_accounts" "all" {}`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("page_token"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("max_results"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("items"), knownvalue.NotNull()),
				},
				// Every page read: the total and the items fetched agree.
				Check: resource.TestCheckResourceAttrPair(addr, "row_count", addr, "items.#"),
			},
		},
	})
}

// TestAccCloudconnectV2AwsAccountsDataSource_Pagination reads one connection
// and continues from its page token.
func TestAccCloudconnectV2AwsAccountsDataSource_Pagination(t *testing.T) {
	probe := getCloudconnectV2AwsAccountsProbe(t)
	if probe.count < 2 {
		t.Skipf("Need at least 2 AWS connections to test pagination, got %d", probe.count)
	}
	const (
		first = "data.doit_cloudconnect_v2_aws_accounts.first_page"
		next  = "data.doit_cloudconnect_v2_aws_accounts.from_token"
	)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: reads the connection of TEST_AWS_ACCOUNT_ID that serial tests create and delete
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_cloudconnect_v2_aws_accounts" "first_page" {
  max_results = 1
}

data "doit_cloudconnect_v2_aws_accounts" "from_token" {
  max_results = 1
  page_token  = data.doit_cloudconnect_v2_aws_accounts.first_page.page_token
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(first, tfjsonpath.New("items"), knownvalue.ListSizeExact(1)),
					statecheck.ExpectKnownValue(first, tfjsonpath.New("max_results"), knownvalue.Int64Exact(1)),
					statecheck.ExpectKnownValue(first, tfjsonpath.New("page_token"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(next, tfjsonpath.New("items"), knownvalue.ListSizeExact(1)),
					// Items are ordered by id, so the token's read starts at another one.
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
