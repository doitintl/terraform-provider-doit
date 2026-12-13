package provider_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccBudget(t *testing.T) {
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
			// Test Budget (Recurring)
			{
				Config: testAccBudget(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_budget.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-min-%d", n))),
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("type"),
						knownvalue.StringExact("recurring")),
				},
			},
			// Drift detection: re-apply same config, expect no changes.
			{
				Config: testAccBudget(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Test Budget Update (In-place)
			{
				Config: testAccBudgetUpdate(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_budget.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("amount"),
						knownvalue.Float64Exact(150)),
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("name"),
						knownvalue.StringExact(fmt.Sprintf("test-min-updated-%d", n))),
				},
			},
			// Test Fixed Budget
			{
				Config: testAccBudgetFixed(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("type"),
						knownvalue.StringExact("fixed")),
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("end_period"),
						knownvalue.NotNull()),
				},
			},
			// Test Full Budget (Recurring)
			{
				Config: testAccBudgetFull(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccBudget_UnknownEndPeriod is the plan-only regression for issue #340.
// A fixed budget may take end_period from another resource, so the validator
// must defer the conditional requirement until that value is known.
func TestAccBudget_UnknownEndPeriod(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "terraform_data" "end_period" {
  input = %d
}

resource "doit_budget" "this" {
  name         = "test-unknown-end-period-%d"
  currency     = "USD"
  amount       = 500
  type         = "fixed"
  start_period = %d
  end_period   = terraform_data.end_period.output
  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
      mode   = "is"
      values = [%q]
    }
  ]
}
`, legacyBudgetStartPeriod+(30*24*60*60*1000), n, legacyBudgetStartPeriod, testAttribution()),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// These plans exercise validation through Terraform, including values that
// become known only after a dependency is applied. None of the steps call the API.
func TestAccBudget_PeriodValidation(t *testing.T) {
	cases := []struct {
		name        string
		budgetType  string
		periodLines string
		dependency  string
		wantError   string
	}{
		{"invalid interval", "recurring", "time_interval = \"monthly\"\nstart_period = 1759276800000", "", "Invalid Budget Time Interval"},
		{"missing start", "recurring", "time_interval = \"month\"", "", `The argument "start_period" is required`},
		{"missing recurring interval", "recurring", "start_period = 1759276800000", "", "Missing Required Attribute"},
		{"fixed other interval", "fixed", "start_period = 1759276800000\nend_period = 1761955200000\ntime_interval = \"week\"", "", "Invalid Budget Time Interval"},
		{"fixed omitted interval", "fixed", "start_period = 1759276800000\nend_period = 1761955200000", "", ""},
		{"unknown start", "recurring", "time_interval = \"month\"\nstart_period = terraform_data.period.output", "resource \"terraform_data\" \"period\" { input = 1759276800000 }", ""},
		{"unknown interval", "recurring", "start_period = 1759276800000\ntime_interval = terraform_data.period.output", "resource \"terraform_data\" \"period\" { input = \"month\" }", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			step := resource.TestStep{
				Config: fmt.Sprintf(`
%s
resource "doit_budget" "this" {
  name = "test-budget-period-validation"
  currency = "USD"
  amount = 100
  type = %q
  %s
  scopes = [{
    id = "allocation_rule"
    type = "allocation_rule"
    mode = "is"
    values = [%q]
  }]
}
`, tc.dependency, tc.budgetType, tc.periodLines, testAttribution()),
				PlanOnly: true,
			}
			if tc.wantError == "" {
				step.ExpectNonEmptyPlan = true
			} else {
				step.ExpectError = regexp.MustCompile(tc.wantError)
			}
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps:                    []resource.TestStep{step},
			})
		})
	}
}

// legacyBudgetStartPeriod is the epoch-millisecond form of the timestamp
// budgetStartPeriod renders in HCL, for callers that build a request body
// directly rather than through Terraform.
const legacyBudgetStartPeriod = 1759276800000

// budgetRequiredAttrs are the attributes the create schema marks required.
// Each maps to the config line that sets it, so a case can drop exactly one.
var budgetRequiredAttrs = []struct{ name, line string }{
	{"name", `name = "test-budget-required"`},
	{"currency", `currency = "USD"`},
	{"type", `type = "fixed"`},
	{"start_period", `start_period = 1759276800000`},
}

// budgetRequiredScopesBlock is the scopes attribute shared by the plan-only
// validation configs below.
func budgetRequiredScopesBlock() string {
	return fmt.Sprintf(`scopes = [{
    id = "allocation_rule"
    type = "allocation_rule"
    mode = "is"
    values = [%q]
  }]`, testAttribution())
}

// TestAccBudget_MissingRequiredAttributes verifies that each attribute required
// by the create schema is rejected at validate time when omitted. None of the
// steps call the API.
func TestAccBudget_MissingRequiredAttributes(t *testing.T) {
	type tc struct{ omit, wantError string }
	cases := []tc{{"scopes", `The argument "scopes" is required`}}
	for _, a := range budgetRequiredAttrs {
		cases = append(cases, tc{a.name, fmt.Sprintf(`The argument %q is required`, a.name)})
	}
	for _, c := range cases {
		t.Run(c.omit, func(t *testing.T) {
			var lines []string
			for _, a := range budgetRequiredAttrs {
				if a.name != c.omit {
					lines = append(lines, a.line)
				}
			}
			if c.omit != "scopes" {
				lines = append(lines, budgetRequiredScopesBlock())
			}
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps: []resource.TestStep{{
					Config:      fmt.Sprintf("resource \"doit_budget\" \"this\" {\n  amount = 100\n  end_period = 1761955200000\n  %s\n}\n", strings.Join(lines, "\n  ")),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(c.wantError),
				}},
			})
		})
	}
}

// TestAccBudget_InvalidRequiredValues verifies the length constraints the create
// schema puts on name and scopes.
func TestAccBudget_InvalidRequiredValues(t *testing.T) {
	cases := []struct{ name, config, wantError string }{
		{
			"empty name",
			fmt.Sprintf(`resource "doit_budget" "this" {
  name = ""
  amount = 100
  currency = "USD"
  type = "fixed"
  start_period = 1759276800000
  end_period = 1761955200000
  %s
}`, budgetRequiredScopesBlock()),
			`must be at least 1`,
		},
		{
			"empty scopes",
			`resource "doit_budget" "this" {
  name = "test-budget-empty-scopes"
  amount = 100
  currency = "USD"
  type = "fixed"
  start_period = 1759276800000
  end_period = 1761955200000
  scopes = []
}`,
			`must contain at least 1 elements`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps: []resource.TestStep{{
					Config:      c.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(c.wantError),
				}},
			})
		})
	}
}

// TestAccBudget_UnknownRequiredAttributes verifies that name and scopes computed
// from another resource are deferred to apply rather than rejected at plan time.
func TestAccBudget_UnknownRequiredAttributes(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "terraform_data" "deferred" {
  input = {
    name   = "test-budget-unknown-required"
    scopes = [{
      id     = "allocation_rule"
      type   = "allocation_rule"
      mode   = "is"
      values = [%q]
    }]
  }
}

resource "doit_budget" "this" {
  name         = terraform_data.deferred.output.name
  amount       = 100
  currency     = "USD"
  type         = "fixed"
  start_period = 1759276800000
  end_period   = 1761955200000
  scopes       = terraform_data.deferred.output.scopes
}
`, testAttribution()),
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
		}},
	})
}

func testAccBudget(i int) string {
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

func testAccBudgetUpdate(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-min-updated-%d"
  amount        = 150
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
    { percentage = 50 },
    { percentage = 80 }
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

func testAccBudgetFixed(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-fixed-%d"
  currency      = "USD"
  amount        = 500
  type          = "fixed"
  start_period  = local.start_period
  end_period    = local.start_period + (30 * 24 * 60 * 60 * 1000) # 30 days later
  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
      mode   = "is"
      values = ["%s"]
    }
  ]
}
`, budgetStartPeriod(), i, testAttribution())
}

func testAccBudgetFull(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name = "test-full-%d"
  description = "test full budget"
  alerts = [
    {
      percentage = 50
    },
    {
      percentage = 85,
    },
    {
      percentage = 100,
    }
  ]
  recipients = [
    "%s"
  ]
  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    },
  ]
  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
      mode   = "is"
      values = ["%s"]
    }
  ]
  amount            = 1000
  currency          = "EUR"
  growth_per_period = 5
  time_interval     = "quarter"
  type              = "recurring"
  use_prev_spend    = false
  start_period      = local.start_period
  public            = "viewer"
}
`, budgetStartPeriod(), i, testUser(), testUser(), testAttribution())
}

func TestAccBudget_Import(t *testing.T) {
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
				Config: testAccBudget(n),
			},
			{
				ResourceName:      "doit_budget.this",
				ImportState:       true,
				ImportStateVerify: true,
				// Import has no prior state; the scope type and id are read in
				// the current spelling ("allocation_rule"), whichever spelling
				// the API returns, so they match the configuration exactly.
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    "doit_budget.this",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// TestAccBudget_ImportWithoutAlerts imports a budget created without alerts.
// It reads back alerts = [], which the generated configuration contains and
// the alerts validator must accept (#482).
func TestAccBudget_ImportWithoutAlerts(t *testing.T) {
	name := fmt.Sprintf("test-import-no-alerts-%d", acctest.RandInt())
	config := testAccBudgetLifecycleConfig(name, "  amount = 100")

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders:        budgetTimeProvider(),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("alerts"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			{
				ResourceName:      "doit_budget.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:    "doit_budget.this",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

func TestAccBudget_Scopes(t *testing.T) {
	n := acctest.RandInt()

	// Verify omitted scope booleans resolve correctly from API response.
	// These booleans are Optional+Computed and arrive as Unknown when the user
	// omits them. The overlay resolves them from apiResp.Scopes[i].
	scopeBoolChecks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(
			"doit_budget.this",
			tfjsonpath.New("scopes").AtSliceIndex(0).AtMapKey("inverse"),
			knownvalue.Bool(false)),
		statecheck.ExpectKnownValue(
			"doit_budget.this",
			tfjsonpath.New("scopes").AtSliceIndex(0).AtMapKey("include_null"),
			knownvalue.Bool(false)),
		statecheck.ExpectKnownValue(
			"doit_budget.this",
			tfjsonpath.New("scopes").AtSliceIndex(0).AtMapKey("case_insensitive"),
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
			{
				Config: testAccBudgetScopes(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: append([]statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type":   knownvalue.StringExact("fixed"),
								"id":     knownvalue.StringExact("cloud_provider"),
								"mode":   knownvalue.StringExact("is"),
								"values": knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("amazon-web-services")}),
							}),
						},
						),
					),
				}, scopeBoolChecks...),
			},
			// Drift detection: re-apply same config, expect no changes.
			// Verifies overlay and Read path agree on boolean resolution.
			{
				Config: testAccBudgetScopes(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: scopeBoolChecks,
			},
		},
	})
}

func testAccBudgetScopes(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-scopes-%d"
  amount        = 100
  currency      = "EUR"
  time_interval = "month"
  scopes = [
    {
      type   = "fixed"
      id     = "cloud_provider"
      mode   = "is"
      values = ["amazon-web-services"]
    }
  ]
  alerts = [
    { percentage = 50 },
    { percentage = 80 },
    { percentage = 100 }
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
`, budgetStartPeriod(), i, testUser())
}

func TestAccBudget_Attributes_Coverage(t *testing.T) {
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
				Config: testAccBudgetAttributesCoverage(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("seasonal_amounts"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.Float64Exact(100),
							knownvalue.Float64Exact(100),
							knownvalue.Float64Exact(100),
							knownvalue.Float64Exact(100),
						})),
					statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("amount"), knownvalue.Null()),
					statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("current_period_amount"), knownvalue.Float64Exact(100)),
					statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("allow_growth"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("rollover"), knownvalue.Null()),
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("metric"),
						knownvalue.StringExact("cost")),
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"inverse": knownvalue.Bool(true),
							}),
						})),
				},
			},
			// Verify no drift on re-apply
			{
				Config: testAccBudgetAttributesCoverage(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Test metric = "amortized_cost" to verify API round-trip
			{
				Config: testAccBudgetAttributesCoverageAmortizedCost(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("metric"),
						knownvalue.StringExact("amortized_cost")),
				},
			},
			// Verify no drift on re-apply with amortized_cost
			{
				Config: testAccBudgetAttributesCoverageAmortizedCost(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetAttributesCoverage(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name             = "test-attributes-%d"
  currency         = "EUR"
  time_interval    = "quarter"
  type             = "recurring"
  start_period     = local.start_period

  # Covered: seasonal_amounts. A seasonal budget has no amount: the API
  # rejects one and current_period_amount holds the current quarter's value.
  seasonal_amounts = [100, 100, 100, 100]

  # Covered: metric explicitly
  metric           = "cost"

  # Covered: scopes with inverse
  scopes = [
    {
      type    = "fixed"
      id      = "cloud_provider"
      mode    = "is"
      values  = ["google-cloud-platform"]
      inverse = true
    }
  ]

  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    },
  ]
}
`, budgetStartPeriod(), i, testUser())
}

func testAccBudgetAttributesCoverageAmortizedCost(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name             = "test-attributes-%d"
  currency         = "EUR"
  time_interval    = "quarter"
  type             = "recurring"
  start_period     = local.start_period

  # Covered: seasonal_amounts. A seasonal budget has no amount: the API
  # rejects one and current_period_amount holds the current quarter's value.
  seasonal_amounts = [100, 100, 100, 100]

  # Covered: metric with amortized_cost value
  metric           = "amortized_cost"

  # Covered: scopes with inverse
  scopes = [
    {
      type    = "fixed"
      id      = "cloud_provider"
      mode    = "is"
      values  = ["google-cloud-platform"]
      inverse = true
    }
  ]

  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    },
  ]
}
`, budgetStartPeriod(), i, testUser())
}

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

// TestAccBudget_Disappears verifies that Terraform correctly handles
// resources that are deleted outside of Terraform (externally deleted).
// This tests the Read method's 404 handling and RemoveResource call.
func TestAccBudget_Disappears(t *testing.T) {
	n := acctest.RandInt()
	var resourceId string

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
			// Step 1: Create the resource
			{
				Config: testAccBudget(n),
				Check: resource.ComposeTestCheckFunc(
					// Capture the resource ID for later deletion
					resource.TestCheckResourceAttrWith("doit_budget.this", "id", func(value string) error {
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
					resp, err := client.DeleteBudgetWithResponse(t.Context(), resourceId)
					if err != nil {
						t.Fatalf("Failed to delete budget via API: %v", err)
					}
					// 200 or 204 = success, 404 = already deleted (both are OK)
					if resp.StatusCode() != 200 && resp.StatusCode() != 204 && resp.StatusCode() != 404 {
						t.Fatalf("Unexpected status code when deleting budget: %d, body: %s",
							resp.StatusCode(), string(resp.Body))
					}
				},
				Config:             testAccBudget(n),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true, // Should detect deletion and plan to recreate
			},
		},
	})
}

// TestAccBudget_ListAttributes_Collaborators tests all three scenarios for collaborators:
// 1. Explicit collaborator with owner role
// 2. Empty list (validator blocks)
// 3. Omitted (API adds creator as owner).
func TestAccBudget_ListAttributes_Collaborators(t *testing.T) {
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
			// Test 1: Empty collaborators = [] blocked by validator
			{
				Config:      testAccBudgetWithEmptyCollaborators(n),
				ExpectError: regexp.MustCompile(`Exactly One Owner Required`),
			},
			// Test 2: Explicit collaborator with owner role
			{
				Config: testAccBudgetWithExplicitCollaborator(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("collaborators"),
						knownvalue.ListSizeExact(1)),
				},
			},
			// Test 3: Omitted collaborators - the API assigns the creator as owner
			{
				Config: testAccBudgetNoCollaborators(n + 1),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("collaborators"),
						knownvalue.ListSizeExact(1)),
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("collaborators").AtSliceIndex(0).AtMapKey("role"),
						knownvalue.StringExact("owner")),
				},
			},
			// Drift check: the API-assigned owner must not produce a diff.
			{
				Config: testAccBudgetNoCollaborators(n + 1),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// budgetOwnerEmailPath is the state path of the first collaborator's email.
var budgetOwnerEmailPath = tfjsonpath.New("collaborators").AtSliceIndex(0).AtMapKey("email")

// TestAccBudget_OmittedCollaborators verifies that omitting collaborators, which
// makes the API assign the creator as owner, is stable across create, refresh
// and update: the API-populated owner never produces a diff and is never
// re-sent or cleared.
func TestAccBudget_OmittedCollaborators(t *testing.T) {
	n := acctest.RandInt()
	sameOwner := statecheck.CompareValue(compare.ValuesSame())

	ownerChecks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("collaborators"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("collaborators").AtSliceIndex(0).AtMapKey("role"), knownvalue.StringExact("owner")),
		statecheck.ExpectKnownValue("doit_budget.this", budgetOwnerEmailPath, knownvalue.NotNull()),
	}

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {
				Source:            "hashicorp/time",
				VersionConstraint: "~> 0.13.1",
			},
		},
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Create with collaborators omitted.
			{
				Config: testAccBudgetOmittedCollaborators(n, "initial"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_budget.this", plancheck.ResourceActionCreate),
					},
				},
				ConfigStateChecks: append([]statecheck.StateCheck{
					sameOwner.AddStateValue("doit_budget.this", budgetOwnerEmailPath),
				}, ownerChecks...),
			},
			// Drift check after refresh.
			{
				Config: testAccBudgetOmittedCollaborators(n, "initial"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Update an unrelated field; the owner is carried forward unchanged.
			{
				Config: testAccBudgetOmittedCollaborators(n, "updated"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_budget.this", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: append([]statecheck.StateCheck{
					sameOwner.AddStateValue("doit_budget.this", budgetOwnerEmailPath),
				}, ownerChecks...),
			},
			// Drift check after the update.
			{
				Config: testAccBudgetOmittedCollaborators(n, "updated"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccBudget_OmittedCollaborators_Import verifies a budget with an
// API-assigned owner imports cleanly and converges with the omitted config.
func TestAccBudget_OmittedCollaborators_Import(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {
				Source:            "hashicorp/time",
				VersionConstraint: "~> 0.13.1",
			},
		},
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccBudgetOmittedCollaborators(n, "import"),
			},
			{
				ResourceName:      "doit_budget.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccBudgetOmittedCollaborators(n, "import"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccBudget_ExplicitToOmittedCollaborators verifies that removing the
// collaborators attribute after setting it keeps the existing owner (not
// clearable: no plan change, no update).
func TestAccBudget_ExplicitToOmittedCollaborators(t *testing.T) {
	n := acctest.RandInt()
	sameOwner := statecheck.CompareValue(compare.ValuesSame())

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {
				Source:            "hashicorp/time",
				VersionConstraint: "~> 0.13.1",
			},
		},
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccBudgetCollaboratorsBlock(n, "transition", fmt.Sprintf(`collaborators = [{ email = %q, role = "owner" }]`, testUser())),
				ConfigStateChecks: []statecheck.StateCheck{
					sameOwner.AddStateValue("doit_budget.this", budgetOwnerEmailPath),
					statecheck.ExpectKnownValue("doit_budget.this", budgetOwnerEmailPath, knownvalue.StringExact(testUser())),
				},
			},
			{
				Config: testAccBudgetOmittedCollaborators(n, "transition"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					sameOwner.AddStateValue("doit_budget.this", budgetOwnerEmailPath),
				},
			},
		},
	})
}

// TestAccBudget_CollaboratorsWithoutOwner verifies the provider rejects, at plan
// time, configured collaborators lists that do not contain exactly one owner,
// and that a rejected update leaves the budget untouched. These configs are not
// applied on purpose: the API would accept them (appending the creator as owner,
// or keeping several owners), which the provider could not reconcile with the
// configured list. The "exactly one owner" rule is the provider's, not the API's.
func TestAccBudget_CollaboratorsWithoutOwner(t *testing.T) {
	n := acctest.RandInt()
	user := testUser()
	validOwner := fmt.Sprintf(`collaborators = [{ email = %q, role = "owner" }]`, user)
	viewerOnly := fmt.Sprintf(`collaborators = [{ email = %q, role = "viewer" }]`, user)
	viewerAndEditor := fmt.Sprintf(`collaborators = [
    { email = %q, role = "viewer" },
    { email = "second-%d@example.com", role = "editor" },
  ]`, user, n)
	twoOwners := fmt.Sprintf(`collaborators = [
    { email = %q, role = "owner" },
    { email = "second-%d@example.com", role = "owner" },
  ]`, user, n)
	noOwner := regexp.MustCompile(`Exactly One Owner Required`)

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {
				Source:            "hashicorp/time",
				VersionConstraint: "~> 0.13.1",
			},
		},
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccBudgetCollaboratorsBlock(n, "no-owner", viewerOnly),
				ExpectError: regexp.MustCompile(`Found 0 owners`),
			},
			{
				Config:      testAccBudgetCollaboratorsBlock(n, "no-owner", viewerAndEditor),
				ExpectError: regexp.MustCompile(`Found 0 owners`),
			},
			{
				Config:      testAccBudgetCollaboratorsBlock(n, "two-owners", twoOwners),
				ExpectError: noOwner,
			},
			// Valid create, then a rejected update, then the valid config again.
			{
				Config: testAccBudgetCollaboratorsBlock(n, "valid", validOwner),
			},
			{
				Config:      testAccBudgetCollaboratorsBlock(n, "valid", viewerOnly),
				ExpectError: noOwner,
			},
			{
				Config: testAccBudgetCollaboratorsBlock(n, "valid", validOwner),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccBudget_APIAppendsOwnerToEmptyCollaborators pins the API behavior that
// budgetCollaboratorsOwnerValidator exists for: a request whose collaborators
// contain no owner is not rejected, the API appends the creator as owner. The
// provider cannot reconcile that with a configured list, so it rejects such
// configs at plan time. If this test fails, the API changed and the validator
// (and its documentation) should be revisited.
func TestAccBudget_APIAppendsOwnerToEmptyCollaborators(t *testing.T) {
	requireAccEnv(t)
	testAccPreCheckFunc(t)()

	client := getAPIClient(t)
	ctx := t.Context()

	body := fmt.Sprintf(`{
  "name": "test-api-empty-collab-%d",
  "amount": 100,
  "currency": "USD",
  "timeInterval": "month",
  "type": "recurring",
  "startPeriod": %d,
  "scopes": [{"type": "attribution", "id": "attribution", "mode": "is", "values": [%q]}],
  "collaborators": []
}`, acctest.RandInt(), legacyBudgetStartPeriod, testAttribution())

	resp, err := client.CreateBudgetWithBodyWithResponse(ctx, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("creating budget: %v", err)
	}
	if resp.StatusCode() != http.StatusCreated {
		t.Fatalf("creating budget with collaborators = []: status %d: %s", resp.StatusCode(), resp.Body)
	}

	var created struct {
		ID            string `json:"id"`
		Collaborators []struct {
			Email string `json:"email"`
			Role  string `json:"role"`
		} `json:"collaborators"`
	}
	if err = json.Unmarshal(resp.Body, &created); err != nil {
		t.Fatalf("decoding created budget: %v", err)
	}
	t.Cleanup(func() {
		if created.ID == "" {
			return
		}
		// The generated client reports 4xx/5xx as a response, not an error, so
		// check the status the way the resource's Delete does.
		del, delErr := client.DeleteBudgetWithResponse(context.WithoutCancel(ctx), created.ID)
		if delErr != nil {
			t.Errorf("deleting budget %s: %v", created.ID, delErr)
			return
		}
		if code := del.StatusCode(); code != http.StatusOK && code != http.StatusNoContent && code != http.StatusNotFound {
			t.Errorf("deleting budget %s: status %d: %s", created.ID, code, del.Body)
		}
	})

	// Pin that the *creator* is the appended owner, not just any owner.
	me, err := client.ValidateWithResponse(ctx)
	if err != nil {
		t.Fatalf("reading current user: %v", err)
	}
	if me.JSON200 == nil || me.JSON200.Email == nil {
		t.Fatalf("reading current user: status %d: %s", me.StatusCode(), me.Body)
	}

	if len(created.Collaborators) != 1 || created.Collaborators[0].Role != "owner" ||
		!strings.EqualFold(created.Collaborators[0].Email, *me.JSON200.Email) {
		t.Fatalf("expected the API to append the creator (%s) as the only owner, got %+v", *me.JSON200.Email, created.Collaborators)
	}
}

func testAccBudgetOmittedCollaborators(i int, description string) string {
	return testAccBudgetCollaboratorsBlock(i, description, "")
}

// testAccBudgetCollaboratorsBlock renders a minimal budget; collaborators is an
// HCL snippet (empty to omit the attribute).
func testAccBudgetCollaboratorsBlock(i int, description, collaborators string) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-collab-%d"
  description   = %q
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
  %s
}
`, budgetStartPeriod(), i, description, testAttribution(), collaborators)
}

// TestAccBudget_ListAttributes_AlertsAndRecipients tests all three scenarios for alerts and recipients.
func TestAccBudget_ListAttributes_AlertsAndRecipients(t *testing.T) {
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
			// Test 1: Explicit alerts and recipients
			{
				Config: testAccBudgetWithExplicitAlertsAndRecipients(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("alerts"),
						knownvalue.ListSizeExact(2)),
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("recipients"),
						knownvalue.ListSizeExact(1)),
				},
			},
			// Test 2: Empty alerts=[] and recipients=[]
			// recipients=[] is blocked by its validator (the API requires a recipient);
			// alerts=[] is valid.
			{
				Config:      testAccBudgetWithEmptyAlertsAndRecipients(n + 1),
				ExpectError: regexp.MustCompile(`Invalid Alerts Configuration|Invalid Recipients Configuration|cannot be empty`),
			},
			// Test 3: Omitted alerts and recipients - API behavior
			// NOTE: When omitted, alerts read back as [], and the API adds creator as default recipient
			{
				Config: testAccBudgetNoAlertsOrRecipients(n + 2),
				ConfigStateChecks: []statecheck.StateCheck{
					// Omitted alerts read back as an empty list
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("alerts"),
						knownvalue.NotNull()),
					// API adds creator as default recipient
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("recipients"),
						knownvalue.ListSizeExact(1)),
				},
			},
		},
	})
}

func testAccBudgetWithEmptyCollaborators(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-empty-collab-%d"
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
  collaborators = []
}
`, budgetStartPeriod(), i, testAttribution())
}

func testAccBudgetWithExplicitCollaborator(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-explicit-collab-%d"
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
      email = "%s"
      role  = "owner"
    }
  ]
}
`, budgetStartPeriod(), i, testAttribution(), testUser())
}

func testAccBudgetNoCollaborators(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-no-collab-%d"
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
}
`, budgetStartPeriod(), i, testAttribution())
}

func testAccBudgetWithExplicitAlertsAndRecipients(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-explicit-alerts-%d"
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
      email = "%s"
      role  = "owner"
    }
  ]
  alerts = [
    { percentage = 50 },
    { percentage = 100 }
  ]
  recipients = ["%s"]
}
`, budgetStartPeriod(), i, testAttribution(), testUser(), testUser())
}

func testAccBudgetWithEmptyAlertsAndRecipients(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-empty-alerts-%d"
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
      email = "%s"
      role  = "owner"
    }
  ]
  alerts     = []
  recipients = []
}
`, budgetStartPeriod(), i, testAttribution(), testUser())
}

func testAccBudgetNoAlertsOrRecipients(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-no-alerts-%d"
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
      email = "%s"
      role  = "owner"
    }
  ]
  # alerts and recipients omitted - API computes defaults
}
`, budgetStartPeriod(), i, testAttribution(), testUser())
}

// TestAccBudget_ScopesAliasTypes tests that using the "allocation_rule" alias type
// (for "attribution") in budget scopes round-trips correctly without causing drift.
// The API returns the canonical "attribution" name, but the normalizer preserves
// the user's "allocation_rule" choice in state.
func TestAccBudget_ScopesAliasTypes(t *testing.T) {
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
				Config: testAccBudgetScopesAliasTypes(n),
				ConfigStateChecks: []statecheck.StateCheck{
					// Verify alias type and id are preserved in state
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type": knownvalue.StringExact("allocation_rule"),
								"id":   knownvalue.StringExact("allocation_rule"),
								"mode": knownvalue.StringExact("is"),
							}),
						}),
					),
				},
			},
			// Verify no drift on re-apply - critical test for alias normalization
			{
				Config: testAccBudgetScopesAliasTypes(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetScopesAliasTypes(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-alias-scopes-%d"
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
    { percentage = 50 },
    { percentage = 80 },
    { percentage = 100 }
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

// TestAccBudget_IncludeNull tests that the include_null property on budget scopes
// round-trips correctly without causing drift.
func TestAccBudget_IncludeNull(t *testing.T) {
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
				Config: testAccBudgetWithIncludeNull(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("scopes"),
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
				Config: testAccBudgetWithIncludeNull(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetWithIncludeNull(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-include-null-%d"
  amount        = 100
  currency      = "EUR"
  time_interval = "month"
  scopes = [
    {
      type         = "fixed"
      id           = "service_description"
      mode         = "is"
      include_null = true
      values       = ["Compute Engine"]
    }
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
`, budgetStartPeriod(), i, testUser())
}

// TestAccBudget_CaseInsensitive tests that the case_insensitive property on budget scopes
// round-trips correctly without causing drift. Uses mode="contains" with a lowercase
// value to exercise the case-insensitive matching path.
func TestAccBudget_CaseInsensitive(t *testing.T) {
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
				Config: testAccBudgetWithCaseInsensitive(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("scopes"),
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
				Config: testAccBudgetWithCaseInsensitive(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetWithCaseInsensitive(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-case-insensitive-%d"
  amount        = 100
  currency      = "EUR"
  time_interval = "month"
  scopes = [
    {
      type             = "fixed"
      id               = "cloud_provider"
      mode             = "contains"
      case_insensitive = true
      values           = ["aws"]
    }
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
`, budgetStartPeriod(), i, testUser())
}

// TestAccBudget_ScopeIncludeNull tests that a scope with include_null = true
// and a real value round-trips correctly without drift.
// This is the budget equivalent of TestAccReport_IncludeNull.
// It exercises the state-first includeNullVal logic: the API may not reliably
// echo include_null back, so the provider must preserve the user's value.
func TestAccBudget_ScopeIncludeNull(t *testing.T) {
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
				Config: testAccBudgetScopeIncludeNull(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("scopes"),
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
				Config: testAccBudgetScopeIncludeNull(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetScopeIncludeNull(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-scope-include-null-%d"
  amount        = 100
  currency      = "EUR"
  time_interval = "month"
  scopes = [
    {
      type         = "fixed"
      id           = "service_description"
      mode         = "is"
      include_null = true
      values       = ["Compute Engine"]
    }
  ]
  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    },
  ]
  type         = "recurring"
  start_period = local.start_period
}
`, budgetStartPeriod(), i, testUser())
}

// TestAccBudget_ScopeWithNAValue tests that a scope configured with the legacy
// NullFallback sentinel value (e.g. "[Service N/A]") round-trips correctly —
// i.e. after apply the state still contains "[Service N/A]" and no drift is
// reported on a subsequent plan.
//
// This is the budget equivalent of TestAccReport_FilterValuesNAStripped.
//
// budget.go now has the same sentinel-restoration logic that report.go has
// (isNAFallback + populateState restoration), so this test is expected to pass
// and serves as a regression guard for that behavior.
//
// The failure mode (if the restoration logic regresses) is
// "Provider produced inconsistent result after apply": the provider sends
// "[Service N/A]" → the API strips it and sets include_null=true → on read the
// provider gets back include_null=true + values=[] → state becomes values=[],
// which mismatches the configured "[Service N/A]".
// See: https://doitintl.atlassian.net/browse/CMP-38116
func TestAccBudget_ScopeWithNAValue(t *testing.T) {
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
			// Step 1: Create with "[Service N/A]". The API strips this sentinel
			// and returns values=[] + include_null=true. The provider must
			// restore the sentinel in state so it matches the plan exactly.
			{
				Config: testAccBudgetWithNAValue(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"type": knownvalue.StringExact("fixed"),
								"id":   knownvalue.StringExact("service_description"),
								"mode": knownvalue.StringExact("is"),
								// The sentinel must be present — not stripped.
								"values": knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("[Service N/A]")}),
							}),
						}),
					),
				},
			},
			// Step 2: Verify no drift on re-apply — critical regression guard.
			{
				Config: testAccBudgetWithNAValue(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetWithNAValue(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-scope-na-value-%d"
  amount        = 100
  currency      = "EUR"
  time_interval = "month"
  scopes = [
    {
      type   = "fixed"
      id     = "service_description"
      mode   = "is"
      values = ["[Service N/A]"]
    }
  ]
  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    },
  ]
  type         = "recurring"
  start_period = local.start_period
}
`, budgetStartPeriod(), i, testUser())
}

// TestAccBudget_ScopeWithMixedNAValue verifies that a scope containing BOTH a real
// value AND a legacy "[... N/A]" sentinel (e.g. values = ["Compute Engine", "[Service N/A]"])
// round-trips without drift after the sentinel-restoration fix in this PR.
//
// The API strips the sentinel and returns values=["Compute Engine"] + include_null=true.
// mergeSentinelValues (called from budget.go's populateState) detects the discrepancy
// and restores the sentinel in-place, so state continues to match configuration.
// This test is the budget equivalent of TestAccReport_FilterValuesMixedWithNA and
// serves as a regression guard.
// See: https://doitintl.atlassian.net/browse/CMP-38116
func TestAccBudget_ScopeWithMixedNAValue(t *testing.T) {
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
			// Step 1: Create with both a real value and a sentinel.
			// The provider must restore the sentinel after the API strips it,
			// so state contains both values as configured.
			{
				Config: testAccBudgetWithMixedNAValue(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("scopes"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"id":   knownvalue.StringExact("service_description"),
								"mode": knownvalue.StringExact("is"),
								// Both the real value and the sentinel must be present.
								"values": knownvalue.ListExact([]knownvalue.Check{
									knownvalue.StringExact("Compute Engine"),
									knownvalue.StringExact("[Service N/A]"),
								}),
							}),
						}),
					),
				},
			},
			// Step 2: No drift on re-apply.
			{
				Config: testAccBudgetWithMixedNAValue(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetWithMixedNAValue(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-scope-mixed-na-%d"
  amount        = 100
  currency      = "EUR"
  time_interval = "month"
  scopes = [
    {
      type   = "fixed"
      id     = "service_description"
      mode   = "is"
      values = ["Compute Engine", "[Service N/A]"]
    }
  ]
  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    },
  ]
  type         = "recurring"
  start_period = local.start_period
}
`, budgetStartPeriod(), i, testUser())
}

// TestAccBudget_IncludeNullOnlyNoValues tests that a scope with include_null = true
// and NO values is accepted by the API and round-trips without drift.
//
// PR #51575 (fix(analytics): allow include_null and empty values public-api) is
// deployed and the budget API accepts this configuration. This test verifies the
// full round-trip: the provider sends include_null=true with an empty values list,
// the API stores it, and the provider reads it back without drift.
//
// If this test fails with a provider inconsistency error, check that budget.go
// correctly maps a nil/empty API values list to an empty Terraform list (not null)
// when include_null=true is set in the scope.
func TestAccBudget_IncludeNullOnlyNoValues(t *testing.T) {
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
				Config: testAccBudgetIncludeNullOnlyNoValues(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("scopes"),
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
				Config: testAccBudgetIncludeNullOnlyNoValues(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetIncludeNullOnlyNoValues(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-budget-include-null-only-%d"
  amount        = 100
  currency      = "EUR"
  time_interval = "month"
  scopes = [
    {
      type         = "fixed"
      id           = "service_description"
      mode         = "is"
      include_null = true
      values       = []
    }
  ]
  collaborators = [
    {
      "email" : "%s",
      "role" : "owner"
    },
  ]
  type         = "recurring"
  start_period = local.start_period
}
`, budgetStartPeriod(), i, testUser())
}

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

// TestAccBudget_UsePrevSpend tests use_prev_spend = true where the API computes
// the amount from previous spend. Verifies the overlay correctly preserves the
// user's use_prev_spend = true and doesn't drift on the API-computed amount.
func TestAccBudget_UsePrevSpend(t *testing.T) {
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
			// Create with use_prev_spend = true
			{
				Config: testAccBudgetUsePrevSpend(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("use_prev_spend"),
						knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("current_period_amount"),
						knownvalue.NotNull()),
				},
			},
			// Drift check
			{
				Config: testAccBudgetUsePrevSpend(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetUsePrevSpend(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name           = "test-prevspend-%d"
  currency       = "USD"
  time_interval  = "month"
  type           = "recurring"
  start_period   = local.start_period
  use_prev_spend = true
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

// TestAccBudget_FixedToRecurring tests converting a fixed budget to recurring.
// The end_period field goes from set→omitted, and the overlay must correctly
// handle this transition without drift.
func TestAccBudget_FixedToRecurring(t *testing.T) {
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
			// Step 1: Create as fixed budget
			{
				Config: testAccBudgetFixedForConversion(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("type"),
						knownvalue.StringExact("fixed")),
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("end_period"),
						knownvalue.NotNull()),
				},
			},
			// Step 2: Convert to recurring (end_period disappears)
			{
				Config: testAccBudgetRecurringFromFixed(n),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("type"),
						knownvalue.StringExact("recurring")),
				},
			},
			// Step 3: Drift check
			{
				Config: testAccBudgetRecurringFromFixed(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetFixedForConversion(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name         = "test-fix2rec-%d"
  amount       = 500
  currency     = "USD"
  type         = "fixed"
  start_period = local.start_period
  end_period   = local.start_period + (30 * 24 * 60 * 60 * 1000)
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
}
`, budgetStartPeriod(), i, testAttribution(), testUser())
}

func testAccBudgetRecurringFromFixed(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-fix2rec-%d"
  amount        = 500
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
}
`, budgetStartPeriod(), i, testAttribution(), testUser(), testUser())
}

// TestAccBudget_PublicField tests the public sharing access level field.
// Verifies the value is preserved by the overlay and survives Read refresh.
func TestAccBudget_PublicField(t *testing.T) {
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
			// Create with public = "viewer"
			{
				Config: testAccBudgetPublicField(n, "viewer"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("public"),
						knownvalue.StringExact("viewer")),
				},
			},
			// Drift check
			{
				Config: testAccBudgetPublicField(n, "viewer"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Update to public = "editor"
			{
				Config: testAccBudgetPublicField(n, "editor"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("public"),
						knownvalue.StringExact("editor")),
				},
			},
			// Drift check after update
			{
				Config: testAccBudgetPublicField(n, "editor"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetPublicField(i int, public string) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-public-%d"
  amount        = 100
  currency      = "USD"
  time_interval = "month"
  type          = "recurring"
  start_period  = local.start_period
  use_prev_spend = false
  public        = "%s"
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
`, budgetStartPeriod(), i, public, testAttribution(), testUser(), testUser())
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

// TestAccBudget_ClearScopeMode verifies the clearing lifecycle for scopes[*].mode.
// The API returns null when mode is unset, so omitting it from config clears it.
func TestAccBudget_ClearScopeMode(t *testing.T) {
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
			// Step 1: Create with mode explicitly set.
			{
				Config: testAccBudgetWithScopeMode(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_budget.this",
						tfjsonpath.New("scopes"),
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
			// Step 2: Drift check.
			{
				Config: testAccBudgetWithScopeMode(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Clear mode by omitting it from config.
			{
				Config: testAccBudgetWithScopeModeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"doit_budget.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("doit_budget.this", "scopes.0.mode"),
				),
			},
			// Step 4: Drift check — cleared mode should produce no drift.
			{
				Config: testAccBudgetWithScopeModeCleared(n),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func testAccBudgetWithScopeMode(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-clear-mode-%d"
  amount        = 100
  currency      = "USD"
  time_interval = "month"
  type          = "recurring"
  start_period  = local.start_period
  scopes = [
    {
      type   = "fixed"
      id     = "cloud_provider"
      mode   = "contains"
      values = ["amazon"]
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
}
`, budgetStartPeriod(), i, testUser())
}

func testAccBudgetWithScopeModeCleared(i int) string {
	return fmt.Sprintf(`
%s

resource "doit_budget" "this" {
  name          = "test-clear-mode-%d"
  amount        = 100
  currency      = "USD"
  time_interval = "month"
  type          = "recurring"
  start_period  = local.start_period
  scopes = [
    {
      type   = "fixed"
      id     = "cloud_provider"
      values = ["amazon"]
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
}
`, budgetStartPeriod(), i, testUser())
}

// createLegacyScopeBudget POSTs a budget carrying the deprecated `scope` field
// straight to the API, bypassing the provider — which can no longer write that
// field. Returns the new budget's ID.
//
// The API still accepts `scope`, so budgets in this shape exist in the wild and
// the provider has to keep reading and migrating them.
func createLegacyScopeBudget(t *testing.T, name string) string {
	t.Helper()

	client := getAPIClient(t)
	ctx := t.Context()

	body := fmt.Sprintf(`{
  "name": %q,
  "amount": 100,
  "currency": "EUR",
  "timeInterval": "month",
  "type": "recurring",
  "startPeriod": %d,
  "scope": [%q],
  "alerts": [{"percentage": 50}],
  "collaborators": [{"email": %q, "role": "owner"}]
}`, name, legacyBudgetStartPeriod, testAttribution(), testUser())

	resp, err := client.CreateBudgetWithBodyWithResponse(ctx, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("creating legacy-scope budget: %v", err)
	}
	if resp.StatusCode() != http.StatusCreated {
		t.Fatalf("creating legacy-scope budget: status %d: %s", resp.StatusCode(), resp.Body)
	}

	var created struct {
		ID     string   `json:"id"`
		Scope  []string `json:"scope"`
		Scopes []any    `json:"scopes"`
	}
	if err := json.Unmarshal(resp.Body, &created); err != nil {
		t.Fatalf("decoding created budget: %v", err)
	}
	if len(created.Scope) == 0 {
		t.Fatalf("expected the API to store the legacy scope, got none: %s", resp.Body)
	}
	if len(created.Scopes) != 1 {
		t.Fatalf("expected the API to synthesize exactly one scopes entry, got %d: %s", len(created.Scopes), resp.Body)
	}

	return created.ID
}

// budgetLegacyScopeCleared reads the budget straight from the API and asserts the
// deprecated `scope` field is gone. The provider's models no longer carry it, so
// this decodes the raw body.
// The id is read through a pointer because the budget is created in a step's
// PreConfig, after the test case is constructed.
func budgetLegacyScopeCleared(t *testing.T, id *string) resource.TestCheckFunc {
	t.Helper()

	return func(*terraform.State) error {
		resp, err := getAPIClient(t).GetBudgetWithResponse(t.Context(), *id)
		if err != nil {
			return fmt.Errorf("reading budget %s: %w", *id, err)
		}

		var got struct {
			Scope  []string `json:"scope"`
			Scopes []any    `json:"scopes"`
		}
		if err := json.Unmarshal(resp.Body, &got); err != nil {
			return fmt.Errorf("decoding budget %s: %w", *id, err)
		}
		if len(got.Scope) != 0 {
			return fmt.Errorf("budget %s still holds the legacy scope %v; writing scopes should have cleared it", *id, got.Scope)
		}
		if len(got.Scopes) != 1 {
			return fmt.Errorf("budget %s has %d scopes, want 1", *id, len(got.Scopes))
		}

		return nil
	}
}

// TestAccBudget_LegacyScopeMigration covers the migration path for a budget that
// still holds the deprecated scope server-side, which is what practitioners
// upgrading past the removal of `scope` will be holding.
//
// The API reports such a budget's scope through `scopes` as well, synthesized
// from the legacy references. Two things have to hold:
//
//  1. Reading one produces no diff. `scopes` is Optional+Computed with Required
//     children, so a value that appears in state but not in config makes
//     Terraform Core propose null for the whole attribute and mark every other
//     config-null Computed attribute unknown — a whole-resource "known after
//     apply" plan that never converges.
//  2. Writing `scopes` clears the legacy references, so the budget converges on
//     the new representation instead of keeping both.
func TestAccBudget_LegacyScopeMigration(t *testing.T) {
	name := fmt.Sprintf("test-legacy-scope-%d", acctest.RandInt())

	var budgetID string

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Adopt the out-of-band budget. The API synthesizes the scope with the
			// legacy type names; import stores their current spelling
			// ("allocation_rule"), which the config uses, so import lands on
			// exactly the configured value.
			{
				PreConfig:    func() { budgetID = createLegacyScopeBudget(t, name) },
				Config:       testAccBudgetLegacyScope(name),
				ResourceName: "doit_budget.legacy",
				ImportState:  true,
				ImportStateIdFunc: func(*terraform.State) (string, error) {
					return budgetID, nil
				},
				ImportStatePersist: true,
			},
			// The regression guard: reading a legacy budget must not diff.
			{
				Config: testAccBudgetLegacyScope(name),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_budget.legacy",
						tfjsonpath.New("scopes").AtSliceIndex(0).AtMapKey("values"),
						knownvalue.ListExact([]knownvalue.Check{
							knownvalue.StringExact(testAttribution()),
						})),
				},
			},
			// Any write migrates the budget off the legacy references.
			{
				Config: testAccBudgetLegacyScopeUpdated(name),
				Check:  budgetLegacyScopeCleared(t, &budgetID),
			},
			// And the migrated budget is still drift-free.
			{
				Config: testAccBudgetLegacyScopeUpdated(name),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func testAccBudgetLegacyScope(name string) string {
	return testAccBudgetLegacyScopeAmount(name, 100)
}

func testAccBudgetLegacyScopeUpdated(name string) string {
	return testAccBudgetLegacyScopeAmount(name, 150)
}

// testAccBudgetLegacyScopeAmount inlines start_period rather than deriving it
// through the time provider: an import-only step cannot call a provider function.
func testAccBudgetLegacyScopeAmount(name string, amount int) string {
	return fmt.Sprintf(`
resource "doit_budget" "legacy" {
  name          = %q
  amount        = %d
  currency      = "EUR"
  time_interval = "month"
  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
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
  type         = "recurring"
  start_period = %d
}
`, name, amount, testAttribution(), testUser(), legacyBudgetStartPeriod)
}

func TestAccBudget_AttributionTierRejected(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: `
resource "doit_budget" "this" {
  name          = "test-attribution-tier-rejected"
  currency      = "USD"
  amount        = 100
  type          = "recurring"
  time_interval = "month"
  start_period  = 1767225600000
  scopes = [{ id = "set_a", type = "attribution_tier_3", mode = "is", values = ["team-a"] }]
}
`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`(?s)Invalid Attribute Value Match.*got:\s+"attribution_tier_3"`),
		}},
	})
}

func TestAccBudget_FractionalValues(t *testing.T) {
	name := fmt.Sprintf("test-budget-fractional-%d", acctest.RandInt())
	config := testAccBudgetLifecycleConfig(name, `  amount            = 1234.56
  growth_per_period = 2.1
  alerts = [
    { percentage = 80.1 }
  ]`)

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders:        budgetTimeProvider(),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			importGeneratedConfigStep("doit_budget.this"),
		},
	})
}

func TestAccBudget_SeasonalFractionalValues(t *testing.T) {
	name := fmt.Sprintf("test-seasonal-fractional-%d", acctest.RandInt())
	config := testAccBudgetLifecycleConfig(name,
		"  seasonal_amounts = [10.1, 20.2, 30.3, 40.4, 50.5, 60.6, 70.7, 80.8, 90.9, 100.1, 110.11, 120.12]")

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders:        budgetTimeProvider(),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			importGeneratedConfigStep("doit_budget.this"),
		},
	})
}
