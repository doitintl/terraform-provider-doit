package provider

import (
	"context"

	awsds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"
	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// setCloudconnectV2GcpRequirementsUnknown sets every value a read takes from
// the API to unknown, for a configuration that is not fully known. The inputs
// stay as configured. The echoed inputs (organization_id, project_id,
// dataset_id, policy_version) stay as configured when set; when null, a read
// fills them from the response, so they are unknown too.
func setCloudconnectV2GcpRequirementsUnknown(ctx context.Context, data *cloudconnectV2GcpRequirementsDataSourceModel) {
	for _, echo := range []*types.String{&data.OrganizationId, &data.ProjectId, &data.DatasetId, &data.PolicyVersion} {
		if echo.IsNull() {
			*echo = types.StringUnknown()
		}
	}
	data.CatalogVersion = types.StringUnknown()
	data.Permissions = types.ListUnknown(types.StringType)
	data.AdditionalScopes = types.ListUnknown(ds.AdditionalScopesValue{}.Type(ctx))
	data.Preconditions = ds.NewPreconditionsValueUnknown()
	data.Identity = ds.NewIdentityValueUnknown()
	data.Features = types.ListUnknown(ds.FeaturesValue{}.Type(ctx))
	data.Artifacts = types.ListUnknown(ds.ArtifactsValue{}.Type(ctx))
	data.FollowUps = types.ListUnknown(ds.FollowUpsValue{}.Type(ctx))
}

// mapCloudconnectV2GcpRequirementsToModel maps the response into data. The
// echoed inputs are written only where the configuration leaves them null,
// so a configured value is never replaced. Every list is [] rather than null
// when the API sends none, so it can be iterated with for_each.
//
// The response shares its nested objects (features, artifacts, identity,
// preconditions, follow-ups, additional scopes) with the AWS requirements.
// They are mapped once with the shared mappers in cloudconnect_v2_requirements.go
// and converted to this data source's generated types through their Terraform
// values (convertGeneratedAttrValue); the two schemas have the same shape there
// because both are generated from the same components.
func mapCloudconnectV2GcpRequirementsToModel(ctx context.Context, apiResp *modelsv2.GcpRequirementsResponse, data *cloudconnectV2GcpRequirementsDataSourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	var d diag.Diagnostics

	if data.OrganizationId.IsNull() {
		data.OrganizationId = types.StringPointerValue(nullableToPointer(apiResp.OrganizationId))
	}
	if data.ProjectId.IsNull() {
		data.ProjectId = types.StringPointerValue(nullableToPointer(apiResp.ProjectId))
	}
	if data.DatasetId.IsNull() {
		data.DatasetId = types.StringPointerValue(nullableToPointer(apiResp.DatasetId))
	}
	if data.PolicyVersion.IsNull() {
		data.PolicyVersion = types.StringValue(apiResp.PolicyVersion)
	}
	data.CatalogVersion = types.StringValue(apiResp.CatalogVersion)
	data.Permissions, d = mapStringList(ctx, &apiResp.Permissions)
	diags.Append(d...)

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
	additionalScopes, d := mapCloudconnectV2RequirementsList(ctx, awsds.AdditionalScopesValue{}.Type(ctx), apiResp.AdditionalScopes, mapCloudconnectV2RequirementsAdditionalScope)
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
	data.AdditionalScopes, d = convertGeneratedAttrValue[types.List](ctx, additionalScopes, types.ListType{ElemType: ds.AdditionalScopesValue{}.Type(ctx)})
	diags.Append(d...)

	return diags
}
