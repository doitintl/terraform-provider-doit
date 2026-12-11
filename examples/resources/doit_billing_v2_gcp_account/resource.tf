locals {
  billing_account_id = "012345-6789AB-CDEF01"
  export_project_id  = "example-project"
  export_dataset_id  = "billing_export"
}

# The DoiT service account that reads the billing data, and the roles it needs
data "doit_billing_v2_gcp_requirements" "this" {}

resource "google_billing_account_iam_member" "doit" {
  for_each = toset([for grant in data.doit_billing_v2_gcp_requirements.this.grants : grant.role if grant.target == "billing_account"])

  billing_account_id = local.billing_account_id
  role               = each.value
  member             = "serviceAccount:${data.doit_billing_v2_gcp_requirements.this.service_account_email}"
}

# An access entry, not google_bigquery_dataset_iam_member: the IAM resources
# remove authorized views from the dataset. Leave this resource out when the
# dataset already grants the service account, as it does after billing was
# connected in the DoiT console: the google provider refuses a second entry
# and cannot import the existing one.
resource "google_bigquery_dataset_access" "doit" {
  for_each = toset([for grant in data.doit_billing_v2_gcp_requirements.this.grants : grant.role if grant.target == "export_dataset"])

  project       = local.export_project_id
  dataset_id    = local.export_dataset_id
  role          = each.value
  user_by_email = data.doit_billing_v2_gcp_requirements.this.service_account_email
}

# Connect the billing account. The detailed usage cost export must already be
# enabled. The provider retries while the access granted above propagates,
# which can take longer than the default timeout.
resource "doit_billing_v2_gcp_account" "this" {
  billing_account_id = local.billing_account_id
  export_project_id  = local.export_project_id
  export_dataset_id  = local.export_dataset_id

  timeouts = {
    create = "15m"
  }

  depends_on = [
    google_billing_account_iam_member.doit,
    google_bigquery_dataset_access.doit,
  ]
}
