package provider

import (
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alert"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestAlertDataSource_Read_SlackNormalization(t *testing.T) {
	ctx := t.Context()
	emptyWs := ""
	apiAlert := &models.Alert{
		Id:   new("alert-123"),
		Name: "Test Alert",
		RecipientsSlackChannels: &[]models.AlertSlackChannel{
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
		},
	}

	var state alertDataSourceModel
	readDataSourceFixture(t, NewAlertDataSource(), "alert-123", apiAlert, &state)
	if !state.Config.IsNull() {
		t.Errorf("missing config = %v, want null", state.Config)
	}
	var channels []datasource_alert.RecipientsSlackChannelsValue
	diags := state.RecipientsSlackChannels.ElementsAs(ctx, &channels, false)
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

func TestAlertDataSource_ScopeFlags(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	api := &models.Alert{
		Id: new("alert-1"),
		Config: &models.AlertConfig{
			Scopes: &[]models.ExternalScopeFilter{
				{Id: "team", Type: "label"},
				{Id: "env", Type: "label", IncludeNull: new(false), CaseInsensitive: new(true)},
			},
			IgnoreValuesRange: valueToNullable(models.AlertIgnoreValuesRange{LowerBound: 0.3, UpperBound: 0.8}),
		},
	}
	var data alertDataSourceModel
	readDataSourceFixture(t, NewAlertDataSource(), "alert-1", api, &data)
	var scopes []datasource_alert.ScopesValue
	requireNoDiags(t, "scopes", data.Config.Scopes.ElementsAs(ctx, &scopes, false))
	if len(scopes) != 2 || !scopes[0].IncludeNull.IsNull() || !scopes[0].CaseInsensitive.IsNull() ||
		!scopes[1].IncludeNull.Equal(types.BoolValue(false)) || !scopes[1].CaseInsensitive.Equal(types.BoolValue(true)) {
		t.Errorf("unexpected scope flags: %s", data.Config.Scopes)
	}
	bounds := data.Config.IgnoreValuesRange
	if !bounds.LowerBound.Equal(float64Decimal(0.3)) || !bounds.UpperBound.Equal(float64Decimal(0.8)) {
		t.Errorf("ignore_values_range = %s to %s", bounds.LowerBound, bounds.UpperBound)
	}
}
