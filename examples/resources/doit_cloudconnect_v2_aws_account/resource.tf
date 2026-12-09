locals {
  account_id  = "123456789012"
  feature_ids = ["core"]
}

# The IAM role DoiT assumes must exist before the account is connected.
# Build it from the Cloud Connect requirements of the selected features: the
# trust policy with your organization's external ID, and the inline,
# AWS-managed and customer-managed policies. Pin policy_version so that a new
# policy snapshot does not change the role on the next plan.
#
# Features with auxiliary_roles or oidc_providers in the requirements need
# those as well. DoiT's Terraform module
# (git::https://github.com/doitintl/terraform-aws-doit-cloudconnect.git)
# creates all of it instead.
data "doit_cloudconnect_v2_aws_requirements" "this" {
  scope_kind     = "aws_account"
  account_id     = local.account_id
  feature_ids    = local.feature_ids
  policy_version = "2026-12-03"
}

locals {
  requirements = data.doit_cloudconnect_v2_aws_requirements.this
  role_name    = local.requirements.identity.role_name
}

resource "aws_iam_role" "doit" {
  name               = local.role_name
  assume_role_policy = local.requirements.trust_policy_document
}

resource "aws_iam_role_policy" "doit" {
  for_each = { for p in local.requirements.inline_policies : p.name => p.document }

  role   = aws_iam_role.doit.id
  name   = each.key
  policy = each.value
}

resource "aws_iam_policy" "doit" {
  for_each = { for p in local.requirements.policies : p.name => p }

  name        = "${local.role_name}-${each.key}"
  description = each.value.description
  policy      = each.value.document
}

resource "aws_iam_role_policy_attachment" "customer_managed" {
  for_each = aws_iam_policy.doit

  role       = aws_iam_role.doit.name
  policy_arn = each.value.arn
}

resource "aws_iam_role_policy_attachment" "aws_managed" {
  for_each = toset(local.requirements.managed_policy_arns)

  role       = aws_iam_role.doit.name
  policy_arn = each.value
}

# Connect the account once the role has its policies. A role created just
# before can take a moment to propagate in AWS; the provider retries while
# the API reports that.
resource "doit_cloudconnect_v2_aws_account" "this" {
  account_id  = local.account_id
  role_arn    = aws_iam_role.doit.arn
  feature_ids = local.feature_ids

  depends_on = [
    aws_iam_role_policy.doit,
    aws_iam_role_policy_attachment.customer_managed,
    aws_iam_role_policy_attachment.aws_managed,
  ]
}

# Real-time data needs the S3 bucket that receives the account's CloudTrail
# logs. Remove feature_inputs together with "real-time-data".
resource "doit_cloudconnect_v2_aws_account" "with_real_time_data" {
  account_id  = "210987654321"
  role_arn    = "arn:aws:iam::210987654321:role/doitintl_dci_cloudconnect"
  feature_ids = ["core", "real-time-data"]

  feature_inputs = {
    real_time_data = {
      bucket_name   = "my-cloudtrail-bucket"
      bucket_region = "us-east-1"
    }
  }
}
