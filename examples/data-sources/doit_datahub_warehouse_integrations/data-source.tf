# Discover integration IDs for a target DataHub dataset across all pages.
data "doit_datahub_warehouse_integrations" "metrics" {
  filter = "dataset:business-metrics"
}

output "integration_ids" {
  value = data.doit_datahub_warehouse_integrations.metrics.items[*].id
}

# Read the first ten active BigQuery integrations in creation order.
data "doit_datahub_warehouse_integrations" "first" {
  filter      = "warehouseType:bigquery|status:active"
  sort_by     = "createTime"
  sort_order  = "asc"
  max_results = 10
}

# Only read the next page when the first page returned a token.
data "doit_datahub_warehouse_integrations" "second" {
  count       = data.doit_datahub_warehouse_integrations.first.page_token != null ? 1 : 0
  filter      = "warehouseType:bigquery|status:active"
  sort_by     = "createTime"
  sort_order  = "asc"
  max_results = 10
  page_token  = data.doit_datahub_warehouse_integrations.first.page_token
}

output "next_page_token" {
  value = one(data.doit_datahub_warehouse_integrations.second[*].page_token)
}
