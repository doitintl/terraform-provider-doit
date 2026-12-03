// Stub basetypes package for analysistest.
package basetypes

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
)

type Float64Value struct{}
type Float64Type struct{}
type StringType struct{}
type ListValue struct{}

func (Float64Type) String() string { return "Float64Type" }
func (StringType) String() string  { return "StringType" }

func NewFloat64Value(v float64) Float64Value         { return Float64Value{} }
func NewFloat64PointerValue(v *float64) Float64Value { return Float64Value{} }
func NewFloat64Null() Float64Value                   { return Float64Value{} }

func NewListValueFrom(ctx context.Context, elementType attr.Type, elements any) ListValue {
	return ListValue{}
}
