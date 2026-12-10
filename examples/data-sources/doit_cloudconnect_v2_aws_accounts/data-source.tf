# List every AWS account connection
data "doit_cloudconnect_v2_aws_accounts" "all" {}

# Connections with the core feature
data "doit_cloudconnect_v2_aws_accounts" "core" {
  filter = "featureIds:core"
}

# The connection of one AWS account
data "doit_cloudconnect_v2_aws_accounts" "by_account" {
  filter = "accountId:123456789012"
}

output "total_connections" {
  value = data.doit_cloudconnect_v2_aws_accounts.all.row_count
}

# Map AWS account IDs to their selected features
output "features_by_account" {
  value = {
    for a in data.doit_cloudconnect_v2_aws_accounts.core.items : a.account_id => a.feature_ids
  }
}

output "connection_id" {
  value = one(data.doit_cloudconnect_v2_aws_accounts.by_account.items[*].id)
}
