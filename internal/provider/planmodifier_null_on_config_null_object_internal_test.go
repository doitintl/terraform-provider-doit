package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestUseNullForUnknownObjectWhenConfigNull(t *testing.T) {
	ctx := t.Context()
	attrTypes := map[string]attr.Type{"name": types.StringType}
	object := func(name string) types.Object {
		return types.ObjectValueMust(attrTypes, map[string]attr.Value{"name": types.StringValue(name)})
	}
	null := types.ObjectNull(attrTypes)
	unknown := types.ObjectUnknown(attrTypes)

	tests := []struct {
		name   string
		config types.Object
		state  types.Object
		plan   types.Object
		want   types.Object
	}{
		// The configuration omits the block.
		{"create, omitted", null, null, unknown, types.ObjectNull(attrTypes)},
		{"update of another attribute, omitted, stored", null, object("stored"), unknown, types.ObjectNull(attrTypes)},
		{"no other change, omitted, stored", null, object("stored"), object("stored"), types.ObjectNull(attrTypes)},
		{"update of another attribute, omitted, nothing stored", null, null, unknown, types.ObjectNull(attrTypes)},
		// The configuration sets the block: left alone.
		{"create, configured", object("new"), null, object("new"), object("new")},
		{"update, configured, differs from state", object("new"), object("stored"), object("new"), object("new")},
		// An unknown configuration (a reference) stays unknown.
		{"create, unknown", unknown, null, unknown, types.ObjectUnknown(attrTypes)},
		{"update, unknown", unknown, object("stored"), unknown, types.ObjectUnknown(attrTypes)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := planmodifier.ObjectRequest{ConfigValue: tt.config, StateValue: tt.state, PlanValue: tt.plan}
			resp := &planmodifier.ObjectResponse{PlanValue: tt.plan}
			useNullForUnknownObjectWhenConfigNull().PlanModifyObject(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if !resp.PlanValue.Equal(tt.want) {
				t.Errorf("plan = %v, want %v", resp.PlanValue, tt.want)
			}
		})
	}
}
