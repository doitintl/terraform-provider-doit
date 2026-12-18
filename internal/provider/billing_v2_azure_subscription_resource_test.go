package provider_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const testBillingV2AzureSubscriptionAddr = "doit_billing_v2_azure_subscription.this"

// testAccBillingV2AzureSubscriptionVars are the variables of the Azure
// billing test: a subscription with DoiT's Lighthouse delegation, a storage
// account with the required tags in the default resource group, and in its
// default container an ActualCost and a FocusCost export under the default
// prefix (exportfiles) and an ActualCost export under a second prefix.
var testAccBillingV2AzureSubscriptionVars = []string{
	"TEST_AZURE_BILLING_SUBSCRIPTION_ID", "TEST_AZURE_BILLING_STORAGE_ACCOUNT", "TEST_AZURE_BILLING_DIRECTORY_PREFIX_2",
}

func testAccBillingV2AzureSubscriptionConfig(subscriptionID, extra string) string {
	return fmt.Sprintf(`
resource "doit_billing_v2_azure_subscription" "this" {
  subscription_id = %q
  storage_account = %q
%s
}
`, subscriptionID, os.Getenv("TEST_AZURE_BILLING_STORAGE_ACCOUNT"), extra)
}

// testAccCheckBillingV2AzureSubscriptionDestroyed checks that the
// subscription is disconnected after the test.
func testAccCheckBillingV2AzureSubscriptionDestroyed(_ *terraform.State) error {
	subscriptionID := os.Getenv("TEST_AZURE_BILLING_SUBSCRIPTION_ID")
	// The retry client has no elapsed-time limit of its own: bound the read.
	ctx, cancel := context.WithTimeout(context.Background(), provider.DefaultReadTimeout)
	defer cancel()
	exists, err := provider.BillingV2AzureSubscriptionExistsForTest(ctx,
		os.Getenv("DOIT_HOST"), os.Getenv("DOIT_API_TOKEN"), os.Getenv("DOIT_CUSTOMER_CONTEXT"), subscriptionID)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("the Azure billing connection of subscription %s still exists", subscriptionID)
	}
	return nil
}

// TestAccOnboardingAzureBillingSubscription connects the test subscription
// with the defaults, changes only the case of its ids (no request), moves the
// directory prefix and back with PATCH, imports it and disconnects it. The
// subscription can be connected once, so this is the only test that connects
// it, and it runs sequentially.
func TestAccOnboardingAzureBillingSubscription(t *testing.T) {
	subscriptionID := strings.ToLower(os.Getenv("TEST_AZURE_BILLING_SUBSCRIPTION_ID"))
	upper := strings.ToUpper(subscriptionID)
	secondPrefix := os.Getenv("TEST_AZURE_BILLING_DIRECTORY_PREFIX_2")

	defaults := testAccBillingV2AzureSubscriptionConfig(upper, "")
	caseOnly := testAccBillingV2AzureSubscriptionConfig(subscriptionID, `  resource_group = "DOIT-Billing-Data-Export"`)
	moved := testAccBillingV2AzureSubscriptionConfig(subscriptionID, fmt.Sprintf(`  resource_group   = "DOIT-Billing-Data-Export"
  directory_prefix = %q`, secondPrefix))

	// An update plans the volatile attributes unknown (ModifyPlan) and keeps
	// id and create_time (UseStateForUnknown); the update relies on it.
	updatePlanShape := func(action plancheck.ResourceActionType) []plancheck.PlanCheck {
		checks := []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(testBillingV2AzureSubscriptionAddr, action),
			plancheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("id"), knownvalue.StringExact(subscriptionID)),
			plancheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("create_time"), knownvalue.NotNull()),
		}
		for _, name := range []string{"etag", "directory", "focus_directory", "amortized_cost_enabled", "is_billing_ingested"} {
			checks = append(checks, plancheck.ExpectUnknownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New(name)))
		}
		return checks
	}

	sameEtag := statecheck.CompareValue(compare.ValuesSame())
	focusSet := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("directory_prefix"), knownvalue.StringExact("exportfiles")),
		statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("directory"),
			knownvalue.StringRegexp(regexp.MustCompile(`^exportfiles/[^/]+$`))),
		statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("focus_directory"),
			knownvalue.StringRegexp(regexp.MustCompile(`^exportfiles/[^/]+$`))),
		statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("amortized_cost_enabled"), knownvalue.Bool(true)),
	}

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: one Azure billing subscription
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccOnboardingPreCheck(t, "Azure", testAccBillingV2AzureSubscriptionVars...),
		TerraformVersionChecks:   testAccTFVersionChecks,
		CheckDestroy:             testAccCheckBillingV2AzureSubscriptionDestroyed,
		Steps: []resource.TestStep{
			// Connect with the subscription id in upper case and every default.
			{
				Config: defaults,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testBillingV2AzureSubscriptionAddr, plancheck.ResourceActionCreate),
						plancheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("resource_group"),
							knownvalue.StringExact("doit-billing-data-export")),
						plancheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("container"),
							knownvalue.StringExact("exportcontainer")),
					},
				},
				ConfigStateChecks: append([]statecheck.StateCheck{
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("id"), knownvalue.StringExact(subscriptionID)),
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("subscription_id"), knownvalue.StringExact(upper)),
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("etag"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("is_billing_ingested"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("create_time"), knownvalue.NotNull()),
					sameEtag.AddStateValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("etag")),
				}, focusSet...),
			},
			{
				Config: defaults,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// A change in case only names the same subscription and resource
			// group: an update in place that writes nothing.
			{
				Config: caseOnly,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: updatePlanShape(plancheck.ResourceActionUpdate),
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("subscription_id"), knownvalue.StringExact(subscriptionID)),
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("resource_group"),
						knownvalue.StringExact("DOIT-Billing-Data-Export")),
					sameEtag.AddStateValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("etag")),
				},
			},
			{
				Config: caseOnly,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// Another subscription id replaces the resource. Plan only: the
			// id is not a subscription of the fixture.
			{
				Config: testAccBillingV2AzureSubscriptionConfig("00000000-0000-4000-8000-000000000000",
					`  resource_group = "DOIT-Billing-Data-Export"`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testBillingV2AzureSubscriptionAddr, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
			},
			// Move to the second prefix, which has no FocusCost export.
			{
				Config: moved,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: updatePlanShape(plancheck.ResourceActionUpdate),
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("directory_prefix"), knownvalue.StringExact(secondPrefix)),
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("directory"),
						knownvalue.StringRegexp(regexp.MustCompile(`^`+regexp.QuoteMeta(secondPrefix)+`/[^/]+$`))),
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("focus_directory"), knownvalue.Null()),
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("amortized_cost_enabled"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("resource_group"),
						knownvalue.StringExact("DOIT-Billing-Data-Export")),
				},
			},
			{
				Config: moved,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				ResourceName:      testBillingV2AzureSubscriptionAddr,
				ImportState:       true,
				ImportStateId:     subscriptionID,
				ImportStateVerify: true,
				// The API returns the canonical case of the resource group.
				ImportStateVerifyIgnore: []string{"resource_group"},
			},
			{
				ResourceName:    testBillingV2AzureSubscriptionAddr,
				ImportState:     true,
				ImportStateId:   subscriptionID,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			// Omitting directory_prefix plans its default, which moves the
			// connection back.
			{
				Config: caseOnly,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testBillingV2AzureSubscriptionAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(testBillingV2AzureSubscriptionAddr, tfjsonpath.New("directory_prefix"),
							knownvalue.StringExact("exportfiles")),
					},
				},
				ConfigStateChecks: focusSet,
			},
			{
				Config: caseOnly,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			// An import reads the ids as the API stores them, so the
			// configuration in lower case matches.
			{
				Config: testAccBillingV2AzureSubscriptionConfig(subscriptionID, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testBillingV2AzureSubscriptionAddr, plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				Config: testAccBillingV2AzureSubscriptionConfig(subscriptionID, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				ResourceName:      testBillingV2AzureSubscriptionAddr,
				ImportState:       true,
				ImportStateId:     upper,
				ImportStateVerify: true,
			},
			{
				ResourceName:    testBillingV2AzureSubscriptionAddr,
				ImportState:     true,
				ImportStateId:   subscriptionID,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}
