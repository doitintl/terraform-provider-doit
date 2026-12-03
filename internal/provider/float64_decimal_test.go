package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The tests in this file use fractional values that have no exact binary form
// (0.1, 12.34). Terraform holds a number literal as a decimal, so Read must
// produce that decimal and not the nearest float64. Otherwise the framework finds
// the configuration's 12.34 different from the 12.34 Read returned when it plans
// the import, marks every omitted Optional+Computed attribute unknown, and plans
// an update. Whole numbers and halves are exact in binary and would not show it.

// importGeneratedConfigStep imports address with an import block and
// -generate-config-out; the step fails unless the plan is empty.
func importGeneratedConfigStep(address string) resource.TestStep {
	return resource.TestStep{
		ResourceName:    address,
		ImportState:     true,
		ImportStateKind: resource.ImportBlockWithID,
		GenerateConfig:  true,
	}
}

func TestAccAlert_FractionalValues(t *testing.T) {
	n := acctest.RandInt()
	config := fmt.Sprintf(`
resource "doit_alert" "this" {
  name = "test-alert-fractional-%d"
  config = {
    metric = {
      type  = "basic"
      value = "cost"
    }
    time_interval = "month"
    value         = 12.34
    currency      = "USD"
    condition     = "percentage-change"
    operator      = "gt"
    ignore_values_range = {
      lower_bound = -10.1
      upper_bound = 10.3
    }
  }
}

`, n)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			importGeneratedConfigStep("doit_alert.this"),
		},
	})
}

func TestAccBudget_FractionalValues(t *testing.T) {
	name := fmt.Sprintf("test-budget-fractional-%d", acctest.RandInt())
	config := testAccBudgetLifecycleConfig(name, `  amount            = 1234.56
  growth_per_period = 2.1
  alerts = [
    { percentage = 80.1 }
  ]`)

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders:        budgetTimeProvider(),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			importGeneratedConfigStep("doit_budget.this"),
		},
	})
}

func TestAccBudget_SeasonalFractionalValues(t *testing.T) {
	name := fmt.Sprintf("test-seasonal-fractional-%d", acctest.RandInt())
	config := testAccBudgetLifecycleConfig(name,
		"  seasonal_amounts = [10.1, 20.2, 30.3, 40.4, 50.5, 60.6, 70.7, 80.8, 90.9, 100.1, 110.11, 120.12]")

	resource.ParallelTest(t, resource.TestCase{
		ExternalProviders:        budgetTimeProvider(),
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			importGeneratedConfigStep("doit_budget.this"),
		},
	})
}

func TestAccReport_FractionalValues(t *testing.T) {
	n := acctest.RandInt()
	config := fmt.Sprintf(`
locals {
  report_config = {
    metrics = [{
      type  = "basic"
      value = "cost"
    }]
    aggregation    = "total"
    time_interval  = "month"
    data_source    = "billing"
    display_values = "actuals_only"
    currency       = "USD"
    layout         = "table"
  }
}

resource "doit_report" "metric_filter" {
  name = "test-fractional-mf-%[1]d"
  config = merge(local.report_config, {
    metric_filter = {
      metric = {
        type  = "basic"
        value = "cost"
      }
      operator = "b"
      values   = [0.1, 12.34]
    }
  })
}

resource "doit_report" "limit_by_change" {
  name = "test-fractional-lbc-%[1]d"
  config = merge(local.report_config, {
    limit_by_change = {
      metric = {
        type  = "basic"
        value = "cost"
      }
      change_type             = "absolute"
      operator                = "b"
      values                  = [0.1, 12.34]
      include_incomplete_data = false
    }
  })
}

resource "doit_report" "split_targets" {
  name = "test-fractional-split-%[1]d"
  config = merge(local.report_config, {
    group = [
      {
        id   = "cloud_provider"
        type = "fixed"
      }
    ]
    splits = [
      {
        id             = "cloud_provider"
        type           = "fixed"
        mode           = "custom"
        include_origin = true
        origin = {
          id   = "google-cloud"
          type = "fixed"
        }
        targets = [
          { id = "amazon-web-services", type = "fixed", value = 0.3 },
          { id = "azure", type = "fixed", value = 0.7 },
        ]
      }
    ]
  })
}

`, n)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			importGeneratedConfigStep("doit_report.metric_filter"),
			importGeneratedConfigStep("doit_report.limit_by_change"),
			importGeneratedConfigStep("doit_report.split_targets"),
		},
	})
}
