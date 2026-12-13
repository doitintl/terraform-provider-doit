package provider_test

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestAccCloudconnectV2GcpRequirementsDataSource_Discovery lists the catalog of a scope
// kind without a project. The permission lists are empty, not null.
func TestAccCloudconnectV2GcpRequirementsDataSource_Discovery(t *testing.T) {
	const addr = "data.doit_cloudconnect_v2_gcp_requirements.this"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: `
data "doit_cloudconnect_v2_gcp_requirements" "this" {
  scope_kind = "gcp_project"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("scope_kind"), knownvalue.StringExact("gcp_project")),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("organization_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("project_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("dataset_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("feature_ids"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("policy_version"), knownvalue.StringRegexp(regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`))),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("catalog_version"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("features"), nonEmptyList{}),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("features"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{"id": knownvalue.StringExact("core")})}),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("permissions"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("additional_scopes"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("identity").AtMapKey("kind"), knownvalue.StringExact("gcp_service_account")),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("identity").AtMapKey("impersonation_principal"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("identity").AtMapKey("customer_binding"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("artifacts"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"kind":                   knownvalue.StringExact("shell"),
							"requirements_satisfied": knownvalue.Bool(false),
						})}),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("follow_ups"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
		},
	})
}

func TestAccCloudconnectV2GcpRequirementsDataSource_Project(t *testing.T) {
	projectID := os.Getenv("TEST_GCP_PROJECT_ID")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccPreCheckFunc(t)()
			requireAccTestVars(t, "TEST_GCP_PROJECT_ID")
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "doit_cloudconnect_v2_gcp_requirements" "this" {
  scope_kind  = "gcp_project"
  project_id  = %[1]q
  feature_ids = ["core"]
}

# Pinning the version that was resolved returns the same requirements.
data "doit_cloudconnect_v2_gcp_requirements" "pinned" {
  scope_kind     = "gcp_project"
  project_id     = %[1]q
  feature_ids    = ["core"]
  policy_version = data.doit_cloudconnect_v2_gcp_requirements.this.policy_version
}
`, projectID),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.CompareValuePairs(
						"data.doit_cloudconnect_v2_gcp_requirements.this", tfjsonpath.New("policy_version"),
						"data.doit_cloudconnect_v2_gcp_requirements.pinned", tfjsonpath.New("policy_version"),
						compare.ValuesSame()),
					statecheck.CompareValuePairs(
						"data.doit_cloudconnect_v2_gcp_requirements.this", tfjsonpath.New("permissions"),
						"data.doit_cloudconnect_v2_gcp_requirements.pinned", tfjsonpath.New("permissions"),
						compare.ValuesSame()),
					statecheck.ExpectKnownValue("data.doit_cloudconnect_v2_gcp_requirements.this", tfjsonpath.New("catalog_version"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue("data.doit_cloudconnect_v2_gcp_requirements.this", tfjsonpath.New("features"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue("data.doit_cloudconnect_v2_gcp_requirements.this", tfjsonpath.New("artifacts"),
						knownvalue.NotNull()),
				},
			},
		},
	})
}
