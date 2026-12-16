package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_aws_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*cloudconnectAwsAccountDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*cloudconnectAwsAccountDataSource)(nil)
)

func NewCloudconnectAwsAccountDataSource() datasource.DataSource {
	return &cloudconnectAwsAccountDataSource{}
}

type (
	cloudconnectAwsAccountDataSource struct {
		client *models.ClientWithResponses
	}
	cloudconnectAwsAccountDataSourceModel struct {
		datasource_cloudconnect_aws_account.CloudconnectAwsAccountModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *cloudconnectAwsAccountDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_aws_account"
}

func (d *cloudconnectAwsAccountDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_cloudconnect_aws_account.CloudconnectAwsAccountDataSourceSchema(ctx)

	s.MarkdownDescription = "Retrieve a CloudConnect AWS account by its AWS account ID."
	s.Description = "Retrieve a CloudConnect AWS account by its AWS account ID."

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *cloudconnectAwsAccountDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *cloudconnectAwsAccountDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data cloudconnectAwsAccountDataSourceModel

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

	if data.AccountId.IsUnknown() {
		data.RoleArn = types.StringUnknown()
		data.EnabledFeatures = types.ListUnknown(types.StringType)
		data.S3bucket = types.StringUnknown()
		data.S3bucketRegion = types.StringUnknown()
		data.SupportedFeatures = types.ListUnknown(datasource_cloudconnect_aws_account.SupportedFeaturesValue{}.Type(ctx))
		data.TimeLinked = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	accountResp, err := d.client.GetAwsAccountWithResponse(ctx, data.AccountId.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading CloudConnect AWS Account",
			"Could not read CloudConnect AWS account ID "+data.AccountId.ValueString()+": "+err.Error(),
		)
		return
	}

	if accountResp.StatusCode() != 200 || accountResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading CloudConnect AWS Account",
			fmt.Sprintf("Could not read CloudConnect AWS account ID %s, status: %d, body: %s",
				data.AccountId.ValueString(), accountResp.StatusCode(), string(accountResp.Body)),
		)
		return
	}

	tv, diags := cloudconnectAwsAccountTerraformValue(ctx, accountResp.JSON200, cloudconnectAwsAccountAttrTypes(ctx))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_cloudconnect_aws_account.CloudconnectAwsAccountDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.CloudconnectAwsAccountModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
