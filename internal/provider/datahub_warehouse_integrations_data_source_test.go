package provider_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const warehousesAddr = "data.doit_datahub_warehouse_integrations."

func TestAccDatahubWarehouseIntegrationsDataSource_Basic(t *testing.T) {
	f := newTestAccWarehouseFixture()
	f.target += " Metrics"
	cfg := f.config("lookback_days = 5", "max_bytes_billed = 10737418240") + `
data "doit_datahub_warehouse_integrations" "filtered" {
  filter     = "warehouseType:bigquery|status:active|dataset:${replace(doit_datahub_warehouse_integration.this.dataset, " ", "%20")}"
  sort_by    = "updateTime"
  sort_order = "desc"
  depends_on = [doit_datahub_warehouse_integration.this]
}
`
	const addr = warehousesAddr + "filtered"
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccWarehousePreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg, Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPair(addr, "items.0.id", warehouseAddr, "id"),
				resource.TestCheckResourceAttrPair(addr, "items.0.etag", warehouseAddr, "etag"),
				resource.TestCheckResourceAttr(addr, "items.0.dataset", f.target),
				resource.TestCheckResourceAttr(addr, "items.0.bigquery.view", f.view),
				resource.TestCheckResourceAttr(addr, "items.0.bigquery.max_bytes_billed", "10737418240"),
				resource.TestCheckResourceAttr(addr, "items.0.lookback_days", "5"),
				resource.TestCheckResourceAttr(addr, "row_count", "1"),
			), ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(addr, tfjsonpath.New("items").AtSliceIndex(0).AtMapKey("snowflake"), knownvalue.Null()),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New("max_results"), knownvalue.Null()),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New("page_token"), knownvalue.Null()),
			}},
			driftStep(cfg),
		},
	})
}

// Limit pagination to two test-owned integrations, regardless of other runs
// on the same tenant. Both must exist before the first page is read.
func warehousePagesConfig() string {
	a, b := newTestAccWarehouseFixture(), newTestAccWarehouseFixture()
	return a.namedConfig("a", "", "") + b.namedConfig("b", "", "") + `
locals {
  filter = "dataset:${doit_datahub_warehouse_integration.a.dataset},${doit_datahub_warehouse_integration.b.dataset}"
}

data "doit_datahub_warehouse_integrations" "first" {
  filter      = local.filter
  sort_by     = "createTime"
  sort_order  = "asc"
  max_results = 1
  depends_on  = [doit_datahub_warehouse_integration.a, doit_datahub_warehouse_integration.b]
}
`
}

func TestAccDatahubWarehouseIntegrationsDataSource_Pagination(t *testing.T) {
	cfg := warehousePagesConfig() + `
data "doit_datahub_warehouse_integrations" "all" {
  filter     = local.filter
  sort_by    = "createTime"
  sort_order = "asc"
  depends_on = [doit_datahub_warehouse_integration.a, doit_datahub_warehouse_integration.b]
}

data "doit_datahub_warehouse_integrations" "second" {
  filter      = local.filter
  sort_by     = "createTime"
  sort_order  = "asc"
  max_results = 1
  page_token  = data.doit_datahub_warehouse_integrations.first.page_token
}

data "doit_datahub_warehouse_integrations" "rest" {
  filter     = local.filter
  sort_by    = "createTime"
  sort_order = "asc"
  page_token = data.doit_datahub_warehouse_integrations.first.page_token
}

output "matches" {
  value = toset(data.doit_datahub_warehouse_integrations.all.items[*].id) == toset([
    doit_datahub_warehouse_integration.a.id, doit_datahub_warehouse_integration.b.id
  ])
}
`
	const first, second, all, rest = warehousesAddr + "first", warehousesAddr + "second", warehousesAddr + "all", warehousesAddr + "rest"
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccWarehousePreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg, Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckOutput("matches", "true"),
				resource.TestCheckResourceAttr(all, "items.#", "2"),
				resource.TestCheckResourceAttr(first, "items.#", "1"),
				resource.TestCheckResourceAttr(second, "items.#", "1"),
				resource.TestCheckResourceAttr(rest, "items.#", "1"),
				resource.TestCheckResourceAttrPair(first, "items.0.id", all, "items.0.id"),
				resource.TestCheckResourceAttrPair(second, "items.0.id", all, "items.1.id"),
				resource.TestCheckResourceAttrPair(rest, "items.0.id", all, "items.1.id"),
				resource.TestCheckResourceAttr(first, "row_count", "2"),
				testCheckListPaginationRowCounts(first, second, true),
				testCheckListPaginationRowCounts(first, rest, true),
			), ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(first, tfjsonpath.New("page_token"), knownvalue.NotNull()),
				statecheck.ExpectKnownValue(second, tfjsonpath.New("page_token"), knownvalue.Null()),
				statecheck.ExpectKnownValue(rest, tfjsonpath.New("max_results"), knownvalue.Null()),
				statecheck.ExpectKnownValue(rest, tfjsonpath.New("page_token"), knownvalue.Null()),
			}},
			driftStep(cfg),
		},
	})
}

func TestAccDatahubWarehouseIntegrationsDataSource_Empty(t *testing.T) {
	cfg := fmt.Sprintf(`data "doit_datahub_warehouse_integrations" "empty" { filter = "dataset:%s" }`, newTestAccWarehouseFixture().target)
	const addr = warehousesAddr + "empty"
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccPreCheckFunc(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg, ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(addr, tfjsonpath.New("items"), knownvalue.ListExact([]knownvalue.Check{})),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New("row_count"), knownvalue.Int64Exact(0)),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New("page_token"), knownvalue.Null()),
			}},
			driftStep(cfg),
		},
	})
}

func TestAccDatahubWarehouseIntegrationsDataSource_InvalidToken(t *testing.T) {
	cfg := warehousePagesConfig()
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProvidersProtoV6Factories,
		PreCheck:                 testAccWarehousePreCheck(t),
		TerraformVersionChecks:   testAccTFVersionChecks,
		Steps: []resource.TestStep{
			{Config: cfg, Check: resource.TestCheckResourceAttrSet(warehousesAddr+"first", "page_token")},
			{Config: cfg + `
data "doit_datahub_warehouse_integrations" "invalid" {
  filter      = local.filter
  sort_by     = "createTime"
  sort_order  = "desc"
  max_results = 1
  page_token  = data.doit_datahub_warehouse_integrations.first.page_token
}
`, ExpectError: regexp.MustCompile("(?s)pagination_token_invalid.*page_token may be invalid or expired")},
		},
	})
}
