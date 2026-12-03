package provider

import (
	"context"
	"fmt"
	"math/big"
	"strconv"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_allocation"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// convertSplitsToModels converts a known splits list to the API model. The API
// replaces the stored splits with the list it receives, so an Optional+Computed
// field that is null or unknown is left out of its split: none of them is ever
// filled in by the API.
func convertSplitsToModels(ctx context.Context, list basetypes.ListValue) ([]models.AllocationSplit, diag.Diagnostics) {
	var diags diag.Diagnostics
	var planSplits []resource_allocation.SplitsValue
	diags.Append(list.ElementsAs(ctx, &planSplits, false)...)
	if diags.HasError() {
		return nil, diags
	}

	result := make([]models.AllocationSplit, 0, len(planSplits))
	for _, planSplit := range planSplits {
		split := models.AllocationSplit{
			Mode: models.AllocationSplitMode(planSplit.Mode.ValueString()),
			Origin: models.AllocationSplitOrigin{
				Type: models.AllocationSplitOriginType(planSplit.Origin.OriginType.ValueString()),
			},
			Targets: []models.AllocationSplitTarget{},
		}
		if !planSplit.Driver.IsNull() && !planSplit.Driver.IsUnknown() {
			split.Driver = &models.AllocationSplitDriver{
				Type:  models.AllocationSplitDriverType(planSplit.Driver.DriverType.ValueString()),
				Value: planSplit.Driver.Value.ValueString(),
			}
		}
		if !planSplit.Origin.Id.IsNull() && !planSplit.Origin.Id.IsUnknown() {
			split.Origin.Id = planSplit.Origin.Id.ValueStringPointer()
		}

		var planTargets []resource_allocation.TargetsValue
		diags.Append(planSplit.Targets.ElementsAs(ctx, &planTargets, false)...)
		if diags.HasError() {
			return nil, diags
		}
		for _, planTarget := range planTargets {
			target := models.AllocationSplitTarget{
				Type: models.AllocationSplitTargetType(planTarget.TargetsType.ValueString()),
			}
			if !planTarget.Id.IsNull() && !planTarget.Id.IsUnknown() {
				target.Id = planTarget.Id.ValueStringPointer()
			}
			if !planTarget.Value.IsNull() && !planTarget.Value.IsUnknown() {
				target.Value = planTarget.Value.ValueFloat64Pointer()
			}
			split.Targets = append(split.Targets, target)
		}
		result = append(result, split)
	}
	return result, diags
}

// toAllocationSplitsListValue maps the API splits to the resource model. The API
// omits splits when an allocation has none. A group maps that to [], the value
// the clearing modifier plans for an omitted attribute. A single allocation maps
// it to null: it cannot carry splits, and the rule/splits conflict validator must
// accept the configuration generated from its state.
func toAllocationSplitsListValue(ctx context.Context, apiSplits *[]models.AllocationSplit, isGroup bool) (basetypes.ListValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	elemType := resource_allocation.SplitsValue{}.Type(ctx)
	if !isGroup && (apiSplits == nil || len(*apiSplits) == 0) {
		return types.ListNull(elemType), diags //nolint:listnullread // intentional: single allocations cannot carry splits (API 400), null keeps them out of requests and generated config
	}
	if apiSplits == nil {
		return types.ListValueFrom(ctx, elemType, []resource_allocation.SplitsValue{})
	}

	splits := make([]attr.Value, 0, len(*apiSplits))
	for _, apiSplit := range *apiSplits {
		driver := resource_allocation.NewDriverValueNull()
		if apiSplit.Driver != nil {
			var d diag.Diagnostics
			driver, d = resource_allocation.NewDriverValue(resource_allocation.DriverValue{}.AttributeTypes(ctx), map[string]attr.Value{
				"type":  types.StringValue(string(apiSplit.Driver.Type)),
				"value": types.StringValue(apiSplit.Driver.Value),
			})
			diags.Append(d...)
			if diags.HasError() {
				return types.ListNull(elemType), diags
			}
		}

		origin, d := resource_allocation.NewOriginValue(resource_allocation.OriginValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"id":   types.StringPointerValue(apiSplit.Origin.Id),
			"type": types.StringValue(string(apiSplit.Origin.Type)),
		})
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(elemType), diags
		}

		targets := make([]attr.Value, 0, len(apiSplit.Targets))
		for _, apiTarget := range apiSplit.Targets {
			value, valueDiags := float64DecimalValue(ctx, apiTarget.Value)
			diags.Append(valueDiags...)
			if diags.HasError() {
				return types.ListNull(elemType), diags
			}
			target, targetDiags := resource_allocation.NewTargetsValue(resource_allocation.TargetsValue{}.AttributeTypes(ctx), map[string]attr.Value{
				"id":    types.StringPointerValue(apiTarget.Id),
				"type":  types.StringValue(string(apiTarget.Type)),
				"value": value,
			})
			diags.Append(targetDiags...)
			if diags.HasError() {
				return types.ListNull(elemType), diags
			}
			targets = append(targets, target)
		}
		targetsList, d := types.ListValue(resource_allocation.TargetsValue{}.Type(ctx), targets)
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(elemType), diags
		}

		split, d := resource_allocation.NewSplitsValue(resource_allocation.SplitsValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"driver":  driver,
			"mode":    types.StringValue(string(apiSplit.Mode)),
			"origin":  origin,
			"targets": targetsList,
		})
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(elemType), diags
		}
		splits = append(splits, split)
	}

	list, d := types.ListValue(elemType, splits)
	diags.Append(d...)
	return list, diags
}

// float64DecimalValue converts an API float to a Float64 that holds the number the
// way Terraform parses the shortest decimal form of it, as a literal in
// configuration or a number in the state file (512-bit precision, the precision of
// cty.ParseNumberVal). types.Float64PointerValue keeps the binary float64 instead,
// and 0.3 as a float64 is not equal to the 0.3 a configuration holds: the plan that
// imports a resource (still holding the value from Read) then shows an update. An
// expression such as value == 0.3 on a data source attribute is false the same way.
func float64DecimalValue(ctx context.Context, v *float64) (types.Float64, diag.Diagnostics) {
	var diags diag.Diagnostics
	if v == nil {
		return types.Float64Null(), diags
	}
	bf, _, err := big.ParseFloat(strconv.FormatFloat(*v, 'g', -1, 64), 10, 512, big.ToNearestEven)
	if err != nil {
		diags.AddError("Invalid Number", fmt.Sprintf("Could not convert %v to a Terraform number: %s", *v, err))
		return types.Float64Null(), diags
	}
	val, err := types.Float64Type.ValueFromTerraform(ctx, tftypes.NewValue(tftypes.Number, bf))
	if err != nil {
		diags.AddError("Invalid Number", fmt.Sprintf("Could not convert %v to a Terraform number: %s", *v, err))
		return types.Float64Null(), diags
	}
	f, ok := val.(types.Float64)
	if !ok {
		diags.AddError("Invalid Number", fmt.Sprintf("Unexpected value type %T for %v", val, *v))
		return types.Float64Null(), diags
	}
	return f, diags
}

// ── Split overlay helpers: resolve Unknown subfields, keep known plan values ──

func overlayAllocationSplit(ctx context.Context, resolved, plan *resource_allocation.SplitsValue) diag.Diagnostics {
	var diags diag.Diagnostics
	if resolved.IsNull() || resolved.IsUnknown() {
		return diags
	}
	if plan.Driver.IsUnknown() {
		plan.Driver = resolved.Driver
	}
	if plan.Origin.IsUnknown() {
		plan.Origin = resolved.Origin
	} else if !plan.Origin.IsNull() {
		overlayAllocationSplitOrigin(&resolved.Origin, &plan.Origin)
	}
	if plan.Targets.IsUnknown() {
		plan.Targets = resolved.Targets
	} else if !plan.Targets.IsNull() && !resolved.Targets.IsNull() && !resolved.Targets.IsUnknown() {
		diags.Append(overlayListElements(ctx, &resolved.Targets, &plan.Targets, overlayAllocationSplitTarget)...)
	}
	return diags
}

func overlayAllocationSplitOrigin(resolved, plan *resource_allocation.OriginValue) {
	if resolved.IsNull() || resolved.IsUnknown() {
		return
	}
	if plan.Id.IsUnknown() {
		plan.Id = resolved.Id
	}
}

func overlayAllocationSplitTarget(_ context.Context, resolved, plan *resource_allocation.TargetsValue) diag.Diagnostics {
	var diags diag.Diagnostics
	if resolved.IsNull() || resolved.IsUnknown() {
		return diags
	}
	if plan.Id.IsUnknown() {
		plan.Id = resolved.Id
	}
	if plan.Value.IsUnknown() {
		plan.Value = resolved.Value
	}
	return diags
}
