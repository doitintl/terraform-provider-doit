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
		"(onboarding API v2): the IAM role to create, the external ID and trust policy of the role, " +
		"and the customer managed policies to attach to it, scoped to account_id and s3_bucket. " +
		"Create the role and policies from the output with the aws provider, then the Data Export writing to s3_bucket, then the billing account. " +
		"The output is the same for the same inputs, and the read has no side effects."
	s.MarkdownDescription = "Resolves what DoiT needs in an AWS management (payer) account to onboard its billing without the CloudFormation stack " +
		"(onboarding API v2): the IAM role to create, the external ID and trust policy of the role, " +
		"and the customer managed policies to attach to it, scoped to `account_id` and `s3_bucket`. " +
		"The output is the same for the same inputs, and the read has no side effects.\n\n" +
		"Create the role and policies from the output with the `aws` provider (`aws_iam_role`, `aws_iam_policy`, `aws_iam_role_policy_attachment`), " +
		"then the Data Export (or legacy Cost and Usage Report) writing to `s3_bucket`, then the billing account."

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
		"external_id": "External ID that the trust policy of the role requires: the DoiT customer ID.",
		"trust_policy_document": "Assume-role trust policy of the role, as a compact JSON string that can be used as `assume_role_policy` as it is. " +
			"It names DoiT's principals and requires `external_id`.",
		"policies": "Permission policies to create as customer managed policies and attach to the role. " +
			"Each `name` is the exact policy name, not a suffix.",
		"prerequisites": "Steps to take in AWS before creating the billing account with the role already in place.",
	})
	setBillingV2AwsRequirementsPolicyDescriptions(s.Attributes)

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
		"description": "Description of the policy.",
		"document":    "Policy document, as a compact JSON string that can be used as the `policy` of `aws_iam_policy` as it is.",
	})
	attributes["policies"] = policies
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
