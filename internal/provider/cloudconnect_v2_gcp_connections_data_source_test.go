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

// These tests read the main CI tenant's existing Google Cloud connections and
// do not assert their contents. The connections of the TEST_GCP_*_SERVICE_ACCOUNT
// tests, which other tests create and delete, are among them, so the total can
// change between two reads. They use resource.Test, so they never overlap those
// tests: in one process Go runs sequential tests one at a time, and CI runs
// them all in the serial job.

type cloudconnectV2GcpConnectionsProbe struct {
	count    int
	apiTotal bool
}

var (
	cloudconnectV2GcpConnectionsProbeResult cloudconnectV2GcpConnectionsProbe
	cloudconnectV2GcpConnectionsProbeOnce   sync.Once
)

// getCloudconnectV2GcpConnectionsProbe probes the tenant once, so the
// pagination test skips when there is nothing to page through and knows
// whether row_count is a total.
func getCloudconnectV2GcpConnectionsProbe(t *testing.T) cloudconnectV2GcpConnectionsProbe {
	t.Helper()
	requireAccEnv(t)
	cloudconnectV2GcpConnectionsProbeOnce.Do(func() {
		count, apiTotal, err := provider.CloudconnectV2GcpConnectionsProbeForTest(t.Context(),
			os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"), os.Getenv("DOIT_CUSTOMER_CONTEXT"))
		if err != nil {
			t.Fatalf("Failed to list Google Cloud connections: %v", err)
		}
		cloudconnectV2GcpConnectionsProbeResult = cloudconnectV2GcpConnectionsProbe{count: count, apiTotal: apiTotal}
	})
	return cloudconnectV2GcpConnectionsProbeResult
}

// TestAccCloudconnectV2GcpConnectionsDataSource_All reads every page.
func TestAccCloudconnectV2GcpConnectionsDataSource_All(t *testing.T) {
	const addr = "data.doit_cloudconnect_v2_gcp_connections.all"
	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: the GCP connection tests change the total it asserts
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `data "doit_cloudconnect_v2_gcp_connections" "all" {}`,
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

// TestAccCloudconnectV2GcpConnectionsDataSource_Pagination reads one
// connection and continues from its page token.
func TestAccCloudconnectV2GcpConnectionsDataSource_Pagination(t *testing.T) {
	probe := getCloudconnectV2GcpConnectionsProbe(t)
	if probe.count < 2 {
		t.Skipf("Need at least 2 Google Cloud connections to test pagination, got %d", probe.count)
	}
	const (
		first = "data.doit_cloudconnect_v2_gcp_connections.first_page"
		next  = "data.doit_cloudconnect_v2_gcp_connections.from_token"
	)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: the GCP connection tests change the total it asserts
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_cloudconnect_v2_gcp_connections" "first_page" {
  max_results = 1
}

data "doit_cloudconnect_v2_gcp_connections" "from_token" {
  max_results = 1
  page_token  = data.doit_cloudconnect_v2_gcp_connections.first_page.page_token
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
