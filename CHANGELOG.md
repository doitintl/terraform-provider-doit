# Changelog

## Unreleased

### FEATURES

- **resource/doit_datahub_warehouse_integration** adds scheduled ingestion from a BigQuery or Snowflake view into a DataHub dataset through the beta v2 API. Changing the source identity or target dataset replaces the integration. Schedule and execution settings can change in place. Import an existing integration by its ID ([#624](https://github.com/doitintl/terraform-provider-doit/issues/624)).
- **data-source/doit_datahub_warehouse_integration, data-source/doit_datahub_warehouse_integrations** read BigQuery and Snowflake integrations by ID or list them with filtering, sorting and pagination. Both expose the source configuration, schedule and latest run statistics. Filter by `dataset` to find an integration ID for import ([#624](https://github.com/doitintl/terraform-provider-doit/issues/624)).

### BREAKING CHANGES

- **data-source/doit_allocation**: Allocation rule components of the legacy type `attribution` are now returned as `allocation_rule`, in `rule.components[*].type` and `rules[*].components[*].type`, as the report, budget and alert data sources already do. The output no longer depends on which spelling the API returns, which changes during the migration to the new names, and a value read from the data source can be used in a `doit_allocation` configuration, which rejects `attribution`. Configurations that compare these attributes with `"attribution"` must compare with `"allocation_rule"`. A group rule's `name` and `description` now fall back to those of the rule's single allocation when the group response leaves them out ([#629](https://github.com/doitintl/terraform-provider-doit/issues/629))

### ENHANCEMENTS

- **data-source/doit_report_query, data-source/doit_dimension**: Support the new `attribution_mapping` dimension type from the synced OpenAPI spec. In `doit_report_query`, `attribution_mapping` selects a field of the customer's Attribute attribution mapping joined on tier 1 (`id` is the mapping field name); it is accepted in `config.group` and `config.filters`, requires `data_source = "attribution"` and at least one `attribution_tier_*` dimension, and is rejected in `config.dimensions` as well as in `doit_report`, `doit_alert` and `doit_budget`.
- **resource/doit_custom_metric, data-source/doit_custom_metric, data-source/doit_custom_metrics**: Each variable has new attributes. `combine_as` (`sum`, `average`, `countDistinct` or `countAverageDaily`; default `sum`) sets how its values combine, and `count_dimension` (`type` and `key`) sets the dimension a `countDistinct` or `countAverageDaily` variable counts instead of the report's count field. `data_window` (`reportInterval`, the default, or `rollingWindow`) selects a rolling seven-day window; the API reports it as `window_length = 7` and `window_unit = "day"`, which follow `data_window` and are filled in on their own (setting either one selects the rolling window), and `days_of_week` limits a rolling window to some days of the week. An update replaces a variable in full, so omitting an attribute resets it: `days_of_week` and `count_dimension` are removed, `combine_as` and `data_window` return to their defaults. The configuration is checked at plan time for a day filter without a rolling window, `reportInterval` next to `window_length` or `window_unit`, a `count_dimension` on a variable that does not count, and a selection of all seven days, which the API stores as a plain rolling window and reads back without `days_of_week` ([#640](https://github.com/doitintl/terraform-provider-doit/pull/640))
- **resource/doit_custom_metric**: A variable that sets `window_length` and `window_unit` instead of `data_window` plans no change on later runs ([#640](https://github.com/doitintl/terraform-provider-doit/pull/640))
- **data-source/doit_cloud_diagrams_schemes**: Each `type` element is validated at plan time against `application`, `infrastructure`, `network` and `template`; the API rejects any other value with `400` ([#641](https://github.com/doitintl/terraform-provider-doit/pull/641))
- **resource/doit_customer_notification, resource/doit_customer_subscription**: An empty string in `emails`, `slack_channels` or `teams_channels` is rejected at plan time instead of by the API with `422` ([#641](https://github.com/doitintl/terraform-provider-doit/pull/641))

### BUG FIXES

- **resource/doit_allocation**: Import, and a refresh that finds a component added outside Terraform, now store `allocation_rule` for a component the API returns as `attribution`. Before, the stored value, and the configuration generated on import, failed the resource's validation of `type` ([#629](https://github.com/doitintl/terraform-provider-doit/issues/629))

### INTERNAL

- Acceptance tests that change a singleton or a shared fixture (`resource.Test`) run in their own CI job, which takes one concurrency group across all runs. All other acceptance tests no longer wait for other pull requests or for a push to `main`. Removed the allocation sweeper, which deleted every allocation of `TEST_USER` after a run, including those of other runs still in progress ([#645](https://github.com/doitintl/terraform-provider-doit/pull/645)).
- Upgraded the DoiT forks of `terraform-plugin-codegen-openapi` and `terraform-plugin-codegen-framework`, which now generate element validators for constrained array items, float64 bounds and `Possible values` for list enums. Removed the hand-written validators they replace in `doit_custom_theme`, `doit_customer_notification`, `doit_user_notification`, `doit_customer_subscription` and `data.doit_service_quotas` ([#641](https://github.com/doitintl/terraform-provider-doit/pull/641))

## v1.14.0 (2026-12-15)

### BREAKING CHANGES

- **resource/doit_budget**: The API now rejects more budget combinations with a 400, and the provider checks them at plan time instead. A `growth_per_period` other than 0 requires `allow_growth` to be true, so `allow_growth = false` together with a rate, and a negative rate, are rejected; to turn growth off, set `allow_growth = false` and `growth_per_period = 0` (or omit the rate). A fixed budget (`type = "fixed"`) cannot have `allow_growth`, a `growth_per_period` other than 0, an enabled `rollover` or `use_prev_spend = true`, and `use_prev_spend = true` cannot be combined with an enabled `rollover`. Turning `use_prev_spend` off on an update now needs `amount` (or `seasonal_amounts`) in the same configuration, because the stored amount of a previous-spend budget is last period's spend. Switching a budget with `seasonal_amounts` from growth also needs `growth_per_period = 0` now, since a rate next to `allow_growth = false` is rejected ([#519](https://github.com/doitintl/terraform-provider-doit/pull/519))
- **data-source/doit_report, data-source/doit_budget, data-source/doit_budgets, data-source/doit_alert, data-source/doit_alerts**: The legacy dimension types are now returned in their current spelling: `attribution` as `allocation_rule` and `attribution_group` as `allocation`, in report `config.dimensions`, `config.filters`, `config.group` and `config.splits` (split, origin and target types) and in budget and alert `scopes`. The `id` of an `allocation_rule` dimension, filter, group or scope, which is the type name, changes with it; allocation ids and label keys are unchanged. The output no longer depends on which spelling the API returns, which changes during the migration to the new names (CMP-51621), and a value read from a data source can be used in a resource configuration without a deprecation warning. Configurations that compare these attributes with `"attribution"` or `"attribution_group"` must compare with the new names ([#535](https://github.com/doitintl/terraform-provider-doit/pull/535), [#533](https://github.com/doitintl/terraform-provider-doit/issues/533))
- **resource/doit_budget, data-source/doit_budget, data-source/doit_budgets**: `amount` is now null for budgets with `use_prev_spend = true`, because the API no longer returns it for them; `current_period_amount` holds last period's spend (after growth). The API now rejects an `amount` sent with `use_prev_spend = true` with a 400, whatever its value (0 too), and the provider rejects `amount` together with `use_prev_spend = true` at plan time. Remove `amount` from such configurations: until now the API ignored it and read back last period's spend. Turning `use_prev_spend` off still needs `amount` (or `seasonal_amounts`). The plan-time check reads the configuration, so an `amount` that `lifecycle { ignore_changes }` keeps is rejected by the API at apply ([#536](https://github.com/doitintl/terraform-provider-doit/pull/536))

### FEATURES

- **resource/doit_cloudconnect_v2_aws_account**: New resource to connect an AWS account to DoiT Cloud Connect through the onboarding API v2. It selects features with `feature_ids` (a set) and takes the inputs of the `real-time-data` feature in `feature_inputs.real_time_data` (`bucket_name` and `bucket_region`), which are required with that feature and rejected without it at plan time (checked on the planned values, so `lifecycle.ignore_changes` on either attribute is honored, and a connection set up before the v2 API without stored inputs plans without changes until it is changed), as is an empty `feature_inputs` block; removing the feature and the block removes the stored inputs. `account_id` and `role_arn` cannot change after creation, so changing either replaces the connection. A create retries while the API reports that the IAM role has not propagated yet (a role created in the same apply), create, update and delete retry while another request is still applying changes to the connection (`409 onboarding.connection_busy`), and an account that is connected already fails with the id to import. Import by the connection `id`, which embeds the IAM role id, not by the account id. `health` replaces `supported_features` of `doit_cloudconnect_aws_account`. Both resources manage the same connection, so do not use both for one account. `catalog_version` is read-only: it shows the catalog version the API recorded on the last change. A failed follow-up step (such as the S3 bucket notification of `real-time-data`) is reported as a warning by every apply that changes the connection while its feature is selected, and by the apply that deselects the feature; the connection is saved ([#557](https://github.com/doitintl/terraform-provider-doit/pull/557), [#542](https://github.com/doitintl/terraform-provider-doit/issues/542))
- **data-source/doit_cloudconnect_v2_aws_requirements**: New data source that resolves what an AWS account (or an AWS Organizations root or OU) needs for DoiT Cloud Connect through the onboarding API v2, for the features in `feature_ids`: the IAM role name and external ID (`identity`), the trust policy, the inline, AWS-managed and customer-managed policies (each `document` a JSON string that can be used as it is), auxiliary roles, OIDC providers, deployment artifacts and follow-up steps. Use it to build the IAM role that `doit_cloudconnect_v2_aws_account` connects (the resource's example now does), or deploy DoiT's Terraform module, which the `terraform` artifact names. Omitting `feature_ids` lists every feature of the catalog, with empty policy lists. `account_id`, `management_account_id`, `target_id` and `policy_version` show the API's values when omitted; pin `policy_version` so that a new policy snapshot does not change IAM resources built from the output. The real-time-data bucket goes in `feature_inputs.real_time_data`, as in the resource. The read has no side effects ([#566](https://github.com/doitintl/terraform-provider-doit/pull/566), [#544](https://github.com/doitintl/terraform-provider-doit/issues/544))
- **data-source/doit_cloudconnect_v2_aws_account**: New data source that reads an AWS account connection of DoiT Cloud Connect (onboarding API v2) by its `id`, with the same attributes as `doit_cloudconnect_v2_aws_account`. The id embeds the IAM role id; to find the connection of an AWS account, use `doit_cloudconnect_v2_aws_accounts` with `filter = "accountId:<account_id>"`. An id with no connection fails with a not-found error ([#571](https://github.com/doitintl/terraform-provider-doit/pull/571), [#543](https://github.com/doitintl/terraform-provider-doit/issues/543))
- **data-source/doit_cloudconnect_v2_aws_accounts**: New data source that lists the AWS account connections of DoiT Cloud Connect (onboarding API v2), ordered by `id`. `filter` takes the keys `accountId` and `featureIds` (connections whose `feature_ids` contain the feature), for example `accountId:123456789012|featureIds:core`. Without `max_results` every page is fetched; `row_count` is the total number of matching connections. A `page_token` works only with the `filter` it was returned for ([#571](https://github.com/doitintl/terraform-provider-doit/pull/571), [#587](https://github.com/doitintl/terraform-provider-doit/pull/587), [#543](https://github.com/doitintl/terraform-provider-doit/issues/543))
- **resource/doit_cloudconnect_v2_azure_management_group**: New resource to connect a Microsoft Azure management group to DoiT Cloud Connect through the onboarding API v2, with the features in `feature_ids` (a set). `tenant_id` and `management_group_id` cannot change after creation, so changing either to another tenant or management group replaces the connection. The API stores both ids in lower case: the spelling in the configuration is kept, and a change in case only is an in-place update that writes nothing to the API. An Azure tenant can have one management group connection, across all DoiT customers, so a replacement deletes the connection before it creates the new one, and a tenant that has a connection fails the create with the id to import, or says that another DoiT customer has connected it. DoiT's application needs the roles of the features at the management group, each assigned with the customer binding as description (`doit_cloudconnect_v2_azure_requirements` resolves the roles and the binding, and the example builds the role assignments from it); a create retries while the API reports a refusal as retryable, and create, update and delete retry while another request is still applying changes (`409 onboarding.connection_busy`). Import by the connection `id`. `catalog_version` is read-only. A failed follow-up step is reported as a warning; the connection is saved ([#560](https://github.com/doitintl/terraform-provider-doit/pull/560), [#540](https://github.com/doitintl/terraform-provider-doit/issues/540))
- **data-source/doit_cloudconnect_v2_azure_requirements**: New data source that resolves what an Azure management group needs for DoiT Cloud Connect through the onboarding API v2, for the features in `feature_ids`: DoiT's multi-tenant Microsoft Entra application (`identity.application_id`), the customer binding that every role assignment for DoiT must carry as its description (`identity.customer_binding`), the built-in roles to assign at the group (`roles`), the setup script (`artifacts`) and follow-up steps. Use it to create the service principal and the role assignments that `doit_cloudconnect_v2_azure_management_group` needs; the example shows `azuread_service_principal` and `azurerm_role_assignment`. Omitting `tenant_id`, `management_group_id` and `feature_ids` lists every feature of the catalog. `tenant_id`, `management_group_id` and `policy_version` keep the configured value and show the API's value when omitted; pin `policy_version` so that a new policy snapshot does not change the role assignments. The read has no side effects ([#569](https://github.com/doitintl/terraform-provider-doit/pull/569), [#563](https://github.com/doitintl/terraform-provider-doit/issues/563))
- **data-source/doit_cloudconnect_v2_azure_management_group**: New data source that reads an Azure management group connection of DoiT Cloud Connect (onboarding API v2) by its `id`, with the same attributes as `doit_cloudconnect_v2_azure_management_group`. `tenant_id` and `management_group_id` show the API's lower-case spelling. An Azure tenant has at most one connection; to find it, use `doit_cloudconnect_v2_azure_management_groups` with `filter = "tenantId:<tenant_id>"`. An id with no connection fails with a not-found error (the id is case-sensitive) ([#576](https://github.com/doitintl/terraform-provider-doit/pull/576), [#565](https://github.com/doitintl/terraform-provider-doit/issues/565))
- **data-source/doit_cloudconnect_v2_azure_management_groups**: New data source that lists the Azure management group connections of DoiT Cloud Connect (onboarding API v2), ordered by `id`. `filter` takes the keys `tenantId` and `managementGroupId` (both compared ignoring case) and `featureIds` (connections whose `feature_ids` contain the feature), for example `tenantId:11111111-1111-4111-8111-111111111111|featureIds:advisor`. Without `max_results` every page is fetched; `row_count` is the total number of matching connections. A `page_token` works only with the `filter` it was returned for ([#576](https://github.com/doitintl/terraform-provider-doit/pull/576), [#587](https://github.com/doitintl/terraform-provider-doit/pull/587), [#565](https://github.com/doitintl/terraform-provider-doit/issues/565))
- **resource/doit_cloudconnect_v2_gcp_connection**: New resource that registers a Google Cloud organization, project or BigQuery dataset with DoiT Cloud Connect through a customer-owned service account, with the features to enable (`feature_ids`) and their inputs (`feature_inputs.bigquery_finops.location`, default `US`; removing the block resets the stored inputs to the defaults, and a connection registered before DoiT recorded a location keeps none until one is configured). BigQuery FinOps exists only at organization scope. `health` and `feature_verification.checks` show the last health and permission checks DoiT recorded. Create and update retry while new IAM grants propagate, and create, update and destroy retry while another request is changing the connection, until the timeout. A failed follow-up step (such as the BigQuery FinOps log sink) keeps the connection in state and is reported as a warning. A service account belongs to one connection; when it already has one, the error shows the command that imports it. Destroy removes DoiT's record only; nothing in Google Cloud is changed ([#574](https://github.com/doitintl/terraform-provider-doit/pull/574))
- **data-source/doit_cloudconnect_v2_gcp_requirements**: New data source that returns what a Google Cloud Cloud Connect connection needs before it is registered: the permissions and inputs of each feature, the permissions for the whole scope, the artifacts that grant them and any findings. `policy_version` pins the permission list to a published version, so that permissions DoiT adds later do not change a plan unexpectedly ([#574](https://github.com/doitintl/terraform-provider-doit/pull/574))
- **data-source/doit_cloudconnect_v2_gcp_connection**: New data source that reads a Google Cloud connection of DoiT Cloud Connect (onboarding API v2) by its `id`, `google-cloud-<unique_id>` with the unique ID of the connection's service account, with the same attributes as `doit_cloudconnect_v2_gcp_connection`: the scope (`scope_kind` and the organization, project or dataset), the service account, the selected features and their inputs, and the last health check and verification DoiT recorded. To find the connection of a scope, use `doit_cloudconnect_v2_gcp_connections` with `filter = "scopeKind:gcp_project|projectId:<project_id>"`. An id with no connection fails with a not-found error ([#586](https://github.com/doitintl/terraform-provider-doit/pull/586), [#564](https://github.com/doitintl/terraform-provider-doit/issues/564))
- **data-source/doit_cloudconnect_v2_gcp_connections**: New data source that lists the Google Cloud connections of DoiT Cloud Connect (onboarding API v2), ordered by `id`. `filter` takes the keys `scopeKind`, `organizationId`, `projectId`, `datasetId` (each of the last three only together with `scopeKind`) and `featureIds` (connections whose `feature_ids` contain the feature), for example `scopeKind:gcp_project|projectId:my-project|featureIds:core`. Without `max_results` every page is fetched; `row_count` is the total number of matching connections. A `page_token` works only with the `filter` it was returned for ([#586](https://github.com/doitintl/terraform-provider-doit/pull/586), [#587](https://github.com/doitintl/terraform-provider-doit/pull/587), [#564](https://github.com/doitintl/terraform-provider-doit/issues/564))
- **resource/doit_billing_v2_aws_account**: New resource that onboards an AWS management (payer) account for DoiT billing through the onboarding API v2, without the CloudFormation stack. With `ready_to_activate = true`, DoiT assumes the `doitintl_cmp` role (create it and its policy from `doit_billing_v2_aws_requirements`), discovers the account's exports and activates billing with `export_name` within the create. A create with `ready_to_activate = false` (the API default, which onboards with a stack Terraform does not deploy) or without `export_name` is refused at plan time; an imported account onboarded in the DoiT console keeps `false`. The account cannot be changed after activation, so a change of `account_id`, `s3bucket`, `export_name`, `export_version` or `ready_to_activate` replaces it; removing `export_name` or `export_version` from the configuration keeps the stored value. A create that fails saves no state, and the next apply creates the account again. When DoiT could not activate billing (`422 onboarding.billing_activation_failed`, for example `role_not_assumable`, or an export DoiT does not discover), it keeps the account with the error recorded, and the next apply discovers and activates again. An export that is in the bucket but fails validation while other exports of its version there are valid is reported as not found too: the error gives its validation errors, and `exports.invalid_items` lists it with its `validation_errors`. Discovery falls back to legacy reports when no Data Export is valid, and then records no failure for the Data Exports. The hint names the requirements: for a Data Export, the format and compression pair and `required_columns` of `doit_billing_v2_aws_requirements` (select `recommended_columns`, which include them); for a legacy Cost and Usage Report (`export_version = "1.0"`), hourly time unit, a supported format and compression, and resource IDs. When the create failed otherwise after DoiT activated billing (a timeout, for example), the next apply gets the active account back. Create and delete retry while another operation holds the account (`409 onboarding.billing_account_busy`). A create that activates billing but cannot start the discovery of the member accounts as DoiT assets (`activation.asset_discovery = "failed"`) warns; the assets appear with the next scheduled discovery. Destroying the resource deletes the account's onboarding, the DoiT assets of the payer and its member accounts, and its billing connection, and is refused while Cloud Connect connections use those assets; consider `prevent_destroy`. Import by the account ID. Customers of a reseller onboard AWS billing in the DoiT console; for them the API returns `403` ([#573](https://github.com/doitintl/terraform-provider-doit/pull/573), [#587](https://github.com/doitintl/terraform-provider-doit/pull/587), [#620](https://github.com/doitintl/terraform-provider-doit/pull/620), [#558](https://github.com/doitintl/terraform-provider-doit/issues/558))
- **data-source/doit_billing_v2_aws_requirements**: New data source that resolves what DoiT needs in an AWS management (payer) account to onboard its billing without the CloudFormation stack, through the onboarding API v2: the IAM role to create (`role_name`), the external ID its trust policy requires (`external_id`, the DoiT customer ID), the trust policy (`trust_policy_document`), the role's path and description (`role_path`, `role_description`), the customer managed policies to attach (`policies`, with the exact policy names and paths, and their resources scoped to `account_id` and `s3_bucket`), the CUR 2.0 Data Export DoiT expects (`export`: the table, the format and compression pairs DoiT reads, the columns the export must select at least (`required_columns`), DoiT's standard CUR 2.0 columns to select (`recommended_columns`, which include the required ones and give Cloud Analytics resource IDs, amortized Reserved Instance and Savings Plans costs and on-demand pricing), the recommended overwrite, output type, refresh cadence and table configuration, the SSE-S3 encryption of the bucket and a bucket policy that lets AWS Data Exports write to it) and the steps to take in AWS, in order (`prerequisites`). The documents are JSON strings that can be used as `assume_role_policy`, as the `policy` of `aws_iam_policy` and as the `policy` of `aws_s3_bucket_policy` unchanged; the example of `doit_billing_v2_aws_account` builds the bucket, its encryption and policy, and the Data Export from `export`, selecting `recommended_columns`. `account_id` and `s3_bucket` are checked against the API's patterns at plan time; the bucket does not need to exist yet. The same inputs give the same output, and the read has no side effects. Customers of a reseller onboard AWS billing in the DoiT console; for them the API returns `403` ([#570](https://github.com/doitintl/terraform-provider-doit/pull/570), [#587](https://github.com/doitintl/terraform-provider-doit/pull/587), [#620](https://github.com/doitintl/terraform-provider-doit/pull/620), [#567](https://github.com/doitintl/terraform-provider-doit/issues/567))
- **data-source/doit_billing_v2_aws_account**: New data source that reads the AWS billing onboarding (onboarding API v2) of an AWS management (payer) account by its account ID (`id`), with the attributes of `doit_billing_v2_aws_account` except `activation`, which only a create returns: where the onboarding is (`state`, `next`), the CloudFormation stack, the exports DoiT discovered (valid ones in `exports.items`, ones that failed validation next to valid ones of their version in `exports.invalid_items`, with their `validation_errors`) and the errors of its steps. It reads accounts onboarded with the resource as well as with the stack or in the DoiT console (`ready_to_activate = false`). An account ID without a billing onboarding fails with a not-found error. Customers of a reseller onboard AWS billing in the DoiT console; for them the API returns `403` ([#575](https://github.com/doitintl/terraform-provider-doit/pull/575), [#620](https://github.com/doitintl/terraform-provider-doit/pull/620), [#567](https://github.com/doitintl/terraform-provider-doit/issues/567))
- **data-source/doit_billing_v2_aws_accounts**: New data source that lists the AWS management (payer) accounts with an AWS billing onboarding (onboarding API v2), onboarding and active, ordered by account ID, with the same attributes as `doit_billing_v2_aws_account`. Without `max_results` every page is fetched; `row_count` is the total number of accounts ([#575](https://github.com/doitintl/terraform-provider-doit/pull/575), [#567](https://github.com/doitintl/terraform-provider-doit/issues/567))
- **resource/doit_billing_v2_azure_subscription**: New resource that connects the Cost Management exports of a Microsoft Azure subscription to DoiT billing through the onboarding API v2. DoiT checks its Azure Lighthouse access to the storage account and the export manifests in the container, then ingests the exports daily. Create the delegation, the tagged storage account, the container and an `ActualCost` export (optionally a `FocusCost` export for amortized costs) first, from `doit_billing_v2_azure_requirements`, and run the export once: a create before its first manifest fails with a hint to run it. A create or update retries while Azure has not yet made a new delegation, tag, container or permission visible to DoiT. `resource_group`, `container` and `directory_prefix` default to the API's defaults (`doit-billing-data-export`, `exportcontainer`, `exportfiles`); changing them or `storage_account` moves the connection in place, and DoiT discovers the exports again, so `focus_directory` and `amortized_cost_enabled` follow the new location. Changing `subscription_id` replaces the resource. The API stores the subscription ID in lower case and compares resource groups ignoring case: the spelling in the configuration is kept, and a change in case only writes nothing. A subscription connected already with the same storage location (in the DoiT console, for example) is taken over by the create; one connected with another location fails with the ID to import. `is_billing_ingested` turns true after DoiT's next daily import, and the provider does not wait for it. Destroying the resource disconnects DoiT; the delegation, storage account, exports and imported billing data stay. Import by the subscription ID ([#578](https://github.com/doitintl/terraform-provider-doit/pull/578), [#559](https://github.com/doitintl/terraform-provider-doit/issues/559))
- **data-source/doit_billing_v2_azure_requirements**: New data source that resolves what DoiT needs in an Azure subscription to onboard its billing, through the onboarding API v2: the name and the required tags of the storage account that receives the Cost Management exports (`storage_account_name`, `required_storage_account_tags`), the Azure Lighthouse delegation that gives DoiT access to it (`lighthouse`: managing tenant, offer name and the principal-to-role authorizations), the default resource group, container, folder and blob retention (`defaults`), the settings the exports must have (`export_settings`) and the steps to take in Azure (`prerequisites`). It has no inputs, and the read has no side effects. `storage_account_name` is the DoiT customer ID in lower case while the customer has no Azure billing subscription, and gets the next free number appended after that, so it changes once a subscription is connected; the example keeps a storage account named from it with `ignore_changes`. The example builds the storage account, container, retention policy, Lighthouse delegation and export with the `azurerm` provider ([#577](https://github.com/doitintl/terraform-provider-doit/pull/577), [#568](https://github.com/doitintl/terraform-provider-doit/issues/568))
- **data-source/doit_billing_v2_azure_subscription**: New data source that reads the Azure billing connection (onboarding API v2) of a Microsoft Azure subscription by its subscription ID (`id`), with the same attributes as `doit_billing_v2_azure_subscription`: the storage location of the Cost Management exports, the export folders DoiT discovered (`directory`, `focus_directory`) and whether DoiT's daily import has read them (`is_billing_ingested`, which a `postcondition` can check). It reads connections made with the resource as well as in the DoiT console. The API matches the ID without case: `id` keeps the configured spelling, and `subscription_id` holds the lower-case form. A subscription without a billing connection fails with a not-found error ([#583](https://github.com/doitintl/terraform-provider-doit/pull/583), [#568](https://github.com/doitintl/terraform-provider-doit/issues/568))
- **data-source/doit_billing_v2_azure_subscriptions**: New data source that lists the Microsoft Azure subscriptions with an Azure billing connection (onboarding API v2), ordered by subscription ID, with the same attributes as `doit_billing_v2_azure_subscription`. Without `max_results` every page is fetched; `row_count` is the total number of connections ([#583](https://github.com/doitintl/terraform-provider-doit/pull/583), [#568](https://github.com/doitintl/terraform-provider-doit/issues/568))
- **resource/doit_billing_v2_gcp_account**: New resource that connects a Google Cloud billing account and its BigQuery billing export to DoiT. Create retries while the roles granted to the DoiT service account propagate and while the export is not ready yet, until the create timeout, and adopts an existing pending or active connection with the same export, including one made in the DoiT console. Changing `billing_account_id`, `export_project_id` or `export_dataset_id` replaces the connection. Activation runs in the background (`status`); the provider does not wait for it, and a connection cannot be disconnected while it activates. A `failed` connection is reported as a warning on every plan and apply, and plans no change while the configuration is unchanged ([#574](https://github.com/doitintl/terraform-provider-doit/pull/574))
- **data-source/doit_billing_v2_gcp_requirements**: New data source that returns the DoiT service account of the customer, the roles to grant it on the billing account and the export dataset, and the export prerequisites. The first read for a customer reserves its DoiT service account, as the DoiT console does ([#574](https://github.com/doitintl/terraform-provider-doit/pull/574))
- **data-source/doit_billing_v2_gcp_account**: New data source that reads the connection of a Google Cloud billing account by its billing account ID, also one made in the DoiT console: the export it reads, `status` and `failure_reason`. A configuration can use it to check whether DoiT has activated the connection. The read fails when the billing account is not connected ([#574](https://github.com/doitintl/terraform-provider-doit/pull/574))

### ENHANCEMENTS

- **provider**: Errors of the onboarding API v2 now show the `featureId` and `message` of each entry in `details`, for example `- cloud-diagrams: feature_not_entitled (Feature is not included in the customer's plan)`; before, only the issue was shown, so a refused feature was not named ([#560](https://github.com/doitintl/terraform-provider-doit/pull/560), [#540](https://github.com/doitintl/terraform-provider-doit/issues/540))
- **resource/doit_allocation**: New `splits` attribute for group allocations. A split distributes the cost of one bucket (a rule of the group, or its unallocated costs) across other rules of the same group: `even`, `proportional` (by cost, or by a metric in `driver`) or `custom` (fixed shares in `targets[*].value`). Splits apply to every report that uses the allocation. Rules are named by the ids of the allocations they reference, so select separate `doit_allocation` resources (`action = "select"`) and use the same references. The configuration is the source of truth: omitting `splits` removes the stored splits, so a group whose splits were saved in the DoiT console plans an update that removes them after upgrading, unless they are added to the configuration. `splits` conflicts with `rule` (the API rejects splits on single allocations), and `id`, `value` and `driver` are checked against `type` and `mode` at plan time ([#529](https://github.com/doitintl/terraform-provider-doit/pull/529))
- **data-source/doit_allocation**: New `splits` attribute with the cost splits of a group allocation (`[]` without splits) ([#529](https://github.com/doitintl/terraform-provider-doit/pull/529))
- **resource/doit_allocation, data-source/doit_allocation**: New `rule.value_extraction` attribute for single allocations, which extracts a value (for example a label or tag value) from the rows the rule matches, as `rules[*].value_extraction` already does for the rules of a group allocation. The configuration is the source of truth: removing the block clears the stored extraction, so a single allocation whose extraction was set in the DoiT console plans an update that removes it after upgrading, unless it is added to the configuration ([#520](https://github.com/doitintl/terraform-provider-doit/pull/520))
- **resource/doit_datahub_dataset**: New `anomaly_detection` attribute, which turns cost anomaly detection on for the dataset. It needs the `governance:costAnomalies` entitlement and a dataset `name` with no two consecutive underscores and no leading or trailing underscore; the API rejects `true` otherwise. Omitting the attribute turns detection off, and an update that does not change it leaves it out of the request ([#549](https://github.com/doitintl/terraform-provider-doit/pull/549))
- **data-source/doit_datahub_dataset, data-source/doit_datahub_datasets**: New computed `anomaly_detection` attribute, whether cost anomaly detection is turned on for the dataset ([#549](https://github.com/doitintl/terraform-provider-doit/pull/549))
- **resource/doit_datahub_dataset, data-source/doit_datahub_dataset, data-source/doit_datahub_datasets**: New read-only `dimensions` (`type`, `key`) and `metrics` (`key`, `count`) attributes with the dimensions and metrics that DoiT's DataHub metadata pipeline has materialized for the dataset: the dimension keys usable in Cloud Analytics filters, groupings and allocations (`type` is `fixed`, `label`, `project_label` or `system_label`), and the ingested metric keys, including `cost`, `usage` and `savings`, with the number of events that reported each. Both are empty lists until ingested events have been processed, a create always returns them empty, and they change without a configuration change, so a plan that updates the dataset shows them as `(known after apply)`. Use them to check that newly ingested data has materialized before a report, allocation or custom metric refers to it ([#588](https://github.com/doitintl/terraform-provider-doit/pull/588))
- **data-source/doit_ps4c_aws_organization**: New optional `discount_view` attribute (`none`, `edp`, `ppa`, `edp_ppa`, lowercase) that selects the contract discounts applied to `monthly_stats` (`esr` and `cost_with_savings`) and `daily_coverage`. `stats30d` and `savings_totals` do not follow it. When omitted, the API returns the figures of the Overview in the DoiT Console (the discount selection saved in the account's PerfectScale for Commitments settings once it is onboarded, the standard figures before that), and the attribute stays null in state, because the API does not return it ([#556](https://github.com/doitintl/terraform-provider-doit/pull/556))
- **resource/doit_report, resource/doit_allocation, resource/doit_custom_metric**: `name` (256 characters) and `description` (2500 characters) are now checked at plan time instead of failing at apply, including the `name` and `description` of the rules of a group allocation. The API enforces the same limits on every write and rejects longer values with a `too_long` validation error. Only values written in the configuration are checked: an existing report, allocation or custom metric whose configuration sets a longer value (it was stored through the console or an older API) fails the plan until the value is shortened, while an attribute that the configuration omits is not checked. Characters are counted, not bytes, as the API does ([#552](https://github.com/doitintl/terraform-provider-doit/pull/552))
- **resource/doit_report, data-source/doit_report_query**: `config.splits[*].type`, `config.splits[*].origin.type` and `config.splits[*].targets[*].type` accept `allocation` and `allocation_rule`, the new names of `attribution_group` and `attribution`, and the legacy names now give a deprecation warning, as they already did in dimensions, filters and group. The `id` of a split, its origin and its targets is an allocation or allocation rule ID and stays the same ([#535](https://github.com/doitintl/terraform-provider-doit/pull/535), [#533](https://github.com/doitintl/terraform-provider-doit/issues/533))
- **resource/doit_report, resource/doit_budget, resource/doit_alert**: The configured spelling of the allocation dimension types (`attribution` / `allocation_rule`, `attribution_group` / `allocation`) is kept in state whichever spelling the API returns, for the type and its `id` in report dimensions, filters and group, for split, origin and target types, and for budget and alert scopes. The API returns the legacy names today and will return the new names later in the migration (CMP-51621); this release plans no change in either case. Where there is no configured value, an import (including configuration generated with `-generate-config-out`), or a list element that is new to the state, the new spelling is stored, so the provider does not write values it warns about. Importing a resource whose configuration uses the legacy names therefore plans an in-place update of the type (and `id`) to the configured names, or none once the configuration uses the new names ([#535](https://github.com/doitintl/terraform-provider-doit/pull/535), [#533](https://github.com/doitintl/terraform-provider-doit/issues/533))
- **resource/doit_report, data-source/doit_report, data-source/doit_report_query**: New `config.exclude_partial_intervals` attribute, the console's "Exclude partial intervals" option. When it is `true` and the time range reaches into the current, in-progress interval, the range ends at the last complete interval of `time_interval`, so a monthly report no longer shows the month still in progress. The attribute defaults to `false`, which is sent explicitly whenever the provider sends the report's configuration (every create, and every update of a report with a `config` block): a report with a `config` block whose option was turned on in the console shows an update to `false` on the next plan unless the configuration sets `exclude_partial_intervals = true`. A report declared without a `config` block keeps the stored option, like the rest of its stored configuration. With the option on, the API checks that the primary and secondary ranges of a `secondary_time_range` do not overlap after it has clipped both to the last complete interval, so the two checks of `secondary_time_range` that compare the ranges as configured no longer run with the option on: ranges that overlap only in the clipped days are valid. The checks read the configured option: with `lifecycle { ignore_changes = [config.exclude_partial_intervals] }` keeping the option on, a configured `false` or an omitted attribute can still fail the plan with an overlap error that the API would not give. The provider does not check at plan time whether a time range has a complete interval; the API rejects such a range when it runs (`404`, `no_complete_interval_found`) or, with a `secondary_time_range`, when the report is created or updated (`400`). The async run of a saved report by ID (`doit_report_result`) now also ends the range at the last complete interval for a report with the option on, as the console does ([#525](https://github.com/doitintl/terraform-provider-doit/pull/525))
- **resource/doit_cloudconnect_aws_account**: `"findings"` in `enabled_features` now fails at plan time, with a hint to remove it or use `doit_cloudconnect_v2_aws_account`. The API of this resource rejects the feature with `403`, so the configuration used to plan cleanly and fail at apply. An unknown element is checked once it is known ([#618](https://github.com/doitintl/terraform-provider-doit/pull/618))

### BUG FIXES

- **resource/doit_budget**: Reordering `recipients` without changing who is on the list no longer plans the same update on every run. The API now compares recipients as a set and keeps the stored order for such an update, so a refresh read the old order back; the provider now keeps the configured order while the members are the same. The API adds the budget owner to every changed recipients list, so a list without the owner still shows a change after apply ([#619](https://github.com/doitintl/terraform-provider-doit/pull/619))
- **resource/doit_budget**: Updates made with a service account token, or by an editor who is not the budget owner, no longer fail with `400 invalid collaborator`. The API used to reject the owner's own entry in `collaborators` from anyone but the owner, and a service account is never the owner. The API now accepts an unchanged list, and the provider no longer sends `collaborators` or `public` when the plan holds the stored value. A change that only the owner may make (naming another owner, or a different role on the owner's entry) now fails with `403`, as does a `public` change by a caller who is not the owner, an editor collaborator or a Cloud Analytics admin; before, the API ignored such a `public` change and returned `200`. `public = "owner"` is rejected at plan time on create and as a change, because the API accepts only `editor` and `viewer`; a budget saved with `owner` before this check keeps it while it is unchanged, and so does a budget saved with more than one owner in `collaborators`. Imported legacy budgets therefore generate configuration that validates ([#619](https://github.com/doitintl/terraform-provider-doit/pull/619), [#608](https://github.com/doitintl/terraform-provider-doit/issues/608))
- **resource/doit_sharing**: Creating and updating sharing with a service account token no longer fails with `500`. The API now runs the change on behalf of the user who created the service account, and holds it to the rules of budget updates: the service account needs edit access (`public = "editor"` or the Cloud Analytics Admin permission), it cannot change the owner, and changing `public` needs Cloud Analytics Admin. For every resource type except allocations, omitting `public` removes public access, so it counts as a change. Without Cloud Analytics Admin, the creating user must also be the resource's owner or an editor. Destroying the resource resets the sharing to the owner alone and changes public access, so a service account without Cloud Analytics Admin gets `403`. The error now says to destroy with a user token, or to stop managing the sharing with a `removed` block and `lifecycle { destroy = false }`, and the resource documentation lists the rules ([#621](https://github.com/doitintl/terraform-provider-doit/pull/621))
- **provider**: A `host` (or `DOIT_HOST`) that is not an absolute `http` or `https` URL, such as `api.doit.com` without `https://` or a misspelled scheme like `htps://`, now fails provider configuration with `invalid API host`. Every request to such a host fails before it is sent, and the provider retried that failure until the operation timeout, so the run ended with a timeout instead of naming the misconfigured host ([#555](https://github.com/doitintl/terraform-provider-doit/pull/555))
- **provider**: A create, update or delete whose first attempt timed out at the gateway (`502`, `503`, `504`) and was retried no longer fails with `409 idempotency_request_in_progress` while the first attempt is still running on the server. The provider now sends the same request with the same `Idempotency-Key` again until the API answers it with the first attempt's result, instead of failing while the first attempt may already have taken effect (for a create, leaving an object that the next apply could not see). A `429`, `502`, `503` or `504` whose error body says `"retryable": false` (for example `429 quota_exceeded`) now fails at once with the API's error instead of being retried until the operation timeout. Errors without that field are retried as before ([#551](https://github.com/doitintl/terraform-provider-doit/pull/551))
- **resource/doit_alert (`name`), resource/doit_custom_theme (`name`), resource/doit_customer_notification (`name`), resource/doit_datahub_dataset (`display_name`), resource/doit_service_account (`name`), resource/doit_service_account_token (`name`), resource/doit_user_notification (`name`), resource/doit_support_request_tags (each tag in `tags`)**: The length limits of these attributes now count characters instead of bytes, so a value with multi-byte characters that fits the limit (for example an alert `name` of 64 `あ`) is no longer rejected at plan time. The error message now reads `UTF-8 character count must be at least 1` instead of `string length must be at least 1`. Values with ASCII characters only behave as before ([#554](https://github.com/doitintl/terraform-provider-doit/pull/554), [#553](https://github.com/doitintl/terraform-provider-doit/issues/553))
- **resource/doit_alert, resource/doit_budget, resource/doit_report**: Importing a resource with fractional numbers (for example an alert `config.value` of `12.34`, a budget `amount`, `seasonal_amounts`, `growth_per_period` or alert `percentage` of `1234.56`, or a report's `metric_filter.values`, `limit_by_change.values` or split target `value`) with an import block and generated or hand-written configuration no longer plans an update. Read stored the binary form of the API's number, which the plan found different from the same number in the configuration, so every omitted Optional+Computed attribute showed as `(known after apply)`. Whole numbers and halves were not affected. Data sources now return numbers in the same form ([#531](https://github.com/doitintl/terraform-provider-doit/pull/531), [#528](https://github.com/doitintl/terraform-provider-doit/issues/528))
- **resource/doit_report, data-source/doit_report_query**: A comparative `config.display_values` (anything other than `actuals_only`) without `config.sort_dimensions = "a_to_z"` now fails at plan time. The API rejects such a report (`comparative mode requires alphabetical sorting`) on create and update, and such a query when it runs, and an omitted `sort_dimensions` is `desc`, so the configuration used to plan cleanly and fail at apply or read. For `doit_report` the check runs on the planned values: a `display_values` kept from the stored report (for example one switched to comparative in the console) or by `lifecycle.ignore_changes` is judged as the update sends it, and a report declared without a `config` block is not checked, because it sends no configuration ([#530](https://github.com/doitintl/terraform-provider-doit/pull/530))
- **resource/doit_report**: `config.include_subtotals = true` now reaches the API. The provider never sent the attribute, so a report configured with it kept the option off and planned the same change on every run. The reverse changes too: a report with a `config` block whose `include_subtotals` is on in the console and omitted from the configuration planned a change to `false` on every run without applying it, and now has it switched off by the next apply ([#525](https://github.com/doitintl/terraform-provider-doit/pull/525))
- **resource/doit_report**: A report declared without a `config` block no longer plans the same change on every run after a `config` attribute with a default (`include_subtotals`, `limit_aggregation`, `sort_dimensions`, `sort_groups`, `display_settings.theme_id`, ...) was changed in the console, or after its `config` block was removed. Terraform does not manage the configuration of such a report, so the stored values are kept and the plan is empty; an update of another attribute sends no configuration. The `cumulative_comparison` checks no longer run against the stored config of such a report, so a console change to that layout does not fail the plan ([#525](https://github.com/doitintl/terraform-provider-doit/pull/525))
- **data-source/doit_report_query, data-source/doit_report_result**: The reports of one Terraform run now queue behind the API's limit of 3 pending or running report operations per user (5 per customer) instead of all being submitted at once. A configuration with more than three report data sources used to wait on `429` responses in 30 second steps and could fail on the `read` timeout. The `read` timeout now starts when a report starts running, so waiting for other reports of the same run does not use it up; waiting for slots held by other runs or users still counts against it. A run that stops following an operation (a poll that fails, or an unknown status) now cancels it, so abandoned operations do not keep counting against the limit. A run that waits for slots held by other runs or users resumes as soon as one frees, because the API answers a retry of the limit's `429` with the same `Idempotency-Key` afresh. When the limit outlasts the timeout, the error quotes the API's response and says what to check ([#580](https://github.com/doitintl/terraform-provider-doit/pull/580), [#522](https://github.com/doitintl/terraform-provider-doit/pull/522), [#550](https://github.com/doitintl/terraform-provider-doit/issues/550))
- **data-source/doit_report_query, data-source/doit_report_result**: A report that the API interrupts (`operation_interrupted`, for example when the server running it is replaced during a deployment) is now run again once instead of failing the read; a second interruption in a row is reported with the API's error. The API now also fails an operation whose run stopped reporting progress after about 30 minutes and stops counting it toward the limit, so operations left behind by a killed Terraform no longer hold their slots for up to 6 hours, and the limit and timeout guidance says so ([#523](https://github.com/doitintl/terraform-provider-doit/pull/523))
- **provider**: When the `read`, `create`, `update` or `delete` timeout ends the retries of a `429`, `502`, `503` or `504`, the error now includes that last response (status and body) instead of only `context deadline exceeded`, and reading that body no longer holds the retry back for more than 2 seconds ([#522](https://github.com/doitintl/terraform-provider-doit/pull/522))
- **resource/doit_budget**: Setting `growth_per_period` above 0 on an update while `allow_growth` is omitted now turns growth on, as it does on create. The API does not infer it on an update and rejected the request (`growthPerPeriod must be 0 when allowGrowth is false`), for example when a fixed budget became a recurring one with a growth rate. Switching a recurring budget with growth and rollover to `type = "fixed"` (with neither in the configuration) now turns growth off in the same request instead of failing ([#519](https://github.com/doitintl/terraform-provider-doit/pull/519))
- **paged list data sources**: With `max_results` set, a next-page token that the API returns as an empty string is now stored as a null `page_token`, as the [Pagination Guide](docs/guides/pagination.md) describes, so a configuration that follows `page_token != null` stops after the last page. This applies to every paged list data source except `doit_cloud_incidents` and `doit_ps4c_gcp_recommendations`, which still store the token as the API returns it; `doit_anomalies` and `doit_ps4c_gcp_spend_cuds` did this already ([#615](https://github.com/doitintl/terraform-provider-doit/pull/615), [#616](https://github.com/doitintl/terraform-provider-doit/pull/616))

### DOCUMENTATION

- **guide/importing**: New guide, "Importing Existing Resources": `import` blocks and `-generate-config-out` for one object, with the import ID of every resource that does not use a plain ID; a discovery configuration that reads the list data sources and prints `import` blocks (Terraform cannot generate configuration for an `import` block with `for_each`); `moved` blocks to gather generated resources into a `for_each` map and `removed` blocks to stop managing an object; and why a large tenant is best adopted in batches, because generated configuration goes through the provider's validation and old objects can fail it ([#517](https://github.com/doitintl/terraform-provider-doit/pull/517))
- **resource/doit_datahub_dataset, resource/doit_label_assignments, resource/doit_support_request_tags**: The resource pages now document import, which already worked ([#517](https://github.com/doitintl/terraform-provider-doit/pull/517))
- **examples**: New examples for `validity_periods` on single allocations that a group selects (`doit_allocation`), `rule.value_extraction` (`doit_allocation`), a `check` block that warns while an invoice is past due (`doit_invoices`), a Slack channel lookup by name (`doit_alert_slack_channels`), several users subscribed with `for_each` (`doit_user_notification`), an alert on a custom metric (`doit_custom_metric`), and a team onboarding configuration in `examples/guides/team-onboarding` that creates an allocation, a share-of-spend metric and report, a weekly report subscription and an anomaly notification per team ([#517](https://github.com/doitintl/terraform-provider-doit/pull/517), [#520](https://github.com/doitintl/terraform-provider-doit/pull/520))
- **guide/timeouts**: New "Concurrent Reports" and "Interrupted Reports" sections on the API's limit of report operations per user and customer, how the provider queues the reports of one run, and how the `read` timeout counts ([#522](https://github.com/doitintl/terraform-provider-doit/pull/522), [#523](https://github.com/doitintl/terraform-provider-doit/pull/523))
- **guide/pagination**: Lists the onboarding API v2 list data sources, and says to pass a `page_token` with the same `filter` and other inputs as the read that returned it, because some data sources accept a token only with those inputs ([#571](https://github.com/doitintl/terraform-provider-doit/pull/571), [#587](https://github.com/doitintl/terraform-provider-doit/pull/587))
- **README**: Lists every resource and data source, with a new Onboarding group for Cloud Connect and billing, and the optional acceptance test variables of the Cloud Connect v2 tests

### INTERNAL

- Upgraded Go to 1.27.5, in the provider and in the custom linters module (`tools/linters`, which was still on 1.27.3)
- Upgraded dependencies: `oapi-codegen/runtime` 1.10.0 (generated clients now send a space in a query parameter as `%20` instead of `+`; the API reads both the same in `filter` and `name_contains`), `google.golang.org/grpc` 1.86.0, `golang.org/x/*`, and in `tools/linters` `golang.org/x/tools` 0.54.0
- Upgraded the code generation tools: `oapi-codegen` 2.9.0 with `schema-merging-behavior: v3` pinned ([#518](https://github.com/doitintl/terraform-provider-doit/pull/518)), and the latest DoiT forks of `terraform-plugin-codegen-framework` and `terraform-plugin-codegen-openapi`
- Upgraded golangci-lint to 2.16.0 (CI, `.custom-gcl.yml` and the Nix flake), `crazy-max/ghaction-import-gpg` to v7.1.0, and the Nix flake's nixpkgs pin (Go 1.27.4, Terraform 1.17.3, golangci-lint 2.16.0)
- Added the v2 API client: one retry client and request editor for the v1 and v2 clients, typed API errors, RFC 9457 Problem Details helpers and a retry helper for retryable refusals; synced the v2 spec to 2.6.0 ([#551](https://github.com/doitintl/terraform-provider-doit/pull/551), [#561](https://github.com/doitintl/terraform-provider-doit/pull/561))
- Synced the v1 spec from upstream ([#532](https://github.com/doitintl/terraform-provider-doit/pull/532), [#582](https://github.com/doitintl/terraform-provider-doit/pull/582))
- Added the onboarding acceptance tests, which run against a separate direct-customer tenant with `make testacc-onboarding [CLOUD=aws|gcp|azure]` and in the "Onboarding Acceptance Tests" workflow; the main suite skips pull requests that only change onboarding code, and the AWS tests delete a leftover billing onboarding first ([#570](https://github.com/doitintl/terraform-provider-doit/pull/570), [#584](https://github.com/doitintl/terraform-provider-doit/pull/584), [#614](https://github.com/doitintl/terraform-provider-doit/pull/614))
- Acceptance tests in CI run only the tests that a pull request affects, chosen by `tools/select-acc-tests` from the changed Go declarations; `make testacc-affected` does the same locally ([#613](https://github.com/doitintl/terraform-provider-doit/pull/613))
- Acceptance tests fail at once when credentials are missing, instead of hanging ([#555](https://github.com/doitintl/terraform-provider-doit/pull/555))
- Moved shared helpers into shared files, standardized production and test file names, split mixed test files and multi-entity acceptance test files, and extracted `provider_registry.go` ([#606](https://github.com/doitintl/terraform-provider-doit/pull/606), [#607](https://github.com/doitintl/terraform-provider-doit/pull/607), [#609](https://github.com/doitintl/terraform-provider-doit/pull/609), [#610](https://github.com/doitintl/terraform-provider-doit/pull/610), [#611](https://github.com/doitintl/terraform-provider-doit/pull/611), [#612](https://github.com/doitintl/terraform-provider-doit/pull/612))
- All smart-paginating list data sources use one generic `paginateList` runner ([#615](https://github.com/doitintl/terraform-provider-doit/pull/615), [#616](https://github.com/doitintl/terraform-provider-doit/pull/616), [#617](https://github.com/doitintl/terraform-provider-doit/pull/617))
- Added the `float64decimal`, `testseparation` and `testaccnaming` custom linters ([#531](https://github.com/doitintl/terraform-provider-doit/pull/531), [#611](https://github.com/doitintl/terraform-provider-doit/pull/611), [#612](https://github.com/doitintl/terraform-provider-doit/pull/612))
- Dropped the direct `go-cty` dependency from a test ([#581](https://github.com/doitintl/terraform-provider-doit/pull/581))
- Added CODEOWNERS ([#548](https://github.com/doitintl/terraform-provider-doit/pull/548)) and updated the contributor skills ([#527](https://github.com/doitintl/terraform-provider-doit/pull/527))

## v1.13.0 (2026-11-20)

### BREAKING CHANGES

- **resource/doit_budget**: A budget with `seasonal_amounts` no longer has an `amount`. The API now rejects `amount` together with `seasonal_amounts` and omits it on read, so `amount` must be removed from the configuration of seasonal budgets (plan fails until it is) and is null in state; `current_period_amount` holds the amount of the current period. `seasonal_amounts` can no longer be combined with growth (`allow_growth`, or a `growth_per_period` above 0 on create), an enabled `rollover` or `use_prev_spend`, must have one amount per period of `time_interval` (7 for `day`, 12 for `month`, 4 for `quarter`, 5 for `year`), and is not allowed for fixed budgets or the `week` interval; all of this is now checked at plan time. Omitting `seasonal_amounts` (or setting it to `[]`) now removes the seasonal amounts instead of keeping them; the configuration must then set `amount` or `use_prev_spend = true`, which the API requires for that and the plan checks

### FEATURES

- **data-source/doit_custom_metric**: New data source that reads one custom metric by `id`: name, description, formula, unit type, owner, `decimals` (null without display precision) and `variables`, whose `letter` (`A` to `E`) follows the position. The ID of a preset metric is not found, and the calculated metrics entitlement is required ([#499](https://github.com/doitintl/terraform-provider-doit/issues/499))
- **data-source/doit_custom_metrics**: New list data source for the customer's custom metrics, each with its name, formula, variables, unit type and owner. Preset metrics are not listed. `name_contains`, `filter`, `sort_by` and `sort_order` narrow and order the list; a `page_token` works only with the values it was returned for. Without `max_results` every page is fetched ([#504](https://github.com/doitintl/terraform-provider-doit/pull/504))

- **data-source/doit_extended_metrics**: New list data source for the extended metrics available to the customer (global extended metrics and the customer's DataHub metrics), each with `key`, `label` and `data_source`. An item's `key` is the `value` of `metric = { type = "extended", value = <key> }` in `doit_custom_metric` variables, reports and alerts. A custom metric variable accepts only `billing` and `billing-datahub` keys (`filter = "dataSource:billing,billing-datahub"`); a report or alert takes keys of its own data source, and a key appears once per data source. Without `max_results` every page is fetched; a `page_token` is bound to the `filter` it was returned for ([#501](https://github.com/doitintl/terraform-provider-doit/issues/501))
- **resource/doit_custom_metric**: New resource to manage custom metrics: a formula over the cost, usage, savings or extended metrics (`billing` and `billing-datahub` keys) of up to five single allocations, with a unit type and an optional display precision (`decimals`; removing the block clears it). The order of `variables` sets the letters (`A` to `E`) used in `formula`; the letters are known at plan time. Reports use a custom metric with `metric = { type = "custom", value = doit_custom_metric.<name>.id }`. Requires the calculated metrics entitlement; only the owner can delete a custom metric, and one that a report, an alert or an allocation uses cannot be deleted ([#502](https://github.com/doitintl/terraform-provider-doit/pull/502))

### ENHANCEMENTS

- **resource/doit_user_notification, data-source/doit_user_notification, data-source/doit_user_notifications**: Support the six billing transfer notification types for distributor and reseller tenants: `billing_transfer_new_rpma`, `billing_transfer_new_end_customer`, `billing_transfer_unassigned_rpmas`, `billing_transfer_unassigned_end_customers`, `billing_transfer_agreement_revoked` and `billing_transfer_cur_export_missing`. Each is subscribed with `{}` and requires the Billing Transfer Admin permission. Organization notifications (`doit_customer_notification`) do not have these types
- **data-source/doit_alert_slack_channels**: Adopt the API's bounded Slack paging. A read with `max_results` now returns `row_count` as null while more pages remain, because the API only knows the total once the whole list is returned (without `max_results` it is still the number of channels fetched). Channels come in workspace order (shared, public, then private channels) instead of being sorted, and a page can be shorter than `max_results`, even empty, while `page_token` is set when `name_contains` filters out most scanned channels; keep following `page_token` until it is null. `channels_complete` is also `false` for service-account callers and when the private-channel scope is missing, and the incomplete-list warning now names these causes. Reading with an invalid or expired `page_token` fails with a hint to read again without it
- **resource/doit_customer_notification, data-source/doit_customer_notification, data-source/doit_customer_notifications**: Organization notifications support every public notification type, not only cost anomalies: invoices, proforma invoices, payment reminders and AWS billing data import alerts (optionally per billing profile), credit and quota utilization, cloud incidents, new SKU usage, daily, weekly and monthly digests, DoiT and expert insights (filtered by pillar, severity and provider), PerfectScale for Commitments approvals and purchases, and data integration sync failures. `settings.cost_anomalies` is now optional; `settings` must contain at least one type, and removing a type from the configuration unsubscribes it. `expert_insights` and `data_integration_sync_failure` cannot be delivered to Microsoft Teams, which is now checked at plan time. A type that was added to a Terraform-managed notification in the DoiT console was previously left alone; it now shows up as a change and is removed on the next apply unless it is added to the configuration

- **resource/doit_budget, data-source/doit_budget**: New `allow_growth` and `rollover` attributes. `allow_growth` turns `growth_per_period` on or off; on create it defaults to true for a `growth_per_period` above 0, and an update keeps it, so switching a budget with growth to seasonal amounts needs `allow_growth = false`. `rollover` (`enabled`, `limit`) carries unspent budget of up to `limit` previous periods into the current one; removing the block disables it. New computed `current_period_amount`: the amount of the current period after growth, rollover and seasonal amounts, against which alerts are evaluated

- **data-source/doit_budgets**: New `budgets[].current_period_amount` attribute

- **resource/doit_report, data-source/doit_report**: `config.display_settings` has three new chart options, `show_data_labels`, `logarithmic_scale` and `show_totals_panel`. They default to `false`; removing an option, or the whole `display_settings` block, resets it to `false`. The API accepts them on every layout, including ones where they have no effect, such as `table` ([#479](https://github.com/doitintl/terraform-provider-doit/pull/479))

- **resource/doit_asset, data-source/doit_asset, data-source/doit_assets**: New computed `support` object with the vendor support `model` and `tier` of an asset. It is null when the API does not return it, which does not mean the asset has no support, and it is refreshed on every read because the API re-infers tiers daily ([#480](https://github.com/doitintl/terraform-provider-doit/pull/480))

### BUG FIXES

- **resource/doit_budget**: A budget with `growth_per_period` or rollover no longer shows a permanent diff on `amount`. The API returned the grown amount of the current period in `amount`; it now returns the configured amount

- **resource/doit_budget**: An update that only removed `scopes[].values` or `scopes[].mode` from the configuration planned `update_time`, `current_utilization` and `forecasted_utilization` with their stored values instead of unknown. They are now planned unknown on every update, as is `current_period_amount`

- **resource/doit_allocation, resource/doit_alert, resource/doit_customer_subscription**: An update that only removed an attribute from the configuration (such as `anomaly_detection` or `config.scopes[].mode`) planned `update_time` (allocation, alert), `last_alerted` (alert) and `name` (subscription) with their stored values, so state kept the old values until the next refresh. They are now planned unknown on every update

- **resource/doit_datahub_dataset**: An update that only removed `description`, `display_name` or `logo_name` from the configuration planned `records`, `updated_by` and `last_updated` with their stored values, so the apply could fail with "Provider produced inconsistent result" when the API returned new ones (for example when another user or service account had last updated the dataset). They are now planned unknown on every update

- **resource/doit_budget**: `alerts = []` is now accepted. A budget created without `alerts` reads back as an empty list, so the configuration written by `-generate-config-out` failed validation with "Budget alerts cannot be empty". The API applies no default alerts for an empty list, and an update with `[]` removes the existing ones; more than 3 alerts are still rejected ([#494](https://github.com/doitintl/terraform-provider-doit/pull/494), [#482](https://github.com/doitintl/terraform-provider-doit/issues/482))

- **data-source/doit_allocations**: `sort_by` and `sort_order` were accepted but never sent to the API, so they had no effect. They are now sent on every page, with and without `max_results` ([#511](https://github.com/doitintl/terraform-provider-doit/pull/511), [#508](https://github.com/doitintl/terraform-provider-doit/issues/508))

- **data-source/doit_commitments**: A `page_token` without `max_results` is now where the read starts. It was ignored, and every page from the first one was fetched ([#507](https://github.com/doitintl/terraform-provider-doit/issues/507))

- **data-source/doit_composer_recipes, data-source/doit_composer_recipe_results, data-source/doit_ps4c_aws_organizations, data-source/doit_ps4c_commitment_policies, data-source/doit_ps4c_gcp_billing_accounts, data-source/doit_ps4c_gcp_resource_cuds, data-source/doit_ps4c_gcp_spend_cuds, data-source/doit_service_quotas**: With `page_token` set and `max_results` omitted, `row_count` is now the API's total across all pages, the same as for every other read. It was the number of items read from the token on. `doit_ps4c_commitment_policies` also took the count from the last page and replaced a count of 0 with the number of items ([#507](https://github.com/doitintl/terraform-provider-doit/issues/507))

- **data-source/doit_customer_subscriptions**: With `page_token` set and `max_results` omitted, `page_token` is now null after the read, as the Pagination Guide describes and every other list data source does. The configured token was kept ([#507](https://github.com/doitintl/terraform-provider-doit/issues/507))

### DOCUMENTATION

- **all paged list data sources**: The `max_results`, `page_token` and `row_count` descriptions now say what the data source does: omitting `max_results` fetches every page, `page_token` is where the read starts and then holds the next page's token (null after the last page, and after reading every page), and `row_count` is either the API's total across all pages or the number of items the read returned. The `max_results` description states the accepted range (for example 1 to 500), which several data sources had only in the replaced texts and others did not document at all. `doit_cloud_incidents` is described as reading a single page. The generated texts described the API's paging, for example "Use the page tokens to iterate through the entire collection" or a count that "MAY return `null`" ([#507](https://github.com/doitintl/terraform-provider-doit/issues/507))

- **data-source/doit_budgets**: The example's `budget_risks` output is keyed by budget ID instead of name, so it no longer fails with "Duplicate object key" when two budgets share a name ([#507](https://github.com/doitintl/terraform-provider-doit/issues/507))

- **guide/pagination**: Lists every paged data source and what its `row_count` counts, guards the chained-page example with `count` (an unguarded second read starts over at the first page once the first read reached the last one), and explains that a page can be empty while `page_token` is set ([#507](https://github.com/doitintl/terraform-provider-doit/issues/507))

### INTERNAL

- Upgraded Go to 1.27.4
- Upgraded dependencies: `oapi-codegen/runtime` 1.9.0, `golang.org/x/oauth2` 0.38.0 and `golang.org/x/*`
- Upgraded CI workflow actions (`setup-go` v7.1.0, `action-junit-report` v6.7.1)
- Added the `modifyplanresp` and `retrystatus` custom linters; `retrystatus` follows `StatusCode()` into variables and int parameters ([#496](https://github.com/doitintl/terraform-provider-doit/pull/496), [#478](https://github.com/doitintl/terraform-provider-doit/pull/478), [#512](https://github.com/doitintl/terraform-provider-doit/pull/512))
- The acceptance-test sweeper only runs with `TF_ACC_SWEEP` set ([#495](https://github.com/doitintl/terraform-provider-doit/pull/495))
- `make apply-pr` merges spec diffs with a three-way `git merge-file` ([#485](https://github.com/doitintl/terraform-provider-doit/pull/485))
- Added the `zerocount` custom linter, which flags `.#`/`.%` count checks of `"0"` that also pass for null attributes, and replaced the 22 existing checks with `knownvalue` state checks ([#477](https://github.com/doitintl/terraform-provider-doit/pull/477))
- `make testacc-run` keeps `$` anchors in the `TEST` pattern ([#476](https://github.com/doitintl/terraform-provider-doit/pull/476))
- Acceptance test fixes: role tests take their permissions from the authenticated user's own role ([#481](https://github.com/doitintl/terraform-provider-doit/pull/481)), the customer subscriptions pagination test no longer compares the tenant-wide `row_count` ([#492](https://github.com/doitintl/terraform-provider-doit/pull/492)), and `file_output` downloads are validated in a `Check` instead of managed state ([#493](https://github.com/doitintl/terraform-provider-doit/pull/493))
- Updated the contributor skills with the lessons from the budget seasonal amount adoption ([#498](https://github.com/doitintl/terraform-provider-doit/pull/498))
- Synced the OpenAPI spec from upstream with no provider changes ([#515](https://github.com/doitintl/terraform-provider-doit/pull/515))

## v1.12.0 (2026-11-06)

### BREAKING CHANGES

- **data-source/doit_support_request_comments**: `comments[].id` is now a string instead of a number. The API returns either an integer (Zendesk tickets) or a string (new ticketing system), so the ID is exposed as an opaque string; integer IDs keep their decimal form (`"12345"`). Configurations that compare it numerically or pass it to a number-typed variable must be adjusted ([#432](https://github.com/doitintl/terraform-provider-doit/pull/432))

- **data-source/doit_report_query, data-source/doit_report_result**: When `file_output` is set and the file is rendered, the API now clears `rows` from `result_json` (the rows are in the file) and `row_count` is null instead of the row count. `schema` and `cacheHit` are unchanged, as are `forecastRows` and `secondaryRows` except with `file_output = "json"`, which omits them as well. If rendering fails, `result_json` still contains every row and `file_output_url` is null. Configurations that read `jsondecode(result_json).rows` or `row_count` together with `file_output` must read the file instead, or drop `file_output` ([#436](https://github.com/doitintl/terraform-provider-doit/pull/436), [#441](https://github.com/doitintl/terraform-provider-doit/pull/441))

- **data-source/doit_ps4c_commitment_policy, data-source/doit_ps4c_commitment_policies**: Removed the `ladder_interval_days` attribute. The API no longer returns it because laddering steps are always 7 days apart for every policy. Configurations that reference it must drop the reference ([#438](https://github.com/doitintl/terraform-provider-doit/pull/438))

### FEATURES

- **resource/doit_customer_notification, data-source/doit_customer_notification, data-source/doit_customer_notifications**: New resource to manage organization-wide cost-anomaly notifications, delivered by email, Slack and Microsoft Teams, and data sources to read one by ID or list all of them (not paginated). Slack channel IDs and Teams conversation IDs are supplied by you, because the API cannot look them up yet. The API lowercases emails; the resource keeps the configured spelling in state, the data sources return them as the API stores them. All require the `settings` (Manage settings) permission ([#431](https://github.com/doitintl/terraform-provider-doit/pull/431), [#433](https://github.com/doitintl/terraform-provider-doit/pull/433))

- **resource/doit_customer_subscription, data-source/doit_customer_subscription, data-source/doit_customer_subscriptions**: New resource to manage organization-wide subscriptions: scheduled email or Slack delivery of a dashboard, a report (optionally with PDF and CSV attachments), a commitment, or any combination of the three to one set of recipients. The data sources read one subscription by ID or list the ones visible to the caller; without `max_results` the list fetches every page, with it a single page is returned together with the `page_token` of the next one. Alerts and budgets share the subscription ID space: the data sources return them as entries of type `alert` or `budget` with no schedule, while the resource rejects their IDs on import (manage those with `doit_alert` and `doit_budget`). The API lowercases emails and returns schedule timestamps in UTC; the resource keeps the configured email spelling in state ([#440](https://github.com/doitintl/terraform-provider-doit/pull/440), [#463](https://github.com/doitintl/terraform-provider-doit/pull/463))

- **resource/doit_user_notification, data-source/doit_user_notification, data-source/doit_user_notifications**: New resource and data sources to manage the personal notification subscriptions of a user. Every personal notification type is supported: cost anomalies, invoices, proforma invoices and payment reminders (optionally per billing profile), credit and quota utilization, cloud incidents, new SKU usage, daily, weekly and monthly digests, DoiT and expert insights (filtered by pillar, severity and provider), PerfectScale for Commitments approvals and purchases, and data integration sync failures. `settings` must contain at least one type; removing a type from the configuration unsubscribes the user. Every type except `cost_anomalies` requires the user the notification belongs to to hold that type's permission (such as Invoice Viewer or Cloud Analytics User). The API checks this on every create and update, and a 403 error names the missing permission ([#411](https://github.com/doitintl/terraform-provider-doit/pull/411), [#418](https://github.com/doitintl/terraform-provider-doit/pull/418), [#466](https://github.com/doitintl/terraform-provider-doit/pull/466))

- **data-source/doit_alert_slack_channels**: New data source to list the Slack channels eligible for alert notifications. Without `max_results` it fetches every page; with it, a single page is returned. When the API reports a partial list (Slack rate limit or transient failure), the data source emits a warning and sets `channels_complete` to `false` ([#351](https://github.com/doitintl/terraform-provider-doit/pull/351))

- **data-source/doit_composer_recipes, data-source/doit_composer_recipe_results**: New data sources to list Composer Insights (Beta) recipes and the results of a recipe ([#409](https://github.com/doitintl/terraform-provider-doit/pull/409))

- **data-source/doit_invoice_pdf**: New data source to download an invoice PDF. The content is returned base64-encoded in `content_base64` (for example to write it with `local_file`) and the suggested file name in `filename` ([#415](https://github.com/doitintl/terraform-provider-doit/pull/415))

### ENHANCEMENTS

- **data-source/doit_report_query, data-source/doit_report_result**: `file_output` now accepts `csv` and `json` in addition to `pdf` and `png`. `csv` renders the result as a CSV file on the server. `json` renders the full result (`schema`, `rows`, `secondaryRows`, `forecastRows`) as a file behind `file_output_url`; unlike `csv` it keeps the secondary and forecast rows, so it is the way to retrieve a result too large to return inline. With `json`, `result_json` omits `rows`, `secondaryRows` and `forecastRows`, and `row_count` is null. A result too large for the API to return inline (over 30 MiB) now fails with an explanatory error suggesting `file_output = "json"` or `"csv"`, filters, fewer dimensions or a smaller time range, instead of an opaque HTTP 500 ([#408](https://github.com/doitintl/terraform-provider-doit/pull/408), [#436](https://github.com/doitintl/terraform-provider-doit/pull/436), [#441](https://github.com/doitintl/terraform-provider-doit/pull/441))

- **resource/doit_alert, data-source/doit_dimension**: Warn again that `type = "attribution"` and `"attribution_group"` are deprecated in favor of `allocation_rule` and `allocation`; both APIs now accept the new names. The warning for `attribution` now also says to change `id` to `allocation_rule`, because the API rejects a mismatched type and id. `doit_dimension` keeps the configured `id` in state when the API returns the new name ([#443](https://github.com/doitintl/terraform-provider-doit/issues/443)) ([#452](https://github.com/doitintl/terraform-provider-doit/pull/452))

- **data-source/doit_report_query, resource/doit_report, resource/doit_alert, resource/doit_budget**: Query DoiT Attribute attributions with `data_source = "attribution"` and the new `attribution_tier_1`, `attribution_tier_2` and `attribution_tier_3` dimension types in `doit_report_query`. Requires an Attribute subscription. A query must contain at least one tier dimension, and all of them must belong to the same attribution; the provider checks this at plan time. These are unrelated to the deprecated `attribution` and `attribution_group` dimension types; see the new [Attribute attributions guide](https://registry.terraform.io/providers/doitintl/doit/latest/docs/guides/attribute_attributions). The API cannot use the Attribute values elsewhere, so Terraform reports them as invalid at plan time: `data_source = "attribution"` on `doit_report` (the API cannot create or update attribution reports), and the `attribution_tier_*` dimension types in `doit_report` dimensions, filters and groups, `doit_alert` scopes and `doit_budget` scopes. A plan that would update an existing attribution report, such as an imported console view, also fails at plan time ([#437](https://github.com/doitintl/terraform-provider-doit/pull/437))

- **data-source/doit_invoice, data-source/doit_invoices, data-source/doit_invoice_pdf**: Canceled invoices and credit memos are now supported. `status` can be `CANCELED`, which takes precedence over the payment status. `doit_invoices` returns canceled invoices only with `filter = "status:CANCELED"`; `doit_invoice` and `doit_invoice_pdf` can fetch them by ID ([#423](https://github.com/doitintl/terraform-provider-doit/pull/423))

- **resource/doit_budget, data-source/doit_budget, resource/doit_alert, resource/doit_report**: New `data_source` attribute on budgets (`billing` or `billing-datahub`), and a changed default for alerts and reports. When `data_source` is omitted on create, the API resolves it to `billing-datahub` when the customer has DataHub metrics configured and to `billing` otherwise. Omitted on update, the saved value is kept. `doit_alert` no longer has a plan-time default of `billing`, so the value is shown as known after apply. Existing budgets pick up their current data source on the next refresh; existing alerts and reports are unaffected and keep their saved data source. Set `data_source` explicitly to pin it ([#420](https://github.com/doitintl/terraform-provider-doit/pull/420), [#455](https://github.com/doitintl/terraform-provider-doit/pull/455))

- **resource/doit_budget**: `name`, `currency`, `type`, `start_period` and `scopes` are now declared `Required` in the schema, and `name` and `scopes` reject empty values, following the upstream split of the budget create and update request schemas. The API has always rejected a create without them, so new budgets are unaffected and Terraform now reports it at validation time. A configuration that omitted one of them for an existing budget (for example after `terraform import`, or after removing it from the config following creation) used to keep the value from state silently; it must now set the attribute explicitly, using the value shown in `terraform state show`. Create and update requests use their own request types ([#413](https://github.com/doitintl/terraform-provider-doit/pull/413))

- **resource/doit_budget**: A collaborator without a `role` is now rejected at plan time. The API has no default role and rejected it at apply with `invalid role` ([#455](https://github.com/doitintl/terraform-provider-doit/pull/455))

- **resource/doit_report, data-source/doit_report_query**: The API now rejects a `secondary_time_range` that overlaps the primary time range. It compares whole days in UTC, so a secondary range ending at `2023-12-31T23:59:59-05:00` (`2024-01-01` in UTC) overlaps a primary range starting on `2024-01-01`. Terraform now reports at plan time the cases it can decide from the configuration: a `custom_time_range` secondary that shares a UTC day with the primary `custom_time_range`, a one-year relative secondary on a custom primary range spanning a year or more, a relative secondary on a `last` primary range longer than one year, and an `amount` of zero or less. On update, a `secondary_time_range` or `time_range` omitted from the configuration is checked as kept from the existing report, because the API validates the merged report. Overlaps of a relative primary range with a custom secondary range depend on the current date and are still reported by the API. An existing report that already overlaps cannot be updated at all, even for unrelated attributes, until its time ranges are fixed

- **resource/doit_report, data-source/doit_report_query**: Time range blocks missing a field the API requires are now rejected at plan time instead of failing with an HTTP 400 at apply. The required fields are `time_range.mode`, `time_range.unit` (unless `mode = "custom"`), `amount`, `unit` and `include_current` in a `secondary_time_range` without `custom_time_range`, and both `from` and `to` in a `custom_time_range`. A `secondary_time_range` now also requires `time_range`, because the API rejects a secondary range unless the same request sets the primary range. A configured `time_range` or `secondary_time_range` replaces the saved one as a whole, so omitted fields were never kept from the existing report. On `doit_report`, an `amount` or `include_current` omitted from a changed `time_range` is now planned as the `0` or `false` the API stores, instead of known after apply. A configuration that omits a required field for an existing report used to plan cleanly while unchanged but failed on any update; it must now set the field explicitly

- **resource/doit_report**: `config.count`, `config.custom_time_range`, `config.limit_by_change` and `config.metric_filter` can now be removed from the configuration in place; the provider sends an explicit `null` to clear them. Removal previously forced replacement of the report ([#407](https://github.com/doitintl/terraform-provider-doit/pull/407))

- **data-source/doit_commitment, data-source/doit_commitments**: Add `cash_attainment`, `rollover_from_prev_period` and `shortfall_rollover` to `periods` ([#405](https://github.com/doitintl/terraform-provider-doit/pull/405))

- **data-source/doit_anomaly**: Add `customer_feedback`, including its `resolution_note` ([#410](https://github.com/doitintl/terraform-provider-doit/pull/410))

- **all resources and data sources**: A `null` element in a list or set of primitives that you configure (for example `ids = [null]`) is now rejected at plan time. It used to pass planning and fail at apply ([#474](https://github.com/doitintl/terraform-provider-doit/pull/474)) ([#469](https://github.com/doitintl/terraform-provider-doit/issues/469))

- **all resources and data sources**: The retry client now honors the `Retry-After` header on 503 responses, as it already did on 429. A missing or invalid header falls back to exponential backoff ([#351](https://github.com/doitintl/terraform-provider-doit/pull/351))

### BUG FIXES

- **resource/doit_service_account**: Removing only `description` or `permissions` from the configuration planned the update with the stored `etag` and `update_time`, so state kept the old etag and the next update without a refresh failed with a 412 precondition error. Both are now planned unknown on every update ([#473](https://github.com/doitintl/terraform-provider-doit/pull/473)) ([#467](https://github.com/doitintl/terraform-provider-doit/issues/467))

- **all resources and data sources**: Timestamps read from the API now keep fractional seconds (RFC 3339 with nanoseconds) instead of being truncated to whole seconds. Whole-second values are unchanged. Computed timestamps that the API returns with sub-second precision show the precise value after the next refresh, and configured timestamps keep their configured spelling when the instant is the same. `doit_service_account_token` still uses whole seconds ([#446](https://github.com/doitintl/terraform-provider-doit/issues/446)) ([#459](https://github.com/doitintl/terraform-provider-doit/pull/459))

- **resource/doit_report**: Updating a report that uses `cumulative_comparison` while omitting `secondary_time_range` or `aggregation` was not checked at plan time and the API rejected the update; the stored values are now used for the check. Omitting `data_source` on update no longer silently switches a stored `billing` report to the tenant default ([#455](https://github.com/doitintl/terraform-provider-doit/pull/455))

- **resource/doit_budget**: The `scoped_to_allocation` example scoped the budget to every allocation, including group allocations, which budgets reject. It now uses the first single allocation

### DOCUMENTATION

- **data-source/doit_annotations**: The `sort_by` documentation now states that `timeCreated` sorts by `create_time` and `timeModified` by `update_time`. No behavior change ([#414](https://github.com/doitintl/terraform-provider-doit/pull/414))

### INTERNAL

- Upgraded Go to 1.27.3 (CVE-2026-111943) ([#417](https://github.com/doitintl/terraform-provider-doit/pull/417))
- Upgraded `github.com/getkin/kin-openapi` to 0.149.0 ([#406](https://github.com/doitintl/terraform-provider-doit/pull/406))
- Upgraded dependencies: `oapi-codegen/runtime` 1.8.0, `grpc` 1.85.0, `golang.org/x/*`, and the code generation tools (`tfplugingen-framework`, `tfplugingen-openapi`, `oapi-codegen` 2.8.2)
- Upgraded CI workflow actions (`goreleaser-action` v7.3.0, `action-junit-report` v6.7.0) and golangci-lint v2.15.0
- Hardened GitHub workflow permissions: `release.yml` grants `contents: write` only to the release job, and checkout steps no longer persist credentials ([#422](https://github.com/doitintl/terraform-provider-doit/pull/422))
- Added the generation pipeline for the public `external-api-v2` spec next to the existing one; nothing in the provider uses it yet ([#442](https://github.com/doitintl/terraform-provider-doit/pull/442))
- Fixed OpenAPI spec pruning, which dropped or kept component parameters, headers and request bodies incorrectly and broke code generation ([#427](https://github.com/doitintl/terraform-provider-doit/pull/427), [#429](https://github.com/doitintl/terraform-provider-doit/pull/429))
- Added the `tftypesalias`, `attrswitch` and `volatileplan` custom linters ([#456](https://github.com/doitintl/terraform-provider-doit/pull/456), [#457](https://github.com/doitintl/terraform-provider-doit/pull/457), [#473](https://github.com/doitintl/terraform-provider-doit/pull/473))
- Unit tests now run three times in shuffled order in CI ([#458](https://github.com/doitintl/terraform-provider-doit/pull/458))
- Import tests with generated configuration now cover every resource ([#454](https://github.com/doitintl/terraform-provider-doit/pull/454))
- Added decision-table tests for plan modifiers and the set planner, and hardened the custom linter tests ([#462](https://github.com/doitintl/terraform-provider-doit/pull/462), [#460](https://github.com/doitintl/terraform-provider-doit/pull/460))
- Updated the contributor skills for evaluating APIs, plan-modifier rules and generic set support ([#424](https://github.com/doitintl/terraform-provider-doit/pull/424), [#453](https://github.com/doitintl/terraform-provider-doit/pull/453), [#461](https://github.com/doitintl/terraform-provider-doit/pull/461))

## v1.11.1 (2026-10-14)

### ENHANCEMENTS

- **resource/doit_report, data-source/doit_report_query**: `limit_by_change` combined with `aggregation = "count"` and a `secondary_time_range`, or with a metric that is not listed in `metrics`, is now rejected at plan time instead of by the API ([#404](https://github.com/doitintl/terraform-provider-doit/pull/404))

### BUG FIXES

- **resource/doit_sharing**: Group allocations can now be shared. Previously the provider sent `public = ""`, which the API rejected for group allocations ([#317](https://github.com/doitintl/terraform-provider-doit/issues/317)). Requires the upstream API change from CMP-51363, which is already deployed
- **resource/doit_sharing, data-source/doit_sharing**: Allocations always have at least `viewer` public access. `public` can now be set to `viewer` or `editor` on allocations (it was rejected before) and omitting it no longer causes a permanent `viewer -> null` diff on single allocations. Removing `public` from the configuration keeps the current value, because allocation public access cannot be cleared ([#317](https://github.com/doitintl/terraform-provider-doit/issues/317))

## v1.11.0 (2026-10-09)

### BREAKING CHANGES

- **data-source/doit_dimensions**: Remove `timestamp` from `sort_by` allowed values following upstream API change

### FEATURES

- **resource/doit_allocation, data-source/doit_allocation**: Add time-bound allocations via `validity_periods` on single rules and group rules, with plan-time validation of date format, ordering and overlap ([#391](https://github.com/doitintl/terraform-provider-doit/pull/391))
- **resource/doit_allocation, data-source/doit_allocation**: Add dynamic value extraction via `value_extraction` on group allocation rules, with plan-time validation of `on_missing` and `fallback` ([#391](https://github.com/doitintl/terraform-provider-doit/pull/391))

### ENHANCEMENTS

- **data-source/doit_dimensions**: Add `id` to `sort_by` allowed values, document `key` as an alias for `id`, and set row count to unknown when inputs are unknown
- **data-source/doit_anomaly, data-source/doit_anomalies**: Add `initial_notifications` attribute
- **data-source/doit_report_result, data-source/doit_report_query**: Support and document `forecast_settings` in report execution and chart exports with `forecastRows` ([#386](https://github.com/doitintl/terraform-provider-doit/issues/386))
- **data-source/doit_report, data-source/doit_report_query, resource/doit_report**: Clarify `sort_dimensions` and `sort_groups` descriptions regarding series ordering on the x-axis in chart exports ([#387](https://github.com/doitintl/terraform-provider-doit/issues/387))

### BUG FIXES

- **resource/doit_allocation**: Allocations defined inline in a group (rules with `action = "create"` or `"update"`) are now deleted when the group is destroyed or the rule is removed, instead of being left behind as unmanaged allocations; `select` rules are never deleted ([#383](https://github.com/doitintl/terraform-provider-doit/issues/383), [#389](https://github.com/doitintl/terraform-provider-doit/pull/389))
- **resource/doit_alert**: No longer warn that `config.scopes[*].type = "attribution"` is deprecated in favor of `allocation_rule`; the alerts API rejects `allocation_rule`, so following the warning broke the alert ([#384](https://github.com/doitintl/terraform-provider-doit/issues/384))
- **data-source/doit_dimension**: No longer warn that `type = "attribution"` is deprecated in favor of `allocation_rule`; the dimensions API returns "Dimension not found" for `allocation_rule`, so following the warning broke the lookup ([#384](https://github.com/doitintl/terraform-provider-doit/issues/384))

### DOCUMENTATION

- Update examples with those from the latest blog post ([#388](https://github.com/doitintl/terraform-provider-doit/pull/388))

### INTERNAL

- Upgraded Go to 1.27.2
- Upgraded dependencies: `golang.org/x/net` 0.60.0, `github.com/mattn/go-colorable` 0.1.16, `google.golang.org/genproto/googleapis/rpc`
- Upgraded CI workflow actions: `mikepenz/action-junit-report` v6.6.1
- Add acceptance tests for roles held by invited users ([#393](https://github.com/doitintl/terraform-provider-doit/pull/393)) and for omitted budget collaborators ([#398](https://github.com/doitintl/terraform-provider-doit/pull/398))
- Relax the `time` provider version constraint in Go tests to minor releases ([#399](https://github.com/doitintl/terraform-provider-doit/pull/399))
- Sync OpenAPI spec from upstream, no provider changes ([#400](https://github.com/doitintl/terraform-provider-doit/pull/400))

## v1.10.0 (2026-10-02)

### BREAKING CHANGES

- **resource/doit_report, data-source/doit_report, data-source/doit_report_query**: `limit_by_change` operators now use the short enum codes `gt`, `gte`, `lt`, `lte`, `b` and `nb` instead of `>`, `>=`, `<`, `<=`, `between` and `not_between`, following a breaking upstream API change. Update existing configurations accordingly ([#365](https://github.com/doitintl/terraform-provider-doit/pull/365))
- **data-source/doit_ps4c_gcp_billing_account, data-source/doit_ps4c_gcp_billing_accounts**: Onboarding status, 30-day stats, savings totals, monthly stats and daily coverage are now lists of service-tagged objects (supporting `compute` and `cloud_sql`) instead of compute-keyed nested objects, following upstream API changes. References to the previous `.compute` paths must select the list entry by `service` ([#358](https://github.com/doitintl/terraform-provider-doit/pull/358))

### FEATURES

- **resource/doit_service_account, resource/doit_service_account_token**: Add resources for managing service accounts and their API tokens ([#370](https://github.com/doitintl/terraform-provider-doit/pull/370), [#379](https://github.com/doitintl/terraform-provider-doit/pull/379))
- **data-source/doit_service_account, data-source/doit_service_accounts, data-source/doit_service_account_token, data-source/doit_service_account_tokens**: Add data sources for service accounts and their tokens ([#371](https://github.com/doitintl/terraform-provider-doit/pull/371), [#380](https://github.com/doitintl/terraform-provider-doit/pull/380))
- **resource/doit_role**: Add resource for managing custom roles ([#376](https://github.com/doitintl/terraform-provider-doit/pull/376))
- **data-source/doit_role**: Add data source to read a single role ([#377](https://github.com/doitintl/terraform-provider-doit/pull/377))
- **data-source/doit_widget, data-source/doit_widgets**: Add data sources exposing Cloud Analytics widget metrics and the widget catalogue ([#368](https://github.com/doitintl/terraform-provider-doit/pull/368))
- **data-source/doit_ps4c_commitment_policy, data-source/doit_ps4c_commitment_policies**: Add data sources for PerfectScale for Commitments commitment policies ([#356](https://github.com/doitintl/terraform-provider-doit/pull/356))
- **data-source/doit_ps4c_gcp_spend_cuds**: Add data source for PerfectScale for Commitments GCP spend-based CUDs ([#359](https://github.com/doitintl/terraform-provider-doit/pull/359))
- **data-source/doit_ps4c_gcp_planned_purchases**: Add data source for PerfectScale for Commitments GCP planned purchases ([#360](https://github.com/doitintl/terraform-provider-doit/pull/360))
- **data-source/doit_ps4c_gcp_recommendation, data-source/doit_ps4c_gcp_recommendations**: Add data sources for PerfectScale for Commitments GCP recommendations ([#361](https://github.com/doitintl/terraform-provider-doit/pull/361))

### ENHANCEMENTS

- **data-source/doit_report_query, data-source/doit_report_result**: Add `file_output` (`pdf`/`png`) and sensitive computed `file_output_url` ([#367](https://github.com/doitintl/terraform-provider-doit/pull/367))
- **data-source/doit_billing_explainer**: Add `marketplace_charges` ([#366](https://github.com/doitintl/terraform-provider-doit/pull/366))
- **data-source/doit_anomaly, data-source/doit_anomalies**: Add `allocations` attribute ([#378](https://github.com/doitintl/terraform-provider-doit/pull/378))
- **data-source/doit_roles**: Add `description` and `child_tenant_eligible` attributes and align with upstream schema changes ([#373](https://github.com/doitintl/terraform-provider-doit/pull/373))
- **data-source/doit_ps4c_gcp_settings, data-source/doit_ps4c_gcp_resource_cuds**: Expose settings `region`, accept customer-defined policy IDs, and support the `pending` resource CUD status ([#358](https://github.com/doitintl/terraform-provider-doit/pull/358))
- **resource/doit_alert, resource/doit_budget, resource/doit_report, data-source/doit_dimension, data-source/doit_report_query**: Warn when the legacy `attribution` or `attribution_group` dimension types are used; prefer `allocation_rule` or `allocation` ([#352](https://github.com/doitintl/terraform-provider-doit/pull/352))
- **data-source/doit_ps4c_gcp_recommendations, data-source/doit_ps4c_gcp_planned_purchases**: Document that `gcp_service` and `region` are matched case-insensitively ([#363](https://github.com/doitintl/terraform-provider-doit/pull/363))
- **resource/doit_report**: Rename top/bottom `group` limits to rank limits in schema descriptions (upstream spec sync) ([#355](https://github.com/doitintl/terraform-provider-doit/pull/355))

### BUG FIXES

- **resource/doit_budget**: Restore `start_period` and `time_interval` validation (start periods before 2018-01-01 UTC are rejected, recurring period alignment is checked) ([#364](https://github.com/doitintl/terraform-provider-doit/pull/364))
- **resource/doit_user**: Remove the deprecated `job_function` attribute and generate `phone`, `phone_extension` and `language` from the API schema ([#375](https://github.com/doitintl/terraform-provider-doit/pull/375))

### INTERNAL

- Bumped `terraform-plugin-codegen-openapi` so OpenAPI path parameters generate as `Required` and removed the corresponding manual schema overrides ([#374](https://github.com/doitintl/terraform-provider-doit/pull/374), [#375](https://github.com/doitintl/terraform-provider-doit/pull/375))
- Load `.envrc.local` from the main repository in secondary git worktrees ([#354](https://github.com/doitintl/terraform-provider-doit/pull/354), [#362](https://github.com/doitintl/terraform-provider-doit/pull/362))
- Synced the OpenAPI spec from upstream ([#353](https://github.com/doitintl/terraform-provider-doit/pull/353), [#357](https://github.com/doitintl/terraform-provider-doit/pull/357), [#381](https://github.com/doitintl/terraform-provider-doit/pull/381))
- Upgraded golangci-lint to v2.14.0 (`.custom-gcl.yml`, CI workflow) and re-pinned nixpkgs to a revision providing Go 1.27.1, Terraform 1.16.4 and golangci-lint 2.14.0
- Upgraded indirect dependencies: gRPC v1.83.2→v1.84.0, `go-uuid` v1.0.3→v1.0.4, and `genproto`

## v1.9.0 (2026-09-17)

### FEATURES

- **data-source/doit_ps4c_gcp_billing_account, data-source/doit_ps4c_gcp_billing_accounts, data-source/doit_ps4c_gcp_resource_cuds, data-source/doit_ps4c_gcp_settings**: Add data sources for PerfectScale for Commitments (PS4C) GCP ([#341](https://github.com/doitintl/terraform-provider-doit/pull/341))
- **data-source/doit_rbac_countries**: Add data source to list available countries for Role-Based Access Control (RBAC) governance ([#337](https://github.com/doitintl/terraform-provider-doit/pull/337))
- **data-source/doit_current_user**: Add `permissions` attribute exposing user permissions and capabilities ([#344](https://github.com/doitintl/terraform-provider-doit/pull/344))
- **data-source/doit_support_request_comments**: Add `public` attribute indicating whether comments are visible to customers ([#336](https://github.com/doitintl/terraform-provider-doit/pull/336))

### ENHANCEMENTS

- **resource/doit_alert, data-source/doit_alert, data-source/doit_alerts**: Add support for Slack channel recipients (`recipients.slack_channels`) and ignore values range (`condition.ignore_values_range`) ([#343](https://github.com/doitintl/terraform-provider-doit/pull/343))
- **resource/doit_datahub_dataset, data-source/doit_datahub_dataset**: Add support for `bifrost` in `logo_name` enum ([#348](https://github.com/doitintl/terraform-provider-doit/pull/348))

### BUG FIXES

- **validation**: Defer validation for unknown Terraform values in custom validators to prevent premature validation errors during plan phase ([#342](https://github.com/doitintl/terraform-provider-doit/pull/342))

### DOCUMENTATION

- **data-source/doit_report_result, data-source/doit_report_query**: Document and test `details` and value aliases for async reports ([#345](https://github.com/doitintl/terraform-provider-doit/pull/345))
- Document Terraform Core data source deferral behavior ([#346](https://github.com/doitintl/terraform-provider-doit/pull/346))
- Add new PS4C GCP and RBAC Countries data sources to README

### INTERNAL

- Synchronize upstream OpenAPI specification ([#339](https://github.com/doitintl/terraform-provider-doit/pull/339), [#347](https://github.com/doitintl/terraform-provider-doit/pull/347))
- Fix non-deterministic schema fact serialization in custom linters ([#350](https://github.com/doitintl/terraform-provider-doit/pull/350))
- Make `TestAccReportsDataSource_NameContains` deterministic ([#338](https://github.com/doitintl/terraform-provider-doit/pull/338))
- Upgrade Go dependencies and tooling

## v1.8.0 (2026-09-10)

### BREAKING CHANGES

- **resource/doit_report, data-source/doit_report_query**: `config.layout` no longer accepts `csv_export` or `sheets_export`, matching the public API. Before upgrading, replace these values with a visualization layout such as `table`. Selecting a layout does not perform an export; keep export operations separate ([#320](https://github.com/doitintl/terraform-provider-doit/pull/320))

- **resource/doit_insight, resource/doit_insight_resource_results, data-source/doit_insight, data-source/doit_insights, data-source/doit_insight_resource_results**: Removed all resources and data sources for the Insights API as the upstream service has been deprecated and is no longer being maintained. A replacement API is being worked on upstream ([#313](https://github.com/doitintl/terraform-provider-doit/pull/313))
- **provider**: `request_timeout` values at or below `120s` are now rejected at validation time. The DoiT API's edge proxy answers requests still running after 120 seconds with a `524`, and a local timeout at or below that threshold cancels the request before that response can arrive — turning a definitive, fast failure into an opaque `context deadline exceeded` that is then retried. Configurations setting a lower value must raise it; the default is `150s` ([#292](https://github.com/doitintl/terraform-provider-doit/pull/292))

- **resource/doit_budget, data-source/doit_budget, data-source/doit_budgets**: Removed the deprecated `scope` attribute. Use `scopes`, which expresses the same selection as a single filter carrying every allocation rule ID in its `values` list. `scopes` is now required. See the [deprecated attribute removal guide](https://registry.terraform.io/providers/doitintl/doit/latest/docs/guides/deprecated_attribute_removal) ([#334](https://github.com/doitintl/terraform-provider-doit/pull/334))
- **resource/doit_alert, data-source/doit_alert, data-source/doit_alerts**: Removed the deprecated `config.attributions` attribute. Use `config.scopes`. Alerts apply only the first entry of `scopes`, so express a multi-attribution alert as one filter with several `values` ([#334](https://github.com/doitintl/terraform-provider-doit/pull/334))
- **resource/doit_report, data-source/doit_report, data-source/doit_report_query**: Removed the deprecated `config.metric` attribute. Use `config.metrics`, which accepts up to four. The nested `metric_filter.metric`, `limit_by_change.metric` and `group[*].limit.metric` attributes are unaffected ([#334](https://github.com/doitintl/terraform-provider-doit/pull/334))
- **resource/doit_allocation, data-source/doit_allocation**: Removed the deprecated `inverse_selection` attribute on rule components. Use `inverse`. A component whose state carried `inverse_selection = true` previously had its `inverse` value read from state rather than from the API; that masking is gone, so an out-of-band change to `inverse` now surfaces as drift ([#334](https://github.com/doitintl/terraform-provider-doit/pull/334))

  All four properties were removed from the DoiT API's published specification. Configurations still setting them fail with `Unsupported argument`; state written by an earlier provider version needs no migration.

- **resource/doit_budget**: An API-side change shipped alongside the specification update evaluates a budget that still holds a legacy server-side scope against **every** allocation rule it lists, rather than only the first. This is not a provider change and applies whichever provider version you run, but it can raise a budget's tracked utilization and trigger a threshold that previously never fired

### FEATURES

- **resource/doit_customer, data-source/doit_customer**: Manage or read customer settings, using the customer-ID endpoint and an explicit `customer_id` attribute ([#296](https://github.com/doitintl/terraform-provider-doit/pull/296), [#301](https://github.com/doitintl/terraform-provider-doit/pull/301))
- **data-source/doit_billing_explainer**: Read per-payer invoice cost breakdowns, including nested credits, discounts, and savings ([#289](https://github.com/doitintl/terraform-provider-doit/pull/289))
- **data-source/doit_cloudconnect_supported_features**: Read supported features and permission status for connected AWS accounts ([#321](https://github.com/doitintl/terraform-provider-doit/pull/321))
- **data-source/doit_anomaly_explanation**: Read the generated explanation, evidence, and facts for a cost anomaly ([#326](https://github.com/doitintl/terraform-provider-doit/pull/326))

### ENHANCEMENTS

- **data-source/doit_report_result, data-source/doit_report_query**: Reports and queries now run through the asynchronous execution API: the provider submits the run, polls until it completes, and then fetches the result. Reports that take longer than the API's 120-second edge timeout previously failed with a `524` and could not be read through Terraform at all; they now complete. No configuration changes are required — both schemas are unchanged ([#325](https://github.com/doitintl/terraform-provider-doit/pull/325))
- **data-source/doit_report_result, data-source/doit_report_query**: The `read` timeout (default 5 minutes) now bounds the entire report run rather than a single HTTP request. Reports needing longer should raise it, for example `timeouts = { read = "30m" }`. When the timeout is reached, or Terraform is interrupted, the provider now **cancels the running report** instead of leaving it consuming query capacity ([#325](https://github.com/doitintl/terraform-provider-doit/pull/325))
- **resource/doit_report, data-source/doit_report_query**: Accept `sankey_chart`, `column_and_line_chart`, `trend_board`, and `cumulative_comparison` layouts ([#320](https://github.com/doitintl/terraform-provider-doit/pull/320), [#324](https://github.com/doitintl/terraform-provider-doit/pull/324))
- **data-source/doit_report_result, data-source/doit_report_query**: Added SchemaField IDs and metadata to report results ([#299](https://github.com/doitintl/terraform-provider-doit/pull/299), [#306](https://github.com/doitintl/terraform-provider-doit/pull/306))
- **data-source/doit_anomaly, data-source/doit_anomalies**: Added `deactivation_reason`, sorting and creation-time filters, summary fields, `monitor_level`, provider/entity display fields, and `linked_anomalies` ([#291](https://github.com/doitintl/terraform-provider-doit/pull/291), [#294](https://github.com/doitintl/terraform-provider-doit/pull/294), [#312](https://github.com/doitintl/terraform-provider-doit/pull/312), [#315](https://github.com/doitintl/terraform-provider-doit/pull/315), [#319](https://github.com/doitintl/terraform-provider-doit/pull/319))
- **data-source/doit_alerts, data-source/doit_allocations, data-source/doit_budgets, data-source/doit_labels, data-source/doit_reports**: Added the `name_contains` filter ([#293](https://github.com/doitintl/terraform-provider-doit/pull/293))
- **data-source/doit_budgets**: Added `risk_status` and `risk_aggregations` ([#297](https://github.com/doitintl/terraform-provider-doit/pull/297))
- **resource/doit_datahub_dataset, data-source/doit_datahub_dataset, data-source/doit_datahub_datasets**: Added `display_name`; the resource also supports `logo_name` and clearing Category A PATCH fields ([#308](https://github.com/doitintl/terraform-provider-doit/pull/308), [#316](https://github.com/doitintl/terraform-provider-doit/pull/316))

- **provider**: The default `request_timeout` is now `150s` (was `120s`), so a slow request surfaces the API's own `524` response rather than racing it ([#292](https://github.com/doitintl/terraform-provider-doit/pull/292))
- **provider**: The default `read` and `delete` operation timeouts are now 5 minutes (were 2 minutes), matching `create` and `update`. Every operation default now exceeds `request_timeout`, so a single slow request can no longer consume the entire operation budget and leave no room to retry a transient failure ([#292](https://github.com/doitintl/terraform-provider-doit/pull/292))
- **provider**: Retry backoff for rate-limited (`429`) requests now starts at 2 seconds and doubles, up to 60 seconds; `request_timeout` now warns when it is not below the default operation timeout ([#292](https://github.com/doitintl/terraform-provider-doit/pull/292))

### BUG FIXES

- **provider**: A `524` response from the API is now reported as itself instead of being masked. Previously the default `request_timeout` of `120s` collided with the API's own 120-second edge timeout, so the request was usually cancelled locally first; that cancellation is indistinguishable from a network fault and was therefore retried, re-running an expensive query until the operation deadline expired ([#292](https://github.com/doitintl/terraform-provider-doit/pull/292))
- **resource/doit_report**: Removed the temporary `config.metric` deprecation workaround after the upstream specification was corrected ([#290](https://github.com/doitintl/terraform-provider-doit/pull/290))
- **data-source/doit_support_request, data-source/doit_support_requests, data-source/doit_support_request_comments**: Aligned operations and response handling with the current upstream OpenAPI specification ([#298](https://github.com/doitintl/terraform-provider-doit/pull/298))
- **resource/doit_budget**: Require a Slack channel ID when Slack notifications are configured, and validate customer/workspace combinations before apply ([#304](https://github.com/doitintl/terraform-provider-doit/pull/304))
- **provider**: A `Retry-After` header of `0`, a negative value, or a date already in the past no longer schedules an immediate retry. Such values were previously honored literally, producing a hot retry loop against a rate-limited API and pinning the backoff to a flat cadence that never grew
- **provider**: `Retry-After` now accepts all three HTTP-date formats permitted by RFC 7231 (IMF-fixdate, RFC 850, and asctime); only IMF-fixdate was previously recognized
- **provider**: An outsized `Retry-After` value is now capped at 60 seconds — the retry policy's own maximum interval — rather than being allowed to consume the whole operation budget. A large negative value is also rejected outright; it previously overflowed to a positive duration and was honored as a legitimate wait

### DOCUMENTATION

- Fixed the generated `doit_report_query` and `doit_report_result` page descriptions and result-field list formatting ([#320](https://github.com/doitintl/terraform-provider-doit/pull/320))
- Synchronized PS4C descriptions and clarified report `sort_order` documentation from the upstream specification ([#302](https://github.com/doitintl/terraform-provider-doit/pull/302), [#305](https://github.com/doitintl/terraform-provider-doit/pull/305))
- Documented the two-step apply needed when removing selected allocation members ([#323](https://github.com/doitintl/terraform-provider-doit/pull/323))
- Documented Go 1.27 embedded-struct composite literal conventions ([#311](https://github.com/doitintl/terraform-provider-doit/pull/311))
- Reconciled the README capability and environment-variable tables with the shipped provider.

### INTERNAL

- Upgraded Go to 1.27.1, adopted `httptest.NewTestServer` for in-memory mock testing, and flattened embedded struct composite literals ([#310](https://github.com/doitintl/terraform-provider-doit/pull/310))
- Upgraded `oapi-codegen/runtime` v1.6.0→v1.7.0 and `golang.org/x/oauth2` v0.36.0→v0.37.0, along with their transitive `golang.org/x/*` and `genproto` dependencies; upgraded gRPC to v1.83.2 ([#314](https://github.com/doitintl/terraform-provider-doit/pull/314), [#327](https://github.com/doitintl/terraform-provider-doit/pull/327))
- Re-pinned nixpkgs to a revision providing Go 1.27.1, Terraform 1.16.0, and golangci-lint 2.13.2; the previous pin predated `go_1_27` and could not evaluate the flake.
- Upgraded `mikepenz/action-junit-report` from v6.4.2 to v6.5.0; all other GitHub Action, gotestsum, golangci-lint, pre-commit, and Go tool pins were already current.
- Added Linux `s390x` release artifacts in line with the current HashiCorp provider scaffold.
- Added Makefile targets for synchronizing upstream specifications and path-filtered acceptance-test CI with tooling tests ([#303](https://github.com/doitintl/terraform-provider-doit/pull/303), [#307](https://github.com/doitintl/terraform-provider-doit/pull/307))
- Synchronized the upstream OpenAPI specification for DCI CLI custom names with no provider-facing schema changes ([#300](https://github.com/doitintl/terraform-provider-doit/pull/300))
- Removed the redundant client validation call and separated unit from acceptance test execution ([#309](https://github.com/doitintl/terraform-provider-doit/pull/309))
- Timeout defaults are now defined once in `internal/provider/timeouts.go`, replacing literal durations at 136 call sites across 84 files. The file documents the ordering invariant between the layers and enforces it at compile time
- The `timeoutcheck` linter now also rejects literal durations passed as a `Timeouts.*` default, so the defaults cannot drift back out of one place
- Added unit coverage for the retry client's `429`, `524`, `404`, and `500` handling and for `Retry-After` parsing, none of which was previously tested
- The retry client's timeout and backoff tests now run under `testing/synctest`'s virtual clock and drive the production constants with exact elapsed-time assertions ([#330](https://github.com/doitintl/terraform-provider-doit/pull/330))
- Test-constructed `DCIRetryClient`s must name their backoff policy, enforced by a new `retrypolicy` linter ([#332](https://github.com/doitintl/terraform-provider-doit/pull/332))
- Tests must use `t.Context()` and `httptest.NewTestServer`, enforced by custom analyzers; redundant explicit test-server closes were removed ([#333](https://github.com/doitintl/terraform-provider-doit/pull/333))

## v1.7.0 (2026-08-12)

### BREAKING CHANGES

- **resource/doit_report, data-source/doit_report_query**: Setting `config.time_range.unit` together with `config.time_range.mode = "custom"` is now rejected at plan time. A custom range takes its bounds from `config.custom_time_range`, so the unit has no effect; the upstream API is dropping `unit` from custom-mode responses and rejecting the combination on write. Configurations that specify both — which the API previously required — must remove `unit` from the `time_range` block ([#283](https://github.com/doitintl/terraform-provider-doit/pull/283))
- **resource/doit_report, data-source/doit_report_query**: `config.metric` and `config.metrics` can no longer both be set — the API only ever honored `metrics` when both were present, silently ignoring `metric`, which previously left state inconsistent and diffing forever. Configurations setting both must remove one ([#281](https://github.com/doitintl/terraform-provider-doit/pull/281))
- **data-source/doit_alerts, doit_allocations, doit_annotations, doit_budgets, doit_commitments, doit_dimensions, doit_folders, doit_labels, doit_reports**: `max_results` is now a number, correcting an upstream spec error that typed it as a string. Configurations passing a quoted string (e.g. `max_results = "50"`) must switch to a plain number (`max_results = 50`) ([#286](https://github.com/doitintl/terraform-provider-doit/pull/286))

### FEATURES

- **data-source/doit_ps4c_aws_organization, doit_ps4c_aws_organizations**: New data sources for PerfectScale for Commitments (PS4C) AWS organization inventory and savings stats ([#277](https://github.com/doitintl/terraform-provider-doit/pull/277))
- **data-source/doit_service_quotas**: New read-only data source for AWS/GCP service-quota snapshots (limit, usage, utilization percent, status), filterable by `cloud_provider` and `min_utilization_percent` ([#278](https://github.com/doitintl/terraform-provider-doit/pull/278))
- **data-source/doit_budget_suggestions**: New read-only data source listing pending AI-generated budget recommendations ([#282](https://github.com/doitintl/terraform-provider-doit/pull/282))

### ENHANCEMENTS

- **resource/doit_allocation**: `anomaly_detection` is now writable on single allocations. Removing it from configuration disables it (the API clears the field with an explicit `false`); it is rejected at plan time when used with group allocations (`rules`) ([#280](https://github.com/doitintl/terraform-provider-doit/pull/280))
- **data-source/doit_allocations**: Added the `anomaly_detection` field to listed allocations ([#280](https://github.com/doitintl/terraform-provider-doit/pull/280))

### BUG FIXES

- **resource/doit_report, data-source/doit_report**: Fixed a provider crash when reading a report whose `config.time_range` omits `mode` or `unit`. The API now omits `unit` for custom time ranges, which the previous code dereferenced unconditionally. **Users managing reports with a custom time range should upgrade as soon as possible**, as an older provider will panic when reading them ([#283](https://github.com/doitintl/terraform-provider-doit/pull/283))
- **resource/doit_report, data-source/doit_report_query**: `config.custom_time_range` no longer reports a spurious "Empty Custom Time Range" error when `from`/`to` are computed from another resource or data source. Unknown values are now deferred until they resolve, matching `forecast_settings.future_custom_date_range` ([#283](https://github.com/doitintl/terraform-provider-doit/pull/283))
- **resource/doit_report, data-source/doit_report_query**: Fixed a permanent whole-resource diff when `config.metric` or `config.metrics` was omitted from configuration — the mirror field left unconfigured is no longer forced to unknown on every plan ([#281](https://github.com/doitintl/terraform-provider-doit/pull/281))
- **resource/doit_report, data-source/doit_report_query**: Restored the deprecation warning on `config.metric`, which the `allOf`-composed schema had silently dropped ([#284](https://github.com/doitintl/terraform-provider-doit/pull/284))
- **resource/doit_report**: `config.group` can now be cleared by removing it from configuration; it previously remained stuck in state due to the API's PATCH-merge semantics ([#281](https://github.com/doitintl/terraform-provider-doit/pull/281))

### DOCUMENTATION

- Documented the `request_timeout` provider configuration option and its `DOIT_REQUEST_TIMEOUT` environment variable in the README, which had been missing since the option was added

### INTERNAL

- Upgraded `github.com/hashicorp/terraform-plugin-log` to v0.11.0 (plus transitive `golang.org/x/text`, `google.golang.org/protobuf`, and `google.golang.org/genproto` bumps)

## v1.6.0 (2026-07-30)

### FEATURES

- **resource/doit_support_request_tags**: New resource for managing tags on support requests via surgical add/remove ([#246](https://github.com/doitintl/terraform-provider-doit/pull/246))
- **data-source/doit_cloudconnect_aws_account**: New data source for AWS CloudConnect accounts ([#243](https://github.com/doitintl/terraform-provider-doit/pull/243))
- **data-source/doit_cloud_diagrams_cost_snapshot**: New data source for cloud diagram cost snapshots (total spend, trend, top resources/services) ([#247](https://github.com/doitintl/terraform-provider-doit/pull/247))

### ENHANCEMENTS

- **resource/doit_report**: Added `forecast_settings` support to the report resource and data sources ([#255](https://github.com/doitintl/terraform-provider-doit/pull/255))
- **resource/doit_report**: Added support for `limit_by_change`, `limit_aggregation`, and `metric_filter.operand` ([#260](https://github.com/doitintl/terraform-provider-doit/pull/260))
- **resource/doit_report**: Added support for the `config.count` field ([#268](https://github.com/doitintl/terraform-provider-doit/pull/268))
- **data-source/doit_anomaly, doit_anomalies**: Added `actual_cost` and `expected_max_cost` fields ([#267](https://github.com/doitintl/terraform-provider-doit/pull/267))
- **data-source/doit_ava**: Added support for the `error` field from the upstream API ([#245](https://github.com/doitintl/terraform-provider-doit/pull/245))
- **data-source/doit_support_request, doit_support_requests**: Wired ticket tags into the support request data sources ([#246](https://github.com/doitintl/terraform-provider-doit/pull/246))
- **provider**: Flattened `allOf` schemas and made filter/scope `mode` optional and clearable ([#242](https://github.com/doitintl/terraform-provider-doit/pull/242))
- **provider**: DoiT employees now use the `X-Tenant-Id` header instead of the `customerContext` query parameter for tenant context ([#258](https://github.com/doitintl/terraform-provider-doit/pull/258))

### BUG FIXES

- **resource/doit_allocation**: Persist group allocation rule IDs and map the create action to update ([#264](https://github.com/doitintl/terraform-provider-doit/pull/264))

### INTERNAL

- Upgraded Go from 1.26.4 to 1.26.5
- Upgraded `hashicorp/terraform-plugin-testing` v1.15.0→v1.16.0
- Upgraded `oapi-codegen/oapi-codegen` v2.7.1→v2.8.0 ([#271](https://github.com/doitintl/terraform-provider-doit/pull/271))
- Upgraded `oapi-codegen/nullable` v1.1.0→v1.2.0
- Upgraded `getkin/kin-openapi` v0.135.0→v0.144.0 ([#265](https://github.com/doitintl/terraform-provider-doit/pull/265))
- Upgraded transitive dependencies: `google.golang.org/grpc` v1.81.1→v1.83.0 ([#262](https://github.com/doitintl/terraform-provider-doit/pull/262)), `hashicorp/terraform-registry-address` v0.4.0→v0.5.0, `hashicorp/terraform-exec` v0.25.0→v0.25.1, `mattn/go-isatty` v0.0.22→v0.0.24, `agext/levenshtein` v1.2.2→v1.2.3
- Adopted nullable-type code generation and adapted mapping helpers ([#257](https://github.com/doitintl/terraform-provider-doit/pull/257))
- Bumped codegen-framework: `ValueFromObject` null/unknown guards ([#261](https://github.com/doitintl/terraform-provider-doit/pull/261)) and nested type normalization ([#263](https://github.com/doitintl/terraform-provider-doit/pull/263))
- Flattened inline `allOf` and handled `$ref` with siblings in codegen ([#248](https://github.com/doitintl/terraform-provider-doit/pull/248), [#249](https://github.com/doitintl/terraform-provider-doit/pull/249))
- Added custom golangci-lint analyzers: `diagsuppressed` discarded-diagnostics check ([#250](https://github.com/doitintl/terraform-provider-doit/pull/250)), `x/tools` modernize suite ([#253](https://github.com/doitintl/terraform-provider-doit/pull/253)), and nested `Optional+Computed` clearing classification enforcement ([#269](https://github.com/doitintl/terraform-provider-doit/pull/269))
- Aligned tools and testdata to workspace gofmt styling ([#256](https://github.com/doitintl/terraform-provider-doit/pull/256))
- Serialized acceptance tests via a concurrency configuration ([#252](https://github.com/doitintl/terraform-provider-doit/pull/252)) and added gotestsum reruns to absorb flaky tests ([#270](https://github.com/doitintl/terraform-provider-doit/pull/270))
- `make test` now clears `TF_ACC` so the unit suite never runs acceptance tests against the live tenant when `TF_ACC=1` is set in the environment
- Synced upstream OpenAPI spec and regenerated code ([#251](https://github.com/doitintl/terraform-provider-doit/pull/251), [#254](https://github.com/doitintl/terraform-provider-doit/pull/254), [#266](https://github.com/doitintl/terraform-provider-doit/pull/266))
- Updated skills documentation to reference the new `X-Tenant-Id` header ([#259](https://github.com/doitintl/terraform-provider-doit/pull/259))
- Upgraded CI workflow actions: `actions/checkout` v6.0.3→v7.0.1, `actions/setup-go` v6.4.0→v7.0.0, `hashicorp/setup-terraform` v4.0.0→v4.0.1, `golangci/golangci-lint-action` v9.2.1→v9.3.0, `goreleaser/goreleaser-action` v7.2.2→v7.2.3

## v1.5.0 (2026-06-15)

### FEATURES

- **resource/doit_custom_theme**: New resource for managing custom console themes ([#194](https://github.com/doitintl/terraform-provider-doit/pull/194))
- **resource/doit_active_theme**: New singleton resource for managing the active console theme ([#214](https://github.com/doitintl/terraform-provider-doit/pull/214))
- **resource/doit_cloudconnect_aws_account**: New resource for onboarding AWS CloudConnect accounts ([#195](https://github.com/doitintl/terraform-provider-doit/pull/195))
- **data-source/doit_custom_theme, doit_custom_themes**: New data sources for custom console themes ([#213](https://github.com/doitintl/terraform-provider-doit/pull/213))
- **data-source/doit_active_theme**: New data source for the active console theme ([#215](https://github.com/doitintl/terraform-provider-doit/pull/215))
- **data-source/doit_cloud_diagrams_search**: Search within a cloud diagram ([#223](https://github.com/doitintl/terraform-provider-doit/pull/223))
- **data-source/doit_cloud_diagrams_schemes**: List available diagram color schemes ([#226](https://github.com/doitintl/terraform-provider-doit/pull/226))
- **data-source/doit_cloud_diagrams_stats**: Get diagram statistics ([#227](https://github.com/doitintl/terraform-provider-doit/pull/227))
- **data-source/doit_cloud_diagrams_statussheet**: Get diagram component details ([#228](https://github.com/doitintl/terraform-provider-doit/pull/228))
- **data-source/doit_cloud_diagrams_snapshot**: Get a single diagram snapshot by ID ([#229](https://github.com/doitintl/terraform-provider-doit/pull/229))
- **data-source/doit_cloud_diagrams_snapshots**: List diagram snapshots ([#190](https://github.com/doitintl/terraform-provider-doit/pull/190))
- **data-source/doit_cloud_diagrams_activity_groups**: List snapshot activity groups ([#231](https://github.com/doitintl/terraform-provider-doit/pull/231))
- **data-source/doit_cloud_diagrams_node_activities**: List per-node activities ([#232](https://github.com/doitintl/terraform-provider-doit/pull/232))
- **data-source/doit_cloud_diagrams_export**: Export a full diagram as structured JSON ([#236](https://github.com/doitintl/terraform-provider-doit/pull/236))
- **data-source/doit_cloud_diagrams_relationships**: Resource graph traversal with link origin/destination endpoints ([#237](https://github.com/doitintl/terraform-provider-doit/pull/237), [#240](https://github.com/doitintl/terraform-provider-doit/pull/240))

### ENHANCEMENTS

- **resource/doit_report**: Added `display_settings` block with `theme` support for applying custom themes to reports ([#216](https://github.com/doitintl/terraform-provider-doit/pull/216))
- **data-source/doit_anomalies**: Added `include_notifications` query parameter ([#238](https://github.com/doitintl/terraform-provider-doit/pull/238))
- **clearable attributes**: All `Optional+Computed` attributes are now explicitly classified as clearable or not clearable. Clearable attributes (those that can be reset by omitting them from config) include: `description` (report, folder, datahub_dataset), `config.filters[*].values`, `config.metric_filter.values` (report), `scopes[*].values` (budget), `rules[*].name`, `rules[*].description`, `rules[*].formula`, `unallocated_costs` (allocation), `labels`, `reports` (annotation), `cloud_flow_template_id`, `report_url`, `detailed_description_mdx`, `easy_win_description`, `dismissal_details.*` (insight), `external_id`, `external_url`, `metadata`, `result.*` (insight resource results) ([#235](https://github.com/doitintl/terraform-provider-doit/pull/235))

### BUG FIXES

- **data-source/doit_cloud_diagrams_statussheet**: Return empty maps instead of null for computed component maps ([#239](https://github.com/doitintl/terraform-provider-doit/pull/239))
- **resource/doit_alert**: Fixed type conversions for `Condition` and `AlertConfigDataSource` named types ([#212](https://github.com/doitintl/terraform-provider-doit/pull/212))

### INTERNAL

- Upgraded Go from 1.26.3 to 1.26.4
- Upgraded `oapi-codegen/oapi-codegen` v2.7.0→v2.7.1
- Upgraded transitive dependencies: `golang.org/x/crypto` v0.52.0→v0.53.0, `golang.org/x/net` v0.54.0→v0.56.0, `golang.org/x/sync` v0.20.0→v0.21.0, `mattn/go-colorable` v0.1.14→v0.1.15
- Upgraded CI workflow actions: `actions/checkout` v6.0.2→v6.0.3, `goreleaser/goreleaser-action` v7.2.0→v7.2.2, `golangci/golangci-lint-action` v9.2.0→v9.2.1
- Added custom golangci-lint analyzers: `clearableattr`, `requestguard`, `diagdrop`, `overlaycheck` (nested), `newexpr` (nested blocks), pointer-value drift detection ([#197](https://github.com/doitintl/terraform-provider-doit/pull/197), [#200](https://github.com/doitintl/terraform-provider-doit/pull/200), [#207](https://github.com/doitintl/terraform-provider-doit/pull/207), [#208](https://github.com/doitintl/terraform-provider-doit/pull/208), [#211](https://github.com/doitintl/terraform-provider-doit/pull/211), [#222](https://github.com/doitintl/terraform-provider-doit/pull/222), [#224](https://github.com/doitintl/terraform-provider-doit/pull/224), [#235](https://github.com/doitintl/terraform-provider-doit/pull/235))
- Standardized helper function conventions and removed redundant `IsUnknown()` guards for fields with schema defaults ([#199](https://github.com/doitintl/terraform-provider-doit/pull/199), [#210](https://github.com/doitintl/terraform-provider-doit/pull/210))
- Simplified folder `folderId` default logic using schema defaults ([#202](https://github.com/doitintl/terraform-provider-doit/pull/202))
- Used `jsontypes.Normalized` for freeform JSON attributes in code generation ([#234](https://github.com/doitintl/terraform-provider-doit/pull/234))
- Pruned unused OpenAPI endpoints from generated models ([#198](https://github.com/doitintl/terraform-provider-doit/pull/198))
- Renamed `cloud_diagram_*` data sources to `cloud_diagrams_*` for consistency ([#230](https://github.com/doitintl/terraform-provider-doit/pull/230))
- Synced upstream OpenAPI spec and regenerated code ([#225](https://github.com/doitintl/terraform-provider-doit/pull/225))
- Added folder update test proving `parent_folder_id` is preserved ([#201](https://github.com/doitintl/terraform-provider-doit/pull/201))
- Applied `go fix` rewrites (`interface{}` → `any`) and fixed `staticcheck` QF1012 lint warnings (`WriteString(Sprintf(...))` → `Fprintf`)

## v1.4.0 (2026-05-21)

### FEATURES

- **resource/doit_folder**: New resource for managing Cloud Analytics folders ([#181](https://github.com/doitintl/terraform-provider-doit/pull/181))
- **resource/doit_sharing**: New resource for managing sharing permissions on reports, budgets, alerts, and allocations ([#176](https://github.com/doitintl/terraform-provider-doit/pull/176))
- **resource/doit_user**: New resource for user invitations and profile management ([#179](https://github.com/doitintl/terraform-provider-doit/pull/179))
- **resource/doit_insight**: New resource for managing cloud optimization insights ([#175](https://github.com/doitintl/terraform-provider-doit/pull/175))
- **resource/doit_insight_resource_results**: New resource for managing insight resource-level results ([#175](https://github.com/doitintl/terraform-provider-doit/pull/175))
- **data-source/doit_folder, doit_folders**: New data sources for Cloud Analytics folders ([#182](https://github.com/doitintl/terraform-provider-doit/pull/182))
- **data-source/doit_sharing**: New data source for resource sharing permissions ([#177](https://github.com/doitintl/terraform-provider-doit/pull/177))
- **data-source/doit_insight, doit_insights, doit_insight_resource_results**: New data sources for cloud optimization insights ([#191](https://github.com/doitintl/terraform-provider-doit/pull/191))
- **data-source/doit_dimension**: New singular data source for retrieving a single dimension by type/ID ([#167](https://github.com/doitintl/terraform-provider-doit/pull/167))
- **data-source/doit_cloud_diagrams**: New data source for searching cloud infrastructure diagrams by resource IDs ([#168](https://github.com/doitintl/terraform-provider-doit/pull/168))

### ENHANCEMENTS

- **resource/doit_report, doit_allocation**: Added `folder_id` attribute for organizing resources in Cloud Analytics folders ([#183](https://github.com/doitintl/terraform-provider-doit/pull/183))
- **resource/doit_report**: Added `total_over_total` and `count` options to the aggregation enum ([#184](https://github.com/doitintl/terraform-provider-doit/pull/184))
- **data-source/doit_users**: Updated for IAM API v2 with `email` filter and `job_title` attribute ([#178](https://github.com/doitintl/terraform-provider-doit/pull/178))
- **data-source/doit_anomaly, doit_anomalies**: Added `acknowledged`, `acknowledged_at`, `acknowledged_by` attributes ([#174](https://github.com/doitintl/terraform-provider-doit/pull/174))
- **data-source/doit_anomaly, doit_anomalies**: Added `notifications` support ([#189](https://github.com/doitintl/terraform-provider-doit/pull/189))
- **data-source/doit_anomaly, doit_anomalies**: Added `labels` (cost-allocation tags) support ([#170](https://github.com/doitintl/terraform-provider-doit/pull/170))
- **data-source/doit_commitment, doit_commitments**: Added `marketplace` and `forecast` fields ([#171](https://github.com/doitintl/terraform-provider-doit/pull/171))
- **data-source/doit_support_request**: Added `platform_info` attribute ([#186](https://github.com/doitintl/terraform-provider-doit/pull/186))
- Added configurable timeouts for all resources and data sources ([#169](https://github.com/doitintl/terraform-provider-doit/pull/169))

### BUG FIXES

- **resource/doit_allocation**: Prevent `inverse_selection` from silently overwriting `inverse` ([#172](https://github.com/doitintl/terraform-provider-doit/pull/172))
- **data-source/doit_insight_resource_results**: Resolve Unknown fields when API key mismatch ([#192](https://github.com/doitintl/terraform-provider-doit/pull/192))
- **data-source/doit_support_requests**: Align spec with CMP-40423 pagination fix and re-enable tests ([#173](https://github.com/doitintl/terraform-provider-doit/pull/173))

### DOCUMENTATION

- Overhauled README with expanded resource/data source tables, development guide, and nix flake instructions ([#166](https://github.com/doitintl/terraform-provider-doit/pull/166))

### INTERNAL

- Upgraded Go from 1.26.2 to 1.26.3
- Upgraded golangci-lint from v2.11.4 to v2.12.2 (pre-commit, CI, flake.nix)
- Upgraded goreleaser-action from v7.0.0 to v7.2.0
- Upgraded dependencies: `oapi-codegen/runtime` v1.4.0→v1.4.1, `oapi-codegen/oapi-codegen` v2.6.0→v2.7.0, `terraform-plugin-docs` v0.24.0→v0.25.0, `google.golang.org/grpc` v1.80.0→v1.81.1, `hashicorp/go-plugin` v1.7.0→v1.8.0, `golang.org/x/crypto` v0.50.0→v0.51.0, `golang.org/x/net` v0.53.0→v0.54.0
- Synced upstream OpenAPI spec: Cloud Diagrams API endpoints ([#180](https://github.com/doitintl/terraform-provider-doit/pull/180), [#185](https://github.com/doitintl/terraform-provider-doit/pull/185)), insights API ([#188](https://github.com/doitintl/terraform-provider-doit/pull/188)), ticket tag endpoints ([#187](https://github.com/doitintl/terraform-provider-doit/pull/187))

## v1.3.4 (2026-04-17)

### ENHANCEMENTS

- **resource/doit_allocation, doit_alert, doit_annotation, doit_asset, doit_budget, doit_datahub_dataset, doit_label, doit_report**: Added `UseStateForUnknown` plan modifier to stable Computed-only fields (`id`, `create_time`, `update_time`, `allocation_type`) to reduce plan noise ([#160](https://github.com/doitintl/terraform-provider-doit/pull/160))

### BUG FIXES

- **resource/doit_allocation**: Adopted plan-first state pattern to prevent "Provider produced inconsistent result" errors when the API normalizes user-provided values ([#152](https://github.com/doitintl/terraform-provider-doit/pull/152))
- **resource/doit_budget**: Adopted plan-first state pattern to prevent "Provider produced inconsistent result" errors ([#153](https://github.com/doitintl/terraform-provider-doit/pull/153))
- **resource/doit_allocation**: Fixed acceptance test for API suffix rejection behavior change ([#164](https://github.com/doitintl/terraform-provider-doit/pull/164))
- **build**: Quoted TEST variable in `testacc-run` Makefile target to correctly handle pipe-separated test names ([#163](https://github.com/doitintl/terraform-provider-doit/pull/163))

### INTERNAL

- Upgraded Go from 1.26.1 to 1.26.2
- Upgraded dependencies: `oapi-codegen/runtime` v1.3.1→v1.4.0, `google.golang.org/grpc` v1.79.3→v1.80.0, `golang.org/x/net` v0.52.0→v0.53.0
- Upgraded CI workflow action: `actions/setup-go` v6.3.0→v6.4.0
- Refactored all resources to adopt universal two-phase overlay pattern for Create/Update, structurally preventing "Provider produced inconsistent result" errors ([#154](https://github.com/doitintl/terraform-provider-doit/pull/154), [#156](https://github.com/doitintl/terraform-provider-doit/pull/156), [#157](https://github.com/doitintl/terraform-provider-doit/pull/157), [#158](https://github.com/doitintl/terraform-provider-doit/pull/158), [#159](https://github.com/doitintl/terraform-provider-doit/pull/159))
- Regenerated provider resources and updated dependencies ([#161](https://github.com/doitintl/terraform-provider-doit/pull/161))
- Re-enabled support request acceptance tests after upstream API fix ([#162](https://github.com/doitintl/terraform-provider-doit/pull/162))

## v1.3.3 (2026-04-13)

### BUG FIXES

- **resource/doit_allocation**: Fixed `Value Conversion Error` crash and HTTP 500 when updating a single allocation rule ([#149](https://github.com/doitintl/terraform-provider-doit/pull/149))

### DOCUMENTATION

- Updated `cost_of_anomaly` description to clarify it represents excess cost above baseline ([#151](https://github.com/doitintl/terraform-provider-doit/pull/151))

### INTERNAL

- Added drift detection steps (`ExpectEmptyPlan`) to acceptance tests for all resources ([#150](https://github.com/doitintl/terraform-provider-doit/pull/150))

## v1.3.2 (2026-04-02)

### BUG FIXES

- **resource/doit_alert, doit_budget**: Preserve scope `values` from prior state when the API strips legacy `[... N/A]` sentinel strings (e.g. `"[Service N/A]"`) and replaces them with `include_null: true`. Previously only `doit_report` had this protection (v1.3.1); now all three resources that share `ExternalConfigFilter` scopes are covered.

### DEPRECATIONS

- **resource/doit_report**: Added a plan-time warning when a filter `values` list contains legacy `[... N/A]` sentinel strings. Users should migrate to the native `include_null = true` attribute. The sentinel strings remain fully functional and will continue to be preserved by the provider.

### INTERNAL

- Extended acceptance test coverage for `doit_alert` and `doit_budget` to match the `doit_report` test matrix: pure-NA sentinel round-trip, mixed sentinel + real values, `include_null = true` with a non-empty `values` list, and `include_null = true` with an empty `values` list.
- Added `TestAccReport_IncludeNullOnlyNoValues` to complete the report test matrix.
- Synced Ava API spec: `AvaAskSyncResponse` now includes `answer_id` and `conversation_id` fields in the generated models (both are always `null` in ephemeral mode used by this provider, so the `doit_ava` data source schema is unchanged) ([#146](https://github.com/doitintl/terraform-provider-doit/pull/146)).
- Cleaned up unused components from OpenAPI spec and updated `case_insensitive` filter description ([#145](https://github.com/doitintl/terraform-provider-doit/pull/145)).

## v1.3.1 (2026-03-30)

### BUG FIXES

- **resource/doit_report**: Preserve filter `values` from prior state when the API returns an empty array, preventing `"element N has vanished"` errors caused by the API silently normalizing legacy `[... N/A]` filter strings (e.g. `"[Customer N/A]"`) into `includeNull: true`

## v1.3.0 (2026-03-27)

### FEATURES

- **data-source/doit_support_request**: New data source to get a single support request by ID ([#124](https://github.com/doitintl/terraform-provider-doit/pull/124))
- **data-source/doit_support_request_comments**: New data source to list comments on a support request ([#124](https://github.com/doitintl/terraform-provider-doit/pull/124))
- **data-source/doit_ava**: New data source for Ava AI assistant queries ([#135](https://github.com/doitintl/terraform-provider-doit/pull/135))
- **resource/doit_allocation**: Added `inverse` and `include_null` filter support for allocation components ([#136](https://github.com/doitintl/terraform-provider-doit/pull/136))
- **resource/doit_alert, doit_budget, doit_report**: Added `include_null` filter support for `ExternalConfigFilter` scopes ([#130](https://github.com/doitintl/terraform-provider-doit/pull/130))
- **resource/doit_alert, doit_budget, doit_report**: Added `case_insensitive` filter support ([#132](https://github.com/doitintl/terraform-provider-doit/pull/132))

### DEPRECATIONS

- **resource/doit_allocation**: The `inverse_selection` attribute on allocation rule components is deprecated and will be removed in a future release. Use `inverse` instead ([#136](https://github.com/doitintl/terraform-provider-doit/pull/136)).

### BUG FIXES

- **data-sources**: Set computed attributes to unknown when inputs are unknown, preventing premature evaluation errors ([#125](https://github.com/doitintl/terraform-provider-doit/pull/125))
- **resource/doit_allocation**: Added resilience for `include_null` field not echoed by API, preventing state inconsistencies ([#133](https://github.com/doitintl/terraform-provider-doit/pull/133))

### INTERNAL

- Synced upstream OpenAPI spec changes: removed deprecated attributions ([#139](https://github.com/doitintl/terraform-provider-doit/pull/139)), added Ava endpoints ([#127](https://github.com/doitintl/terraform-provider-doit/pull/127), [#129](https://github.com/doitintl/terraform-provider-doit/pull/129))
- Fixed `validate-docs` CI to check for stale documentation ([#141](https://github.com/doitintl/terraform-provider-doit/pull/141))
- Fixed pagination test race conditions and unskipped tests ([#126](https://github.com/doitintl/terraform-provider-doit/pull/126))
- Added report filter values preserved on update test ([#134](https://github.com/doitintl/terraform-provider-doit/pull/134))
- Bumped `github.com/buger/jsonparser` from 1.1.1 to 1.1.2 ([#131](https://github.com/doitintl/terraform-provider-doit/pull/131))
- Upgraded golangci-lint from v2.11.3 to v2.11.4
- Bumped Go dependencies: `fatih/color`, `oapi-codegen/runtime`, `genproto`

## v1.2.0 (2026-03-19)

### BREAKING CHANGES

- **resource/doit_allocation**: The `type` attribute on allocation rule components now uses a dedicated enum. The values `attribution` and `attribution_group` are no longer accepted. A new value `allocation_rule` has been added, allowing components to reference existing allocation rules (nested allocations with max depth of 3).

### FEATURES

- **data-source/doit_label_assignments**: New data source to list label assignments ([#118](https://github.com/doitintl/terraform-provider-doit/pull/118))
- **resource/doit_label_assignments**: New resource to manage label assignments ([#118](https://github.com/doitintl/terraform-provider-doit/pull/118))
- **data-source/doit_datahub_datasets**: New data source to list DataHub datasets ([#105](https://github.com/doitintl/terraform-provider-doit/pull/105))
- **resource/doit_datahub_dataset**: New resource to manage DataHub datasets ([#119](https://github.com/doitintl/terraform-provider-doit/pull/119))
- **resource/doit_asset**: New import-only resource for cloud assets / manage Google Workspace licenses ([#109](https://github.com/doitintl/terraform-provider-doit/pull/109))
- **data-source/doit_report_result**: New data source to get a single report result by ID ([#113](https://github.com/doitintl/terraform-provider-doit/pull/113))
- **data-source/doit_report_query**: New data source for ad-hoc Cloud Analytics queries without persisting a report ([#115](https://github.com/doitintl/terraform-provider-doit/pull/115))
- **data-source/doit_asset**: New data source to get a single asset by ID ([#108](https://github.com/doitintl/terraform-provider-doit/pull/108))
- **data-source/doit_organizations**: New data source to list organizations ([#97](https://github.com/doitintl/terraform-provider-doit/pull/97))
- **resource/doit_report**: Added `labels` support to report resource and data sources ([#104](https://github.com/doitintl/terraform-provider-doit/pull/104))

### ENHANCEMENTS

- **resource/doit_allocation**: Allocation rule components now support `type = "allocation_rule"` to reference existing allocation rules by ID, enabling nested allocation rule composition.
- **resource/doit_report**: Added plan-time RFC3339 validation for report timestamps ([#101](https://github.com/doitintl/terraform-provider-doit/pull/101))
- **docs**: Improved documentation for allocation component fields (`key`, `mode`, `values`, `type`) with guidance on using the new `allocation_rule` type.

### BUG FIXES

- **resource/doit_budget, doit_allocation, doit_report**: Fixed alias type handling in scopes and filters to prevent state drift ([#121](https://github.com/doitintl/terraform-provider-doit/pull/121))
- **resource/doit_allocation, doit_annotation, doit_report**: Defensive empty list handling to prevent state inconsistencies ([#100](https://github.com/doitintl/terraform-provider-doit/pull/100))
- **data-sources**: Fixed deterministic row count fallback for list data sources ([#98](https://github.com/doitintl/terraform-provider-doit/pull/98))
- **docs**: Fixed pagination guide table rendering for Terraform Registry ([#106](https://github.com/doitintl/terraform-provider-doit/pull/106))
- **docs**: Corrected budget example scope type from `attribution` to `allocation_rule` ([#122](https://github.com/doitintl/terraform-provider-doit/pull/122))
- **ci**: Fixed `validate-examples` to use locally built provider via dev_overrides ([#102](https://github.com/doitintl/terraform-provider-doit/pull/102))

### INTERNAL

- Updated OpenAPI spec and regenerated code ([#120](https://github.com/doitintl/terraform-provider-doit/pull/120))
- **resource/doit_allocation, doit_report**: Use direct response mapping for create/update operations, eliminating an extra API call ([#117](https://github.com/doitintl/terraform-provider-doit/pull/117))
- Synced upstream allocation API changes ([#110](https://github.com/doitintl/terraform-provider-doit/pull/110))
- Upgraded to Go 1.26 and adopted `new(expr)` syntax ([#111](https://github.com/doitintl/terraform-provider-doit/pull/111))
- Upgraded oapi-codegen to v2.6.0 ([#112](https://github.com/doitintl/terraform-provider-doit/pull/112))
- Upgraded `terraform-plugin-framework` to v1.19.0 and `terraform-plugin-go` to v0.31.0
- Upgraded CI workflow actions (`setup-go` v6.3.0, `setup-terraform` v4.0.0, `goreleaser-action` v7.0.0, `ghaction-import-gpg` v7.0.0, `golangci-lint` v2.11.3)
- Made Nix flake activation optional in `.envrc` ([#114](https://github.com/doitintl/terraform-provider-doit/pull/114))
- Added `validate-docs` step to CI workflow ([#107](https://github.com/doitintl/terraform-provider-doit/pull/107))
- Updated report field descriptions from upstream API spec ([#96](https://github.com/doitintl/terraform-provider-doit/pull/96))
- Bumped dependencies: `cloudflare/circl` v1.6.3, `google.golang.org/grpc` v1.79.3 ([#99](https://github.com/doitintl/terraform-provider-doit/pull/99), [#123](https://github.com/doitintl/terraform-provider-doit/pull/123))

## v1.1.0 (2026-02-24)

### FEATURES

- **resource/doit_report**: Added `secondary_time_range` support for comparative reports, including custom date ranges ([#87](https://github.com/doitintl/terraform-provider-doit/pull/87))
- **data-source/doit_commitment**: New data source to get a single commitment by ID ([#89](https://github.com/doitintl/terraform-provider-doit/pull/89))
- **data-source/doit_commitments**: New data source to list commitments with filtering ([#89](https://github.com/doitintl/terraform-provider-doit/pull/89))
- **data-source/doit_platforms**: New data source to list available cloud platforms ([#91](https://github.com/doitintl/terraform-provider-doit/pull/91))
- **data-source/doit_products**: New data source to list available cloud products ([#91](https://github.com/doitintl/terraform-provider-doit/pull/91))

### BUG FIXES

- **data-sources**: Fixed auto-pagination to honor user-provided `page_token` instead of always starting from the beginning ([#90](https://github.com/doitintl/terraform-provider-doit/pull/90))
- **data-sources**: Replaced `types.ListNull` with empty lists for list attributes on data sources and added unknown input guards to all singular data sources ([#92](https://github.com/doitintl/terraform-provider-doit/pull/92))

### DOCUMENTATION

- **guide**: Added [Pagination Guide](docs/guides/pagination.md) explaining auto and manual pagination with examples
- **examples**: Added cross-resource composition examples for `doit_alert`, `doit_budget`, `doit_allocation`, and `doit_report` showing how to use `doit_products`, `doit_dimensions`, `doit_allocations`, and `doit_users` to dynamically populate scopes, filters, and collaborators
- **examples**: Added data source composition examples for `doit_cloud_incidents`, `doit_support_requests`, and `doit_anomalies` showing cross-referencing with `doit_platforms` and `doit_products`
- **examples**: Replaced all hardcoded email addresses with `data.doit_current_user.me.email`
- **examples**: Removed redundant inline pagination examples in favor of the centralized Pagination Guide

### INTERNAL

- **spec**: Synced upstream rename of `DimensionsExternalAPIList` to `DimensionsExternalAPIListResponse` ([#88](https://github.com/doitintl/terraform-provider-doit/pull/88))
- **test**: Skipped support requests pagination test pending API fix (CMP-38591) ([#94](https://github.com/doitintl/terraform-provider-doit/pull/94))

## v1.0.1 (2026-02-13)

### BUG FIXES

- **resource/doit_report**: Corrected `data_source` enum values from underscores to hyphens (`billing_datahub` → `billing-datahub`, `kubernetes_utilization` → `kubernetes-utilization`) and added `IsUnknown` guards to prevent sending empty strings to the API ([#82](https://github.com/doitintl/terraform-provider-doit/pull/82))
- **resource/doit_budget**: Fixed handling of `BudgetCreateUpdateRequestMetric` enum type after upstream spec changes ([#83](https://github.com/doitintl/terraform-provider-doit/pull/83))
- **data-source/doit_dimensions**: Updated dimensions data source to align with latest API spec ([#81](https://github.com/doitintl/terraform-provider-doit/pull/81))

### FEATURES

- Provider now sends a custom `User-Agent` header (`Terraform/{version} terraform-provider-doit/{version}`) following HashiCorp conventions. Also respects `TF_APPEND_USER_AGENT` for custom identifiers ([#79](https://github.com/doitintl/terraform-provider-doit/pull/79))

### DOCUMENTATION

- Added group allocation example with `unallocated_costs` attribute ([#85](https://github.com/doitintl/terraform-provider-doit/pull/85))
- Clarified possible values for the `metric` field in the `budget` resource documentation ([#85](https://github.com/doitintl/terraform-provider-doit/pull/85))

### INTERNAL

- **ci**: Pre-install Terraform CLI via `hashicorp/setup-terraform` to prevent 502 download flakes during tests ([#80](https://github.com/doitintl/terraform-provider-doit/pull/80))
- **build**: Ignore Windows ARM builds and update archive format syntax in goreleaser config ([#78](https://github.com/doitintl/terraform-provider-doit/pull/78))
- **test**: Added acceptance test verifying report creation without `data_source` attribute ([#84](https://github.com/doitintl/terraform-provider-doit/pull/84))

## v1.0.0 (2026-02-10)

This is a major release with breaking changes. Please see the [v1.0.0 Upgrade Guide](docs/guides/version_1_upgrade.md) for migration instructions.

### BREAKING CHANGES

- **resource/doit_allocation_group**: Resource has been removed. Use `doit_allocation` with the `rules` attribute instead.
- **resource/doit_attribution**: Resource has been removed. Use Allocations instead (via DoiT Console or `doit_allocation` resource).
- **resource/doit_attribution_group**: Resource has been removed. Use Allocations instead.
- **resource/doit_allocation**: The `description` attribute is now required.
- **resource/doit_report**: The `mode` attribute is now required in filter configurations.

### DEPRECATIONS

- **resource/doit_budget**: The `scope` attribute is deprecated. Use `scopes` instead.
- **resource/doit_budget**: The `last_updated` attribute has been removed. Use `update_time` instead.
- **resource/doit_report**: The `config.metric` attribute is deprecated. Use `config.metrics` instead.
- **resource/doit_alert**: The `config.attributions` attribute is deprecated. Use `config.scopes` instead.

### NEW RESOURCES

- **resource/doit_alert**: Manage cost/usage alerts with threshold notifications
- **resource/doit_annotation**: Create custom notes on cost data for contextual information
- **resource/doit_label**: Create labels to categorize annotations

### NEW DATA SOURCES

- **data-source/doit_account_team**: Get account team information
- **data-source/doit_alert**: Get a single alert by ID
- **data-source/doit_alerts**: List alerts with filtering
- **data-source/doit_allocation**: Get a single allocation by ID
- **data-source/doit_allocations**: List allocations with filtering
- **data-source/doit_annotation**: Get a single annotation by ID
- **data-source/doit_annotations**: List annotations with filtering
- **data-source/doit_anomalies**: List cost anomalies with filtering
- **data-source/doit_anomaly**: Get a single anomaly by ID
- **data-source/doit_assets**: List cloud assets with filtering
- **data-source/doit_budget**: Get a single budget by ID
- **data-source/doit_budgets**: List budgets with filtering
- **data-source/doit_cloud_incident**: Get a single cloud incident by ID
- **data-source/doit_cloud_incidents**: List cloud incidents with filtering
- **data-source/doit_current_user**: Get current authenticated user information
- **data-source/doit_dimensions**: List available dimensions for reports
- **data-source/doit_invoice**: Get a single invoice by ID
- **data-source/doit_invoices**: List invoices with filtering
- **data-source/doit_label**: Get a single label by ID
- **data-source/doit_labels**: List labels with filtering
- **data-source/doit_report**: Get a single report by ID
- **data-source/doit_reports**: List reports with filtering
- **data-source/doit_roles**: List available roles
- **data-source/doit_support_requests**: List support requests
- **data-source/doit_users**: List users with filtering

### FEATURES

- **resource/doit_allocation**: New `rules` attribute for creating allocation groups within a single resource
- **resource/doit_allocation**: New `unallocated_costs` attribute for group-type allocations
- **resource/doit_budget**: New `scopes` attribute with flexible filtering options (type, mode, values)
- **resource/doit_budget**: New `seasonal_amounts` attribute for varying budget amounts per period
- **resource/doit_report**: New `config.metrics` attribute supporting up to 4 metrics per report
- **resource/doit_report**: New `config.custom_time_range` attribute for custom time range queries
- **resource/doit_alert**: New `config.scopes` attribute with flexible filtering options

### ENHANCEMENTS

- **resource/doit_allocation**: New computed attributes: `allocation_type`, `create_time`, `update_time`
- **resource/doit_budget**: New computed attributes: `create_time`, `update_time`, `current_utilization`, `forecasted_utilization`
- **resource/doit_budget**: Alert thresholds now include computed `forecasted_date` and `triggered` fields
- Provider now uses generated OpenAPI client for improved API compatibility
- Improved error handling with automatic retry on rate limits and transient errors
- OAuth2 token validation for API authentication
- Automatic state migration for `doit_budget` resources from v0 to v1 schema

### BUG FIXES

- Various schema validation improvements
- Fixed state inconsistencies after apply operations
- Empty list validation for `doit_budget.alerts`, `doit_allocation.rules`, and `doit_report.config.metrics`

## v0.26.0 (2025-12-04)

## What's Changed

- Branding and styling updates by @spark2ignite in https://github.com/doitintl/terraform-provider-doit/pull/15
- Cleanup by @hanneshayashi in https://github.com/doitintl/terraform-provider-doit/pull/27
- Bump golang.org/x/crypto from 0.41.0 to 0.45.0 by @dependabot[bot] in https://github.com/doitintl/terraform-provider-doit/pull/32
- feat: Add deprecation warnings to the allocation group resource schem… by @hanneshayashi in https://github.com/doitintl/terraform-provider-doit/pull/40
- add deprecation messages to attribution resources by @hanneshayashi in https://github.com/doitintl/terraform-provider-doit/pull/25
- Budget start period validation by @hanneshayashi in https://github.com/doitintl/terraform-provider-doit/pull/47
- More docs updates by @hanneshayashi in https://github.com/doitintl/terraform-provider-doit/pull/44
- Update doit provider version to 0.26.0 in documentation and examples. by @hanneshayashi in https://github.com/doitintl/terraform-provider-doit/pull/49

## New Contributors

- @spark2ignite made their first contribution in https://github.com/doitintl/terraform-provider-doit/pull/15

**Full Changelog**: https://github.com/doitintl/terraform-provider-doit/compare/v0.25.0...v0.26.0

## v0.25.0 (2025-09-10)

## What's Changed

- Support Allocations and Allocation Groups, using code generation from the DoiT OAS by @hanneshayashi in https://github.com/doitintl/terraform-provider-doit/pull/12
- Allocations and Allocation Groups user QoL and refactoring, added test suites for both state and plan lifecycles for all resources: by @oboukili in https://github.com/doitintl/terraform-provider-doit/pull/14

## New Contributors

- @hanneshayashi made their first contribution in https://github.com/doitintl/terraform-provider-doit/pull/12
- @oboukili made their first contribution in https://github.com/doitintl/terraform-provider-doit/pull/13

**Full Changelog**: https://github.com/doitintl/terraform-provider-doit/compare/v0.24.0...v0.25.0

## v0.24.0 (2025-03-11)

### Commits

- Modified DoiT API auth endpoint 8e4010d

## v0.23.0 (2024-09-25)

### Commits

- Add latest version docs 9dac675

## v0.22.0 (2024-09-25)

### Commits

- Updated .goreleaser.yml b547147
- made customer_context optional 4c52381

## v0.20.0 (2024-05-21)

### Commits

- Add retry in 502,503 and 520 ba62018

## v0.19.0 (2024-05-10)

### Commits

- define RecipientsSlackChannels outside the cycle so it is updated when is empty 69dc4a8
- Spelling/grammar for README.md bf4d1dd

## v0.18.0 (2024-04-02)

### Commits

- fix documentation version and add clarification about proof of concept be77b3d

## v0.17.0 (2024-02-27)

### Commits

- fixes #6 by removing the arguments forecasted_date and triggered from the alert, fixes #4 by adding a budget example" d5e7421

## v0.16.0 (2024-02-27)

### Commits

- fixes #7; if a resource is not found the terraform read signal remove the resource from the state f4e1d27

## v0.15.0 (2024-02-07)

### Commits

- Fixing bugs to validate empty response and remove "/" to avoid redirect request 72fd38b
- Add budgets 462e554

## v0.14.0 (2024-01-29)

### Commits

- add plan modifier to avoid replacement when there is an update 2c5ec41
- Bump github.com/cloudflare/circl from 1.3.3 to 1.3.7 c6f09e1
- Bump golang.org/x/crypto from 0.14.0 to 0.17.0 ccdd75e

## v0.13.0 (2024-01-25)

### Commits

- Update terraform plugin references to work with terraform 1.6.x fbc405b

## v0.12.0 (2024-01-19)

### Commits

- Adding properties sort_groups and sort_dimensions 92e6df5

## v0.11.0 (2024-01-05)

### Commits

- fixing the rate 35ee031

## v0.10.0 (2024-01-04)

### Commits

- add retry in 429 errors 77895dd

## v0.9.0 (2024-01-04)

### Commits

- add limit rate to the doit API http client a5aae75

## v0.8.0 (2024-01-03)

### Commits

- update documetation and leave optional values for targets in splits 18ffbd7

## v0.7.0 (2024-01-03)

### Commits

- Documentation with requiered and default values a2b0750
- adding default values for reports 85059f6

## v0.6.0 (2024-01-03)

### Commits

- add group limit to read and update f0e135d

## v0.5.0 (2023-12-05)

### Commits

- Add default values and send empty array when list are not provided 52e946c

## v0.4.0 (2023-11-30)

### Commits

- calling terraform provider doit instead of doit-console 05948d1
- updating documentation 811bb1f
- fix spelling error and update docs cf94a26
- fix spelling error and update docs 3d9870e
- adding new version 94c7427
- fixing issues 4,5,7,8,9,10,11 03dc849
- Fix docs bug with provider name including "provider-name" d1b1a37
- add report resource e69b12b
- Generating new documentation for attribution an attribution groups f0876ec
- adding new documentation 0dc31f4
- modify the provieder name and address for public repository bce6a0f
- Bump google.golang.org/grpc from 1.57.0 to 1.57.1 9dbcaf4
- Adding github action workflow cdaa443
- Bump golang.org/x/net from 0.13.0 to 0.17.0 32816cb
- saving the status in terraform 242fdd9
- fix attribution group update errors and update documentation c3f8971
- Add attribution group 5bbbdb0
- Adding an Attribution Group Resource 7269141
- add terraform example d4b7709
- first commit 4a78b4a
