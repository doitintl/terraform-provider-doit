package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_assets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*assetsDataSource)(nil)

func NewAssetsDataSource() datasource.DataSource {
	return &assetsDataSource{}
}

type assetsDataSource struct {
	client *models.ClientWithResponses
}

type assetsDataSourceModel struct {
	datasource_assets.AssetsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *assetsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_assets"
}

func (d *assetsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_assets.AssetsDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *assetsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *assetsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data assetsDataSourceModel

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

	// The results are not yet known. page_token is one of them in every mode:
	// a read replaces it with the next page's token, or null. The inputs stay
	// as configured.
	if !req.Config.Raw.IsFullyKnown() {
		data.Assets = types.ListUnknown(datasource_assets.AssetsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	// Build query parameters
	params := &models.IdOfAssetsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountPage,
		func(pageToken *string) ([]models.AssetItem, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.IdOfAssetsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Assets",
					fmt.Sprintf("Unable to read assets: %v", err),
				)
				return nil, nil, nil, false
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Assets",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			var items []models.AssetItem
			if result.Assets != nil {
				items = *result.Assets
			}
			return items, result.PageToken, result.RowCount, true
		},
	)
	if !ok {
		return
	}
	allAssets := res.items
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	// Map assets list
	if len(allAssets) > 0 {
		assetVals := make([]datasource_assets.AssetsValue, 0, len(allAssets))
		for _, asset := range allAssets {
			supportVal := datasource_assets.NewSupportValueNull()
			if asset.Support != nil {
				var d diag.Diagnostics
				supportVal, d = datasource_assets.NewSupportValue(datasource_assets.SupportValue{}.AttributeTypes(ctx), assetSupportAttrs(asset.Support))
				resp.Diagnostics.Append(d...)
			}
			assetVal, diags := datasource_assets.NewAssetsValue(
				datasource_assets.AssetsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"id":          types.StringPointerValue(asset.Id),
					"name":        types.StringPointerValue(asset.Name),
					"type":        types.StringPointerValue(asset.Type),
					"url":         types.StringPointerValue(asset.Url),
					"quantity":    types.Int64PointerValue(asset.Quantity),
					"create_time": types.Int64PointerValue(asset.CreateTime),
					"support":     supportVal,
				},
			)
			resp.Diagnostics.Append(diags...)
			assetVals = append(assetVals, assetVal)
		}

		assetList, diags := types.ListValueFrom(ctx, datasource_assets.AssetsValue{}.Type(ctx), assetVals)
		resp.Diagnostics.Append(diags...)
		data.Assets = assetList
	} else {
		emptyList, diags := types.ListValueFrom(ctx, datasource_assets.AssetsValue{}.Type(ctx), []datasource_assets.AssetsValue{})
		resp.Diagnostics.Append(diags...)
		data.Assets = emptyList
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
