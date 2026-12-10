# The billing onboarding of one AWS management (payer) account, by its account ID
data "doit_billing_v2_aws_account" "example" {
  id = "123456789012"
}

# "active" once billing is active
output "state" {
  value = data.doit_billing_v2_aws_account.example.state
}

# The next onboarding step, null once billing is active
output "next" {
  value = data.doit_billing_v2_aws_account.example.next
}

# The export billing is active with
output "selected_export" {
  value = one([
    for e in try(data.doit_billing_v2_aws_account.example.exports.items, []) : e.name if e.selected
  ])
}
