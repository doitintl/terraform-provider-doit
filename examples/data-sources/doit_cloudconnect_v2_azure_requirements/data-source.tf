locals {
  tenant_id           = "11111111-1111-4111-8111-111111111111"
  management_group_id = "example-platform"
  feature_ids         = ["advisor", "cloud-diagrams"]
}

# Resolve what DoiT's application needs at the management group for the
# selected features. Pin policy_version so that a new policy snapshot does not
# change the role assignments built from the output.
data "doit_cloudconnect_v2_azure_requirements" "this" {
  tenant_id           = local.tenant_id
  management_group_id = local.management_group_id
  feature_ids         = local.feature_ids
  policy_version      = "2026-12-01"
}

locals {
  requirements = data.doit_cloudconnect_v2_azure_requirements.this
}

# The service principal of DoiT's multi-tenant application in your tenant.
resource "azuread_service_principal" "doit" {
  client_id    = local.requirements.identity.application_id
  use_existing = true
}

# One role assignment per required role. Each must have your customer binding
# as its description, or doit_cloudconnect_v2_azure_management_group cannot
# connect the group. Azure can take a few minutes to show a new role
# assignment.
resource "azurerm_role_assignment" "doit" {
  for_each = { for r in local.requirements.roles : r.name => r.role_definition_id }

  scope              = "/providers/Microsoft.Management/managementGroups/${local.management_group_id}"
  role_definition_id = "/providers/Microsoft.Management/managementGroups/${local.management_group_id}/providers/Microsoft.Authorization/roleDefinitions/${each.value}"
  principal_id       = azuread_service_principal.doit.object_id
  description        = local.requirements.identity.customer_binding
}

# Without tenant_id, management_group_id and feature_ids, list the features
# of the catalog.
data "doit_cloudconnect_v2_azure_requirements" "catalog" {}

output "available_features" {
  value = {
    for f in data.doit_cloudconnect_v2_azure_requirements.catalog.features : f.id => f.status
  }
}
