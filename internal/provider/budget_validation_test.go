package provider_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccBudget_UnknownEndPeriod is the plan-only regression for issue #340.
// A fixed budget may take end_period from another resource, so the validator
// must defer the conditional requirement until that value is known.
func TestAccBudget_UnknownEndPeriod(t *testing.T) {
	n := acctest.RandInt()

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "terraform_data" "end_period" {
  input = %d
}

resource "doit_budget" "this" {
  name         = "test-unknown-end-period-%d"
  currency     = "USD"
  amount       = 500
  type         = "fixed"
  start_period = %d
  end_period   = terraform_data.end_period.output
  scopes = [
    {
      type   = "allocation_rule"
      id     = "allocation_rule"
      mode   = "is"
      values = [%q]
    }
  ]
}
`, legacyBudgetStartPeriod+(30*24*60*60*1000), n, legacyBudgetStartPeriod, testAttribution()),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// These plans exercise validation through Terraform, including values that
// become known only after a dependency is applied. None of the steps call the API.
func TestAccBudget_PeriodValidation(t *testing.T) {
	cases := []struct {
		name        string
		budgetType  string
		periodLines string
		dependency  string
		wantError   string
	}{
		{"invalid interval", "recurring", "time_interval = \"monthly\"\nstart_period = 1759276800000", "", "Invalid Budget Time Interval"},
		{"missing start", "recurring", "time_interval = \"month\"", "", `The argument "start_period" is required`},
		{"missing recurring interval", "recurring", "start_period = 1759276800000", "", "Missing Required Attribute"},
		{"fixed other interval", "fixed", "start_period = 1759276800000\nend_period = 1761955200000\ntime_interval = \"week\"", "", "Invalid Budget Time Interval"},
		{"fixed omitted interval", "fixed", "start_period = 1759276800000\nend_period = 1761955200000", "", ""},
		{"unknown start", "recurring", "time_interval = \"month\"\nstart_period = terraform_data.period.output", "resource \"terraform_data\" \"period\" { input = 1759276800000 }", ""},
		{"unknown interval", "recurring", "start_period = 1759276800000\ntime_interval = terraform_data.period.output", "resource \"terraform_data\" \"period\" { input = \"month\" }", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			step := resource.TestStep{
				Config: fmt.Sprintf(`
%s
resource "doit_budget" "this" {
  name = "test-budget-period-validation"
  currency = "USD"
  amount = 100
  type = %q
  %s
  scopes = [{
    id = "allocation_rule"
    type = "allocation_rule"
    mode = "is"
    values = [%q]
  }]
}
`, tc.dependency, tc.budgetType, tc.periodLines, testAttribution()),
				PlanOnly: true,
			}
			if tc.wantError == "" {
				step.ExpectNonEmptyPlan = true
			} else {
				step.ExpectError = regexp.MustCompile(tc.wantError)
			}
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps:                    []resource.TestStep{step},
			})
		})
	}
}

// legacyBudgetStartPeriod is the epoch-millisecond form of the timestamp
// budgetStartPeriod renders in HCL, for callers that build a request body
// directly rather than through Terraform.
const legacyBudgetStartPeriod = 1759276800000

// budgetRequiredAttrs are the attributes the create schema marks required.
// Each maps to the config line that sets it, so a case can drop exactly one.
var budgetRequiredAttrs = []struct{ name, line string }{
	{"name", `name = "test-budget-required"`},
	{"currency", `currency = "USD"`},
	{"type", `type = "fixed"`},
	{"start_period", `start_period = 1759276800000`},
}

// budgetRequiredScopesBlock is the scopes attribute shared by the plan-only
// validation configs below.
func budgetRequiredScopesBlock() string {
	return fmt.Sprintf(`scopes = [{
    id = "allocation_rule"
    type = "allocation_rule"
    mode = "is"
    values = [%q]
  }]`, testAttribution())
}

// TestAccBudget_MissingRequiredAttributes verifies that each attribute required
// by the create schema is rejected at validate time when omitted. None of the
// steps call the API.
func TestAccBudget_MissingRequiredAttributes(t *testing.T) {
	type tc struct{ omit, wantError string }
	cases := []tc{{"scopes", `The argument "scopes" is required`}}
	for _, a := range budgetRequiredAttrs {
		cases = append(cases, tc{a.name, fmt.Sprintf(`The argument %q is required`, a.name)})
	}
	for _, c := range cases {
		t.Run(c.omit, func(t *testing.T) {
			var lines []string
			for _, a := range budgetRequiredAttrs {
				if a.name != c.omit {
					lines = append(lines, a.line)
				}
			}
			if c.omit != "scopes" {
				lines = append(lines, budgetRequiredScopesBlock())
			}
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps: []resource.TestStep{{
					Config:      fmt.Sprintf("resource \"doit_budget\" \"this\" {\n  amount = 100\n  end_period = 1761955200000\n  %s\n}\n", strings.Join(lines, "\n  ")),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(c.wantError),
				}},
			})
		})
	}
}

// TestAccBudget_InvalidRequiredValues verifies the length constraints the create
// schema puts on name and scopes.
func TestAccBudget_InvalidRequiredValues(t *testing.T) {
	cases := []struct{ name, config, wantError string }{
		{
			"empty name",
			fmt.Sprintf(`resource "doit_budget" "this" {
  name = ""
  amount = 100
  currency = "USD"
  type = "fixed"
  start_period = 1759276800000
  end_period = 1761955200000
  %s
}`, budgetRequiredScopesBlock()),
			`must be at least 1`,
		},
		{
			"empty scopes",
			`resource "doit_budget" "this" {
  name = "test-budget-empty-scopes"
  amount = 100
  currency = "USD"
  type = "fixed"
  start_period = 1759276800000
  end_period = 1761955200000
  scopes = []
}`,
			`must contain at least 1 elements`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
				PreCheck:                 testAccPreCheckFunc(t),
				TerraformVersionChecks:   testAccTFVersionChecks,
				Steps: []resource.TestStep{{
					Config:      c.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(c.wantError),
				}},
			})
		})
	}
}

// TestAccBudget_UnknownRequiredAttributes verifies that name and scopes computed
// from another resource are deferred to apply rather than rejected at plan time.
func TestAccBudget_UnknownRequiredAttributes(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "terraform_data" "deferred" {
  input = {
    name   = "test-budget-unknown-required"
    scopes = [{
      id     = "allocation_rule"
      type   = "allocation_rule"
      mode   = "is"
      values = [%q]
    }]
  }
}

resource "doit_budget" "this" {
  name         = terraform_data.deferred.output.name
  amount       = 100
  currency     = "USD"
  type         = "fixed"
  start_period = 1759276800000
  end_period   = 1761955200000
  scopes       = terraform_data.deferred.output.scopes
}
`, testAttribution()),
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
		}},
	})
}
