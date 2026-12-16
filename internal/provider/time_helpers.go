package provider

import (
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/oapi-codegen/nullable"
)

// nullableTimeToString formats an optional API timestamp as UTC RFC 3339,
// keeping fractional seconds.
func nullableTimeToString(n nullable.Nullable[time.Time]) types.String {
	if t := nullableToPointer(n); t != nil {
		return types.StringValue(t.UTC().Format(time.RFC3339Nano))
	}
	return types.StringNull()
}

// timePointerToString formats an optional API timestamp as UTC RFC 3339,
// keeping fractional seconds.
func timePointerToString(t *time.Time) types.String {
	if t == nil {
		return types.StringNull()
	}
	return types.StringValue(t.UTC().Format(time.RFC3339Nano))
}

// apiTimeWholeSeconds preserves the API offset and the historical precision
// of label and annotation list items.
func apiTimeWholeSeconds(t *time.Time) types.String {
	if t == nil {
		return types.StringNull()
	}
	return types.StringValue(t.Format(time.RFC3339)) //nolint:forbidigo // preserve whole seconds
}
