# Look up the connection of a Google Cloud project
data "doit_cloudconnect_v2_gcp_connections" "by_project" {
  filter = "scopeKind:gcp_project|projectId:my-project"
}

data "doit_cloudconnect_v2_gcp_connection" "example" {
  id = one(data.doit_cloudconnect_v2_gcp_connections.by_project.items[*].id)
}

output "service_account" {
  value = data.doit_cloudconnect_v2_gcp_connection.example.service_account.email
}

output "feature_ids" {
  value = data.doit_cloudconnect_v2_gcp_connection.example.feature_ids
}

# Last health check DoiT recorded, per feature
output "health" {
  value = data.doit_cloudconnect_v2_gcp_connection.example.health
}
