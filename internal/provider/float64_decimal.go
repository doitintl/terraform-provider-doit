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

// The helpers in this file convert API floats to Float64 values that hold the
// number the way Terraform holds the shortest decimal form of it: as a number
// literal in configuration or a number in the state file, parsed at 512-bit
// precision (the precision of cty.ParseNumberVal).
//
// types.Float64Value and types.Float64PointerValue keep the binary float64
// instead (types.ListValueFrom does the same for each element), and 0.3 as a
// float64 is not equal to the 0.3 a configuration holds. The refresh cycle does
// not notice, because the state file normalizes the value, but the plan that
// imports a resource still holds the value from Read and shows an update, and an
// expression such as value == 0.3 on a data source attribute is false.
//
// The float64decimal linter flags the framework constructors in provider code;
// map every API float with these helpers.

// float64Decimal converts an API float to a Float64 that equals the
// configuration literal of the same number.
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
