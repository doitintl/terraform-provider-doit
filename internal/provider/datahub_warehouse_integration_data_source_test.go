package provider_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const warehouseLookupAddr = "data.doit_datahub_warehouse_integration.this"
const warehouseLookup = `
data "doit_datahub_warehouse_integration" "this" {
  id = doit_datahub_warehouse_integration.this.id
}
`

func TestAccDatahubWarehouseIntegrationDataSource_Basic(t *testing.T) {
	f := newTestAccWarehouseFixture()
	cfg := f.config("", "") + warehouseLookup
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(warehouseLookupAddr, "dataset", f.target),
		resource.TestCheckResourceAttr(warehouseLookupAddr, "warehouse_type", "bigquery"),
		resource.TestCheckResourceAttr(warehouseLookupAddr, "bigquery.view", f.view),
		resource.TestCheckResourceAttr(warehouseLookupAddr, "lookback_days", "3"),
		resource.TestCheckResourceAttr(warehouseLookupAddr, "run_cadence_hours", "8"),
	}
	for _, field := range []string{"id", "etag", "create_time", "update_time", "status", "bigquery.project_id", "bigquery.dataset"} {
		checks = append(checks, resource.TestCheckResourceAttrPair(warehouseLookupAddr, field, warehouseAddr, field))
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccWarehousePreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg, Check: resource.ComposeAggregateTestCheckFunc(checks...), ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(warehouseLookupAddr, tfjsonpath.New("snowflake"), knownvalue.Null()),
				statecheck.ExpectKnownValue(warehouseLookupAddr, tfjsonpath.New("bigquery").AtMapKey("connection_id"), knownvalue.Null()),
			}},
			driftStep(cfg),
		},
	})
}

func TestAccDatahubWarehouseIntegrationDataSource_Update(t *testing.T) {
	f := newTestAccWarehouseFixture()
	initial := f.config("", "") + warehouseLookup
	updated := f.config("lookback_days = 5\n run_cadence_hours = 12", `location = "us"`) + warehouseLookup
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccWarehousePreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: initial, Check: resource.TestCheckResourceAttr(warehouseLookupAddr, "lookback_days", "3")},
			{Config: updated, Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(warehouseLookupAddr, "lookback_days", "5"),
				resource.TestCheckResourceAttr(warehouseLookupAddr, "run_cadence_hours", "12"),
				resource.TestCheckResourceAttr(warehouseLookupAddr, "bigquery.location", "us"),
				resource.TestCheckResourceAttrPair(warehouseLookupAddr, "etag", warehouseAddr, "etag"),
			)},
			driftStep(updated),
		},
	})
}

func TestAccDatahubWarehouseIntegrationDataSource_NotFound(t *testing.T) {
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{{
			Config:      `data "doit_datahub_warehouse_integration" "missing" { id = "missingIntegration01" }`,
			ExpectError: regexp.MustCompile("DataHub Warehouse Integration Not Found"),
		}},
	})
}
