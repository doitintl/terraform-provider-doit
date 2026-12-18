package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_datahub_warehouse_integrations"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = (*datahubWarehouseIntegrationsDataSource)(nil)
var _ datasource.DataSource = (*datahubWarehouseIntegrationsDataSource)(nil)

func NewDatahubWarehouseIntegrationsDataSource() datasource.DataSource {
	return &datahubWarehouseIntegrationsDataSource{}
}

type datahubWarehouseIntegrationsDataSource struct{ client *modelsv2.ClientWithResponses }

type datahubWarehouseIntegrationsDataSourceModel struct {
	datasource_datahub_warehouse_integrations.DatahubWarehouseIntegrationsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *datahubWarehouseIntegrationsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_datahub_warehouse_integrations"
}

func (d *datahubWarehouseIntegrationsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients != nil {
		d.client = clients.v2
	}
}

func (d *datahubWarehouseIntegrationsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_datahub_warehouse_integrations.DatahubWarehouseIntegrationsDataSourceSchema(ctx)
	s.Description = "Lists DataHub warehouse integrations using the beta v2 API. By default, the most recently updated integrations come first (`updateTime` descending), with `id` breaking ties. Updates can move items, so use IDs to identify integrations.\n\n" +
		"Omit `max_results` to fetch all pages or set it to read a single page."
	s.MarkdownDescription = s.Description
	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "Reuse a token only with the same `filter`, `sort_by` and `sort_order`. If it expires, start again without the token.")...)
	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"items":      "Matching integrations in API order, each with the same attributes as `doit_datahub_warehouse_integration`.",
		"filter":     "Case-sensitive equality filters on `warehouseType` (`bigquery` or `snowflake`), `status` (`active`, `paused` or `disabled`) and `dataset` (target DataHub dataset). Combine keys with `|` and alternatives within a key with `,`, for example `warehouseType:bigquery|status:active,paused`. Percent-encode literal commas, pipes, colons and spaces in values.",
		"sort_by":    "Sort by `createTime` or `updateTime` (default). Ties are broken by `id`.",
		"sort_order": "Sort direction, either `asc` or `desc` (default).",
	})
	if items, ok := s.Attributes["items"].(schema.ListNestedAttribute); ok {
		setWarehouseIntegrationDescriptions(items.NestedObject.Attributes)
		s.Attributes["items"] = items
	}
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *datahubWarehouseIntegrationsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data datahubWarehouseIntegrationsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !req.Config.Raw.IsFullyKnown() {
		data.Items = types.ListUnknown(datasource_datahub_warehouse_integrations.ItemsValue{}.Type(ctx))
		data.PageToken = types.StringUnknown()
		data.RowCount = types.Int64Unknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	timeout, diags := data.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	params := &modelsv2.ListDatahubWarehouseIntegrationsParams{Filter: data.Filter.ValueStringPointer()}
	if !data.SortBy.IsNull() {
		params.SortBy = new(modelsv2.ListDatahubWarehouseIntegrationsParamsSortBy(data.SortBy.ValueString()))
	}
	if !data.SortOrder.IsNull() {
		params.SortOrder = new(modelsv2.ListDatahubWarehouseIntegrationsParamsSortOrder(data.SortOrder.ValueString()))
	}
	if !data.MaxResults.IsNull() {
		params.MaxResults = new(int(data.MaxResults.ValueInt64()))
	}

	res, ok := paginateList(data.MaxResults, data.PageToken, listRowCountTotal,
		func(pageToken *string) ([]modelsv2.WarehouseIntegrationListItem, *string, *int64, bool) {
			params.PageToken = pageToken
			const summary = "Error Reading DataHub Warehouse Integrations"
			result, err := d.client.ListDatahubWarehouseIntegrationsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(summary, apiErrorDetail("Could not list DataHub warehouse integrations", err)+paginationTokenProblemHint(err))
				return nil, nil, nil, false
			}
			if result.StatusCode() != 200 || result.JSON200 == nil {
				resp.Diagnostics.AddError(summary, fmt.Sprintf("Could not list DataHub warehouse integrations, status: %d, body: %s", result.StatusCode(), result.Body))
				return nil, nil, nil, false
			}
			page := result.JSON200
			return page.Items, page.PageToken, nullableToPointer(page.RowCount), true
		})
	if !ok {
		return
	}
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults
	items, diags := convertGeneratedList(ctx, res.items, datasource_datahub_warehouse_integrations.ItemsValue{}.Type(ctx),
		datahubWarehouseIntegrationAttrTypes(ctx), datahubWarehouseIntegrationItemTerraformValue)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = items
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
