# Every Azure subscription with a billing connection
data "doit_billing_v2_azure_subscriptions" "all" {}

output "total_subscriptions" {
  value = data.doit_billing_v2_azure_subscriptions.all.row_count
}

# Map each subscription to the storage account that receives its exports
output "storage_account_by_subscription" {
  value = {
    for s in data.doit_billing_v2_azure_subscriptions.all.items : s.subscription_id => s.storage_account
  }
}

# Subscriptions whose exports DoiT has not imported yet
output "not_yet_ingested" {
  value = [
    for s in data.doit_billing_v2_azure_subscriptions.all.items : s.subscription_id if !s.is_billing_ingested
  ]
}

# Read one page at a time
data "doit_billing_v2_azure_subscriptions" "page1" {
  max_results = 10
}

# Only while there is a next page: without a token, the read would start over
data "doit_billing_v2_azure_subscriptions" "page2" {
  count       = data.doit_billing_v2_azure_subscriptions.page1.page_token != null ? 1 : 0
  max_results = 10
  page_token  = data.doit_billing_v2_azure_subscriptions.page1.page_token
}

output "page2_subscriptions" {
  value = one(data.doit_billing_v2_azure_subscriptions.page2[*].items[*].subscription_id)
}
