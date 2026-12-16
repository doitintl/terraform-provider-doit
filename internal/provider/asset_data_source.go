package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_asset"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*assetDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*assetDataSource)(nil)

func NewAssetDataSource() datasource.DataSource {
	return &assetDataSource{}
}

type assetDataSource struct {
	client *models.ClientWithResponses
}

type assetDataSourceModel struct {
	datasource_asset.AssetModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (ds *assetDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_asset"
}

func (ds *assetDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	ds.client = clients.v1
}

func (ds *assetDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_asset.AssetDataSourceSchema(ctx)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (ds *assetDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data assetDataSourceModel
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

	// If ID is unknown (depends on a resource not yet created), set all computed
	// attributes to unknown so consumers don't treat null as a real value during planning.
	if data.Id.IsUnknown() {
		data.Name = types.StringUnknown()
		data.Type = types.StringUnknown()
		data.Url = types.StringUnknown()
		data.Quantity = types.Int64Unknown()
		data.CreateTime = types.Int64Unknown()
		data.Properties = datasource_asset.NewPropertiesValueUnknown()
		data.Support = datasource_asset.NewSupportValueUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	id := data.Id.ValueString()
	assetResp, err := ds.client.GetAssetWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading asset", err.Error())
		return
	}
	if assetResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Asset not found", fmt.Sprintf("Asset with ID %s not found", id))
		return
	}
	if assetResp.StatusCode() != 200 || assetResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error reading asset",
			fmt.Sprintf("Unexpected status: %d, body: %s", assetResp.StatusCode(), string(assetResp.Body)),
		)
		return
	}

	tv, diags := assetTerraformValue(ctx, assetResp.JSON200, assetAttrTypes(ctx))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_asset.AssetDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.AssetModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
