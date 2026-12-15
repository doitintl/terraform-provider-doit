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

// The sharing API runs a service account's update on behalf of the user who
// created it, and holds the service account to these rules (omni#75521,
// CMP-58194): it needs edit access (public access as editor, or Cloud
// Analytics Admin), it cannot change the owner, and changing public access
// needs Cloud Analytics Admin. Probed on the CI tenant 2026-12-15 against a
// report shared as editor; a cloudAnalyticsUser service account got:
//
//	echo, change or remove a viewer/editor     200
//	owner change                               403
//	public change, or public omitted           403
//	Delete's reset (owner alone, no public)    403
//
// A cloudAnalyticsAdmin service account got 200 for the public change, the
// omission and the reset, and 403 for the owner change. The tests cover the
// accepted paths; the refused ones are API errors, which these tests do not
// provoke (the reset's error hint is unit-tested in
// TestSharingResourceDelete_ResetRefused).
//
// The target is a report: a budget's collaborators follow its sharing, so a
// budget target would drift on doit_budget (see TestAccSharing_Budget).

// TestAccSharing_ServiceAccountUpdate changes a report's sharing through a
// second provider ("doitsa") configured with the token of a service account without Cloud
// Analytics Admin. Its edit access comes from public = "editor", which it
// cannot change, so the default provider (the owner) creates and destroys the
// sharing.
func TestAccSharing_ServiceAccountUpdate(t *testing.T) {
	if testUser2() == "" {
		t.Skip("TEST_USER_2 must be set for this test")
	}
	n := acctest.RandInt()
	ids := registerSharingServiceAccountCleanup(t)

	owner := fmt.Sprintf(`{ user = %q, role = "owner" }`, testUser())
	viewer := fmt.Sprintf(`{ user = %q, role = "viewer" }`, testUser2())
	editor := fmt.Sprintf(`{ user = %q, role = "editor" }`, testUser2())
	const public = `public = "editor"`
	config := func(viaServiceAccount bool, permissions string) string {
		return testAccSharingServiceAccountConfig(n, `["cloudAnalyticsUser"]`, viaServiceAccount, permissions, public)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccServiceAccountProviderFactories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: the owner creates the service account, its token, the
			// report and its sharing.
			{
				Config: config(false, owner+", "+viewer),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_sharing.this", plancheck.ResourceActionCreate),
					},
				},
				ConfigStateChecks: sharingServiceAccountChecks("viewer", knownvalue.StringExact("editor")),
				Check:             ids.capture(),
			},
			// Step 2: the service account changes the viewer to an editor and
			// sends the owner and public back unchanged.
			{
				Config: config(true, owner+", "+editor),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_sharing.this", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: append(sharingServiceAccountChecks("editor", knownvalue.StringExact("editor")), testAccServiceAccountIdentityCheck()),
			},
			// Step 3: drift check, refreshed through the service account.
			{
				Config: config(true, owner+", "+editor),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: the service account removes the editor; only the owner's
			// own entry is left.
			{
				Config: config(true, owner),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_sharing.this", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: append(sharingServiceAccountChecks("", knownvalue.StringExact("editor")), testAccServiceAccountIdentityCheck()),
			},
			// Step 5: drift check.
			{
				Config: config(true, owner),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 6: back to the default provider, because destroying resets
			// public access, which this service account cannot change.
			// Switching provider configurations plans no change.
			{
				Config: config(false, owner),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccSharing_ServiceAccountAdmin changes and removes public access through
// a service account with Cloud Analytics Admin, and destroys the sharing
// through it.
func TestAccSharing_ServiceAccountAdmin(t *testing.T) {
	if testUser2() == "" {
		t.Skip("TEST_USER_2 must be set for this test")
	}
	n := acctest.RandInt()
	ids := registerSharingServiceAccountCleanup(t)

	permissions := fmt.Sprintf(`{ user = %q, role = "owner" }, { user = %q, role = "viewer" }`, testUser(), testUser2())
	config := func(viaServiceAccount bool, public string) string {
		return testAccSharingServiceAccountConfig(n, `["cloudAnalyticsAdmin"]`, viaServiceAccount, permissions, public)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccServiceAccountProviderFactories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: the owner creates everything, shared as editor.
			{
				Config: config(false, `public = "editor"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_sharing.this", plancheck.ResourceActionCreate),
					},
				},
				ConfigStateChecks: sharingServiceAccountChecks("viewer", knownvalue.StringExact("editor")),
				Check:             ids.capture(),
			},
			// Step 2: the service account changes public access.
			{
				Config: config(true, `public = "viewer"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_sharing.this", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: append(sharingServiceAccountChecks("viewer", knownvalue.StringExact("viewer")), testAccServiceAccountIdentityCheck()),
			},
			// Step 3: drift check.
			{
				Config: config(true, `public = "viewer"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 4: the service account removes public access by omitting it.
			{
				Config: config(true, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_sharing.this", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: append(sharingServiceAccountChecks("viewer", knownvalue.Null()), testAccServiceAccountIdentityCheck()),
			},
			// Step 5: drift check. The test then destroys the sharing through
			// the service account: its provider depends on the token, so the
			// sharing is destroyed before the token and the service account.
			{
				Config: config(true, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// sharingServiceAccountIDs holds the IDs a failed test may leave behind.
type sharingServiceAccountIDs struct {
	report, serviceAccount string
}

// capture records the IDs once the first step created the objects.
func (ids *sharingServiceAccountIDs) capture() resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttrWith("doit_report.sharing_target", "id", func(v string) error {
			ids.report = v
			return nil
		}),
		resource.TestCheckResourceAttrWith("doit_service_account.this", "id", func(v string) error {
			ids.serviceAccount = v
			return nil
		}),
	)
}

// registerSharingServiceAccountCleanup deletes what a failed step left behind.
// When the service account cannot destroy the sharing, Terraform keeps the
// sharing, the report it points to, and the token and service account its
// provider depends on. Deleting the report as the owner also ends its sharing.
func registerSharingServiceAccountCleanup(t *testing.T) *sharingServiceAccountIDs {
	t.Helper()
	ids := &sharingServiceAccountIDs{}
	cleanupLeftovers(t, func(ctx context.Context, client *models.ClientWithResponses) {
		if ids.report != "" {
			deleteLeftoverReport(ctx, t, client, ids.report)
		}
		if ids.serviceAccount != "" {
			deleteLeftoverServiceAccount(ctx, t, client, ids.serviceAccount)
		}
	})
	return ids
}

// deleteLeftoverReport deletes a report a failed test left behind.
func deleteLeftoverReport(ctx context.Context, t *testing.T, client *models.ClientWithResponses, id string) {
	t.Helper()
	got, err := client.GetReportConfigWithResponse(ctx, id)
	if err != nil {
		t.Logf("checking for leftover report %s: %v", id, err)
		return
	}
	if got.StatusCode() != http.StatusOK {
		return // destroyed, or not readable: nothing to delete
	}
	deleted, err := client.DeleteReportWithResponse(ctx, id)
	switch {
	case err != nil:
		t.Logf("deleting leftover report %s: %v", id, err)
	case deleted.StatusCode() != http.StatusOK && deleted.StatusCode() != http.StatusNoContent:
		t.Logf("deleting leftover report %s: status %d: %s", id, deleted.StatusCode(), deleted.Body)
	default:
		t.Logf("deleted leftover report %s", id)
	}
}

// sharingServiceAccountChecks asserts the owner entry, the role of TEST_USER_2
// ("" = not shared with them) and public.
func sharingServiceAccountChecks(secondRole string, public knownvalue.Check) []statecheck.StateCheck {
	perms := tfjsonpath.New("permissions")
	size := 1
	if secondRole != "" {
		size = 2
	}
	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue("doit_sharing.this", perms, knownvalue.ListSizeExact(size)),
		statecheck.ExpectKnownValue("doit_sharing.this", perms.AtSliceIndex(0).AtMapKey("user"), knownvalue.StringExact(testUser())),
		statecheck.ExpectKnownValue("doit_sharing.this", perms.AtSliceIndex(0).AtMapKey("role"), knownvalue.StringExact("owner")),
		statecheck.ExpectKnownValue("doit_sharing.this", tfjsonpath.New("public"), public),
	}
	if secondRole != "" {
		checks = append(checks,
			statecheck.ExpectKnownValue("doit_sharing.this", perms.AtSliceIndex(1).AtMapKey("user"), knownvalue.StringExact(testUser2())),
			statecheck.ExpectKnownValue("doit_sharing.this", perms.AtSliceIndex(1).AtMapKey("role"), knownvalue.StringExact(secondRole)),
		)
	}
	return checks
}

// testAccSharingServiceAccountConfig renders a service account with the given
// permissions, its token, a report and the report's sharing. With
// viaServiceAccount, a provider configured with the token manages the sharing.
// publicLine is the public argument, or "" to omit it.
func testAccSharingServiceAccountConfig(n int, saPermissions string, viaServiceAccount bool, permissions, publicLine string) string {
	saConfig, providerArg := testAccServiceAccountProviderConfig(
		fmt.Sprintf("test-sharing-sa-%d", n), saPermissions, viaServiceAccount)
	return fmt.Sprintf(`
%[1]s
%[2]s

resource "doit_sharing" "this" {
  %[3]s
  resource_type = "reports"
  resource_id   = doit_report.sharing_target.id
  %[4]s
  permissions   = [%[5]s]
}
`, saConfig, testAccSharingReport(n), providerArg, publicLine, permissions)
}
