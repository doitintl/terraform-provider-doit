package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_anomalies"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_anomaly"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*anomaliesDataSource)(nil)

func NewAnomaliesDataSource() datasource.DataSource {
	return &anomaliesDataSource{}
}

type anomaliesDataSource struct {
	client *models.ClientWithResponses
}

type anomaliesDataSourceModel struct {
	datasource_anomalies.AnomaliesModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *anomaliesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_anomalies"
}

func (d *anomaliesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_anomalies.AnomaliesDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *anomaliesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *anomaliesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data anomaliesDataSourceModel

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
		data.Anomalies = types.ListUnknown(datasource_anomalies.AnomaliesValue{}.Type(ctx))
		data.AnomalySummary = datasource_anomalies.NewAnomalySummaryValueUnknown()
		data.RowCount = types.Int64Unknown()
		data.TotalCount = types.Int64Unknown()
		data.TotalCountExact = types.BoolUnknown()
		data.Truncated = types.BoolUnknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	// Build query parameters
	params := &models.ListAnomaliesParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.MinCreationTime.IsNull() {
		params.MinCreationTime = new(data.MinCreationTime.ValueInt64())
	}
	if !data.MaxCreationTime.IsNull() {
		params.MaxCreationTime = new(data.MaxCreationTime.ValueInt64())
	}
	if !data.IncludeNotifications.IsNull() {
		params.IncludeNotifications = data.IncludeNotifications.ValueBoolPointer()
	}
	if !data.SortBy.IsNull() {
		params.SortBy = new(models.ListAnomaliesParamsSortBy(data.SortBy.ValueString()))
	}
	if !data.SortOrder.IsNull() {
		params.SortOrder = new(models.ListAnomaliesParamsSortOrder(data.SortOrder.ValueString()))
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	var finalSummary models.AnomaliesResponseAnomalySummary
	var totalCount int64
	var totalCountExact bool
	var truncated bool
	firstPage := true

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountPage,
		func(pageToken *string) ([]models.AnomalyItem, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListAnomaliesWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Anomalies",
					fmt.Sprintf("Unable to read anomalies: %v", err),
				)
				return nil, nil, nil, false
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Anomalies",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			if firstPage {
				finalSummary = result.AnomalySummary
				totalCount = result.TotalCount
				totalCountExact = result.TotalCountExact
				truncated = result.Truncated
				firstPage = false
			}
			return result.Anomalies, result.PageToken, &result.RowCount, true
		},
	)
	if !ok {
		return
	}
	if data.MaxResults.IsNull() {
		// In auto mode, by definition all matching pages are fetched.
		truncated = false
	}
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults
	data.TotalCount = types.Int64Value(totalCount)
	data.TotalCountExact = types.BoolValue(totalCountExact)
	data.Truncated = types.BoolValue(truncated)

	data.AnomalySummary = mapAnomalySummary(ctx, finalSummary, &resp.Diagnostics)

	values, diags := convertGeneratedList(ctx, res.items, datasource_anomalies.AnomaliesValue{}.Type(ctx),
		schemaAttrTypes(datasource_anomaly.AnomalyDataSourceSchema(ctx).Attributes), anomalyItemTerraformValue)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Anomalies = values
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func mapAnomalySummary(ctx context.Context, summary models.AnomaliesResponseAnomalySummary, diagnostics *diag.Diagnostics) datasource_anomalies.AnomalySummaryValue {
	countBySeverityVal, diags := datasource_anomalies.NewCountBySeverityValue(
		datasource_anomalies.CountBySeverityValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"critical":    types.Int64Value(summary.CountBySeverity.Critical),
			"information": types.Int64Value(summary.CountBySeverity.Information),
			"warning":     types.Int64Value(summary.CountBySeverity.Warning),
		},
	)
	diagnostics.Append(diags...)

	summaryVal, diags := datasource_anomalies.NewAnomalySummaryValue(
		datasource_anomalies.AnomalySummaryValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"count_by_severity":     countBySeverityVal,
			"total_cost_of_anomaly": float64Decimal(summary.TotalCostOfAnomaly),
		},
	)
	diagnostics.Append(diags...)

	return summaryVal
}
