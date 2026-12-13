package provider_test

import (
	"fmt"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccDimensionsDataSource_MaxResultsOnly tests that setting max_results limits results.
func TestAccDimensionsDataSource_MaxResultsOnly(t *testing.T) {
	dimensionCount := getDimensionCount(t)
	if dimensionCount < 3 {
		t.Skipf("Need at least 3 dimensions to test pagination, got %d", dimensionCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccDimensionsDataSourceMaxResultsConfig("2"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_dimensions.limited", "dimensions.#", "2"),
					resource.TestCheckResourceAttrSet("data.doit_dimensions.limited", "page_token"),
					// Verify field values are populated (not empty)
					resource.TestCheckResourceAttrSet("data.doit_dimensions.limited", "dimensions.0.id"),
					resource.TestCheckResourceAttrSet("data.doit_dimensions.limited", "dimensions.0.label"),
					resource.TestCheckResourceAttrSet("data.doit_dimensions.limited", "dimensions.0.type"),
				),
			},
			{
				Config:   testAccDimensionsDataSourceMaxResultsConfig("2"),
				PlanOnly: true,
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccDimensionsDataSourceMaxResultsConfig("2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccDimensionsDataSourceMaxResultsConfig(maxResults string) string {
	return fmt.Sprintf(`
data "doit_dimensions" "limited" {
  max_results = "%s"
}
`, maxResults)
}

// TestAccDimensionsDataSource_PageTokenOnly tests that setting only page_token (without max_results)
// auto-paginates starting from the token, returning a different set of items.
// Uses two chained data sources in one apply:
//   - "first_page": fetches 1 dimension + page_token
//   - "from_token": auto-paginates from the token (should start at a different item)
func TestAccDimensionsDataSource_PageTokenOnly(t *testing.T) {
	totalDimensions := getDimensionCount(t)
	if totalDimensions < 2 {
		t.Skipf("Need at least 2 dimensions to test page_token-only, got %d", totalDimensions)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_dimensions" "first_page" {
  max_results = "1"
}
data "doit_dimensions" "from_token" {
  page_token = data.doit_dimensions.first_page.page_token
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_dimensions.first_page", "dimensions.#", "1"),
					resource.TestCheckResourceAttrSet("data.doit_dimensions.first_page", "page_token"),
					resource.TestCheckResourceAttrSet("data.doit_dimensions.from_token", "row_count"),
					resource.TestCheckNoResourceAttr("data.doit_dimensions.from_token", "page_token"),
					// Verify page_token actually advanced to a different starting point
					testCheckResourceAttrNotEqualAttr(
						"data.doit_dimensions.first_page", "dimensions.0.id",
						"data.doit_dimensions.from_token", "dimensions.0.id"),
				),
			},
		},
	})
}

// TestAccDimensionsDataSource_MaxResultsAndPageToken tests using both parameters together.
// Uses two chained data sources in one apply to avoid race conditions with parallel tests.
func TestAccDimensionsDataSource_MaxResultsAndPageToken(t *testing.T) {
	dimensionCount := getDimensionCount(t)
	if dimensionCount < 3 {
		t.Skipf("Need at least 3 dimensions to test pagination, got %d", dimensionCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_dimensions" "first_page" {
  max_results = "1"
}
data "doit_dimensions" "paginated" {
  max_results = "1"
  page_token  = data.doit_dimensions.first_page.page_token
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_dimensions.first_page", "dimensions.#", "1"),
					resource.TestCheckResourceAttrSet("data.doit_dimensions.first_page", "page_token"),
					resource.TestCheckResourceAttr("data.doit_dimensions.paginated", "dimensions.#", "1"),
					// Verify page_token actually advanced to a different page
					testCheckResourceAttrNotEqualAttr(
						"data.doit_dimensions.first_page", "dimensions.0.id",
						"data.doit_dimensions.paginated", "dimensions.0.id"),
				),
			},
		},
	})
}

// TestAccDimensionsDataSource_AutoPagination tests that without max_results, all dimensions are fetched.
func TestAccDimensionsDataSource_AutoPagination(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccDimensionsDataSourceConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Just verify row_count is set and pagination completed (no page_token)
					// Don't check specific values since parallel tests may change the count
					resource.TestCheckResourceAttrSet("data.doit_dimensions.test", "row_count"),
					resource.TestCheckNoResourceAttr("data.doit_dimensions.test", "page_token"),
				),
			},
		},
	})
}

func testAccDimensionsDataSourceConfig() string {
	return `
data "doit_dimensions" "test" {
}
`
}

// TestAccDimensionsDataSource_SortByAndSortOrder verifies that sort_by and sort_order work
// properly with drift verification across different sort configurations.
func TestAccDimensionsDataSource_SortByAndSortOrder(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccDimensionsDataSourceSortConfig("id", "desc"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_dimensions.sorted", "row_count"),
					resource.TestCheckResourceAttr("data.doit_dimensions.sorted", "sort_by", "id"),
					resource.TestCheckResourceAttr("data.doit_dimensions.sorted", "sort_order", "desc"),
				),
			},
			// Drift verification
			{
				Config: testAccDimensionsDataSourceSortConfig("id", "desc"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				Config: testAccDimensionsDataSourceSortConfig("id", "asc"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_dimensions.sorted", "row_count"),
					resource.TestCheckResourceAttr("data.doit_dimensions.sorted", "sort_by", "id"),
					resource.TestCheckResourceAttr("data.doit_dimensions.sorted", "sort_order", "asc"),
				),
			},
			// Drift verification
			{
				Config: testAccDimensionsDataSourceSortConfig("id", "asc"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				Config: testAccDimensionsDataSourceSortConfig("key", "desc"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_dimensions.sorted", "row_count"),
					resource.TestCheckResourceAttr("data.doit_dimensions.sorted", "sort_by", "key"),
					resource.TestCheckResourceAttr("data.doit_dimensions.sorted", "sort_order", "desc"),
				),
			},
			// Drift verification
			{
				Config: testAccDimensionsDataSourceSortConfig("key", "desc"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccDimensionsDataSource_SortByValidation verifies that removed or invalid sort_by values
// (such as "timestamp") are rejected at schema validation time.
func TestAccDimensionsDataSource_SortByValidation(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccDimensionsDataSourceSortConfig("timestamp", "desc"),
				ExpectError: regexp.MustCompile(`(?i)value must be one of:.*"id"`),
			},
		},
	})
}

func testAccDimensionsDataSourceSortConfig(sortBy, sortOrder string) string {
	return fmt.Sprintf(`
data "doit_dimensions" "sorted" {
  sort_by    = %[1]q
  sort_order = %[2]q
}
`, sortBy, sortOrder)
}

// Helper functions

var (
	dimensionCount     int
	dimensionCountOnce sync.Once
)

func getDimensionCount(t *testing.T) int {
	t.Helper()
	requireAccEnv(t)
	dimensionCountOnce.Do(func() {
		dimensionCount = computeDimensionCount(t)
	})
	return dimensionCount
}

func computeDimensionCount(t *testing.T) int {
	t.Helper()
	client := getAPIClient(t)
	ctx := t.Context()

	var total int
	params := &models.ListDimensionsParams{}
	for {
		resp, err := client.ListDimensionsWithResponse(ctx, params)
		if err != nil {
			t.Fatalf("Failed to list dimensions: %v", err)
		}
		if resp.JSON200 == nil || resp.JSON200.Dimensions == nil {
			break
		}
		total += len(*resp.JSON200.Dimensions)

		if resp.JSON200.PageToken == nil || *resp.JSON200.PageToken == "" {
			break
		}
		params.PageToken = resp.JSON200.PageToken
	}
	return total
}

func TestAccDimensionsDataSource_UnknownConfigDeferredByCore(t *testing.T) {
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

data "doit_dimensions" "test" {
  max_results = 2
  filter      = terraform_data.upstream.id
}

resource "terraform_data" "downstream" {
  input = data.doit_dimensions.test.page_token
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("data.doit_dimensions.test", plancheck.ResourceActionRead),
						plancheck.ExpectUnknownValue("data.doit_dimensions.test", tfjsonpath.New("dimensions")),
						plancheck.ExpectUnknownValue("data.doit_dimensions.test", tfjsonpath.New("row_count")),
						plancheck.ExpectUnknownValue("data.doit_dimensions.test", tfjsonpath.New("page_token")),
						plancheck.ExpectUnknownValue("terraform_data.downstream", tfjsonpath.New("input")),
					},
				},
			},
			{
				Config: `
provider "doit" {
  api_token = "unused"
  host      = "http://127.0.0.1:1"
}

resource "terraform_data" "upstream" {}

data "doit_dimensions" "test" {
  max_results = 2
  page_token  = terraform_data.upstream.id
}

resource "terraform_data" "downstream" {
  input = data.doit_dimensions.test.dimensions
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("data.doit_dimensions.test", plancheck.ResourceActionRead),
						plancheck.ExpectUnknownValue("data.doit_dimensions.test", tfjsonpath.New("dimensions")),
						plancheck.ExpectUnknownValue("data.doit_dimensions.test", tfjsonpath.New("row_count")),
						plancheck.ExpectUnknownValue("data.doit_dimensions.test", tfjsonpath.New("page_token")),
						plancheck.ExpectUnknownValue("terraform_data.downstream", tfjsonpath.New("input")),
					},
				},
			},
		},
	})

	if calls := readDataSourceCalls.Load(); calls != 0 {
		t.Errorf("expected Terraform Core to defer ReadDataSource, got %d call(s)", calls)
	}
}
