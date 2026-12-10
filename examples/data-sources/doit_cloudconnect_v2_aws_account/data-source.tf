# The connection id embeds the IAM role id, so look it up by account first
data "doit_cloudconnect_v2_aws_accounts" "by_account" {
  filter = "accountId:123456789012"
}

data "doit_cloudconnect_v2_aws_account" "example" {
  id = one(data.doit_cloudconnect_v2_aws_accounts.by_account.items[*].id)
}

output "role_arn" {
  value = data.doit_cloudconnect_v2_aws_account.example.role_arn
}

# Per-feature health of the connection
output "health" {
  value = data.doit_cloudconnect_v2_aws_account.example.health
}
