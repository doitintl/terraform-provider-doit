package provider_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccReportsDataSource_MaxResultsOnly tests that setting max_results limits results.
func TestAccReportsDataSource_MaxResultsOnly(t *testing.T) {
	reportCount := getReportCount(t)
	if reportCount < 3 {
		t.Skipf("Need at least 3 reports to test pagination, got %d", reportCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportsDataSourceMaxResultsConfig("2"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_reports.limited", "reports.#", "2"),
					resource.TestCheckResourceAttrSet("data.doit_reports.limited", "page_token"),
				),
			},
			{
				Config:   testAccReportsDataSourceMaxResultsConfig("2"),
				PlanOnly: true,
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccReportsDataSourceMaxResultsConfig("2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportsDataSourceMaxResultsConfig(maxResults string) string {
	return fmt.Sprintf(`
data "doit_reports" "limited" {
  max_results = "%s"
}
`, maxResults)
}

// TestAccReportsDataSource_PageTokenOnly tests that setting only page_token (without max_results)
// auto-paginates starting from the token, returning a different set of items.
// Uses two chained data sources in one apply:
//   - "first_page": fetches 1 report + page_token
//   - "from_token": auto-paginates from the token (should start at a different item)
func TestAccReportsDataSource_PageTokenOnly(t *testing.T) {
	totalReports := getReportCount(t)
	if totalReports < 2 {
		t.Skipf("Need at least 2 reports to test page_token-only, got %d", totalReports)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_reports" "first_page" {
  max_results = "1"
}
data "doit_reports" "from_token" {
  page_token = data.doit_reports.first_page.page_token
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_reports.first_page", "reports.#", "1"),
					resource.TestCheckResourceAttrSet("data.doit_reports.first_page", "page_token"),
					resource.TestCheckResourceAttrSet("data.doit_reports.from_token", "row_count"),
					resource.TestCheckNoResourceAttr("data.doit_reports.from_token", "page_token"),
					// Verify page_token actually advanced to a different starting point
					testCheckResourceAttrNotEqualAttr(
						"data.doit_reports.first_page", "reports.0.id",
						"data.doit_reports.from_token", "reports.0.id"),
				),
			},
		},
	})
}

// TestAccReportsDataSource_MaxResultsAndPageToken tests using both parameters together.
// Uses two chained data sources in one apply to avoid race conditions with parallel tests.
func TestAccReportsDataSource_MaxResultsAndPageToken(t *testing.T) {
	reportCount := getReportCount(t)
	if reportCount < 3 {
		t.Skipf("Need at least 3 reports to test pagination, got %d", reportCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_reports" "first_page" {
  max_results = "1"
}
data "doit_reports" "paginated" {
  max_results = "1"
  page_token  = data.doit_reports.first_page.page_token
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_reports.first_page", "reports.#", "1"),
					resource.TestCheckResourceAttrSet("data.doit_reports.first_page", "page_token"),
					resource.TestCheckResourceAttr("data.doit_reports.paginated", "reports.#", "1"),
					// Verify page_token actually advanced to a different page
					testCheckResourceAttrNotEqualAttr(
						"data.doit_reports.first_page", "reports.0.id",
						"data.doit_reports.paginated", "reports.0.id"),
				),
			},
		},
	})
}

// TestAccReportsDataSource_AutoPagination tests that without max_results, all reports are fetched.
func TestAccReportsDataSource_AutoPagination(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportsDataSourceConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Just verify row_count is set and pagination completed (no page_token)
					// Don't check specific values since parallel tests may change the count
					resource.TestCheckResourceAttrSet("data.doit_reports.test", "row_count"),
					resource.TestCheckNoResourceAttr("data.doit_reports.test", "page_token"),
				),
			},
		},
	})
}

func testAccReportsDataSourceConfig() string {
	return `
data "doit_reports" "test" {
}
`
}

// TestAccReportsDataSource_NameContains tests filtering reports with name_contains
// against a report created in the test and a non-existent name.
func TestAccReportsDataSource_NameContains(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-reports-nc")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccReportsDataSourceNameContainsConfig(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_reports.filtered", "reports.#", "1"),
					resource.TestCheckResourceAttr("data.doit_reports.filtered", "reports.0.report_name", rName),
					resource.TestCheckResourceAttrPair("data.doit_reports.filtered", "reports.0.id", "doit_report.test", "id"),
					resource.TestCheckResourceAttr("data.doit_reports.filtered", "row_count", "1"),
					resource.TestCheckResourceAttr("data.doit_reports.empty", "row_count", "0"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_reports.empty", tfjsonpath.New("reports"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccReportsDataSourceNameContainsConfig(rName),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccReportsDataSourceNameContainsConfig(name string) string {
	return fmt.Sprintf(`
resource "doit_report" "test" {
  name        = %q
  description = "test report for reports data source name_contains"
  config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation    = "total"
    time_interval  = "month"
    data_source    = "billing"
    display_values = "actuals_only"
    currency       = "USD"
    layout         = "table"
  }
}

data "doit_reports" "filtered" {
  name_contains = doit_report.test.name
}

data "doit_reports" "empty" {
  name_contains = "nonexistent-report-xyz-99999"
}
`, name)
}

// Helper functions

var (
	reportCount     int
	reportCountOnce sync.Once
)

func getReportCount(t *testing.T) int {
	t.Helper()
	requireAccEnv(t)
	reportCountOnce.Do(func() {
		reportCount = computeReportCount(t)
	})
	return reportCount
}

func computeReportCount(t *testing.T) int {
	t.Helper()
	client := getAPIClient(t)
	ctx := t.Context()

	var total int
	params := &models.ListReportsParams{}
	for {
		resp, err := client.ListReportsWithResponse(ctx, params)
		if err != nil {
			t.Fatalf("Failed to list reports: %v", err)
		}
		if resp.JSON200 == nil || resp.JSON200.Reports == nil {
			break
		}
		total += len(*resp.JSON200.Reports)

		if resp.JSON200.PageToken == nil || *resp.JSON200.PageToken == "" {
			break
		}
		params.PageToken = resp.JSON200.PageToken
	}
	return total
}
