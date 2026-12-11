# What a project connection with the core feature needs
data "doit_cloudconnect_v2_gcp_requirements" "project" {
  scope_kind  = "gcp_project"
  project_id  = "example-project"
  feature_ids = ["core"]
}

# The permissions to grant to the service account on the project
output "project_permissions" {
  value = data.doit_cloudconnect_v2_gcp_requirements.project.permissions
}

# What an organization connection with BigQuery FinOps needs. The feature
# exists only at organization scope. policy_version pins the permission list.
data "doit_cloudconnect_v2_gcp_requirements" "organization" {
  scope_kind      = "gcp_organization"
  organization_id = "123456789012"
  feature_ids     = ["core", "bigquery-finops"]
  policy_version  = "2026-12-01"

  identity_inputs = {
    project_id = "example-admin-project"
  }

  feature_inputs = {
    bigquery_finops = {
      location = "EU"
    }
  }
}

# The permissions each feature needs on the organization
output "organization_feature_permissions" {
  value = data.doit_cloudconnect_v2_gcp_requirements.organization.features
}
