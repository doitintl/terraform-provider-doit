package provider

import (
	"context"
	"reflect"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alert"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alerts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_allocation"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_aws_accounts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_azure_subscriptions"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_gcp_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budget"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budgets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_accounts"
	awsds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_management_groups"
	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_requirements"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_connections"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_custom_metric"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_custom_metrics"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_notification"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_notifications"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_subscription"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_subscriptions"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_report"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_user_notification"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_user_notifications"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_aws_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_gcp_account"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	rsschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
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

// TestConvertGeneratedAttrValue moves a framework attr.Value between two
// schemas' generated types and fails on a shape mismatch.
func TestConvertGeneratedAttrValue(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	role := awsds.NewRolesValueMust(awsds.RolesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"name":               types.StringValue("Reader"),
		"role_definition_id": types.StringValue("acdd72a7-3385-48ef-bd42-f606fba81ae7"),
	})
	got, diags := convertGeneratedAttrValue[ds.RolesValue](ctx, role, ds.RolesValue{}.Type(ctx))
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

	roles := types.ListValueMust(awsds.RolesValue{}.Type(ctx), []attr.Value{})
	if _, diags := convertGeneratedAttrValue[types.List](ctx, roles, types.ListType{ElemType: ds.FeaturesValue{}.Type(ctx)}); !diags.HasError() {
		t.Fatal("converting roles to features succeeded, want an error")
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

// TestSchemaAttrTypes takes the attribute types of a resource and of a data
// source schema.
func TestSchemaAttrTypes(t *testing.T) {
	t.Parallel()
	want := map[string]attr.Type{"name": types.StringType, "ids": types.SetType{ElemType: types.StringType}}

	resourceTypes := schemaAttrTypes(rsschema.Schema{Attributes: map[string]rsschema.Attribute{
		"name": rsschema.StringAttribute{Required: true},
		"ids":  rsschema.SetAttribute{ElementType: types.StringType, Optional: true},
	}}.Attributes)
	dataSourceTypes := schemaAttrTypes(dsschema.Schema{Attributes: map[string]dsschema.Attribute{
		"name": dsschema.StringAttribute{Computed: true},
		"ids":  dsschema.SetAttribute{ElementType: types.StringType, Computed: true},
	}}.Attributes)
	for label, got := range map[string]map[string]attr.Type{"resource": resourceTypes, "data source": dataSourceTypes} {
		if !(types.ObjectType{AttrTypes: got}).Equal(types.ObjectType{AttrTypes: want}) {
			t.Errorf("%s: got %v, want %v", label, got, want)
		}
	}
}

// TestConvertGeneratedModel fills a model struct from a Terraform value and
// fails for a value of another shape.
func TestConvertGeneratedModel(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	type model struct {
		Name types.String `tfsdk:"name"`
		Ids  types.List   `tfsdk:"ids"`
	}
	attrTypes := map[string]attr.Type{"name": types.StringType, "ids": types.ListType{ElemType: types.StringType}}
	tv := tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"name": tftypes.String, "ids": tftypes.List{ElementType: tftypes.String},
	}}, map[string]tftypes.Value{
		"name": tftypes.NewValue(tftypes.String, "a"),
		"ids":  tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, []tftypes.Value{tftypes.NewValue(tftypes.String, "x")}),
	})

	var got model
	if diags := convertGeneratedModel(ctx, tv, attrTypes, &got); diags.HasError() {
		t.Fatal(diags)
	}
	want := model{
		Name: types.StringValue("a"),
		Ids:  types.ListValueMust(types.StringType, []attr.Value{types.StringValue("x")}),
	}
	if !got.Name.Equal(want.Name) || !got.Ids.Equal(want.Ids) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	var other model
	if diags := convertGeneratedModel(ctx, tv, map[string]attr.Type{"name": types.StringType}, &other); !diags.HasError() {
		t.Fatal("a value with an attribute the types lack converted, want an error")
	}
}

// TestConvertGeneratedList converts each item into the list's item type, hands
// every item the same source attribute types (built once per list, not per
// item), gives an empty list (not null) for no items and stops at the first
// error.
func TestConvertGeneratedList(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	type apiRole struct{ name, id string }
	sourceTypes := awsds.RolesValue{}.AttributeTypes(ctx)
	var calls, sameTypes int
	toValue := func(ctx context.Context, r *apiRole, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
		calls++
		if reflect.ValueOf(attrTypes).Pointer() == reflect.ValueOf(sourceTypes).Pointer() {
			sameTypes++
		}
		v := awsds.NewRolesValueMust(awsds.RolesValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"name":               types.StringValue(r.name),
			"role_definition_id": types.StringValue(r.id),
		})
		tv, err := v.ToTerraformValue(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return tv, nil
	}
	itemType := ds.RolesValue{}.Type(ctx)
	newRole := func(name, id string) attr.Value {
		return ds.NewRolesValueMust(ds.RolesValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"name":               types.StringValue(name),
			"role_definition_id": types.StringValue(id),
		})
	}

	got, diags := convertGeneratedList(ctx, []apiRole{{"Reader", "r1"}, {"Contributor", "c1"}}, itemType, sourceTypes, toValue)
	if diags.HasError() {
		t.Fatal(diags)
	}
	want := types.ListValueMust(itemType, []attr.Value{newRole("Reader", "r1"), newRole("Contributor", "c1")})
	if !got.Equal(want) {
		t.Fatalf("got %s, want %s", got, want)
	}
	if calls != 2 || sameTypes != 2 {
		t.Fatalf("toValue got the caller's attribute types in %d of %d calls, want 2 of 2", sameTypes, calls)
	}

	empty, diags := convertGeneratedList(ctx, nil, itemType, sourceTypes, toValue)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if wantEmpty := types.ListValueMust(itemType, []attr.Value{}); !empty.Equal(wantEmpty) {
		t.Fatalf("no items: got %s, want []", empty)
	}

	failing := func(context.Context, *apiRole, map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
		var d diag.Diagnostics
		d.AddError("mapping failed", "boom")
		return tftypes.Value{}, d
	}
	failed, diags := convertGeneratedList(ctx, []apiRole{{"Reader", "r1"}}, itemType, sourceTypes, failing)
	if !diags.HasError() || !failed.IsNull() {
		t.Fatalf("got %s, %v; want a null list and the mapping error", failed, diags)
	}
}

// TestDataSourceSchemasMatchResource pins the Terraform types that
// convertGeneratedModel and convertGeneratedList rely on. The test accounts for fields
// that an adapter explicitly adds or removes.
func TestDataSourceSchemasMatchResource(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	tests := map[string]struct {
		resource        map[string]attr.Type
		singular        map[string]attr.Type
		items           attr.Type // nil when the list is absent or returns summaries
		extraItems      map[string]attr.Type
		withoutSingular []string
		withoutItems    []string
	}{
		"cloudconnect_v2_aws_account": {
			resource: cloudconnectV2AwsAccountAttrTypes(ctx),
			singular: cloudconnectV2AwsAccountDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_cloudconnect_v2_aws_accounts.ItemsValue{}.Type(ctx),
		},
		"cloudconnect_v2_azure_management_group": {
			resource: cloudconnectV2AzureManagementGroupAttrTypes(ctx),
			singular: cloudconnectV2AzureManagementGroupDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_cloudconnect_v2_azure_management_groups.ItemsValue{}.Type(ctx),
		},
		"cloudconnect_v2_gcp_connection": {
			resource: cloudconnectV2GcpConnectionAttrTypes(ctx),
			singular: cloudconnectV2GcpConnectionDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_cloudconnect_v2_gcp_connections.ItemsValue{}.Type(ctx),
		},
		// activation is only in the response of a create (see
		// billingV2AwsAccountTerraformValue).
		"billing_v2_aws_account": {
			resource:        schemaAttrTypes(resource_billing_v2_aws_account.BillingV2AwsAccountResourceSchema(ctx).Attributes),
			withoutSingular: []string{"activation"},
			withoutItems:    []string{"activation"},
			singular:        billingV2AwsAccountDataSourceObjectType(ctx).AttrTypes,
			items:           datasource_billing_v2_aws_accounts.ItemsValue{}.Type(ctx),
		},
		"billing_v2_azure_subscription": {
			resource: billingV2AzureSubscriptionAttrTypes(ctx),
			singular: billingV2AzureSubscriptionDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_billing_v2_azure_subscriptions.ItemsValue{}.Type(ctx),
		},
		// The data source converts the resource's model by a Go type
		// conversion, which holds while both have the same attributes.
		"billing_v2_gcp_account": {
			resource: schemaAttrTypes(resource_billing_v2_gcp_account.BillingV2GcpAccountResourceSchema(ctx).Attributes),
			singular: schemaAttrTypes(datasource_billing_v2_gcp_account.BillingV2GcpAccountDataSourceSchema(ctx).Attributes),
		},
		"customer_notification": {
			resource: customerNotificationAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_customer_notification.CustomerNotificationDataSourceSchema(ctx).Attributes),
			items:    datasource_customer_notifications.ItemsValue{}.Type(ctx),
		},
		"user_notification": {
			resource: userNotificationAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_user_notification.UserNotificationDataSourceSchema(ctx).Attributes),
			items:    datasource_user_notifications.ItemsValue{}.Type(ctx),
			// user_id belongs to the list request and the singular model only.
			withoutItems: []string{"user_id"},
		},
		"customer_subscription": {
			resource: customerSubscriptionAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_customer_subscription.CustomerSubscriptionDataSourceSchema(ctx).Attributes),
			items:    datasource_customer_subscriptions.ItemsValue{}.Type(ctx),
		},
		"custom_metric": {
			resource: customMetricAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_custom_metric.CustomMetricDataSourceSchema(ctx).Attributes),
			items:    datasource_custom_metrics.ItemsValue{}.Type(ctx),
		},
		"alert": {
			resource:   alertAttrTypes(ctx),
			singular:   schemaAttrTypes(datasource_alert.AlertDataSourceSchema(ctx).Attributes),
			items:      datasource_alerts.AlertsValue{}.Type(ctx),
			extraItems: map[string]attr.Type{"owner": types.StringType},
		},
		"allocation": {
			resource: allocationAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_allocation.AllocationDataSourceSchema(ctx).Attributes),
		},
		"budget": {
			resource: budgetAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_budget.BudgetDataSourceSchema(ctx).Attributes),
		},
		"report": {
			resource: reportAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_report.ReportDataSourceSchema(ctx).Attributes),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check := func(label string, got attr.Type, without []string, extra map[string]attr.Type) {
				t.Helper()
				want := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
				for name, a := range tt.resource {
					want.AttributeTypes[name] = a.TerraformType(ctx)
				}
				for _, name := range without {
					if _, ok := want.AttributeTypes[name]; !ok {
						t.Fatalf("%s excludes %q but the resource has no such attribute", label, name)
					}
					delete(want.AttributeTypes, name)
				}
				for name, a := range extra {
					if _, exists := tt.resource[name]; exists {
						t.Fatalf("%s adds %q but the resource already has it", label, name)
					}
					want.AttributeTypes[name] = a.TerraformType(ctx)
				}
				if typ := got.TerraformType(ctx); !typ.Equal(want) {
					t.Errorf("%s has type\n%s\nwant\n%s", label, typ, want)
				}
			}
			check("singular", types.ObjectType{AttrTypes: tt.singular}, tt.withoutSingular, nil)
			if tt.items != nil {
				check("list items", tt.items, tt.withoutItems, tt.extraItems)
			}
		})
	}
}

// Budget summaries reuse only the scopes of the full budget.
func TestBudgetListScopesMatchResource(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	want := budgetAttrTypes(ctx)["scopes"].TerraformType(ctx)
	got := datasource_budgets.BudgetsValue{}.AttributeTypes(ctx)["scopes"].TerraformType(ctx)
	if !got.Equal(want) {
		t.Errorf("list scopes have type %s, want %s", got, want)
	}
}
