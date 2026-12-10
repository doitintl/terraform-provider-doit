package provider_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	testCloudconnectV2AwsDataSourceAddr     = "data.doit_cloudconnect_v2_aws_account.this"
	testCloudconnectV2AwsListDataSourceAddr = "data.doit_cloudconnect_v2_aws_accounts.by_account"
)

// testAccCloudconnectV2AwsAccountDataSourcesConfig reads the connection that
// the resource config creates through both data sources. The list depends on
// the resource, so it is read after every change to it: its filter is known
// at plan time.
func testAccCloudconnectV2AwsAccountDataSourcesConfig(resourceConfig string) string {
	return resourceConfig + fmt.Sprintf(`
data "doit_cloudconnect_v2_aws_account" "this" {
  id = %[1]s.id
}

data "doit_cloudconnect_v2_aws_accounts" "by_account" {
  filter     = "accountId:${%[1]s.account_id}"
  depends_on = [%[1]s]
}
`, testCloudconnectV2AwsAddr)
}

// testCheckCloudconnectV2AwsDataSourceMatchesResource compares the attributes
// that do not change in the background. health, feature_verification,
// follow_ups, etag, revision, role_id, registration and catalog_version can
// change between the resource's read and the data source's, so they are not
// compared.
// at returns the data source's path of a resource attribute.
func testCheckCloudconnectV2AwsDataSourceMatchesResource(dataSourceAddr string, at func(name string) tfjsonpath.Path) []statecheck.StateCheck {
	var checks []statecheck.StateCheck
	for _, name := range []string{"id", "account_id", "role_arn", "binding_id", "feature_ids", "feature_inputs"} {
		checks = append(checks, statecheck.CompareValuePairs(
			testCloudconnectV2AwsAddr, tfjsonpath.New(name),
			dataSourceAddr, at(name),
			compare.ValuesSame(),
		))
	}
	return checks
}

// testCloudconnectV2AwsListItemPath is the path of an attribute of the list's
// first item.
func testCloudconnectV2AwsListItemPath(name string) tfjsonpath.Path {
	return tfjsonpath.New("items").AtSliceIndex(0).AtMapKey(name)
}

// TestAccCloudconnectV2AwsAccountDataSource creates a connection and reads it
// by id and through the list filtered by its account.
func TestAccCloudconnectV2AwsAccountDataSource(t *testing.T) {
	config := testAccCloudconnectV2AwsAccountDataSourcesConfig(testAccCloudconnectV2AwsAccountConfig(`["core"]`, ""))

	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(testCloudconnectV2AwsDataSourceAddr, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
		statecheck.ExpectKnownValue(testCloudconnectV2AwsDataSourceAddr, tfjsonpath.New("registered_via"), knownvalue.StringExact("api")),
		statecheck.ExpectKnownValue(testCloudconnectV2AwsListDataSourceAddr, tfjsonpath.New("items"), knownvalue.ListSizeExact(1)),
		statecheck.ExpectKnownValue(testCloudconnectV2AwsListDataSourceAddr, tfjsonpath.New("row_count"), knownvalue.Int64Exact(1)),
		statecheck.ExpectKnownValue(testCloudconnectV2AwsListDataSourceAddr, tfjsonpath.New("page_token"), knownvalue.Null()),
	}
	checks = append(checks, testCheckCloudconnectV2AwsDataSourceMatchesResource(testCloudconnectV2AwsDataSourceAddr, tfjsonpath.New)...)
	checks = append(checks, testCheckCloudconnectV2AwsDataSourceMatchesResource(testCloudconnectV2AwsListDataSourceAddr,
		testCloudconnectV2AwsListItemPath)...)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2AwsAccount_preCheck(t) },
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

// TestAccCloudconnectV2AwsAccountDataSource_RealTimeData reads the inputs of
// the real-time-data feature through both data sources.
func TestAccCloudconnectV2AwsAccountDataSource_RealTimeData(t *testing.T) {
	config := testAccCloudconnectV2AwsAccountDataSourcesConfig(
		testAccCloudconnectV2AwsAccountConfig(`["core", "real-time-data"]`, testAccCloudconnectV2AwsRealTimeDataInputs()))

	wantInputs := knownvalue.ObjectExact(map[string]knownvalue.Check{
		"real_time_data": knownvalue.ObjectExact(map[string]knownvalue.Check{
			"bucket_name":   knownvalue.StringExact(os.Getenv("TEST_AWS_S3_BUCKET")),
			"bucket_region": knownvalue.StringExact(os.Getenv("TEST_AWS_S3_BUCKET_REGION")),
		}),
	})
	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(testCloudconnectV2AwsDataSourceAddr, tfjsonpath.New("feature_inputs"), wantInputs),
		statecheck.ExpectKnownValue(testCloudconnectV2AwsListDataSourceAddr, testCloudconnectV2AwsListItemPath("feature_inputs"), wantInputs),
	}
	checks = append(checks, testCheckCloudconnectV2AwsDataSourceMatchesResource(testCloudconnectV2AwsDataSourceAddr, tfjsonpath.New)...)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2AwsAccount_preCheckRealTimeData(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            config,
				ConfigStateChecks: checks,
			},
		},
	})
}
