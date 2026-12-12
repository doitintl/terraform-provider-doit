package provider_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
)

// Onboarding acceptance tests run apart from the main suite: they use the
// credentials of a different DoiT tenant (a direct customer, because customers
// of a reseller get 403 on every billing route, and the Azure test tenant's
// role assignments carry this customer's binding), and some run long. They are
// selected by name, so that `make testacc-onboarding CLOUD=...` and the
// "Onboarding Acceptance Tests" workflow find them:
//
//	TestAccOnboarding<Cloud><Product><Name>
//
// with <Cloud> one of Aws, Gcp, Azure and <Product> Billing or Cloudconnect,
// for example TestAccOnboardingAzureCloudconnectManagementGroup_Basic. Each
// test calls testAccOnboardingPreCheck as its PreCheck.
//
// The workflow also decides from file names which cloud's tests a change
// affects (see its path filter). The onboarding products are billing and
// cloudconnect, and everything of theirs is named for it:
//
//   - <product>_v2_<cloud>_...: the hand-written files of a resource or data
//     source (billing_v2_aws_account.go) and, because the generator names them
//     after it, its generated packages (resource_billing_v2_aws_account/). Keep
//     these cloud-scoped with no helpers referenced by other clouds.
//   - <product>_v2.go and cloudconnect_v2_requirements.go: code shared across
//     the clouds of onboarding products (listed in onboarding-acceptance.yml's
//     shared filter).
//   - onboarding_...: shared onboarding test code (excluded from tests.yml's
//     main acceptance suite).
//
// General provider helpers heavily used by onboarding (generated_value_convert.go
// across all clouds, planmodifier_requires_replace_unless_case_only.go for Azure)
// use general provider filenames and are listed explicitly in
// onboarding-acceptance.yml. "v2" alone says nothing: other v2 APIs are not
// onboarding and run in the main suite. Name new onboarding files accordingly,
// and the filter needs no edit; only a new product or a new shared helper file
// adds its name to the filter's patterns.
const onboardingTestPrefix = "TestAccOnboarding"

// testAccOnboardingPreCheck is the PreCheck of an onboarding acceptance test
// for cloud (Aws, Gcp or Azure). It does not use testAccPreCheckFunc: the
// TEST_USER, TEST_ATTRIBUTION, TEST_PROJECT and TEST_CUSTOMER_ID it requires
// describe the main CI tenant.
//
//   - Fails if the test is not named TestAccOnboarding<Cloud>..., since a test
//     with another name would never run in the onboarding workflow. This
//     comes first, so the main suite, which would otherwise skip the test,
//     reports it too.
//   - Skips unless TEST_ONBOARDING is set, which `make testacc-onboarding` and
//     the workflow do. `make testacc` thus never runs these tests, even with
//     the variables below in the environment, where the CI tenant's token
//     would answer 403.
//   - Fails without DOIT_API_TOKEN or DOIT_HOST.
//   - Skips when one of vars is unset, so a developer who has set up only one
//     cloud can run the default CLOUD=all. In CI (CI=true) it fails instead,
//     so a missing variable cannot turn into a green run that tested nothing.
func testAccOnboardingPreCheck(t *testing.T, cloud string, vars ...string) func() {
	return func() {
		if prefix := onboardingTestPrefix + cloud; !strings.HasPrefix(t.Name(), prefix) {
			t.Fatalf("test %q must be named %s... to run in the onboarding workflow", t.Name(), prefix)
		}
		if os.Getenv("TEST_ONBOARDING") == "" {
			t.Skip("onboarding acceptance tests run with `make testacc-onboarding` or the Onboarding Acceptance Tests workflow")
		}
		for _, v := range []string{"DOIT_API_TOKEN", "DOIT_HOST"} {
			if os.Getenv(v) == "" {
				t.Fatalf("%s must be set for acceptance tests", v)
			}
		}
		requireAccTestVars(t, vars...)
	}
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
