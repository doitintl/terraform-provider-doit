package provider_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccBudget_SlackChannel(t *testing.T) {
	if testSlackChannel() == "" {
		t.Skip("TEST_SLACK_CHAN is not set, skipping Slack channel test")
	}
	if testSlackWorkspace() == "" {
		t.Skip("TEST_SLACK_WORKSPACE is not set, skipping Slack channel test")
	}

	n := acctest.RandInt()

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
				Config: testAccBudgetSlackChannel(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("recipients_slack_channels"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"id": knownvalue.StringExact(testSlackChannel()),
							}),
						})),
				},
			},
			{
				Config: testAccBudgetSlackChannel(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetSlackChannel(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name             = "test-slack-%d"
  currency         = "EUR"
  time_interval    = "quarter"
  type             = "recurring"
  start_period     = local.start_period

  amount           = 100

  recipients_slack_channels = [
    {
      id          = "%s"
      customer_id = "%s"
      workspace   = "%s"
    }
  ]

  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
      mode   = "is"
      values = ["%s"]
    }
  ]

  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    },
  ]
}
`, budgetStartPeriod(), i, testSlackChannel(), testCustomerID(), testSlackWorkspace(), testAttribution(), testUser())
}

func TestAccBudget_ListAttributes_AlertsAndRecipients(t *testing.T) {
	name := fmt.Sprintf("test-budget-lists-%d", acctest.RandInt())
	explicit := testAccBudgetLifecycleConfig(name, fmt.Sprintf(`  amount = 100
  alerts = [{ percentage = 50 }, { percentage = 100 }]
  recipients = [%q]`, testUser()))
	emptyAlerts := testAccBudgetLifecycleConfig(name, `  amount = 100
  alerts = []`)
	emptyRecipients := testAccBudgetLifecycleConfig(name, `  amount = 100
  recipients = []`)
	omitted := testAccBudgetLifecycleConfig(name, "  amount = 100")
	explicitRecipients := knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact(testUser())})
	checks := func(alerts, recipients knownvalue.Check) []statecheck.StateCheck {
		return []statecheck.StateCheck{
			statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("alerts"), alerts),
			statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("recipients"), recipients),
		}
	}
	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders:        budgetTimeProvider(),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Validate before create so destroy always uses a valid configuration.
			{Config: emptyRecipients, PlanOnly: true, ExpectError: regexp.MustCompile("Invalid Recipients Configuration")},
			// The API defaults to the token owner, who may differ from TEST_USER.
			{Config: omitted, ConfigStateChecks: checks(testAccEmptyList, knownvalue.ListSizeExact(1))},
			driftStep(omitted),
			{Config: explicit, ConfigStateChecks: checks(knownvalue.ListSizeExact(2), explicitRecipients)},
			driftStep(explicit),
			// Empty alerts must apply independently of the invalid recipients case.
			{Config: emptyAlerts, ConfigStateChecks: checks(testAccEmptyList, explicitRecipients)},
			driftStep(emptyAlerts),
		},
	})
}

// TestAccBudget_ClearRecipients verifies that recipients is Category B
// (API-defaulted): when explicitly set then omitted from config, the API-assigned
// default is preserved and no drift occurs.
func TestAccBudget_ClearRecipients(t *testing.T) {
	n := acctest.RandInt()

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
			// Step 1: Create with recipients explicitly set.
			{
				Config: testAccBudgetWithRecipients(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("recipients"),
						knownvalue.ListSizeExact(1)),
				},
			},
			// Step 2: Drift check.
			{
				Config: testAccBudgetWithRecipients(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Omit recipients — should produce no plan (Cat B: API-defaulted).
			{
				Config: testAccBudgetWithoutRecipients(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: Drift check — recipients still populated from API.
			{
				Config: testAccBudgetWithoutRecipients(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetWithRecipients(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-clear-rcpt-%d"
  amount        = 100
  currency      = "USD"
  time_interval = "month"
  type          = "recurring"
  start_period  = local.start_period
  use_prev_spend = false
  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
      mode   = "is"
      values = ["%s"]
    }
  ]
  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    }
  ]
  alerts = [
    { "percentage" : 100 }
  ]
  recipients = ["%s"]
}
`, budgetStartPeriod(), i, testAttribution(), testUser(), testUser())
}

func testAccBudgetWithoutRecipients(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-clear-rcpt-%d"
  amount        = 100
  currency      = "USD"
  time_interval = "month"
  type          = "recurring"
  start_period  = local.start_period
  use_prev_spend = false
  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
      mode   = "is"
      values = ["%s"]
    }
  ]
  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    }
  ]
  alerts = [
    { "percentage" : 100 }
  ]
  # recipients intentionally omitted to test clearing
}
`, budgetStartPeriod(), i, testAttribution(), testUser())
}
