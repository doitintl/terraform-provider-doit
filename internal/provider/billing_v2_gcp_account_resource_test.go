package provider_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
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

// testAccBillingV2GcpAccount_preCheck skips the test when the GCP billing account
// variables are not set. The DoiT service account from
// doit_billing_v2_gcp_requirements must hold the required roles on the billing
// account and on the export dataset. TEST_GCP_BILLING_CONNECT is an explicit
// opt-in: the test starts a real billing import and waits until it is active,
// which takes up to about 40 minutes.
func testAccBillingV2GcpAccount_preCheck(t *testing.T) {
	t.Helper()
	testAccPreCheckFunc(t)()
	for _, name := range []string{"TEST_GCP_BILLING_CONNECT", "TEST_GCP_BILLING_ACCOUNT_ID", "TEST_GCP_BILLING_EXPORT_PROJECT", "TEST_GCP_BILLING_EXPORT_DATASET"} {
		if os.Getenv(name) == "" {
			t.Skip(name + " not set")
		}
	}
}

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
// its destroy.
func TestAccBillingOnboardingGcpAccount_Lifecycle(t *testing.T) {
	config := func() string { return testAccBillingV2GcpAccountConfig(os.Getenv("TEST_GCP_BILLING_EXPORT_DATASET")) }

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per billing account across all tenants
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccBillingV2GcpAccount_preCheck(t)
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

// fakeBillingV2GcpAPI is the GCP billing onboarding API for one billing account:
// connect answers pending, every later read answers active, as after DoiT's
// background activation.
type fakeBillingV2GcpAPI struct {
	mu      sync.Mutex
	account map[string]string
}

func (f *fakeBillingV2GcpAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !strings.Contains(r.URL.Path, "/onboarding/v2/billing/gcp/accounts") {
		w.WriteHeader(http.StatusNotImplemented)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	switch r.Method {
	case http.MethodPost:
		f.account = map[string]string{}
		if err := json.NewDecoder(r.Body).Decode(&f.account); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.account["id"] = f.account["billingAccountId"]
		f.account["status"] = "pending"
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(f.account)
		f.account["status"] = "active"
	case http.MethodGet:
		if f.account == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(f.account)
	case http.MethodDelete:
		f.account = nil
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotImplemented)
	}
}

func (f *fakeBillingV2GcpAPI) connected() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.account != nil
}

// The lifecycle against a fake API, so the plan shapes run without a tenant:
// create, activation in the background, replacement when the export changes,
// and destroy.
func TestBillingV2GcpAccount_Unit_Lifecycle(t *testing.T) {
	t.Parallel()
	api := &fakeBillingV2GcpAPI{}
	// A real listener: the provider under test builds its own HTTP client from
	// the configured host, so it cannot use a test server's in-memory client.
	server := httptest.NewServer(api) //nolint:testserver // see above
	t.Cleanup(server.Close)           //nolint:testserver // NewServer registers no cleanup

	config := func(exportDatasetID string) string {
		return fmt.Sprintf(`
provider "doit" {
  host      = %q
  api_token = "test-token"
}

resource "doit_billing_v2_gcp_account" "this" {
  billing_account_id = "012345-6789AB-CDEF01"
  export_project_id  = "example-project"
  export_dataset_id  = %q
}

data "doit_billing_v2_gcp_account" "this" {
  id = doit_billing_v2_gcp_account.this.id
}
`, server.URL, exportDatasetID)
	}

	resource.UnitTest(t, resource.TestCase{ //nolint:paralleltest // one fake API for the whole lifecycle
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		Steps: []resource.TestStep{
			{
				Config: config("billing_export"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_billing_v2_gcp_account.this", tfjsonpath.New("id"),
						knownvalue.StringExact("012345-6789AB-CDEF01")),
					statecheck.ExpectKnownValue("doit_billing_v2_gcp_account.this", tfjsonpath.New("status"),
						knownvalue.StringExact("pending")),
					statecheck.ExpectKnownValue("data.doit_billing_v2_gcp_account.this", tfjsonpath.New("status"),
						knownvalue.StringExact("active")),
				},
			},
			{
				Config: config("billing_export"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_billing_v2_gcp_account.this", tfjsonpath.New("status"),
						knownvalue.StringExact("active")),
				},
			},
			{
				Config: config("billing_export_2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("doit_billing_v2_gcp_account.this", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.doit_billing_v2_gcp_account.this", tfjsonpath.New("export_dataset_id"),
						knownvalue.StringExact("billing_export_2")),
				},
			},
		},
	})

	if api.connected() {
		t.Error("the billing account is still connected after destroy")
	}
}
