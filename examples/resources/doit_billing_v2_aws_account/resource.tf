# Onboard an AWS management (payer) account for DoiT billing. The IAM role, its
# policy, the bucket's encryption and policy, and the Data Export settings come
# from doit_billing_v2_aws_requirements; the Data Export writes the Cost and
# Usage Report (CUR 2.0) to the bucket that DoiT reads.
locals {
  account_id = "123456789012"
  bucket     = "example-cur-bucket"

  requirements = data.doit_billing_v2_aws_requirements.this
  data_export  = local.requirements.export.data_export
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
      # DoiT's standard CUR 2.0 columns, which include required_columns. Some of
      # them exist only with the table configuration DoiT recommends, which
      # table_configurations below applies.
      query_statement = "SELECT ${join(", ", local.data_export.recommended_columns)} FROM ${local.data_export.table}"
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
