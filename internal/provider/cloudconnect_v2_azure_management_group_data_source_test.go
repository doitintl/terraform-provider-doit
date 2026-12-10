package provider_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	testCloudconnectV2AzureDataSourceAddr      = "data.doit_cloudconnect_v2_azure_management_group.this"
	testCloudconnectV2AzureListDataSourceAddr  = "data.doit_cloudconnect_v2_azure_management_groups.by_tenant"
	testCloudconnectV2AzureListUpperCaseAddr   = "data.doit_cloudconnect_v2_azure_management_groups.by_tenant_upper_case"
	testCloudconnectV2AzureListByFeatureGroups = "data.doit_cloudconnect_v2_azure_management_groups.by_group_and_feature"
)

// testAccCloudconnectV2AzureManagementGroupDataSourcesConfig reads the
// connection that the resource config creates through both data sources. The
// lists depend on the resource, so they are read after every change to it:
// their filters are known at plan time. The API compares tenantId and
// managementGroupId ignoring case, so an upper-case filter finds the
// connection too.
func testAccCloudconnectV2AzureManagementGroupDataSourcesConfig(resourceConfig string) string {
	return resourceConfig + fmt.Sprintf(`
data "doit_cloudconnect_v2_azure_management_group" "this" {
  id = %[1]s.id
}

data "doit_cloudconnect_v2_azure_management_groups" "by_tenant" {
  filter     = "tenantId:${%[1]s.tenant_id}"
  depends_on = [%[1]s]
}

data "doit_cloudconnect_v2_azure_management_groups" "by_tenant_upper_case" {
  filter     = "tenantId:${upper(%[1]s.tenant_id)}"
  depends_on = [%[1]s]
}

data "doit_cloudconnect_v2_azure_management_groups" "by_group_and_feature" {
  filter     = "managementGroupId:${%[1]s.management_group_id}|featureIds:advisor"
  depends_on = [%[1]s]
}
`, testCloudconnectV2AzureAddr)
}

// testCheckCloudconnectV2AzureDataSourceMatchesResource compares the
// attributes that do not change in the background. feature_verification,
// follow_ups, etag, revision, registration and catalog_version can change
// between the resource's read and the data source's, so they are not
// compared. at returns the data source's path of a resource attribute.
func testCheckCloudconnectV2AzureDataSourceMatchesResource(dataSourceAddr string, at func(name string) tfjsonpath.Path) []statecheck.StateCheck {
	var checks []statecheck.StateCheck
	for _, name := range []string{"id", "tenant_id", "management_group_id", "binding_id", "feature_ids", "registered_via"} {
		checks = append(checks, statecheck.CompareValuePairs(
			testCloudconnectV2AzureAddr, tfjsonpath.New(name),
			dataSourceAddr, at(name),
			compare.ValuesSame(),
		))
	}
	return checks
}

// testCloudconnectV2AzureListItemPath is the path of an attribute of the
// list's first item.
func testCloudconnectV2AzureListItemPath(name string) tfjsonpath.Path {
	return tfjsonpath.New("items").AtSliceIndex(0).AtMapKey(name)
}

// TestAccOnboardingAzureCloudconnectManagementGroupDataSource creates a
// connection and reads it by id and through the list filtered by its tenant
// (in the configured and in upper case) and by its management group and a
// feature.
func TestAccOnboardingAzureCloudconnectManagementGroupDataSource(t *testing.T) {
	tenantID := strings.ToLower(os.Getenv("TEST_AZURE_TENANT_ID"))
	groupID := strings.ToLower(os.Getenv("TEST_AZURE_MANAGEMENT_GROUP_ID"))
	config := testAccCloudconnectV2AzureManagementGroupDataSourcesConfig(
		testAccCloudconnectV2AzureManagementGroupConfig(tenantID, groupID, `["advisor"]`))

	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(testCloudconnectV2AzureDataSourceAddr, tfjsonpath.New("registered_via"), knownvalue.StringExact("api")),
		statecheck.ExpectKnownValue(testCloudconnectV2AzureDataSourceAddr, tfjsonpath.New("registration").AtMapKey("status"),
			knownvalue.StringExact("registered")),
	}
	for _, addr := range []string{
		testCloudconnectV2AzureListDataSourceAddr, testCloudconnectV2AzureListUpperCaseAddr, testCloudconnectV2AzureListByFeatureGroups,
	} {
		checks = append(checks,
			statecheck.ExpectKnownValue(addr, tfjsonpath.New("items"), knownvalue.ListSizeExact(1)),
			statecheck.ExpectKnownValue(addr, tfjsonpath.New("row_count"), knownvalue.Int64Exact(1)),
			statecheck.ExpectKnownValue(addr, tfjsonpath.New("page_token"), knownvalue.Null()),
			statecheck.CompareValuePairs(
				testCloudconnectV2AzureAddr, tfjsonpath.New("id"),
				addr, testCloudconnectV2AzureListItemPath("id"),
				compare.ValuesSame(),
			),
		)
	}
	checks = append(checks, testCheckCloudconnectV2AzureDataSourceMatchesResource(testCloudconnectV2AzureDataSourceAddr, tfjsonpath.New)...)
	checks = append(checks, testCheckCloudconnectV2AzureDataSourceMatchesResource(testCloudconnectV2AzureListDataSourceAddr,
		testCloudconnectV2AzureListItemPath)...)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per Azure tenant
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccCloudconnectAzureManagementGroup_preCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            config,
				ConfigStateChecks: checks,
			},
			expectEmptyPlanStep(config),
		},
	})
}
