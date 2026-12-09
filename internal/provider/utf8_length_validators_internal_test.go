package provider

import (
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_alert"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// TestGeneratedStringLengthValidatorsCountCharacters checks that the length
// limit of a generated string attribute counts characters, not bytes. The
// spec's minLength/maxLength are in characters, so a name of 64 multi-byte
// characters fits doit_alert.name (maxLength 64) even though it is 192 bytes.
func TestGeneratedStringLengthValidatorsCountCharacters(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	nameAttr, ok := resource_alert.AlertResourceSchema(ctx).Attributes["name"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("name attribute is not a StringAttribute")
	}

	tests := []struct {
		name        string
		value       string
		expectError bool
	}{
		{"empty rejected", "", true},
		{"64 ASCII characters accepted", strings.Repeat("a", 64), false},
		{"65 ASCII characters rejected", strings.Repeat("a", 65), true},
		{"64 multibyte characters accepted", strings.Repeat("あ", 64), false},
		{"65 multibyte characters rejected", strings.Repeat("あ", 65), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			hasError := false
			for _, v := range nameAttr.Validators {
				resp := &validator.StringResponse{}
				v.ValidateString(ctx, validator.StringRequest{
					Path:        path.Root("name"),
					ConfigValue: types.StringValue(tt.value),
				}, resp)
				hasError = hasError || resp.Diagnostics.HasError()
			}
			if hasError != tt.expectError {
				t.Errorf("hasError = %v, want %v", hasError, tt.expectError)
			}
		})
	}
}
