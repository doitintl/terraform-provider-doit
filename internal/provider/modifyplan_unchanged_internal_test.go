package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// TestPlanPriorStateWhenOnlyUnconfiguredUnknowns covers the decision table of
// the plan against the prior state: only an unknown on an attribute the
// configuration omits is explained away.
func TestPlanPriorStateWhenOnlyUnconfiguredUnknowns(t *testing.T) {
	t.Parallel()

	s := schema.Schema{Attributes: map[string]schema.Attribute{
		"name":        schema.StringAttribute{Required: true},
		"window":      schema.StringAttribute{Optional: true, Computed: true},
		"etag":        schema.StringAttribute{Computed: true},
		"update_time": schema.StringAttribute{Computed: true},
	}}
	objType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"name": tftypes.String, "window": tftypes.String, "etag": tftypes.String, "update_time": tftypes.String,
	}}
	unknown := tftypes.UnknownValue
	object := func(name, window, etag, updateTime any) tftypes.Value {
		return tftypes.NewValue(objType, map[string]tftypes.Value{
			"name":        tftypes.NewValue(tftypes.String, name),
			"window":      tftypes.NewValue(tftypes.String, window),
			"etag":        tftypes.NewValue(tftypes.String, etag),
			"update_time": tftypes.NewValue(tftypes.String, updateTime),
		})
	}
	null := tftypes.NewValue(objType, nil)
	stored := object("a", "rolling", "e1", "t1")

	cases := []struct {
		name                string
		config, state, plan tftypes.Value
		want                tftypes.Value
	}{
		{"create", object("a", nil, nil, nil), null, object("a", unknown, unknown, unknown), object("a", unknown, unknown, unknown)},
		{"destroy", null, stored, null, null},
		{"no change", object("a", nil, nil, nil), stored, stored, stored},
		{
			"only the computed attributes the configuration omits are unknown",
			object("a", nil, nil, nil), stored, object("a", "rolling", unknown, unknown), stored,
		},
		{
			"a configured value changed",
			object("b", nil, nil, nil), stored, object("b", "rolling", unknown, unknown), object("b", "rolling", unknown, unknown),
		},
		{
			"an omitted attribute plans another known value",
			object("a", nil, nil, nil), stored, object("a", "interval", unknown, unknown), object("a", "interval", unknown, unknown),
		},
		{
			"an omitted attribute plans unknown with others unchanged",
			object("a", nil, nil, nil), stored, object("a", unknown, unknown, unknown), stored,
		},
		{
			"a configured attribute is unknown (a reference)",
			object("a", unknown, nil, nil), stored, object("a", unknown, unknown, unknown), object("a", unknown, unknown, unknown),
		},
		{
			"a configured value equal to the stored one",
			object("a", "rolling", nil, nil), stored, object("a", "rolling", unknown, unknown), stored,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: s, Raw: tc.config},
				State:  tfsdk.State{Schema: s, Raw: tc.state},
				Plan:   tfsdk.Plan{Schema: s, Raw: tc.plan},
			}
			resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: tc.plan.Copy()}}

			planPriorStateWhenOnlyUnconfiguredUnknowns(req, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if !resp.Plan.Raw.Equal(tc.want) {
				t.Errorf("plan = %s, want %s", resp.Plan.Raw, tc.want)
			}
		})
	}
}
