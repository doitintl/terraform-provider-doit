package provider

import (
	"math/big"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// Helpers shared by the Cloud Diagrams data sources (doit_cloud_diagrams_*).

// mapEnumPointerValue converts a typed enum pointer to types.String.
// Works for any ~string enum type.
func mapEnumPointerValue[T ~string](v *T) basetypes.StringValue {
	if v != nil {
		return types.StringValue(string(*v))
	}
	return types.StringNull()
}

// intPtrToInt64Ptr converts *int to *int64.
func intPtrToInt64Ptr(v *int) *int64 {
	if v == nil {
		return nil
	}
	return new(int64(*v))
}

// ssFloat32PtrToBigFloat converts a *float32 to a NumberValue via big.Float.
func ssFloat32PtrToBigFloat(v *float32) basetypes.NumberValue {
	if v == nil {
		return types.NumberNull()
	}
	return types.NumberValue(new(big.Float).SetFloat64(float64(*v)))
}
