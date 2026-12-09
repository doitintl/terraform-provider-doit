package provider

import (
	"context"
	"fmt"

	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*cloudconnectV2AwsRequirementsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*cloudconnectV2AwsRequirementsDataSource)(nil)
)

// NewCloudconnectV2AwsRequirementsDataSource creates the data source for the
// AWS Cloud Connect requirements (onboarding API v2).
func NewCloudconnectV2AwsRequirementsDataSource() datasource.DataSource {
	return &cloudconnectV2AwsRequirementsDataSource{}
}

type (
	cloudconnectV2AwsRequirementsDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	// cloudconnectV2AwsRequirementsDataSourceModel adds the inputs of the
	// request body, which the generator leaves out, to the generated model.
	cloudconnectV2AwsRequirementsDataSourceModel struct {
		ds.CloudconnectV2AwsRequirementsModel
		FeatureIds      types.Set      `tfsdk:"feature_ids"`
		FeatureInputs   types.Object   `tfsdk:"feature_inputs"`
		DiscoveryInputs types.Object   `tfsdk:"discovery_inputs"`
		Timeouts        timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *cloudconnectV2AwsRequirementsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_aws_requirements"
}

func (d *cloudconnectV2AwsRequirementsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := ds.CloudconnectV2AwsRequirementsDataSourceSchema(ctx)

	s.Description = "Resolves what an AWS account or organization needs for DoiT Cloud Connect (onboarding API v2): " +
		"the IAM role name and external ID, the trust policy, the inline, AWS-managed and customer-managed policies, " +
		"auxiliary roles and OIDC providers of the selected features, and the deployment artifacts. " +
		"Use the output to build the IAM role for doit_cloudconnect_v2_aws_account, " +
		"or deploy DoiT's Terraform module (git::https://github.com/doitintl/terraform-aws-doit-cloudconnect.git, returned as the terraform artifact) instead. " +
		"The read has no side effects."
	s.MarkdownDescription = "Resolves what an AWS account or organization needs for DoiT Cloud Connect (onboarding API v2): " +
		"the IAM role name and external ID, the trust policy, the inline, AWS-managed and customer-managed policies, " +
		"auxiliary roles and OIDC providers of the selected features, and the deployment artifacts. The read has no side effects.\n\n" +
		"Use the output to build the IAM role that `doit_cloudconnect_v2_aws_account` connects, " +
		"or deploy DoiT's Terraform module (`git::https://github.com/doitintl/terraform-aws-doit-cloudconnect.git`, " +
		"returned as the `terraform` entry of `artifacts`) instead.\n\n" +
		"~> Pin `policy_version` in configurations that build IAM resources from this data source. " +
		"Without it the latest policy snapshot is used, and a new snapshot that adds permissions changes the policies on the next plan."

	// Inputs of the request body. The generator builds the schema from the
	// response, where the echoed inputs are Computed.
	s.Attributes["scope_kind"] = schema.StringAttribute{
		Required: true,
		Description: "Scope to resolve the requirements for: `aws_account` or `aws_organization` (an AWS Organizations root or OU). " +
			"The provider has no resource for organization connections yet.",
		MarkdownDescription: "Scope to resolve the requirements for: `aws_account` or `aws_organization` (an AWS Organizations root or OU). " +
			"The provider has no resource for organization connections yet.",
	}
	s.Attributes["account_id"] = cloudconnectV2AwsRequirementsEchoedInput(
		"12-digit ID of the AWS account, for `scope_kind = \"aws_account\"`. " +
			"Omit it to discover the catalog, or for an account that does not exist yet.")
	s.Attributes["management_account_id"] = cloudconnectV2AwsRequirementsEchoedInput(
		"12-digit ID of the AWS Organizations management account, for `scope_kind = \"aws_organization\"`. " +
			"Omit it to discover the catalog.")
	s.Attributes["target_id"] = cloudconnectV2AwsRequirementsEchoedInput(
		"AWS Organizations root ID (`r-...`) or OU ID (`ou-...`), for `scope_kind = \"aws_organization\"`. " +
			"May be omitted when updating an existing organization stack, or to discover the catalog.")
	s.Attributes["policy_version"] = cloudconnectV2AwsRequirementsEchoedInput(
		"Policy snapshot version (`YYYY-MM-DD`) to resolve the IAM policies against. " +
			"When omitted, the latest snapshot is used and this attribute shows its version. " +
			"Pin it in configurations that build IAM resources from this data source, so that a new snapshot does not change the policies. " +
			"An unknown version fails with the list of supported versions.")
	s.Attributes["feature_ids"] = schema.SetAttribute{
		ElementType: types.StringType,
		Optional:    true,
		Description: "Cloud Connect features to resolve, such as `core` or `real-time-data`. " +
			"Omit it, or set it to `[]`, to list every feature of the catalog in `features`; the policy lists are then empty and `trust_policy_document` is null.",
		MarkdownDescription: "Cloud Connect features to resolve, such as `core` or `real-time-data`. " +
			"Omit it, or set it to `[]`, to list every feature of the catalog in `features`; the policy lists are then empty and `trust_policy_document` is null.",
	}
	s.Attributes["feature_inputs"] = schema.SingleNestedAttribute{
		Optional:            true,
		Description:         "Inputs of the features that need them, as in doit_cloudconnect_v2_aws_account.",
		MarkdownDescription: "Inputs of the features that need them, as in `doit_cloudconnect_v2_aws_account`.",
		Attributes: map[string]schema.Attribute{
			"real_time_data": schema.SingleNestedAttribute{
				Optional: true,
				Description: "Inputs of the `real-time-data` feature: the S3 bucket that receives the account's CloudTrail logs. " +
					"Without them the feature's `status` is `inputs_required`.",
				MarkdownDescription: "Inputs of the `real-time-data` feature: the S3 bucket that receives the account's CloudTrail logs. " +
					"Without them the feature's `status` is `inputs_required`.",
				Attributes: map[string]schema.Attribute{
					"bucket_name": schema.StringAttribute{
						Required:            true,
						Description:         "Name of the S3 bucket that receives the CloudTrail logs.",
						MarkdownDescription: "Name of the S3 bucket that receives the CloudTrail logs.",
					},
					"bucket_region": schema.StringAttribute{
						Required:            true,
						Description:         "AWS region of the S3 bucket.",
						MarkdownDescription: "AWS region of the S3 bucket.",
					},
				},
			},
		},
	}
	s.Attributes["discovery_inputs"] = schema.SingleNestedAttribute{
		Optional: true,
		Description: "Hints for discovery with `scope_kind = \"aws_account\"` before the account exists. " +
			"Organization scopes take `management_account_id` instead; the API rejects these hints for them.",
		MarkdownDescription: "Hints for discovery with `scope_kind = \"aws_account\"` before the account exists. " +
			"Organization scopes take `management_account_id` instead; the API rejects these hints for them.",
		Attributes: map[string]schema.Attribute{
			"management_account_id": schema.StringAttribute{
				Required:            true,
				Description:         "12-digit ID of the AWS Organizations management account the new account will belong to.",
				MarkdownDescription: "12-digit ID of the AWS Organizations management account the new account will belong to.",
			},
		},
	}

	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"catalog_version": "Version of the Cloud Connect feature catalog the requirements were resolved against.",
		"policies": "Customer-managed IAM policies for the primary role, split to stay within AWS's 6,144-byte policy limit. " +
			"Each `name` is a short, stable suffix such as `core` or `real-time-data`; name the policy `<identity.role_name>-<name>`. " +
			"Empty when no features are selected.",
		"trust_policy_document": "Assume-role trust policy of the primary role, as a compact JSON string that can be used as `assume_role_policy` as it is. " +
			"Null when no features are selected.",
		"variant": "How the account relates to AWS Organizations: `standalone`, `organization_member` or `management_account`. " +
			"Null when it is not known, for example for an account not associated with the customer.",
		"follow_ups": "Steps DoiT or the customer runs after the role is deployed, such as the S3 bucket notification of `real-time-data`.",
		"features": "Evaluation of each selected feature, or of every feature of the catalog when `feature_ids` is omitted: " +
			"its `status` (`available`, `not_entitled` or `inputs_required`), the inputs it needs and the IAM permissions it uses.",
		"artifacts": "Reference deployment artifacts for the resolved requirements: a CloudFormation template and, for an account, " +
			"DoiT's Terraform module (`kind = \"terraform\"`, with the module address in `source`). " +
			"`requirements_satisfied` is false while the preconditions are blocked, a selected feature lacks its inputs, or no features are selected.",
		"identity": "The IAM role to create (`role_name`) and the external ID and principals its trust policy names. " +
			"`role_name` is null on discovery calls and for an account the customer does not have.",
	})

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	rejectNullDataSourceCollectionElements(s.Attributes)
	resp.Schema = s
}

// cloudconnectV2AwsRequirementsEchoedInput is an input that the response
// echoes: Optional+Computed, so an omitted input shows the API's value.
func cloudconnectV2AwsRequirementsEchoedInput(description string) schema.StringAttribute {
	return schema.StringAttribute{
		Optional:            true,
		Computed:            true,
		Description:         description,
		MarkdownDescription: description,
	}
}

func (d *cloudconnectV2AwsRequirementsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *cloudconnectV2AwsRequirementsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data cloudconnectV2AwsRequirementsDataSourceModel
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

	// A configuration that is not fully known (a feature_ids element or a
	// bucket name from another resource) cannot be sent yet.
	if !req.Config.Raw.IsFullyKnown() {
		setCloudconnectV2AwsRequirementsUnknown(ctx, &data)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	body, diags := data.toCloudconnectV2AwsRequirementsRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := d.client.ResolveAwsCloudConnectRequirementsWithResponse(ctx, &modelsv2.ResolveAwsCloudConnectRequirementsParams{}, body)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading AWS Cloud Connect Requirements",
			apiErrorDetail("Could not resolve the AWS Cloud Connect requirements", err),
		)
		return
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading AWS Cloud Connect Requirements",
			fmt.Sprintf("Could not resolve the AWS Cloud Connect requirements, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	resp.Diagnostics.Append(mapCloudconnectV2AwsRequirementsToModel(ctx, apiResp.JSON200, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
