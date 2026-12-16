package provider

import (
	"context"
	"fmt"
	"maps"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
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

// generatedModelTerraformValueWithout projects a generated model onto a
// smaller schema. Only explicitly named fields may be dropped. Attribute
// types are shared by all items of a list and must stay intact.
func generatedModelTerraformValueWithout(ctx context.Context, model any, attrTypes map[string]attr.Type, without ...string) (tftypes.Value, diag.Diagnostics) {
	obj, diags := types.ObjectValueFrom(ctx, attrTypes, model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	attrs := obj.Attributes()
	projected := maps.Clone(attrTypes)
	for _, name := range without {
		if _, ok := projected[name]; !ok {
			diags.AddError("Error Converting Value", fmt.Sprintf("Cannot omit missing attribute %q from %T", name, model))
			return tftypes.Value{}, diags
		}
		delete(attrs, name)
		delete(projected, name)
	}
	item, d := types.ObjectValue(projected, attrs)
	diags.Append(d...)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, err := item.ToTerraformValue(ctx)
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

// convertGeneratedAttrValue is convertGeneratedValue for a value of another
// schema's generated types.
func convertGeneratedAttrValue[T attr.Value](ctx context.Context, v attr.Value, dst attr.Type) (T, diag.Diagnostics) {
	tv, err := v.ToTerraformValue(ctx)
	if err != nil {
		var zero T
		var diags diag.Diagnostics
		diags.AddError("Error Converting Value", "Could not convert "+v.Type(ctx).String()+" to a Terraform value: "+err.Error())
		return zero, diags
	}
	return convertGeneratedValue[T](ctx, tv, dst)
}

// schemaAttrTypes returns the types of a generated schema's attributes, the
// attribute types of its model struct. It takes the attributes of a resource
// or a data source schema.
func schemaAttrTypes[A interface{ GetType() attr.Type }](attributes map[string]A) map[string]attr.Type {
	attrTypes := make(map[string]attr.Type, len(attributes))
	for name, a := range attributes {
		attrTypes[name] = a.GetType()
	}
	return attrTypes
}

// convertGeneratedModel fills target, a generated model struct (fields tagged
// tfsdk) of a schema with attrTypes, from the Terraform value tv.
func convertGeneratedModel(ctx context.Context, tv tftypes.Value, attrTypes map[string]attr.Type, target any) diag.Diagnostics {
	obj, diags := convertGeneratedValue[basetypes.ObjectValue](ctx, tv, basetypes.ObjectType{AttrTypes: attrTypes})
	if diags.HasError() {
		return diags
	}
	diags.Append(obj.As(ctx, target, basetypes.ObjectAsOptions{})...)
	return diags
}

// convertGeneratedList maps each API item to its Terraform value with toValue
// (usually through the resource's mapper) and converts it into itemType, the
// item type of a list data source. sourceAttrTypes, the attribute types
// toValue builds the value with, are passed to every call: building them from
// a schema costs about a third of an item's conversion. No items give an
// empty list, not null.
func convertGeneratedList[T any](ctx context.Context, apiItems []T, itemType attr.Type, sourceAttrTypes map[string]attr.Type,
	toValue func(context.Context, *T, map[string]attr.Type) (tftypes.Value, diag.Diagnostics),
) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	values := make([]attr.Value, 0, len(apiItems))
	for i := range apiItems {
		tv, d := toValue(ctx, &apiItems[i], sourceAttrTypes)
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(itemType), diags
		}
		item, d := convertGeneratedValue[attr.Value](ctx, tv, itemType)
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(itemType), diags
		}
		values = append(values, item)
	}
	list, d := types.ListValue(itemType, values)
	diags.Append(d...)
	return list, diags
}
