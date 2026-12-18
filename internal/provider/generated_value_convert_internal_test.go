package provider

import (
	"context"
	"reflect"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_active_theme"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alert"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alerts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_allocation"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_annotation"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_annotations"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_anomalies"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_anomaly"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_asset"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_assets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_aws_accounts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_azure_subscriptions"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_gcp_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budget"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budgets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloud_diagrams_snapshots"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloud_incident"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloud_incidents"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_aws_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_supported_features"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_accounts"
	awsds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_management_groups"
	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_requirements"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_connections"
	gcpds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_requirements"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_commitment"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_commitments"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_custom_metric"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_custom_metrics"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_custom_theme"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_custom_themes"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_notification"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_notifications"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_subscription"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_subscriptions"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_datahub_dataset"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_datahub_datasets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_datahub_warehouse_integration"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_datahub_warehouse_integrations"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_folder"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_folders"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_invoice"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_invoices"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_label"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_label_assignments"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_labels"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_aws_organization"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_aws_organizations"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_commitment_policies"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_commitment_policy"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_gcp_billing_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_gcp_billing_accounts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_gcp_recommendation"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_gcp_recommendations"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_report"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_role"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_roles"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_service_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_service_account_token"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_service_account_tokens"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_service_accounts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_sharing"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_support_request"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_support_requests"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_user_notification"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_user_notifications"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_users"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_widget"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_widgets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_active_theme"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_aws_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_gcp_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_aws_account"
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

type schemaParityCase struct {
	source          map[string]attr.Type
	singular        map[string]attr.Type
	items           attr.Type // nil when the list is absent or returns summaries
	extraItems      map[string]attr.Type
	withoutSingular []string
	withoutItems    []string
	nested          map[string]attr.Type // only the fields converted individually
}

func schemaParityCases(t *testing.T) map[string]schemaParityCase {
	t.Helper()
	ctx := t.Context()

	// Cloud Connect maps shared objects with the AWS constructors first.
	aws := schemaAttrTypes(awsds.CloudconnectV2AwsRequirementsDataSourceSchema(ctx).Attributes)
	// AWS exposes these lists inside features. Azure and GCP also expose
	// the same objects at the top level.
	features := awsds.FeaturesValue{}.AttributeTypes(ctx)
	aws["roles"] = features["roles"]
	aws["additional_scopes"] = features["additional_scopes"]
	shared := func(target map[string]attr.Type, extra string) schemaParityCase {
		nested := make(map[string]attr.Type)
		for _, field := range []string{"features", "artifacts", "follow_ups", "identity", "preconditions", extra} {
			nested[field] = target[field]
		}
		return schemaParityCase{source: aws, nested: nested}
	}

	return map[string]schemaParityCase{
		"cloudconnect_v2_azure_requirements": shared(schemaAttrTypes(ds.CloudconnectV2AzureRequirementsDataSourceSchema(ctx).Attributes), "roles"),
		"cloudconnect_v2_gcp_requirements":   shared(schemaAttrTypes(gcpds.CloudconnectV2GcpRequirementsDataSourceSchema(ctx).Attributes), "additional_scopes"),
		"cloudconnect_v2_aws_account": {
			source:   cloudconnectV2AwsAccountAttrTypes(ctx),
			singular: cloudconnectV2AwsAccountDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_cloudconnect_v2_aws_accounts.ItemsValue{}.Type(ctx),
		},
		"cloudconnect_v2_azure_management_group": {
			source:   cloudconnectV2AzureManagementGroupAttrTypes(ctx),
			singular: cloudconnectV2AzureManagementGroupDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_cloudconnect_v2_azure_management_groups.ItemsValue{}.Type(ctx),
		},
		"cloudconnect_v2_gcp_connection": {
			source:   cloudconnectV2GcpConnectionAttrTypes(ctx),
			singular: cloudconnectV2GcpConnectionDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_cloudconnect_v2_gcp_connections.ItemsValue{}.Type(ctx),
		},
		// activation is only in the response of a create (see
		// billingV2AwsAccountTerraformValue).
		"billing_v2_aws_account": {
			source:          schemaAttrTypes(resource_billing_v2_aws_account.BillingV2AwsAccountResourceSchema(ctx).Attributes),
			withoutSingular: []string{"activation"},
			withoutItems:    []string{"activation"},
			singular:        billingV2AwsAccountDataSourceObjectType(ctx).AttrTypes,
			items:           datasource_billing_v2_aws_accounts.ItemsValue{}.Type(ctx),
		},
		"billing_v2_azure_subscription": {
			source:   billingV2AzureSubscriptionAttrTypes(ctx),
			singular: billingV2AzureSubscriptionDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_billing_v2_azure_subscriptions.ItemsValue{}.Type(ctx),
		},
		// The data source converts the resource's model by a Go type
		// conversion, which holds while both have the same attributes.
		"billing_v2_gcp_account": {
			source:   schemaAttrTypes(resource_billing_v2_gcp_account.BillingV2GcpAccountResourceSchema(ctx).Attributes),
			singular: schemaAttrTypes(datasource_billing_v2_gcp_account.BillingV2GcpAccountDataSourceSchema(ctx).Attributes),
		},
		"asset": {
			source:       assetAttrTypes(ctx),
			singular:     schemaAttrTypes(datasource_asset.AssetDataSourceSchema(ctx).Attributes),
			items:        datasource_assets.AssetsValue{}.Type(ctx),
			withoutItems: []string{"properties"},
		},
		"custom_theme": {
			source:   customThemeAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_custom_theme.CustomThemeDataSourceSchema(ctx).Attributes),
			items:    datasource_custom_themes.ThemesValue{}.Type(ctx),
		},
		"customer": {
			source:   customerAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_customer.CustomerDataSourceSchema(ctx).Attributes),
		},
		"datahub_dataset": {
			source:   datahubDatasetAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_datahub_dataset.DatahubDatasetDataSourceSchema(ctx).Attributes),
			items:    datasource_datahub_datasets.DatasetsValue{}.Type(ctx),
		},
		"datahub_warehouse_integration": {
			source:   datahubWarehouseIntegrationAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_datahub_warehouse_integration.DatahubWarehouseIntegrationDataSourceSchema(ctx).Attributes),
			items:    datasource_datahub_warehouse_integrations.ItemsValue{}.Type(ctx),
		},
		"folder": {
			source:   folderAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_folder.FolderDataSourceSchema(ctx).Attributes),
			items:    datasource_folders.FoldersValue{}.Type(ctx),
		},
		"label": {
			source:   labelAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_label.LabelDataSourceSchema(ctx).Attributes),
			items:    datasource_labels.LabelsValue{}.Type(ctx),
		},
		"role": {
			source:   roleAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_role.RoleDataSourceSchema(ctx).Attributes),
			items:    datasource_roles.RolesValue{}.Type(ctx),
		},
		"service_account": {
			source:   serviceAccountAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_service_account.ServiceAccountDataSourceSchema(ctx).Attributes),
			items:    datasource_service_accounts.ItemsValue{}.Type(ctx),
		},
		"service_account_token": {
			source:          serviceAccountTokenAttrTypes(ctx),
			singular:        schemaAttrTypes(datasource_service_account_token.ServiceAccountTokenDataSourceSchema(ctx).Attributes),
			items:           datasource_service_account_tokens.ItemsValue{}.Type(ctx),
			withoutSingular: []string{"access_token"},
			withoutItems:    []string{"access_token"},
		},
		"sharing": {
			source:   sharingAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_sharing.SharingDataSourceSchema(ctx).Attributes),
		},
		"active_theme": {
			source:   schemaAttrTypes(resource_active_theme.ActiveThemeResourceSchema(ctx).Attributes),
			singular: schemaAttrTypes(datasource_active_theme.ActiveThemeDataSourceSchema(ctx).Attributes),
		},
		"cloudconnect_aws_account": {
			source:   cloudconnectAwsAccountAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_cloudconnect_aws_account.CloudconnectAwsAccountDataSourceSchema(ctx).Attributes),
		},
		// Both data sources expose label objects, unlike the resource's IDs.
		"annotation": {
			source: schemaAttrTypes(datasource_annotation.AnnotationDataSourceSchema(ctx).Attributes),
			items:  datasource_annotations.AnnotationsValue{}.Type(ctx),
		},
		// The user resource customizes the generated schema.
		"user": {
			source:       schemaAttrTypes(resourceSchemaForTest(ctx, NewUserResource()).Attributes),
			withoutItems: []string{"timeouts"},
			items:        datasource_users.UsersValue{}.Type(ctx),
		},
		"label_assignments": {
			source: schemaAttrTypes(resourceSchemaForTest(ctx, NewLabelAssignmentsResource()).Attributes["assignments"].(rsschema.SetNestedAttribute).NestedObject.Attributes),
			items:  datasource_label_assignments.AssignmentsValue{}.Type(ctx),
		},
		"cloudconnect_supported_features": {
			source: resource_cloudconnect_aws_account.SupportedFeaturesValue{}.AttributeTypes(ctx),
			items:  datasource_cloudconnect_supported_features.SupportedFeaturesValue{}.Type(ctx),
		},
		"anomaly": {
			source:       schemaAttrTypes(datasource_anomaly.AnomalyDataSourceSchema(ctx).Attributes),
			items:        datasource_anomalies.AnomaliesValue{}.Type(ctx),
			withoutItems: []string{"customer_feedback"},
		},
		"commitment": {
			source: schemaAttrTypes(datasource_commitment.CommitmentDataSourceSchema(ctx).Attributes),
			items:  datasource_commitments.CommitmentsValue{}.Type(ctx),
		},
		"ps4c_aws_organization": {
			source:       schemaAttrTypes(datasource_ps4c_aws_organization.Ps4cAwsOrganizationDataSourceSchema(ctx).Attributes),
			items:        datasource_ps4c_aws_organizations.ItemsValue{}.Type(ctx),
			withoutItems: []string{"daily_coverage", "discount_view", "monthly_stats"},
		},
		"ps4c_gcp_billing_account": {
			source:       schemaAttrTypes(datasource_ps4c_gcp_billing_account.Ps4cGcpBillingAccountDataSourceSchema(ctx).Attributes),
			items:        datasource_ps4c_gcp_billing_accounts.ItemsValue{}.Type(ctx),
			withoutItems: []string{"daily_coverage", "monthly_stats"},
		},
		"ps4c_commitment_policy": {
			source:       schemaAttrTypes(datasource_ps4c_commitment_policy.Ps4cCommitmentPolicyDataSourceSchema(ctx).Attributes),
			items:        datasource_ps4c_commitment_policies.ItemsValue{}.Type(ctx),
			withoutItems: []string{"assignments", "created_time", "policy_id", "updated_time"},
		},
		"ps4c_gcp_recommendation": {
			source: datasource_ps4c_gcp_recommendation.RecommendationValue{}.AttributeTypes(ctx),
			items:  datasource_ps4c_gcp_recommendations.ItemsValue{}.Type(ctx),
		},
		"invoice": {
			source:       schemaAttrTypes(datasource_invoice.InvoiceDataSourceSchema(ctx).Attributes),
			items:        datasource_invoices.InvoicesValue{}.Type(ctx),
			withoutItems: []string{"line_items"},
		},
		"support_request": {
			source:       schemaAttrTypes(datasource_support_request.SupportRequestDataSourceSchema(ctx).Attributes),
			items:        datasource_support_requests.TicketsValue{}.Type(ctx),
			withoutItems: []string{"description", "platform_info", "ticket_id"},
		},
		"cloud_incident": {
			source:       schemaAttrTypes(datasource_cloud_incident.CloudIncidentDataSourceSchema(ctx).Attributes),
			items:        datasource_cloud_incidents.IncidentsValue{}.Type(ctx),
			withoutItems: []string{"description", "summary", "symptoms", "workaround"},
		},
		"widget": {
			source:       schemaAttrTypes(datasource_widget.WidgetDataSourceSchema(ctx).Attributes),
			items:        datasource_widgets.ItemsValue{}.Type(ctx),
			withoutItems: []string{"generate_time", "result", "widget_id"},
			extraItems:   map[string]attr.Type{"description": types.StringType, "name": types.StringType},
		},
		"cloud_diagrams_snapshot": {
			source:       schemaAttrTypes(dataSourceSchemaForTest(ctx, t, NewCloudDiagramsSnapshotDataSource()).Attributes),
			items:        datasource_cloud_diagrams_snapshots.CloudDiagramsSnapshotsValue{}.Type(ctx),
			withoutItems: []string{"id", "snapshot_id", "timeouts"},
			extraItems:   map[string]attr.Type{"_id": types.StringType},
		},
		"customer_notification": {
			source:   customerNotificationAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_customer_notification.CustomerNotificationDataSourceSchema(ctx).Attributes),
			items:    datasource_customer_notifications.ItemsValue{}.Type(ctx),
		},
		"user_notification": {
			source:   userNotificationAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_user_notification.UserNotificationDataSourceSchema(ctx).Attributes),
			items:    datasource_user_notifications.ItemsValue{}.Type(ctx),
			// user_id belongs to the list request and the singular model only.
			withoutItems: []string{"user_id"},
		},
		"customer_subscription": {
			source:   customerSubscriptionAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_customer_subscription.CustomerSubscriptionDataSourceSchema(ctx).Attributes),
			items:    datasource_customer_subscriptions.ItemsValue{}.Type(ctx),
		},
		"custom_metric": {
			source:   customMetricAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_custom_metric.CustomMetricDataSourceSchema(ctx).Attributes),
			items:    datasource_custom_metrics.ItemsValue{}.Type(ctx),
		},
		"alert": {
			source:     alertAttrTypes(ctx),
			singular:   schemaAttrTypes(datasource_alert.AlertDataSourceSchema(ctx).Attributes),
			items:      datasource_alerts.AlertsValue{}.Type(ctx),
			extraItems: map[string]attr.Type{"owner": types.StringType},
		},
		"allocation": {
			source:   allocationAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_allocation.AllocationDataSourceSchema(ctx).Attributes),
		},
		"budget": {
			source:   budgetAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_budget.BudgetDataSourceSchema(ctx).Attributes),
			nested:   map[string]attr.Type{"scopes": datasource_budgets.BudgetsValue{}.AttributeTypes(ctx)["scopes"]},
		},
		"report": {
			source:   reportAttrTypes(ctx),
			singular: schemaAttrTypes(datasource_report.ReportDataSourceSchema(ctx).Attributes),
		},
	}
}

// TestDataSourceSchemasMatchResource pins the Terraform types used by shared
// mappers, including explicit projections and individual nested conversions.
func TestDataSourceSchemasMatchResource(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	for name, tt := range schemaParityCases(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check := func(label string, got attr.Type, without []string, extra map[string]attr.Type) {
				t.Helper()
				want := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
				for name, a := range tt.source {
					want.AttributeTypes[name] = a.TerraformType(ctx)
				}
				for _, name := range without {
					if _, ok := want.AttributeTypes[name]; !ok {
						t.Fatalf("%s excludes %q but the source has no such attribute", label, name)
					}
					delete(want.AttributeTypes, name)
				}
				for name, a := range extra {
					if _, exists := tt.source[name]; exists {
						t.Fatalf("%s adds %q but the source already has it", label, name)
					}
					want.AttributeTypes[name] = a.TerraformType(ctx)
				}
				if typ := got.TerraformType(ctx); !typ.Equal(want) {
					t.Errorf("%s has type\n%s\nwant\n%s", label, typ, want)
				}
			}
			if tt.singular != nil {
				check("singular", types.ObjectType{AttrTypes: tt.singular}, tt.withoutSingular, nil)
			}
			for field, target := range tt.nested {
				source := tt.source[field]
				if source == nil || target == nil {
					t.Errorf("missing nested attribute %s (source %v, target %v)", field, source, target)
				} else if want, got := source.TerraformType(ctx), target.TerraformType(ctx); !got.Equal(want) {
					t.Errorf("%s has type %s, want %s", field, got, want)
				}
			}
			if tt.singular == nil && tt.items == nil && len(tt.nested) == 0 {
				t.Fatal("missing target schema")
			}
			if tt.items != nil {
				check("list items", tt.items, tt.withoutItems, tt.extraItems)
			}
		})
	}
}

func TestGeneratedModelTerraformValueWithout(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	type model struct {
		ID     types.String `tfsdk:"id"`
		Parent types.String `tfsdk:"parent"`
		Tags   types.List   `tfsdk:"tags"`
	}
	in := model{ID: types.StringValue("a"), Parent: types.StringValue("b"), Tags: testStrings(t, "x")}
	source := map[string]attr.Type{"id": types.StringType, "parent": types.StringType, "tags": types.ListType{ElemType: types.StringType}}
	tv, diags := generatedModelTerraformValueWithout(ctx, in, source, "id", "parent")
	requireNoDiags(t, "project", diags)
	if len(source) != 3 {
		t.Fatalf("modified shared types: %v", source)
	}
	want, err := types.ObjectValueMust(map[string]attr.Type{"tags": types.ListType{ElemType: types.StringType}}, map[string]attr.Value{"tags": testStrings(t, "x")}).ToTerraformValue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !tv.Equal(want) {
		t.Fatalf("got %s, want %s", tv, want)
	}
	if _, diags := generatedModelTerraformValueWithout(ctx, in, source, "absent"); !diags.HasError() {
		t.Fatal("missing exclusion should fail")
	}
}

func TestAnnotationResourceLabels(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	got := resourceSchemaForTest(ctx, NewAnnotationResource()).Attributes["labels"].GetType()
	if !got.Equal(types.ListType{ElemType: types.StringType}) {
		t.Fatalf("resource labels must contain IDs, got %s", got)
	}
}
