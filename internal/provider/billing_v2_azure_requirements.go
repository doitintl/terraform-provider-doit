package provider

import (
	"context"

	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_azure_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// setBillingV2AzureRequirementsUnknown sets every value a read takes from the
// API to unknown, for a configuration that is not fully known. timeouts stays
// as configured.
func setBillingV2AzureRequirementsUnknown(_ context.Context, data *billingV2AzureRequirementsDataSourceModel) {
	data.StorageAccountName = types.StringUnknown()
	data.RequiredStorageAccountTags = types.MapUnknown(types.StringType)
	data.Lighthouse = ds.NewLighthouseValueUnknown()
	data.Defaults = ds.NewDefaultsValueUnknown()
	data.ExportSettings = ds.NewExportSettingsValueUnknown()
	data.Prerequisites = types.ListUnknown(types.StringType)
}

// mapBillingV2AzureRequirementsToModel maps the response into data. Every
// value is kept as the API sends it, so the Lighthouse IDs can be used in
// azurerm resources unchanged. Lists and the tags map are empty rather than
// null when the API sends none, so they can be iterated with for_each.
func mapBillingV2AzureRequirementsToModel(ctx context.Context, apiResp *modelsv2.AzureBillingRequirementsResponse, data *billingV2AzureRequirementsDataSourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	var d diag.Diagnostics

	data.StorageAccountName = types.StringValue(apiResp.StorageAccountName)

	data.RequiredStorageAccountTags, d = mapCloudconnectV2RequirementsStringMap(ctx, &apiResp.RequiredStorageAccountTags)
	diags.Append(d...)

	data.Lighthouse, d = mapBillingV2AzureRequirementsLighthouse(ctx, apiResp.Lighthouse)
	diags.Append(d...)

	data.Defaults, d = ds.NewDefaultsValue(ds.DefaultsValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"resource_group":      types.StringValue(apiResp.Defaults.ResourceGroup),
		"container":           types.StringValue(apiResp.Defaults.Container),
		"directory_prefix":    types.StringValue(apiResp.Defaults.DirectoryPrefix),
		"blob_retention_days": types.Int64Value(int64(apiResp.Defaults.BlobRetentionDays)),
	})
	diags.Append(d...)

	data.ExportSettings, d = mapBillingV2AzureRequirementsExportSettings(ctx, apiResp.ExportSettings)
	diags.Append(d...)

	data.Prerequisites, d = mapStringList(ctx, &apiResp.Prerequisites)
	diags.Append(d...)

	return diags
}

func mapBillingV2AzureRequirementsLighthouse(ctx context.Context, l modelsv2.AzureBillingLighthouseConfig) (ds.LighthouseValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	authorizations, d := mapCloudconnectV2RequirementsList(ctx, ds.AuthorizationsValue{}.Type(ctx), l.Authorizations,
		func(ctx context.Context, a modelsv2.AzureBillingLighthouseAuthorization) (ds.AuthorizationsValue, diag.Diagnostics) {
			return ds.NewAuthorizationsValue(ds.AuthorizationsValue{}.AttributeTypes(ctx), map[string]attr.Value{
				"principal_id":       types.StringValue(a.PrincipalId),
				"role_definition_id": types.StringValue(a.RoleDefinitionId),
				"display_name":       types.StringValue(a.DisplayName),
			})
		})
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewLighthouseValueNull(), diags
	}
	v, d := ds.NewLighthouseValue(ds.LighthouseValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"managed_by_tenant_id": types.StringValue(l.ManagedByTenantId),
		"msp_offer_name":       types.StringValue(l.MspOfferName),
		"authorizations":       authorizations,
	})
	diags.Append(d...)
	return v, diags
}

func mapBillingV2AzureRequirementsExportSettings(ctx context.Context, e modelsv2.AzureBillingExportSettings) (ds.ExportSettingsValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	optionalTypes, d := mapStringList(ctx, &e.OptionalExportTypes)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewExportSettingsValueNull(), diags
	}
	v, d := ds.NewExportSettingsValue(ds.ExportSettingsValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"required_export_type":    types.StringValue(e.RequiredExportType),
		"optional_export_types":   optionalTypes,
		"recurrence":              types.StringValue(e.Recurrence),
		"file_format":             types.StringValue(e.FileFormat),
		"compression_mode":        types.StringValue(e.CompressionMode),
		"data_overwrite_behavior": types.StringValue(e.DataOverwriteBehavior),
	})
	diags.Append(d...)
	return v, diags
}
