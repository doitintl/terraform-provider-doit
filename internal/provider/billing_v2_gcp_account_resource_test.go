package provider_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// How long DoiT takes at most to activate a connection (about 40 minutes),
// with a margin, and how often the test asks.
const (
	testAccBillingV2GcpAccountActivationTimeout = 45 * time.Minute
	testAccBillingV2GcpAccountPollInterval      = 30 * time.Second
)

// testAccBillingV2GcpAccountWaitUntilSettled waits while the connection of the
// test billing account is pending, and returns its status: active, failed, or
// "" when the billing account is not connected. A pending connection cannot be
// disconnected.
func testAccBillingV2GcpAccountWaitUntilSettled(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(testAccBillingV2GcpAccountActivationTimeout)
	for {
		status, err := provider.BillingV2GcpAccountStatusForTest(t.Context(), os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"),
			os.Getenv("DOIT_CUSTOMER_CONTEXT"), os.Getenv("TEST_GCP_BILLING_ACCOUNT_ID"))
		if err != nil {
			t.Fatalf("reading the test billing account connection: %v", err)
		}
		if status != "pending" {
			return status
		}
		if time.Now().After(deadline) {
			t.Fatalf("the test billing account connection is still pending after %s", testAccBillingV2GcpAccountActivationTimeout)
		}
		time.Sleep(testAccBillingV2GcpAccountPollInterval)
	}
}

// testAccBillingV2GcpAccountDisconnectLeftover disconnects a connection that an
// aborted run left behind, so the test starts from a billing account that is
// not connected.
func testAccBillingV2GcpAccountDisconnectLeftover(t *testing.T) {
	t.Helper()
	if testAccBillingV2GcpAccountWaitUntilSettled(t) == "" {
		return
	}
	err := provider.DisconnectBillingV2GcpAccountForTest(t.Context(), os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"),
		os.Getenv("DOIT_CUSTOMER_CONTEXT"), os.Getenv("TEST_GCP_BILLING_ACCOUNT_ID"))
	if err != nil {
		t.Fatalf("disconnecting the leftover test billing account connection: %v", err)
	}
}

func testAccBillingV2GcpAccountConfig(exportDatasetID string) string {
	return fmt.Sprintf(`
resource "doit_billing_v2_gcp_account" "this" {
  billing_account_id = %q
  export_project_id  = %q
  export_dataset_id  = %q
}

data "doit_billing_v2_gcp_account" "this" {
  id = doit_billing_v2_gcp_account.this.id
}
`, os.Getenv("TEST_GCP_BILLING_ACCOUNT_ID"), os.Getenv("TEST_GCP_BILLING_EXPORT_PROJECT"), exportDatasetID)
}

// One test for the whole lifecycle: a connection can only be disconnected once
// DoiT has activated it, so every create costs up to about 40 minutes before
// its destroy. The DoiT service account from doit_billing_v2_gcp_requirements
// must hold the required roles on the billing account and on the export
// dataset. The test runs in the onboarding acceptance workflow (see
// testAccOnboardingPreCheck).
func TestAccOnboardingGcpBillingAccount_Lifecycle(t *testing.T) {
	config := func() string { return testAccBillingV2GcpAccountConfig(os.Getenv("TEST_GCP_BILLING_EXPORT_DATASET")) }

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per billing account across all tenants
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccOnboardingPreCheck(t, "Gcp", "TEST_GCP_BILLING_ACCOUNT_ID", "TEST_GCP_BILLING_EXPORT_PROJECT", "TEST_GCP_BILLING_EXPORT_DATASET")()
			testAccBillingV2GcpAccountDisconnectLeftover(t)
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_billing_v2_gcp_account.this", plancheck.ResourceActionCreate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_billing_v2_gcp_account.this", tfjsonpath.New("id"),
						knownvalue.StringExact(os.Getenv("TEST_GCP_BILLING_ACCOUNT_ID"))),
					statecheck.ExpectKnownValue("doit_billing_v2_gcp_account.this", tfjsonpath.New("billing_account_id"),
						knownvalue.StringExact(os.Getenv("TEST_GCP_BILLING_ACCOUNT_ID"))),
					statecheck.ExpectKnownValue("doit_billing_v2_gcp_account.this", tfjsonpath.New("export_project_id"),
						knownvalue.StringExact(os.Getenv("TEST_GCP_BILLING_EXPORT_PROJECT"))),
					statecheck.ExpectKnownValue("doit_billing_v2_gcp_account.this", tfjsonpath.New("export_dataset_id"),
						knownvalue.StringExact(os.Getenv("TEST_GCP_BILLING_EXPORT_DATASET"))),
					statecheck.ExpectKnownValue("doit_billing_v2_gcp_account.this", tfjsonpath.New("status"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue("data.doit_billing_v2_gcp_account.this", tfjsonpath.New("export_dataset_id"),
						knownvalue.StringExact(os.Getenv("TEST_GCP_BILLING_EXPORT_DATASET"))),
				},
			},
			{
				ResourceName:      "doit_billing_v2_gcp_account.this",
				ImportState:       true,
				ImportStateVerify: true,
				// Activation runs in the background, so the status can move on
				// between create and import.
				ImportStateVerifyIgnore: []string{"status", "failure_reason", "timeouts"},
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    "doit_billing_v2_gcp_account.this",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			// DoiT activates the connection, and nothing is planned for it.
			// The destroy after this step needs the connection to be settled.
			{
				PreConfig: func() { testAccBillingV2GcpAccountWaitUntilSettled(t) },
				Config:    config(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_billing_v2_gcp_account.this", tfjsonpath.New("status"),
						knownvalue.StringExact("active")),
					statecheck.ExpectKnownValue("data.doit_billing_v2_gcp_account.this", tfjsonpath.New("status"),
						knownvalue.StringExact("active")),
				},
			},
		},
	})
}
