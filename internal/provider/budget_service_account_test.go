package provider_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccBudget_ServiceAccountUpdate updates a budget through a second
// provider ("doitsa") configured with a service account token. A service account has no
// email, so it is never the budget owner, and the API used to reject every
// update that sent the stored collaborators back (CMP-58193, #608).
//
// The budget is created and destroyed by the default provider (TEST_USER, the
// owner): budget delete is owner-only. The doitsa provider block appears only
// once the token is in state, because the provider rejects an unknown api_token.
func TestAccBudget_ServiceAccountUpdate(t *testing.T) {
	if testUser2() == "" {
		t.Skip("TEST_USER_2 must be set for this test")
	}
	n := acctest.RandInt()

	// A failed step leaves the budget on the service account provider, whose
	// destroy the API refuses (delete is owner-only). Terraform then also keeps
	// the token and the service account, which the budget's provider depends
	// on. Delete what is left as the owner.
	var budgetID, serviceAccountID string
	cleanupLeftovers(t, func(ctx context.Context, client *models.ClientWithResponses) {
		if budgetID != "" {
			deleteLeftoverBudget(ctx, t, client, budgetID)
		}
		if serviceAccountID != "" {
			deleteLeftoverServiceAccount(ctx, t, client, serviceAccountID)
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
		ProtoV6ProviderFactories: testAccServiceAccountProviderFactories,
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
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith("doit_budget.this", "id", func(v string) error {
						budgetID = v
						return nil
					}),
					resource.TestCheckResourceAttrWith("doit_service_account.this", "id", func(v string) error {
						serviceAccountID = v
						return nil
					}),
				),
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
					testAccServiceAccountIdentityCheck(),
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
				ConfigStateChecks: append(collaboratorChecks(1), testAccServiceAccountIdentityCheck()),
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

// deleteLeftoverBudget deletes a budget a failed test left behind.
func deleteLeftoverBudget(ctx context.Context, t *testing.T, client *models.ClientWithResponses, id string) {
	t.Helper()
	got, err := client.GetBudgetWithResponse(ctx, id)
	if err != nil {
		t.Logf("checking for leftover budget %s: %v", id, err)
		return
	}
	if got.StatusCode() != http.StatusOK {
		return // destroyed, or not readable: nothing to delete
	}
	deleted, err := client.DeleteBudgetWithResponse(ctx, id)
	switch {
	case err != nil:
		t.Logf("deleting leftover budget %s: %v", id, err)
	case deleted.StatusCode() != http.StatusOK && deleted.StatusCode() != http.StatusNoContent:
		t.Logf("deleting leftover budget %s: status %d: %s", id, deleted.StatusCode(), deleted.Body)
	default:
		t.Logf("deleted leftover budget %s", id)
	}
}

// testAccBudgetServiceAccountConfig renders a service account with budget
// permissions, a token for it and a budget shared domain-wide as editor. With
// viaServiceAccount, a provider configured with the token manages the budget.
func testAccBudgetServiceAccountConfig(n int, viaServiceAccount bool, collaborators, recipients string) string {
	saConfig, providerArg := testAccServiceAccountProviderConfig(
		fmt.Sprintf("test-budget-sa-%d", n), `["cloudAnalyticsUser", "budgetsManager"]`, viaServiceAccount)
	return fmt.Sprintf(`
%[1]s
%[2]s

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
`, budgetStartPeriod(), saConfig, n, providerArg, collaborators, recipients, testAttribution())
}
