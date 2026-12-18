variable "integration_id" {
  type        = string
  description = "ID of an existing DataHub warehouse integration."
}

data "doit_datahub_warehouse_integration" "metrics" {
  id = var.integration_id
}

output "latest_run" {
  value = {
    dataset = data.doit_datahub_warehouse_integration.metrics.dataset
    status  = data.doit_datahub_warehouse_integration.metrics.last_run_status
    error   = data.doit_datahub_warehouse_integration.metrics.last_error
  }
}
