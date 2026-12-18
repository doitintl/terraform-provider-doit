package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestTrimmedStringValidator(t *testing.T) {
	tests := []struct {
		name    string
		value   types.String
		wantErr bool
	}{
		{"null", types.StringNull(), false},
		{"unknown", types.StringUnknown(), false},
		{"plain", types.StringValue("C0123ABCD"), false},
		{"inner space", types.StringValue("My notification"), false},
		{"leading space", types.StringValue(" a"), true},
		{"trailing newline", types.StringValue("a\n"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &validator.StringResponse{}
			trimmedStringValidator{}.ValidateString(t.Context(), validator.StringRequest{Path: path.Root("name"), ConfigValue: tt.value}, resp)
			if tt.wantErr {
				assertSingleError(t, resp.Diagnostics, "Invalid Value", "name")
			} else if len(resp.Diagnostics) != 0 {
				t.Errorf("unexpected diagnostics: %v", resp.Diagnostics)
			}
		})
	}
}
