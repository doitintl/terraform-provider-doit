# Onboard an AWS management (payer) account for DoiT billing. The IAM role, its
# policy, the bucket's encryption and policy, and the Data Export settings come
# from doit_billing_v2_aws_requirements; the Data Export writes the Cost and
# Usage Report (CUR 2.0) to the bucket that DoiT reads.
locals {
  account_id = "123456789012"
  bucket     = "example-cur-bucket"

  requirements = data.doit_billing_v2_aws_requirements.this
  data_export  = local.requirements.export.data_export

  # The columns of DoiT's standard CUR 2.0 export. data_export.required_columns
  # is only the minimum DoiT needs to find the export: without the others, its
  # reports lack resource IDs, reservation and Savings Plans amortization and
  # public on-demand costs. The capacity_reservation_* and line_item_iam_principal
  # columns exist only with INCLUDE_CAPACITY_RESERVATION_DATA and
  # INCLUDE_IAM_PRINCIPAL_DATA set to "TRUE", as data_export.table_configurations
  # recommends.
  standard_columns = [
    "bill_bill_type",
    "bill_billing_entity",
    "bill_billing_period_end_date",
    "bill_billing_period_start_date",
    "bill_invoice_id",
    "bill_invoicing_entity",
    "bill_payer_account_id",
    "bill_payer_account_name",
    "capacity_reservation_capacity_reservation_arn",
    "capacity_reservation_capacity_reservation_status",
    "capacity_reservation_capacity_reservation_type",
    "cost_category",
    "discount",
    "discount_bundled_discount",
    "discount_total_discount",
    "identity_line_item_id",
    "identity_time_interval",
    "line_item_availability_zone",
    "line_item_blended_cost",
    "line_item_blended_rate",
    "line_item_currency_code",
    "line_item_iam_principal",
    "line_item_legal_entity",
    "line_item_line_item_description",
    "line_item_line_item_type",
    "line_item_net_unblended_cost",
    "line_item_net_unblended_rate",
    "line_item_normalization_factor",
    "line_item_normalized_usage_amount",
    "line_item_operation",
    "line_item_product_code",
    "line_item_resource_id",
    "line_item_tax_type",
    "line_item_unblended_cost",
    "line_item_unblended_rate",
    "line_item_usage_account_id",
    "line_item_usage_account_name",
    "line_item_usage_amount",
    "line_item_usage_end_date",
    "line_item_usage_start_date",
    "line_item_usage_type",
    "line_item_user_identifier",
    "pricing_currency",
    "pricing_lease_contract_length",
    "pricing_offering_class",
    "pricing_public_on_demand_cost",
    "pricing_public_on_demand_rate",
    "pricing_purchase_option",
    "pricing_rate_code",
    "pricing_rate_id",
    "pricing_term",
    "pricing_unit",
    "product",
    "product_comment",
    "product_fee_code",
    "product_fee_description",
    "product_from_location",
    "product_from_location_type",
    "product_from_region_code",
    "product_instance_family",
    "product_instance_type",
    "product_instancesku",
    "product_location",
    "product_location_type",
    "product_operation",
    "product_pricing_unit",
    "product_product_family",
    "product_region_code",
    "product_servicecode",
    "product_sku",
    "product_to_location",
    "product_to_location_type",
    "product_to_region_code",
    "product_usagetype",
    "reservation_amortized_upfront_cost_for_usage",
    "reservation_amortized_upfront_fee_for_billing_period",
    "reservation_availability_zone",
    "reservation_effective_cost",
    "reservation_end_time",
    "reservation_modification_status",
    "reservation_net_amortized_upfront_cost_for_usage",
    "reservation_net_amortized_upfront_fee_for_billing_period",
    "reservation_net_effective_cost",
    "reservation_net_recurring_fee_for_usage",
    "reservation_net_unused_amortized_upfront_fee_for_billing_period",
    "reservation_net_unused_recurring_fee",
    "reservation_net_upfront_value",
    "reservation_normalized_units_per_reservation",
    "reservation_number_of_reservations",
    "reservation_recurring_fee_for_usage",
    "reservation_reservation_a_r_n",
    "reservation_start_time",
    "reservation_subscription_id",
    "reservation_total_reserved_normalized_units",
    "reservation_total_reserved_units",
    "reservation_units_per_reservation",
    "reservation_unused_amortized_upfront_fee_for_billing_period",
    "reservation_unused_normalized_unit_quantity",
    "reservation_unused_quantity",
    "reservation_unused_recurring_fee",
    "reservation_upfront_value",
    "resource_tags",
    "savings_plan_amortized_upfront_commitment_for_billing_period",
    "savings_plan_end_time",
    "savings_plan_instance_type_family",
    "savings_plan_net_amortized_upfront_commitment_for_billing_period",
    "savings_plan_net_recurring_commitment_for_billing_period",
    "savings_plan_net_savings_plan_effective_cost",
    "savings_plan_offering_type",
    "savings_plan_payment_option",
    "savings_plan_purchase_term",
    "savings_plan_recurring_commitment_for_billing_period",
    "savings_plan_region",
    "savings_plan_savings_plan_a_r_n",
    "savings_plan_savings_plan_effective_cost",
    "savings_plan_savings_plan_rate",
    "savings_plan_start_time",
    "savings_plan_total_commitment_to_date",
    "savings_plan_used_commitment",
    "tags",
  ]
}

data "doit_billing_v2_aws_requirements" "this" {
  account_id = local.account_id
  s3_bucket  = local.bucket
}

resource "aws_iam_role" "doit_billing" {
  name               = local.requirements.role_name
  path               = local.requirements.role_path
  description        = local.requirements.role_description
  assume_role_policy = local.requirements.trust_policy_document
}

resource "aws_iam_policy" "doit_billing" {
  for_each = { for p in local.requirements.policies : p.name => p }

  name        = each.value.name
  path        = each.value.path
  description = each.value.description
  policy      = each.value.document
}

resource "aws_iam_role_policy_attachment" "doit_billing" {
  for_each = aws_iam_policy.doit_billing

  role       = aws_iam_role.doit_billing.name
  policy_arn = each.value.arn
}

resource "aws_s3_bucket" "billing" {
  bucket = local.bucket
}

# SSE-S3, not a customer managed KMS key.
resource "aws_s3_bucket_server_side_encryption_configuration" "billing" {
  bucket = aws_s3_bucket.billing.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = local.requirements.export.s3encryption
    }
  }
}

# Lets AWS Data Exports write to the bucket. The bucket is new, so the policy is
# used as it is; for a bucket that already has a policy, merge its Statement
# into that policy instead.
resource "aws_s3_bucket_policy" "billing" {
  bucket = aws_s3_bucket.billing.id
  policy = local.data_export.s3bucket_policy_document
}

resource "aws_bcmdataexports_export" "billing" {
  export {
    name = "doit-billing"
    data_query {
      query_statement = "SELECT ${join(", ", distinct(concat(local.data_export.required_columns, local.standard_columns)))} FROM ${local.data_export.table}"
      # The table's configuration keys, with the values DoiT recommends on top.
      table_configurations = {
        (local.data_export.table) = merge({
          INCLUDE_RESOURCES                     = "TRUE"
          INCLUDE_SPLIT_COST_ALLOCATION_DATA    = "FALSE"
          INCLUDE_CAPACITY_RESERVATION_DATA     = "FALSE"
          INCLUDE_IAM_PRINCIPAL_DATA            = "FALSE"
          INCLUDE_MANUAL_DISCOUNT_COMPATIBILITY = "FALSE"
          INCLUDE_STANDARDIZED_COST_AND_RATE    = "FALSE"
          TIME_GRANULARITY                      = "HOURLY"
          BILLING_VIEW_ARN                      = "arn:aws:billing::${local.account_id}:billingview/primary"
        }, local.data_export.table_configurations)
      }
    }
    destination_configurations {
      s3_destination {
        s3_bucket = aws_s3_bucket.billing.id
        s3_prefix = "doit"
        s3_region = aws_s3_bucket.billing.bucket_region
        s3_output_configurations {
          output_type = local.data_export.output_type
          format      = local.data_export.recommended_format.format
          compression = local.data_export.recommended_format.compression
          overwrite   = local.data_export.overwrite
        }
      }
    }
    refresh_cadence {
      frequency = local.data_export.refresh_cadence
    }
  }
  depends_on = [
    aws_s3_bucket_policy.billing,
    aws_s3_bucket_server_side_encryption_configuration.billing,
  ]
}

# DoiT assumes the role, finds the export and activates billing during the
# create. Destroying it deletes the account's DoiT assets and billing
# connection; the AWS resources above stay.
resource "doit_billing_v2_aws_account" "this" {
  account_id        = local.account_id
  s3bucket          = aws_s3_bucket.billing.id
  export_name       = aws_bcmdataexports_export.billing.export[0].name
  ready_to_activate = true

  depends_on = [aws_iam_role_policy_attachment.doit_billing]

  lifecycle {
    prevent_destroy = true
  }
}
