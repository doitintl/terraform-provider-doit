# What DoiT needs on the project for the selected features
data "doit_cloudconnect_v2_gcp_requirements" "project" {
  scope_kind  = "gcp_project"
  project_id  = "example-project"
  feature_ids = ["core"]
}

locals {
  # The service account, the role and the permissions to set up
  setup = jsondecode(one(data.doit_cloudconnect_v2_gcp_requirements.project.artifacts).parameters)
}

# The service account DoiT impersonates. Its description ties it to your DoiT
# account, and the registration is refused without it.
resource "google_service_account" "doit" {
  project      = local.setup.projectId
  account_id   = local.setup.serviceAccountId
  display_name = "DoiT Console"
  description  = local.setup.customerBinding
}

resource "google_project_iam_custom_role" "doit" {
  project     = local.setup.projectId
  role_id     = local.setup.roleId
  title       = "DoiT Console Service Account"
  permissions = local.setup.permissions
}

resource "google_project_iam_member" "doit" {
  project = local.setup.projectId
  role    = google_project_iam_custom_role.doit.name
  member  = google_service_account.doit.member
}

resource "google_service_account_iam_member" "doit_impersonation" {
  service_account_id = google_service_account.doit.name
  role               = "roles/iam.serviceAccountTokenCreator"
  member             = local.setup.impersonationMember
}

# Connect the project. The provider retries while the access granted above
# propagates in Google Cloud.
resource "doit_cloudconnect_v2_gcp_connection" "project" {
  scope_kind      = "gcp_project"
  project_id      = "example-project"
  role_id         = local.setup.roleId
  feature_ids     = ["core"]
  catalog_version = data.doit_cloudconnect_v2_gcp_requirements.project.catalog_version

  service_account = {
    email      = google_service_account.doit.email
    unique_id  = google_service_account.doit.unique_id
    project_id = local.setup.projectId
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
