package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_dimensions"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*dimensionsDataSource)(nil)

func NewDimensionsDataSource() datasource.DataSource {
	return &dimensionsDataSource{}
}

type dimensionsDataSource struct {
	client *models.ClientWithResponses
}

type dimensionsDataSourceModel struct {
	datasource_dimensions.DimensionsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *dimensionsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dimensions"
}

func (d *dimensionsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_dimensions.DimensionsDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *dimensionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *dimensionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data dimensionsDataSourceModel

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
		data.Dimensions = types.ListUnknown(datasource_dimensions.DimensionsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	// Build query parameters from optional inputs
	params := &models.ListDimensionsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.SortBy.IsNull() {
		params.SortBy = new(models.ListDimensionsParamsSortBy(data.SortBy.ValueString()))
	}
	if !data.SortOrder.IsNull() {
		params.SortOrder = new(models.ListDimensionsParamsSortOrder(data.SortOrder.ValueString()))
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountPage,
		func(pageToken *string) ([]models.DimensionExternalAPIListItem, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListDimensionsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Dimensions",
					fmt.Sprintf("Unable to read dimensions: %v", err),
				)
				return nil, nil, nil, false
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Dimensions",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			var items []models.DimensionExternalAPIListItem
			if result.Dimensions != nil {
				items = *result.Dimensions
			}
			return items, result.PageToken, result.RowCount, true
		},
	)
	if !ok {
		return
	}
	allDimensions := res.items
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	// Map dimensions list
	if len(allDimensions) > 0 {
		dimVals := make([]datasource_dimensions.DimensionsValue, 0, len(allDimensions))
		for _, dim := range allDimensions {
			dimVal, diags := datasource_dimensions.NewDimensionsValue(
				datasource_dimensions.DimensionsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"id":    types.StringPointerValue(dim.Id),
					"label": types.StringPointerValue(dim.Label),
					"type":  types.StringPointerValue((*string)(dim.Type)),
				},
			)
			resp.Diagnostics.Append(diags...)
			dimVals = append(dimVals, dimVal)
		}

		dimsList, diags := types.ListValueFrom(ctx, datasource_dimensions.DimensionsValue{}.Type(ctx), dimVals)
		resp.Diagnostics.Append(diags...)
		data.Dimensions = dimsList
	} else {
		emptyList, diags := types.ListValueFrom(ctx, datasource_dimensions.DimensionsValue{}.Type(ctx), []datasource_dimensions.DimensionsValue{})
		resp.Diagnostics.Append(diags...)
		data.Dimensions = emptyList
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
