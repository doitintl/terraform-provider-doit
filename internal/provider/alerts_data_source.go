package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alerts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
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

func (d *alertsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*models.ClientWithResponses)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *models.ClientWithResponses, got: %T.", req.ProviderData),
		)
		return
	}

	d.client = client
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

	// Smart pagination: honor user-provided values, otherwise auto-paginate
	userControlsPagination := !data.MaxResults.IsNull()

	var allAlerts []models.AlertListItem

	if userControlsPagination {
		// Manual mode: single API call with user's params
		params.MaxResults = new(data.MaxResults.ValueInt64())
		if !data.PageToken.IsNull() {
			params.PageToken = new(data.PageToken.ValueString())
		}

		apiResp, err := d.client.ListAlertsWithResponse(ctx, params)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Reading Alerts",
				fmt.Sprintf("Unable to read alerts: %v", err),
			)
			return
		}

		if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
			resp.Diagnostics.AddError(
				"Error Reading Alerts",
				fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
			)
			return
		}

		result := apiResp.JSON200
		if result.Alerts != nil {
			allAlerts = *result.Alerts
		}

		// Preserve API's page_token for user to fetch next page
		data.PageToken = types.StringPointerValue(result.PageToken)
		data.RowCount = listRowCount(result.RowCount, len(allAlerts))
		// max_results is already set by user, no change needed
	} else {
		// Auto mode: fetch all pages, honoring user-provided page_token as starting point
		if !data.PageToken.IsNull() {
			params.PageToken = new(data.PageToken.ValueString())
		}
		for {
			apiResp, err := d.client.ListAlertsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Alerts",
					fmt.Sprintf("Unable to read alerts: %v", err),
				)
				return
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Alerts",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return
			}

			result := apiResp.JSON200
			if result.Alerts != nil {
				allAlerts = append(allAlerts, *result.Alerts...)
			}

			if result.PageToken == nil || *result.PageToken == "" {
				break
			}
			params.PageToken = result.PageToken
		}

		// rowCount counts the items of one page, so row_count counts every page fetched.
		data.RowCount = types.Int64Value(int64(len(allAlerts)))
		data.PageToken = types.StringNull()
		// max_results was not set by user; normalize to null
		data.MaxResults = types.Int64Null()
	}

	// Map alerts list
	if len(allAlerts) > 0 {
		alertVals := make([]datasource_alerts.AlertsValue, 0, len(allAlerts))
		for _, alert := range allAlerts {
			// Map nested config
			configVal := mapAlertConfig(ctx, alert.Config, &resp.Diagnostics)

			// Handle recipients list
			var recipientsList types.List
			if alert.Recipients != nil {
				recipientVals := make([]attr.Value, 0, len(*alert.Recipients))
				for _, r := range *alert.Recipients {
					recipientVals = append(recipientVals, types.StringValue(r))
				}
				var diags diag.Diagnostics
				recipientsList, diags = types.ListValue(types.StringType, recipientVals)
				resp.Diagnostics.Append(diags...)
			} else {
				emptyList1, d := types.ListValueFrom(ctx, types.StringType, []string{})
				resp.Diagnostics.Append(d...)
				recipientsList = emptyList1
			}

			// Map recipients_slack_channels
			slackChannelsList := mapAlertsSlackChannels(ctx, alert.RecipientsSlackChannels, &resp.Diagnostics)

			alertVal, diags := datasource_alerts.NewAlertsValue(
				datasource_alerts.AlertsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"config":                    configVal,
					"create_time":               types.Int64PointerValue(alert.CreateTime),
					"id":                        types.StringPointerValue(alert.Id),
					"last_alerted":              types.Int64PointerValue(nullableToPointer(alert.LastAlerted)),
					"name":                      types.StringValue(alert.Name),
					"owner":                     types.StringPointerValue(alert.Owner),
					"recipients":                recipientsList,
					"recipients_slack_channels": slackChannelsList,
					"update_time":               types.Int64PointerValue(alert.UpdateTime),
				},
			)
			resp.Diagnostics.Append(diags...)
			alertVals = append(alertVals, alertVal)
		}

		alertList, diags := types.ListValueFrom(ctx, datasource_alerts.AlertsValue{}.Type(ctx), alertVals)
		resp.Diagnostics.Append(diags...)
		data.Alerts = alertList
	} else {
		emptyList, diags := types.ListValueFrom(ctx, datasource_alerts.AlertsValue{}.Type(ctx), []datasource_alerts.AlertsValue{})
		resp.Diagnostics.Append(diags...)
		data.Alerts = emptyList
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapAlertConfig maps API AlertConfig to Terraform ConfigValue.
func mapAlertConfig(ctx context.Context, config *models.AlertConfig, diagnostics *diag.Diagnostics) datasource_alerts.ConfigValue {
	if config == nil {
		return datasource_alerts.NewConfigValueNull()
	}

	// Map scopes list
	scopesList := mapAlertScopes(ctx, config.Scopes, diagnostics)

	// Map metric
	metricVal := mapAlertMetric(ctx, config.Metric, diagnostics)

	// Map condition (Condition type to string)
	var conditionVal types.String
	if config.Condition != nil {
		conditionVal = types.StringValue(string(*config.Condition))
	} else {
		conditionVal = types.StringNull()
	}

	// Map currency enum
	var currencyVal types.String
	if config.Currency != nil {
		currencyVal = types.StringValue(string(*config.Currency))
	} else {
		currencyVal = types.StringNull()
	}

	// Map ignore_values_range
	var ignoreValuesRange datasource_alerts.IgnoreValuesRangeValue
	if ivr := nullableToPointer(config.IgnoreValuesRange); ivr != nil {
		var d diag.Diagnostics
		ignoreValuesRange, d = datasource_alerts.NewIgnoreValuesRangeValue(
			datasource_alerts.IgnoreValuesRangeValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"lower_bound": float64Decimal(ivr.LowerBound),
				"upper_bound": float64Decimal(ivr.UpperBound),
			},
		)
		diagnostics.Append(d...)
	} else {
		ignoreValuesRange = datasource_alerts.NewIgnoreValuesRangeValueNull()
	}

	configVal, diags := datasource_alerts.NewConfigValue(
		datasource_alerts.ConfigValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"condition":           conditionVal,
			"currency":            currencyVal,
			"data_source":         types.StringPointerValue((*string)(config.DataSource)),
			"evaluate_for_each":   types.StringPointerValue(config.EvaluateForEach),
			"ignore_values_range": ignoreValuesRange,
			"metric":              metricVal,
			"operator":            types.StringValue(string(config.Operator)),
			"scopes":              scopesList,
			"time_interval":       types.StringValue(string(config.TimeInterval)),
			"value":               float64Decimal(config.Value),
		},
	)
	diagnostics.Append(diags...)
	return configVal
}

// mapAlertMetric maps API MetricConfig to Terraform MetricValue.
func mapAlertMetric(ctx context.Context, metric models.MetricConfig, diagnostics *diag.Diagnostics) datasource_alerts.MetricValue {
	metricVal, diags := datasource_alerts.NewMetricValue(
		datasource_alerts.MetricValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"type":  types.StringValue(metric.Type),
			"value": types.StringValue(metric.Value),
		},
	)
	diagnostics.Append(diags...)
	return metricVal
}

// mapAlertScopes maps API ExternalScopeFilter slice to Terraform scopes list.
func mapAlertScopes(ctx context.Context, scopes *[]models.ExternalScopeFilter, diagnostics *diag.Diagnostics) types.List {
	if scopes == nil || len(*scopes) == 0 {
		emptyScopesList, d := types.ListValueFrom(ctx, datasource_alerts.ScopesValue{}.Type(ctx), []datasource_alerts.ScopesValue{})
		diagnostics.Append(d...)
		return emptyScopesList
	}

	vals := make([]datasource_alerts.ScopesValue, 0, len(*scopes))
	for _, s := range *scopes {
		// Handle values list
		var valuesList types.List
		if s.Values != nil {
			valStrs := make([]attr.Value, 0, len(*s.Values))
			for _, v := range *s.Values {
				valStrs = append(valStrs, types.StringValue(v))
			}
			var diags diag.Diagnostics
			valuesList, diags = types.ListValue(types.StringType, valStrs)
			diagnostics.Append(diags...)
		} else {
			emptyVals, d := types.ListValueFrom(ctx, types.StringType, []string{})
			diagnostics.Append(d...)
			valuesList = emptyVals
		}

		scopeVal, diags := datasource_alerts.NewScopesValue(
			datasource_alerts.ScopesValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"case_insensitive": types.BoolPointerValue(s.CaseInsensitive),
				"id":               types.StringValue(canonicalDimensionsID(s.Id, string(s.Type))),
				"include_null":     types.BoolPointerValue(s.IncludeNull),
				"inverse":          types.BoolPointerValue(s.Inverse),
				"mode":             types.StringPointerValue((*string)(s.Mode)),
				"type":             types.StringValue(canonicalDimensionsType(string(s.Type))),
				"values":           valuesList,
			},
		)
		diagnostics.Append(diags...)
		vals = append(vals, scopeVal)
	}

	list, diags := types.ListValueFrom(ctx, datasource_alerts.ScopesValue{}.Type(ctx), vals)
	diagnostics.Append(diags...)
	return list
}

func mapAlertsSlackChannels(ctx context.Context, apiChannels *[]models.AlertSlackChannel, diags *diag.Diagnostics) types.List {
	if apiChannels != nil && len(*apiChannels) > 0 {
		channels := make([]datasource_alerts.RecipientsSlackChannelsValue, len(*apiChannels))
		for i, ch := range *apiChannels {
			var d diag.Diagnostics
			channels[i], d = datasource_alerts.NewRecipientsSlackChannelsValue(
				datasource_alerts.RecipientsSlackChannelsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"customer_id": types.StringPointerValue(ch.CustomerId),
					"id":          types.StringValue(ch.Id),
					"name":        types.StringPointerValue(ch.Name),
					"shared":      normalizeSlackChannelShared(ch.Shared),
					"type":        types.StringPointerValue((*string)(ch.Type)),
					"workspace":   normalizeSlackChannelWorkspace(ch.Workspace),
				},
			)
			diags.Append(d...)
		}
		slackChannelsList, d := types.ListValueFrom(ctx, datasource_alerts.RecipientsSlackChannelsValue{}.Type(ctx), channels)
		diags.Append(d...)
		return slackChannelsList
	}

	emptyList, d := types.ListValueFrom(ctx, datasource_alerts.RecipientsSlackChannelsValue{}.Type(ctx), []datasource_alerts.RecipientsSlackChannelsValue{})
	diags.Append(d...)
	return emptyList
}
