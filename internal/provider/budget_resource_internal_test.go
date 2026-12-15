package provider

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The same API response should preserve the planned metric during a write
// and expose the resource default on refresh. An unknown allow_growth must
// resolve to the resource default even during a write.
func TestBudgetResource_WriteOverlayAndRefresh(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	const body = `{"id":"budget-1","name":"budget","currency":"USD","type":"recurring",
		"timeInterval":"month","startPeriod":1759276800000,"amount":100,
		"currentPeriodAmount":125,"scopes":[{"id":"allocation_rule","type":"allocation_rule","values":["alloc-1"]}]}`
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case http.MethodPost:
			writeJSON(w, http.StatusCreated, body)
		case http.MethodPatch, http.MethodGet:
			writeJSON(w, http.StatusOK, body)
		default:
			t.Errorf("unexpected method %s", req.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	r := &budgetResource{client: newTestAPIClient(t, server)}
	sch := resourceSchemaForTest(ctx, r)
	values := map[string]attr.Value{
		"name":                  types.StringValue("budget"),
		"currency":              types.StringValue("USD"),
		"type":                  types.StringValue("recurring"),
		"time_interval":         types.StringValue("month"),
		"start_period":          types.Int64Value(1759276800000),
		"scopes":                newTestBudgetPlan(t).Scopes,
		"amount":                float64Decimal(100),
		"metric":                types.StringValue("amortized_cost"),
		"growth_per_period":     float64Decimal(0),
		"allow_growth":          types.BoolUnknown(),
		"current_period_amount": types.Float64Unknown(),
	}

	check := func(op string, state tfsdk.State, metric string, amount float64) {
		t.Helper()
		var got budgetResourceModel
		requireNoDiags(t, op, state.Get(ctx, &got))
		if !got.Amount.Equal(float64Decimal(amount)) {
			t.Errorf("%s: amount = %s, want %g", op, got.Amount, amount)
		}
		if got.Metric.ValueString() != metric || !got.AllowGrowth.Equal(types.BoolValue(false)) ||
			!got.CurrentPeriodAmount.Equal(float64Decimal(125)) || got.Id.ValueString() != "budget-1" {
			t.Errorf("%s: metric=%s (want %q), allow_growth=%s, current_period_amount=%s, id=%s",
				op, got.Metric, metric, got.AllowGrowth, got.CurrentPeriodAmount, got.Id)
		}
	}

	create := resource.CreateResponse{State: tfsdk.State{Schema: sch}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: sch, Raw: budgetResourceRaw(t, sch, values)}}, &create)
	requireNoDiags(t, "Create", create.Diagnostics)
	check("Create", create.State, "amortized_cost", 100)

	values["id"] = types.StringValue("budget-1")
	values["amount"] = float64Decimal(120)
	update := resource.UpdateResponse{State: create.State}
	r.Update(ctx, resource.UpdateRequest{State: create.State, Plan: tfsdk.Plan{Schema: sch, Raw: budgetResourceRaw(t, sch, values)}}, &update)
	requireNoDiags(t, "Update", update.Diagnostics)
	check("Update", update.State, "amortized_cost", 120)

	read := resource.ReadResponse{State: update.State}
	r.Read(ctx, resource.ReadRequest{State: update.State}, &read)
	requireNoDiags(t, "Read", read.Diagnostics)
	check("Read", read.State, "cost", 100)

	state, diags := readTestDataSource(t, NewBudgetDataSource(), server, map[string]tftypes.Value{
		"id": tftypes.NewValue(tftypes.String, "budget-1"),
	})
	requireNoDiags(t, "data source read", diags)
	var data budgetDataSourceModel
	requireNoDiags(t, "data source state", state.Get(ctx, &data))
	if !data.Metric.IsNull() || !data.AllowGrowth.IsNull() || !data.Amount.Equal(float64Decimal(100)) {
		t.Errorf("data source: metric=%s, allow_growth=%s, amount=%s", data.Metric, data.AllowGrowth, data.Amount)
	}
}
