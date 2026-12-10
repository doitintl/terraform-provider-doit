package provider

import (
	"context"
	"fmt"
	"maps"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_account"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ datasource.DataSource              = (*cloudconnectV2AwsAccountDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*cloudconnectV2AwsAccountDataSource)(nil)
)

// NewCloudconnectV2AwsAccountDataSource creates the Cloud Connect v2 AWS
// account data source.
func NewCloudconnectV2AwsAccountDataSource() datasource.DataSource {
	return &cloudconnectV2AwsAccountDataSource{}
}

type (
	cloudconnectV2AwsAccountDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	cloudconnectV2AwsAccountDataSourceModel struct {
		datasource_cloudconnect_v2_aws_account.CloudconnectV2AwsAccountModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

// cloudconnectV2AwsAccountDataSourceDescriptions replace the spec's text for
// the attributes of a connection where it describes the API rather than what
// the attribute holds. doit_cloudconnect_v2_aws_accounts uses them for its
// items.
var cloudconnectV2AwsAccountDataSourceDescriptions = map[string]string{
	"etag": "Current ETag of the connection. It changes with every change to the connection's configuration; " +
		"background health checks and verification runs do not change it.",
	"binding_id": "Key of the account's binding, `binding_aws_account_<account_id>`. " +
		"Entries of `follow_ups` and `feature_verification.checks` refer to the binding by this key.",
	"baseline_checks": "Result of the checks the API ran when the account was registered. " +
		"It describes the registration, not the connection's current health; see `health` and `feature_verification` for that.",
	"catalog_version": "Version of the Cloud Connect feature catalog that the API recorded when the connection was last created " +
		"or changed. Unset for connections not changed since before the v2 API.",
	"follow_ups": "Follow-up steps that changes to the connection started, such as the S3 bucket notification of `real-time-data`, " +
		"including those of earlier changes.",
	"health": "Cached health of the connection per feature, including features that are no longer selected. " +
		"This replaces `supported_features` of `doit_cloudconnect_aws_account`.",
}

func (d *cloudconnectV2AwsAccountDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_aws_account"
}

func (d *cloudconnectV2AwsAccountDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *cloudconnectV2AwsAccountDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_cloudconnect_v2_aws_account.CloudconnectV2AwsAccountDataSourceSchema(ctx)

	s.Description = "Reads an AWS account connection of DoiT Cloud Connect (onboarding API v2) by its id. " +
		"The id embeds the IAM role id; to find the connection of an AWS account, use doit_cloudconnect_v2_aws_accounts " +
		"with filter = \"accountId:<account_id>\". It is the same connection that doit_cloudconnect_aws_account reads."
	s.MarkdownDescription = "Reads an AWS account connection of DoiT Cloud Connect (onboarding API v2) by its `id`.\n\n" +
		"The `id` embeds the IAM role id. To find the connection of an AWS account, use `doit_cloudconnect_v2_aws_accounts` " +
		"with `filter = \"accountId:<account_id>\"`. It is the same connection that `doit_cloudconnect_aws_account` reads."

	descriptions := map[string]string{
		"id": "Id of the connection, as returned by `doit_cloudconnect_v2_aws_account` (the resource) or `doit_cloudconnect_v2_aws_accounts`.",
	}
	maps.Copy(descriptions, cloudconnectV2AwsAccountDataSourceDescriptions)
	setDataSourceAttributeDescriptions(s.Attributes, descriptions)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *cloudconnectV2AwsAccountDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data cloudconnectV2AwsAccountDataSourceModel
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

	// Everything the read takes from the API is not yet known; id stays as
	// configured.
	if !req.Config.Raw.IsFullyKnown() {
		setCloudconnectV2AwsAccountDataSourceUnknown(ctx, &data.CloudconnectV2AwsAccountModel)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	id := data.Id.ValueString()
	getResp, err := d.client.GetAwsCloudConnectAccountWithResponse(ctx, id, &modelsv2.GetAwsCloudConnectAccountParams{})
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Cloud Connect AWS Account",
			apiErrorDetail("Could not read AWS account connection "+id, err))
		return
	}
	if getResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Cloud Connect AWS Account Not Found",
			fmt.Sprintf("No AWS account connection with id %q exists for this customer, status: %d, body: %s\n"+
				"The id embeds the IAM role id. To find the connection of an AWS account, use doit_cloudconnect_v2_aws_accounts "+
				"with filter = \"accountId:<account_id>\".",
				id, getResp.StatusCode(), string(getResp.Body)))
		return
	}
	if getResp.StatusCode() != 200 || getResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Reading Cloud Connect AWS Account",
			fmt.Sprintf("Could not read AWS account connection %s, status: %d, body: %s", id, getResp.StatusCode(), string(getResp.Body)))
		return
	}

	resp.Diagnostics.Append(mapCloudconnectV2AwsAccountToDataSourceModel(ctx, getResp.JSON200, &data.CloudconnectV2AwsAccountModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapCloudconnectV2AwsAccountToDataSourceModel maps a connection with the
// resource's mapper and converts the result into the data source's types.
func mapCloudconnectV2AwsAccountToDataSourceModel(ctx context.Context, apiResp *modelsv2.AwsCloudConnectAccount, data *datasource_cloudconnect_v2_aws_account.CloudconnectV2AwsAccountModel) diag.Diagnostics {
	tv, diags := cloudconnectV2AwsAccountTerraformValue(ctx, apiResp, cloudconnectV2AwsAccountAttrTypes(ctx))
	if diags.HasError() {
		return diags
	}
	obj, d := convertGeneratedValue[basetypes.ObjectValue](ctx, tv, cloudconnectV2AwsAccountDataSourceObjectType(ctx))
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}
	diags.Append(obj.As(ctx, data, basetypes.ObjectAsOptions{})...)
	return diags
}

// cloudconnectV2AwsAccountDataSourceObjectType is the object type of the data
// source's generated schema (without timeouts).
func cloudconnectV2AwsAccountDataSourceObjectType(ctx context.Context) basetypes.ObjectType {
	s := datasource_cloudconnect_v2_aws_account.CloudconnectV2AwsAccountDataSourceSchema(ctx)
	attrTypes := make(map[string]attr.Type, len(s.Attributes))
	for name, a := range s.Attributes {
		attrTypes[name] = a.GetType()
	}
	return basetypes.ObjectType{AttrTypes: attrTypes}
}

// setCloudconnectV2AwsAccountDataSourceUnknown marks every attribute that a
// read takes from the API unknown. id, the input, is left as configured.
func setCloudconnectV2AwsAccountDataSourceUnknown(ctx context.Context, data *datasource_cloudconnect_v2_aws_account.CloudconnectV2AwsAccountModel) {
	data.AccountId = types.StringUnknown()
	data.BaselineChecks = datasource_cloudconnect_v2_aws_account.NewBaselineChecksValueUnknown()
	data.BindingId = types.StringUnknown()
	data.CatalogVersion = types.StringUnknown()
	data.ClientUserAgent = types.StringUnknown()
	data.DeploymentTargetId = types.StringUnknown()
	data.Etag = types.StringUnknown()
	data.FeatureIds = types.SetUnknown(types.StringType)
	data.FeatureInputs = datasource_cloudconnect_v2_aws_account.NewFeatureInputsValueUnknown()
	data.FeatureVerification = datasource_cloudconnect_v2_aws_account.NewFeatureVerificationValueUnknown()
	data.FollowUps = types.ListUnknown(datasource_cloudconnect_v2_aws_account.FollowUpsValue{}.Type(ctx))
	data.Health = datasource_cloudconnect_v2_aws_account.NewHealthValueUnknown()
	data.RegisteredVia = types.StringUnknown()
	data.Registration = datasource_cloudconnect_v2_aws_account.NewRegistrationValueUnknown()
	data.Revision = types.StringUnknown()
	data.RoleArn = types.StringUnknown()
	data.RoleId = types.StringUnknown()
	data.StackName = types.StringUnknown()
}
