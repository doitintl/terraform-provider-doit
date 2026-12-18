package provider_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const testAccGcpConnection = "doit_cloudconnect_v2_gcp_connection.this"

// testAccCloudconnectV2GcpConnection_preCheck skips tests when the GCP Cloud
// Connect variables are not set. The service account must hold the permissions
// that doit_cloudconnect_v2_gcp_requirements returns for the core and
// fsk8s-core features on the project. One service
// account holds one connection: the same service account can serve the
// project, organization and dataset tests, because they run one after another.
func testAccCloudconnectV2GcpConnection_preCheck(t *testing.T) {
	t.Helper()
	testAccPreCheckFunc(t)()
	requireAccTestVars(t, "TEST_GCP_PROJECT_ID", "TEST_GCP_PROJECT_SERVICE_ACCOUNT_EMAIL", "TEST_GCP_PROJECT_SERVICE_ACCOUNT_UNIQUE_ID")
	testAccCloudconnectV2GcpDisconnectLeftover(t, "TEST_GCP_PROJECT_SERVICE_ACCOUNT_UNIQUE_ID")
}

// testAccCloudconnectV2GcpOrganizationConnection_preCheck skips tests when the
// variables of the organization connection are not set. BigQuery FinOps exists
// only at organization scope, so its tests need an organization and a service
// account that holds the BigQuery FinOps permissions on it.
func testAccCloudconnectV2GcpOrganizationConnection_preCheck(t *testing.T) {
	t.Helper()
	testAccPreCheckFunc(t)()
	requireAccTestVars(t, "TEST_GCP_PROJECT_ID", "TEST_GCP_ORGANIZATION_ID", "TEST_GCP_ORG_SERVICE_ACCOUNT_EMAIL", "TEST_GCP_ORG_SERVICE_ACCOUNT_UNIQUE_ID")
	testAccCloudconnectV2GcpDisconnectLeftover(t, "TEST_GCP_ORG_SERVICE_ACCOUNT_UNIQUE_ID")
}

// testAccCloudconnectV2GcpDisconnectLeftover disconnects the connection that
// the test's service account still holds, from an aborted run or registered
// another way, so that the test can create its own. Google Cloud is not
// changed.
func testAccCloudconnectV2GcpDisconnectLeftover(t *testing.T, uniqueIDVar string) {
	t.Helper()
	id := "google-cloud-" + os.Getenv(uniqueIDVar)
	err := provider.DisconnectCloudconnectV2GcpConnectionForTest(t.Context(), os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"),
		os.Getenv("DOIT_CUSTOMER_CONTEXT"), id)
	if err != nil {
		t.Fatalf("disconnecting the leftover test connection %s: %v", id, err)
	}
}

// testAccCloudconnectV2GcpConnectionConfig declares a project connection. extra
// is added to the resource block as is.
func testAccCloudconnectV2GcpConnectionConfig(featureIDs, extra string) string {
	projectID := os.Getenv("TEST_GCP_PROJECT_ID")
	return fmt.Sprintf(`
resource "doit_cloudconnect_v2_gcp_connection" "this" {
  scope_kind  = "gcp_project"
  project_id  = %[1]q
  feature_ids = %[4]s

  service_account = {
    email      = %[2]q
    unique_id  = %[3]q
    project_id = %[1]q
  }
%[5]s
}
`, projectID, os.Getenv("TEST_GCP_PROJECT_SERVICE_ACCOUNT_EMAIL"), os.Getenv("TEST_GCP_PROJECT_SERVICE_ACCOUNT_UNIQUE_ID"), featureIDs, extra)
}

// testAccCloudconnectV2GcpOrganizationConnectionConfig declares an organization
// connection with BigQuery FinOps, which only that scope offers. extra is added
// to the resource block as is.
func testAccCloudconnectV2GcpOrganizationConnectionConfig(featureIDs, extra string) string {
	return fmt.Sprintf(`
resource "doit_cloudconnect_v2_gcp_connection" "this" {
  scope_kind      = "gcp_organization"
  organization_id = %[1]q
  feature_ids     = %[5]s

  service_account = {
    email      = %[2]q
    unique_id  = %[3]q
    project_id = %[4]q
  }
%[6]s
}
`, os.Getenv("TEST_GCP_ORGANIZATION_ID"), os.Getenv("TEST_GCP_ORG_SERVICE_ACCOUNT_EMAIL"), os.Getenv("TEST_GCP_ORG_SERVICE_ACCOUNT_UNIQUE_ID"),
		os.Getenv("TEST_GCP_PROJECT_ID"), featureIDs, extra)
}

// testAccCloudconnectV2GcpDatasetConnectionConfig declares a dataset connection.
// TEST_GCP_DATASET_ID is a dataset in TEST_GCP_PROJECT_ID, or project.dataset
// for a dataset in another project.
func testAccCloudconnectV2GcpDatasetConnectionConfig(featureIDs string) string {
	projectID, datasetID := os.Getenv("TEST_GCP_PROJECT_ID"), os.Getenv("TEST_GCP_DATASET_ID")
	if project, dataset, ok := strings.Cut(datasetID, "."); ok {
		projectID, datasetID = project, dataset
	}
	return fmt.Sprintf(`
resource "doit_cloudconnect_v2_gcp_connection" "this" {
  scope_kind  = "gcp_dataset"
  project_id  = %[1]q
  dataset_id  = %[2]q
  feature_ids = %[6]s

  service_account = {
    email      = %[3]q
    unique_id  = %[4]q
    project_id = %[5]q
  }
}
`, projectID, datasetID, os.Getenv("TEST_GCP_DATASET_SERVICE_ACCOUNT_EMAIL"), os.Getenv("TEST_GCP_DATASET_SERVICE_ACCOUNT_UNIQUE_ID"),
		os.Getenv("TEST_GCP_PROJECT_ID"), featureIDs)
}

func testAccGcpFeatureInputs(location string) string {
	return fmt.Sprintf(`
  feature_inputs = {
    bigquery_finops = {
      location = %q
    }
  }
`, location)
}

func TestAccCloudconnectV2GcpConnection_Basic(t *testing.T) {
	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per service account
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2GcpConnection_preCheck(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2GcpConnectionConfig(`["core"]`, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testAccGcpConnection, plancheck.ResourceActionCreate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("scope_kind"), knownvalue.StringExact("gcp_project")),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("project_id"),
						knownvalue.StringExact(os.Getenv("TEST_GCP_PROJECT_ID"))),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("organization_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("dataset_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_ids"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("core")})),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("role_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("catalog_version"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("etag"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("registered_via"), knownvalue.StringExact("api")),
				},
			},
			expectEmptyPlanStep(testAccCloudconnectV2GcpConnectionConfig(`["core"]`, "")),
			// Adding a feature updates the connection in place.
			{
				Config: testAccCloudconnectV2GcpConnectionConfig(`["core", "fsk8s-core"]`, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testAccGcpConnection, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_ids"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("core"), knownvalue.StringExact("fsk8s-core")})),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("etag"), knownvalue.NotNull()),
				},
			},
			expectEmptyPlanStep(testAccCloudconnectV2GcpConnectionConfig(`["core", "fsk8s-core"]`, "")),
		},
	})
}

// TestAccCloudconnectV2GcpConnection_IgnoreChanges: with ignore_changes on
// feature_ids the stored features count, so BigQuery FinOps inputs for a
// connection that keeps its core-only features are refused at plan time, and
// the connection can still be destroyed with that configuration.
func TestAccCloudconnectV2GcpConnection_IgnoreChanges(t *testing.T) {
	featuresIgnored := testAccCloudconnectV2GcpConnectionConfig(`["core", "bigquery-finops"]`, testAccGcpFeatureInputs("EU")+`
  lifecycle {
    ignore_changes = [feature_ids]
  }`)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per service account
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2GcpConnection_preCheck(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: testAccCloudconnectV2GcpConnectionConfig(`["core"]`, "")},
			{Config: featuresIgnored, ExpectError: regexp.MustCompile(`BigQuery FinOps Inputs Without the Feature`)},
		},
	})
}

// TestAccCloudconnectV2GcpConnection_FeatureInputs sets the BigQuery FinOps
// inputs, changes them in place, clears them together with a change of
// feature_ids and resets them to the default location. BigQuery FinOps exists
// only at organization scope, so the test needs an organization and a service
// account that holds the BigQuery FinOps permissions on it.
func TestAccCloudconnectV2GcpConnection_FeatureInputs(t *testing.T) {
	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per service account
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2GcpOrganizationConnection_preCheck(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core", "bigquery-finops"]`, testAccGcpFeatureInputs("EU")),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_inputs").AtMapKey("bigquery_finops").AtMapKey("location"),
						knownvalue.StringExact("EU")),
				},
			},
			{
				Config: testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core", "bigquery-finops"]`, testAccGcpFeatureInputs("EU")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				ResourceName:      testAccGcpConnection,
				ImportState:       true,
				ImportStateVerify: true,
				// Background checks and follow-up steps can move on between
				// create and import.
				ImportStateVerifyIgnore: []string{
					"etag", "revision", "baseline_checks", "feature_verification", "follow_ups", "health", "client_user_agent", "timeouts",
				},
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    testAccGcpConnection,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			{
				Config: testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core", "bigquery-finops"]`, testAccGcpFeatureInputs("US")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testAccGcpConnection, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_inputs").AtMapKey("bigquery_finops").AtMapKey("location"),
						knownvalue.StringExact("US")),
				},
			},
			{
				Config: testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core", "bigquery-finops"]`, testAccGcpFeatureInputs("US")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// ignore_changes on feature_ids keeps the stored bigquery-finops, so
			// its inputs stay valid when the configuration drops the feature.
			expectEmptyPlanStep(testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core"]`, testAccGcpFeatureInputs("US")+`
  lifecycle {
    ignore_changes = [feature_ids]
  }`)),
			// Removing the inputs in the same step as a feature change clears them.
			{
				Config: testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core"]`, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testAccGcpConnection, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_ids"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("core")})),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
				},
			},
			{
				Config: testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core"]`, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// Removing the inputs alone resets the location to the default.
			{
				Config: testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core", "bigquery-finops"]`, testAccGcpFeatureInputs("EU")),
			},
			{
				Config: testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core", "bigquery-finops"]`, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testAccGcpConnection, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_inputs").AtMapKey("bigquery_finops").AtMapKey("location"),
						knownvalue.StringExact("US")),
				},
			},
			{
				Config: testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core", "bigquery-finops"]`, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccCloudconnectV2GcpConnection_Dataset registers a BigQuery dataset. The
// service account needs the feature's permissions on the dataset and on the
// dataset's project, as doit_cloudconnect_v2_gcp_requirements returns them.
func TestAccCloudconnectV2GcpConnection_Dataset(t *testing.T) {
	config := func() string { return testAccCloudconnectV2GcpDatasetConnectionConfig(`["ps4commitments-cud-export"]`) }

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per service account
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccPreCheckFunc(t)()
			requireAccTestVars(t, "TEST_GCP_PROJECT_ID", "TEST_GCP_DATASET_ID", "TEST_GCP_DATASET_SERVICE_ACCOUNT_EMAIL", "TEST_GCP_DATASET_SERVICE_ACCOUNT_UNIQUE_ID")
			testAccCloudconnectV2GcpDisconnectLeftover(t, "TEST_GCP_DATASET_SERVICE_ACCOUNT_UNIQUE_ID")
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config(),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("scope_kind"), knownvalue.StringExact("gcp_dataset")),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("project_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("dataset_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("organization_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testAccGcpConnection, tfjsonpath.New("feature_ids"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("ps4commitments-cud-export")})),
				},
			},
			{
				Config: config(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func TestAccCloudconnectV2GcpConnection_Import(t *testing.T) {
	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per service account
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2GcpConnection_preCheck(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2GcpConnectionConfig(`["core"]`, ""),
			},
			{
				ResourceName:      testAccGcpConnection,
				ImportState:       true,
				ImportStateVerify: true,
				// Background checks and follow-up steps can move on between
				// create and import.
				ImportStateVerifyIgnore: []string{
					"etag", "revision", "baseline_checks", "feature_verification", "follow_ups", "health", "client_user_agent", "timeouts",
				},
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    testAccGcpConnection,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			{
				Config: testAccCloudconnectV2GcpConnectionConfig(`["core"]`, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}
