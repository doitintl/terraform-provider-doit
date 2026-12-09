package provider_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func testAccBudgetsDataSourceConfig() string {
	return `
data "doit_budgets" "test" {
}
`
}

// TestAccBudgetsDataSource_MaxResultsOnly tests that setting max_results limits results
// and returns a page_token for fetching the next page.
func TestAccBudgetsDataSource_MaxResultsOnly(t *testing.T) {
	// Skip if we cannot verify pagination (need at least 3 budgets)
	budgetCount := getBudgetCount(t)
	if budgetCount < 3 {
		t.Skipf("Need at least 3 budgets to test pagination, got %d", budgetCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccBudgetsDataSourceMaxResultsConfig("2"),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Verify we got exactly 2 budgets (as limited by max_results)
					resource.TestCheckResourceAttr("data.doit_budgets.limited", "budgets.#", "2"),
					// Verify page_token is returned (more pages exist)
					resource.TestCheckResourceAttrSet("data.doit_budgets.limited", "page_token"),
					// Verify risk attributes
					resource.TestCheckResourceAttrSet("data.doit_budgets.limited", "budgets.0.risk_status"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.limited", "budgets.0.current_period_amount"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.limited", "risk_aggregations.total"),
				),
			},
			// Second apply should produce no diff (max_results preserved in state)
			{
				Config:   testAccBudgetsDataSourceMaxResultsConfig("2"),
				PlanOnly: true,
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccBudgetsDataSourceMaxResultsConfig("2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetsDataSourceMaxResultsConfig(maxResults string) string {
	return fmt.Sprintf(`
data "doit_budgets" "limited" {
  max_results = "%s"
}
`, maxResults)
}

// TestAccBudgetsDataSource_PageTokenOnly tests that setting only page_token (without max_results)
// auto-paginates starting from the token, returning a different set of items.
// Uses two chained data sources in one apply:
//   - "first_page": fetches 1 budget + page_token
//   - "from_token": auto-paginates from the token (should start at a different item)
func TestAccBudgetsDataSource_PageTokenOnly(t *testing.T) {
	totalBudgets := getBudgetCount(t)
	if totalBudgets < 2 {
		t.Skipf("Need at least 2 budgets to test page_token-only, got %d", totalBudgets)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_budgets" "first_page" {
  max_results = "1"
}
data "doit_budgets" "from_token" {
  page_token = data.doit_budgets.first_page.page_token
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_budgets.first_page", "budgets.#", "1"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.first_page", "page_token"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.from_token", "row_count"),
					resource.TestCheckNoResourceAttr("data.doit_budgets.from_token", "page_token"),
					// Verify page_token actually advanced to a different starting point
					testCheckResourceAttrNotEqualAttr(
						"data.doit_budgets.first_page", "budgets.0.id",
						"data.doit_budgets.from_token", "budgets.0.id"),
				),
			},
		},
	})
}

// TestAccBudgetsDataSource_MaxResultsAndPageToken tests using both max_results and page_token together.
// Uses two chained data sources in one apply to avoid race conditions with parallel tests.
func TestAccBudgetsDataSource_MaxResultsAndPageToken(t *testing.T) {
	budgetCount := getBudgetCount(t)
	if budgetCount < 3 {
		t.Skipf("Need at least 3 budgets to test pagination, got %d", budgetCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_budgets" "first_page" {
  max_results = "1"
}
data "doit_budgets" "paginated" {
  max_results = "1"
  page_token  = data.doit_budgets.first_page.page_token
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_budgets.first_page", "budgets.#", "1"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.first_page", "page_token"),
					resource.TestCheckResourceAttr("data.doit_budgets.paginated", "budgets.#", "1"),
					// Verify page_token actually advanced to a different page
					testCheckResourceAttrNotEqualAttr(
						"data.doit_budgets.first_page", "budgets.0.id",
						"data.doit_budgets.paginated", "budgets.0.id"),
				),
			},
		},
	})
}

// TestAccBudgetsDataSource_AutoPagination tests that without max_results, all budgets are fetched.
func TestAccBudgetsDataSource_AutoPagination(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccBudgetsDataSourceConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Just verify row_count is set and pagination completed (no page_token)
					// Don't check specific values since parallel tests may change the count
					resource.TestCheckResourceAttrSet("data.doit_budgets.test", "row_count"),
					resource.TestCheckNoResourceAttr("data.doit_budgets.test", "page_token"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.test", "risk_aggregations.total"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.test", "risk_aggregations.at_risk"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.test", "risk_aggregations.on_track"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.test", "risk_aggregations.unknown"),
				),
			},
		},
	})
}

// TestAccBudgetsDataSource_FilterByRiskStatus tests filtering budgets with the riskStatus filter key.
func TestAccBudgetsDataSource_FilterByRiskStatus(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccBudgetsDataSourceFilterRiskStatusConfig("riskStatus:atRisk"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_budgets.risk_filtered", "row_count"),
					// When filtering by riskStatus:atRisk, the filtered row_count matches the at_risk aggregate count
					resource.TestCheckResourceAttrPair("data.doit_budgets.risk_filtered", "row_count", "data.doit_budgets.risk_filtered", "risk_aggregations.at_risk"),
					// Returned budgets must have risk_status = "atRisk"
					resource.TestCheckResourceAttr("data.doit_budgets.risk_filtered", "budgets.0.risk_status", "atRisk"),
					// Risk aggregations breakdown is populated
					resource.TestCheckResourceAttrSet("data.doit_budgets.risk_filtered", "risk_aggregations.total"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.risk_filtered", "risk_aggregations.on_track"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.risk_filtered", "risk_aggregations.unknown"),
				),
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccBudgetsDataSourceFilterRiskStatusConfig("riskStatus:atRisk"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetsDataSourceFilterRiskStatusConfig(filter string) string {
	return fmt.Sprintf(`
data "doit_budgets" "risk_filtered" {
  filter = "%s"
}
`, filter)
}

// TestAccBudgetsDataSource_NameContains tests filtering budgets with name_contains
// against both an existing budget (via chained data source) and a non-existent name.
func TestAccBudgetsDataSource_NameContains(t *testing.T) {
	budgetCount := getBudgetCount(t)
	if budgetCount < 1 {
		t.Skipf("Need at least 1 budget to test name_contains, got %d", budgetCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccBudgetsDataSourceNameContainsConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_budgets.first", "budgets.0.budget_name"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.filtered", "budgets.0.id"),
					resource.TestCheckResourceAttrSet("data.doit_budgets.filtered", "row_count"),
					resource.TestCheckResourceAttr("data.doit_budgets.empty", "row_count", "0"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_budgets.empty", tfjsonpath.New("budgets"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccBudgetsDataSourceNameContainsConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetsDataSourceNameContainsConfig() string {
	return `
data "doit_budgets" "first" {
  max_results = "1"
}

data "doit_budgets" "filtered" {
  name_contains = data.doit_budgets.first.budgets.0.budget_name
}

data "doit_budgets" "empty" {
  name_contains = "nonexistent-budget-xyz-99999"
}
`
}

// Helper functions

var (
	budgetCount     int
	budgetCountOnce sync.Once
)

func getBudgetCount(t *testing.T) int {
	t.Helper()
	requireAccEnv(t)
	budgetCountOnce.Do(func() {
		budgetCount = computeBudgetCount(t)
	})
	return budgetCount
}

func computeBudgetCount(t *testing.T) int {
	t.Helper()
	client := getAPIClient(t)
	ctx := t.Context()

	// Auto-paginate to get true total count
	var total int
	params := &models.ListBudgetsParams{}
	for {
		resp, err := client.ListBudgetsWithResponse(ctx, params)
		if err != nil {
			t.Fatalf("Failed to list budgets: %v", err)
		}
		if resp.JSON200 == nil || resp.JSON200.Budgets == nil {
			break
		}
		total += len(*resp.JSON200.Budgets)

		if resp.JSON200.PageToken == nil || *resp.JSON200.PageToken == "" {
			break
		}
		params.PageToken = resp.JSON200.PageToken
	}
	return total
}
