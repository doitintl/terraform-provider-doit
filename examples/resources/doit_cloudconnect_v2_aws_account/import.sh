# Import by the connection id (not the account id): it embeds the IAM role id.
# A create of an account that is connected already fails with the id to use.
terraform import doit_cloudconnect_v2_aws_account.this amazon-web-services-AROAEXAMPLEROLEID
