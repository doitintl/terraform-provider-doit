package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_allocations"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*allocationsDataSource)(nil)

func NewAllocationsDataSource() datasource.DataSource {
	return &allocationsDataSource{}
}

type allocationsDataSource struct {
	client *models.ClientWithResponses
}

type allocationsDataSourceModel struct {
	datasource_allocations.AllocationsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *allocationsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_allocations"
}

func (d *allocationsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_allocations.AllocationsDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *allocationsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *allocationsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data allocationsDataSourceModel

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
		data.Allocations = types.ListUnknown(datasource_allocations.AllocationsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	// Build query parameters
	params := &models.ListAllocationsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.NameContains.IsNull() {
		params.NameContains = new(data.NameContains.ValueString())
	}
	if !data.SortBy.IsNull() {
		params.SortBy = new(models.ListAllocationsParamsSortBy(data.SortBy.ValueString()))
	}
	if !data.SortOrder.IsNull() {
		params.SortOrder = new(models.ListAllocationsParamsSortOrder(data.SortOrder.ValueString()))
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountPage,
		func(pageToken *string) ([]models.AllocationListItem, *string, *int, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListAllocationsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Allocations",
					fmt.Sprintf("Unable to read allocations: %v", err),
				)
				return nil, nil, nil, false
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Allocations",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			var items []models.AllocationListItem
			if result.Allocations != nil {
				items = *result.Allocations
			}
			return items, result.PageToken, result.RowCount, true
		},
	)
	if !ok {
		return
	}
	allAllocations := res.items
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	// Map allocations list
	if len(allAllocations) > 0 {
		allocationVals := make([]datasource_allocations.AllocationsValue, 0, len(allAllocations))
		for _, alloc := range allAllocations {
			// Handle optional AllocationType enum
			var allocTypeVal types.String
			if alloc.AllocationType != nil {
				allocTypeVal = types.StringValue(string(*alloc.AllocationType))
			} else {
				allocTypeVal = types.StringNull()
			}

			allocVal, diags := datasource_allocations.NewAllocationsValue(
				datasource_allocations.AllocationsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"id":                types.StringPointerValue(alloc.Id),
					"name":              types.StringPointerValue(alloc.Name),
					"description":       types.StringPointerValue(alloc.Description),
					"folder_id":         types.StringPointerValue(alloc.FolderId),
					"owner":             types.StringPointerValue(alloc.Owner),
					"type":              types.StringPointerValue(alloc.Type),
					"allocation_type":   allocTypeVal,
					"anomaly_detection": types.BoolPointerValue(alloc.AnomalyDetection),
					"create_time":       types.Int64PointerValue(alloc.CreateTime),
					"update_time":       types.Int64PointerValue(alloc.UpdateTime),
					"url_ui":            types.StringPointerValue(alloc.UrlUI),
				},
			)
			resp.Diagnostics.Append(diags...)
			allocationVals = append(allocationVals, allocVal)
		}

		allocationList, diags := types.ListValueFrom(ctx, datasource_allocations.AllocationsValue{}.Type(ctx), allocationVals)
		resp.Diagnostics.Append(diags...)
		data.Allocations = allocationList
	} else {
		emptyList, diags := types.ListValueFrom(ctx, datasource_allocations.AllocationsValue{}.Type(ctx), []datasource_allocations.AllocationsValue{})
		resp.Diagnostics.Append(diags...)
		data.Allocations = emptyList
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
