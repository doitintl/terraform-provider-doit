# Resolve what the IAM role of an AWS account needs for the selected
# features. Pin policy_version so that a new policy snapshot does not change
# the IAM resources built from the output.
data "doit_cloudconnect_v2_aws_requirements" "account" {
  scope_kind     = "aws_account"
  account_id     = "123456789012"
  feature_ids    = ["core"]
  policy_version = "2026-12-03"
}

output "role_name" {
  value = data.doit_cloudconnect_v2_aws_requirements.account.identity.role_name
}

output "preconditions" {
  value = data.doit_cloudconnect_v2_aws_requirements.account.preconditions.status
}

output "customer_managed_policies" {
  value = [for p in data.doit_cloudconnect_v2_aws_requirements.account.policies : p.name]
}

# Without feature_ids, list the features of the catalog.
data "doit_cloudconnect_v2_aws_requirements" "catalog" {
  scope_kind = "aws_account"
}

output "available_features" {
  value = {
    for f in data.doit_cloudconnect_v2_aws_requirements.catalog.features : f.id => f.status
  }
}
