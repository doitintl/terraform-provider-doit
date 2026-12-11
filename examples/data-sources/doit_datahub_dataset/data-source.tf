# Retrieve a DataHub dataset by its name
data "doit_datahub_dataset" "example" {
  name = "My Custom Dataset"
}

# Output dataset details
output "dataset_description" {
  value = data.doit_datahub_dataset.example.description
}

output "dataset_display_name" {
  value = data.doit_datahub_dataset.example.display_name
}

output "dataset_logo_name" {
  value = data.doit_datahub_dataset.example.logo_name
}

output "dataset_anomaly_detection" {
  value = data.doit_datahub_dataset.example.anomaly_detection
}

output "dataset_records" {
  value = data.doit_datahub_dataset.example.records
}

output "dataset_updated_by" {
  value = data.doit_datahub_dataset.example.updated_by
}

output "dataset_last_updated" {
  value = data.doit_datahub_dataset.example.last_updated
}

# Dimensions and metrics that DoiT's DataHub metadata pipeline has materialized
# for the dataset. Both are empty until ingested events have been processed.
output "dataset_dimensions" {
  description = "Dimension keys usable in Cloud Analytics filters, groupings and allocations"
  value       = [for d in data.doit_datahub_dataset.example.dimensions : "${d.type}:${d.key}"]
}

output "dataset_metric_keys" {
  description = "Ingested metric keys with the number of events that reported them"
  value       = { for m in data.doit_datahub_dataset.example.metrics : m.key => m.count }
}
