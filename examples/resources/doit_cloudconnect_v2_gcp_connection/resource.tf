locals {
  project_id = "example-project"
  role_id    = "doit_cmp_role"
}

# What DoiT needs on the project for the selected features. Pin policy_version
# so that a new policy snapshot does not change the custom role on the next
# plan.
data "doit_cloudconnect_v2_gcp_requirements" "project" {
  scope_kind     = "gcp_project"
  project_id     = local.project_id
  feature_ids    = ["core"]
  policy_version = "2026-12-01"
}

locals {
  identity = data.doit_cloudconnect_v2_gcp_requirements.project.identity
}

# The APIs DoiT's own setup script enables in the service account's project
resource "google_project_service" "doit" {
  for_each = toset(["cloudresourcemanager.googleapis.com", "serviceusage.googleapis.com"])

  project            = local.identity.service_account_project_id
  service            = each.value
  disable_on_destroy = false
}

# The service account DoiT impersonates. Its description ties it to your DoiT
# account, and the registration is refused without it.
resource "google_service_account" "doit" {
  project      = local.identity.service_account_project_id
  account_id   = local.identity.service_account_id
  display_name = "DoiT Console"
  description  = local.identity.customer_binding

  depends_on = [google_project_service.doit]

  lifecycle {
    precondition {
      condition     = local.identity.customer_binding != null
      error_message = "DoiT returned no description for the service account. See `preconditions.findings` of the requirements read: a selected feature may not be in your plan."
    }
  }
}

resource "google_project_iam_custom_role" "doit" {
  project     = local.project_id
  role_id     = local.role_id
  title       = "DoiT Console Service Account"
  permissions = data.doit_cloudconnect_v2_gcp_requirements.project.permissions
}

resource "google_project_iam_member" "doit" {
  project = local.project_id
  role    = google_project_iam_custom_role.doit.name
  member  = google_service_account.doit.member
}

resource "google_service_account_iam_member" "doit_impersonation" {
  service_account_id = google_service_account.doit.name
  role               = local.identity.impersonation_role
  member             = local.identity.impersonation_principal
}

# Connect the project. The provider retries while the access granted above
# propagates in Google Cloud, which can take longer than the default timeout.
resource "doit_cloudconnect_v2_gcp_connection" "project" {
  scope_kind  = "gcp_project"
  project_id  = local.project_id
  role_id     = google_project_iam_custom_role.doit.role_id
  feature_ids = ["core"]

  service_account = {
    email      = google_service_account.doit.email
    unique_id  = google_service_account.doit.unique_id
    project_id = google_service_account.doit.project
  }

  timeouts = {
    create = "15m"
  }

  depends_on = [
    google_project_iam_member.doit,
    google_service_account_iam_member.doit_impersonation,
  ]
}

# Connect an organization with BigQuery FinOps, storing its logs in the EU.
# The feature exists only at organization scope.
resource "doit_cloudconnect_v2_gcp_connection" "organization" {
  scope_kind      = "gcp_organization"
  organization_id = "123456789012"
  feature_ids     = ["core", "bigquery-finops"]

  service_account = {
    email      = "doit-connect@example-admin-project.iam.gserviceaccount.com"
    unique_id  = "100000000000000000002"
    project_id = "example-admin-project"
  }

  feature_inputs = {
    bigquery_finops = {
      location = "EU"
    }
  }
}
