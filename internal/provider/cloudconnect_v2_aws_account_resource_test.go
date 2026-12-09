package provider_test

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// The v2 tests use the account of the v1 tests (TEST_AWS_ACCOUNT_ID). Both
// API versions manage the same connection, so these tests are sequential, like
// the v1 ones: a parallel run would create the connection twice.

const testCloudconnectV2AwsAddr = "doit_cloudconnect_v2_aws_account.this"

func testAccCloudconnectV2AwsAccount_preCheck(t *testing.T) {
	t.Helper()
	testAccCloudconnectAwsAccount_preCheck(t)
}

func testAccCloudconnectV2AwsAccount_preCheckRealTimeData(t *testing.T) {
	t.Helper()
	testAccCloudconnectV2AwsAccount_preCheck(t)
	if os.Getenv("TEST_AWS_S3_BUCKET") == "" || os.Getenv("TEST_AWS_S3_BUCKET_REGION") == "" {
		t.Skip("TEST_AWS_S3_BUCKET and TEST_AWS_S3_BUCKET_REGION must be set")
	}
}

func testAccCloudconnectV2AwsAccountConfig(features string, extra string) string {
	return fmt.Sprintf(`
resource "doit_cloudconnect_v2_aws_account" "this" {
  account_id  = %q
  role_arn    = %q
  feature_ids = %s
%s
}
`, os.Getenv("TEST_AWS_ACCOUNT_ID"), os.Getenv("TEST_AWS_ROLE_ARN"), features, extra)
}

func testAccCloudconnectV2AwsRealTimeDataInputs() string {
	return fmt.Sprintf(`
  feature_inputs = {
    real_time_data = {
      bucket_name   = %q
      bucket_region = %q
    }
  }`, os.Getenv("TEST_AWS_S3_BUCKET"), os.Getenv("TEST_AWS_S3_BUCKET_REGION"))
}

// TestAccCloudconnectV2AwsAccount_Basic creates a connection without feature
// inputs, adds a feature, and imports it.
func TestAccCloudconnectV2AwsAccount_Basic(t *testing.T) {
	core := testAccCloudconnectV2AwsAccountConfig(`["core"]`, "")
	coreQuotas := testAccCloudconnectV2AwsAccountConfig(`["core", "quotas"]`, "")

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2AwsAccount_preCheck(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: core,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCloudconnectV2AwsAddr, plancheck.ResourceActionCreate),
						// The omitted block plans null, not unknown.
						plancheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
						plancheck.ExpectUnknownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("catalog_version")),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("account_id"),
						knownvalue.StringExact(os.Getenv("TEST_AWS_ACCOUNT_ID"))),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_ids"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("core")})),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("etag"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("catalog_version"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("registered_via"), knownvalue.StringExact("api")),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("registration").AtMapKey("status"),
						knownvalue.StringExact("registered")),
				},
			},
			expectEmptyPlanStep(core),
			{
				Config: coreQuotas,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCloudconnectV2AwsAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("etag")),
						plancheck.ExpectUnknownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("revision")),
						plancheck.ExpectUnknownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("catalog_version")),
						plancheck.ExpectUnknownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("role_id")),
						plancheck.ExpectUnknownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("registration")),
						plancheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_ids"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("core"), knownvalue.StringExact("quotas")})),
				},
				Check: testAccCheckCloudconnectV2AwsEtagCurrent(t),
			},
			expectEmptyPlanStep(coreQuotas),
			{
				ResourceName:      testCloudconnectV2AwsAddr,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:    testCloudconnectV2AwsAddr,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// TestAccCloudconnectV2AwsAccount_RealTimeData adds and removes the
// real-time-data feature together with its inputs. Removing the inputs block
// must clear the stored inputs in one apply.
func TestAccCloudconnectV2AwsAccount_RealTimeData(t *testing.T) {
	withInputs := testAccCloudconnectV2AwsAccountConfig(`["core", "real-time-data"]`, testAccCloudconnectV2AwsRealTimeDataInputs())
	without := testAccCloudconnectV2AwsAccountConfig(`["core"]`, "")
	inputsCheck := knownvalue.ObjectExact(map[string]knownvalue.Check{
		"real_time_data": knownvalue.ObjectExact(map[string]knownvalue.Check{
			"bucket_name":   knownvalue.StringExact(os.Getenv("TEST_AWS_S3_BUCKET")),
			"bucket_region": knownvalue.StringExact(os.Getenv("TEST_AWS_S3_BUCKET_REGION")),
		}),
	})

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2AwsAccount_preCheckRealTimeData(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: withInputs,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_inputs"), inputsCheck),
				},
			},
			expectEmptyPlanStep(withInputs),
			// Removing the feature and its inputs in one step: feature_ids
			// changes too, so the plan of feature_inputs comes from its modifier.
			{
				Config: without,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCloudconnectV2AwsAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_inputs"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_ids"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("core")})),
				},
			},
			expectEmptyPlanStep(without),
			// Adding them back on an existing connection.
			{
				Config: withInputs,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testCloudconnectV2AwsAddr, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_inputs"), inputsCheck),
				},
			},
			expectEmptyPlanStep(withInputs),
			{
				ResourceName:      testCloudconnectV2AwsAddr,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:    testCloudconnectV2AwsAddr,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// TestAccCloudconnectV2AwsAccount_EmptyFeatureInputsRejected: a feature_inputs
// block without inputs fails at plan time. The API stores it as no inputs, so
// the block would otherwise show a change on every plan. This covers removing
// real_time_data together with "real-time-data" while keeping the block, and
// creating with an empty block. Nothing is created, so it runs in parallel.
func TestAccCloudconnectV2AwsAccount_EmptyFeatureInputsRejected(t *testing.T) {
	config := func(features, inputs string) string {
		return fmt.Sprintf(`
resource "doit_cloudconnect_v2_aws_account" "this" {
  account_id     = "123456789012"
  role_arn       = "arn:aws:iam::123456789012:role/doitintl_dci_cloudconnect"
  feature_ids    = %s
  feature_inputs = %s
}
`, features, inputs)
	}
	emptyError := regexp.MustCompile(`Empty Feature Inputs`)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: config(`["core"]`, `{}`), PlanOnly: true, ExpectError: emptyError},
			{Config: config(`["core"]`, `{ real_time_data = null }`), PlanOnly: true, ExpectError: emptyError},
			{Config: config(`["core", "real-time-data"]`, `{}`), PlanOnly: true, ExpectError: emptyError},
		},
	})
}

// TestAccCloudconnectV2AwsAccount_UnknownReferences plans configurations
// whose feature IDs or inputs are unknown until apply (references to
// terraform_data outputs). The validator, the feature_inputs modifiers and
// ModifyPlan must defer instead of rejecting them. Nothing is created, so it
// runs in parallel.
func TestAccCloudconnectV2AwsAccount_UnknownReferences(t *testing.T) {
	config := func(features, inputs string) string {
		return fmt.Sprintf(`
resource "terraform_data" "feature" {
  input = "real-time-data"
}

resource "terraform_data" "bucket" {
  input = {
    bucket_name   = "my-cloudtrail-bucket"
    bucket_region = "us-east-1"
  }
}

resource "doit_cloudconnect_v2_aws_account" "this" {
  account_id     = "123456789012"
  role_arn       = "arn:aws:iam::123456789012:role/doitintl_dci_cloudconnect"
  feature_ids    = %s
  feature_inputs = %s
}
`, features, inputs)
	}
	concreteInputs := `{ real_time_data = { bucket_name = "my-cloudtrail-bucket", bucket_region = "us-east-1" } }`

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// An unknown feature ID next to concrete inputs: it may be real-time-data.
			{Config: config(`["core", terraform_data.feature.output]`, concreteInputs), PlanOnly: true, ExpectNonEmptyPlan: true},
			// Concrete features with unknown bucket leaves.
			{
				Config: config(`["core", "real-time-data"]`,
					`{ real_time_data = { bucket_name = terraform_data.bucket.output.bucket_name, bucket_region = terraform_data.bucket.output.bucket_region } }`),
				PlanOnly: true, ExpectNonEmptyPlan: true,
			},
			// Concrete features with an unknown real_time_data object.
			{Config: config(`["core", "real-time-data"]`, `{ real_time_data = terraform_data.bucket.output }`), PlanOnly: true, ExpectNonEmptyPlan: true},
		},
	})
}

// TestAccCloudconnectV2AwsAccount_IgnoreChanges: the real-time-data rule is
// decided on the planned values, so lifecycle.ignore_changes does not trip it.
// With feature_inputs ignored, a configuration that omits the stored inputs
// plans no change. With feature_ids ignored, adding inputs while the stored
// features stay core-only is rejected at plan time: the PATCH would keep the
// features and the API would drop the inputs.
func TestAccCloudconnectV2AwsAccount_IgnoreChanges(t *testing.T) {
	withInputs := testAccCloudconnectV2AwsAccountConfig(`["core", "real-time-data"]`, testAccCloudconnectV2AwsRealTimeDataInputs())
	inputsIgnored := testAccCloudconnectV2AwsAccountConfig(`["core", "real-time-data"]`, `
  lifecycle {
    ignore_changes = [feature_inputs]
  }`)
	core := testAccCloudconnectV2AwsAccountConfig(`["core"]`, "")
	featuresIgnored := testAccCloudconnectV2AwsAccountConfig(`["core", "real-time-data"]`, testAccCloudconnectV2AwsRealTimeDataInputs()+`
  lifecycle {
    ignore_changes = [feature_ids]
  }`)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2AwsAccount_preCheckRealTimeData(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: withInputs},
			expectEmptyPlanStep(inputsIgnored),
			{Config: core},
			{Config: featuresIgnored, ExpectError: regexp.MustCompile(`Real-Time Data Inputs Without the Feature`)},
		},
	})
}

// TestAccCloudconnectV2AwsAccount_ImportLegacy imports a connection that the
// v1 resource created with real-time-data. The v2 API reads its inputs from
// the legacy data; the import must plan no change with the matching config.
func TestAccCloudconnectV2AwsAccount_ImportLegacy(t *testing.T) {
	v1 := fmt.Sprintf(`
resource "doit_cloudconnect_aws_account" "legacy" {
  account_id       = %q
  role_arn         = %q
  s3bucket         = %q
  s3bucket_region  = %q
  enabled_features = ["core", "real-time-data"]
}
`, os.Getenv("TEST_AWS_ACCOUNT_ID"), os.Getenv("TEST_AWS_ROLE_ARN"),
		os.Getenv("TEST_AWS_S3_BUCKET"), os.Getenv("TEST_AWS_S3_BUCKET_REGION"))
	// The v2 resource depends on the v1 one, so destroy deletes it first;
	// the v1 delete then finds the shared connection gone (404 = deleted).
	both := v1 + fmt.Sprintf(`
resource "doit_cloudconnect_v2_aws_account" "this" {
  account_id  = %q
  role_arn    = %q
  feature_ids = ["core", "real-time-data"]
%s

  depends_on = [doit_cloudconnect_aws_account.legacy]
}
`, os.Getenv("TEST_AWS_ACCOUNT_ID"), os.Getenv("TEST_AWS_ROLE_ARN"), testAccCloudconnectV2AwsRealTimeDataInputs())

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_AWS_ACCOUNT_ID
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 func() { testAccCloudconnectV2AwsAccount_preCheckRealTimeData(t) },
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: v1},
			{
				Config:             both,
				ResourceName:       testCloudconnectV2AwsAddr,
				ImportState:        true,
				ImportStateIdFunc:  testAccCloudconnectV2AwsAccountID(t),
				ImportStatePersist: true,
			},
			{
				Config: both,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testCloudconnectV2AwsAddr, tfjsonpath.New("feature_inputs").AtMapKey("real_time_data").AtMapKey("bucket_name"),
						knownvalue.StringExact(os.Getenv("TEST_AWS_S3_BUCKET"))),
				},
			},
			{
				Config:            both,
				ResourceName:      testCloudconnectV2AwsAddr,
				ImportState:       true,
				ImportStateKind:   resource.ImportBlockWithID,
				ImportStateIdFunc: testAccCloudconnectV2AwsAccountID(t),
				GenerateConfig:    true,
			},
		},
	})
}

// testAccCloudconnectV2AwsAccountID looks up the id of the connection of
// TEST_AWS_ACCOUNT_ID.
func testAccCloudconnectV2AwsAccountID(t *testing.T) resource.ImportStateIdFunc {
	t.Helper()
	return func(_ *terraform.State) (string, error) {
		return provider.CloudconnectV2AwsAccountIDForTest(t.Context(),
			os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"), os.Getenv("DOIT_CUSTOMER_CONTEXT"),
			os.Getenv("TEST_AWS_ACCOUNT_ID"))
	}
}

// testAccCheckCloudconnectV2AwsEtagCurrent checks that the etag in state is
// the connection's current one, so the next update's If-Match is not stale.
func testAccCheckCloudconnectV2AwsEtagCurrent(t *testing.T) resource.TestCheckFunc {
	t.Helper()
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[testCloudconnectV2AwsAddr]
		if !ok {
			return fmt.Errorf("%s not in state", testCloudconnectV2AwsAddr)
		}
		etag, err := provider.CloudconnectV2AwsAccountEtagForTest(t.Context(),
			os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"), os.Getenv("DOIT_CUSTOMER_CONTEXT"),
			rs.Primary.ID)
		if err != nil {
			return err
		}
		if got := rs.Primary.Attributes["etag"]; got != etag {
			return fmt.Errorf("etag in state = %s, current etag = %s", got, etag)
		}
		return nil
	}
}
