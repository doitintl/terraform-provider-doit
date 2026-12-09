# Import by the connection id, which the API assigns. A create for a tenant
# whose management group your DoiT customer has connected already fails with
# the id to use.
terraform import doit_cloudconnect_v2_azure_management_group.this microsoft-azure-11111111-1111-4111-8111-111111111111
