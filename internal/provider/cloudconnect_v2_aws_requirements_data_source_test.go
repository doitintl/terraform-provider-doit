package provider_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// The requirements endpoint only reads, so these tests run in parallel with
// each other and with the doit_cloudconnect_v2_aws_account tests. They assert
// the shape of the result, not feature counts or policy contents, which
// change with the catalog.

const testCloudconnectV2AwsRequirementsAddr = "data.doit_cloudconnect_v2_aws_requirements.this"

// testCloudconnectV2AwsUnassociatedAccountID is an account that no tenant has
// (probed 2026-12-09: preconditions blocked with aws_asset_not_associated).
const testCloudconnectV2AwsUnassociatedAccountID = "111111111111"

func testAccCloudconnectV2AwsRequirements_preCheckAccount(t *testing.T) {
	t.Helper()
	testAccPreCheckFunc(t)()
	if os.Getenv("TEST_AWS_ACCOUNT_ID") == "" {
		t.Skip("TEST_AWS_ACCOUNT_ID not set")
	}
}

func testAccCloudconnectV2AwsRequirementsConfig(body string) string {
	return fmt.Sprintf(`
data "doit_cloudconnect_v2_aws_requirements" "this" {
%s
}
`, body)
}

// TestAccCloudconnectV2AwsRequirements_Core resolves the core feature for the
// test account, which is associated with the tenant.
func TestAccCloudconnectV2AwsRequirements_Core(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_ACCOUNT_ID")
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2AwsRequirements_preCheckAccount(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2AwsRequirementsConfig(fmt.Sprintf(`
  scope_kind  = "aws_account"
  account_id  = %q
  feature_ids = ["core"]
`, accountID)),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("scope_kind"), knownvalue.StringExact("aws_account")),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("account_id"), knownvalue.StringExact(accountID)),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("preconditions").AtMapKey("status"), knownvalue.StringExact("satisfied")),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("identity").AtMapKey("status"), knownvalue.StringExact("resolved")),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("identity").AtMapKey("role_name"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("identity").AtMapKey("external_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("trust_policy_document"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("inline_policies"), nonEmptyList{}),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("policies"), nonEmptyList{}),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("managed_policy_arns"), nonEmptyList{}),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("features"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"id":                     knownvalue.StringExact("core"),
							"requirements_satisfied": knownvalue.Bool(true),
						})}),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("artifacts"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"kind":   knownvalue.StringExact("terraform"),
							"source": knownvalue.NotNull(),
						})}),
					// Omitted: the latest snapshot's version.
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("policy_version"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("catalog_version"), knownvalue.NotNull()),
					// Not echoed for an account scope.
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("management_account_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("target_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
				},
			},
		},
	})
}

// TestAccCloudconnectV2AwsRequirements_RealTimeData resolves real-time-data
// with its bucket inputs.
func TestAccCloudconnectV2AwsRequirements_RealTimeData(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccCloudconnectV2AwsRequirements_preCheckAccount(t)
			if os.Getenv("TEST_AWS_S3_BUCKET") == "" || os.Getenv("TEST_AWS_S3_BUCKET_REGION") == "" {
				t.Skip("TEST_AWS_S3_BUCKET and TEST_AWS_S3_BUCKET_REGION must be set")
			}
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2AwsRequirementsConfig(fmt.Sprintf(`
  scope_kind  = "aws_account"
  account_id  = %q
  feature_ids = ["core", "real-time-data"]
  feature_inputs = {
    real_time_data = {
      bucket_name   = %q
      bucket_region = %q
    }
  }
`, os.Getenv("TEST_AWS_ACCOUNT_ID"), os.Getenv("TEST_AWS_S3_BUCKET"), os.Getenv("TEST_AWS_S3_BUCKET_REGION"))),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("features"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"id":                     knownvalue.StringExact("real-time-data"),
							"status":                 knownvalue.StringExact("available"),
							"requirements_satisfied": knownvalue.Bool(true),
						})}),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("policies"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"name": knownvalue.StringExact("real-time-data"),
						})}),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("feature_inputs").AtMapKey("real_time_data").AtMapKey("bucket_name"),
						knownvalue.StringExact(os.Getenv("TEST_AWS_S3_BUCKET"))),
				},
			},
		},
	})
}

// TestAccCloudconnectV2AwsRequirements_Discovery lists the catalog without an
// account. The policy lists are empty, not null.
func TestAccCloudconnectV2AwsRequirements_Discovery(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2AwsRequirementsConfig(`
  scope_kind = "aws_account"
`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("features"), nonEmptyList{}),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("trust_policy_document"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("account_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("feature_ids"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("inline_policies"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("policies"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("managed_policy_arns"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("auxiliary_roles"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("oidc_providers"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
		},
	})
}

// TestAccCloudconnectV2AwsRequirements_OrganizationDiscovery lists the
// catalog for an organization scope.
func TestAccCloudconnectV2AwsRequirements_OrganizationDiscovery(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2AwsRequirementsConfig(`
  scope_kind = "aws_organization"
`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("scope_kind"), knownvalue.StringExact("aws_organization")),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("features"), nonEmptyList{}),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("management_account_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("target_id"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("artifacts"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"kind":  knownvalue.StringExact("cloudformation"),
							"files": nonEmptyList{},
						})}),
				},
			},
		},
	})
}

// TestAccCloudconnectV2AwsRequirements_PinnedPolicyVersion resolves against
// an older policy snapshot.
func TestAccCloudconnectV2AwsRequirements_PinnedPolicyVersion(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2AwsRequirements_preCheckAccount(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2AwsRequirementsConfig(fmt.Sprintf(`
  scope_kind     = "aws_account"
  account_id     = %q
  feature_ids    = ["core"]
  policy_version = "2026-12-01"
`, os.Getenv("TEST_AWS_ACCOUNT_ID"))),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("policy_version"), knownvalue.StringExact("2026-12-01")),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("policies"), nonEmptyList{}),
				},
			},
		},
	})
}

// TestAccCloudconnectV2AwsRequirements_UnassociatedAccount resolves an
// account the tenant does not have: the preconditions are blocked.
func TestAccCloudconnectV2AwsRequirements_UnassociatedAccount(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudconnectV2AwsRequirementsConfig(fmt.Sprintf(`
  scope_kind  = "aws_account"
  account_id  = %q
  feature_ids = ["core"]
`, testCloudconnectV2AwsUnassociatedAccountID)),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("preconditions").AtMapKey("status"), knownvalue.StringExact("blocked")),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("preconditions").AtMapKey("findings"),
						anyListElement{knownvalue.ObjectPartial(map[string]knownvalue.Check{
							"code": knownvalue.StringExact("aws_asset_not_associated"),
						})}),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsRequirementsAddr, tfjsonpath.New("variant"), knownvalue.Null()),
				},
			},
		},
	})
}

// nonEmptyList passes for a list with at least one element.
type nonEmptyList struct{}

func (nonEmptyList) CheckValue(other any) error {
	list, ok := other.([]any)
	if !ok {
		return fmt.Errorf("expected []any value for nonEmptyList check, got: %T", other)
	}
	if len(list) == 0 {
		return fmt.Errorf("expected a non-empty list")
	}
	return nil
}

func (nonEmptyList) String() string { return "non-empty list" }

// anyListElement passes when at least one element of a list passes check.
type anyListElement struct {
	check knownvalue.Check
}

func (c anyListElement) CheckValue(other any) error {
	list, ok := other.([]any)
	if !ok {
		return fmt.Errorf("expected []any value for anyListElement check, got: %T", other)
	}
	for _, element := range list {
		if c.check.CheckValue(element) == nil {
			return nil
		}
	}
	return fmt.Errorf("no element of the list matches %s", c.check)
}

func (c anyListElement) String() string { return "any element: " + c.check.String() }
