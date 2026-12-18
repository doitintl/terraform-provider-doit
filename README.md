# DoiT Cloud Intelligence Provider

[![Tests](https://github.com/doitintl/terraform-provider-doit/actions/workflows/tests.yml/badge.svg)](https://github.com/doitintl/terraform-provider-doit/actions/workflows/tests.yml)
[![Release](https://img.shields.io/github/v/release/doitintl/terraform-provider-doit)](https://github.com/doitintl/terraform-provider-doit/releases/latest)
[![Terraform Registry](https://img.shields.io/badge/terraform-registry-blueviolet?logo=terraform)](https://registry.terraform.io/providers/doitintl/doit/latest)
[![Go](https://img.shields.io/github/go-mod/go-version/doitintl/terraform-provider-doit)](https://go.dev/)
[![License](https://img.shields.io/github/license/doitintl/terraform-provider-doit)](LICENSE)

The DoiT Cloud Intelligence Terraform Provider lets you manage [DoiT Cloud Intelligence](https://www.doit.com/platform/) resources as code using the [DoiT API](https://developer.doit.com/reference). It covers FinOps workflows (budgets, allocations, alerts, reports), operational data (anomalies, incidents, commitments, assets), organizational resources (labels, annotations, DataHub datasets, notifications) and the onboarding of AWS, Azure and Google Cloud to Cloud Connect and DoiT billing.

> [!IMPORTANT]
> **Upgrading from v0.x?** Version 1.0.0 contains breaking changes. See the [v1.0.0 Upgrade Guide](docs/guides/version_1_upgrade.md) for migration instructions.

## Getting Started

### Prerequisites

- [Terraform](https://developer.hashicorp.com/terraform/downloads) >= 1.0
- A DoiT Cloud Intelligence account with an [API key](https://developer.doit.com/docs/start#api-keys)

### Authentication

The provider supports four configuration options, all of which can be set via environment variables:

| Attribute          | Environment Variable    | Required | Description                                                                                                                                                                                                 |
| ------------------ | ----------------------- | -------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `api_token`        | `DOIT_API_TOKEN`        | Yes      | Your DoiT API key                                                                                                                                                                                           |
| `host`             | `DOIT_HOST`             | No       | API host (defaults to `https://api.doit.com`)                                                                                                                                                               |
| `customer_context` | `DOIT_CUSTOMER_CONTEXT` | No\*     | Customer context (_required for DoiT employees only_)                                                                                                                                                       |
| `request_timeout`  | `DOIT_REQUEST_TIMEOUT`  | No       | Timeout per HTTP request, e.g. `150s`, `4m` (defaults to `150s`). Must be greater than `120s` — see the [Timeouts guide](https://registry.terraform.io/providers/doitintl/doit/latest/docs/guides/timeouts) |

### Provider Configuration

```terraform
terraform {
  required_providers {
    doit = {
      source  = "doitintl/doit"
      version = "~> 1.0"
    }
  }
}

provider "doit" {
  # Set DOIT_API_TOKEN in your environment before running terraform apply
}
```

Or configure explicitly:

```terraform
provider "doit" {
  api_token        = "your-api-key"
  customer_context = "your-customer-context" # DoiT employees only
}
```

## Available Resources

### Resources

| Resource                                      | Description                                                              |
| --------------------------------------------- | ------------------------------------------------------------------------ |
| `doit_active_theme`                           | Active console theme (singleton)                                         |
| `doit_alert`                                  | Cost/usage alerts with threshold notifications                           |
| `doit_allocation`                             | Cost allocation rules and groups, with cost splits                       |
| `doit_annotation`                             | Custom notes on cost data                                                |
| `doit_asset`                                  | Cloud assets (import-only; manage Google Workspace licenses)             |
| `doit_billing_v2_aws_account`                 | Onboard an AWS management (payer) account for DoiT billing               |
| `doit_billing_v2_azure_subscription`          | Connect an Azure subscription's Cost Management exports to DoiT billing  |
| `doit_billing_v2_gcp_account`                 | Connect a Google Cloud billing account and its BigQuery export to DoiT   |
| `doit_budget`                                 | Budget tracking with alerts and seasonal amounts                         |
| `doit_cloudconnect_aws_account`               | AWS CloudConnect account onboarding                                      |
| `doit_cloudconnect_v2_aws_account`            | Connect an AWS account to Cloud Connect (onboarding API v2)              |
| `doit_cloudconnect_v2_azure_management_group` | Connect an Azure management group to Cloud Connect (onboarding API v2)   |
| `doit_cloudconnect_v2_gcp_connection`         | Connect a Google Cloud organization, project or dataset to Cloud Connect |
| `doit_custom_metric`                          | Custom metrics: formulas over the metrics of single allocations          |
| `doit_custom_theme`                           | Custom console themes                                                    |
| `doit_customer`                               | Customer settings                                                        |
| `doit_customer_notification`                  | Organization-wide notification settings                                  |
| `doit_customer_subscription`                  | Scheduled delivery of dashboards, reports and commitments                |
| `doit_datahub_dataset`                        | DataHub dataset management                                               |
| `doit_datahub_warehouse_integration`          | Scheduled ingestion from BigQuery or Snowflake into DataHub              |
| `doit_folder`                                 | Cloud Analytics folders for organizing reports and allocations           |
| `doit_label`                                  | Labels for categorizing annotations                                      |
| `doit_label_assignments`                      | Assign labels to resources                                               |
| `doit_report`                                 | Cloud Analytics reports with filters, metrics, and grouping              |
| `doit_role`                                   | Custom roles and permissions                                             |
| `doit_service_account`                        | Service accounts for API access                                          |
| `doit_service_account_token`                  | API tokens for service accounts                                          |
| `doit_sharing`                                | Sharing permissions for reports, budgets, alerts, and allocations        |
| `doit_support_request_tags`                   | Support request tag management                                           |
| `doit_user`                                   | Invite and manage platform users                                         |
| `doit_user_notification`                      | Personal notification settings of a user                                 |

### Data Sources

<details>
<summary><strong>FinOps</strong> — budgets, allocations, alerts, reports</summary>

| Data Source                                  | Description                                           |
| -------------------------------------------- | ----------------------------------------------------- |
| `doit_alert` / `doit_alerts`                 | Get or list cost/usage alerts                         |
| `doit_alert_slack_channels`                  | List Slack channels for alert notifications           |
| `doit_allocation` / `doit_allocations`       | Get or list allocation rules                          |
| `doit_budget` / `doit_budgets`               | Get or list budgets                                   |
| `doit_budget_suggestions`                    | List AI-generated budget suggestions                  |
| `doit_custom_metric` / `doit_custom_metrics` | Get or list custom metrics                            |
| `doit_dimension` / `doit_dimensions`         | Get or list report dimensions                         |
| `doit_extended_metrics`                      | List extended metrics (global and DataHub)            |
| `doit_folder` / `doit_folders`               | Get or list Cloud Analytics folders                   |
| `doit_report` / `doit_reports`               | Get or list Cloud Analytics reports                   |
| `doit_report_query`                          | Run ad-hoc Cloud Analytics queries                    |
| `doit_report_result`                         | Get results from an existing report                   |
| `doit_sharing`                               | Get sharing permissions of a Cloud Analytics resource |
| `doit_widget` / `doit_widgets`               | Get or list Cloud Analytics widgets                   |

</details>

<details>
<summary><strong>Operations</strong> — anomalies, incidents, commitments, assets, invoices, recipes</summary>

| Data Source                                                        | Description                                   |
| ------------------------------------------------------------------ | --------------------------------------------- |
| `doit_anomaly_explanation`                                         | Explain a cost anomaly                        |
| `doit_anomaly` / `doit_anomalies`                                  | Get or list cost anomalies                    |
| `doit_asset` / `doit_assets`                                       | Get or list cloud assets                      |
| `doit_billing_explainer`                                           | Get an invoice cost breakdown                 |
| `doit_cloud_diagrams_activity_groups`                              | List activity groups for a diagram            |
| `doit_cloud_diagrams_cost_snapshot`                                | Get a diagram cost snapshot                   |
| `doit_cloud_diagrams_export`                                       | Export a cloud diagram                        |
| `doit_cloud_diagrams_node_activities`                              | List node activities for a diagram            |
| `doit_cloud_diagrams_relationships`                                | List relationships for a diagram              |
| `doit_cloud_diagrams_schemes`                                      | List available diagram color schemes          |
| `doit_cloud_diagrams_search`                                       | Search within a cloud diagram                 |
| `doit_cloud_diagrams_snapshot`                                     | Get a single diagram snapshot                 |
| `doit_cloud_diagrams_snapshots`                                    | List diagram snapshots                        |
| `doit_cloud_diagrams_stats`                                        | Get diagram statistics                        |
| `doit_cloud_diagrams_statussheet`                                  | Get diagram status sheet                      |
| `doit_cloud_diagrams`                                              | Search cloud infrastructure diagrams          |
| `doit_cloud_incident` / `doit_cloud_incidents`                     | Get or list cloud provider incidents          |
| `doit_commitment` / `doit_commitments`                             | Get or list commitments                       |
| `doit_composer_recipe_results`                                     | List the findings of a Composer recipe (beta) |
| `doit_composer_recipes`                                            | List Composer recipes (beta)                  |
| `doit_invoice_pdf`                                                 | Download the PDF of an invoice                |
| `doit_invoice` / `doit_invoices`                                   | Get or list invoices                          |
| `doit_ps4c_aws_organization` / `doit_ps4c_aws_organizations`       | Get or list PS4C AWS organizations            |
| `doit_ps4c_commitment_policy` / `doit_ps4c_commitment_policies`    | Get or list PS4C commitment policies          |
| `doit_ps4c_gcp_billing_account` / `doit_ps4c_gcp_billing_accounts` | Get or list PS4C GCP billing accounts         |
| `doit_ps4c_gcp_planned_purchases`                                  | List PS4C GCP planned purchases               |
| `doit_ps4c_gcp_recommendation` / `doit_ps4c_gcp_recommendations`   | Get or list PS4C GCP recommendations          |
| `doit_ps4c_gcp_resource_cuds`                                      | List PS4C GCP resource CUDs                   |
| `doit_ps4c_gcp_settings`                                           | Get PS4C GCP settings                         |
| `doit_ps4c_gcp_spend_cuds`                                         | List PS4C GCP spend-based CUDs                |
| `doit_service_quotas`                                              | List cloud service quota usage                |
| `doit_support_request_comments`                                    | List comments on a support request            |
| `doit_support_request` / `doit_support_requests`                   | Get or list support requests                  |

</details>

<details>
<summary><strong>Onboarding</strong> — Cloud Connect and billing for AWS, Azure and Google Cloud</summary>

| Data Source                                                                                    | Description                                                             |
| ---------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| `doit_billing_v2_aws_account` / `doit_billing_v2_aws_accounts`                                 | Get or list AWS billing onboardings                                     |
| `doit_billing_v2_aws_requirements`                                                             | Resolve the IAM role, policies and export AWS billing needs             |
| `doit_billing_v2_azure_requirements`                                                           | Resolve the storage account, delegation and exports Azure billing needs |
| `doit_billing_v2_azure_subscription` / `doit_billing_v2_azure_subscriptions`                   | Get or list Azure billing connections                                   |
| `doit_billing_v2_gcp_account`                                                                  | Get a Google Cloud billing account connection                           |
| `doit_billing_v2_gcp_requirements`                                                             | Resolve the service account and roles Google Cloud billing needs        |
| `doit_cloudconnect_aws_account`                                                                | Get an AWS CloudConnect account                                         |
| `doit_cloudconnect_supported_features`                                                         | Read AWS CloudConnect feature permissions                               |
| `doit_cloudconnect_v2_aws_account` / `doit_cloudconnect_v2_aws_accounts`                       | Get or list AWS Cloud Connect connections                               |
| `doit_cloudconnect_v2_aws_requirements`                                                        | Resolve the IAM role and policies of AWS Cloud Connect features         |
| `doit_cloudconnect_v2_azure_management_group` / `doit_cloudconnect_v2_azure_management_groups` | Get or list Azure Cloud Connect connections                             |
| `doit_cloudconnect_v2_azure_requirements`                                                      | Resolve the application and roles of Azure Cloud Connect features       |
| `doit_cloudconnect_v2_gcp_connection` / `doit_cloudconnect_v2_gcp_connections`                 | Get or list Google Cloud Cloud Connect connections                      |
| `doit_cloudconnect_v2_gcp_requirements`                                                        | Resolve the service account and permissions of Google Cloud features    |

</details>

<details>
<summary><strong>Organization</strong> — users, notifications, subscriptions, labels, annotations, datasets</summary>

| Data Source                                                  | Description                                    |
| ------------------------------------------------------------ | ---------------------------------------------- |
| `doit_account_team`                                          | Get account team information                   |
| `doit_active_theme`                                          | Get active console theme                       |
| `doit_annotation` / `doit_annotations`                       | Get or list annotations                        |
| `doit_ava`                                                   | Query the Ava AI assistant                     |
| `doit_current_user`                                          | Get current authenticated user                 |
| `doit_custom_theme` / `doit_custom_themes`                   | Get or list custom themes                      |
| `doit_customer_notification` / `doit_customer_notifications` | Get or list organization notification settings |
| `doit_customer_subscription` / `doit_customer_subscriptions` | Get or list organization subscriptions         |
| `doit_customer`                                              | Get customer settings                          |
| `doit_datahub_dataset` / `doit_datahub_datasets`             | Get or list DataHub datasets                   |
| `doit_datahub_warehouse_integration` / `doit_datahub_warehouse_integrations` | Get or list DataHub warehouse integrations |
| `doit_label_assignments`                                     | List label assignments                         |
| `doit_label` / `doit_labels`                                 | Get or list labels                             |
| `doit_organizations`                                         | List organizations                             |
| `doit_platforms`                                             | List available cloud platforms                 |
| `doit_products`                                              | List available cloud products                  |
| `doit_rbac_countries`                                        | List RBAC countries                            |
| `doit_role` / `doit_roles`                                   | Get or list roles                              |
| `doit_service_account_token` / `doit_service_account_tokens` | Get or list service account API tokens         |
| `doit_service_account` / `doit_service_accounts`             | Get or list service accounts                   |
| `doit_user_notification` / `doit_user_notifications`         | Get or list personal notification settings     |
| `doit_users`                                                 | List users                                     |

</details>

## Documentation

- **[Terraform Registry](https://registry.terraform.io/providers/doitintl/doit/latest/docs)** — Full schema documentation with examples
- **[Importing Guide](docs/guides/importing.md)** — Bring existing DoiT objects under Terraform management
- **[Pagination Guide](docs/guides/pagination.md)** — Auto and manual pagination for list data sources
- **[Timeouts Guide](docs/guides/timeouts.md)** — Operation and request timeouts
- **[v1.0.0 Upgrade Guide](docs/guides/version_1_upgrade.md)** — Migration instructions from v0.x
- **[Changelog](CHANGELOG.md)** — Release history
- **[DoiT API Reference](https://developer.doit.com/reference)** — Underlying API documentation

---

## Development

### Building the Provider

Requires [Go](https://golang.org/doc/install) >= 1.27.

```shell
git clone https://github.com/doitintl/terraform-provider-doit.git
cd terraform-provider-doit
go install
```

To generate or update documentation:

```shell
make docs
```

### Using Nix Flake (Optional)

If you have [Nix](https://nixos.org/download.html) with flakes enabled:

```shell
nix develop          # or: direnv allow (for automatic activation)
```

This provides Go, Terraform, and golangci-lint at the pinned versions. To skip flake activation with direnv, set `export DIRENV_SKIP_FLAKE=1` in your shell profile.

### Acceptance Tests

Acceptance tests create real resources in a DoiT account. Use the following make targets:

```shell
# Run all acceptance tests
make testacc

# Run specific tests
make testacc-run TEST=TestAccBudget
```

#### Required Environment Variables

Copy the example file and fill in your values:

```shell
cp .envrc.example .envrc.local
# Edit .envrc.local with your values
```

The `make testacc` targets automatically source `.envrc.local`. If you use [direnv](https://direnv.net/), you can also run `direnv allow` to load the variables into your interactive shell.

| Variable           | Description                                    |
| ------------------ | ---------------------------------------------- |
| `DOIT_API_TOKEN`   | Your DoiT API token                            |
| `DOIT_HOST`        | API host (e.g., `https://api.doit.com`)        |
| `TEST_USER`        | Email for test budget collaborators/recipients |
| `TEST_USER_2`      | Second user email for resource sharing tests   |
| `TEST_ATTRIBUTION` | Allocation rule ID for test budget scopes      |
| `TEST_PROJECT`     | Project ID for allocation rule tests           |
| `TEST_CUSTOMER_ID` | Customer ID for tests                          |

<details>
<summary>Optional variables (specific resource and data source tests are skipped if unset)</summary>

| Variable                                     | Description                                                                                         |
| -------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `TEST_SLACK_CHAN`                            | Slack channel ID for notification tests                                                             |
| `TEST_SLACK_WORKSPACE`                       | Slack workspace for notification tests                                                              |
| `TEST_SLACK_WORKSPACE_CHAN`                  | Slack workspace channel ID for notification tests                                                   |
| `TEST_ATTRIBUTION_GROUP`                     | Attribution group ID for report tests                                                               |
| `TEST_INVOICE_ID`                            | Invoice ID for invoice data source tests                                                            |
| `TEST_INVOICE_ID_CANCELED`                   | Canceled invoice ID (with PDF) for invoice data source tests                                        |
| `TEST_ANOMALY_ID`                            | Anomaly ID for anomaly data source tests                                                            |
| `TEST_CLOUD_INCIDENT_ID`                     | Cloud incident ID for cloud incident data source tests                                              |
| `TEST_COMMITMENT_ID`                         | Commitment ID for commitment data source tests                                                      |
| `TEST_DASHBOARD_ID`                          | Dashboard ID for customer subscription tests (copy from the console URL)                            |
| `TEST_BILLING_PROFILE_ID`                    | Billing profile ID for user notification tests (copy from the console URL)                          |
| `TEST_ASSET_ID`                              | Asset ID for asset data source tests (G Suite)                                                      |
| `TEST_ASSET_ID_AWS`                          | AWS asset ID for asset data source tests                                                            |
| `TEST_ASSET_ID_GCP`                          | Google Cloud asset ID for asset data source tests                                                   |
| `TEST_CLOUD_DIAGRAM_RESOURCE`                | Cloud resource ID for cloud diagrams data source tests                                              |
| `TEST_INVITE_EMAIL`                          | Email address for user invite resource tests                                                        |
| `TEST_AWS_ACCOUNT_ID`                        | AWS account ID for CloudConnect resource tests                                                      |
| `TEST_AWS_ROLE_ARN`                          | IAM role ARN for CloudConnect resource tests                                                        |
| `TEST_AWS_S3_BUCKET`                         | S3 bucket name for CloudConnect resource tests                                                      |
| `TEST_AWS_S3_BUCKET_REGION`                  | S3 bucket region for CloudConnect resource tests                                                    |
| `TEST_BILLING_EXPLAINER_INVOICE_MONTH`       | Invoice month and year for the billing explainer data source                                        |
| `TEST_DATAHUB_DATASET`                       | DataHub dataset name for report query alias tests                                                   |
| `TEST_DATAHUB_BIGQUERY_PROJECT_ID`           | Project of an existing BigQuery Cloud Connect connection with the `datahub-bigquery` feature        |
| `TEST_DATAHUB_BIGQUERY_DATASET_ID`           | Source dataset of that connection for the DataHub warehouse integration tests                       |
| `TEST_GCP_PROJECT_ID`                        | Google Cloud project for Cloud Connect v2 connection tests                                          |
| `TEST_GCP_PROJECT_SERVICE_ACCOUNT_EMAIL`     | Service account in `TEST_GCP_PROJECT_ID` with the core features' permissions (see `.envrc.example`) |
| `TEST_GCP_PROJECT_SERVICE_ACCOUNT_UNIQUE_ID` | Unique ID of that service account                                                                   |
| `TEST_GCP_ORGANIZATION_ID`                   | Organization ID for organization-scope connection tests (BigQuery FinOps)                           |
| `TEST_GCP_ORG_SERVICE_ACCOUNT_EMAIL`         | Service account with the core and bigquery-finops permissions on the organization                   |
| `TEST_GCP_ORG_SERVICE_ACCOUNT_UNIQUE_ID`     | Unique ID of that service account                                                                   |
| `TEST_GCP_DATASET_ID`                        | BigQuery dataset for dataset-scope connection tests                                                 |
| `TEST_GCP_DATASET_SERVICE_ACCOUNT_EMAIL`     | Service account with the ps4commitments-cud-export permissions on the dataset                       |
| `TEST_GCP_DATASET_SERVICE_ACCOUNT_UNIQUE_ID` | Unique ID of that service account                                                                   |
| `TEST_AZURE_TENANT_ID`                       | Azure tenant for the `doit_cloudconnect_v2_azure_requirements` tests                                |
| `TEST_AZURE_MANAGEMENT_GROUP_ID`             | Azure management group for the `doit_cloudconnect_v2_azure_requirements` tests                      |

</details>

> [!IMPORTANT]
> **DoiT employees only:** You must also set `DOIT_CUSTOMER_CONTEXT` to the same value as `TEST_CUSTOMER_ID`.

> [!WARNING]
> Acceptance tests create real resources and may incur costs.

#### Onboarding acceptance tests

The onboarding tests (`TestAccOnboarding<Aws|Gcp|Azure>...`) use a different DoiT tenant, a direct customer, and some run long, so `make testacc` skips them. Run them with:

```shell
make testacc-onboarding                 # all clouds
make testacc-onboarding CLOUD=aws       # or gcp, azure
```

Put the onboarding tenant's credentials in `.envrc.onboarding` (see the end of `.envrc.example`). This target ignores the `DOIT_API_TOKEN` and `DOIT_HOST` of `.envrc.local` and your shell, and clears their `TEST_AWS_*`, `TEST_AZURE_*` and `TEST_GCP_*` variables. In CI the [Onboarding Acceptance Tests](.github/workflows/onboarding-acceptance.yml) workflow runs a cloud's tests when its onboarding code changes, weekly, and on demand (**Actions** > **Onboarding Acceptance Tests** > **Run workflow**). Its credentials are in the `billing-onboarding` GitHub environment (`ONBOARDING_API_TOKEN` secret, `ONBOARDING_GCP_API_TOKEN` secret for the GCP tests, which run in another tenant, `ONBOARDING_HOST` variable, and the variables of each cloud: `TEST_AWS_BILLING_*`, `TEST_GCP_BILLING_*`, `ONBOARDING_AZURE_*`). A pull request from a fork gets no secrets, so the workflow fails at once with an explanation; a maintainer runs the tests by pushing the branch to this repository, after reading its code, and opening a pull request from there.
