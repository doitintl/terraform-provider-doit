package float64decimaltest

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func float64Decimal(v float64) types.Float64 { return types.Float64Null() }

type method struct{}

func (method) Float64Value(v float64) types.Float64 { return types.Float64Null() }

func flagged(ctx context.Context, v float64, p *float64, vals []float64) {
	_ = types.Float64Value(v)                                    // want `Float64Value keeps the binary float64, which differs from the decimal Terraform holds for the same literal; use float64Decimal$`
	_ = types.Float64PointerValue(p)                             // want `Float64PointerValue keeps the binary float64, .*; use float64DecimalPointer$`
	_ = basetypes.NewFloat64Value(v)                             // want `NewFloat64Value keeps the binary float64, .*; use float64Decimal$`
	_ = basetypes.NewFloat64PointerValue(p)                      // want `NewFloat64PointerValue keeps the binary float64, .*; use float64DecimalPointer$`
	_ = types.Float64Value(0)                                    // want `Float64Value keeps the binary float64`
	_ = types.ListValueFrom(ctx, types.Float64Type, vals)        // want `ListValueFrom with a Float64 element type keeps the binary float64 of each element`
	_ = types.SetValueFrom(ctx, types.Float64Type, vals)         // want `SetValueFrom with a Float64 element type`
	_ = types.MapValueFrom(ctx, basetypes.Float64Type{}, nil)    // want `MapValueFrom with a Float64 element type`
	_ = basetypes.NewListValueFrom(ctx, types.Float64Type, vals) // want `NewListValueFrom with a Float64 element type`
}

func allowed(ctx context.Context, v float64, strs []string) {
	_ = float64Decimal(v)
	_ = types.Float64Null()
	_ = types.ListValueFrom(ctx, types.StringType, strs)
	_ = method{}.Float64Value(v)
}
