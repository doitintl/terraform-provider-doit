package provider_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const testAccUserNotificationDataSourceAddr = "data.doit_user_notification.test"

func testAccUserNotificationDataSourceConfig(rName, name, costAnomalies string) string {
	return testAccUserNotificationConfig(rName, name, costAnomalies) + `
data "doit_user_notification" "test" {
  user_id = doit_user_notification.this.user_id
  id      = doit_user_notification.this.id
}
`
}

func TestAccUserNotificationDataSource_Basic(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-un-ds")
	config := testAccUserNotificationDataSourceConfig(rName, rName, testAccUserNotificationMinimalSettings)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(testAccUserNotificationDataSourceAddr, "id", testAccUserNotificationAddr, "id"),
					resource.TestCheckResourceAttrPair(testAccUserNotificationDataSourceAddr, "user_id", testAccUserNotificationAddr, "user_id"),
					resource.TestCheckResourceAttrPair(testAccUserNotificationDataSourceAddr, "name", testAccUserNotificationAddr, "name"),
					resource.TestCheckResourceAttrPair(testAccUserNotificationDataSourceAddr, "etag", testAccUserNotificationAddr, "etag"),
					resource.TestCheckResourceAttrPair(testAccUserNotificationDataSourceAddr, "create_time", testAccUserNotificationAddr, "create_time"),
					resource.TestCheckResourceAttrPair(testAccUserNotificationDataSourceAddr, "update_time", testAccUserNotificationAddr, "update_time"),
					resource.TestCheckResourceAttrPair(testAccUserNotificationDataSourceAddr, "destinations.#", testAccUserNotificationAddr, "destinations.#"),
					resource.TestCheckResourceAttrPair(testAccUserNotificationDataSourceAddr, "destinations.0.address", testAccUserNotificationAddr, "destinations.0.address"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "destinations.0.type", "email"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.min_severity", "warning"),
					// The data source reports the API's spelling of the amount, not the configured "1000000".
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.min_excess_cost.amount", "1000000.00"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.min_excess_cost.currency", "USD"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.allocations.mode", "all"),
					resource.TestCheckNoResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.repeat.every_hours"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccUserNotificationDataSourceAddr, tfjsonpath.New("settings").AtMapKey("cost_anomalies").AtMapKey("allocations").AtMapKey("ids"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testAccUserNotificationDataSourceAddr,
						testAccUserNotificationPath("repeat"), knownvalue.Null()),
				},
			},
			testAccUserNotificationDriftCheck(config),
		},
	})
}

func TestAccUserNotificationDataSource_Repeat(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-un-ds-rep")
	config := testAccUserNotificationDataSourceConfig(rName, rName, `
      min_severity    = "critical"
      min_excess_cost = { amount = "1000000", currency = "USD" }
      allocations     = { mode = "include", ids = [doit_allocation.a.id, doit_allocation.b.id] }
      repeat = {
        every_hours = 12
        when_cost_grows = {
          match            = "and"
          percent_increase = 10
          min_increase     = { amount = "150", currency = "USD" }
          within_hours     = 6
        }
      }
`)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.min_severity", "critical"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.allocations.mode", "include"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.allocations.ids.#", "2"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.repeat.every_hours", "12"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.repeat.when_cost_grows.match", "and"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.repeat.when_cost_grows.percent_increase", "10"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.repeat.when_cost_grows.within_hours", "6"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.repeat.when_cost_grows.min_increase.amount", "150.00"),
					resource.TestCheckResourceAttr(testAccUserNotificationDataSourceAddr, "settings.cost_anomalies.repeat.when_cost_grows.min_increase.currency", "USD"),
				),
			},
			testAccUserNotificationDriftCheck(config),
		},
	})
}

func TestAccUserNotificationDataSource_NotFound(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
data "doit_users" "test" {
  email = %q
}

data "doit_user_notification" "missing" {
  user_id = data.doit_users.test.users[0].id
  id      = "nonexistent-notification-id"
}
`, testUser()),
			ExpectError: regexp.MustCompile(`(?i)error reading user notification|404`),
		}},
	})
}

func TestAccUserNotificationDataSource_SettingsTypes(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-un-ds-types")
	config := testAccUserNotificationSettingsConfig(rName, rName, `
    credit_utilization                = {}
    new_invoices                      = {}
    daily_digest                      = { allocation_ids = [doit_allocation.a.id] }
    insights                          = { pillars = ["security"] }
    billing_transfer_new_end_customer = {}
`) + `
data "doit_user_notification" "test" {
  user_id = doit_user_notification.this.user_id
  id      = doit_user_notification.this.id
}

data "doit_user_notifications" "test" {
  user_id    = doit_user_notification.this.user_id
  depends_on = [doit_user_notification.this]
}
`

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(testAccUserNotificationDataSourceAddr, "settings.daily_digest.allocation_ids.0", "doit_allocation.a", "id"),
					testAccCheckUserNotificationsItem(rName, map[string]string{
						"settings.credit_utilization.%":               "0",
						"settings.new_invoices.billing_profile_ids.#": "0",
						"settings.daily_digest.allocation_ids.#":      "1",
						"settings.insights.pillars.0":                 "security",
						"settings.insights.providers.#":               "0",
					}),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccUserNotificationDataSourceAddr, testAccUserNotificationSettingsPath("credit_utilization"), knownvalue.ObjectExact(map[string]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testAccUserNotificationDataSourceAddr, testAccUserNotificationSettingsPath("cloud_incidents"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testAccUserNotificationDataSourceAddr, testAccUserNotificationSettingsPath("billing_transfer_new_end_customer"), knownvalue.ObjectExact(map[string]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testAccUserNotificationDataSourceAddr, testAccUserNotificationSettingsPath("billing_transfer_new_rpma"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testAccUserNotificationDataSourceAddr, testAccUserNotificationSettingsPath("cost_anomalies"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testAccUserNotificationDataSourceAddr, testAccUserNotificationSettingsPath("new_invoices", "billing_profile_ids"), testAccEmptyList),
					statecheck.ExpectKnownValue(testAccUserNotificationDataSourceAddr, testAccUserNotificationSettingsPath("insights", "severities"), testAccEmptyList),
				},
			},
			testAccUserNotificationDriftCheck(config),
		},
	})
}
