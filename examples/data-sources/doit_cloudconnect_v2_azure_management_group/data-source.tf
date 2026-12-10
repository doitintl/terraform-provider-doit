# An Azure tenant has at most one management group connection; look it up by tenant
data "doit_cloudconnect_v2_azure_management_groups" "by_tenant" {
  filter = "tenantId:11111111-1111-4111-8111-111111111111"
}

data "doit_cloudconnect_v2_azure_management_group" "example" {
  id = one(data.doit_cloudconnect_v2_azure_management_groups.by_tenant.items[*].id)
}

output "management_group_id" {
  value = data.doit_cloudconnect_v2_azure_management_group.example.management_group_id
}

output "feature_ids" {
  value = data.doit_cloudconnect_v2_azure_management_group.example.feature_ids
}

# Latest verification of the selected features
output "feature_verification" {
  value = data.doit_cloudconnect_v2_azure_management_group.example.feature_verification
}
