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

func TestAccCloudconnectV2GcpRequirementsDataSource_Project(t *testing.T) {
	projectID := os.Getenv("TEST_GCP_PROJECT_ID")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccPreCheckFunc(t)()
			if projectID == "" {
				t.Skip("TEST_GCP_PROJECT_ID not set")
			}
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
