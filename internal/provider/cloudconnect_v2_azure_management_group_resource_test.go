package provider_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// An Azure tenant can have one management group connection, across all DoiT
// customers, so these tests are sequential: they all connect the tenant of
// TEST_AZURE_TENANT_ID. The tenant must not be connected to another DoiT
// customer, and DoiT's application needs Reader at the management groups,
// assigned with the customer binding as description (the setup script of the
// requirements API does that). The binding belongs to one DoiT customer, so
// the tests run with that customer's token: they are onboarding acceptance
// tests (see onboarding_acc_test.go), not part of the main suite.

const testCloudconnectV2AzureAddr = "doit_cloudconnect_v2_azure_management_group.this"

func testAccCloudconnectAzureManagementGroup_preCheck(t *testing.T, vars ...string) func() {
	return testAccOnboardingPreCheck(t, "Azure",
		append([]string{"TEST_AZURE_TENANT_ID", "TEST_AZURE_MANAGEMENT_GROUP_ID"}, vars...)...)
}

func testAccCloudconnectV2AzureManagementGroupConfig(tenantID, managementGroupID, features string) string {
	return fmt.Sprintf(`
resource "doit_cloudconnect_v2_azure_management_group" "this" {
  tenant_id           = %q
  management_group_id = %q
  feature_ids         = %s
}
`, tenantID, managementGroupID, features)
}

// TestAccOnboardingAzureCloudconnectManagementGroup_Basic creates a connection,
// changes its features, and imports it.
func TestAccOnboardingAzureCloudconnectManagementGroup_Basic(t *testing.T) {
	tenantID := strings.ToLower(os.Getenv("TEST_AZURE_TENANT_ID"))
	groupID := strings.ToLower(os.Getenv("TEST_AZURE_MANAGEMENT_GROUP_ID"))
	advisor := testAccCloudconnectV2AzureManagementGroupConfig(tenantID, groupID, `["advisor"]`)
	// advisor and composer both need only Reader.
	advisorComposer := testAccCloudconnectV2AzureManagementGroupConfig(tenantID, groupID, `["advisor", "composer"]`)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per Azure tenant
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccCloudconnectAzureManagementGroup_preCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: advisor,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCloudconnectV2AzureAddr, plancheck.ResourceActionCreate),
						plancheck.ExpectUnknownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("catalog_version")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("tenant_id"), knownvalue.StringExact(tenantID)),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("management_group_id"), knownvalue.StringExact(groupID)),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("feature_ids"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("advisor")})),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("etag"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("catalog_version"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("registered_via"), knownvalue.StringExact("api")),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("registration").AtMapKey("status"),
						knownvalue.StringExact("registered")),
				},
			},
			expectEmptyPlanStep(advisor),
			{
				Config: advisorComposer,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCloudconnectV2AzureAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("etag")),
						plancheck.ExpectUnknownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("revision")),
						plancheck.ExpectUnknownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("catalog_version")),
						plancheck.ExpectUnknownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("registration")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("feature_ids"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("advisor"), knownvalue.StringExact("composer")})),
				},
			},
			expectEmptyPlanStep(advisorComposer),
			{
				ResourceName:      testCloudconnectV2AzureAddr,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:    testCloudconnectV2AzureAddr,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// TestAccOnboardingAzureCloudconnectManagementGroup_MixedCase: the API stores the ids
// in lower case. A configuration that spells them in upper or mixed case keeps
// its spelling, plans no change after a refresh, and a change in case only
// updates in place instead of replacing the connection.
func TestAccOnboardingAzureCloudconnectManagementGroup_MixedCase(t *testing.T) {
	tenantID := strings.ToUpper(os.Getenv("TEST_AZURE_TENANT_ID"))
	groupID := strings.ToUpper(os.Getenv("TEST_AZURE_MANAGEMENT_GROUP_ID"))
	upper := testAccCloudconnectV2AzureManagementGroupConfig(tenantID, groupID, `["advisor"]`)
	lower := testAccCloudconnectV2AzureManagementGroupConfig(strings.ToLower(tenantID), strings.ToLower(groupID), `["advisor"]`)

	// The case-only update neither replaces the connection (same id) nor
	// writes to it (same etag: a PATCH would change the revision).
	sameID := statecheck.CompareValue(compare.ValuesSame())
	sameEtag := statecheck.CompareValue(compare.ValuesSame())

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per Azure tenant
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccCloudconnectAzureManagementGroup_preCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: upper,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("tenant_id"), knownvalue.StringExact(tenantID)),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("management_group_id"), knownvalue.StringExact(groupID)),
					sameID.AddStateValue(testCloudconnectV2AzureAddr, tfjsonpath.New("id")),
					sameEtag.AddStateValue(testCloudconnectV2AzureAddr, tfjsonpath.New("etag")),
				},
			},
			// The refresh reads the ids in lower case; the plan stays empty.
			expectEmptyPlanStep(upper),
			{
				Config: lower,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCloudconnectV2AzureAddr, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("tenant_id"),
						knownvalue.StringExact(strings.ToLower(tenantID))),
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("management_group_id"),
						knownvalue.StringExact(strings.ToLower(groupID))),
					sameID.AddStateValue(testCloudconnectV2AzureAddr, tfjsonpath.New("id")),
					sameEtag.AddStateValue(testCloudconnectV2AzureAddr, tfjsonpath.New("etag")),
				},
			},
			expectEmptyPlanStep(lower),
		},
	})
}

// TestAccOnboardingAzureCloudconnectManagementGroup_Replace changes the management
// group within the tenant. The tenant can have one connection, so the
// replacement must delete the old connection before it creates the new one.
func TestAccOnboardingAzureCloudconnectManagementGroup_Replace(t *testing.T) {
	tenantID := strings.ToLower(os.Getenv("TEST_AZURE_TENANT_ID"))
	first := testAccCloudconnectV2AzureManagementGroupConfig(tenantID,
		strings.ToLower(os.Getenv("TEST_AZURE_MANAGEMENT_GROUP_ID")), `["advisor"]`)
	second := testAccCloudconnectV2AzureManagementGroupConfig(tenantID,
		strings.ToLower(os.Getenv("TEST_AZURE_MANAGEMENT_GROUP_ID_2")), `["advisor"]`)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per Azure tenant
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccCloudconnectAzureManagementGroup_preCheck(t, "TEST_AZURE_MANAGEMENT_GROUP_ID_2"),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: first},
			{
				Config: second,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCloudconnectV2AzureAddr, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AzureAddr, tfjsonpath.New("management_group_id"),
						knownvalue.StringExact(strings.ToLower(os.Getenv("TEST_AZURE_MANAGEMENT_GROUP_ID_2")))),
				},
			},
			expectEmptyPlanStep(second),
		},
	})
}
