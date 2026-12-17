variable "cartesia_admin_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "doit_integration_connection" "cartesia" {
  provider_id = "cartesia"
  auth_method = "apiKey"
  config = {
    organization = "my-org"
    plan         = "pro"
  }
  credentials_wo     = { apiKey = var.cartesia_admin_key }
  credential_version = 1
}

variable "datadog_keys" {
  type = object({
    apiKey         = string
    applicationKey = string
  })
  sensitive = true
  ephemeral = true
}

resource "doit_integration_connection" "datadog" {
  provider_id        = "datadog"
  auth_method        = "apiAndApplicationKey"
  config             = { orgIdRegion = "US1" }
  credentials_wo     = var.datadog_keys
  credential_version = 1
}
