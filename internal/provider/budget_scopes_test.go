package provider_test

import (
	"encoding/json"
	"fmt"
	"net/http"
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
