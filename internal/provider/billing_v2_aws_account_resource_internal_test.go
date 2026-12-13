package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestBillingV2AwsAccount_Unit_PlanTimeChecks plans a create with Terraform:
// ModifyPlan refuses ready_to_activate false or omitted (the default) and an
// omitted export_name before any request, and defers values that come from
// a reference not created yet.
func TestBillingV2AwsAccount_Unit_PlanTimeChecks(t *testing.T) {
	config := func(attrs string) string {
		return `
provider "doit" {
  host      = "http://127.0.0.1:1"
  api_token = "test-token"
}

resource "terraform_data" "later" {
  input = "x"
}

resource "doit_billing_v2_aws_account" "this" {
  account_id = "123456789012"
  s3bucket   = "example-cur-bucket"
` + attrs + `
}
`
	}
	step := func(attrs, wantError string) resource.TestStep {
		s := resource.TestStep{Config: config(attrs), PlanOnly: true, ExpectNonEmptyPlan: true}
		if wantError != "" {
			s.ExpectError = regexp.MustCompile(wantError)
		}
		return s
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testUnitProvidersProtoV6Factories,
		Steps: []resource.TestStep{
			step(`  export_name = "doitintl-export"`, `Stack Onboarding Is Not Supported`),
			step(`  export_name = "doitintl-export"
  ready_to_activate = false`, `Stack Onboarding Is Not Supported`),
			step(`  ready_to_activate = true`, `Missing Export Name`),
			step(`  export_name = "doitintl-export"
  ready_to_activate = true`, ""),
			// Unknown until terraform_data is created: decided at apply.
			step(`  export_name = terraform_data.later.output
  ready_to_activate = terraform_data.later.output == "x"`, ""),
		},
	})
}
