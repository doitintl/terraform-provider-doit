package provider_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	testAccUserNotificationsDataSourceAddr = "data.doit_user_notifications.test"
	testAccUserNotificationCopyAddr        = "doit_user_notification.copy"
)

// TEST_USER is shared with every other user notification test running in
// parallel, so the list tests find their notification by ID or name and never
// assert a count or an index. The copy tests are the only writers on TEST_USER_2.

func TestAccUserNotificationsDataSource_Basic(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-un-dss")
	config := testAccUserNotificationConfig(rName, rName, testAccUserNotificationMinimalSettings) + `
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
					resource.TestCheckResourceAttrPair(testAccUserNotificationsDataSourceAddr, "user_id", testAccUserNotificationAddr, "user_id"),
					testAccCheckUserNotificationsItem(rName, map[string]string{
						"settings.cost_anomalies.min_severity":             "warning",
						"settings.cost_anomalies.min_excess_cost.amount":   "1000000.00",
						"settings.cost_anomalies.min_excess_cost.currency": "USD",
						"settings.cost_anomalies.allocations.mode":         "all",
						"settings.cost_anomalies.allocations.ids.#":        "0",
						"destinations.#":      "1",
						"destinations.0.type": "email",
					}),
				),
			},
			testAccUserNotificationDriftCheck(config),
		},
	})
}

// testAccCheckUserNotificationsItem finds the item of doit_user_notifications.test
// with the given name and compares its attributes, relative to the item.
func testAccCheckUserNotificationsItem(name string, want map[string]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[testAccUserNotificationsDataSourceAddr]
		if !ok {
			return fmt.Errorf("%s not found in state", testAccUserNotificationsDataSourceAddr)
		}
		attrs := rs.Primary.Attributes
		for key, value := range attrs {
			if !strings.HasPrefix(key, "items.") || !strings.HasSuffix(key, ".name") || value != name {
				continue
			}
			prefix := strings.TrimSuffix(key, "name")
			for attr, expected := range want {
				if got := attrs[prefix+attr]; got != expected {
					return fmt.Errorf("%s%s = %q, want %q", prefix, attr, got, expected)
				}
			}
			if attrs[prefix+"id"] == "" || attrs[prefix+"etag"] == "" || attrs[prefix+"create_time"] == "" {
				return fmt.Errorf("%s: id, etag or create_time is empty", prefix)
			}
			return nil
		}
		return fmt.Errorf("no item named %q in %s", name, testAccUserNotificationsDataSourceAddr)
	}
}

// testAccUserNotificationCopyConfig reads the notification named rName from
// TEST_USER with the list data source and creates a copy of it on TEST_USER_2.
func testAccUserNotificationCopyConfig(rName, costAnomalies string) string {
	return testAccUserNotificationConfig(rName, rName, costAnomalies) + testAccUserNotificationCopySection(rName, rName+"-copy")
}

// testAccUserNotificationCopySection is the list data source and the copy,
// named copyName, on TEST_USER_2 of the notification named rName.
func testAccUserNotificationCopySection(rName, copyName string) string {
	return fmt.Sprintf(`
data "doit_user_notifications" "source" {
  user_id    = doit_user_notification.this.user_id
  depends_on = [doit_user_notification.this]
}

data "doit_users" "target" {
  email = %[1]q
}

locals {
  source = one([for n in data.doit_user_notifications.source.items : n if n.name == %[2]q])
}

resource "doit_user_notification" "copy" {
  user_id  = data.doit_users.target.users[0].id
  name     = %[3]q
  settings = local.source.settings
}
`, testUser2(), rName, copyName)
}

func TestAccUserNotificationsDataSource_CopyToAnotherUser(t *testing.T) {
	if testUser2() == "" {
		t.Skip("TEST_USER_2 must be set")
	}
	rName := acctest.RandomWithPrefix("tf-acc-un-copy")
	config := testAccUserNotificationCopyConfig(rName, testAccUserNotificationMinimalSettings)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "name", rName+"-copy"),
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.min_severity", "warning"),
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.min_excess_cost.amount", "1000000.00"),
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.allocations.mode", "all"),
					resource.TestCheckNoResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.repeat.every_hours"),
				),
			},
			// The copy must not drift: the API's spelling of the amount and the
			// absent repeat survive the data source → resource round trip.
			testAccUserNotificationDriftCheck(config),
		},
	})
}

func TestAccUserNotificationsDataSource_CopyToAnotherUserWithRepeat(t *testing.T) {
	if testUser2() == "" {
		t.Skip("TEST_USER_2 must be set")
	}
	rName := acctest.RandomWithPrefix("tf-acc-un-copy-rep")
	config := testAccUserNotificationCopyConfig(rName, `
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
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.min_severity", "critical"),
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.allocations.ids.#", "2"),
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.repeat.every_hours", "12"),
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.repeat.when_cost_grows.match", "and"),
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.repeat.when_cost_grows.percent_increase", "10"),
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.repeat.when_cost_grows.within_hours", "6"),
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.repeat.when_cost_grows.min_increase.amount", "150.00"),
				),
			},
			testAccUserNotificationDriftCheck(config),
		},
	})
}

// The {} types and the [] filter lists the data source reports survive the
// data source → resource round trip. The copy can then be updated although
// TEST_USER_2's role lacks Billing Transfer Admin: an update sends the whole
// settings object, with null for every type it does not subscribe, the
// billing_transfer_* types included.
func TestAccUserNotificationsDataSource_CopySettingsTypesToAnotherUser(t *testing.T) {
	if testUser2() == "" {
		t.Skip("TEST_USER_2 must be set")
	}
	rName := acctest.RandomWithPrefix("tf-acc-un-copy-types")
	settings := testAccUserNotificationSettingsConfig(rName, rName, `
    credit_utilization = {}
    new_invoices       = {}
    daily_digest       = { allocation_ids = [doit_allocation.a.id] }
    insights           = { severities = ["critical"] }
`)
	config := settings + testAccUserNotificationCopySection(rName, rName+"-copy")
	renamed := settings + testAccUserNotificationCopySection(rName, rName+"-copy-renamed")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				// Exact checks: a zero ".%" or ".#" count also passes when the
				// attribute is null.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccUserNotificationCopyAddr, testAccUserNotificationSettingsPath("credit_utilization"), knownvalue.ObjectExact(map[string]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testAccUserNotificationCopyAddr, testAccUserNotificationSettingsPath("new_invoices", "billing_profile_ids"), knownvalue.ListExact([]knownvalue.Check{})),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(testAccUserNotificationCopyAddr, "settings.daily_digest.allocation_ids.0", "doit_allocation.a", "id"),
					resource.TestCheckResourceAttr(testAccUserNotificationCopyAddr, "settings.insights.severities.0", "critical"),
					resource.TestCheckNoResourceAttr(testAccUserNotificationCopyAddr, "settings.cost_anomalies.min_severity"),
				),
			},
			testAccUserNotificationDriftCheck(config),
			{
				Config: renamed,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testAccUserNotificationCopyAddr, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccUserNotificationCopyAddr, tfjsonpath.New("name"), knownvalue.StringExact(rName+"-copy-renamed")),
					statecheck.ExpectKnownValue(testAccUserNotificationCopyAddr, testAccUserNotificationSettingsPath("credit_utilization"), knownvalue.ObjectExact(map[string]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testAccUserNotificationCopyAddr, testAccUserNotificationSettingsPath("billing_transfer_new_rpma"), knownvalue.Null()),
				},
			},
			testAccUserNotificationDriftCheck(renamed),
		},
	})
}
