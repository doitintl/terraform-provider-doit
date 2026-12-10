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

// These tests read the main CI tenant's existing Azure connections and do not
// assert their contents. They are part of the main suite: the tests that
// create a connection run in the onboarding suite, on another tenant.

type cloudconnectV2AzureManagementGroupsProbe struct {
	count    int
	apiTotal bool
}

var (
	cloudconnectV2AzureManagementGroupsProbeResult cloudconnectV2AzureManagementGroupsProbe
	cloudconnectV2AzureManagementGroupsProbeOnce   sync.Once
)

// getCloudconnectV2AzureManagementGroupsProbe probes the tenant once, so the
// pagination test skips when there is nothing to page through and knows
// whether row_count is a total.
func getCloudconnectV2AzureManagementGroupsProbe(t *testing.T) cloudconnectV2AzureManagementGroupsProbe {
	t.Helper()
	requireAccEnv(t)
	cloudconnectV2AzureManagementGroupsProbeOnce.Do(func() {
		count, apiTotal, err := provider.CloudconnectV2AzureManagementGroupsProbeForTest(t.Context(),
			os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"), os.Getenv("DOIT_CUSTOMER_CONTEXT"))
		if err != nil {
			t.Fatalf("Failed to list Azure connections: %v", err)
		}
		cloudconnectV2AzureManagementGroupsProbeResult = cloudconnectV2AzureManagementGroupsProbe{count: count, apiTotal: apiTotal}
	})
	return cloudconnectV2AzureManagementGroupsProbeResult
}

// TestAccCloudconnectV2AzureManagementGroupsDataSource_All reads every page.
func TestAccCloudconnectV2AzureManagementGroupsDataSource_All(t *testing.T) {
	const addr = "data.doit_cloudconnect_v2_azure_management_groups.all"
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `data "doit_cloudconnect_v2_azure_management_groups" "all" {}`,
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

// TestAccCloudconnectV2AzureManagementGroupsDataSource_Pagination reads one
// connection and continues from its page token.
func TestAccCloudconnectV2AzureManagementGroupsDataSource_Pagination(t *testing.T) {
	probe := getCloudconnectV2AzureManagementGroupsProbe(t)
	if probe.count < 2 {
		t.Skipf("Need at least 2 Azure management group connections to test pagination, got %d", probe.count)
	}
	const (
		first = "data.doit_cloudconnect_v2_azure_management_groups.first_page"
		next  = "data.doit_cloudconnect_v2_azure_management_groups.from_token"
	)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_cloudconnect_v2_azure_management_groups" "first_page" {
  max_results = 1
}

data "doit_cloudconnect_v2_azure_management_groups" "from_token" {
  max_results = 1
  page_token  = data.doit_cloudconnect_v2_azure_management_groups.first_page.page_token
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
