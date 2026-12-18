variable "project_id" {
  type        = string
  description = "Google Cloud project with a DataHub BigQuery connection."
}

variable "source_dataset" {
  type        = string
  description = "BigQuery dataset containing the metrics view."
}

variable "view" {
  type    = string
  default = "datahub_metrics"
}

variable "target_dataset" {
  type    = string
  default = "business-metrics"
}

resource "doit_datahub_warehouse_integration" "metrics" {
  warehouse_type    = "bigquery"
  dataset           = var.target_dataset
  lookback_days     = 3
  run_cadence_hours = 8

  bigquery = {
    project_id       = var.project_id
    dataset          = var.source_dataset
    view             = var.view
    max_bytes_billed = 10737418240
  }
}
