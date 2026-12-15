package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budget"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*budgetDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*budgetDataSource)(nil)

func NewBudgetDataSource() datasource.DataSource {
	return &budgetDataSource{}
}

type (
	budgetDataSource struct {
		client *models.ClientWithResponses
	}
	budgetDataSourceModel struct {
		datasource_budget.BudgetModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *budgetDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_budget"
}

func (d *budgetDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_budget.BudgetDataSourceSchema(ctx)

	// public: the generated description says that legacy budgets can return an
	// empty string, but Read maps it to null (not shared domain-wide).
	if attr, ok := s.Attributes["public"].(schema.StringAttribute); ok {
		desc := "Access for everyone in the customer's domain: `editor` or `viewer`, or null when the budget is not shared domain-wide. " +
			"Budgets saved before the API validated this value can return `owner`."
		attr.Description = desc
		attr.MarkdownDescription = desc
		s.Attributes["public"] = attr
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *budgetDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *budgetDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data budgetDataSourceModel

	// Read Terraform configuration data into the model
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
		data.Description = types.StringUnknown()
		data.Amount = types.Float64Unknown()
		data.CurrentPeriodAmount = types.Float64Unknown()
		data.AllowGrowth = types.BoolUnknown()
		data.Rollover = datasource_budget.NewRolloverValueUnknown()
		data.Currency = types.StringUnknown()
		data.Type = types.StringUnknown()
		data.TimeInterval = types.StringUnknown()
		data.StartPeriod = types.Int64Unknown()
		data.EndPeriod = types.Int64Unknown()
		data.Metric = types.StringUnknown()
		data.GrowthPerPeriod = types.Float64Unknown()
		data.UsePrevSpend = types.BoolUnknown()
		data.Public = types.StringUnknown()
		data.DataSource = types.StringUnknown()
		data.CreateTime = types.Int64Unknown()
		data.UpdateTime = types.Int64Unknown()
		data.CurrentUtilization = types.Float64Unknown()
		data.ForecastedUtilization = types.Float64Unknown()
		data.Alerts = types.ListUnknown(datasource_budget.AlertsValue{}.Type(ctx))
		data.Collaborators = types.ListUnknown(datasource_budget.CollaboratorsValue{}.Type(ctx))
		data.Recipients = types.ListUnknown(types.StringType)
		data.RecipientsSlackChannels = types.ListUnknown(datasource_budget.RecipientsSlackChannelsValue{}.Type(ctx))
		data.Scopes = types.ListUnknown(datasource_budget.ScopesValue{}.Type(ctx))
		data.SeasonalAmounts = types.ListUnknown(types.Float64Type)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// Call API to get budget
	budgetResp, err := d.client.GetBudgetWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Budget",
			"Could not read budget ID "+data.Id.ValueString()+": "+err.Error(),
		)
		return
	}

	if budgetResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error Reading Budget",
			fmt.Sprintf("Could not read budget ID %s, status: %d, body: %s", data.Id.ValueString(), budgetResp.StatusCode(), string(budgetResp.Body)),
		)
		return
	}

	if budgetResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Budget",
			"Received empty response body for budget ID "+data.Id.ValueString(),
		)
		return
	}

	budget := budgetResp.JSON200

	// Map API response to model
	resp.Diagnostics.Append(d.mapBudgetToModel(ctx, budget, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapBudgetToModel maps the API BudgetAPI response to the data source model.
// This is similar to mapBudgetToModel in budget.go but uses data source types.
func (d *budgetDataSource) mapBudgetToModel(ctx context.Context, budget *models.BudgetAPI, data *budgetDataSourceModel) (diags diag.Diagnostics) {
	data.Id = types.StringPointerValue(budget.Id)
	data.Name = types.StringValue(budget.Name)
	data.Description = types.StringPointerValue(budget.Description)
	// The API omits amount for seasonal budgets.
	data.Amount = float64DecimalPointer(budget.Amount)
	data.CurrentPeriodAmount = float64DecimalPointer(budget.CurrentPeriodAmount)
	data.AllowGrowth = types.BoolPointerValue(budget.AllowGrowth)
	data.Currency = types.StringValue(string(budget.Currency))
	data.DataSource = types.StringPointerValue((*string)(budget.DataSource))
	data.Type = types.StringValue(budget.Type)
	data.TimeInterval = types.StringValue(budget.TimeInterval)
	data.StartPeriod = types.Int64Value(budget.StartPeriod)
	data.Metric = types.StringPointerValue(budget.Metric)
	data.GrowthPerPeriod = float64DecimalPointer(budget.GrowthPerPeriod)
	data.UsePrevSpend = types.BoolPointerValue(budget.UsePrevSpend)
	data.CreateTime = types.Int64PointerValue(budget.CreateTime)
	data.UpdateTime = types.Int64PointerValue(budget.UpdateTime)
	data.CurrentUtilization = float64DecimalPointer(budget.CurrentUtilization)
	data.ForecastedUtilization = float64DecimalPointer(budget.ForecastedUtilization)

	if budget.Rollover != nil {
		var d diag.Diagnostics
		data.Rollover, d = datasource_budget.NewRolloverValue(datasource_budget.RolloverValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"enabled": types.BoolValue(budget.Rollover.Enabled),
			"limit":   types.Int64Value(budget.Rollover.Limit),
		})
		diags.Append(d...)
	} else {
		data.Rollover = datasource_budget.NewRolloverValueNull()
	}

	if budget.EndPeriod != nil && *budget.EndPeriod > 0 {
		data.EndPeriod = types.Int64PointerValue(budget.EndPeriod)
	} else {
		data.EndPeriod = types.Int64Null()
	}

	if budget.Public != nil && *budget.Public != "" {
		data.Public = types.StringValue(string(*budget.Public))
	} else {
		data.Public = types.StringNull()
	}

	// Map alerts
	if budget.Alerts != nil && len(*budget.Alerts) > 0 {
		alertsList := make([]datasource_budget.AlertsValue, len(*budget.Alerts))
		for i, alert := range *budget.Alerts {
			alertAttrs := map[string]attr.Value{
				"forecasted_date": types.Int64PointerValue(alert.ForecastedDate),
				"percentage":      float64DecimalPointer(alert.Percentage),
				"triggered":       types.BoolPointerValue(alert.Triggered),
			}
			var d diag.Diagnostics
			alertsList[i], d = datasource_budget.NewAlertsValue(datasource_budget.AlertsValue{}.AttributeTypes(ctx), alertAttrs)
			diags.Append(d...)
		}
		alertsListValue, d := types.ListValueFrom(ctx, datasource_budget.AlertsValue{}.Type(ctx), alertsList)
		diags.Append(d...)
		data.Alerts = alertsListValue
	} else {
		emptyAlerts, d := types.ListValueFrom(ctx, datasource_budget.AlertsValue{}.Type(ctx), []datasource_budget.AlertsValue{})
		diags.Append(d...)
		data.Alerts = emptyAlerts
	}

	// Map collaborators
	if budget.Collaborators != nil && len(*budget.Collaborators) > 0 {
		collaboratorsList := make([]datasource_budget.CollaboratorsValue, len(*budget.Collaborators))
		for i, collab := range *budget.Collaborators {
			collabAttrs := map[string]attr.Value{
				"email": types.StringPointerValue(collab.Email),
				"role":  types.StringPointerValue((*string)(collab.Role)),
			}
			var d diag.Diagnostics
			collaboratorsList[i], d = datasource_budget.NewCollaboratorsValue(datasource_budget.CollaboratorsValue{}.AttributeTypes(ctx), collabAttrs)
			diags.Append(d...)
		}
		collaboratorsListValue, d := types.ListValueFrom(ctx, datasource_budget.CollaboratorsValue{}.Type(ctx), collaboratorsList)
		diags.Append(d...)
		data.Collaborators = collaboratorsListValue
	} else {
		emptyCollabs, d := types.ListValueFrom(ctx, datasource_budget.CollaboratorsValue{}.Type(ctx), []datasource_budget.CollaboratorsValue{})
		diags.Append(d...)
		data.Collaborators = emptyCollabs
	}

	// Map recipients list
	if budget.Recipients != nil {
		recipientsList, listDiags := types.ListValueFrom(ctx, types.StringType, *budget.Recipients)
		diags.Append(listDiags...)
		data.Recipients = recipientsList
	} else {
		emptyList1, d := types.ListValueFrom(ctx, types.StringType, []string{})
		diags.Append(d...)
		data.Recipients = emptyList1
	}

	// Map recipients_slack_channels
	if budget.RecipientsSlackChannels != nil && len(*budget.RecipientsSlackChannels) > 0 {
		slackChannelsList := make([]datasource_budget.RecipientsSlackChannelsValue, len(*budget.RecipientsSlackChannels))
		for i, slack := range *budget.RecipientsSlackChannels {
			slackAttrs := map[string]attr.Value{
				"customer_id": types.StringPointerValue(slack.CustomerId),
				"id":          types.StringValue(slack.Id),
				"name":        types.StringPointerValue(slack.Name),
				"shared":      types.BoolPointerValue(slack.Shared),
				"type":        types.StringPointerValue(slack.Type),
				"workspace":   types.StringPointerValue(slack.Workspace),
			}
			var d diag.Diagnostics
			slackChannelsList[i], d = datasource_budget.NewRecipientsSlackChannelsValue(datasource_budget.RecipientsSlackChannelsValue{}.AttributeTypes(ctx), slackAttrs)
			diags.Append(d...)
		}
		slackChannelsListValue, d := types.ListValueFrom(ctx, datasource_budget.RecipientsSlackChannelsValue{}.Type(ctx), slackChannelsList)
		diags.Append(d...)
		data.RecipientsSlackChannels = slackChannelsListValue
	} else {
		emptySlack, d := types.ListValueFrom(ctx, datasource_budget.RecipientsSlackChannelsValue{}.Type(ctx), []datasource_budget.RecipientsSlackChannelsValue{})
		diags.Append(d...)
		data.RecipientsSlackChannels = emptySlack
	}

	// Map scopes list
	if len(budget.Scopes) > 0 {
		scopesList := make([]datasource_budget.ScopesValue, len(budget.Scopes))
		for i, scope := range budget.Scopes {
			var valuesVal types.List
			if scope.Values != nil {
				var listDiags diag.Diagnostics
				valuesVal, listDiags = types.ListValueFrom(ctx, types.StringType, *scope.Values)
				diags.Append(listDiags...)
			} else {
				emptyList3, d := types.ListValueFrom(ctx, types.StringType, []string{})
				diags.Append(d...)
				valuesVal = emptyList3
			}

			scopeAttrs := map[string]attr.Value{
				"case_insensitive": types.BoolPointerValue(scope.CaseInsensitive),
				"id":               types.StringValue(canonicalDimensionsID(scope.Id, string(scope.Type))),
				"include_null":     types.BoolPointerValue(scope.IncludeNull),
				"inverse":          types.BoolPointerValue(scope.Inverse),
				"mode":             types.StringPointerValue((*string)(scope.Mode)),
				"type":             types.StringValue(canonicalDimensionsType(string(scope.Type))),
				"values":           valuesVal,
			}
			var d diag.Diagnostics
			scopesList[i], d = datasource_budget.NewScopesValue(datasource_budget.ScopesValue{}.AttributeTypes(ctx), scopeAttrs)
			diags.Append(d...)
		}
		scopesListValue, d := types.ListValueFrom(ctx, datasource_budget.ScopesValue{}.Type(ctx), scopesList)
		diags.Append(d...)
		data.Scopes = scopesListValue
	} else {
		emptyScopes, d := types.ListValueFrom(ctx, datasource_budget.ScopesValue{}.Type(ctx), []datasource_budget.ScopesValue{})
		diags.Append(d...)
		data.Scopes = emptyScopes
	}

	// Map seasonal_amounts list
	if budget.SeasonalAmounts != nil {
		seasonalAmountsList, listDiags := float64DecimalList(*budget.SeasonalAmounts)
		diags.Append(listDiags...)
		data.SeasonalAmounts = seasonalAmountsList
	} else {
		emptyList4, d := float64DecimalList([]float64{})
		diags.Append(d...)
		data.SeasonalAmounts = emptyList4
	}

	return diags
}
