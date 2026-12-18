package provider_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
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

func TestAccAlert(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Test Alert Create
			{
				Config: testAccAlert(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_alert.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-alert-%d", n))),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("time_interval"),
						knownvalue.StringExact("month")),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("value"),
						knownvalue.Float64Exact(1000)),
				},
			},
			// Test Alert Update (In-place)
			{
				Config: testAccAlertUpdate(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_alert.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-alert-updated-%d", n))),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("value"),
						knownvalue.Float64Exact(2000)),
				},
			},
			// Step 3: Drift check — re-apply same updated config, expect no changes.
			{
				Config: testAccAlertUpdate(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccAlert_Import(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlert(n),
			},
			{
				ResourceName:      "doit_alert.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    "doit_alert.this",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			// Step 3: Drift check — re-apply config after import, expect no changes.
			{
				Config: testAccAlert(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccAlert_WithScopes(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertWithScopes(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":   knownvalue.StringExact("fixed"),
								"id":     knownvalue.StringExact("cloud_provider"),
								"mode":   knownvalue.StringExact("is"),
								"values": knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("amazon-web-services")}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccAlertWithScopes(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccAlert_WithEmptyScopes tests that explicitly setting scopes = [] works correctly.
// This verifies the fix for state inconsistency between empty list and null.
func TestAccAlert_WithEmptyScopes(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertWithEmptyScopes(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListExact([]knownvalue.Check{})), // Empty list, not null
				},
			},
			driftStep(testAccAlertWithEmptyScopes(n)),
		},
	})
}

func TestAccAlert_WithEmptyRecipients(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccAlertWithEmptyRecipients(n),
				ExpectError: regexp.MustCompile(`At Least One Recipient Required`),
			},
		},
	})
}

// TestAccAlert_WithInverseScope tests scope exclusion filters.
func TestAccAlert_WithInverseScope(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertWithInverseScope(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":    knownvalue.StringExact("fixed"),
								"id":      knownvalue.StringExact("cloud_provider"),
								"mode":    knownvalue.StringExact("is"),
								"inverse": knownvalue.Bool(true),
								"values":  knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("google-cloud-platform")}),
							}),
						}),
					),
				},
			},
			driftStep(testAccAlertWithInverseScope(n)),
		},
	})
}

// TestAccAlert_WithEvaluateForEach tests dimension breakdown evaluation.
func TestAccAlert_WithEvaluateForEach(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertWithEvaluateForEach(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("evaluate_for_each"),
						knownvalue.StringExact("fixed:service_description")),
				},
			},
			driftStep(testAccAlertWithEvaluateForEach(n)),
		},
	})
}

// TestAccAlert_PercentageChange tests the percentage-change condition.
func TestAccAlert_PercentageChange(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertPercentageChange(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("condition"),
						knownvalue.StringExact("percentage-change")),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("value"),
						knownvalue.Float64Exact(50)),
				},
			},
			driftStep(testAccAlertPercentageChange(n)),
		},
	})
}

// TestAccAlert_IgnoreValuesRange tests creating, updating, and clearing ignore_values_range.
func TestAccAlert_IgnoreValuesRange(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create percentage-change alert with ignore_values_range
			{
				Config: testAccAlertIgnoreValuesRange(n, -10.5, 10.5),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_alert.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("condition"),
						knownvalue.StringExact("percentage-change")),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("ignore_values_range").AtMapKey("lower_bound"),
						knownvalue.Float64Exact(-10.5)),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("ignore_values_range").AtMapKey("upper_bound"),
						knownvalue.Float64Exact(10.5)),
				},
			},
			// Step 2: Update ignore_values_range
			{
				Config: testAccAlertIgnoreValuesRange(n, -25.0, 25.0),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_alert.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("ignore_values_range").AtMapKey("lower_bound"),
						knownvalue.Float64Exact(-25.0)),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("ignore_values_range").AtMapKey("upper_bound"),
						knownvalue.Float64Exact(25.0)),
				},
			},
			// Step 3: Clear ignore_values_range by omitting it
			{
				Config: testAccAlertPercentageChange(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_alert.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("ignore_values_range"),
						knownvalue.Null()),
				},
			},
			// Step 4: Drift check — re-apply cleared config, expect empty plan
			{
				Config: testAccAlertPercentageChange(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccAlert_DifferentOperators tests various operator values.
func TestAccAlert_DifferentOperators(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Test with "lt" operator (less than)
			{
				Config: testAccAlertWithOperator(n, "lt"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("operator"),
						knownvalue.StringExact("lt")),
				},
			},
			driftStep(testAccAlertWithOperator(n, "lt")),
		},
	})
}

// TestAccAlert_DifferentTimeIntervals tests various time_interval values.
func TestAccAlert_DifferentTimeIntervals(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Test with "day" interval
			{
				Config: testAccAlertWithTimeInterval(n, "day"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("time_interval"),
						knownvalue.StringExact("day")),
				},
			},
			// Update to "week" interval
			{
				Config: testAccAlertWithTimeInterval(n, "week"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("time_interval"),
						knownvalue.StringExact("week")),
				},
			},
			driftStep(testAccAlertWithTimeInterval(n, "week")),
		},
	})
}

// TestAccAlert_NoRecipients tests alerts without explicit recipients (defaults to creator).
func TestAccAlert_NoRecipients(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertNoRecipients(n),
				ConfigStateChecks: []statecheck.StateCheck{
					// API will default to creator's email
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("recipients"),
						knownvalue.ListSizeExact(1)),
				},
			},
			driftStep(testAccAlertNoRecipients(n)),
		},
	})
}

// TestAccAlert_AllConfigAttributes tests an alert with all optional config attributes.
func TestAccAlert_AllConfigAttributes(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertAllConfigAttributes(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("condition"),
						knownvalue.StringExact("value")),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("currency"),
						knownvalue.StringExact("EUR")),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("operator"),
						knownvalue.StringExact("gt")),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("time_interval"),
						knownvalue.StringExact("week")),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("evaluate_for_each"),
						knownvalue.StringExact("fixed:cloud_provider")),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccAlertAllConfigAttributes(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{ResourceName: "doit_alert.this", ImportState: true, ImportStateVerify: true},
			importGeneratedConfigStep("doit_alert.this"),
		},
	})
}

func testAccAlert(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
}
`, i)
}

func testAccAlertUpdate(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-updated-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 2000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
}
`, i)
}

func testAccAlertWithScopes(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-scopes-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type   = "fixed"
        id     = "cloud_provider"
        mode   = "is"
        values = ["amazon-web-services"]
      }
    ]
  }
}
`, i)
}

func testAccAlertWithEmptyScopes(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-empty-scopes-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes        = []
  }
}
`, i)
}

func testAccAlertWithEmptyRecipients(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-empty-recipients-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
  recipients = []
}
`, i)
}

func testAccAlertWithInverseScope(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-inverse-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type    = "fixed"
        id      = "cloud_provider"
        mode    = "is"
        inverse = true
        values  = ["google-cloud-platform"]
      }
    ]
  }
}
`, i)
}

func testAccAlertWithEvaluateForEach(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-evaluate-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval     = "month"
    value             = 100
    currency          = "USD"
    condition         = "value"
    operator          = "gt"
    evaluate_for_each = "fixed:service_description"
  }
}
`, i)
}

func testAccAlertPercentageChange(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-pct-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 50
    currency      = "USD"
    condition     = "percentage-change"
    operator      = "gt"
  }
}
`, i)
}

func testAccAlertIgnoreValuesRange(i int, lower, upper float64) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-pct-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 50
    currency      = "USD"
    condition     = "percentage-change"
    operator      = "gt"
    ignore_values_range = {
      lower_bound = %f
      upper_bound = %f
    }
  }
}
`, i, lower, upper)
}

func testAccAlertWithOperator(i int, operator string) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-op-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "%s"
  }
}
`, i, operator)
}

func testAccAlertWithTimeInterval(i int, interval string) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-ti-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "%s"
    value         = 100
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
}
`, i, interval)
}

func testAccAlertNoRecipients(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-no-recip-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
}
`, i)
}

func testAccAlertAllConfigAttributes(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-full-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval     = "week"
    value             = 5000
    currency          = "EUR"
    condition         = "value"
    operator          = "gt"
    evaluate_for_each = "fixed:cloud_provider"
    scopes = [
      {
        type    = "fixed"
        id      = "cloud_provider"
        mode    = "is"
        inverse = false
        values  = ["amazon-web-services", "google-cloud-platform"]
      }
    ]
  }
}
`, i)
}

// TestAccAlert_ClearScopeMode verifies the clearing lifecycle for scopes[*].mode.
// The API returns null when mode is unset, so omitting it from config clears it.
func TestAccAlert_ClearScopeMode(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with mode explicitly set
			{
				Config: testAccAlertWithScopeMode(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":   knownvalue.StringExact("fixed"),
								"id":     knownvalue.StringExact("cloud_provider"),
								"mode":   knownvalue.StringExact("contains"),
								"values": knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("amazon")}),
							}),
						}),
					),
				},
			},
			// Step 2: Drift check
			{
				Config: testAccAlertWithScopeMode(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear mode by omitting it from config. The clearing modifier
			// is the only change, so the server-maintained attributes must still
			// be unknown.
			{
				Config: testAccAlertWithScopeModeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_alert.this",
							plancheck.ResourceActionUpdate,
						),
						plancheck.ExpectUnknownValue("doit_alert.this", tfjsonpath.New("update_time")),
						plancheck.ExpectUnknownValue("doit_alert.this", tfjsonpath.New("last_alerted")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("doit_alert.this", "config.scopes.0.mode"),
				),
			},
			// Step 4: Drift check — cleared mode should produce no drift
			{
				Config: testAccAlertWithScopeModeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertWithScopeMode(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-clear-mode-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type   = "fixed"
        id     = "cloud_provider"
        mode   = "contains"
        values = ["amazon"]
      }
    ]
  }
}
`, i)
}

func testAccAlertWithScopeModeCleared(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-clear-mode-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type   = "fixed"
        id     = "cloud_provider"
        values = ["amazon"]
      }
    ]
  }
}
`, i)
}

// TestAccAlert_Disappears verifies that Terraform correctly handles
// resources that are deleted outside of Terraform (externally deleted).
// This tests the Read method's 404 handling and RemoveResource call.
func TestAccAlert_Disappears(t *testing.T) {
	n := acctest.RandInt()
	var resourceId string

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create the resource
			{
				Config: testAccAlert(n),
				Check: resource.ComposeTestCheckFunc(
					// Capture the resource ID for later deletion
					resource.TestCheckResourceAttrWith("doit_alert.this", "id", func(value string) error {
						if value == "" {
							return fmt.Errorf("resource ID is empty")
						}
						resourceId = value
						return nil
					}),
				),
			},
			// Step 2: Delete the resource via API, then verify Terraform detects the drift
			{
				PreConfig: func() {
					// Delete the resource directly via API
					client := getAPIClient(t)
					resp, err := client.DeleteAlertWithResponse(t.Context(), resourceId)
					if err != nil {
						t.Fatalf("Failed to delete alert via API: %v", err)
					}
					// 200 or 204 = success, 404 = already deleted (both are OK)
					if resp.StatusCode() != 200 && resp.StatusCode() != 204 && resp.StatusCode() != 404 {
						t.Fatalf("Unexpected status code when deleting alert: %d, body: %s",
							resp.StatusCode(), string(resp.Body))
					}
				},
				Config:             testAccAlert(n),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true, // Should detect deletion and plan to recreate
			},
		},
	})
}

// TestAccAlert_WithExplicitRecipient verifies that the CI user email works as a recipient.
// This test checks if the API domain validation issue has been fixed.
func TestAccAlert_WithExplicitRecipient(t *testing.T) {
	n := acctest.RandInt()
	testUser := os.Getenv("TEST_USER")
	if testUser == "" {
		t.Skip("TEST_USER not set")
	}

	cfg := fmt.Sprintf(`
resource "doit_alert" "test_recipient" {
  name = "test-explicit-recipient-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
  recipients = ["%s"]
}
`, n, testUser)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.test_recipient",
						tfjsonpath.New("recipients"),
						knownvalue.ListSizeExact(1)),
				},
			},
			driftStep(cfg),
		},
	})
}

// TestAccAlert_ScopesAliasTypes verifies that the replacement dimension types
// ("allocation_rule"/"allocation") and the legacy ones ("attribution"/
// "attribution_group") both work in alert scopes: the configured spelling is
// kept in state, there is no drift, and switching between the two spellings
// updates in place. The alerts API pairs each type with its own id, so type and
// id are always changed together (#443).
func TestAccAlert_ScopesAliasTypes(t *testing.T) {
	n := acctest.RandInt()
	scope := func(typ, id string) knownvalue.Check {
		return knownvalue.ListExact([]knownvalue.Check{
			knownvalue.ObjectPartial(map[string]knownvalue.Check{
				"type": knownvalue.StringExact(typ),
				"id":   knownvalue.StringExact(id),
				"mode": knownvalue.StringExact("is"),
			}),
		})
	}
	scopesPath := tfjsonpath.New("config").AtMapKey("scopes")
	noDrift := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertScopesAliasTypes(n, "allocation_rule", "allocation_rule", testAttribution()),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_alert.this", scopesPath, scope("allocation_rule", "allocation_rule")),
				},
			},
			{
				Config:           testAccAlertScopesAliasTypes(n, "allocation_rule", "allocation_rule", testAttribution()),
				ConfigPlanChecks: noDrift,
			},
			// Switch to the legacy spelling in place.
			{
				Config: testAccAlertScopesAliasTypes(n, "attribution", "attribution", testAttribution()),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("doit_alert.this", plancheck.ResourceActionUpdate),
				}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_alert.this", scopesPath, scope("attribution", "attribution")),
				},
			},
			{
				Config:           testAccAlertScopesAliasTypes(n, "attribution", "attribution", testAttribution()),
				ConfigPlanChecks: noDrift,
			},
			// Migrate back to the replacement names, as the deprecation
			// warning recommends: an update, not a create.
			{
				Config: testAccAlertScopesAliasTypes(n, "allocation_rule", "allocation_rule", testAttribution()),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("doit_alert.this", plancheck.ResourceActionUpdate),
				}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_alert.this", scopesPath, scope("allocation_rule", "allocation_rule")),
				},
			},
			{
				Config:           testAccAlertScopesAliasTypes(n, "allocation_rule", "allocation_rule", testAttribution()),
				ConfigPlanChecks: noDrift,
			},
			// Import has no prior state to preserve the configured spelling;
			// the scope is read in the current spelling ("allocation_rule"),
			// whichever spelling the API returns, so it matches the
			// configuration exactly.
			{
				ResourceName:      "doit_alert.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:    "doit_alert.this",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// TestAccAlert_ScopesAliasTypesGroup is the allocation group counterpart of
// TestAccAlert_ScopesAliasTypes: "allocation" and "attribution_group" take the
// allocation group ID as the scope id.
func TestAccAlert_ScopesAliasTypesGroup(t *testing.T) {
	groupID := os.Getenv("TEST_ATTRIBUTION_GROUP")
	if groupID == "" {
		t.Skip("TEST_ATTRIBUTION_GROUP must be set for this test")
	}
	n := acctest.RandInt()
	scopeType := func(typ string) knownvalue.Check {
		return knownvalue.ListExact([]knownvalue.Check{
			knownvalue.ObjectPartial(map[string]knownvalue.Check{
				"type": knownvalue.StringExact(typ),
				"id":   knownvalue.StringExact(groupID),
			}),
		})
	}
	scopesPath := tfjsonpath.New("config").AtMapKey("scopes")
	noDrift := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertScopesAliasTypes(n, "allocation", groupID, "x"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_alert.this", scopesPath, scopeType("allocation")),
				},
			},
			{
				Config:           testAccAlertScopesAliasTypes(n, "allocation", groupID, "x"),
				ConfigPlanChecks: noDrift,
			},
			{
				Config: testAccAlertScopesAliasTypes(n, "attribution_group", groupID, "x"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_alert.this", scopesPath, scopeType("attribution_group")),
				},
			},
			{
				Config:           testAccAlertScopesAliasTypes(n, "attribution_group", groupID, "x"),
				ConfigPlanChecks: noDrift,
			},
			// Migrate back to the replacement name, as the deprecation warning
			// recommends: an update, not a create.
			{
				Config: testAccAlertScopesAliasTypes(n, "allocation", groupID, "x"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("doit_alert.this", plancheck.ResourceActionUpdate),
				}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_alert.this", scopesPath, scopeType("allocation")),
				},
			},
			{
				Config:           testAccAlertScopesAliasTypes(n, "allocation", groupID, "x"),
				ConfigPlanChecks: noDrift,
			},
		},
	})
}

func testAccAlertScopesAliasTypes(i int, scopeType, scopeID, value string) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-alias-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type   = "%s"
        id     = "%s"
        mode   = "is"
        values = ["%s"]
      }
    ]
  }
}
`, i, scopeType, scopeID, value)
}

// TestAccAlert_IncludeNull tests that the include_null property on alert scopes
// round-trips correctly without causing drift.
func TestAccAlert_IncludeNull(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertWithIncludeNull(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("service_description"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								"values":       knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("Compute Engine")}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccAlertWithIncludeNull(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertWithIncludeNull(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-include-null-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type         = "fixed"
        id           = "service_description"
        mode         = "is"
        include_null = true
        values       = ["Compute Engine"]
      }
    ]
  }
}
`, i)
}

// TestAccAlert_CaseInsensitive tests that the case_insensitive property on alert scopes
// round-trips correctly without causing drift. Uses mode="contains" with a lowercase
// value to exercise the case-insensitive matching path.
func TestAccAlert_CaseInsensitive(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertWithCaseInsensitive(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":             knownvalue.StringExact("fixed"),
								"id":               knownvalue.StringExact("cloud_provider"),
								"mode":             knownvalue.StringExact("contains"),
								"case_insensitive": knownvalue.Bool(true),
								"values":           knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("aws")}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccAlertWithCaseInsensitive(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertWithCaseInsensitive(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-case-insensitive-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type             = "fixed"
        id               = "cloud_provider"
        mode             = "contains"
        case_insensitive = true
        values           = ["aws"]
      }
    ]
  }
}
`, i)
}

// TestAccAlert_ScopeIncludeNull tests that a scope with include_null = true
// and a real value round-trips correctly without drift.
// This is the alert equivalent of TestAccReport_IncludeNull.
// It exercises the state-first includeNullVal logic: the API may not reliably
// echo include_null back, so the provider must preserve the user's value.
func TestAccAlert_ScopeIncludeNull(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertScopeIncludeNull(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("service_description"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								"values":       knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("Compute Engine")}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccAlertScopeIncludeNull(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertScopeIncludeNull(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-include-null-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type         = "fixed"
        id           = "service_description"
        mode         = "is"
        include_null = true
        values       = ["Compute Engine"]
      }
    ]
  }
}
`, i)
}

// TestAccAlert_IncludeNullOnlyNoValues tests that a scope with include_null = true
// and NO values is accepted by the API and round-trips without drift.
//
// PR #51575 (fix(analytics): allow include_null and empty values public-api) is
// deployed and the alert API accepts this configuration. This test verifies the
// full round-trip: the provider sends include_null=true with an empty values list,
// the API stores it, and the provider reads it back without drift.
//
// If this test fails with a provider inconsistency error, check that alert.go
// correctly maps a nil/empty API values list to an empty Terraform list (not null)
// when include_null=true is set in the scope.
func TestAccAlert_IncludeNullOnlyNoValues(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertIncludeNullOnlyNoValues(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":         knownvalue.StringExact("fixed"),
								"id":           knownvalue.StringExact("service_description"),
								"mode":         knownvalue.StringExact("is"),
								"include_null": knownvalue.Bool(true),
								// values must be empty — no sentinel needed
								"values": knownvalue.ListExact([]knownvalue.Check{}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccAlertIncludeNullOnlyNoValues(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertIncludeNullOnlyNoValues(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-include-null-only-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type         = "fixed"
        id           = "service_description"
        mode         = "is"
        include_null = true
        values       = []
      }
    ]
  }
}
`, i)
}

// TestAccAlert_ScopeWithNAValue tests that a scope configured with the legacy
// NullFallback sentinel value (e.g. "[Service N/A]") round-trips correctly —
// i.e. after apply the state still contains "[Service N/A]" and no drift is
// reported on a subsequent plan.
//
// This is the alert equivalent of TestAccReport_FilterValuesMixedWithNA.
//
// With the sentinel-restoration logic in alert.go (mirroring isNAFallback +
// populateState in report.go), this test is expected to PASS and now serves
// as a regression guard to ensure "[Service N/A]" is preserved in state and
// does not produce drift.
//
// The failure mode (if the restoration logic regresses) is
// "Provider produced inconsistent result after apply": the provider sends
// "[Service N/A]" → the API strips it and sets include_null=true → on read the
// provider gets back include_null=true + values=[] → state becomes values=[],
// which mismatches the configured "[Service N/A]".
func TestAccAlert_ScopeWithNAValue(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccAlertWithNAValue(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":   knownvalue.StringExact("fixed"),
								"id":     knownvalue.StringExact("service_description"),
								"mode":   knownvalue.StringExact("is"),
								"values": knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("[Service N/A]")}),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccAlertWithNAValue(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertWithNAValue(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-na-value-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type   = "fixed"
        id     = "service_description"
        mode   = "is"
        values = ["[Service N/A]"]
      }
    ]
  }
}
`, i)
}

// TestAccAlert_ScopeWithMixedNAValue reproduces the scenario where a scope
// contains BOTH a real value AND a legacy "[... N/A]" sentinel, e.g.:
//
//	values = ["Compute Engine", "[Service N/A]"]
//
// The API strips the sentinel and returns values=["Compute Engine"] + include_null=true.
// Unlike the pure-NA case (where the API returns values=[] and the blunt all-NA
// fallback fires), here apiHasValues=true so the current fallback does NOT restore
// the sentinel, causing perpetual drift.
// This test is the alert equivalent of TestAccReport_FilterValuesMixedWithNA.
// The smarter include_null-based sentinel detection (mergeSentinelValues, called
// from alert.go's populateState) is now implemented in this PR. This test serves
// as a regression guard to ensure the mixed-sentinel restoration continues to work.
// See: https://doitintl.atlassian.net/browse/CMP-38116
func TestAccAlert_ScopeWithMixedNAValue(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with both a real value and a sentinel.
			// The provider must restore "[Service N/A]" after the API strips it,
			// so state contains both values as the user configured.
			{
				Config: testAccAlertWithMixedNAValue(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type": knownvalue.StringExact("fixed"),
								"id":   knownvalue.StringExact("service_description"),
								"mode": knownvalue.StringExact("is"),
								// Both the real value and the sentinel must be present in state.
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("Compute Engine"),
									knownvalue.StringExact("[Service N/A]"),
								}),
							}),
						}),
					),
				},
			},
			// Step 2: Verify no drift on re-apply — critical regression guard.
			{
				Config: testAccAlertWithMixedNAValue(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertWithMixedNAValue(i int) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-mixed-na-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 500
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type   = "fixed"
        id     = "service_description"
        mode   = "is"
        values = ["Compute Engine", "[Service N/A]"]
      }
    ]
  }
}
`, i)
}

// TestAccAlert_MinimalConfig tests creating an alert with only the absolute
// minimum required fields (name, config.metric, config.time_interval,
// config.value, config.operator), omitting all Optional+Computed config scalars
// (condition, currency, evaluate_for_each, data_source).
// This exercises the overlay code's handling of Unknown values for every
// Optional+Computed field in the config object.
func TestAccAlert_MinimalConfig(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with minimal config.
			{
				Config: testAccAlertMinimalConfig(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-alert-minimal-%d", n))),
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("time_interval"),
						knownvalue.StringExact("year")),
					// Scopes should be empty list (not null)
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("config").AtMapKey("scopes"),
						knownvalue.ListSizeExact(0)),
				},
			},
			// Step 2: Drift check.
			{
				Config: testAccAlertMinimalConfig(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertMinimalConfig(i int) string {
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

// createLegacyAttributionsAlert POSTs an alert carrying the deprecated
// config.attributions straight to the API, bypassing the provider — which can no
// longer write that field. Returns the new alert's ID.
func createLegacyAttributionsAlert(t *testing.T, name string) string {
	t.Helper()

	client := getAPIClient(t)

	body := fmt.Sprintf(`{
  "name": %q,
  "recipients": [%q],
  "config": {
    "metric": {"type": "basic", "value": "cost"},
    "timeInterval": "month",
    "value": 500,
    "currency": "USD",
    "condition": "value",
    "operator": "gt",
    "attributions": [%q]
  }
}`, name, testUser(), testAttribution())

	resp, err := client.CreateAlertWithBodyWithResponse(t.Context(), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("creating legacy-attributions alert: %v", err)
	}
	if resp.StatusCode() != http.StatusCreated {
		t.Fatalf("creating legacy-attributions alert: status %d: %s", resp.StatusCode(), resp.Body)
	}

	var created struct {
		ID     string `json:"id"`
		Config struct {
			Attributions []string `json:"attributions"`
			Scopes       []any    `json:"scopes"`
		} `json:"config"`
	}
	if err := json.Unmarshal(resp.Body, &created); err != nil {
		t.Fatalf("decoding created alert: %v", err)
	}
	if len(created.Config.Attributions) == 0 {
		t.Fatalf("expected the API to store the legacy attributions, got none: %s", resp.Body)
	}
	if len(created.Config.Scopes) != 1 {
		t.Fatalf("expected the API to synthesize exactly one scopes entry, got %d: %s", len(created.Config.Scopes), resp.Body)
	}

	return created.ID
}

// alertLegacyAttributionsCleared reads the alert straight from the API and asserts
// the deprecated attributions are gone. The provider's models no longer carry the
// field, so this decodes the raw body.
//
// The id is read through a pointer because the alert is created in a step's
// PreConfig, after the test case is constructed.
func alertLegacyAttributionsCleared(t *testing.T, id *string) resource.TestCheckFunc {
	t.Helper()

	return func(*terraform.State) error {
		resp, err := getAPIClient(t).GetAlertWithResponse(t.Context(), *id)
		if err != nil {
			return fmt.Errorf("reading alert %s: %w", *id, err)
		}

		var got struct {
			Config struct {
				Attributions []string `json:"attributions"`
				Scopes       []any    `json:"scopes"`
			} `json:"config"`
		}
		if err := json.Unmarshal(resp.Body, &got); err != nil {
			return fmt.Errorf("decoding alert %s: %w", *id, err)
		}
		if len(got.Config.Attributions) != 0 {
			return fmt.Errorf("alert %s still holds legacy attributions %v; writing scopes should have cleared them", *id, got.Config.Attributions)
		}
		if len(got.Config.Scopes) != 1 {
			return fmt.Errorf("alert %s has %d scopes, want 1", *id, len(got.Config.Scopes))
		}

		return nil
	}
}

// TestAccAlert_LegacyAttributionsMigration is the alert counterpart of
// TestAccBudget_LegacyScopeMigration, and the alert side is the more delicate of
// the two: the API only deletes the legacy references when the update carries
// scopes and NOT attributions, and alert evaluation ignores config.filters
// entirely while any reference remains. A migration that half-applied would look
// successful while the alert kept evaluating its old scope.
func TestAccAlert_LegacyAttributionsMigration(t *testing.T) {
	name := fmt.Sprintf("test-legacy-attr-%d", acctest.RandInt())

	var alertID string

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Adopt the out-of-band alert. The API synthesizes the scope with the
			// legacy type names; import stores their current spelling
			// ("allocation_rule"), which the config uses, so import lands on
			// exactly the configured value.
			{
				PreConfig:    func() { alertID = createLegacyAttributionsAlert(t, name) },
				Config:       testAccAlertLegacyAttributions(name, 500),
				ResourceName: "doit_alert.legacy",
				ImportState:  true,
				ImportStateIdFunc: func(*terraform.State) (string, error) {
					return alertID, nil
				},
				ImportStatePersist: true,
			},
			// Reading an alert that still holds legacy references must not diff.
			{
				Config: testAccAlertLegacyAttributions(name, 500),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_alert.legacy",
						tfjsonpath.New("config").AtMapKey("scopes").AtSliceIndex(0).AtMapKey("values"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.StringExact(testAttribution()),
						})),
				},
			},
			// Any write migrates the alert off the legacy references.
			{
				Config: testAccAlertLegacyAttributions(name, 600),
				Check:  alertLegacyAttributionsCleared(t, &alertID),
			},
			// And the migrated alert is still drift-free.
			{
				Config: testAccAlertLegacyAttributions(name, 600),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func testAccAlertLegacyAttributions(name string, value int) string {
	return fmt.Sprintf(`
resource "doit_alert" "legacy" {
  name       = %q
  recipients = ["%s"]
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = %d
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [
      {
        type   = "allocation_rule"
        id     = "allocation_rule"
        values = ["%s"]
      }
    ]
  }
}
`, name, testUser(), value, testAttribution())
}

func TestAccAlert_SlackChannelsLifecycle(t *testing.T) {
	if testSlackChannel() == "" {
		t.Skip("TEST_SLACK_CHAN is not set, skipping Slack channel test")
	}
	if testSlackWorkspace() == "" {
		t.Skip("TEST_SLACK_WORKSPACE is not set, skipping Slack channel test")
	}

	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create alert with email recipients and slack channel
			{
				Config: testAccAlertWithSlack(n, testUser(), testSlackChannel()),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_alert.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("recipients_slack_channels"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"id":     knownvalue.StringExact(testSlackChannel()),
								"shared": knownvalue.Bool(true),
							}),
						})),
				},
			},
			// Step 2: Drift check (should be empty plan)
			{
				Config: testAccAlertWithSlack(n, testUser(), testSlackChannel()),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear slack channels by omitting recipients_slack_channels
			{
				Config: testAccAlertClearedSlack(n, testUser()),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_alert.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("recipients_slack_channels"),
						knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Step 4: Drift check after clearing
			{
				Config: testAccAlertClearedSlack(n, testUser()),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertWithSlack(i int, email, channelID string) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name       = "test-alert-slack-%d"
  recipients = ["%s"]
  recipients_slack_channels = [
    {
      id     = "%s"
      shared = true
    }
  ]
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
}
`, i, email, channelID)
}

func testAccAlertClearedSlack(i int, email string) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name       = "test-alert-slack-%d"
  recipients = ["%s"]
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
}
`, i, email)
}

func TestAccAlert_CreateOmittedRecipientsExplicitEmptySlack(t *testing.T) {
	n := acctest.RandInt()
	cfg := fmt.Sprintf(`
resource "doit_alert" "this" {
  name                      = "test-alert-slack-default-owner-%d"
  recipients_slack_channels = []
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
}
`, n)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("recipients_slack_channels"),
						knownvalue.ListExact([]knownvalue.Check{}),
					),
					// API defaults recipients to the creator/owner email
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("recipients"),
						knownvalue.ListSizeExact(1),
					),
				},
			},
			driftStep(cfg),
		},
	})
}

func TestAccAlert_SlackOnlyAlert_RemoveBothDestinations(t *testing.T) {
	channelID := testSlackChannel()
	if channelID == "" {
		t.Skip("skipping test; no Slack channel configured")
	}

	n := acctest.RandInt()
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create a Slack-only alert
			{
				Config: fmt.Sprintf(`
resource "doit_alert" "this" {
  name       = "test-alert-slack-only-%d"
  recipients = []
  recipients_slack_channels = [
    {
      id     = "%s"
      shared = true
    }
  ]
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
}
`, n, channelID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
			},
			// Step 2: Remove both destinations from config
			{
				Config: fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-slack-only-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
}
`, n),
				ExpectError: regexp.MustCompile("At least one email recipient or Slack channel destination must remain"),
			},
		},
	})
}

func TestAccAlert_SlackWorkspaceToSharedTransition(t *testing.T) {
	if testSlackWorkspaceChannel() == "" {
		t.Skip("TEST_SLACK_WORKSPACE_CHAN is not set, skipping Slack workspace channel test")
	}
	if testSlackWorkspace() == "" {
		t.Skip("TEST_SLACK_WORKSPACE is not set, skipping Slack workspace channel test")
	}
	if testSlackChannel() == "" {
		t.Skip("TEST_SLACK_CHAN is not set, skipping Slack channel test")
	}

	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create alert with workspace slack channel
			{
				Config: testAccAlertWithWorkspaceSlack(n, testUser(), testSlackWorkspaceChannel(), testSlackWorkspace()),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_alert.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("recipients_slack_channels"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"id":        knownvalue.StringExact(testSlackWorkspaceChannel()),
								"workspace": knownvalue.StringExact(testSlackWorkspace()),
								"shared":    knownvalue.Bool(false),
							}),
						})),
				},
			},
			// Step 2: Drift check for workspace slack channel
			{
				Config: testAccAlertWithWorkspaceSlack(n, testUser(), testSlackWorkspaceChannel(), testSlackWorkspace()),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Transition to shared channel (omitting workspace)
			{
				Config: testAccAlertWithSlack(n, testUser(), testSlackChannel()),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_alert.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_alert.this",
						tfjsonpath.New("recipients_slack_channels"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"id":     knownvalue.StringExact(testSlackChannel()),
								"shared": knownvalue.Bool(true),
							}),
						})),
				},
			},
			// Step 4: Drift check after transition to shared channel
			{
				Config: testAccAlertWithSlack(n, testUser(), testSlackChannel()),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccAlertWithWorkspaceSlack(i int, email, channelID, workspace string) string {
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name       = "test-alert-slack-ws-%d"
  recipients = ["%s"]
  recipients_slack_channels = [
    {
      id        = "%s"
      workspace = "%s"
    }
  ]
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
  }
}
`, i, email, channelID, workspace)
}

func TestAccAlert_AttributionTierRejected(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: `
resource "doit_alert" "this" {
  name = "test-attribution-tier-rejected"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    scopes = [{ id = "set_a", type = "attribution_tier_2", mode = "is", values = ["team-a"] }]
  }
}
`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`(?s)Invalid Attribute Value Match.*got:\s+"attribution_tier_2"`),
		}},
	})
}

func TestAccAlert_DataSourceDefault(t *testing.T) {
	n := acctest.RandInt()
	path := tfjsonpath.New("config").AtMapKey("data_source")
	const addr = "doit_alert.this"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Omitted on create: the API resolves it, so the plan holds Unknown.
			dataSourceStep(testAccAlertDataSource(n, ""), addr, path, billingDataSourceResolved),
			driftStep(testAccAlertDataSource(n, "")),
			{
				ResourceName:      addr,
				ImportState:       true,
				ImportStateVerify: true,
			},
			importGeneratedConfigStep(addr),
			// Explicit values round-trip in both directions.
			dataSourceStep(testAccAlertDataSource(n, "billing"), addr, path, knownvalue.StringExact("billing")),
			driftStep(testAccAlertDataSource(n, "billing")),
			dataSourceStep(testAccAlertDataSource(n, "billing-datahub"), addr, path, knownvalue.StringExact("billing-datahub")),
			driftStep(testAccAlertDataSource(n, "billing-datahub")),
			// Removing the attribute keeps the saved value (not clearable).
			dataSourceStep(testAccAlertDataSource(n, ""), addr, path, knownvalue.StringExact("billing-datahub")),
			driftStep(testAccAlertDataSource(n, "")),
		},
	})
}

func testAccAlertDataSource(i int, dataSource string) string {
	line := ""
	if dataSource != "" {
		line = fmt.Sprintf("data_source   = %q", dataSource)
	}
	return fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-ds-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 1000
    currency      = "USD"
    condition     = "value"
    operator      = "gt"
    %s
  }
}
`, i, line)
}

// TestAccAlert_FractionalValues uses fractional values that have no exact binary
// form (0.1, 12.34) so Read must produce decimal values rather than float64.
func TestAccAlert_FractionalValues(t *testing.T) {
	n := acctest.RandInt()
	config := fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-fractional-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 12.34
    currency      = "USD"
    condition     = "percentage-change"
    operator      = "gt"
    ignore_values_range = {
      lower_bound = -10.1
      upper_bound = 10.3
    }
  }
}

`, n)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			driftStep(config),
			importGeneratedConfigStep("doit_alert.this"),
		},
	})
}
