package provider

import (
	"context"
	"math/big"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The helpers in this file convert an API float to the Float64 Terraform holds
// for the shortest decimal spelling of it (0.3, 12.34, 1e+21): a number literal
// parsed the way cty.ParseNumberVal parses it, at 512-bit precision. The rule is
// the same for every finite float64, and the value converts back to exactly the
// float64 the API returned, so requests built from it do not change.
//
// types.Float64Value and types.Float64PointerValue keep the binary float64
// instead (types.ListValueFrom does the same for each element). The framework
// compares Float64 values at full precision, so 0.3 from Read is not the 0.3 of a
// configuration. A refresh does not notice, because Float64 semantic equality
// keeps the prior value, but an import has none: its plan finds the
// configuration's value different, marks every omitted Optional+Computed
// attribute unknown and plans an update.
//
// One float64 has many decimal spellings, and only one of them can be equal to
// the value Read returns. A configuration that spells a number with more digits
// than the float64 holds (12.3400000000000001, or 1000000000000000128 for the
// float64 whose shortest spelling is 1000000000000000100) still plans an update
// when it is imported. Every float64 up to 2^53 in magnitude that is an integer
// is its own shortest spelling.
//
// The float64decimal linter flags the framework constructors in provider code;
// map every API float with these helpers.

// float64Decimal converts an API float to a Float64 that equals the
// configuration literal of its shortest decimal spelling.
func float64Decimal(v float64) types.Float64 {
	bf, _, err := big.ParseFloat(strconv.FormatFloat(v, 'g', -1, 64), 10, 512, big.ToNearestEven)
	if err != nil {
		// NaN: JSON cannot carry it, so the API never returns it.
		return types.Float64Value(v) //nolint:float64decimal // fallback for a value JSON cannot carry
	}
	// Float64Type.ValueFromTerraform does not use the context.
	val, err := types.Float64Type.ValueFromTerraform(context.Background(), tftypes.NewValue(tftypes.Number, bf))
	if err != nil {
		// ±Inf: JSON cannot carry it either.
		return types.Float64Value(v) //nolint:float64decimal // fallback for a value JSON cannot carry
	}
	f, ok := val.(types.Float64)
	if !ok {
		return types.Float64Value(v) //nolint:float64decimal // unreachable: Float64Type returns types.Float64
	}
	return f
}

// float64DecimalPointer is float64Decimal for an optional API float; nil is null.
func float64DecimalPointer(v *float64) types.Float64 {
	if v == nil {
		return types.Float64Null()
	}
	return float64Decimal(*v)
}

// float64DecimalList converts a list of API floats with float64Decimal. A nil
// slice is a null list and an empty slice an empty list, as with
// types.ListValueFrom.
func float64DecimalList(vals []float64) (types.List, diag.Diagnostics) {
	if vals == nil {
		return types.ListNull(types.Float64Type), nil
	}
	elems := make([]attr.Value, len(vals))
	for i, v := range vals {
		elems[i] = float64Decimal(v)
	}
	return types.ListValue(types.Float64Type, elems)
}
