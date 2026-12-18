package provider

import (
	"math/big"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestPlanVolatileAttributesUnknownOnUpdate(t *testing.T) {
	s := schema.Schema{Attributes: map[string]schema.Attribute{
		"name":        schema.StringAttribute{Required: true},
		"etag":        schema.StringAttribute{Computed: true},
		"update_time": schema.StringAttribute{Computed: true},
		"modified":    schema.Int64Attribute{Computed: true},
		"utilization": schema.Float64Attribute{Computed: true},
	}}
	objType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"name": tftypes.String, "etag": tftypes.String, "update_time": tftypes.String,
		"modified": tftypes.Number, "utilization": tftypes.Number,
	}}
	unknown := tftypes.UnknownValue
	object := func(name, etag, updateTime, modified, utilization any) tftypes.Value {
		return tftypes.NewValue(objType, map[string]tftypes.Value{
			"name":        tftypes.NewValue(tftypes.String, name),
			"etag":        tftypes.NewValue(tftypes.String, etag),
			"update_time": tftypes.NewValue(tftypes.String, updateTime),
			"modified":    tftypes.NewValue(tftypes.Number, modified),
			"utilization": tftypes.NewValue(tftypes.Number, utilization),
		})
	}
	null := tftypes.NewValue(objType, nil)
	stored := object("a", "e1", "t1", big.NewFloat(1700), big.NewFloat(0.5))

	tests := []struct {
		name        string
		state, plan tftypes.Value
		want        tftypes.Value
	}{
		{"create", null, object("a", unknown, unknown, unknown, unknown), object("a", unknown, unknown, unknown, unknown)},
		{"destroy", stored, null, null},
		{"no change", stored, object("a", "e1", "t1", big.NewFloat(1700), big.NewFloat(0.5)), object("a", "e1", "t1", big.NewFloat(1700), big.NewFloat(0.5))},
		{"update with stored metadata", stored, object("b", "e1", "t1", big.NewFloat(1700), big.NewFloat(0.5)), object("b", unknown, unknown, unknown, unknown)},
		{"update already unknown", stored, object("b", unknown, unknown, unknown, unknown), object("b", unknown, unknown, unknown, unknown)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := resource.ModifyPlanRequest{
				State: tfsdk.State{Schema: s, Raw: tt.state},
				Plan:  tfsdk.Plan{Schema: s, Raw: tt.plan},
			}
			resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: tt.plan.Copy()}}

			planVolatileAttributesUnknownOnUpdate(t.Context(), req, resp, path.Root("etag"), path.Root("update_time"), path.Root("modified"), path.Root("utilization"))

			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if !resp.Plan.Raw.Equal(tt.want) {
				t.Errorf("plan = %s, want %s", resp.Plan.Raw, tt.want)
			}
		})
	}
}

// A clearing modifier can change an otherwise unchanged plan. At that point
// Terraform still proposes the old server metadata. Exercise the resources'
// own ModifyPlan methods to check exactly which fields they invalidate.
func TestModifyPlanAfterClearing(t *testing.T) {
	const (
		metric       = `"name":"cost","formula":"A","variables":[{"allocation_id":"a","metric":{"type":"basic","value":"cost"}}]`
		user         = `"user_id":"u","name":"test"`
		customer     = `"name":"test","destinations":{"emails":["a@example.com"],"slack_channels":[],"teams_channels":[]}`
		both         = `,"settings":{"credit_utilization":{},"cloud_incidents":{}}`
		one          = `,"settings":{"credit_utilization":{}}`
		subscription = `"recipients":{"emails":["a@example.com"],"slack_channels":[]},"subscriptions":[{
   "type":"report-subscription","source":{"id":"report"},
   "schedule":{"frequency":"Weekly","start_date":"2030-01-07T00:00:00Z","time":"2030-01-07T08:00:00Z","time_zone":"UTC"}`
	)
	for _, tc := range []struct {
		name                    string
		resource                resource.ResourceWithModifyPlan
		before, config, planned string
		volatile                string
	}{
		{"service account", &serviceAccountResource{}, `"name":"test","description":"old","permissions":["budgetsReadOnly"]`, `"name":"test"`, `"name":"test","description":"","permissions":[]`, "update_time"},
		{"custom metric", &customMetricResource{}, metric + `,"decimals":{"min":0,"max":2}`, metric, metric, "update_time"},
		{"user notification", &userNotificationResource{}, user + both, user + one, user + one, "update_time"},
		{"customer notification", &customerNotificationResource{}, customer + both, customer + one, customer + one, "update_time"},
		{"customer subscription", &customerSubscriptionResource{}, subscription + `,"attachments":["pdf"]}]`, subscription + `}]`, subscription + `,"attachments":[]}]`, "name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s := resourceSchemaForTest(ctx, tc.resource)
			typ := s.Type().TerraformType(ctx)
			value := func(fields string) tftypes.Value {
				t.Helper()
				raw, err := tfprotov6.DynamicValue{JSON: []byte("{" + fields + "}")}.Unmarshal(typ)
				if err != nil {
					t.Fatal(err)
				}
				return raw
			}
			metadata := `,"etag":"prior","` + tc.volatile + `":"2025-01-01T00:00:00Z"`
			for _, update := range []bool{false, true} {
				stored := tc.planned
				if update {
					stored = tc.before
				}
				req := resource.ModifyPlanRequest{
					State:  tfsdk.State{Schema: s, Raw: value(stored + metadata)},
					Plan:   tfsdk.Plan{Schema: s, Raw: value(tc.planned + metadata)},
					Config: tfsdk.Config{Schema: s, Raw: value(tc.config)},
				}
				resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: req.Plan.Raw.Copy()}}
				tc.resource.ModifyPlan(ctx, req, resp)
				if len(resp.Diagnostics) != 0 || len(resp.RequiresReplace) != 0 {
					t.Fatalf("update=%v: diagnostics %v, replace %v", update, resp.Diagnostics, resp.RequiresReplace)
				}
				want := value(tc.planned + metadata)
				if update {
					var fields map[string]tftypes.Value
					if err := want.As(&fields); err != nil {
						t.Fatal(err)
					}
					for _, name := range []string{"etag", tc.volatile} {
						fields[name] = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
					}
					want = tftypes.NewValue(typ, fields)
				}
				if !resp.Plan.Raw.Equal(want) {
					t.Errorf("update=%v: plan = %s, want %s", update, resp.Plan.Raw, want)
				}
			}
		})
	}
}
