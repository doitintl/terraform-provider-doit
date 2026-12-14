package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_custom_metrics"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*customMetricsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*customMetricsDataSource)(nil)

func NewCustomMetricsDataSource() datasource.DataSource {
	return &customMetricsDataSource{}
}

type customMetricsDataSource struct{ client *models.ClientWithResponses }

type customMetricsDataSourceModel struct {
	datasource_custom_metrics.CustomMetricsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *customMetricsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_custom_metrics"
}

func (d *customMetricsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *customMetricsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_custom_metrics.CustomMetricsDataSourceSchema(ctx)

	s.Description = "Custom metrics of the customer. Preset metrics are not listed. Without `max_results` every page is fetched; with it, a single page is returned together with the `page_token` of the next one. A `page_token` is bound to `name_contains`, `filter`, `sort_by` and `sort_order`: reuse it only with the same values."
	s.MarkdownDescription = s.Description

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *customMetricsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data customMetricsDataSourceModel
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

	if !req.Config.Raw.IsFullyKnown() {
		data.Items = types.ListUnknown(datasource_custom_metrics.ItemsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		// page_token is a result in every mode: a read replaces it with the
		// next page's token, or null. The inputs stay as configured.
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	params := &models.ListCustomMetricsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.NameContains.IsNull() {
		params.NameContains = new(data.NameContains.ValueString())
	}
	if !data.SortBy.IsNull() {
		params.SortBy = new(models.ListCustomMetricsParamsSortBy(data.SortBy.ValueString()))
	}
	if !data.SortOrder.IsNull() {
		params.SortOrder = new(models.ListCustomMetricsParamsSortOrder(data.SortOrder.ValueString()))
	}
	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountTotal,
		func(pageToken *string) ([]models.CustomMetric, *string, *int64, bool) {
			params.PageToken = pageToken
			page, pageOK := d.listPage(ctx, params, &resp.Diagnostics)
			if !pageOK {
				return nil, nil, nil, false
			}
			return page.Items, page.PageToken, nullableToPointer(page.RowCount), true
		},
	)
	if !ok {
		return
	}
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	resp.Diagnostics.Append(mapCustomMetricsToDataSource(ctx, res.items, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listPage fetches one page and validates the response.
func (d *customMetricsDataSource) listPage(ctx context.Context, params *models.ListCustomMetricsParams, diags *diag.Diagnostics) (*models.CustomMetricListResponse, bool) {
	apiResp, err := d.client.ListCustomMetricsWithResponse(ctx, params)
	if err != nil {
		diags.AddError("Error Reading Custom Metrics", fmt.Sprintf("Could not list custom metrics: %v", err))
		return nil, false
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		diags.AddError("Error Reading Custom Metrics", fmt.Sprintf("status %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)))
		return nil, false
	}
	return apiResp.JSON200, true
}
