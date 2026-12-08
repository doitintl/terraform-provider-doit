package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budgets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*budgetsDataSource)(nil)

func NewBudgetsDataSource() datasource.DataSource {
	return &budgetsDataSource{}
}

type budgetsDataSource struct {
	client *models.ClientWithResponses
}

type budgetsDataSourceModel struct {
	datasource_budgets.BudgetsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *budgetsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_budgets"
}

func (d *budgetsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_budgets.BudgetsDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *budgetsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *budgetsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data budgetsDataSourceModel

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
		data.Budgets = types.ListUnknown(datasource_budgets.BudgetsValue{}.Type(ctx))
		data.RiskAggregations = datasource_budgets.NewRiskAggregationsValueUnknown()
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	// Build query parameters
	params := &models.ListBudgetsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.NameContains.IsNull() {
		params.NameContains = new(data.NameContains.ValueString())
	}
	if !data.MinCreationTime.IsNull() {
		params.MinCreationTime = new(data.MinCreationTime.ValueString())
	}
	if !data.MaxCreationTime.IsNull() {
		params.MaxCreationTime = new(data.MaxCreationTime.ValueString())
	}

	// Smart pagination: honor user-provided values, otherwise auto-paginate
	userControlsPagination := !data.MaxResults.IsNull()

	var allBudgets []models.BudgetListItem
	var riskAggregations *models.RiskAggregations

	if userControlsPagination {
		// Manual mode: single API call with user's params
		params.MaxResults = new(data.MaxResults.ValueInt64())
		if !data.PageToken.IsNull() {
			params.PageToken = new(data.PageToken.ValueString())
		}

		apiResp, err := d.client.ListBudgetsWithResponse(ctx, params)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Reading Budgets",
				fmt.Sprintf("Unable to read budgets: %v", err),
			)
			return
		}

		if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
			resp.Diagnostics.AddError(
				"Error Reading Budgets",
				fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
			)
			return
		}

		result := apiResp.JSON200
		if result.Budgets != nil {
			allBudgets = *result.Budgets
		}
		riskAggregations = result.RiskAggregations

		// Preserve API's page_token for user to fetch next page
		data.PageToken = types.StringPointerValue(result.PageToken)
		data.RowCount = listRowCount(result.RowCount, len(allBudgets))
		// max_results is already set by user, no change needed
	} else {
		// Auto mode: fetch all pages, honoring user-provided page_token as starting point
		if !data.PageToken.IsNull() {
			params.PageToken = new(data.PageToken.ValueString())
		}
		for {
			apiResp, err := d.client.ListBudgetsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Budgets",
					fmt.Sprintf("Unable to read budgets: %v", err),
				)
				return
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Budgets",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return
			}

			result := apiResp.JSON200
			if result.Budgets != nil {
				allBudgets = append(allBudgets, *result.Budgets...)
			}
			if result.RiskAggregations != nil {
				riskAggregations = result.RiskAggregations
			}

			if result.PageToken == nil || *result.PageToken == "" {
				break
			}
			params.PageToken = result.PageToken
		}

		// rowCount counts the items of one page, so row_count counts every page fetched.
		data.RowCount = types.Int64Value(int64(len(allBudgets)))
		data.PageToken = types.StringNull()
		// max_results was not set by user; normalize to null
		data.MaxResults = types.Int64Null()
	}

	riskAggVal, diags := mapRiskAggregations(ctx, riskAggregations)
	resp.Diagnostics.Append(diags...)
	data.RiskAggregations = riskAggVal

	// Map budgets list
	if len(allBudgets) > 0 {
		budgetVals := make([]datasource_budgets.BudgetsValue, 0, len(allBudgets))
		for _, budget := range allBudgets {
			// Handle nested alert_thresholds
			alertThresholdsList, diags := mapAlertThresholds(ctx, budget.AlertThresholds)
			resp.Diagnostics.Append(diags...)

			// Handle nested scopes
			scopesList, diags := mapBudgetScopes(ctx, budget.Scopes)
			resp.Diagnostics.Append(diags...)

			budgetVal, diags := datasource_budgets.NewBudgetsValue(
				datasource_budgets.BudgetsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"id":                          types.StringPointerValue(budget.Id),
					"budget_name":                 types.StringPointerValue(budget.BudgetName),
					"owner":                       types.StringPointerValue(budget.Owner),
					"amount":                      float64DecimalPointer(budget.Amount),
					"currency":                    types.StringPointerValue(budget.Currency),
					"current_period_amount":       float64DecimalPointer(budget.CurrentPeriodAmount),
					"current_utilization":         float64DecimalPointer(budget.CurrentUtilization),
					"forecasted_utilization_date": types.Int64PointerValue(budget.ForecastedUtilizationDate),
					"create_time":                 types.Int64PointerValue(budget.CreateTime),
					"update_time":                 types.Int64PointerValue(budget.UpdateTime),
					"start_period":                types.Int64PointerValue(budget.StartPeriod),
					"end_period":                  types.Int64PointerValue(budget.EndPeriod),
					"time_interval":               types.StringPointerValue(budget.TimeInterval),
					"url":                         types.StringPointerValue(budget.Url),
					"risk_status":                 types.StringPointerValue((*string)(budget.RiskStatus)),
					"alert_thresholds":            alertThresholdsList,
					"scopes":                      scopesList,
				},
			)
			resp.Diagnostics.Append(diags...)
			budgetVals = append(budgetVals, budgetVal)
		}

		budgetList, diags := types.ListValueFrom(ctx, datasource_budgets.BudgetsValue{}.Type(ctx), budgetVals)
		resp.Diagnostics.Append(diags...)
		data.Budgets = budgetList
	} else {
		emptyList, diags := types.ListValueFrom(ctx, datasource_budgets.BudgetsValue{}.Type(ctx), []datasource_budgets.BudgetsValue{})
		resp.Diagnostics.Append(diags...)
		data.Budgets = emptyList
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func mapAlertThresholds(ctx context.Context, thresholds *[]models.AlertThreshold) (types.List, diag.Diagnostics) {
	if thresholds == nil || len(*thresholds) == 0 {
		return types.ListValueFrom(ctx, datasource_budgets.AlertThresholdsValue{}.Type(ctx), []datasource_budgets.AlertThresholdsValue{})
	}

	vals := make([]datasource_budgets.AlertThresholdsValue, 0, len(*thresholds))
	for _, t := range *thresholds {
		val, diags := datasource_budgets.NewAlertThresholdsValue(
			datasource_budgets.AlertThresholdsValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"amount":     float64DecimalPointer(t.Amount),
				"percentage": float64DecimalPointer(t.Percentage),
			},
		)
		if diags.HasError() {
			emptyAlerts, d := types.ListValueFrom(ctx, datasource_budgets.AlertThresholdsValue{}.Type(ctx), []datasource_budgets.AlertThresholdsValue{})
			diags.Append(d...)
			return emptyAlerts, diags
		}
		vals = append(vals, val)
	}

	return types.ListValueFrom(ctx, datasource_budgets.AlertThresholdsValue{}.Type(ctx), vals)
}

func mapBudgetScopes(ctx context.Context, scopes *[]models.ExternalConfigFilter) (types.List, diag.Diagnostics) {
	if scopes == nil || len(*scopes) == 0 {
		return types.ListValueFrom(ctx, datasource_budgets.ScopesValue{}.Type(ctx), []datasource_budgets.ScopesValue{})
	}

	vals := make([]datasource_budgets.ScopesValue, 0, len(*scopes))
	for _, s := range *scopes {
		// Handle values list
		var valuesList types.List
		if s.Values != nil {
			valStrs := make([]attr.Value, 0, len(*s.Values))
			for _, v := range *s.Values {
				valStrs = append(valStrs, types.StringValue(v))
			}
			var d diag.Diagnostics
			valuesList, d = types.ListValue(types.StringType, valStrs)
			if d.HasError() {
				emptyScopes, ed := types.ListValueFrom(ctx, datasource_budgets.ScopesValue{}.Type(ctx), []datasource_budgets.ScopesValue{})
				d.Append(ed...)
				return emptyScopes, d
			}
		} else {
			emptyVals, d := types.ListValueFrom(ctx, types.StringType, []string{})
			if d.HasError() {
				emptyScopes, ed := types.ListValueFrom(ctx, datasource_budgets.ScopesValue{}.Type(ctx), []datasource_budgets.ScopesValue{})
				d.Append(ed...)
				return emptyScopes, d
			}
			valuesList = emptyVals
		}

		val, diags := datasource_budgets.NewScopesValue(
			datasource_budgets.ScopesValue{}.AttributeTypes(ctx),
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
		if diags.HasError() {
			emptyScopes, d := types.ListValueFrom(ctx, datasource_budgets.ScopesValue{}.Type(ctx), []datasource_budgets.ScopesValue{})
			diags.Append(d...)
			return emptyScopes, diags
		}
		vals = append(vals, val)
	}

	return types.ListValueFrom(ctx, datasource_budgets.ScopesValue{}.Type(ctx), vals)
}

func mapRiskAggregations(ctx context.Context, riskAgg *models.RiskAggregations) (datasource_budgets.RiskAggregationsValue, diag.Diagnostics) {
	if riskAgg == nil {
		return datasource_budgets.NewRiskAggregationsValueNull(), nil
	}

	return datasource_budgets.NewRiskAggregationsValue(
		datasource_budgets.RiskAggregationsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"at_risk":  types.Int64Value(riskAgg.AtRisk),
			"on_track": types.Int64Value(riskAgg.OnTrack),
			"total":    types.Int64Value(riskAgg.Total),
			"unknown":  types.Int64Value(riskAgg.Unknown),
		},
	)
}
