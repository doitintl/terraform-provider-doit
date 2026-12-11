package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// isUnknownOverlayElement checks whether a list element is Unknown as a whole.
func isUnknownOverlayElement[T any](v T) bool {
	if unknownable, ok := any(v).(interface{ IsUnknown() bool }); ok {
		return unknownable.IsUnknown()
	}
	return false
}

// isNullOverlayElement checks whether a list element is Null as a whole.
func isNullOverlayElement[T any](v T) bool {
	if nullable, ok := any(v).(interface{ IsNull() bool }); ok {
		return nullable.IsNull()
	}
	return false
}

// overlayListElements is a generic helper that walks two lists element-by-element,
// invoking the overlay function for each matching index. If a plan element is
// Unknown as a whole, it is replaced with the corresponding resolved element.
// If a resolved element is Null/Unknown, the overlay is skipped for that element.
// Diagnostics from element decoding, overlay functions, and list rebuilding are
// returned to the caller.
func overlayListElements[T any](ctx context.Context, resolved, plan *types.List, overlayFn func(context.Context, *T, *T) diag.Diagnostics) diag.Diagnostics {
	var diags diag.Diagnostics
	if resolved == nil || resolved.IsNull() || resolved.IsUnknown() || plan == nil || plan.IsNull() || plan.IsUnknown() {
		return diags
	}
	var planElems []T
	var resolvedElems []T

	planDiags := plan.ElementsAs(ctx, &planElems, true)
	diags.Append(planDiags...)
	if planDiags.HasError() {
		return diags
	}
	resolvedDiags := resolved.ElementsAs(ctx, &resolvedElems, true)
	diags.Append(resolvedDiags...)
	if resolvedDiags.HasError() {
		return diags
	}

	for i := range planElems {
		if i >= len(resolvedElems) {
			continue
		}
		// If the plan element is Unknown as a whole, replace it with the resolved value.
		if isUnknownOverlayElement(planElems[i]) {
			planElems[i] = resolvedElems[i]
			continue
		}
		// If the resolved element is Null/Unknown (API didn't return it), skip
		// the subfield overlay — the plan element keeps its values as-is.
		// This guards all list element helpers uniformly without requiring
		// individual null checks in each helper.
		if isNullOverlayElement(resolvedElems[i]) || isUnknownOverlayElement(resolvedElems[i]) {
			continue
		}
		diags.Append(overlayFn(ctx, &resolvedElems[i], &planElems[i])...)
	}

	// Rebuild the list with overlaid elements.
	newList, rebuildDiags := types.ListValueFrom(ctx, plan.ElementType(ctx), planElems)
	diags.Append(rebuildDiags...)
	if !rebuildDiags.HasError() {
		*plan = newList
	}
	return diags
}
