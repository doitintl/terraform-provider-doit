package provider_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccBudget_ServiceAccountUpdate updates a budget through a second
// provider configured with a service account token. A service account has no
// email, so it is never the budget owner, and the API used to reject every
// update that sent the stored collaborators back (CMP-58193, #608).
//
// The budget is created and destroyed by the default provider (TEST_USER, the
// owner): budget delete is owner-only. The aliased provider block appears only
// once the token is in state, because the provider rejects an unknown api_token.
func TestAccBudget_ServiceAccountUpdate(t *testing.T) {
	if testUser2() == "" {
		t.Skip("TEST_USER_2 must be set for this test")
	}
	n := acctest.RandInt()

	// A failed step leaves the budget on the service account provider, whose
	// destroy the API refuses (delete is owner-only). Delete it as the owner.
	var budgetID string
	t.Cleanup(func() {
		if budgetID == "" {
			return
		}
		client := getAPIClient(t)
		ctx := t.Context()
		got, err := client.GetBudgetWithResponse(ctx, budgetID)
		if err != nil || got.StatusCode() != http.StatusOK {
			return
		}
		if _, err := client.DeleteBudgetWithResponse(ctx, budgetID); err != nil {
			t.Logf("deleting leftover budget %s: %v", budgetID, err)
		}
	})

	owner := fmt.Sprintf(`{ email = %q, role = "owner" }`, testUser())
	editor := fmt.Sprintf(`{ email = %q, role = "editor" }`, testUser2())
	bothCollaborators := owner + ", " + editor
	oneRecipient := fmt.Sprintf("%q", testUser())
	twoRecipients := fmt.Sprintf("%q, %q", testUser(), testUser2())

	collaboratorChecks := func(size int) []statecheck.StateCheck {
		checks := []statecheck.StateCheck{
			statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("collaborators"), knownvalue.ListSizeExact(size)),
			statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("collaborators").AtSliceIndex(0).AtMapKey("email"), knownvalue.StringExact(testUser())),
			statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("collaborators").AtSliceIndex(0).AtMapKey("role"), knownvalue.StringExact("owner")),
			statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("public"), knownvalue.StringExact("editor")),
		}
		if size > 1 {
			checks = append(checks,
				statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("collaborators").AtSliceIndex(1).AtMapKey("email"), knownvalue.StringExact(testUser2())),
				statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("collaborators").AtSliceIndex(1).AtMapKey("role"), knownvalue.StringExact("editor")),
			)
		}
		return checks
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
			// Step 1: the owner creates the service account, its token and the
			// budget. public = "editor" gives the service account edit access.
			{
				Config: testAccBudgetServiceAccountConfig(n, false, bothCollaborators, oneRecipient),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_budget.this", plancheck.ResourceActionCreate),
					},
				},
				ConfigStateChecks: collaboratorChecks(2),
				Check: resource.TestCheckResourceAttrWith("doit_budget.this", "id", func(v string) error {
					budgetID = v
					return nil
				}),
			},
			// Step 2: the service account changes only recipients. The plan
			// holds the stored collaborators (owner entry included) and public.
			{
				Config: testAccBudgetServiceAccountConfig(n, true, bothCollaborators, twoRecipients),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_budget.this", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: append(collaboratorChecks(2),
					statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("recipients"), knownvalue.ListSizeExact(2)),
				),
			},
			// Step 3: drift check, refreshed through the service account token.
			{
				Config: testAccBudgetServiceAccountConfig(n, true, bothCollaborators, twoRecipients),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: the service account removes the editor and sends the
			// owner's own entry back unchanged (omni#75520).
			{
				Config: testAccBudgetServiceAccountConfig(n, true, owner, twoRecipients),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_budget.this", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: collaboratorChecks(1),
			},
			// Step 5: drift check.
			{
				Config: testAccBudgetServiceAccountConfig(n, true, owner, twoRecipients),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 6: back to the default provider, so that the owner destroys
			// the budget. Switching provider configurations plans no change.
			{
				Config: testAccBudgetServiceAccountConfig(n, false, owner, twoRecipients),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// testAccBudgetServiceAccountConfig renders a service account with budget
// permissions, a token for it and a budget shared domain-wide as editor. With
// viaServiceAccount, a provider configured with the token manages the budget.
func testAccBudgetServiceAccountConfig(n int, viaServiceAccount bool, collaborators, recipients string) string {
	providerBlock, providerArg := "", ""
	if viaServiceAccount {
		providerBlock = `
provider "doit" {
  alias     = "sa"
  api_token = doit_service_account_token.this.access_token
}
`
		providerArg = "provider = doit.sa"
	}
	return fmt.Sprintf(`
%[1]s
%[2]s

resource "doit_service_account" "this" {
  name        = "test-budget-sa-%[3]d"
  permissions = ["cloudAnalyticsUser", "budgetsManager"]
}

resource "doit_service_account_token" "this" {
  service_account_id = doit_service_account.this.id
  name               = "test-budget-sa-%[3]d"
}

resource "doit_budget" "this" {
  %[4]s
  name          = "test-budget-sa-%[3]d"
  amount        = 100
  currency      = "USD"
  time_interval = "month"
  type          = "recurring"
  start_period  = local.start_period
  public        = "editor"
  collaborators = [%[5]s]
  recipients    = [%[6]s]
  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
      mode   = "is"
      values = ["%[7]s"]
    }
  ]
}
`, budgetStartPeriod(), providerBlock, n, providerArg, collaborators, recipients, testAttribution())
}
