package provider_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// TestAccCustomer_CreateErrors asserts that creating a customer without
// importing produces a clear error message.
func TestAccCustomer_CreateErrors(t *testing.T) {
	resource.Test(t, resource.TestCase{ //nolint:paralleltest // singleton resource: parallel tests interfere via shared customer settings
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccCustomerResourceConfig(""),
				ExpectError: regexp.MustCompile(`Customer Creation Not Supported`),
			},
		},
	})
}

// TestAccCustomer_InvalidURLSlug asserts that invalid url_slug values
// are rejected at plan time with descriptive diagnostics.
func TestAccCustomer_InvalidURLSlug(t *testing.T) {
	resource.Test(t, resource.TestCase{ //nolint:paralleltest // singleton resource: parallel tests interfere via shared customer settings
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      testAccCustomerResourceConfig(`url_slug = "ab"`),
				ExpectError: regexp.MustCompile(`Invalid Customer URL Slug`),
			},
			{
				Config:      testAccCustomerResourceConfig(`url_slug = "my_slug"`),
				ExpectError: regexp.MustCompile(`Invalid Customer URL Slug`),
			},
			{
				Config:      testAccCustomerResourceConfig(`url_slug = "-abc"`),
				ExpectError: regexp.MustCompile(`Invalid Customer URL Slug`),
			},
		},
	})
}

// TestAccCustomer_ImportNotFound asserts that attempting to import a non-existent
// customer ID errors appropriately.
func TestAccCustomer_ImportNotFound(t *testing.T) {
	resource.Test(t, resource.TestCase{ //nolint:paralleltest // singleton resource: parallel tests interfere via shared customer settings
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:        testAccCustomerResourceConfig(""),
				ResourceName:  "doit_customer.test",
				ImportState:   true,
				ImportStateId: "nonexistent-customer-id-12345",
				ExpectError:   regexp.MustCompile(`(Error Reading Customer|403|Cannot import)`),
			},
		},
	})
}

// TestAccCustomer_ReadOnlyCustomerID asserts that attempting to set customer_id in HCL
// is rejected because customer_id is a computed/read-only attribute.
func TestAccCustomer_ReadOnlyCustomerID(t *testing.T) {
	config := testAccCustomerResourceConfig(`
  customer_id = "different-customer-id-12345"
`)

	resource.Test(t, resource.TestCase{ //nolint:paralleltest // singleton resource: parallel tests interfere via shared customer settings
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      config,
				ExpectError: regexp.MustCompile(`(Invalid Configuration for Read-Only Attribute|Read-only attribute cannot be set|can't be configured|attribute "customer_id" is read-only)`),
			},
		},
	})
}

// TestAccCustomer_Import tests importing the customer resource and verifying drift.
func TestAccCustomer_Import(t *testing.T) {
	customer := testAccGetCustomer(t)
	t.Cleanup(func() {
		testAccRestoreCustomer(t, customer)
	})

	importConfig := testAccCustomerResourceRestoreConfig(customer)

	// Singleton resource — cannot run in parallel with other customer tests.
	resource.Test(t, resource.TestCase{ //nolint:paralleltest // singleton resource: parallel tests interfere via shared customer settings
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Import with ID and verify state
			{
				Config:             importConfig,
				ResourceName:       "doit_customer.test",
				ImportState:        true,
				ImportStateId:      customer.Id,
				ImportStatePersist: true,
				ImportStateVerify:  false,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_customer.test", "id", customer.Id),
					resource.TestCheckResourceAttr("doit_customer.test", "customer_id", customer.Id),
				),
			},
			// Step 2: Plan check to ensure no drift
			{
				Config: importConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Configuration generated for the import (an import block with
			// -generate-config-out) is valid and plans no change. After step 1
			// the framework imports into doit_customer.generated, so it does not
			// clash with the declaration in the test config.
			{
				ResourceName:    "doit_customer.test",
				ImportState:     true,
				ImportStateId:   customer.Id,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}

// TestAccCustomer_Lifecycle tests importing, updating, clearing, drift checks,
// and mfa_required settings lifecycle.
func TestAccCustomer_Lifecycle(t *testing.T) {
	original := testAccGetCustomer(t)
	t.Cleanup(func() {
		testAccRestoreCustomer(t, original)
	})

	testEmail := "tf-acc-test@example.com"
	testDomain := "example.com"

	updateConfig := testAccCustomerResourceConfig(fmt.Sprintf(`
  contact = {
    emails = [%q]
  }
  settings = {
    allowed_invite_domains = [%q]
  }
`, testEmail, testDomain))

	// MFA settings configs
	mfaFalseConfig := testAccCustomerResourceConfig(`
  settings = {
    mfa_required = false
  }
`)

	mfaTrueConfig := testAccCustomerResourceConfig(`
  settings = {
    mfa_required = true
  }
`)

	omittedConfig := testAccCustomerResourceConfig("")

	clearedConfig := testAccCustomerResourceConfig(`
  url_slug = ""
  contact = {
    emails = []
  }
  settings = {
    allowed_invite_domains = []
  }
`)

	restoredConfig := testAccCustomerResourceRestoreConfig(original)

	// Singleton resource — cannot run in parallel with other customer tests.
	generate := importGeneratedConfigStep("doit_customer.test")
	generate.ImportStateId = original.Id
	resource.Test(t, resource.TestCase{ //nolint:paralleltest // singleton resource: parallel tests interfere via shared customer settings
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			// Step 1: Import and persist state
			{
				Config:             testAccCustomerResourceConfig(""),
				ResourceName:       "doit_customer.test",
				ImportState:        true,
				ImportStateId:      original.Id,
				ImportStatePersist: true,
				ImportStateVerify:  false,
			},
			// Step 2: Update customer general settings
			{
				Config: updateConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_customer.test", "id", original.Id),
					resource.TestCheckResourceAttr("doit_customer.test", "customer_id", original.Id),
					resource.TestCheckResourceAttr("doit_customer.test", "contact.emails.0", testEmail),
					resource.TestCheckResourceAttr("doit_customer.test", "settings.allowed_invite_domains.0", testDomain),
				),
			},
			// Step 3: Drift check after update
			{
				Config: updateConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Import while contact emails and invite domains are still populated.
			generate,
			// Step 4: Set mfa_required = false and clear both lists by omission.
			{
				Config: mfaFalseConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_customer.test", "id", original.Id),
					resource.TestCheckResourceAttr("doit_customer.test", "settings.mfa_required", "false"),
				),
			},
			// Step 5: Drift check after mfa_required = false
			{
				Config: mfaFalseConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 6: Set mfa_required = true
			{
				Config: mfaTrueConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_customer.test", "id", original.Id),
					resource.TestCheckResourceAttr("doit_customer.test", "settings.mfa_required", "true"),
				),
			},
			// Step 7: Drift check after mfa_required = true
			{
				Config: mfaTrueConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 8: Omit both blocks and verify the lists stay cleared and MFA stays enabled.
			{
				Config: omittedConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_customer.test", "id", original.Id),
					resource.TestCheckResourceAttr("doit_customer.test", "settings.mfa_required", "true"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_customer.test", tfjsonpath.New("contact"), knownvalue.Null()),
					statecheck.ExpectKnownValue("doit_customer.test", tfjsonpath.New("settings").AtMapKey("allowed_invite_domains"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Step 9: Drift check after clearing via omission
			{
				Config: omittedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			generate,
			// Step 10: Explicit empty values for contact emails, allowed_invite_domains, and url_slug
			{
				Config: clearedConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_customer.test", "id", original.Id),
					resource.TestCheckResourceAttr("doit_customer.test", "url_slug", ""),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("doit_customer.test", tfjsonpath.New("contact").AtMapKey("emails"), knownvalue.ListExact([]knownvalue.Check{})),
					statecheck.ExpectKnownValue("doit_customer.test", tfjsonpath.New("settings").AtMapKey("allowed_invite_domains"), knownvalue.ListExact([]knownvalue.Check{})),
				},
			},
			// Step 11: Drift check after explicit clear
			{
				Config: clearedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Step 12: Restore initial settings via HCL
			{
				Config: restoredConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("doit_customer.test", "id", original.Id),
				),
			},
			// Step 13: Final drift check on restored config
			{
				Config: restoredConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

// --- Test helper functions ---

func testAccCustomerResourceConfig(extraAttrs string) string {
	if extraAttrs != "" {
		return fmt.Sprintf(`
resource "doit_customer" "test" {
  %s
}
`, strings.TrimSpace(extraAttrs))
	}
	return `
resource "doit_customer" "test" {
}
`
}

func testAccCustomerResourceRestoreConfig(original *models.Customer) string {
	var parts []string
	if original.UrlSlug != nil && *original.UrlSlug != "" {
		parts = append(parts, fmt.Sprintf("url_slug = %q", *original.UrlSlug))
	}
	if original.Settings != nil {
		var settingsParts []string
		if original.Settings.Currency != nil {
			settingsParts = append(settingsParts, fmt.Sprintf("currency = %q", string(*original.Settings.Currency)))
		}
		if original.Settings.AllowedInviteDomains != nil {
			var quotedDomains []string
			for _, d := range *original.Settings.AllowedInviteDomains {
				quotedDomains = append(quotedDomains, fmt.Sprintf("%q", d))
			}
			settingsParts = append(settingsParts, fmt.Sprintf("allowed_invite_domains = [%s]", strings.Join(quotedDomains, ", ")))
		}
		if original.Settings.MfaRequired != nil {
			settingsParts = append(settingsParts, fmt.Sprintf("mfa_required = %t", *original.Settings.MfaRequired))
		}
		if len(settingsParts) > 0 {
			parts = append(parts, fmt.Sprintf("settings = {\n    %s\n  }", strings.Join(settingsParts, "\n    ")))
		}
	}
	if original.Contact != nil && original.Contact.Emails != nil {
		var quotedEmails []string
		for _, e := range *original.Contact.Emails {
			quotedEmails = append(quotedEmails, fmt.Sprintf("%q", string(e)))
		}
		parts = append(parts, fmt.Sprintf("contact = {\n    emails = [%s]\n  }", strings.Join(quotedEmails, ", ")))
	}

	return testAccCustomerResourceConfig(strings.Join(parts, "\n  "))
}

func testAccGetCustomer(t *testing.T) *models.Customer {
	t.Helper()
	requireAccEnv(t)

	client := getAPIClient(t)
	customerID := os.Getenv("TEST_CUSTOMER_ID")
	resp, err := client.GetCustomerWithResponse(t.Context(), customerID)
	if err != nil {
		t.Fatalf("Failed to get customer: %v", err)
	}
	if resp.StatusCode() != 200 || resp.JSON200 == nil {
		t.Fatalf("Failed to get customer: status %d, body: %s", resp.StatusCode(), string(resp.Body))
	}
	return resp.JSON200
}

func testAccRestoreCustomer(t *testing.T, original *models.Customer) {
	t.Helper()

	client := getAPIClient(t)

	// Cancellation is detached deliberately: this only ever runs from
	// t.Cleanup, and t.Context() is cancelled just before cleanups run, so a
	// plain t.Context() would fail every time. The customer is shared tenant
	// state, so a failed restore leaves it mutated for every later run.
	ctx := context.WithoutCancel(t.Context())
	customerID := original.Id
	if customerID == "" {
		customerID = os.Getenv("TEST_CUSTOMER_ID")
	}
	req := models.CustomerUpdate{}

	if original.UrlSlug != nil {
		req.UrlSlug = original.UrlSlug
	} else {
		empty := ""
		req.UrlSlug = &empty
	}

	if original.Settings != nil {
		req.Settings = &models.CustomerSettings{
			Currency:             original.Settings.Currency,
			AllowedInviteDomains: original.Settings.AllowedInviteDomains,
			MfaRequired:          original.Settings.MfaRequired,
		}
		if req.Settings.AllowedInviteDomains == nil {
			empty := []string{}
			req.Settings.AllowedInviteDomains = &empty
		}
	}

	if original.Contact != nil && original.Contact.Emails != nil {
		req.Contact = &models.CustomerContact{
			Emails: original.Contact.Emails,
		}
	} else {
		empty := []openapi_types.Email{}
		req.Contact = &models.CustomerContact{
			Emails: &empty,
		}
	}

	resp, err := client.UpdateCustomerWithApplicationMergePatchPlusJSONBodyWithResponse(ctx, customerID, req)
	if err != nil {
		t.Logf("Failed to restore customer settings during cleanup: %v", err)
		return
	}
	if resp.StatusCode() != 200 {
		t.Logf("Failed to restore customer settings during cleanup: status %d, body: %s", resp.StatusCode(), string(resp.Body))
	}
}
