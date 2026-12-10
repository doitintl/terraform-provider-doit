# Resolve what DoiT needs in the Azure subscription whose billing it onboards,
# create it with the azurerm provider, then connect the subscription.
data "doit_billing_v2_azure_requirements" "this" {}

locals {
  requirements = data.doit_billing_v2_azure_requirements.this
  location     = "westeurope"
}

data "azurerm_subscription" "current" {}

resource "azurerm_resource_group" "billing_export" {
  name     = local.requirements.defaults.resource_group
  location = local.location
}

# The storage account that receives the Cost Management exports. It must have
# the required tags. storage_account_name is the next free name for the
# customer and changes once a subscription is connected, so the name is kept
# as created instead of following it, which would replace the account.
resource "azurerm_storage_account" "billing_export" {
  name                     = local.requirements.storage_account_name
  resource_group_name      = azurerm_resource_group.billing_export.name
  location                 = azurerm_resource_group.billing_export.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
  tags                     = local.requirements.required_storage_account_tags

  lifecycle {
    ignore_changes = [name]
  }
}

resource "azurerm_storage_container" "billing_export" {
  name               = local.requirements.defaults.container
  storage_account_id = azurerm_storage_account.billing_export.id
}

# Delete exported files after the recommended retention. A prefix matches the
# start of blob names, so the trailing "/" keeps folders that only start with
# the same name (such as exportfiles2) out of the rule.
resource "azurerm_storage_management_policy" "billing_export" {
  storage_account_id = azurerm_storage_account.billing_export.id

  rule {
    name    = "doit-billing-export-retention"
    enabled = true
    filters {
      blob_types   = ["blockBlob"]
      prefix_match = ["${local.requirements.defaults.container}/${local.requirements.defaults.directory_prefix}/"]
    }
    actions {
      base_blob {
        delete_after_days_since_modification_greater_than = local.requirements.defaults.blob_retention_days
      }
    }
  }
}

# Azure Lighthouse delegation that gives DoiT access to the resource group of
# the storage account. The IDs are used as the data source returns them.
resource "azurerm_lighthouse_definition" "doit" {
  name               = local.requirements.lighthouse.msp_offer_name
  managing_tenant_id = local.requirements.lighthouse.managed_by_tenant_id
  scope              = data.azurerm_subscription.current.id

  dynamic "authorization" {
    for_each = local.requirements.lighthouse.authorizations
    content {
      principal_id           = authorization.value.principal_id
      role_definition_id     = authorization.value.role_definition_id
      principal_display_name = authorization.value.display_name
    }
  }
}

resource "azurerm_lighthouse_assignment" "doit" {
  scope                    = azurerm_resource_group.billing_export.id
  lighthouse_definition_id = azurerm_lighthouse_definition.doit.id
}

# The export's schedule starts the day after it is created; time_static keeps
# that date fixed on later plans.
resource "time_static" "export_start" {}

# The required daily export into the container and folder. azurerm has no
# arguments for the compression mode and the overwrite behavior: check them
# against local.requirements.export_settings in the Azure portal.
resource "azurerm_subscription_cost_management_export" "actual_cost" {
  name                         = "doit-billing-actual-cost"
  subscription_id              = data.azurerm_subscription.current.id
  recurrence_type              = local.requirements.export_settings.recurrence
  recurrence_period_start_date = timeadd(time_static.export_start.rfc3339, "24h")
  recurrence_period_end_date   = timeadd(time_static.export_start.rfc3339, "87600h")
  file_format                  = local.requirements.export_settings.file_format

  export_data_storage_location {
    container_id     = azurerm_storage_container.billing_export.id
    root_folder_path = local.requirements.defaults.directory_prefix
  }

  export_data_options {
    type       = local.requirements.export_settings.required_export_type
    time_frame = "MonthToDate"
  }
}

# DoiT checks its Lighthouse access and the manifests of the export, then
# ingests the export daily. An export writes its first manifest when it runs,
# and a new export runs on its schedule: run it once (Run now in the Azure
# portal) before applying this resource, or the create fails until it has run.
# Destroying the resource disconnects DoiT; the Azure resources above stay.
resource "doit_billing_v2_azure_subscription" "this" {
  subscription_id  = data.azurerm_subscription.current.subscription_id
  storage_account  = azurerm_storage_account.billing_export.name
  resource_group   = azurerm_resource_group.billing_export.name
  container        = azurerm_storage_container.billing_export.name
  directory_prefix = local.requirements.defaults.directory_prefix

  depends_on = [
    azurerm_lighthouse_assignment.doit,
    azurerm_subscription_cost_management_export.actual_cost,
  ]
}
