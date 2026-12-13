package provider_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// The requirements endpoint only reads and does not check that the tenant
// or the management group exists, so these tests run in parallel and can use
// a tenant another DoiT customer has connected. They assert the shape of the
// result, not feature counts, which change with the catalog.

const testCloudconnectV2AzureRequirementsAddr = "data.doit_cloudconnect_v2_azure_requirements.this"

// testCloudconnectV2AzurePolicyVersion is a published policy snapshot.
// Snapshots do not change, so the roles a test resolves against it are fixed.
const testCloudconnectV2AzurePolicyVersion = "2026-12-01"

func testAccCloudconnectV2AzureRequirements_preCheckManagementGroup(t *testing.T) {
	t.Helper()
	testAccPreCheckFunc(t)()
	if os.Getenv("TEST_AZURE_TENANT_ID") == "" || os.Getenv("TEST_AZURE_MANAGEMENT_GROUP_ID") == "" {
		t.Skip("TEST_AZURE_TENANT_ID and TEST_AZURE_MANAGEMENT_GROUP_ID must be set")
	}
}

func testAccCloudconnectV2AzureRequirementsConfig(body string) string {
	return fmt.Sprintf(`
data "doit_cloudconnect_v2_azure_requirements" "this" {
%s
}
`, body)
}

// TestAccCloudconnectV2AzureRequirementsDataSource_Discovery lists the catalog: without
// a tenant and a management group there are no roles and no customer
// binding.
func TestAccCloudconnectV2AzureRequirementsDataSource_Discovery(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2AzureRequirementsConfig(""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("tenant_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("management_group_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("policy_version"), knownvalue.StringRegexp(regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`))),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("catalog_version"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("features"), nonEmptyList{}),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("features"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{"id": knownvalue.StringExact("advisor")})}),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("roles"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("identity").AtMapKey("kind"), knownvalue.StringExact("azure_service_principal")),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("identity").AtMapKey("application_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("identity").AtMapKey("customer_binding"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("artifacts"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"kind":                   knownvalue.StringExact("shell"),
							"requirements_satisfied": knownvalue.Bool(false),
						})}),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("follow_ups"), knownvalue.NotNull()),
				},
			},
		},
	})
}

// TestAccCloudconnectV2AzureRequirementsDataSource_ManagementGroup resolves two
// features for the test management group against a pinned snapshot.
func TestAccCloudconnectV2AzureRequirementsDataSource_ManagementGroup(t *testing.T) {
	tenantID := os.Getenv("TEST_AZURE_TENANT_ID")
	groupID := os.Getenv("TEST_AZURE_MANAGEMENT_GROUP_ID")
	config := testAccCloudconnectV2AzureRequirementsConfig(fmt.Sprintf(`
  tenant_id           = %q
  management_group_id = %q
  feature_ids         = ["advisor", "attribute"]
  policy_version      = %q
`, tenantID, groupID, testCloudconnectV2AzurePolicyVersion))
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2AzureRequirements_preCheckManagementGroup(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("tenant_id"), knownvalue.StringExact(tenantID)),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("management_group_id"), knownvalue.StringExact(groupID)),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("policy_version"), knownvalue.StringExact(testCloudconnectV2AzurePolicyVersion)),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("preconditions").AtMapKey("status"), knownvalue.StringExact("satisfied")),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("identity").AtMapKey("status"), knownvalue.StringExact("resolved")),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("identity").AtMapKey("application_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("identity").AtMapKey("customer_binding"),
						knownvalue.StringRegexp(regexp.MustCompile(`^doit-cloud-connect:[0-9a-f]{64}$`))),
					// Built-in role IDs are the same in every tenant.
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("roles"), knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							"name":               knownvalue.StringExact("Monitoring Reader"),
							"role_definition_id": knownvalue.StringExact("43d0d8ad-25c7-4714-9337-8ba259a9fe05"),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							"name":               knownvalue.StringExact("Reader"),
							"role_definition_id": knownvalue.StringExact("acdd72a7-3385-48ef-bd42-f606fba81ae7"),
						}),
					})),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("features"), knownvalue.ListPartial(map[int]knownvalue.Check{
						0: knownvalue.ObjectPartial(map[string]knownvalue.Check{"id": knownvalue.StringExact("advisor")}),
						1: knownvalue.ObjectPartial(map[string]knownvalue.Check{"id": knownvalue.StringExact("attribute")}),
					})),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("artifacts"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"kind":                   knownvalue.StringExact("shell"),
							"requirements_satisfied": knownvalue.Bool(true),
							"inline_content":         knownvalue.NotNull(),
						})}),
				},
			},
		},
	})
}

// TestAccCloudconnectV2AzureRequirementsDataSource_MixedCase keeps upper-cased ids as
// configured. The API matches them case-insensitively and echoes them as
// sent, and a second plan is empty.
func TestAccCloudconnectV2AzureRequirementsDataSource_MixedCase(t *testing.T) {
	tenantID := strings.ToUpper(os.Getenv("TEST_AZURE_TENANT_ID"))
	groupID := strings.ToUpper(os.Getenv("TEST_AZURE_MANAGEMENT_GROUP_ID"))
	config := testAccCloudconnectV2AzureRequirementsConfig(fmt.Sprintf(`
  tenant_id           = %q
  management_group_id = %q
  feature_ids         = ["advisor"]
`, tenantID, groupID))
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2AzureRequirements_preCheckManagementGroup(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("tenant_id"), knownvalue.StringExact(tenantID)),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("management_group_id"), knownvalue.StringExact(groupID)),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("identity").AtMapKey("customer_binding"), knownvalue.NotNull()),
				},
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccCloudconnectV2AzureRequirementsDataSource_PinnedPolicyVersion keeps a pinned
// policy_version on a discovery call.
func TestAccCloudconnectV2AzureRequirementsDataSource_PinnedPolicyVersion(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2AzureRequirementsConfig(fmt.Sprintf(`
  policy_version = %q
`, testCloudconnectV2AzurePolicyVersion)),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("policy_version"), knownvalue.StringExact(testCloudconnectV2AzurePolicyVersion)),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureRequirementsAddr, tfjsonpath.New("features"), nonEmptyList{}),
				},
			},
		},
	})
}
