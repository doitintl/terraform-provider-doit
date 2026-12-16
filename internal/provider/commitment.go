package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_commitment"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func mapCommitmentToModel(ctx context.Context, c *models.CommitmentExternal, id types.String, state *datasource_commitment.CommitmentModel) diag.Diagnostics {
	state.Id = id
	state.Name = types.StringPointerValue(c.Name)
	state.Currency = types.StringPointerValue(c.Currency)
	state.CloudProvider = mapEnumPointerValue(c.CloudProvider)
	state.CreateTime = types.Int64PointerValue(c.CreateTime)
	state.UpdateTime = types.Int64PointerValue(c.UpdateTime)
	state.TotalCommitmentValue = float64DecimalPointer(c.TotalCommitmentValue)
	state.TotalCurrentAttainment = float64DecimalPointer(c.TotalCurrentAttainment)
	state.TotalForecastValue = float64DecimalPointer(c.TotalForecastValue)
	state.TotalMarketplaceSpend = float64DecimalPointer(c.TotalMarketplaceSpend)
	state.StartDate = timePointerToString(c.StartDate)
	state.EndDate = timePointerToString(c.EndDate)
	periods, diags := mapCommitmentPeriods(ctx, c.Periods)
	state.Periods = periods
	return diags
}

func mapCommitmentPeriods(ctx context.Context, periods *[]models.CommitmentPeriod) (types.List, diag.Diagnostics) {
	rows := sliceFromPointer(periods)
	elem := datasource_commitment.PeriodsValue{}
	return buildObjectList(elem.Type(ctx), elem.AttributeTypes(ctx), len(rows), func(i int) (map[string]attr.Value, diag.Diagnostics) {
		p := rows[i]
		return map[string]attr.Value{
			"cash_attainment":              float64DecimalPointer(p.CashAttainment),
			"commitment_value":             float64DecimalPointer(p.CommitmentValue),
			"end_date":                     timePointerToString(p.EndDate),
			"forecast_value":               float64DecimalPointer(p.ForecastValue),
			"marketplace_limit_amount":     float64DecimalPointer(p.MarketplaceLimitAmount),
			"marketplace_limit_percentage": float64DecimalPointer(p.MarketplaceLimitPercentage),
			"marketplace_spend":            float64DecimalPointer(p.MarketplaceSpend),
			"rollover_from_prev_period":    float64DecimalPointer(p.RolloverFromPrevPeriod),
			"shortfall_rollover":           float64DecimalPointer(p.ShortfallRollover),
			"start_date":                   timePointerToString(p.StartDate),
		}, nil
	}, datasource_commitment.NewPeriodsValue)
}

func commitmentItemTerraformValue(ctx context.Context, item *models.CommitmentExternalListItem, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	c := models.CommitmentExternal{
		CloudProvider:          (*models.CommitmentExternalCloudProvider)(item.CloudProvider),
		CreateTime:             item.CreateTime,
		Currency:               item.Currency,
		EndDate:                item.EndDate,
		Name:                   item.Name,
		Periods:                item.Periods,
		StartDate:              item.StartDate,
		TotalCommitmentValue:   item.TotalCommitmentValue,
		TotalCurrentAttainment: item.TotalCurrentAttainment,
		TotalForecastValue:     item.TotalForecastValue,
		TotalMarketplaceSpend:  item.TotalMarketplaceSpend,
		UpdateTime:             item.UpdateTime,
	}
	var model datasource_commitment.CommitmentModel
	diags := mapCommitmentToModel(ctx, &c, types.StringPointerValue(item.Id), &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model, attrTypes)
	diags.Append(d...)
	return tv, diags
}
