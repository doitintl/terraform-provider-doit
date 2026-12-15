package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alerts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_alert"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var _ datasource.DataSource = (*alertsDataSource)(nil)

func NewAlertsDataSource() datasource.DataSource {
	return &alertsDataSource{}
}

type alertsDataSource struct {
	client *models.ClientWithResponses
}

type alertsDataSourceModel struct {
	datasource_alerts.AlertsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *alertsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alerts"
}

func (d *alertsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_alerts.AlertsDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *alertsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *alertsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data alertsDataSourceModel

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
		data.Alerts = types.ListUnknown(datasource_alerts.AlertsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	// Build query parameters
	params := &models.ListAlertsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.NameContains.IsNull() {
		params.NameContains = new(data.NameContains.ValueString())
	}
	if !data.SortBy.IsNull() {
		params.SortBy = new(models.ListAlertsParamsSortBy(data.SortBy.ValueString()))
	}
	if !data.SortOrder.IsNull() {
		params.SortOrder = new(models.ListAlertsParamsSortOrder(data.SortOrder.ValueString()))
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountPage,
		func(pageToken *string) ([]models.AlertListItem, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListAlertsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Alerts",
					fmt.Sprintf("Unable to read alerts: %v", err),
				)
				return nil, nil, nil, false
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Alerts",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			var items []models.AlertListItem
			if result.Alerts != nil {
				items = *result.Alerts
			}
			return items, result.PageToken, result.RowCount, true
		},
	)
	if !ok {
		return
	}
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	// The list includes the owner in addition to the full alert.
	itemTypes := alertAttrTypes(ctx)
	itemTypes["owner"] = types.StringType
	items, diags := convertGeneratedList(ctx, res.items, datasource_alerts.AlertsValue{}.Type(ctx),
		itemTypes, alertItemTerraformValue)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Alerts = items
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func alertItemTerraformValue(ctx context.Context, item *models.AlertListItem, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	alert := models.Alert{
		Config:                  item.Config,
		CreateTime:              item.CreateTime,
		Id:                      item.Id,
		LastAlerted:             item.LastAlerted,
		Name:                    item.Name,
		Recipients:              item.Recipients,
		RecipientsSlackChannels: item.RecipientsSlackChannels,
		UpdateTime:              item.UpdateTime,
	}
	var model alertResourceModel
	diags := mapAlertToModelFor(ctx, &alert, &model, dataSourceMapping)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	row := struct {
		resource_alert.AlertModel
		Owner types.String `tfsdk:"owner"`
	}{model.AlertModel, types.StringPointerValue(item.Owner)}
	tv, d := generatedModelTerraformValue(ctx, row, attrTypes)
	diags.Append(d...)
	return tv, diags
}
