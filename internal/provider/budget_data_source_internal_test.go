package provider

import (
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budget"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budgets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestBudgetDataSource_APIDefaults(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	api := newTestBudgetAPI(nil)
	api.Rollover = &models.BudgetRollover{Enabled: false, Limit: 3}
	api.Recipients = &[]string{"b@example.com", "a@example.com"}
	api.Scopes = []models.ExternalConfigFilter{
		{Id: "env", Type: "label"},
		{Id: "team", Type: "label", IncludeNull: new(true), CaseInsensitive: new(false), Values: &[]string{"api"}},
	}
	var data budgetDataSourceModel
	readDataSourceFixture(t, NewBudgetDataSource(), "budget-1", api, &data)
	if !data.Description.IsNull() || !data.AllowGrowth.IsNull() || !data.GrowthPerPeriod.IsNull() ||
		!data.Metric.IsNull() || !data.UsePrevSpend.IsNull() {
		t.Errorf("want omitted fields to remain null, got %+v", data.BudgetModel)
	}
	if !data.Rollover.Enabled.Equal(types.BoolValue(false)) || data.Rollover.Limit.ValueInt64() != 3 {
		t.Errorf("disabled rollover lost: %s, %s", data.Rollover.Enabled, data.Rollover.Limit)
	}
	if !data.Recipients.Equal(testStrings(t, "b@example.com", "a@example.com")) {
		t.Errorf("unexpected recipient order: %s", data.Recipients)
	}
	var resource budgetResourceModel
	requireNoDiags(t, "resource", mapBudgetToModel(ctx, api, &resource))
	if !resource.Rollover.IsNull() || !resource.Description.Equal(types.StringValue("")) || !resource.AllowGrowth.Equal(types.BoolValue(false)) ||
		!resource.GrowthPerPeriod.Equal(float64Decimal(0)) || resource.Metric.ValueString() != "cost" || !resource.UsePrevSpend.Equal(types.BoolValue(false)) {
		t.Errorf("unexpected resource defaults: %+v", resource.BudgetModel)
	}

	var scopes []datasource_budget.ScopesValue
	requireNoDiags(t, "scopes", data.Scopes.ElementsAs(ctx, &scopes, false))
	if len(scopes) != 2 || !scopes[0].CaseInsensitive.IsNull() || !scopes[0].IncludeNull.IsNull() || !scopes[0].Values.Equal(testStrings(t)) ||
		!scopes[1].IncludeNull.Equal(types.BoolValue(true)) || !scopes[1].CaseInsensitive.Equal(types.BoolValue(false)) || !scopes[1].Values.Equal(testStrings(t, "api")) {
		t.Errorf("unexpected scopes: %s", data.Scopes)
	}
	var list budgetsDataSourceModel
	readDataSourceFixture(t, NewBudgetsDataSource(), "", map[string]any{"budgets": []models.BudgetListItem{
		{Id: api.Id, BudgetName: &api.Name, Scopes: &api.Scopes}, {Id: new("budget-2")},
	}}, &list)
	var items []datasource_budgets.BudgetsValue
	requireNoDiags(t, "budgets", list.Budgets.ElementsAs(ctx, &items, false))
	if len(items) != 2 || items[0].BudgetName.ValueString() != "budget" || items[1].Scopes.IsNull() || len(items[1].Scopes.Elements()) != 0 {
		t.Fatalf("unexpected budgets: %s", list.Budgets)
	}
	got, err := items[0].Scopes.ToTerraformValue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want, err := data.Scopes.ToTerraformValue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(want) {
		t.Errorf("summary scopes = %s, want %s", got, want)
	}
}

func TestBudgetDataSource_ExplicitValues(t *testing.T) {
	t.Parallel()
	api := newTestBudgetAPI(nil)
	api.AllowGrowth = new(false)
	api.UsePrevSpend = new(true)
	api.Description = new("")
	api.GrowthPerPeriod = new(0.0)
	api.Metric = new("usage")
	var data budgetDataSourceModel
	readDataSourceFixture(t, NewBudgetDataSource(), "budget-1", api, &data)
	if !data.Description.Equal(types.StringValue("")) || !data.AllowGrowth.Equal(types.BoolValue(false)) ||
		!data.GrowthPerPeriod.Equal(float64Decimal(0)) || data.Metric.ValueString() != "usage" || !data.UsePrevSpend.Equal(types.BoolValue(true)) || !data.Rollover.IsNull() {
		t.Errorf("explicit API values lost: %+v", data.BudgetModel)
	}
}
