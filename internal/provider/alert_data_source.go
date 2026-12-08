package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alert"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*alertDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*alertDataSource)(nil)

func NewAlertDataSource() datasource.DataSource {
	return &alertDataSource{}
}

type alertDataSource struct {
	client *models.ClientWithResponses
}

type alertDataSourceModel struct {
	datasource_alert.AlertModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (ds *alertDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alert"
}

func (ds *alertDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*models.ClientWithResponses)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *models.ClientWithResponses, got: %T", req.ProviderData),
		)
		return
	}
	ds.client = client
}

func (ds *alertDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_alert.AlertDataSourceSchema(ctx)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (ds *alertDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data alertDataSourceModel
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
		data.CreateTime = types.Int64Unknown()
		data.UpdateTime = types.Int64Unknown()
		data.LastAlerted = types.Int64Unknown()
		data.Recipients = types.ListUnknown(types.StringType)
		data.RecipientsSlackChannels = types.ListUnknown(datasource_alert.RecipientsSlackChannelsValue{}.Type(ctx))
		data.Config = datasource_alert.NewConfigValueUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	id := data.Id.ValueString()
	alertResp, err := ds.client.GetAlertWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading alert", err.Error())
		return
	}
	if alertResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Alert not found", fmt.Sprintf("Alert with ID %s not found", id))
		return
	}
	if alertResp.StatusCode() != 200 || alertResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error reading alert",
			fmt.Sprintf("Unexpected status: %d, body: %s", alertResp.StatusCode(), string(alertResp.Body)),
		)
		return
	}

	alert := alertResp.JSON200
	resp.Diagnostics.Append(ds.mapAlertToModel(ctx, alert, &data.AlertModel)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (ds *alertDataSource) mapAlertToModel(ctx context.Context, alert *models.Alert, state *datasource_alert.AlertModel) diag.Diagnostics {
	var diags diag.Diagnostics

	state.Id = types.StringPointerValue(alert.Id)
	state.Name = types.StringValue(alert.Name)
	state.CreateTime = types.Int64PointerValue(alert.CreateTime)
	state.UpdateTime = types.Int64PointerValue(alert.UpdateTime)
	state.LastAlerted = types.Int64PointerValue(nullableToPointer(alert.LastAlerted))

	// Map recipients
	if alert.Recipients != nil {
		recipientsList, d := types.ListValueFrom(ctx, types.StringType, *alert.Recipients)
		diags.Append(d...)
		state.Recipients = recipientsList
	} else {
		emptyList1, d := types.ListValueFrom(ctx, types.StringType, []string{})
		diags.Append(d...)
		state.Recipients = emptyList1
	}

	// Map recipients_slack_channels
	if alert.RecipientsSlackChannels != nil && len(*alert.RecipientsSlackChannels) > 0 {
		channels := make([]datasource_alert.RecipientsSlackChannelsValue, len(*alert.RecipientsSlackChannels))
		for i, ch := range *alert.RecipientsSlackChannels {
			var d diag.Diagnostics
			channels[i], d = datasource_alert.NewRecipientsSlackChannelsValue(
				datasource_alert.RecipientsSlackChannelsValue{}.AttributeTypes(ctx),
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
		channelsList, d := types.ListValueFrom(ctx, datasource_alert.RecipientsSlackChannelsValue{}.Type(ctx), channels)
		diags.Append(d...)
		state.RecipientsSlackChannels = channelsList
	} else {
		emptyList, d := types.ListValueFrom(ctx, datasource_alert.RecipientsSlackChannelsValue{}.Type(ctx), []datasource_alert.RecipientsSlackChannelsValue{})
		diags.Append(d...)
		state.RecipientsSlackChannels = emptyList
	}

	// Map config
	if alert.Config != nil {
		configVal, d := ds.mapConfigToModel(ctx, alert.Config)
		diags.Append(d...)
		state.Config = configVal
	} else {
		state.Config = datasource_alert.NewConfigValueNull()
	}

	return diags
}

func (ds *alertDataSource) mapConfigToModel(ctx context.Context, config *models.AlertConfig) (datasource_alert.ConfigValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	// Map condition
	var condition types.String
	if config.Condition != nil {
		condition = types.StringValue(string(*config.Condition))
	} else {
		condition = types.StringNull()
	}

	// Map currency
	var currency types.String
	if config.Currency != nil {
		currency = types.StringValue(string(*config.Currency))
	} else {
		currency = types.StringNull()
	}

	// Map data_source
	var dataSource types.String
	if config.DataSource != nil {
		dataSource = types.StringValue(string(*config.DataSource))
	} else {
		dataSource = types.StringNull()
	}

	// Map evaluate_for_each
	var evaluateForEach types.String
	if config.EvaluateForEach != nil {
		evaluateForEach = types.StringValue(*config.EvaluateForEach)
	} else {
		evaluateForEach = types.StringNull()
	}

	// Map operator
	operator := types.StringValue(string(config.Operator))

	// Map time_interval
	timeInterval := types.StringValue(string(config.TimeInterval))

	// Map value
	value := float64Decimal(config.Value)

	// Map metric
	metricVal, d := ds.mapMetricToModel(ctx, &config.Metric)
	diags.Append(d...)

	// Map scopes
	var scopes types.List
	if config.Scopes != nil && len(*config.Scopes) > 0 {
		scopeVals := make([]datasource_alert.ScopesValue, 0, len(*config.Scopes))
		for _, s := range *config.Scopes {
			scopeVal, scopeDiags := ds.mapScopeToModel(ctx, &s)
			diags.Append(scopeDiags...)
			scopeVals = append(scopeVals, scopeVal)
		}
		scopesList, scopesListDiags := types.ListValueFrom(ctx, datasource_alert.ScopesValue{}.Type(ctx), scopeVals)
		diags.Append(scopesListDiags...)
		scopes = scopesList
	} else {
		emptyScopes, scopesDiags := types.ListValueFrom(ctx, datasource_alert.ScopesValue{}.Type(ctx), []datasource_alert.ScopesValue{})
		diags.Append(scopesDiags...)
		scopes = emptyScopes
	}

	// Map ignore_values_range
	var ignoreValuesRange datasource_alert.IgnoreValuesRangeValue
	if ivr := nullableToPointer(config.IgnoreValuesRange); ivr != nil {
		var ivrDiags diag.Diagnostics
		ignoreValuesRange, ivrDiags = datasource_alert.NewIgnoreValuesRangeValue(
			datasource_alert.IgnoreValuesRangeValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"lower_bound": float64Decimal(ivr.LowerBound),
				"upper_bound": float64Decimal(ivr.UpperBound),
			},
		)
		diags.Append(ivrDiags...)
	} else {
		ignoreValuesRange = datasource_alert.NewIgnoreValuesRangeValueNull()
	}

	configVal, d := datasource_alert.NewConfigValue(
		datasource_alert.ConfigValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"condition":           condition,
			"currency":            currency,
			"data_source":         dataSource,
			"evaluate_for_each":   evaluateForEach,
			"ignore_values_range": ignoreValuesRange,
			"metric":              metricVal,
			"operator":            operator,
			"scopes":              scopes,
			"time_interval":       timeInterval,
			"value":               value,
		},
	)
	diags.Append(d...)

	return configVal, diags
}

func (ds *alertDataSource) mapMetricToModel(ctx context.Context, metric *models.MetricConfig) (datasource_alert.MetricValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	metricVal, d := datasource_alert.NewMetricValue(
		datasource_alert.MetricValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"type":  types.StringValue(metric.Type),
			"value": types.StringValue(metric.Value),
		},
	)
	diags.Append(d...)

	return metricVal, diags
}

func (ds *alertDataSource) mapScopeToModel(ctx context.Context, scope *models.ExternalScopeFilter) (datasource_alert.ScopesValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	// Map values
	var values types.List
	if scope.Values != nil {
		valList, d := types.ListValueFrom(ctx, types.StringType, *scope.Values)
		diags.Append(d...)
		values = valList
	} else {
		emptyList3, d := types.ListValueFrom(ctx, types.StringType, []string{})
		diags.Append(d...)
		values = emptyList3
	}

	// Map mode - Mode is now a pointer (optional field)
	var mode types.String
	if scope.Mode != nil {
		mode = types.StringValue(string(*scope.Mode))
	} else {
		mode = types.StringNull()
	}

	// Map inverse
	var inverse types.Bool
	if scope.Inverse != nil {
		inverse = types.BoolValue(*scope.Inverse)
	} else {
		inverse = types.BoolNull()
	}

	scopeVal, d := datasource_alert.NewScopesValue(
		datasource_alert.ScopesValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"case_insensitive": types.BoolPointerValue(scope.CaseInsensitive),
			"id":               types.StringValue(canonicalDimensionsID(scope.Id, string(scope.Type))),
			"include_null":     types.BoolPointerValue(scope.IncludeNull),
			"type":             types.StringValue(canonicalDimensionsType(string(scope.Type))),
			"mode":             mode,
			"inverse":          inverse,
			"values":           values,
		},
	)
	diags.Append(d...)

	return scopeVal, diags
}
