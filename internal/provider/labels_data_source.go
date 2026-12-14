package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_labels"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*labelsDataSource)(nil)

func NewLabelsDataSource() datasource.DataSource {
	return &labelsDataSource{}
}

type labelsDataSource struct {
	client *models.ClientWithResponses
}

type labelsDataSourceModel struct {
	datasource_labels.LabelsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *labelsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_labels"
}

func (d *labelsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_labels.LabelsDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *labelsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *labelsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data labelsDataSourceModel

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
		data.Labels = types.ListUnknown(datasource_labels.LabelsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	// Build query parameters
	params := &models.ListLabelsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.NameContains.IsNull() {
		params.NameContains = new(data.NameContains.ValueString())
	}
	if !data.SortBy.IsNull() {
		params.SortBy = new(models.ListLabelsParamsSortBy(data.SortBy.ValueString()))
	}
	if !data.SortOrder.IsNull() {
		params.SortOrder = new(models.ListLabelsParamsSortOrder(data.SortOrder.ValueString()))
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountPage,
		func(pageToken *string) ([]models.LabelListItem, *string, *int, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListLabelsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Labels",
					fmt.Sprintf("Unable to read labels: %v", err),
				)
				return nil, nil, nil, false
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Labels",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			var items []models.LabelListItem
			if result.Labels != nil {
				items = *result.Labels
			}
			return items, result.PageToken, result.RowCount, true
		},
	)
	if !ok {
		return
	}
	allLabels := res.items
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	// Map labels list
	if len(allLabels) > 0 {
		labelVals := make([]datasource_labels.LabelsValue, 0, len(allLabels))
		for _, label := range allLabels {
			// Handle optional Type enum
			var typeVal types.String
			if label.Type != nil {
				typeVal = types.StringValue(string(*label.Type))
			} else {
				typeVal = types.StringNull()
			}

			// Handle time.Time to string conversion
			var createTimeVal, updateTimeVal types.String
			if label.CreateTime != nil {
				createTimeVal = types.StringValue(label.CreateTime.Format("2006-01-02T15:04:05Z07:00"))
			} else {
				createTimeVal = types.StringNull()
			}
			if label.UpdateTime != nil {
				updateTimeVal = types.StringValue(label.UpdateTime.Format("2006-01-02T15:04:05Z07:00"))
			} else {
				updateTimeVal = types.StringNull()
			}

			labelVal, diags := datasource_labels.NewLabelsValue(
				datasource_labels.LabelsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"id":          types.StringValue(label.Id),
					"name":        types.StringValue(label.Name),
					"color":       types.StringValue(string(label.Color)),
					"type":        typeVal,
					"create_time": createTimeVal,
					"update_time": updateTimeVal,
				},
			)
			resp.Diagnostics.Append(diags...)
			labelVals = append(labelVals, labelVal)
		}

		labelList, diags := types.ListValueFrom(ctx, datasource_labels.LabelsValue{}.Type(ctx), labelVals)
		resp.Diagnostics.Append(diags...)
		data.Labels = labelList
	} else {
		emptyList, diags := types.ListValueFrom(ctx, datasource_labels.LabelsValue{}.Type(ctx), []datasource_labels.LabelsValue{})
		resp.Diagnostics.Append(diags...)
		data.Labels = emptyList
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
