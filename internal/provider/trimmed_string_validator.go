package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// trimmedStringValidator rejects values with leading or trailing
// whitespace: the API trims them, which would otherwise differ from the config.
type trimmedStringValidator struct{}

var _ validator.String = trimmedStringValidator{}

func (v trimmedStringValidator) Description(_ context.Context) string {
	return "value must not have leading or trailing whitespace"
}

func (v trimmedStringValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v trimmedStringValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if value := req.ConfigValue.ValueString(); value != strings.TrimSpace(value) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Value",
			fmt.Sprintf("Attribute %s must not have leading or trailing whitespace, got: %q", req.Path, value),
		)
	}
}
