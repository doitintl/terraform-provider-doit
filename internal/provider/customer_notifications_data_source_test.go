package provider_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const testAccCustomerNotificationsDataSourceAddr = "data.doit_customer_notifications.test"

// The organization has other customer notifications created by tests running
// in parallel, so the list tests find their notification by name and never
// assert a count or an index.

func TestAccCustomerNotificationsDataSource_Basic(t *testing.T) {
	rName := acctest.RandomWithPrefix("tf-acc-cn-dss")
	config := testAccCustomerNotificationConfig(rName, rName, testAccCustomerNotificationMinimalSettings) + `
data "doit_customer_notifications" "test" {
  depends_on = [doit_customer_notification.this]
}
`

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		CheckDestroy:             testAccCheckCustomerNotificationDestroy(t),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: testAccCheckCustomerNotificationsItem(rName, map[string]string{
					"settings.cost_anomalies.min_severity":             "warning",
					"settings.cost_anomalies.min_excess_cost.amount":   "1000000.00",
					"settings.cost_anomalies.min_excess_cost.currency": "USD",
					"settings.cost_anomalies.allocations.mode":         "all",
					"settings.cost_anomalies.allocations.ids.#":        "0",
					"destinations.emails.#":                            "1",
					"destinations.slack_channels.#":                    "0",
					"destinations.teams_channels.#":                    "0",
				}),
			},
			testAccCustomerNotificationDriftCheck(config),
		},
	})
}

// testAccCheckCustomerNotificationsItem finds the item of
// doit_customer_notifications.test with the given name and compares its
// attributes, relative to the item.
func testAccCheckCustomerNotificationsItem(name string, want map[string]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[testAccCustomerNotificationsDataSourceAddr]
		if !ok {
			return fmt.Errorf("%s not found in state", testAccCustomerNotificationsDataSourceAddr)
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
		return fmt.Errorf("no item named %q in %s", name, testAccCustomerNotificationsDataSourceAddr)
	}
}
