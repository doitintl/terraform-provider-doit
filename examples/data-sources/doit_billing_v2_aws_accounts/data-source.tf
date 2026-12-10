# Every AWS management (payer) account with a billing onboarding
data "doit_billing_v2_aws_accounts" "all" {}

output "total_accounts" {
  value = data.doit_billing_v2_aws_accounts.all.row_count
}

# Map each account to where its onboarding is
output "state_by_account" {
  value = {
    for a in data.doit_billing_v2_aws_accounts.all.items : a.account_id => a.state
  }
}

# Accounts still onboarding, with their next step
output "onboarding" {
  value = {
    for a in data.doit_billing_v2_aws_accounts.all.items : a.account_id => a.next if a.state != "active"
  }
}

# Read one page at a time
data "doit_billing_v2_aws_accounts" "page1" {
  max_results = 10
}

# Only while there is a next page: without a token, the read would start over
data "doit_billing_v2_aws_accounts" "page2" {
  count       = data.doit_billing_v2_aws_accounts.page1.page_token != null ? 1 : 0
  max_results = 10
  page_token  = data.doit_billing_v2_aws_accounts.page1.page_token
}

output "page2_accounts" {
  value = one(data.doit_billing_v2_aws_accounts.page2[*].items[*].account_id)
}
