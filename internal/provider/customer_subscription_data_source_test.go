package provider_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const testAccCustomerSubscriptionDataSourceAddr = "data.doit_customer_subscription.test"

func testAccCustomerSubscriptionDataSourceConfig(cfg string) string {
	return cfg + `
data "doit_customer_subscription" "test" {
  id = doit_customer_subscription.this.id
}
`
}

func TestAccCustomerSubscriptionDataSource_Basic(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-csub-ds")
	// The API lowercases emails; the data source returns its spelling.
	email := strings.ToUpper(testUser())
	config := testAccCustomerSubscriptionDataSourceConfig(testAccCustomerSubscriptionConfig(rName,
		fmt.Sprintf(`{ emails = [%q], slack_channels = [] }`, email),
		testAccCustomerSubscriptionReportEntry(testAccCustomerSubscriptionSchedule, `      attachments  = ["csv", "pdf"]
      pdf_settings = { show_filters = false, include_table = true, include_annotations = true }`)))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		CheckDestroy:             testAccCheckCustomerSubscriptionDestroy(t),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(testAccCustomerSubscriptionDataSourceAddr, "id", testAccCustomerSubscriptionAddr, "id"),
					resource.TestCheckResourceAttrPair(testAccCustomerSubscriptionDataSourceAddr, "name", testAccCustomerSubscriptionAddr, "name"),
					resource.TestCheckResourceAttrPair(testAccCustomerSubscriptionDataSourceAddr, "etag", testAccCustomerSubscriptionAddr, "etag"),
					resource.TestCheckResourceAttrPair(testAccCustomerSubscriptionDataSourceAddr, "created_by", testAccCustomerSubscriptionAddr, "created_by"),
					resource.TestCheckResourceAttr(testAccCustomerSubscriptionDataSourceAddr, "recipients.emails.0", strings.ToLower(email)),
					resource.TestCheckResourceAttr(testAccCustomerSubscriptionDataSourceAddr, "subscriptions.#", "1"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccCustomerSubscriptionDataSourceAddr, tfjsonpath.New("recipients").AtMapKey("slack_channels"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testAccCustomerSubscriptionDataSourceAddr, tfjsonpath.New("subscriptions"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.ObjectExact(map[string]knownvalue.Check{
							"type":         knownvalue.StringExact("report-subscription"),
							"source":       knownvalue.ObjectPartial(map[string]knownvalue.Check{"name": knownvalue.NotNull()}),
							"attachments":  knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("csv"), knownvalue.StringExact("pdf")}),
							"pdf_settings": testAccCustomerSubscriptionPdfSettings(false, true, true),
							"permissions":  knownvalue.NotNull(),
							"schedule": knownvalue.ObjectExact(map[string]knownvalue.Check{
								"time_zone":            knownvalue.StringExact("UTC"),
								"start_date":           knownvalue.StringExact("2030-01-07T00:00:00Z"),
								"time":                 knownvalue.StringExact("2030-01-07T08:00:00Z"),
								"frequency":            knownvalue.StringExact("Weekly"),
								"next_at":              knownvalue.NotNull(),
								"custom_period_amount": knownvalue.Null(),
								"custom_period_unit":   knownvalue.Null(),
							}),
						})})),
				},
			},
			// Re-applying the same configuration must not change anything.
			testAccCustomerSubscriptionDriftCheck(config),
		},
	})
}

// TestAccCustomerSubscriptionDataSource_Dashboard checks that the entries the
// API does not give attachments or PDF settings read as [] and null.
func TestAccCustomerSubscriptionDataSource_Dashboard(t *testing.T) {
	dashboardID := os.Getenv("TEST_DASHBOARD_ID")
	if dashboardID == "" {
		t.Skip("TEST_DASHBOARD_ID is not set, skipping dashboard subscription test")
	}
	rName := acctest.RandomWithPrefix("tf-acc-csub-ds-dash")
	config := testAccCustomerSubscriptionDataSourceConfig(testAccCustomerSubscriptionConfig(rName, testAccCustomerSubscriptionEmailRecipients(),
		fmt.Sprintf(`{
      type     = "dashboard-subscription"
      source   = { id = %q }
      schedule = %s
    }`, dashboardID, testAccCustomerSubscriptionSchedule),
		testAccCustomerSubscriptionCommitmentEntry()))

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		CheckDestroy:             testAccCheckCustomerSubscriptionDestroy(t),
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccCustomerSubscriptionDataSourceAddr, tfjsonpath.New("subscriptions"), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"type":         knownvalue.StringExact("dashboard-subscription"),
							"attachments":  knownvalue.ListExact([]knownvalue.Check{}),
							"pdf_settings": knownvalue.Null(),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"type":         knownvalue.StringExact("commitment-manager"),
							"attachments":  knownvalue.ListExact([]knownvalue.Check{}),
							"pdf_settings": knownvalue.Null(),
						}),
					})),
				},
			},
		},
	})
}

func TestAccCustomerSubscriptionDataSource_NotFound(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_customer_subscription" "test" {
  id = "tf-acc-does-not-exist"
}
`,
				ExpectError: regexp.MustCompile(`Error Reading Customer Subscription`),
			},
		},
	})
}

// testAccCustomerSubscriptionNonScheduledChecks checks the one entry of an
// alert or a budget: it has no schedule, attachments or PDF settings, and its
// source is the alert or budget itself.
func testAccCustomerSubscriptionNonScheduledChecks(entryType, resourceAddr string) []statecheck.StateCheck {
	return []statecheck.StateCheck{
		statecheck.ExpectKnownValue(testAccCustomerSubscriptionDataSourceAddr, tfjsonpath.New("subscriptions"),
			knownvalue.SetExact([]knownvalue.Check{knownvalue.ObjectExact(map[string]knownvalue.Check{
				"type":         knownvalue.StringExact(entryType),
				"source":       knownvalue.ObjectPartial(map[string]knownvalue.Check{"id": knownvalue.NotNull()}),
				"schedule":     knownvalue.Null(),
				"attachments":  knownvalue.ListExact([]knownvalue.Check{}),
				"pdf_settings": knownvalue.Null(),
				"permissions":  knownvalue.NotNull(),
			})})),
		statecheck.CompareValuePairs(testAccCustomerSubscriptionDataSourceAddr, tfjsonpath.New("id"),
			resourceAddr, tfjsonpath.New("id"), compare.ValuesSame()),
	}
}

// TestAccCustomerSubscriptionDataSource_Alert reads an alert through the
// subscription data source: the subscriptions API shares its ID space with
// alerts, so the ID of a doit_alert is accepted.
func TestAccCustomerSubscriptionDataSource_Alert(t *testing.T) {
	n := acctest.RandInt()
	config := testAccCustomerSubscriptionAlertConfig(n) + `
data "doit_customer_subscription" "test" {
  id = doit_alert.this.id
}
`

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: append(testAccCustomerSubscriptionNonScheduledChecks("alert", "doit_alert.this"),
					statecheck.ExpectKnownValue(testAccCustomerSubscriptionDataSourceAddr, tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-alert-minimal-%d", n)))),
			},
		},
	})
}

// TestAccCustomerSubscriptionDataSource_Budget is the budget counterpart of
// TestAccCustomerSubscriptionDataSource_Alert.
func TestAccCustomerSubscriptionDataSource_Budget(t *testing.T) {
	n := acctest.RandInt()
	config := testAccCustomerSubscriptionBudgetConfig(n) + `
data "doit_customer_subscription" "test" {
  id = doit_budget.this.id
}
`

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {
				Source:            "hashicorp/time",
				VersionConstraint: "~> 0.13",
			},
		},
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: append(testAccCustomerSubscriptionNonScheduledChecks("budget", "doit_budget.this"),
					statecheck.ExpectKnownValue(testAccCustomerSubscriptionDataSourceAddr, tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-min-%d", n)))),
			},
		},
	})
}

func testAccCustomerSubscriptionAlertConfig(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-minimal-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "year"
    value         = 500
    operator      = "gt"
  }
}
`, i)
}

func testAccCustomerSubscriptionBudgetConfig(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-min-%d"
  amount        = 100
  currency      = "EUR"
  time_interval = "month"
  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
      mode   = "is"
      values = ["%s"]
    }
  ]
  alerts = [
    { percentage = 50 }
  ]
  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    },
  ]
  type          = "recurring"
  start_period  = local.start_period
}
`, budgetStartPeriod(), i, testAttribution(), testUser())
}
