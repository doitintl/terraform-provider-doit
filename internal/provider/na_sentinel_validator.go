package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// warnNASentinels appends a Warning diagnostic for every string inside valueLists
// that matches the legacy NullFallback sentinel pattern (e.g. "[Service N/A]").
//
// basePath is the path to the list attribute that holds the filter/scope blocks
// (e.g. path.Root("config").AtName("filters") for reports).
// Each element of valueLists corresponds to one filter/scope block at index i;
// the attribute path reported in the diagnostic is basePath[i].values.
//
// This is a path-agnostic helper shared by all resource validators.
//
// We use []basetypes.StringValue as the ElementsAs target instead of []string
// so that unknown and null elements (e.g. cross-resource references like
// doit_allocation.xxx.id during plan) are represented natively rather than
// causing a "Value Conversion Error" crash.
func warnNASentinels(ctx context.Context, basePath path.Path, valueLists []types.List, diags *diag.Diagnostics) {
	for i, vl := range valueLists {
		if vl.IsNull() || vl.IsUnknown() {
			continue
		}
		var vals []basetypes.StringValue
		if d := vl.ElementsAs(ctx, &vals, false); d.HasError() {
			diags.Append(d...)
			continue
		}
		for _, val := range vals {
			if val.IsUnknown() || val.IsNull() {
				continue
			}
			if isNAFallback(val.ValueString()) {
				diags.AddAttributeWarning(
					basePath.AtListIndex(i).AtName("values"),
					"Deprecated Value Syntax",
					fmt.Sprintf(
						"%q uses the legacy NullFallback sentinel syntax. "+
							"Use `include_null = true` on this block instead — it is semantically "+
							"equivalent and avoids unexpected behaviour when running `terraform import`.",
						val.ValueString(),
					),
				)
			}
		}
	}
}
