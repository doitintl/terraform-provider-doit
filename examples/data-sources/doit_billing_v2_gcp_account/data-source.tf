data "doit_billing_v2_gcp_account" "this" {
  id = "012345-6789AB-CDEF01"
}

# Warns on plan and apply until DoiT has activated the connection
check "billing_account_active" {
  assert {
    condition     = data.doit_billing_v2_gcp_account.this.status == "active"
    error_message = "The billing account connection is ${data.doit_billing_v2_gcp_account.this.status}. ${coalesce(data.doit_billing_v2_gcp_account.this.failure_reason, "DoiT activates a new connection in the background, which takes up to about 40 minutes.")}"
  }
}
