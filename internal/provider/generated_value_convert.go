package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Helpers that move a value between the generated types of two schemas with
// the same shape, such as a resource and the data sources that read the same
// object: the generator gives each schema its own package of types, so a value
// built for one cannot be used in the other. The value goes through its
// Terraform representation, which depends only on the attribute names and
// types, and is rebuilt with the target type's ValueFromTerraform, which
// builds every nested value with its own generated type.

// generatedModelTerraformValue returns the Terraform value of a generated
// model struct (fields tagged tfsdk) with the given attribute types.
func generatedModelTerraformValue(ctx context.Context, model any, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	obj, diags := types.ObjectValueFrom(ctx, attrTypes, model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, err := obj.ToTerraformValue(ctx)
	if err != nil {
		diags.AddError("Error Converting Value", fmt.Sprintf("Could not convert %T to a Terraform value: %v", model, err))
	}
	return tv, diags
}

// convertGeneratedValue builds the value of type dst that has the Terraform
// value tv. It fails when the shapes differ, naming both.
func convertGeneratedValue[T attr.Value](ctx context.Context, tv tftypes.Value, dst attr.Type) (T, diag.Diagnostics) {
	var zero T
	var diags diag.Diagnostics

	v, err := dst.ValueFromTerraform(ctx, tv)
	if err != nil {
		diags.AddError("Error Converting Value", fmt.Sprintf("Could not convert a value of type %s to %T: %v", tv.Type(), dst, err))
		return zero, diags
	}
	converted, ok := v.(T)
	if !ok {
		diags.AddError("Error Converting Value", fmt.Sprintf("Converting to %T returned %T, want %T", dst, v, zero))
		return zero, diags
	}
	return converted, diags
}
