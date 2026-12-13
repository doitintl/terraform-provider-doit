package provider_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const testAccCustomerSubscriptionsDataSourceAddr = "data.doit_customer_subscriptions.test"

// The organization has other subscriptions created by tests running in
// parallel, so the list tests find their subscription by ID and never assert a
// count or an index.

// testAccCheckCustomerSubscriptionsListContains checks that the list data
// source holds the subscription of resourceAddr and that the entry has
// wantEntries nested subscriptions.
func testAccCheckCustomerSubscriptionsListContains(dataAddr, resourceAddr string, wantEntries int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		ds, ok := s.RootModule().Resources[dataAddr]
		if !ok {
			return fmt.Errorf("data source %s not found", dataAddr)
		}
		res, ok := s.RootModule().Resources[resourceAddr]
		if !ok {
			return fmt.Errorf("resource %s not found", resourceAddr)
		}
		attrs := ds.Primary.Attributes
		n, err := strconv.Atoi(attrs["items.#"])
		if err != nil {
			return fmt.Errorf("items.# = %q: %w", attrs["items.#"], err)
		}
		for i := range n {
			if attrs[fmt.Sprintf("items.%d.id", i)] != res.Primary.ID {
				continue
			}
			if got := attrs[fmt.Sprintf("items.%d.subscriptions.#", i)]; got != strconv.Itoa(wantEntries) {
				return fmt.Errorf("item %d has %s subscriptions, want %d", i, got, wantEntries)
			}
			if got, want := attrs[fmt.Sprintf("items.%d.etag", i)], res.Primary.Attributes["etag"]; got != want {
				return fmt.Errorf("item %d etag = %q, want %q", i, got, want)
			}
			return nil
		}
		return fmt.Errorf("subscription %s not found among %d items", res.Primary.ID, n)
	}
}

// testAccCheckCustomerSubscriptionsResumedAfter checks that the data source
// started at the page token of the first page: it has at least one item, its
// row_count covers at least our two subscriptions, and it does not repeat the
// item of the first page.
func testAccCheckCustomerSubscriptionsResumedAfter(resumedAddr, firstPageAddr string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		resumed, ok := s.RootModule().Resources[resumedAddr]
		if !ok {
			return fmt.Errorf("data source %s not found", resumedAddr)
		}
		first, ok := s.RootModule().Resources[firstPageAddr]
		if !ok {
			return fmt.Errorf("data source %s not found", firstPageAddr)
		}
		attrs := resumed.Primary.Attributes
		rowCount, err := strconv.Atoi(attrs["row_count"])
		if err != nil {
			return fmt.Errorf("row_count = %q: %w", attrs["row_count"], err)
		}
		if rowCount < 2 {
			return fmt.Errorf("row_count = %d, want at least 2", rowCount)
		}
		n, err := strconv.Atoi(attrs["items.#"])
		if err != nil {
			return fmt.Errorf("items.# = %q: %w", attrs["items.#"], err)
		}
		if n < 1 {
			return fmt.Errorf("no items after the page token")
		}
		firstID := first.Primary.Attributes["items.0.id"]
		for i := range n {
			if attrs[fmt.Sprintf("items.%d.id", i)] == firstID {
				return fmt.Errorf("item %d repeats the item %s of the first page", i, firstID)
			}
		}
		return nil
	}
}

func TestAccCustomerSubscriptionsDataSource_List(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-csub-ds-list")
	config := testAccCustomerSubscriptionConfig(rName, testAccCustomerSubscriptionEmailRecipients(),
		testAccCustomerSubscriptionReportEntry(testAccCustomerSubscriptionSchedule, ``),
		testAccCustomerSubscriptionCommitmentEntry()) + `
data "doit_customer_subscriptions" "test" {
  depends_on = [doit_customer_subscription.this]
}
`

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		CheckDestroy:             testAccCheckCustomerSubscriptionDestroy(t),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckCustomerSubscriptionsListContains(testAccCustomerSubscriptionsDataSourceAddr, testAccCustomerSubscriptionAddr, 2),
					// Auto mode: the inputs stay unset.
					resource.TestCheckNoResourceAttr(testAccCustomerSubscriptionsDataSourceAddr, "max_results"),
					resource.TestCheckNoResourceAttr(testAccCustomerSubscriptionsDataSourceAddr, "page_token"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccCustomerSubscriptionsDataSourceAddr, tfjsonpath.New("row_count"), knownvalue.NotNull()),
				},
			},
		},
	})
}

// TestAccCustomerSubscriptionsDataSource_Pagination creates two subscriptions,
// so that a page of one always has a next page.
func TestAccCustomerSubscriptionsDataSource_Pagination(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-csub-ds-page")
	first := testAccCustomerSubscriptionConfig(rName+"-a", testAccCustomerSubscriptionEmailRecipients(),
		testAccCustomerSubscriptionReportEntry(testAccCustomerSubscriptionSchedule, ``))
	// The second subscription gets its own report, and shares the commitments
	// data source of the first.
	second := strings.NewReplacer(
		`resource "doit_report" "this"`, `resource "doit_report" "that"`,
		`doit_report.this.id`, `doit_report.that.id`,
		`resource "doit_customer_subscription" "this"`, `resource "doit_customer_subscription" "that"`,
		`data "doit_commitments" "all" {}`, ``,
		rName+"-a", rName+"-b",
	).Replace(first)
	config := first + second + `
data "doit_customer_subscriptions" "paged" {
  max_results = 1
  depends_on  = [doit_customer_subscription.this, doit_customer_subscription.that]
}

data "doit_customer_subscriptions" "all" {
  depends_on = [doit_customer_subscription.this, doit_customer_subscription.that]
}

# Auto-pagination that starts at the token of the first page.
data "doit_customer_subscriptions" "from_token" {
  page_token = data.doit_customer_subscriptions.paged.page_token
}
`
	const paged = "data.doit_customer_subscriptions.paged"
	const all = "data.doit_customer_subscriptions.all"
	const fromToken = "data.doit_customer_subscriptions.from_token"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		CheckDestroy:             testAccCheckCustomerSubscriptionDestroy(t),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					// One page of one item, with the token of the next page.
					resource.TestCheckResourceAttr(paged, "items.#", "1"),
					resource.TestCheckResourceAttr(paged, "max_results", "1"),
					resource.TestCheckResourceAttrSet(paged, "page_token"),
					// Starting at a token fetches only the rest. row_count is the
					// API's tenant-wide total, which other tests change
					// concurrently, so it is only bounded from below.
					testAccCheckCustomerSubscriptionsResumedAfter(fromToken, paged),
					// Auto mode fetches both of ours, however many pages that takes.
					testAccCheckCustomerSubscriptionsListContains(all, testAccCustomerSubscriptionAddr, 1),
					testAccCheckCustomerSubscriptionsListContains(all, "doit_customer_subscription.that", 1),
				),
			},
		},
	})
}
