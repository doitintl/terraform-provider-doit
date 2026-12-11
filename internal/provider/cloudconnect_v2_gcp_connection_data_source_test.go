package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	testCloudconnectV2GcpDataSourceAddr     = "data.doit_cloudconnect_v2_gcp_connection.this"
	testCloudconnectV2GcpListDataSourceAddr = "data.doit_cloudconnect_v2_gcp_connections.by_scope"
	testCloudconnectV2GcpListByFeatureAddr  = "data.doit_cloudconnect_v2_gcp_connections.by_scope_and_feature"
)

// testAccCloudconnectV2GcpConnectionDataSourcesConfig reads the connection
// that the resource config creates through both data sources. scopeFilter
// selects the connection's scope, for example
// scopeKind:gcp_project|projectId:<project>. The lists depend on the resource,
// so they are read after every change to it: their filters are known at plan
// time.
func testAccCloudconnectV2GcpConnectionDataSourcesConfig(resourceConfig, scopeFilter, feature string) string {
	return resourceConfig + fmt.Sprintf(`
data "doit_cloudconnect_v2_gcp_connection" "this" {
  id = %[1]s.id
}

data "doit_cloudconnect_v2_gcp_connections" "by_scope" {
  filter     = %[2]q
  depends_on = [%[1]s]
}

data "doit_cloudconnect_v2_gcp_connections" "by_scope_and_feature" {
  filter     = "%[2]s|featureIds:%[3]s"
  depends_on = [%[1]s]
}
`, testAccGcpConnection, scopeFilter, feature)
}

// testCheckCloudconnectV2GcpDataSourceMatchesResource compares the attributes
// that do not change in the background. health, feature_verification,
// follow_ups, etag, revision, registration, baseline_checks, catalog_version,
// role_id and client_user_agent can change between the resource's read and
// the data source's, so they are not compared. at returns the data source's
// path of a resource attribute.
func testCheckCloudconnectV2GcpDataSourceMatchesResource(dataSourceAddr string, at func(name string) tfjsonpath.Path) []statecheck.StateCheck {
	var checks []statecheck.StateCheck
	for _, name := range []string{
		"id", "scope_kind", "organization_id", "project_id", "dataset_id", "service_account",
		"binding_id", "feature_ids", "feature_inputs", "registered_via",
	} {
		checks = append(checks, statecheck.CompareValuePairs(
			testAccGcpConnection, tfjsonpath.New(name),
			dataSourceAddr, at(name),
			compare.ValuesSame(),
		))
	}
	return checks
}

// testCloudconnectV2GcpListItemPath is the path of an attribute of the list's
// first item.
func testCloudconnectV2GcpListItemPath(name string) tfjsonpath.Path {
	return tfjsonpath.New("items").AtSliceIndex(0).AtMapKey(name)
}

// testCheckCloudconnectV2GcpListsFindConnection checks that both lists find
// exactly the resource's connection.
func testCheckCloudconnectV2GcpListsFindConnection() []statecheck.StateCheck {
	var checks []statecheck.StateCheck
	for _, addr := range []string{testCloudconnectV2GcpListDataSourceAddr, testCloudconnectV2GcpListByFeatureAddr} {
		checks = append(checks,
			statecheck.ExpectKnownValue(addr, tfjsonpath.New("items"), knownvalue.ListSizeExact(1)),
			statecheck.ExpectKnownValue(addr, tfjsonpath.New("row_count"), knownvalue.Int64Exact(1)),
			statecheck.ExpectKnownValue(addr, tfjsonpath.New("page_token"), knownvalue.Null()),
			statecheck.CompareValuePairs(
				testAccGcpConnection, tfjsonpath.New("id"),
				addr, testCloudconnectV2GcpListItemPath("id"),
				compare.ValuesSame(),
			),
		)
	}
	return checks
}

// TestAccCloudconnectV2GcpConnectionDataSource creates a project connection
// and reads it by id and through the list filtered by its project, alone,
// together with a feature, and with the project ID's `-` percent-encoded,
// which the API decodes.
func TestAccCloudconnectV2GcpConnectionDataSource(t *testing.T) {
	const escapedAddr = "data.doit_cloudconnect_v2_gcp_connections.by_escaped_project"
	config := testAccCloudconnectV2GcpConnectionDataSourcesConfig(
		testAccCloudconnectV2GcpConnectionConfig(`["core"]`, ""),
		"scopeKind:gcp_project|projectId:${"+testAccGcpConnection+".project_id}", "core") + fmt.Sprintf(`
data "doit_cloudconnect_v2_gcp_connections" "by_escaped_project" {
  filter     = "scopeKind:gcp_project|projectId:${replace(%[1]s.project_id, "-", "%%2D")}"
  depends_on = [%[1]s]
}
`, testAccGcpConnection)

	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(testCloudconnectV2GcpDataSourceAddr, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
		statecheck.ExpectKnownValue(testCloudconnectV2GcpDataSourceAddr, tfjsonpath.New("registered_via"), knownvalue.StringExact("api")),
		statecheck.ExpectKnownValue(testCloudconnectV2GcpDataSourceAddr, tfjsonpath.New("registration").AtMapKey("status"),
			knownvalue.StringExact("registered")),
	}
	checks = append(checks, testCheckCloudconnectV2GcpListsFindConnection()...)
	checks = append(checks,
		statecheck.ExpectKnownValue(escapedAddr, tfjsonpath.New("items"), knownvalue.ListSizeExact(1)),
		statecheck.CompareValuePairs(
			testAccGcpConnection, tfjsonpath.New("id"),
			escapedAddr, testCloudconnectV2GcpListItemPath("id"),
			compare.ValuesSame(),
		),
	)
	checks = append(checks, testCheckCloudconnectV2GcpDataSourceMatchesResource(testCloudconnectV2GcpDataSourceAddr, tfjsonpath.New)...)
	checks = append(checks, testCheckCloudconnectV2GcpDataSourceMatchesResource(testCloudconnectV2GcpListDataSourceAddr,
		testCloudconnectV2GcpListItemPath)...)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per service account
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2GcpConnection_preCheck(t) },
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

// TestAccCloudconnectV2GcpConnectionDataSource_FeatureInputs reads the inputs
// of the bigquery-finops feature, which only the organization scope offers,
// through both data sources.
func TestAccCloudconnectV2GcpConnectionDataSource_FeatureInputs(t *testing.T) {
	config := testAccCloudconnectV2GcpConnectionDataSourcesConfig(
		testAccCloudconnectV2GcpOrganizationConnectionConfig(`["core", "bigquery-finops"]`, testAccGcpFeatureInputs("EU")),
		"scopeKind:gcp_organization|organizationId:${"+testAccGcpConnection+".organization_id}", "bigquery-finops")

	wantInputs := knownvalue.ObjectExact(map[string]knownvalue.Check{
		"bigquery_finops": knownvalue.ObjectExact(map[string]knownvalue.Check{
			"location": knownvalue.StringExact("EU"),
		}),
	})
	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(testCloudconnectV2GcpDataSourceAddr, tfjsonpath.New("feature_inputs"), wantInputs),
		statecheck.ExpectKnownValue(testCloudconnectV2GcpListDataSourceAddr, testCloudconnectV2GcpListItemPath("feature_inputs"), wantInputs),
	}
	checks = append(checks, testCheckCloudconnectV2GcpListsFindConnection()...)
	checks = append(checks, testCheckCloudconnectV2GcpDataSourceMatchesResource(testCloudconnectV2GcpDataSourceAddr, tfjsonpath.New)...)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one connection per service account
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2GcpOrganizationConnection_preCheck(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            config,
				ConfigStateChecks: checks,
			},
		},
	})
}

// TestAccCloudconnectV2GcpConnectionDataSource_ExistingConnection reads the
// first of the tenant's existing connections through the list and by its id,
// and compares the attributes that do not change in the background. It needs
// no Google Cloud fixture and does not assert the connection's contents.
func TestAccCloudconnectV2GcpConnectionDataSource_ExistingConnection(t *testing.T) {
	if probe := getCloudconnectV2GcpConnectionsProbe(t); probe.count < 1 {
		t.Skip("Need a Google Cloud connection on the tenant")
	}
	const (
		list   = "data.doit_cloudconnect_v2_gcp_connections.first"
		byID   = "data.doit_cloudconnect_v2_gcp_connection.first"
		config = `
data "doit_cloudconnect_v2_gcp_connections" "first" {
  max_results = 1
}

data "doit_cloudconnect_v2_gcp_connection" "first" {
  id = data.doit_cloudconnect_v2_gcp_connections.first.items[0].id
}
`
	)
	var checks []statecheck.StateCheck
	for _, name := range []string{
		"id", "scope_kind", "organization_id", "project_id", "dataset_id", "service_account",
		"binding_id", "feature_ids", "feature_inputs", "registered_via",
	} {
		checks = append(checks, statecheck.CompareValuePairs(
			list, testCloudconnectV2GcpListItemPath(name),
			byID, tfjsonpath.New(name),
			compare.ValuesSame(),
		))
	}
	checks = append(checks,
		statecheck.ExpectKnownValue(byID, tfjsonpath.New("scope_kind"), knownvalue.NotNull()),
		statecheck.ExpectKnownValue(byID, tfjsonpath.New("follow_ups"), knownvalue.NotNull()),
	)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:            config,
				ConfigStateChecks: checks,
			},
		},
	})
}
