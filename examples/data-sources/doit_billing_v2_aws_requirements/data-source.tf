# Resolve the IAM role DoiT needs in an AWS management (payer) account to
# onboard its billing, and create it with the aws provider. The bucket is the
# one the account's Data Export writes to; it does not need to exist yet.
# doit_billing_v2_aws_account shows the whole onboarding, including the bucket
# and the Data Export that `export` describes.
data "doit_billing_v2_aws_requirements" "this" {
  account_id = "123456789012"
  s3_bucket  = "example-cur-bucket"
}

resource "aws_iam_role" "doit_billing" {
  name               = data.doit_billing_v2_aws_requirements.this.role_name
  path               = data.doit_billing_v2_aws_requirements.this.role_path
  description        = data.doit_billing_v2_aws_requirements.this.role_description
  assume_role_policy = data.doit_billing_v2_aws_requirements.this.trust_policy_document
}

# Each name is the exact policy name DoiT expects.
resource "aws_iam_policy" "doit_billing" {
  for_each = { for p in data.doit_billing_v2_aws_requirements.this.policies : p.name => p }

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

# The columns to select in the Data Export query. They include
# export.data_export.required_columns, the minimum DoiT needs to find the export.
output "recommended_columns" {
  value = data.doit_billing_v2_aws_requirements.this.export.data_export.recommended_columns
}

output "prerequisites" {
  value = data.doit_billing_v2_aws_requirements.this.prerequisites
}
