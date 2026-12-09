# DoiT's application needs the roles of the selected features at the
# management group before the group can be connected. Each role assignment
# must have your DoiT customer's binding (identity.customerBinding of the
# Cloud Connect requirements) as its description. Get both from the DoiT
# console or POST /onboarding/v2/cloud-connect/azure/requirements; the setup
# script the requirements return creates the role assignments. Azure can take
# a few minutes to show a new role assignment; until then the create fails.
#
# An Azure tenant can have one management group connection, across all DoiT
# customers.
resource "doit_cloudconnect_v2_azure_management_group" "this" {
  tenant_id           = "11111111-1111-4111-8111-111111111111"
  management_group_id = "example-platform"
  feature_ids         = ["advisor", "cloud-diagrams"]
}
