# The billing connection of one Azure subscription, by its subscription ID
data "doit_billing_v2_azure_subscription" "example" {
  id = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
}

# The export folders DoiT discovered; focus_directory is null without a
# FocusCost export
output "directory" {
  value = data.doit_billing_v2_azure_subscription.example.directory
}

output "focus_directory" {
  value = data.doit_billing_v2_azure_subscription.example.focus_directory
}

# false until DoiT's next daily billing import after the connection is made
# or moved
output "is_billing_ingested" {
  value = data.doit_billing_v2_azure_subscription.example.is_billing_ingested
}
