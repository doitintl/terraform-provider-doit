package provider

import (
	"context"

	awsds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"
	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// toCloudconnectV2AzureRequirementsRequest builds the request body from the
// configuration. Read calls it only with a fully known configuration, and
// every optional input that is null is left out. dryRun is never sent.
func (data *cloudconnectV2AzureRequirementsDataSourceModel) toCloudconnectV2AzureRequirementsRequest(ctx context.Context) (modelsv2.AzureRequirementsRequest, diag.Diagnostics) {
	var diags diag.Diagnostics
	body := modelsv2.AzureRequirementsRequest{
		TenantId:          data.TenantId.ValueStringPointer(),
		ManagementGroupId: data.ManagementGroupId.ValueStringPointer(),
		PolicyVersion:     data.PolicyVersion.ValueStringPointer(),
	}
	if !data.FeatureIds.IsNull() {
		featureIDs := []string{}
		diags.Append(data.FeatureIds.ElementsAs(ctx, &featureIDs, false)...)
		body.FeatureIds = &featureIDs
	}
	return body, diags
}

// setCloudconnectV2AzureRequirementsUnknown sets every value a read takes
// from the API to unknown, for a configuration that is not fully known. The
// inputs stay as configured. The echoed inputs (tenant_id,
// management_group_id, policy_version) stay as configured when set; when
// null, a read fills them from the response, so they are unknown too.
func setCloudconnectV2AzureRequirementsUnknown(ctx context.Context, data *cloudconnectV2AzureRequirementsDataSourceModel) {
	for _, echo := range []*types.String{&data.TenantId, &data.ManagementGroupId, &data.PolicyVersion} {
		if echo.IsNull() {
			*echo = types.StringUnknown()
		}
	}
	data.CatalogVersion = types.StringUnknown()
	data.Identity = ds.NewIdentityValueUnknown()
	data.Preconditions = ds.NewPreconditionsValueUnknown()
	data.Artifacts = types.ListUnknown(ds.ArtifactsValue{}.Type(ctx))
	data.Features = types.ListUnknown(ds.FeaturesValue{}.Type(ctx))
	data.FollowUps = types.ListUnknown(ds.FollowUpsValue{}.Type(ctx))
	data.Roles = types.ListUnknown(ds.RolesValue{}.Type(ctx))
}

// mapCloudconnectV2AzureRequirementsToModel maps the response into data. The
// echoed inputs are written only where the configuration leaves them null,
// so a configured value is never replaced. Every list is [] rather than null
// when the API sends none, so it can be iterated with for_each.
//
// The response shares its nested objects (features, artifacts, identity,
// preconditions, follow-ups, roles) with the AWS requirements. They are
// mapped once with the AWS data source's mappers and converted to this data
// source's generated types through their Terraform values
// (convertGeneratedValue); the two schemas have the same shape there because
// both are generated from the same components.
func mapCloudconnectV2AzureRequirementsToModel(ctx context.Context, apiResp *modelsv2.AzureRequirementsResponse, data *cloudconnectV2AzureRequirementsDataSourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	var d diag.Diagnostics

	if data.TenantId.IsNull() {
		data.TenantId = types.StringPointerValue(nullableToPointer(apiResp.TenantId))
	}
	if data.ManagementGroupId.IsNull() {
		data.ManagementGroupId = types.StringPointerValue(nullableToPointer(apiResp.ManagementGroupId))
	}
	if data.PolicyVersion.IsNull() {
		data.PolicyVersion = types.StringValue(apiResp.PolicyVersion)
	}
	data.CatalogVersion = types.StringValue(apiResp.CatalogVersion)

	preconditions, d := mapCloudconnectV2RequirementsPreconditions(ctx, apiResp.Preconditions)
	diags.Append(d...)
	identity, d := mapCloudconnectV2RequirementsIdentity(ctx, apiResp.Identity)
	diags.Append(d...)
	features, d := mapCloudconnectV2RequirementsList(ctx, awsds.FeaturesValue{}.Type(ctx), apiResp.Features, mapCloudconnectV2RequirementsFeature)
	diags.Append(d...)
	artifacts, d := mapCloudconnectV2RequirementsList(ctx, awsds.ArtifactsValue{}.Type(ctx), apiResp.Artifacts, mapCloudconnectV2RequirementsArtifact)
	diags.Append(d...)
	followUps, d := mapCloudconnectV2RequirementsList(ctx, awsds.FollowUpsValue{}.Type(ctx), apiResp.FollowUps, mapCloudconnectV2RequirementsFollowUp)
	diags.Append(d...)
	roles, d := mapCloudconnectV2RequirementsList(ctx, awsds.RolesValue{}.Type(ctx), apiResp.Roles, mapCloudconnectV2RequirementsRole)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}

	data.Preconditions, d = convertGeneratedAttrValue[ds.PreconditionsValue](ctx, preconditions, ds.PreconditionsValue{}.Type(ctx))
	diags.Append(d...)
	data.Identity, d = convertGeneratedAttrValue[ds.IdentityValue](ctx, identity, ds.IdentityValue{}.Type(ctx))
	diags.Append(d...)
	data.Features, d = convertGeneratedAttrValue[types.List](ctx, features, types.ListType{ElemType: ds.FeaturesValue{}.Type(ctx)})
	diags.Append(d...)
	data.Artifacts, d = convertGeneratedAttrValue[types.List](ctx, artifacts, types.ListType{ElemType: ds.ArtifactsValue{}.Type(ctx)})
	diags.Append(d...)
	data.FollowUps, d = convertGeneratedAttrValue[types.List](ctx, followUps, types.ListType{ElemType: ds.FollowUpsValue{}.Type(ctx)})
	diags.Append(d...)
	data.Roles, d = convertGeneratedAttrValue[types.List](ctx, roles, types.ListType{ElemType: ds.RolesValue{}.Type(ctx)})
	diags.Append(d...)

	return diags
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
