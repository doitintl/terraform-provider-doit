# List every Google Cloud connection
data "doit_cloudconnect_v2_gcp_connections" "all" {}

# Organization connections with BigQuery FinOps
data "doit_cloudconnect_v2_gcp_connections" "finops" {
  filter = "scopeKind:gcp_organization|featureIds:bigquery-finops"
}

# The connection of one project (organizationId, projectId and datasetId need scopeKind)
data "doit_cloudconnect_v2_gcp_connections" "by_project" {
  filter = "scopeKind:gcp_project|projectId:my-project"
}

output "total_connections" {
  value = data.doit_cloudconnect_v2_gcp_connections.all.row_count
}

# Map connection IDs to their scope
output "scopes" {
  value = {
    for c in data.doit_cloudconnect_v2_gcp_connections.all.items :
    c.id => coalesce(c.organization_id, c.dataset_id != null ? "${c.project_id}.${c.dataset_id}" : c.project_id)
  }
}

output "finops_organizations" {
  value = [for c in data.doit_cloudconnect_v2_gcp_connections.finops.items : c.organization_id]
}

output "connection_id" {
  value = one(data.doit_cloudconnect_v2_gcp_connections.by_project.items[*].id)
}
