package provider_test

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccAlertsDataSource_MaxResultsOnly tests that setting max_results limits results
// and returns a page_token for fetching the next page.
func TestAccAlertsDataSource_MaxResultsOnly(t *testing.T) {
	alertCount := getAlertCount(t)
	if alertCount < 3 {
		t.Skipf("Need at least 3 alerts to test pagination, got %d", alertCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertsDataSourceMaxResultsConfig("2"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_alerts.limited", "alerts.#", "2"),
					resource.TestCheckResourceAttrSet("data.doit_alerts.limited", "page_token"),
				),
			},
			{
				Config:   testAccAlertsDataSourceMaxResultsConfig("2"),
				PlanOnly: true,
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccAlertsDataSourceMaxResultsConfig("2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertsDataSourceMaxResultsConfig(maxResults string) string {
	return fmt.Sprintf(`
data "doit_alerts" "limited" {
  max_results = "%s"
}
`, maxResults)
}

// TestAccAlertsDataSource_PageTokenOnly tests that setting only page_token (without max_results)
// auto-paginates starting from the token, returning a different set of items.
// Uses two chained data sources in one apply:
//   - "first_page": fetches 1 alert + page_token
//   - "from_token": auto-paginates from the token (should start at a different item)
func TestAccAlertsDataSource_PageTokenOnly(t *testing.T) {
	totalAlerts := getAlertCount(t)
	if totalAlerts < 2 {
		t.Skipf("Need at least 2 alerts to test page_token-only, got %d", totalAlerts)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_alerts" "first_page" {
  max_results = "1"
}
data "doit_alerts" "from_token" {
  page_token = data.doit_alerts.first_page.page_token
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_alerts.first_page", "alerts.#", "1"),
					resource.TestCheckResourceAttrSet("data.doit_alerts.first_page", "page_token"),
					resource.TestCheckResourceAttrSet("data.doit_alerts.from_token", "row_count"),
					resource.TestCheckNoResourceAttr("data.doit_alerts.from_token", "page_token"),
					// Verify page_token actually advanced to a different starting point
					testCheckResourceAttrNotEqualAttr(
						"data.doit_alerts.first_page", "alerts.0.id",
						"data.doit_alerts.from_token", "alerts.0.id"),
				),
			},
		},
	})
}

// TestAccAlertsDataSource_MaxResultsAndPageToken tests using both max_results and page_token together.
// Uses two chained data sources in one apply to avoid race conditions with parallel tests.
func TestAccAlertsDataSource_MaxResultsAndPageToken(t *testing.T) {
	alertCount := getAlertCount(t)
	if alertCount < 3 {
		t.Skipf("Need at least 3 alerts to test pagination, got %d", alertCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_alerts" "first_page" {
  max_results = "1"
}
data "doit_alerts" "paginated" {
  max_results = "1"
  page_token  = data.doit_alerts.first_page.page_token
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_alerts.first_page", "alerts.#", "1"),
					resource.TestCheckResourceAttrSet("data.doit_alerts.first_page", "page_token"),
					resource.TestCheckResourceAttr("data.doit_alerts.paginated", "alerts.#", "1"),
					// Verify page_token actually advanced to a different page
					testCheckResourceAttrNotEqualAttr(
						"data.doit_alerts.first_page", "alerts.0.id",
						"data.doit_alerts.paginated", "alerts.0.id"),
				),
			},
		},
	})
}

// TestAccAlertsDataSource_AutoPagination tests that without max_results, all alerts are fetched.
func TestAccAlertsDataSource_AutoPagination(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertsDataSourceConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Just verify row_count is set and pagination completed (no page_token)
					// Don't check specific values since parallel tests may change the count
					resource.TestCheckResourceAttrSet("data.doit_alerts.test", "row_count"),
					resource.TestCheckNoResourceAttr("data.doit_alerts.test", "page_token"),
				),
			},
		},
	})
}

// TestAccAlertsDataSource_OwnerAttribute verifies that the owner field is populated
// in list results. The owner field is only returned by the list endpoint.
func TestAccAlertsDataSource_OwnerAttribute(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertsDataSourceMaxResultsConfig("1"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_alerts.limited", "alerts.#", "1"),
					resource.TestCheckResourceAttrSet("data.doit_alerts.limited", "alerts.0.owner"),
				),
			},
		},
	})
}

func testAccAlertsDataSourceConfig() string {
	return `
data "doit_alerts" "test" {
}
`
}

// TestAccAlertsDataSource_NameContains tests filtering alerts with name_contains
// against both an existing alert (via chained data source) and a non-existent name.
func TestAccAlertsDataSource_NameContains(t *testing.T) {
	alertCount := getAlertCount(t)
	if alertCount < 1 {
		t.Skipf("Need at least 1 alert to test name_contains, got %d", alertCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertsDataSourceNameContainsConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_alerts.first", "alerts.0.name"),
					resource.TestCheckResourceAttrSet("data.doit_alerts.filtered", "alerts.0.id"),
					resource.TestCheckResourceAttrSet("data.doit_alerts.filtered", "row_count"),
					resource.TestCheckResourceAttr("data.doit_alerts.empty", "row_count", "0"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_alerts.empty", tfjsonpath.New("alerts"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccAlertsDataSourceNameContainsConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertsDataSourceNameContainsConfig() string {
	return `
data "doit_alerts" "first" {
  max_results = "1"
}

data "doit_alerts" "filtered" {
  name_contains = data.doit_alerts.first.alerts.0.name
}

data "doit_alerts" "empty" {
  name_contains = "nonexistent-alert-xyz-99999"
}
`
}

// Helper functions

var (
	alertCount     int
	alertCountOnce sync.Once
)

func getAlertCount(t *testing.T) int {
	t.Helper()
	requireAccEnv(t)
	alertCountOnce.Do(func() {
		alertCount = computeAlertCount(t)
	})
	return alertCount
}

func computeAlertCount(t *testing.T) int {
	t.Helper()
	client := getAPIClient(t)
	ctx := t.Context()

	var total int
	params := &models.ListAlertsParams{}
	for {
		resp, err := client.ListAlertsWithResponse(ctx, params)
		if err != nil {
			t.Fatalf("Failed to list alerts: %v", err)
		}
		if resp.JSON200 == nil || resp.JSON200.Alerts == nil {
			break
		}
		total += len(*resp.JSON200.Alerts)

		if resp.JSON200.PageToken == nil || *resp.JSON200.PageToken == "" {
			break
		}
		params.PageToken = resp.JSON200.PageToken
	}
	return total
}

func TestAccAlertsDataSource_UnknownConfigDeferredByCore(t *testing.T) {
	var readDataSourceCalls atomic.Int64
	providerFactory := providerserver.NewProtocol6WithError(provider.New("dev")())
	providerFactories := map[string]func() (tfprotov6.ProviderServer, error){
		"doit": func() (tfprotov6.ProviderServer, error) {
			server, err := providerFactory()
			if err != nil {
				return nil, err
			}

			return &readDataSourceCountingProviderServer{
				ProviderServer:      server,
				readDataSourceCalls: &readDataSourceCalls,
			}, nil
		},
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
provider "doit" {
  api_token = "unused"
  host      = "http://127.0.0.1:1"
}

resource "terraform_data" "upstream" {}

data "doit_alerts" "test" {
  filter = terraform_data.upstream.id
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("data.doit_alerts.test", plancheck.ResourceActionRead),
						plancheck.ExpectUnknownValue("data.doit_alerts.test", tfjsonpath.New("alerts")),
						plancheck.ExpectUnknownValue("data.doit_alerts.test", tfjsonpath.New("row_count")),
						plancheck.ExpectUnknownValue("data.doit_alerts.test", tfjsonpath.New("page_token")),
					},
				},
			},
		},
	})

	if calls := readDataSourceCalls.Load(); calls != 0 {
		t.Errorf("expected Terraform Core to defer ReadDataSource, got %d call(s)", calls)
	}
}
