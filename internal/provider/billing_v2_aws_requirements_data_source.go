package provider

import (
	"context"
	"fmt"
	"regexp"

	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_aws_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*billingV2AwsRequirementsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*billingV2AwsRequirementsDataSource)(nil)
)

// The patterns of AwsBillingRequirementsRequest in the v2 spec.
var (
	billingV2AwsAccountIDPattern = regexp.MustCompile(`^[0-9]{12}$`)
	billingV2AwsS3BucketPattern  = regexp.MustCompile(`^[a-z0-9](?:\.?[a-z0-9-])*\.?[a-z0-9]$`)
)

// NewBillingV2AwsRequirementsDataSource creates the data source for the AWS
// billing onboarding requirements (onboarding API v2).
func NewBillingV2AwsRequirementsDataSource() datasource.DataSource {
	return &billingV2AwsRequirementsDataSource{}
}

type (
	billingV2AwsRequirementsDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	// billingV2AwsRequirementsDataSourceModel adds the inputs of the request
	// body, which the generator leaves out, to the generated model.
	billingV2AwsRequirementsDataSourceModel struct {
		ds.BillingV2AwsRequirementsModel
		AccountId types.String   `tfsdk:"account_id"`
		S3Bucket  types.String   `tfsdk:"s3_bucket"`
		Timeouts  timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *billingV2AwsRequirementsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_aws_requirements"
}

func (d *billingV2AwsRequirementsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := ds.BillingV2AwsRequirementsDataSourceSchema(ctx)

	s.Description = "Resolves what DoiT needs in an AWS management (payer) account to onboard its billing without the CloudFormation stack " +
		"(onboarding API v2): the IAM role to create with its path and description, the external ID and trust policy of the role, " +
		"the customer managed policies to attach to it, scoped to account_id and s3_bucket, " +
		"and the CUR 2.0 Data Export configuration, bucket encryption and bucket policy DoiT expects. " +
		"Create the role and policies from the output with the aws provider, then configure s3_bucket, then create the Data Export, then the billing account. " +
		"The output is the same for the same inputs, and the read has no side effects."
	s.MarkdownDescription = "Resolves what DoiT needs in an AWS management (payer) account to onboard its billing without the CloudFormation stack " +
		"(onboarding API v2): the IAM role to create with its path and description, the external ID and trust policy of the role, " +
		"the customer managed policies to attach to it, scoped to `account_id` and `s3_bucket`, " +
		"and the CUR 2.0 Data Export configuration, bucket encryption and bucket policy DoiT expects (`export`). " +
		"The output is the same for the same inputs, and the read has no side effects.\n\n" +
		"With the `aws` provider, in this order:\n\n" +
		"1. Create the role and policies (`aws_iam_role`, `aws_iam_policy`, `aws_iam_role_policy_attachment`).\n" +
		"2. Configure `s3_bucket` with SSE-S3 encryption (`aws_s3_bucket_server_side_encryption_configuration`) " +
		"and the bucket policy of `export.data_export` (`aws_s3_bucket_policy`).\n" +
		"3. Create the Data Export (`aws_bcmdataexports_export`) as `export.data_export` describes it, selecting `export.data_export.recommended_columns`.\n" +
		"4. Create the billing account (`doit_billing_v2_aws_account`).\n\n" +
		"`export` describes a CUR 2.0 Data Export only. An account can still use a legacy Cost and Usage Report (CUR 1.0), " +
		"but this data source does not describe one."

	// Inputs of the request body. The generator builds the schema from the
	// response, which does not echo them.
	s.Attributes["account_id"] = schema.StringAttribute{
		Required:            true,
		Description:         "12-digit ID of the AWS management (payer) account. It scopes the IAM resources of the policies.",
		MarkdownDescription: "12-digit ID of the AWS management (payer) account. It scopes the IAM resources of the policies.",
		Validators: []validator.String{
			stringvalidator.RegexMatches(billingV2AwsAccountIDPattern, "must be a 12-digit AWS account ID"),
		},
	}
	s.Attributes["s3_bucket"] = schema.StringAttribute{
		Required: true,
		Description: "Name of the S3 bucket the account's Data Export or Cost and Usage Report writes to. It scopes the S3 resources of the policies. " +
			"3 to 63 lowercase letters, numbers, dots and hyphens, starting and ending with a letter or number, with no two dots in a row. " +
			"The bucket does not need to exist yet.",
		MarkdownDescription: "Name of the S3 bucket the account's Data Export or Cost and Usage Report writes to. It scopes the S3 resources of the policies. " +
			"3 to 63 lowercase letters, numbers, dots and hyphens, starting and ending with a letter or number, with no two dots in a row. " +
			"The bucket does not need to exist yet.",
		Validators: []validator.String{
			stringvalidator.LengthBetween(3, 63),
			stringvalidator.RegexMatches(billingV2AwsS3BucketPattern,
				"must be 3 to 63 lowercase letters, numbers, dots and hyphens, starting and ending with a letter or number, with no two dots in a row"),
		},
	}

	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"role_path":        "IAM path to create the role at, the `path` of `aws_iam_role`.",
		"role_description": "Description to set on the role, the `description` of `aws_iam_role`.",
		"external_id":      "External ID that the trust policy of the role requires: the DoiT customer ID.",
		"trust_policy_document": "Assume-role trust policy of the role, as a compact JSON string that can be used as `assume_role_policy` as it is. " +
			"It names DoiT's principals and requires `external_id`.",
		"policies": "Permission policies to create as customer managed policies and attach to the role. " +
			"Each `name` is the exact policy name, not a suffix.",
		"export": "CUR 2.0 Data Export configuration DoiT recommends, and what the destination bucket needs: " +
			"its server-side encryption and a bucket policy that lets AWS Data Exports write to it.",
		"prerequisites": "Steps to take in AWS, in order, before creating the billing account.",
	})
	setBillingV2AwsRequirementsPolicyDescriptions(s.Attributes)
	setBillingV2AwsRequirementsExportDescriptions(s.Attributes)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	rejectNullDataSourceCollectionElements(s.Attributes)
	resp.Schema = s
}

// setBillingV2AwsRequirementsPolicyDescriptions replaces the descriptions of
// the policies' attributes. The generated ones come from the shared
// AwsIamPolicyDocument schema, written for Cloud Connect, where name is a
// suffix.
func setBillingV2AwsRequirementsPolicyDescriptions(attributes map[string]schema.Attribute) {
	policies, ok := attributes["policies"].(schema.ListNestedAttribute)
	if !ok {
		panic(fmt.Sprintf("billing_v2_aws_requirements: policies is %T, not a list nested attribute", attributes["policies"]))
	}
	setDataSourceAttributeDescriptions(policies.NestedObject.Attributes, map[string]string{
		"name":        "Exact name of the customer managed policy.",
		"path":        "IAM path to create the policy at, the `path` of `aws_iam_policy`.",
		"description": "Description of the policy.",
		"document":    "Policy document, as a compact JSON string that can be used as the `policy` of `aws_iam_policy` as it is.",
	})
	attributes["policies"] = policies
}

// setBillingV2AwsRequirementsExportDescriptions replaces the descriptions of
// export and the attributes below it with ones that name the arguments of
// the aws provider they go into.
func setBillingV2AwsRequirementsExportDescriptions(attributes map[string]schema.Attribute) {
	export, ok := attributes["export"].(schema.SingleNestedAttribute)
	if !ok {
		panic(fmt.Sprintf("billing_v2_aws_requirements: export is %T, not a single nested attribute", attributes["export"]))
	}
	dataExport, ok := export.Attributes["data_export"].(schema.SingleNestedAttribute)
	if !ok {
		panic(fmt.Sprintf("billing_v2_aws_requirements: export.data_export is %T, not a single nested attribute", export.Attributes["data_export"]))
	}
	recommended, ok := dataExport.Attributes["recommended_format"].(schema.SingleNestedAttribute)
	if !ok {
		panic(fmt.Sprintf("billing_v2_aws_requirements: export.data_export.recommended_format is %T, not a single nested attribute",
			dataExport.Attributes["recommended_format"]))
	}
	supported, ok := dataExport.Attributes["supported_formats"].(schema.ListNestedAttribute)
	if !ok {
		panic(fmt.Sprintf("billing_v2_aws_requirements: export.data_export.supported_formats is %T, not a list nested attribute",
			dataExport.Attributes["supported_formats"]))
	}

	formatDescriptions := map[string]string{
		"format":      "File format, the `format` of `s3_output_configurations` in `aws_bcmdataexports_export`.",
		"compression": "Compression that goes with `format`, the `compression` of `s3_output_configurations`.",
	}
	setDataSourceAttributeDescriptions(recommended.Attributes, formatDescriptions)
	setDataSourceAttributeDescriptions(supported.NestedObject.Attributes, formatDescriptions)
	dataExport.Attributes["recommended_format"] = recommended
	dataExport.Attributes["supported_formats"] = supported

	setDataSourceAttributeDescriptions(dataExport.Attributes, map[string]string{
		"table": "Source table of the export, the table to select from in the `query_statement` of `aws_bcmdataexports_export`.",
		"supported_formats": "File format and compression pairs DoiT can read. " +
			"DoiT finds the export only with one of these pairs.",
		"recommended_format": "File format and compression pair DoiT recommends.",
		"overwrite":          "Recommended `overwrite` of `s3_output_configurations`.",
		"output_type":        "Recommended `output_type` of `s3_output_configurations`.",
		"refresh_cadence":    "Recommended `frequency` of `refresh_cadence`.",
		"table_configurations": "Recommended table configuration of `table`, for `table_configurations` of `aws_bcmdataexports_export`. " +
			"It holds only the keys DoiT recommends a value for, not every key the table accepts.",
		"required_columns": "Columns the export's `SELECT` list must include, at least. " +
			"DoiT finds the export only when it includes all of them; more columns are allowed. " +
			"They are only the minimum: an export that selects no more than these lacks the resource IDs, " +
			"the amortized Reserved Instance and Savings Plans costs and the on-demand pricing in Cloud Analytics. Select `recommended_columns` instead.",
		"recommended_columns": "Columns to select in the `query_statement` of `aws_bcmdataexports_export`: DoiT's standard CUR 2.0 column set, sorted by name. " +
			"It includes every column of `required_columns`. " +
			"`line_item_resource_id`, the `capacity_reservation_*` columns and `line_item_iam_principal` exist only when " +
			"`INCLUDE_RESOURCES`, `INCLUDE_CAPACITY_RESERVATION_DATA` and `INCLUDE_IAM_PRINCIPAL_DATA` are `\"TRUE\"`, as `table_configurations` recommends. " +
			"The order does not matter to DoiT. When the list changes, updating the query of an export billing is already active with is safe: " +
			"DoiT reads each column beyond `required_columns` only when the export has it.",
		"s3bucket_policy_document": "Bucket policy that lets AWS Data Exports write to `s3_bucket`, as a compact JSON string, scoped to `account_id` and the bucket. " +
			"For a new bucket, use it as the `policy` of `aws_s3_bucket_policy` as it is. " +
			"For a bucket that already has a policy, merge its `Statement` into that policy rather than replacing it.",
	})
	export.Attributes["data_export"] = dataExport

	setDataSourceAttributeDescriptions(export.Attributes, map[string]string{
		"default_version": "Export version DoiT expects by default: `2.0`, a CUR 2.0 Data Export.",
		"s3encryption": "Server-side encryption `s3_bucket` must use, the `sse_algorithm` of `aws_s3_bucket_server_side_encryption_configuration`: " +
			"`AES256` (SSE-S3), not a customer managed KMS key.",
		"data_export": "Data Export (CUR 2.0) configuration for `aws_bcmdataexports_export`. " +
			"DoiT enforces only `supported_formats` and `required_columns`; the other values, `recommended_columns` among them, are recommendations.",
	})
	attributes["export"] = export
}

func (d *billingV2AwsRequirementsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *billingV2AwsRequirementsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data billingV2AwsRequirementsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, diags := data.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	// A configuration that is not fully known (a bucket name from a resource
	// created in the same apply) cannot be sent yet.
	if !req.Config.Raw.IsFullyKnown() {
		setBillingV2AwsRequirementsUnknown(ctx, &data)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// dryRun is never sent.
	body := modelsv2.AwsBillingRequirementsRequest{
		AccountId: data.AccountId.ValueString(),
		S3Bucket:  data.S3Bucket.ValueString(),
	}
	apiResp, err := d.client.ResolveAwsBillingRequirementsWithResponse(ctx, &modelsv2.ResolveAwsBillingRequirementsParams{}, body)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading AWS Billing Requirements",
			apiErrorDetail("Could not resolve the AWS billing onboarding requirements", err),
		)
		return
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading AWS Billing Requirements",
			fmt.Sprintf("Could not resolve the AWS billing onboarding requirements, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	resp.Diagnostics.Append(mapBillingV2AwsRequirementsToModel(ctx, apiResp.JSON200, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
