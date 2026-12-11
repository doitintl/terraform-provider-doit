package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// TestRequiresReplaceUnlessCaseOnly: a create-only id replaces the resource
// when it names another object, and updates in place when only its case
// changes.
func TestRequiresReplaceUnlessCaseOnly(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	m := requiresReplaceUnlessCaseOnly()
	schemaType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"id": tftypes.String}}
	raw := func(present bool) tftypes.Value {
		if !present {
			return tftypes.NewValue(schemaType, nil)
		}
		return tftypes.NewValue(schemaType, map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "x")})
	}

	tests := []struct {
		name         string
		hasState     bool // false: create
		hasPlan      bool // false: destroy
		state, plan  types.String
		wantReplaces bool
	}{
		{"create", false, true, types.StringNull(), types.StringValue("Contoso-Prod"), false},
		{"destroy", true, false, types.StringValue("contoso-prod"), types.StringNull(), false},
		{"unchanged", true, true, types.StringValue("contoso-prod"), types.StringValue("contoso-prod"), false},
		{"case only, upper", true, true, types.StringValue("contoso-prod"), types.StringValue("Contoso-Prod"), false},
		{"case only, lower", true, true, types.StringValue("Contoso-Prod"), types.StringValue("contoso-prod"), false},
		{"other id", true, true, types.StringValue("contoso-prod"), types.StringValue("contoso-dev"), true},
		{"other id differing in case too", true, true, types.StringValue("contoso-prod"), types.StringValue("Contoso-Dev"), true},
		{"unknown plan", true, true, types.StringValue("contoso-prod"), types.StringUnknown(), true},
		{"null stored value", true, true, types.StringNull(), types.StringValue("contoso-prod"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := planmodifier.StringRequest{
				State:       tfsdk.State{Raw: raw(tt.hasState)},
				Plan:        tfsdk.Plan{Raw: raw(tt.hasPlan)},
				Config:      tfsdk.Config{Raw: raw(tt.hasPlan)},
				StateValue:  tt.state,
				PlanValue:   tt.plan,
				ConfigValue: tt.plan,
			}
			resp := &planmodifier.StringResponse{PlanValue: tt.plan}
			m.PlanModifyString(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if resp.RequiresReplace != tt.wantReplaces {
				t.Errorf("RequiresReplace = %v, want %v", resp.RequiresReplace, tt.wantReplaces)
			}
			if !resp.PlanValue.Equal(tt.plan) {
				t.Errorf("PlanValue = %v, want it unchanged (%v)", resp.PlanValue, tt.plan)
			}
		})
	}
}
