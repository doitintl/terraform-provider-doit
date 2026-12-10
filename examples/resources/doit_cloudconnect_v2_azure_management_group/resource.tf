locals {
  tenant_id           = "11111111-1111-4111-8111-111111111111"
  management_group_id = "example-platform"
  feature_ids         = ["advisor", "cloud-diagrams"]
}

# DoiT's application needs the roles of the selected features at the
# management group before the group can be connected, each role assignment
# with your DoiT customer's binding as its description. Resolve both from the
# Cloud Connect requirements. Pin policy_version so that a new policy snapshot
# does not change the role assignments on the next plan.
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

# One role assignment per required role. Without the customer binding as the
# description, the connection cannot be created.
resource "azurerm_role_assignment" "doit" {
  for_each = { for r in local.requirements.roles : r.name => r.role_definition_id }

  scope              = "/providers/Microsoft.Management/managementGroups/${local.management_group_id}"
  role_definition_id = "/providers/Microsoft.Management/managementGroups/${local.management_group_id}/providers/Microsoft.Authorization/roleDefinitions/${each.value}"
  principal_id       = azuread_service_principal.doit.object_id
  description        = local.requirements.identity.customer_binding
}

# Connect the management group once the roles are assigned. Azure can take a
# few minutes to make a new role assignment visible. The API does not report
# that as retryable, so an apply right after the assignment can fail with
# azure_customer_binding_required: apply again.
#
# An Azure tenant can have one management group connection, across all DoiT
# customers.
resource "doit_cloudconnect_v2_azure_management_group" "this" {
  tenant_id           = local.tenant_id
  management_group_id = local.management_group_id
  feature_ids         = local.feature_ids

  depends_on = [azurerm_role_assignment.doit]
}
