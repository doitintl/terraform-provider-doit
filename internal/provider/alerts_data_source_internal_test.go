package provider

import (
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alerts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestAlertsDataSource_Read(t *testing.T) {
	ctx := t.Context()

	emptyWs := ""
	apiChannels := &[]models.AlertSlackChannel{
		{
			Id:        "C11111",
			Workspace: new("my-ws"),
			Shared:    nil, // workspace channel with omitted shared
		},
		{
			Id:        "C22222",
			Workspace: &emptyWs, // shared channel with empty workspace string
			Shared:    new(true),
		},
	}

	var data alertsDataSourceModel
	alerts := []models.AlertListItem{
		{
			Id: new("a"), Name: "first", Owner: new("owner@example.com"),
			CreateTime: new(int64(100)), UpdateTime: new(int64(200)), LastAlerted: valueToNullable(int64(150)),
			Recipients: &[]string{"ops@example.com"}, RecipientsSlackChannels: apiChannels,
			Config: &models.AlertConfig{
				Metric: models.MetricConfig{Type: "basic", Value: "cost"},
				Scopes: &[]models.ExternalScopeFilter{{Id: "key", Type: "label", Values: &[]string{"foo"}}},
			},
		},
		{Id: new("b"), Name: "second"},
	}
	readDataSourceFixture(t, NewAlertsDataSource(), "", map[string]any{"alerts": alerts}, &data)
	var items []datasource_alerts.AlertsValue
	requireNoDiags(t, "alerts", data.Alerts.ElementsAs(ctx, &items, false))
	if len(items) != 2 {
		t.Fatalf("got %d alerts, want two", len(items))
	}
	if items[0].Id.ValueString() != "a" || items[0].Owner.ValueString() != "owner@example.com" || items[0].Config.Metric.Value.ValueString() != "cost" ||
		items[1].Id.ValueString() != "b" || !items[1].Owner.IsNull() || !items[1].Config.IsNull() {
		t.Errorf("unexpected alerts: %s", data.Alerts)
	}
	if items[0].Name.ValueString() != "first" || items[0].CreateTime.ValueInt64() != 100 ||
		items[0].UpdateTime.ValueInt64() != 200 || items[0].LastAlerted.ValueInt64() != 150 ||
		!items[0].Recipients.Equal(testStrings(t, "ops@example.com")) || !items[1].LastAlerted.IsNull() {
		t.Errorf("alert list metadata or recipients lost: %s", data.Alerts)
	}
	var scopes []datasource_alerts.ScopesValue
	requireNoDiags(t, "scopes", items[0].Config.Scopes.ElementsAs(ctx, &scopes, false))
	if len(scopes) != 1 || !scopes[0].IncludeNull.IsNull() || !scopes[0].CaseInsensitive.IsNull() || !scopes[0].Values.Equal(testStrings(t, "foo")) {
		t.Errorf("unexpected scopes: %s", items[0].Config.Scopes)
	}
	if !items[1].Recipients.Equal(testStrings(t)) || !items[1].RecipientsSlackChannels.Equal(types.ListValueMust(datasource_alerts.RecipientsSlackChannelsValue{}.Type(ctx), nil)) {
		t.Errorf("missing recipients should be empty lists: %s", data.Alerts)
	}
	var channels []datasource_alerts.RecipientsSlackChannelsValue
	diags := items[0].RecipientsSlackChannels.ElementsAs(ctx, &channels, false)
	if diags.HasError() {
		t.Fatalf("ElementsAs failed: %v", diags)
	}

	if len(channels) != 2 {
		t.Fatalf("expected 2 channels, got %d", len(channels))
	}

	// Channel 0: workspace channel should normalize nil Shared to false
	if channels[0].Shared.IsNull() {
		t.Errorf("channel 0: expected shared to be false, got null")
	} else if channels[0].Shared.ValueBool() != false {
		t.Errorf("channel 0: expected shared to be false, got %v", channels[0].Shared.ValueBool())
	}

	// Channel 1: shared channel should normalize empty string Workspace to null
	if !channels[1].Workspace.IsNull() {
		t.Errorf("channel 1: expected workspace to be null, got %v", channels[1].Workspace)
	}
}
