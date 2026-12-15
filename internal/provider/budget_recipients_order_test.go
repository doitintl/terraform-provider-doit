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

// TestAccBudget_RecipientsReorder reorders recipients without changing them.
// The API compares recipients as a set and keeps the stored order for such an
// update (omni#75520), so a refresh must keep the configured order instead of
// planning the reorder again. Changing the members afterwards still applies.
func TestAccBudget_RecipientsReorder(t *testing.T) {
	if testUser2() == "" {
		t.Skip("TEST_USER_2 must be set for this test")
	}
	n := acctest.RandInt()
	recipients := func(emails ...string) string {
		list := ""
		for i, e := range emails {
			if i > 0 {
				list += ", "
			}
			list += fmt.Sprintf("%q", e)
		}
		return fmt.Sprintf("recipients = [%s]", list)
	}
	orderCheck := func(emails ...string) statecheck.StateCheck {
		checks := make([]knownvalue.Check, len(emails))
		for i, e := range emails {
			checks[i] = knownvalue.StringExact(e)
		}
		return statecheck.ExpectKnownValue("doit_budget.this", tfjsonpath.New("recipients"), knownvalue.ListExact(checks))
	}
	u1, u2 := testUser(), testUser2()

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
				Config:            testAccBudgetCollaboratorsBlock(n, "recipients", recipients(u1, u2)),
				ConfigStateChecks: []statecheck.StateCheck{orderCheck(u1, u2)},
			},
			// Reorder only: an update the API writes nothing for.
			{
				Config: testAccBudgetCollaboratorsBlock(n, "recipients", recipients(u2, u1)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_budget.this", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{orderCheck(u2, u1)},
			},
			// The refresh reads the stored order back; the plan must be empty.
			{
				Config: testAccBudgetCollaboratorsBlock(n, "recipients", recipients(u2, u1)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{orderCheck(u2, u1)},
			},
			// A real change takes the API's order and converges. It keeps the
			// owner (u1): the API adds the owner to every changed list.
			{
				Config:            testAccBudgetCollaboratorsBlock(n, "recipients", recipients(u1)),
				ConfigStateChecks: []statecheck.StateCheck{orderCheck(u1)},
			},
			{
				Config: testAccBudgetCollaboratorsBlock(n, "recipients", recipients(u1)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}
