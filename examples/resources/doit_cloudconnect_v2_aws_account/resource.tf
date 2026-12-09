# The IAM role DoiT assumes must exist before the account is connected. Set it
# up from the Cloud Connect requirements of the features you select (in the
# DoiT console, or POST /onboarding/v2/cloud-connect/aws/requirements): the
# trust policy with your organization's external ID, and the managed and
# inline policies the requirements list.
variable "doit_role_arn" {
  type        = string
  description = "ARN of the IAM role that DoiT assumes in the account."
}

# Connect the account. A role created just before can take a moment to
# propagate in AWS; the provider retries while the API reports that.
resource "doit_cloudconnect_v2_aws_account" "this" {
  account_id  = "123456789012"
  role_arn    = var.doit_role_arn
  feature_ids = ["core"]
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
