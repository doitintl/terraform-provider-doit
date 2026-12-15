package provider_test

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// testAccCloudconnectAwsAccount_preCheck skips tests when the required
// CloudConnect AWS environment variables are not set.
func testAccCloudconnectAwsAccount_preCheck(t *testing.T) {
	t.Helper()
	testAccPreCheckFunc(t)()
	requireAccTestVars(t, "TEST_AWS_ACCOUNT_ID", "TEST_AWS_ROLE_ARN")
}

func testAccCloudconnectAwsAccountConfig_basic(accountID, roleArn string) string {
	return fmt.Sprintf(`
resource "doit_cloudconnect_aws_account" "this" {
  account_id       = %q
  role_arn         = %q
  enabled_features = []
}
`, accountID, roleArn)
}

func testAccCloudconnectAwsAccountConfig_withBucket(accountID, roleArn, bucket, region string) string {
	return fmt.Sprintf(`
resource "doit_cloudconnect_aws_account" "this" {
  account_id       = %q
  role_arn         = %q
  s3bucket         = %q
  s3bucket_region  = %q
  enabled_features = ["real-time-data"]
}
`, accountID, roleArn, bucket, region)
}

func TestAccCloudconnectAwsAccount_Basic(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_ACCOUNT_ID")
	roleArn := os.Getenv("TEST_AWS_ROLE_ARN")

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccCloudconnectAwsAccount_preCheck(t)
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with just account_id + role_arn
			{
				Config: testAccCloudconnectAwsAccountConfig_basic(accountID, roleArn),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_cloudconnect_aws_account.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("account_id"),
						knownvalue.StringExact(accountID)),
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("role_arn"),
						knownvalue.StringExact(roleArn)),
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("enabled_features"),
						knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("supported_features"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("time_linked"),
						knownvalue.NotNull()),
				},
			},
			// Step 2: Drift check — re-apply same config, expect no changes.
			{
				Config: testAccCloudconnectAwsAccountConfig_basic(accountID, roleArn),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccCloudconnectAwsAccount_WithS3Bucket(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_ACCOUNT_ID")
	roleArn := os.Getenv("TEST_AWS_ROLE_ARN")
	bucket := os.Getenv("TEST_AWS_S3_BUCKET")
	bucketRegion := os.Getenv("TEST_AWS_S3_BUCKET_REGION")

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccCloudconnectAwsAccount_preCheck(t)
			if os.Getenv("TEST_AWS_S3_BUCKET") == "" {
				t.Skip("TEST_AWS_S3_BUCKET not set")
			}
			if os.Getenv("TEST_AWS_S3_BUCKET_REGION") == "" {
				t.Skip("TEST_AWS_S3_BUCKET_REGION not set")
			}
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with all fields including bucket
			{
				Config: testAccCloudconnectAwsAccountConfig_withBucket(accountID, roleArn, bucket, bucketRegion),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_cloudconnect_aws_account.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("account_id"),
						knownvalue.StringExact(accountID)),
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("role_arn"),
						knownvalue.StringExact(roleArn)),
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("s3bucket"),
						knownvalue.StringExact(bucket)),
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("s3bucket_region"),
						knownvalue.StringExact(bucketRegion)),
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("supported_features"),
						knownvalue.NotNull()),
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("time_linked"),
						knownvalue.NotNull()),
				},
			},
			// Step 2: Drift check — re-apply same config, expect no changes.
			{
				Config: testAccCloudconnectAwsAccountConfig_withBucket(accountID, roleArn, bucket, bucketRegion),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccCloudconnectAwsAccount_Update(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_ACCOUNT_ID")
	roleArn := os.Getenv("TEST_AWS_ROLE_ARN")
	bucket := os.Getenv("TEST_AWS_S3_BUCKET")
	bucketRegion := os.Getenv("TEST_AWS_S3_BUCKET_REGION")

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccCloudconnectAwsAccount_preCheck(t)
			if os.Getenv("TEST_AWS_S3_BUCKET") == "" {
				t.Skip("TEST_AWS_S3_BUCKET not set")
			}
			if os.Getenv("TEST_AWS_S3_BUCKET_REGION") == "" {
				t.Skip("TEST_AWS_S3_BUCKET_REGION not set")
			}
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create with bucket
			{
				Config: testAccCloudconnectAwsAccountConfig_withBucket(accountID, roleArn, bucket, bucketRegion),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_cloudconnect_aws_account.this",
							plancheck.ResourceActionCreate,
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("s3bucket"),
						knownvalue.StringExact(bucket)),
					statecheck.ExpectKnownValue(
						"doit_cloudconnect_aws_account.this",
						tfjsonpath.New("s3bucket_region"),
						knownvalue.StringExact(bucketRegion)),
				},
			},
			// Step 2: Drift check — verify S3-present state is stable.
			{
				Config: testAccCloudconnectAwsAccountConfig_withBucket(accountID, roleArn, bucket, bucketRegion),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 3: Update to remove s3bucket + s3bucket_region
			{
				Config: testAccCloudconnectAwsAccountConfig_basic(accountID, roleArn),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectNonEmptyPlan(),
						plancheck.ExpectResourceAction(
							"doit_cloudconnect_aws_account.this",
							plancheck.ResourceActionUpdate,
						),
					},
				},
			},
			// Step 4: Drift check — re-apply same config, expect no changes.
			{
				Config: testAccCloudconnectAwsAccountConfig_basic(accountID, roleArn),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccCloudconnectAwsAccount_Import(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_ACCOUNT_ID")
	roleArn := os.Getenv("TEST_AWS_ROLE_ARN")

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccCloudconnectAwsAccount_preCheck(t)
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create
			{
				Config: testAccCloudconnectAwsAccountConfig_basic(accountID, roleArn),
			},
			// Step 2: Import
			{
				ResourceName:                         "doit_cloudconnect_aws_account.this",
				ImportState:                          true,
				ImportStateId:                        accountID,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "account_id",
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change.
			{
				ResourceName:    "doit_cloudconnect_aws_account.this",
				ImportStateId:   accountID,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			// Step 3: Drift check — re-apply config after import, expect no changes.
			{
				Config: testAccCloudconnectAwsAccountConfig_basic(accountID, roleArn),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// TestAccCloudconnectAwsAccount_Disappears verifies that Terraform correctly
// handles resources that are deleted outside of Terraform (externally deleted).
// This tests the Read method's 404 handling and RemoveResource call.
func TestAccCloudconnectAwsAccount_Disappears(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_ACCOUNT_ID")
	roleArn := os.Getenv("TEST_AWS_ROLE_ARN")

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccCloudconnectAwsAccount_preCheck(t)
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Create the resource and verify account_id
			{
				Config: testAccCloudconnectAwsAccountConfig_basic(accountID, roleArn),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"doit_cloudconnect_aws_account.this",
						"account_id",
						accountID,
					),
				),
			},
			// Step 2: Delete the resource via API, then verify Terraform detects the drift
			{
				PreConfig: func() {
					client := getAPIClient(t)
					resp, err := client.DeleteAccountRoleWithResponse(t.Context(), accountID)
					if err != nil {
						t.Fatalf("Failed to delete CloudConnect AWS account via API: %v", err)
					}
					if resp.StatusCode() != 200 && resp.StatusCode() != 204 && resp.StatusCode() != 404 {
						t.Fatalf("Expected 200, 204 or 404 from API, got %d: %s", resp.StatusCode(), string(resp.Body))
					}
				},
				Config:             testAccCloudconnectAwsAccountConfig_basic(accountID, roleArn),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true, // Should detect deletion and plan to recreate
			},
		},
	})
}

// testAccCloudconnectAwsAccountConfig_withUnknownS3 returns a config where
// s3bucket and s3bucket_region come from terraform_data outputs, making them
// unknown at plan time. This exercises the validator's unknown-handling.
func testAccCloudconnectAwsAccountConfig_withUnknownS3(accountID, roleArn string) string {
	return fmt.Sprintf(`
resource "terraform_data" "s3" {
  input = {
    bucket = "my-test-bucket"
    region = "us-east-1"
  }
}

resource "doit_cloudconnect_aws_account" "this" {
  account_id       = %q
  role_arn         = %q
  s3bucket         = terraform_data.s3.output.bucket
  s3bucket_region  = terraform_data.s3.output.region
  enabled_features = ["real-time-data"]
}
`, accountID, roleArn)
}

// TestAccCloudconnectAwsAccount_UnknownReferences verifies that the
// ConfigValidator does not reject configs where s3bucket and s3bucket_region
// are unknown at plan time (populated from another resource's output).
// This is a PlanOnly test — no API call is made.
func TestAccCloudconnectAwsAccount_UnknownReferences(t *testing.T) {
	accountID := os.Getenv("TEST_AWS_ACCOUNT_ID")
	roleArn := os.Getenv("TEST_AWS_ROLE_ARN")

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccCloudconnectAwsAccount_preCheck(t)
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Plan-only: s3bucket and s3bucket_region are unknown at plan time
			// because they reference terraform_data outputs. The validator must
			// not reject this config.
			{
				Config:             testAccCloudconnectAwsAccountConfig_withUnknownS3(accountID, roleArn),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// TestAccCloudconnectAwsAccount_FindingsFeatureRejected verifies that
// enabled_features rejects "findings" at validate time, and that an unknown
// element (a reference to a value not known until apply) is deferred instead.
// Both steps stop before any API call, so the test needs no AWS fixture.
func TestAccCloudconnectAwsAccount_FindingsFeatureRejected(t *testing.T) {
	const accountID = "123456789012"
	const roleArn = "arn:aws:iam::123456789012:role/DoiTRole"

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck: func() {
			testAccPreCheckFunc(t)()
		},
		TerraformVersionChecks: testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "doit_cloudconnect_aws_account" "this" {
  account_id       = %q
  role_arn         = %q
  enabled_features = ["findings"]
}
`, accountID, roleArn),
				PlanOnly: true,
				// Terraform wraps the diagnostic text across lines.
				ExpectError: regexp.MustCompile(`(?s)Unsupported\s+Feature\s+"findings".*cannot\s+be\s+enabled.*doit_cloudconnect_v2_aws_account`),
			},
			{
				Config: fmt.Sprintf(`
resource "terraform_data" "feature" {
  input = "findings"
}

resource "doit_cloudconnect_aws_account" "this" {
  account_id       = %q
  role_arn         = %q
  enabled_features = [terraform_data.feature.output]
}
`, accountID, roleArn),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}
