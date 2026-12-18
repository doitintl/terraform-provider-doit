package provider_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// The CI tenant has no DoiT Attribute plan, so these tests check that the
// generated report schema rejects Attribute values where the API cannot use
// them and verify the plan shape of config.data_source for the ModifyPlan guard.

const attributionTestReportConfig = `
resource "doit_report" "this" {
  name = "test-attribution-rejected"
  config = {
    data_source   = %q
    time_interval = "day"
    time_range = {
      mode            = "last"
      amount          = 7
      unit            = "day"
      include_current = true
    }
    group = [{ id = "set_a", type = %q }]
  }
}
`

func TestAccReport_AttributionDataSourceRejected(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config:      fmt.Sprintf(attributionTestReportConfig, "attribution", "fixed"),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`(?s)Invalid Attribute Value Match.*got:\s+"attribution"`),
		}},
	})
}

func TestAccReport_AttributionTierRejected(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config:      fmt.Sprintf(attributionTestReportConfig, "billing", "attribution_tier_1"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Invalid Attribute Value Match.*got:\s+"attribution_tier_1"`),
			},
			{
				Config:      fmt.Sprintf(attributionTestReportConfig, "billing", "attribution_mapping"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)Invalid Attribute Value Match.*got:\s+"attribution_mapping"`),
			},
		},
	})
}

// TestAccReport_OmittedDataSourceIsUnknownOnUpdate checks the plan behavior the
// ModifyPlan guard for attribution reports relies on: when config omits
// data_source and another attribute changes, the plan holds an unknown value,
// not the stored one. The guard therefore reads the stored value when config
// omits data_source. See TestReportResource_ModifyPlan_AttributionReportReadOnly.
func TestAccReport_OmittedDataSourceIsUnknownOnUpdate(t *testing.T) {
	n := acctest.RandInt()
	config := func(currency string) string {
		return fmt.Sprintf(`
resource "doit_report" "test" {
  name = "test-omitted-data-source-%d"
  config = {
    currency      = %q
    time_interval = "day"
    time_range = {
      mode            = "last"
      amount          = 7
      unit            = "day"
      include_current = true
    }
    metrics = [{ type = "basic", value = "cost" }]
  }
}
`, n, currency)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: config("USD")},
			{
				Config: config("EUR"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue("doit_report.test", tfjsonpath.New("config").AtMapKey("data_source")),
					},
				},
			},
			driftStep(config("EUR")),
		},
	})
}

// TestAccReport_IgnoredDataSourceKeepsStoredPlanValue checks the plan behavior
// the ModifyPlan guard for attribution reports relies on: when config.data_source
// is listed in lifecycle.ignore_changes, the plan keeps the stored value even
// though config sets another one, and that planned value is what the update
// request sends. The guard therefore has to check the planned value first. See
// TestReportResource_ModifyPlan_AttributionReportReadOnly.
func TestAccReport_IgnoredDataSourceKeepsStoredPlanValue(t *testing.T) {
	n := acctest.RandInt()
	config := func(dataSource, currency, lifecycle string) string {
		return fmt.Sprintf(`
resource "doit_report" "test" {
  name = "test-ignored-data-source-%d"
  config = {
    data_source   = %q
    currency      = %q
    time_interval = "day"
    time_range = {
      mode            = "last"
      amount          = 7
      unit            = "day"
      include_current = true
    }
    metrics = [{ type = "basic", value = "cost" }]
  }
  %s
}
`, n, dataSource, currency, lifecycle)
	}
	dataSourcePath := tfjsonpath.New("config").AtMapKey("data_source")

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: config("billing", "USD", "")},
			{
				Config: config("billing-datahub", "EUR", "lifecycle { ignore_changes = [config.data_source] }"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue("doit_report.test", dataSourcePath, knownvalue.StringExact("billing")),
					},
				},
			},
			driftStep(config("billing-datahub", "EUR", "lifecycle { ignore_changes = [config.data_source] }")),
		},
	})
}
