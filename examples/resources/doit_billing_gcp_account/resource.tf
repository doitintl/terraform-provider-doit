locals {
  billing_account_id = "012345-6789AB-CDEF01"
  export_project_id  = "example-project"
  export_dataset_id  = "billing_export"
}

# The DoiT service account that reads the billing data, and the roles it needs
data "doit_billing_gcp_requirements" "this" {}

locals {
  doit_member = "serviceAccount:${data.doit_billing_gcp_requirements.this.service_account_email}"
}

resource "google_billing_account_iam_member" "doit" {
  for_each = toset([for grant in data.doit_billing_gcp_requirements.this.grants : grant.role if grant.target == "billing_account"])

  billing_account_id = local.billing_account_id
  role               = each.value
  member             = local.doit_member
}

resource "google_bigquery_dataset_iam_member" "doit" {
  for_each = toset([for grant in data.doit_billing_gcp_requirements.this.grants : grant.role if grant.target == "export_dataset"])

  project    = local.export_project_id
  dataset_id = local.export_dataset_id
  role       = each.value
  member     = local.doit_member
}

# Connect the billing account. The detailed usage cost export must already be
# enabled. The provider retries while the access granted above propagates.
resource "doit_billing_gcp_account" "this" {
  billing_account_id = local.billing_account_id
  export_project_id  = local.export_project_id
  export_dataset_id  = local.export_dataset_id

  depends_on = [
    google_billing_account_iam_member.doit,
    google_bigquery_dataset_iam_member.doit,
  ]
}
