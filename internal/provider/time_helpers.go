package provider

import (
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/oapi-codegen/nullable"
)

// preserveRFC3339Timestamp keeps the exact spelling of a configured instant,
// including its offset and trailing fractional zeros. For a UTC fallback,
// pass api.UTC() after resolving any optional value.
func preserveRFC3339Timestamp(prior types.String, api time.Time) types.String {
	if !prior.IsNull() && !prior.IsUnknown() {
		if parsed, err := time.Parse(time.RFC3339Nano, prior.ValueString()); err == nil && parsed.Equal(api) {
			return prior
		}
	}
	return apiTimestamp(api)
}

func preserveRFC3339TimestampPointer(prior types.String, api *time.Time) types.String {
	if api == nil {
		return types.StringNull()
	}
	return preserveRFC3339Timestamp(prior, *api)
}

func preserveRFC3339TimestampNullable(prior types.String, api nullable.Nullable[time.Time]) types.String {
	return preserveRFC3339TimestampPointer(prior, nullableToPointer(api))
}

// apiTimestamp keeps the API offset and fractional seconds.
func apiTimestamp(t time.Time) types.String {
	return types.StringValue(t.Format(time.RFC3339Nano))
}

func apiTimePointer(t *time.Time) types.String {
	return preserveRFC3339TimestampPointer(types.StringNull(), t)
}

func apiTimeNullable(t nullable.Nullable[time.Time]) types.String {
	return preserveRFC3339TimestampNullable(types.StringNull(), t)
}

// nullableTimeToString and timePointerToString format optional timestamps in UTC.
func nullableTimeToString(n nullable.Nullable[time.Time]) types.String {
	return timePointerToString(nullableToPointer(n))
}

func timePointerToString(t *time.Time) types.String {
	if t == nil {
		return types.StringNull()
	}
	return apiTimestamp(t.UTC())
}

// apiTimeWholeSeconds preserves the API offset and the historical precision
// of label and annotation list items.
func apiTimeWholeSeconds(t *time.Time) types.String {
	if t == nil {
		return types.StringNull()
	}
	return types.StringValue(t.Format(time.RFC3339)) //nolint:forbidigo // preserve whole seconds
}
