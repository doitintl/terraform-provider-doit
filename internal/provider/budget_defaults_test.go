package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccBudget_DriftDetection_CustomerPattern tests for drift using the
// customer's exact pattern from ticket 300568: uses metric, growth_per_period,
// recipients_slack_channels=[], and a fixed cloud_provider scope.
// These are the attributes the customer had to add ignore_changes for.
func TestAccBudget_DriftDetection_CustomerPattern(t *testing.T) {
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
				Config: testAccBudgetCustomerPattern(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction("doit_budget.drift_test", plancheck.ResourceActionCreate),
					},
				},
				// amount reads back as configured; the grown amount is
				// current_period_amount. Create turns growth on from the rate.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_budget.drift_test", tfjsonpath.New("amount"), knownvalue.Float64Exact(100)),
					statecheck.ExpectKnownValue("doit_budget.drift_test", tfjsonpath.New("allow_growth"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("doit_budget.drift_test", tfjsonpath.New("current_period_amount"), knownvalue.NotNull()),
				},
			},
			// Drift detection: re-apply same config, expect no changes.
			// This catches drift from attributes exercised here: amount,
			// recipients_slack_channels, scopes, and alerts[].percentage.
			{
				Config: testAccBudgetCustomerPattern(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetCustomerPattern(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "drift_test" {
  name              = "test-drift-customer-%d"
  currency          = "USD"
  type              = "recurring"
  amount            = 100
  time_interval     = "month"
  growth_per_period = 1
  metric            = "amortized_cost"
  start_period      = local.start_period
  recipients = [
    "%s"
  ]
  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    }
  ]
  alerts = [
    { "percentage" : 100 },
    { "percentage" : 120 }
  ]
  use_prev_spend = false
  # Customer sets this to empty list — potential drift source
  recipients_slack_channels = []
  scopes = [
    {
      type   = "fixed"
      id     = "cloud_provider"
      mode   = "is"
      values = ["amazon-web-services"]
    }
  ]
}
`, budgetStartPeriod(), i, testUser(), testUser())
}

// TestAccBudget_OmittedOptionalComputed tests that omitting Optional+Computed scalar
// fields does not cause drift. The plan-first overlay must resolve these unknowns
// from the API response (or null) and the Read path must agree.
//
// Critically, this also verifies that omitted list fields (recipients_slack_channels,
// seasonal_amounts) resolve to empty lists [] — not null — matching the Read path
// (mapBudgetToModel). A null↔[] mismatch would cause state churn. scopes is not
// among them: a budget must declare the spend it tracks, so it is always set.
func TestAccBudget_OmittedOptionalComputed(t *testing.T) {
	n := acctest.RandInt()

	// State checks that verify omitted list fields are empty lists, not null.
	// This directly catches the null↔[] flip between Create/Update and Read.
	omittedListChecks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(
			"doit_budget.omitted_test",
			tfjsonpath.New("recipients_slack_channels"),
			knownvalue.ListSizeExact(0)),
		statecheck.ExpectKnownValue(
			"doit_budget.omitted_test",
			tfjsonpath.New("scopes"),
			knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue(
			"doit_budget.omitted_test",
			tfjsonpath.New("seasonal_amounts"),
			knownvalue.ListSizeExact(0)),
	}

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
			// Create a minimal budget omitting description, growth_per_period, metric, public,
			// and the optional list fields (recipients_slack_channels, seasonal_amounts).
			{
				Config: testAccBudgetMinimalOmitted(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction("doit_budget.omitted_test", plancheck.ResourceActionCreate),
					},
				},
				// Verify after create: omitted lists are [] not null
				ConfigStateChecks: omittedListChecks,
			},
			// Drift check: re-apply same config, expect no changes.
			// After Read refreshes state from API, lists must still be [] — proving
			// the overlay and Read path agree on the empty-list representation.
			{
				Config: testAccBudgetMinimalOmitted(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: omittedListChecks,
			},
		},
	})
}

// TestAccBudget_DefaultedScalarDrift tests that omitting Optional+Computed fields
// with schema defaults does NOT cause perpetual plan drift.
//
// When a field has Default (e.g., metric defaults to "cost"), omitting it means
// the plan resolves to "cost". After Create, Read calls mapBudgetToModel which
// must also map the API response to "cost" (not null). If mapBudgetToModel uses
// PointerValue and the API returns nil, state becomes null while the next plan
// resolves to "cost" → drift.
//
// This test omits ALL defaulted scalar fields and verifies:
// 1. After Create: state holds the default values (not null)
// 2. After Read (drift check): plan is empty — state and plan agree.
func TestAccBudget_DefaultedScalarDrift(t *testing.T) {
	n := acctest.RandInt()

	// Checks that verify defaulted scalar fields resolve to their schema defaults.
	defaultedScalarChecks := []statecheck.StateCheck{
		// description: Default("")
		statecheck.ExpectKnownValue(
			"doit_budget.defaulted_test",
			tfjsonpath.New("description"),
			knownvalue.StringExact("")),
		// growth_per_period: Default(0)
		statecheck.ExpectKnownValue(
			"doit_budget.defaulted_test",
			tfjsonpath.New("growth_per_period"),
			knownvalue.Float64Exact(0)),
		// metric: Default("cost")
		statecheck.ExpectKnownValue(
			"doit_budget.defaulted_test",
			tfjsonpath.New("metric"),
			knownvalue.StringExact("cost")),
		// use_prev_spend: Default(false)
		statecheck.ExpectKnownValue(
			"doit_budget.defaulted_test",
			tfjsonpath.New("use_prev_spend"),
			knownvalue.Bool(false)),
	}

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
			// Step 1: Create with ALL defaulted scalar fields omitted.
			// The plan resolves them to their defaults; the overlay must agree.
			{
				Config: testAccBudgetDefaultedScalarsOmitted(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction("doit_budget.defaulted_test", plancheck.ResourceActionCreate),
					},
				},
				ConfigStateChecks: defaultedScalarChecks,
			},
			// Step 2: Drift check — Read refreshes state from API.
			// If mapBudgetToModel maps nil → null for any defaulted field,
			// the next plan will see null ≠ default → drift → test fails.
			{
				Config: testAccBudgetDefaultedScalarsOmitted(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: defaultedScalarChecks,
			},
		},
	})
}

// testAccBudgetDefaultedScalarsOmitted creates a budget with ALL defaulted
// scalar fields omitted: description, growth_per_period, metric, use_prev_spend.
func testAccBudgetDefaultedScalarsOmitted(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "defaulted_test" {
  name          = "test-default-drift-%d"
  amount        = 100
  currency      = "USD"
  time_interval = "month"
  type          = "recurring"
  start_period  = local.start_period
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
  # description, growth_per_period, metric, use_prev_spend are ALL intentionally
  # omitted — they should resolve to their schema defaults.
}
`, budgetStartPeriod(), i, testAttribution(), testUser(), testUser())
}

func testAccBudgetMinimalOmitted(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "omitted_test" {
  name          = "test-omitted-%d"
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
  # description, growth_per_period, metric, public are intentionally omitted
}
`, budgetStartPeriod(), i, testAttribution(), testUser(), testUser())
}

// TestAccBudget_UpdateOmittedField tests updating from a budget with all fields
// set to one where some Optional+Computed fields are omitted, verifying no drift.
func TestAccBudget_UpdateOmittedField(t *testing.T) {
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
			// Step 1: Create with explicit description and growth_per_period
			{
				Config: testAccBudgetWithOptionalFields(n),
			},
			// Step 2: Update to omit description and growth_per_period
			{
				Config: testAccBudgetWithoutOptionalFields(n),
			},
			// Step 3: Drift check
			{
				Config: testAccBudgetWithoutOptionalFields(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetWithOptionalFields(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name              = "test-optional-%d"
  amount            = 100
  currency          = "USD"
  time_interval     = "month"
  type              = "recurring"
  start_period      = local.start_period
  use_prev_spend    = false
  description       = "A test budget with optional fields"
  growth_per_period = 0
  metric            = "cost"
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
    { "percentage" : 80 }
  ]
  recipients = ["%s"]
}
`, budgetStartPeriod(), i, testAttribution(), testUser(), testUser())
}

func testAccBudgetWithoutOptionalFields(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-optional-%d"
  amount        = 200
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
    { "percentage" : 90 }
  ]
  recipients = ["%s"]
  # description, growth_per_period, metric are intentionally omitted
}
`, budgetStartPeriod(), i, testAttribution(), testUser(), testUser())
}
