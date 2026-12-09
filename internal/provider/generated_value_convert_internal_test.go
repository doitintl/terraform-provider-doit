package provider

import (
	"testing"

	awsds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"
	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_requirements"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// TestGeneratedValueConvert moves a value between the generated types of two
// schemas with the same shape and checks that it arrives unchanged, in the
// target's type.
func TestGeneratedValueConvert(t *testing.T) {
	ctx := t.Context()

	role := awsds.NewRolesValueMust(awsds.RolesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"name":               types.StringValue("Reader"),
		"role_definition_id": types.StringValue("acdd72a7-3385-48ef-bd42-f606fba81ae7"),
	})
	tv, err := role.ToTerraformValue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, diags := convertGeneratedValue[ds.RolesValue](ctx, tv, ds.RolesValue{}.Type(ctx))
	if diags.HasError() {
		t.Fatal(diags)
	}
	want := ds.NewRolesValueMust(ds.RolesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"name":               types.StringValue("Reader"),
		"role_definition_id": types.StringValue("acdd72a7-3385-48ef-bd42-f606fba81ae7"),
	})
	if !got.Equal(want) {
		t.Fatalf("got %s, want %s", got, want)
	}

	// A value of another shape is an error.
	if _, diags := convertGeneratedValue[ds.FollowUpsValue](ctx, tv, ds.FollowUpsValue{}.Type(ctx)); !diags.HasError() {
		t.Fatal("converting a role to a follow-up succeeded, want an error")
	}
}

// TestGeneratedModelTerraformValue converts a generated model struct to its
// Terraform value and back.
func TestGeneratedModelTerraformValue(t *testing.T) {
	ctx := t.Context()
	type model struct {
		Name types.String `tfsdk:"name"`
		Ids  types.List   `tfsdk:"ids"`
	}
	attrTypes := map[string]attr.Type{"name": types.StringType, "ids": types.ListType{ElemType: types.StringType}}
	in := model{
		Name: types.StringValue("a"),
		Ids:  types.ListValueMust(types.StringType, []attr.Value{types.StringValue("x")}),
	}

	tv, diags := generatedModelTerraformValue(ctx, in, attrTypes)
	if diags.HasError() {
		t.Fatal(diags)
	}
	got, diags := convertGeneratedValue[types.Object](ctx, tv, types.ObjectType{AttrTypes: attrTypes})
	if diags.HasError() {
		t.Fatal(diags)
	}
	want := types.ObjectValueMust(attrTypes, map[string]attr.Value{
		"name": types.StringValue("a"),
		"ids":  types.ListValueMust(types.StringType, []attr.Value{types.StringValue("x")}),
	})
	if !got.Equal(want) {
		t.Fatalf("got %s, want %s", got, want)
	}

	// Attribute types that do not match the struct are an error.
	if _, diags := generatedModelTerraformValue(ctx, in, map[string]attr.Type{"name": types.StringType}); !diags.HasError() {
		t.Fatal("a struct with an attribute the types lack converted, want an error")
	}
}
