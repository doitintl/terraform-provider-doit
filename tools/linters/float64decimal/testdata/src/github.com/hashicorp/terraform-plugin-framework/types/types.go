// Stub types package for analysistest.
package types

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

type Float64 = basetypes.Float64Value
type List = basetypes.ListValue

var Float64Type = basetypes.Float64Type{}
var StringType = basetypes.StringType{}

func Float64Value(v float64) Float64         { return basetypes.NewFloat64Value(v) }
func Float64PointerValue(v *float64) Float64 { return basetypes.NewFloat64PointerValue(v) }
func Float64Null() Float64                   { return basetypes.NewFloat64Null() }

func ListValueFrom(ctx context.Context, elementType attr.Type, elements any) List { return List{} }
func SetValueFrom(ctx context.Context, elementType attr.Type, elements any) List  { return List{} }
func MapValueFrom(ctx context.Context, elementType attr.Type, elements any) List  { return List{} }
