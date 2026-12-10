# List every Azure management group connection
data "doit_cloudconnect_v2_azure_management_groups" "all" {}

# Connections with the advisor feature
data "doit_cloudconnect_v2_azure_management_groups" "advisor" {
  filter = "featureIds:advisor"
}

# The connection of one Azure tenant
data "doit_cloudconnect_v2_azure_management_groups" "by_tenant" {
  filter = "tenantId:11111111-1111-4111-8111-111111111111"
}

output "total_connections" {
  value = data.doit_cloudconnect_v2_azure_management_groups.all.row_count
}

# Map Azure tenant IDs to their selected features
output "features_by_tenant" {
  value = {
    for g in data.doit_cloudconnect_v2_azure_management_groups.advisor.items : g.tenant_id => g.feature_ids
  }
}

output "connection_id" {
  value = one(data.doit_cloudconnect_v2_azure_management_groups.by_tenant.items[*].id)
}
