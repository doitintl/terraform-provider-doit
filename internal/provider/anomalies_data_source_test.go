package provider_test

import (
	"fmt"
	"regexp"
	"sync"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// TestAccAnomaliesDataSource_MaxResultsOnly tests that setting max_results limits results.
func TestAccAnomaliesDataSource_MaxResultsOnly(t *testing.T) {
	anomalyCount := getAnomalyCount(t)
	if anomalyCount < 2 {
		t.Skipf("Need at least 2 anomalies to test pagination, got %d", anomalyCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceMaxResultsConfig(1),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_anomalies.limited", "anomalies.#", "1"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.limited", "page_token"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.limited", "anomalies.0.notifications.#"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.limited", "anomalies.0.initial_notifications.#"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.limited", "anomalies.0.allocations.#"),
					resource.TestMatchResourceAttr("data.doit_anomalies.limited", "anomalies.0.monitor_level", regexp.MustCompile(`^(service|sku)$`)),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.limited", "total_count"),
					resource.TestCheckResourceAttr("data.doit_anomalies.limited", "total_count_exact", "true"),
					resource.TestCheckResourceAttr("data.doit_anomalies.limited", "truncated", "true"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.limited", "anomaly_summary.count_by_severity.critical"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.limited", "anomaly_summary.count_by_severity.warning"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.limited", "anomaly_summary.count_by_severity.information"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.limited", "anomaly_summary.total_cost_of_anomaly"),
				),
			},
			{
				Config:   testAccAnomaliesDataSourceMaxResultsConfig(1),
				PlanOnly: true,
			},
			// Drift verification: re-apply the same config should produce an empty plan
			{
				Config: testAccAnomaliesDataSourceMaxResultsConfig(1),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceMaxResultsConfig(maxResults int64) string {
	return fmt.Sprintf(`
data "doit_anomalies" "limited" {
  max_results = %d
}
`, maxResults)
}

// TestAccAnomaliesDataSource_PageTokenOnly tests that setting only page_token (without max_results)
// auto-paginates starting from the token, returning fewer results than a full run.
func TestAccAnomaliesDataSource_PageTokenOnly(t *testing.T) {
	totalAnomalies := getAnomalyCount(t)
	if totalAnomalies < 2 {
		t.Skipf("Need at least 2 anomalies to test page_token-only, got %d", totalAnomalies)
	}

	pageToken := getAnomalyFirstPageToken(t, 1)
	if pageToken == "" {
		t.Skip("No page_token returned (need more than 1 anomaly)")
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourcePageTokenConfig(pageToken),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.from_token", "anomalies.#"),
					testCheckResourceAttrLessThan("data.doit_anomalies.from_token", "row_count", totalAnomalies),
				),
			},
		},
	})
}

func testAccAnomaliesDataSourcePageTokenConfig(pageToken string) string {
	return fmt.Sprintf(`
data "doit_anomalies" "from_token" {
  page_token = "%s"
}
`, pageToken)
}

// TestAccAnomaliesDataSource_MaxResultsAndPageToken tests using both parameters together.
func TestAccAnomaliesDataSource_MaxResultsAndPageToken(t *testing.T) {
	pageToken := getAnomalyFirstPageToken(t, 1)
	if pageToken == "" {
		t.Skip("No page_token returned (need more than 1 anomaly)")
	}

	anomalyCount := getAnomalyCount(t)
	if anomalyCount < 2 {
		t.Skipf("Need at least 2 anomalies to test pagination, got %d", anomalyCount)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceMaxResultsAndPageTokenConfig(1, pageToken),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_anomalies.paginated", "anomalies.#", "1"),
				),
			},
		},
	})
}

func testAccAnomaliesDataSourceMaxResultsAndPageTokenConfig(maxResults int64, pageToken string) string {
	return fmt.Sprintf(`
data "doit_anomalies" "paginated" {
  max_results = %d
  page_token  = "%s"
}
`, maxResults, pageToken)
}

// TestAccAnomaliesDataSource_AutoPagination tests that without max_results, all anomalies are fetched.
func TestAccAnomaliesDataSource_AutoPagination(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Just verify row_count is set and pagination completed (no page_token)
					// Don't check specific values since parallel tests may change the count
					resource.TestCheckResourceAttrSet("data.doit_anomalies.test", "row_count"),
					resource.TestCheckNoResourceAttr("data.doit_anomalies.test", "page_token"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.test", "total_count"),
					resource.TestCheckResourceAttr("data.doit_anomalies.test", "total_count_exact", "true"),
					resource.TestCheckResourceAttr("data.doit_anomalies.test", "truncated", "false"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.test", "anomaly_summary.count_by_severity.critical"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.test", "anomaly_summary.count_by_severity.warning"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.test", "anomaly_summary.count_by_severity.information"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.test", "anomaly_summary.total_cost_of_anomaly"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.test", "anomalies.0.initial_notifications.#"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.test", "anomalies.0.linked_anomalies.#"),
				),
			},
		},
	})
}

func testAccAnomaliesDataSourceConfig() string {
	return `
data "doit_anomalies" "test" {
}
`
}

// TestAccAnomaliesDataSource_ResourceDataLabels verifies that the labels nested
// attribute inside resource_data is accessible on anomalies list items.
func TestAccAnomaliesDataSource_ResourceDataLabels(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceLabelsConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.labels_test", "row_count"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceLabelsConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceLabelsConfig() string {
	return `
data "doit_anomalies" "labels_test" {
  max_results = 1
}

output "anomaly_resource_labels" {
  value = [
    for a in data.doit_anomalies.labels_test.anomalies : [
      for rd in a.resource_data : rd.labels
    ]
  ]
}
`
}

// TestAccAnomaliesDataSource_AcknowledgedFields verifies that the acknowledged_at
// and acknowledged_by attributes are accessible on anomalies list items. These
// may be null for un-acknowledged anomalies, so we use output expressions to
// validate the mapping works without requiring specific values.
func TestAccAnomaliesDataSource_AcknowledgedFields(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceAcknowledgedConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.ack_test", "row_count"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.ack_test", "anomalies.0.notifications.#"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceAcknowledgedConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceAcknowledgedConfig() string {
	return `
data "doit_anomalies" "ack_test" {
  max_results = 1
}

output "anomaly_acknowledged" {
  value = [for a in data.doit_anomalies.ack_test.anomalies : a.acknowledged]
}

output "anomaly_acknowledged_at" {
  value = [for a in data.doit_anomalies.ack_test.anomalies : a.acknowledged_at != null ? a.acknowledged_at : ""]
}

output "anomaly_acknowledged_by" {
  value = [for a in data.doit_anomalies.ack_test.anomalies : a.acknowledged_by != null ? a.acknowledged_by : ""]
}

output "anomaly_notifications" {
  value = [
    for a in data.doit_anomalies.ack_test.anomalies : [
      for n in a.notifications : n.channel
    ]
  ]
}
`
}

// TestAccAnomaliesDataSource_DeactivationReason verifies that the
// deactivation_reason attribute is mapped to a non-null enum value on
// anomalies list items. The test tenant's anomalies are all years-old and
// deactivated (there's no reliably-active anomaly to test against), so
// max_results = 1 deterministically returns exactly one deactivated anomaly
// and we assert its actual mapped value rather than just checking presence.
func TestAccAnomaliesDataSource_DeactivationReason(t *testing.T) {
	anomalyCount := getAnomalyCount(t)
	if anomalyCount < 1 {
		t.Skip("Need at least 1 anomaly to test deactivation_reason mapping")
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceDeactivationReasonConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_anomalies.deactivation_reason_test", "anomalies.#", "1"),
					resource.TestMatchOutput("anomaly_deactivation_reason", regexp.MustCompile(`^(reverted|expired|unknown)$`)),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceDeactivationReasonConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceDeactivationReasonConfig() string {
	return `
data "doit_anomalies" "deactivation_reason_test" {
  max_results = 1
}

output "anomaly_deactivation_reason" {
  value = data.doit_anomalies.deactivation_reason_test.anomalies[0].deactivation_reason
}
`
}

// TestAccAnomaliesDataSource_IncludeNotifications verifies that setting
// include_notifications = true causes the API to return notification events
// in each anomaly's notifications list.
func TestAccAnomaliesDataSource_IncludeNotifications(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceIncludeNotificationsConfig(true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.with_notifications", "row_count"),
					resource.TestCheckResourceAttr("data.doit_anomalies.with_notifications", "include_notifications", "true"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceIncludeNotificationsConfig(true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccAnomaliesDataSource_IncludeNotificationsFalse verifies that setting
// include_notifications = false also produces no drift.
func TestAccAnomaliesDataSource_IncludeNotificationsFalse(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceIncludeNotificationsConfig(false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.with_notifications", "row_count"),
					resource.TestCheckResourceAttr("data.doit_anomalies.with_notifications", "include_notifications", "false"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceIncludeNotificationsConfig(false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceIncludeNotificationsConfig(includeNotifications bool) string {
	return fmt.Sprintf(`
data "doit_anomalies" "with_notifications" {
  max_results            = 1
  include_notifications  = %t
}

output "notification_channels" {
  value = [
    for a in data.doit_anomalies.with_notifications.anomalies : [
      for n in a.notifications : n.channel
    ]
  ]
}
`, includeNotifications)
}

// TestAccAnomaliesDataSource_CostFields verifies that the actual_cost and
// expected_max_cost attributes are accessible on anomalies list items.
func TestAccAnomaliesDataSource_CostFields(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceCostConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.cost_test", "row_count"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceCostConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceCostConfig() string {
	return `
data "doit_anomalies" "cost_test" {
  max_results = 1
}

output "anomaly_actual_cost" {
  value = [for a in data.doit_anomalies.cost_test.anomalies : a.actual_cost != null ? a.actual_cost : 0.0]
}

output "anomaly_expected_max_cost" {
  value = [for a in data.doit_anomalies.cost_test.anomalies : a.expected_max_cost != null ? a.expected_max_cost : 0.0]
}
`
}

// TestAccAnomaliesDataSource_SortByAndSortOrder verifies that the sort_by and
// sort_order parameters work without drift across different sort configurations.
func TestAccAnomaliesDataSource_SortByAndSortOrder(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceSortConfig("startTime", "desc"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.sorted", "row_count"),
					resource.TestCheckResourceAttr("data.doit_anomalies.sorted", "sort_by", "startTime"),
					resource.TestCheckResourceAttr("data.doit_anomalies.sorted", "sort_order", "desc"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceSortConfig("startTime", "desc"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				Config: testAccAnomaliesDataSourceSortConfig("costOfAnomaly", "asc"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.sorted", "row_count"),
					resource.TestCheckResourceAttr("data.doit_anomalies.sorted", "sort_by", "costOfAnomaly"),
					resource.TestCheckResourceAttr("data.doit_anomalies.sorted", "sort_order", "asc"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceSortConfig("costOfAnomaly", "asc"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceSortConfig(sortBy, sortOrder string) string {
	return fmt.Sprintf(`
data "doit_anomalies" "sorted" {
  max_results = 1
  sort_by     = %[1]q
  sort_order  = %[2]q
}
`, sortBy, sortOrder)
}

// TestAccAnomaliesDataSource_MinMaxCreationTime verifies that min_creation_time
// and max_creation_time integer filters work without drift.
func TestAccAnomaliesDataSource_MinMaxCreationTime(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceMinMaxTimeConfig(0, 4102444800000),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.timed", "row_count"),
					resource.TestCheckResourceAttr("data.doit_anomalies.timed", "min_creation_time", "0"),
					resource.TestCheckResourceAttr("data.doit_anomalies.timed", "max_creation_time", "4102444800000"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceMinMaxTimeConfig(0, 4102444800000),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceMinMaxTimeConfig(minTime, maxTime int64) string {
	return fmt.Sprintf(`
data "doit_anomalies" "timed" {
  max_results       = 1
  min_creation_time = %d
  max_creation_time = %d
}
`, minTime, maxTime)
}

// TestAccAnomaliesDataSource_AnomalySummary verifies that the anomaly_summary
// nested object (count_by_severity and total_cost_of_anomaly) is accessible.
func TestAccAnomaliesDataSource_AnomalySummary(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceSummaryConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.summary_test", "anomaly_summary.count_by_severity.critical"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.summary_test", "anomaly_summary.count_by_severity.warning"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.summary_test", "anomaly_summary.count_by_severity.information"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.summary_test", "anomaly_summary.total_cost_of_anomaly"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceSummaryConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceSummaryConfig() string {
	return `
data "doit_anomalies" "summary_test" {
  max_results = 1
}

output "critical_count" {
  value = data.doit_anomalies.summary_test.anomaly_summary.count_by_severity.critical
}

output "warning_count" {
  value = data.doit_anomalies.summary_test.anomaly_summary.count_by_severity.warning
}

output "info_count" {
  value = data.doit_anomalies.summary_test.anomaly_summary.count_by_severity.information
}

output "total_cost" {
  value = data.doit_anomalies.summary_test.anomaly_summary.total_cost_of_anomaly
}
`
}

// TestAccAnomaliesDataSource_TotalCountAndTruncated verifies that total_count,
// total_count_exact, and truncated attributes are mapped correctly.
func TestAccAnomaliesDataSource_TotalCountAndTruncated(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceTotalCountConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.total_count_test", "total_count"),
					resource.TestCheckResourceAttr("data.doit_anomalies.total_count_test", "total_count_exact", "true"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.total_count_test", "truncated"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceTotalCountConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceTotalCountConfig() string {
	return `
data "doit_anomalies" "total_count_test" {
  max_results = 1
}

output "total_count" {
  value = data.doit_anomalies.total_count_test.total_count
}

output "total_count_exact" {
  value = data.doit_anomalies.total_count_test.total_count_exact
}

output "truncated" {
  value = data.doit_anomalies.total_count_test.truncated
}
`
}

// TestAccAnomaliesDataSource_MonitorLevel verifies that the monitor_level attribute
// is mapped to a valid enum value ("service" or "sku") on anomalies list items.
func TestAccAnomaliesDataSource_MonitorLevel(t *testing.T) {
	anomalyCount := getAnomalyCount(t)
	if anomalyCount < 1 {
		t.Skip("Need at least 1 anomaly to test monitor_level mapping")
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceMonitorLevelConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.doit_anomalies.monitor_level_test", "anomalies.#", "1"),
					resource.TestMatchOutput("anomaly_monitor_level", regexp.MustCompile(`^(service|sku)$`)),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceMonitorLevelConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceMonitorLevelConfig() string {
	return `
data "doit_anomalies" "monitor_level_test" {
  max_results = 1
}

output "anomaly_monitor_level" {
  value = data.doit_anomalies.monitor_level_test.anomalies[0].monitor_level
}
`
}

// Helper functions

var (
	anomalyCount     int
	anomalyCountOnce sync.Once
)

func getAnomalyCount(t *testing.T) int {
	t.Helper()
	requireAccEnv(t)
	anomalyCountOnce.Do(func() {
		anomalyCount = computeAnomalyCount(t)
	})
	return anomalyCount
}

func computeAnomalyCount(t *testing.T) int {
	t.Helper()
	client := getAPIClient(t)
	ctx := t.Context()

	var total int
	params := &models.ListAnomaliesParams{}
	for {
		resp, err := client.ListAnomaliesWithResponse(ctx, params)
		if err != nil {
			t.Fatalf("Failed to list anomalies: %v", err)
		}
		if resp.JSON200 == nil {
			break
		}
		total += len(resp.JSON200.Anomalies)

		if resp.JSON200.PageToken == nil || *resp.JSON200.PageToken == "" {
			break
		}
		params.PageToken = resp.JSON200.PageToken
	}
	return total
}

func getAnomalyFirstPageToken(t *testing.T, maxResults int64) string {
	t.Helper()
	requireAccEnv(t)
	client := getAPIClient(t)
	ctx := t.Context()

	resp, err := client.ListAnomaliesWithResponse(ctx, &models.ListAnomaliesParams{
		MaxResults: &maxResults,
	})
	if err != nil {
		t.Fatalf("Failed to list anomalies: %v", err)
	}
	if resp.JSON200 == nil {
		t.Fatal("No response from API")
	}
	if resp.JSON200.PageToken == nil {
		return ""
	}
	return *resp.JSON200.PageToken
}

// TestAccAnomaliesDataSource_EntityFields verifies that entity_label,
// entity_name, and provider_display_name are accessible on anomalies list items without drift.
func TestAccAnomaliesDataSource_EntityFields(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceEntityConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.entity_test", "row_count"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceEntityConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceEntityConfig() string {
	return `
data "doit_anomalies" "entity_test" {
  max_results = 1
}

output "anomaly_entity_label" {
  value = [for a in data.doit_anomalies.entity_test.anomalies : a.entity_label != null ? a.entity_label : ""]
}

output "anomaly_entity_name" {
  value = [for a in data.doit_anomalies.entity_test.anomalies : a.entity_name != null ? a.entity_name : ""]
}

output "anomaly_provider_display_name" {
  value = [for a in data.doit_anomalies.entity_test.anomalies : a.provider_display_name != null ? a.provider_display_name : ""]
}
`
}

// TestAccAnomaliesDataSource_LinkedAnomalies verifies that the linked_anomalies
// attribute is accessible on anomalies list items and produces an empty plan on drift check.
func TestAccAnomaliesDataSource_LinkedAnomalies(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceLinkedConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.linked_test", "row_count"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.linked_test", "anomalies.0.linked_anomalies.#"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceLinkedConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceLinkedConfig() string {
	return `
data "doit_anomalies" "linked_test" {
  max_results = 1
}

output "anomaly_linked_anomalies" {
  value = [for a in data.doit_anomalies.linked_test.anomalies : a.linked_anomalies]
}
`
}

// TestAccAnomaliesDataSource_Allocations verifies that the allocations
// attribute is accessible on anomalies list items and produces an empty plan on drift check.
func TestAccAnomaliesDataSource_Allocations(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceAllocationsConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.alloc_test", "row_count"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.alloc_test", "anomalies.0.allocations.#"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceAllocationsConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceAllocationsConfig() string {
	return `
data "doit_anomalies" "alloc_test" {
  max_results = 1
}

output "anomaly_allocations" {
  value = [for a in data.doit_anomalies.alloc_test.anomalies : a.allocations]
}
`
}

// TestAccAnomaliesDataSource_InitialNotifications verifies that the initial_notifications
// attribute is accessible on anomalies list items and produces an empty plan on drift check.
func TestAccAnomaliesDataSource_InitialNotifications(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAnomaliesDataSourceInitialNotificationsConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.doit_anomalies.init_notif_test", "row_count"),
					resource.TestCheckResourceAttrSet("data.doit_anomalies.init_notif_test", "anomalies.0.initial_notifications.#"),
				),
			},
			// Drift verification
			{
				Config: testAccAnomaliesDataSourceInitialNotificationsConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAnomaliesDataSourceInitialNotificationsConfig() string {
	return `
data "doit_anomalies" "init_notif_test" {
  max_results = 1
}

output "anomaly_initial_notifications" {
  value = [for a in data.doit_anomalies.init_notif_test.anomalies : a.initial_notifications]
}
`
}
