terraform {
  required_providers {
    doit = {
      source  = "doitintl/doit"
      version = "~> 1.0"
    }
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

# The IAM role DoiT assumes, created in the same configuration. The external
# ID is your organization's: find it in the DoiT console (Cloud Connect) or in
# the identity.externalId of POST /onboarding/v2/cloud-connect/aws/requirements.
variable "doit_external_id" {
  type = string
}

resource "aws_iam_role" "doit" {
  name = "doitintl_dci_cloudconnect"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { AWS = "arn:aws:iam::068664126052:root" }
      Action    = "sts:AssumeRole"
      Condition = { StringEquals = { "sts:ExternalId" = var.doit_external_id } }
    }]
  })
}

# Attach the policies that Cloud Connect lists for the features you select
# (the requirements in the DoiT console or API). For "core" these include the
# managed policies below and an inline policy.
resource "aws_iam_role_policy_attachment" "doit" {
  for_each = toset([
    "arn:aws:iam::aws:policy/AWSBillingReadOnlyAccess",
    "arn:aws:iam::aws:policy/AWSSavingsPlansReadOnlyAccess",
    "arn:aws:iam::aws:policy/SecurityAudit",
  ])
  role       = aws_iam_role.doit.name
  policy_arn = each.value
}

# Connect the account. A role created in the same apply can take a moment to
# propagate in AWS; the provider retries while the API reports that.
resource "doit_cloudconnect_v2_aws_account" "this" {
  account_id  = "123456789012"
  role_arn    = aws_iam_role.doit.arn
  feature_ids = ["core"]

  depends_on = [aws_iam_role_policy_attachment.doit]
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
