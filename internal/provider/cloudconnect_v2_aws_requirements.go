package provider

import (
	"context"

	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// Inputs of the request body. The generator builds the schema from the
// response only, so these are added in Schema() and read with As.
type (
	cloudconnectV2AwsRequirementsFeatureInputs struct {
		RealTimeData types.Object `tfsdk:"real_time_data"`
	}
	cloudconnectV2AwsRequirementsRealTimeData struct {
		BucketName   types.String `tfsdk:"bucket_name"`
		BucketRegion types.String `tfsdk:"bucket_region"`
	}
	cloudconnectV2AwsRequirementsDiscoveryInputs struct {
		ManagementAccountId types.String `tfsdk:"management_account_id"`
	}
)

// toCloudconnectV2AwsRequirementsRequest builds the request body from the
// configuration. Read calls it only with a fully known configuration, and
// every optional input that is null is left out. dryRun is never sent.
func (data *cloudconnectV2AwsRequirementsDataSourceModel) toCloudconnectV2AwsRequirementsRequest(ctx context.Context) (modelsv2.AwsRequirementsRequest, diag.Diagnostics) {
	var diags diag.Diagnostics
	body := modelsv2.AwsRequirementsRequest{
		ScopeKind:           modelsv2.AwsRequirementsRequestScopeKind(data.ScopeKind.ValueString()),
		AccountId:           data.AccountId.ValueStringPointer(),
		ManagementAccountId: data.ManagementAccountId.ValueStringPointer(),
		TargetId:            data.TargetId.ValueStringPointer(),
		PolicyVersion:       data.PolicyVersion.ValueStringPointer(),
	}

	if !data.FeatureIds.IsNull() {
		featureIDs := []string{}
		diags.Append(data.FeatureIds.ElementsAs(ctx, &featureIDs, false)...)
		body.FeatureIds = &featureIDs
	}

	if !data.FeatureInputs.IsNull() {
		var inputs cloudconnectV2AwsRequirementsFeatureInputs
		diags.Append(data.FeatureInputs.As(ctx, &inputs, basetypes.ObjectAsOptions{})...)
		featureInputs := modelsv2.AwsFeatureInputs{}
		if !inputs.RealTimeData.IsNull() {
			var rtd cloudconnectV2AwsRequirementsRealTimeData
			diags.Append(inputs.RealTimeData.As(ctx, &rtd, basetypes.ObjectAsOptions{})...)
			featureInputs.RealTimeData = valueToNullable(modelsv2.AwsRealTimeDataInputs{
				BucketName:   rtd.BucketName.ValueString(),
				BucketRegion: rtd.BucketRegion.ValueString(),
			})
		}
		body.FeatureInputs = &featureInputs
	}

	if !data.DiscoveryInputs.IsNull() {
		var discovery cloudconnectV2AwsRequirementsDiscoveryInputs
		diags.Append(data.DiscoveryInputs.As(ctx, &discovery, basetypes.ObjectAsOptions{})...)
		body.DiscoveryInputs = &modelsv2.AwsRequirementsRequestDiscoveryInputs{
			ManagementAccountId: discovery.ManagementAccountId.ValueStringPointer(),
		}
	}

	return body, diags
}

// setCloudconnectV2AwsRequirementsUnknown sets every value a read takes from
// the API to unknown, for a configuration that is not fully known. The inputs
// stay as configured. The echoed inputs (account_id, management_account_id,
// target_id, policy_version) stay as configured when set; when null, a read
// fills them from the response, so they are unknown too.
func setCloudconnectV2AwsRequirementsUnknown(ctx context.Context, data *cloudconnectV2AwsRequirementsDataSourceModel) {
	for _, echo := range []*types.String{&data.AccountId, &data.ManagementAccountId, &data.TargetId, &data.PolicyVersion} {
		if echo.IsNull() {
			*echo = types.StringUnknown()
		}
	}
	data.CatalogVersion = types.StringUnknown()
	data.PayerAccountId = types.StringUnknown()
	data.TrustPolicyDocument = types.StringUnknown()
	data.Variant = types.StringUnknown()
	data.Identity = ds.NewIdentityValueUnknown()
	data.Preconditions = ds.NewPreconditionsValueUnknown()
	data.Artifacts = types.ListUnknown(ds.ArtifactsValue{}.Type(ctx))
	data.AuxiliaryRoles = types.ListUnknown(ds.AuxiliaryRolesValue{}.Type(ctx))
	data.Features = types.ListUnknown(ds.FeaturesValue{}.Type(ctx))
	data.FollowUps = types.ListUnknown(ds.FollowUpsValue{}.Type(ctx))
	data.InlinePolicies = types.ListUnknown(ds.InlinePoliciesValue{}.Type(ctx))
	data.ManagedPolicyArns = types.ListUnknown(types.StringType)
	data.OidcProviders = types.ListUnknown(ds.OidcProvidersValue{}.Type(ctx))
	data.Policies = types.ListUnknown(ds.PoliciesValue{}.Type(ctx))
}

// mapCloudconnectV2AwsRequirementsToModel maps the response into data. The
// echoed inputs are written only where the configuration leaves them null,
// so a configured value is never replaced. Every list is [] rather than null
// when the API sends none, so it can be iterated with for_each.
func mapCloudconnectV2AwsRequirementsToModel(ctx context.Context, apiResp *modelsv2.AwsRequirementsResponse, data *cloudconnectV2AwsRequirementsDataSourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	var d diag.Diagnostics

	if data.AccountId.IsNull() {
		data.AccountId = types.StringPointerValue(nullableToPointer(apiResp.AccountId))
	}
	if data.ManagementAccountId.IsNull() {
		data.ManagementAccountId = types.StringPointerValue(nullableToPointer(apiResp.ManagementAccountId))
	}
	if data.TargetId.IsNull() {
		data.TargetId = types.StringPointerValue(nullableToPointer(apiResp.TargetId))
	}
	if data.PolicyVersion.IsNull() {
		data.PolicyVersion = types.StringValue(apiResp.PolicyVersion)
	}

	data.CatalogVersion = types.StringValue(apiResp.CatalogVersion)
	data.PayerAccountId = types.StringPointerValue(nullableToPointer(apiResp.PayerAccountId))
	data.TrustPolicyDocument = types.StringPointerValue(nullableToPointer(apiResp.TrustPolicyDocument))
	data.Variant = types.StringNull()
	if variant := nullableToPointer(apiResp.Variant); variant != nil {
		data.Variant = types.StringValue(string(*variant))
	}

	data.Preconditions, d = mapCloudconnectV2RequirementsPreconditions(ctx, apiResp.Preconditions)
	diags.Append(d...)
	data.Identity, d = mapCloudconnectV2RequirementsIdentity(ctx, apiResp.Identity)
	diags.Append(d...)

	data.Features, d = mapCloudconnectV2RequirementsList(ctx, ds.FeaturesValue{}.Type(ctx), apiResp.Features, mapCloudconnectV2RequirementsFeature)
	diags.Append(d...)
	data.Artifacts, d = mapCloudconnectV2RequirementsList(ctx, ds.ArtifactsValue{}.Type(ctx), apiResp.Artifacts, mapCloudconnectV2RequirementsArtifact)
	diags.Append(d...)
	data.FollowUps, d = mapCloudconnectV2RequirementsList(ctx, ds.FollowUpsValue{}.Type(ctx), apiResp.FollowUps, mapCloudconnectV2RequirementsFollowUp)
	diags.Append(d...)
	data.InlinePolicies, d = mapCloudconnectV2RequirementsList(ctx, ds.InlinePoliciesValue{}.Type(ctx), apiResp.InlinePolicies, mapCloudconnectV2RequirementsInlinePolicy)
	diags.Append(d...)
	data.Policies, d = mapCloudconnectV2RequirementsList(ctx, ds.PoliciesValue{}.Type(ctx), apiResp.Policies, mapCloudconnectV2RequirementsPolicy)
	diags.Append(d...)
	data.ManagedPolicyArns, d = mapStringList(ctx, &apiResp.ManagedPolicyArns)
	diags.Append(d...)
	data.AuxiliaryRoles, d = mapCloudconnectV2RequirementsList(ctx, ds.AuxiliaryRolesValue{}.Type(ctx), apiResp.AuxiliaryRoles, mapCloudconnectV2RequirementsAuxiliaryRole)
	diags.Append(d...)
	data.OidcProviders, d = mapCloudconnectV2RequirementsList(ctx, ds.OidcProvidersValue{}.Type(ctx), apiResp.OidcProviders, mapCloudconnectV2RequirementsOidcProvider)
	diags.Append(d...)

	return diags
}

// mapCloudconnectV2RequirementsInlinePolicy maps an inline policy of the
// primary role or of an auxiliary role (one generated type for both).
func mapCloudconnectV2RequirementsInlinePolicy(ctx context.Context, p modelsv2.AwsIamPolicyDocument) (ds.InlinePoliciesValue, diag.Diagnostics) {
	return ds.NewInlinePoliciesValue(ds.InlinePoliciesValue{}.AttributeTypes(ctx), cloudconnectV2RequirementsPolicyAttributes(p))
}

func mapCloudconnectV2RequirementsPolicy(ctx context.Context, p modelsv2.AwsIamPolicyDocument) (ds.PoliciesValue, diag.Diagnostics) {
	return ds.NewPoliciesValue(ds.PoliciesValue{}.AttributeTypes(ctx), cloudconnectV2RequirementsPolicyAttributes(p))
}

func cloudconnectV2RequirementsPolicyAttributes(p modelsv2.AwsIamPolicyDocument) map[string]attr.Value {
	return map[string]attr.Value{
		"name":        types.StringValue(p.Name),
		"description": types.StringPointerValue(p.Description),
		"document":    types.StringValue(p.Document),
	}
}

func mapCloudconnectV2RequirementsAuxiliaryRole(ctx context.Context, r modelsv2.AwsIamAuxiliaryRole) (ds.AuxiliaryRolesValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	managedPolicyArns, d := mapStringList(ctx, &r.ManagedPolicyArns)
	diags.Append(d...)
	inlinePolicies, d := mapCloudconnectV2RequirementsList(ctx, ds.InlinePoliciesValue{}.Type(ctx), r.InlinePolicies, mapCloudconnectV2RequirementsInlinePolicy)
	diags.Append(d...)
	tags, d := mapCloudconnectV2RequirementsStringMap(ctx, r.Tags)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewAuxiliaryRolesValueNull(), diags
	}
	value, d := ds.NewAuxiliaryRolesValue(ds.AuxiliaryRolesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"key":                   types.StringValue(r.Key),
		"role_name":             types.StringValue(r.RoleName),
		"description":           types.StringPointerValue(r.Description),
		"max_session_duration":  types.StringPointerValue(r.MaxSessionDuration),
		"trust_policy_document": types.StringValue(r.TrustPolicyDocument),
		"managed_policy_arns":   managedPolicyArns,
		"inline_policies":       inlinePolicies,
		"tags":                  tags,
	})
	diags.Append(d...)
	return value, diags
}

func mapCloudconnectV2RequirementsOidcProvider(ctx context.Context, p modelsv2.AwsIamOidcProvider) (ds.OidcProvidersValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	clientIDs, d := mapStringList(ctx, &p.ClientIdList)
	diags.Append(d...)
	thumbprints, d := mapStringList(ctx, &p.ThumbprintList)
	diags.Append(d...)
	tags, d := mapCloudconnectV2RequirementsStringMap(ctx, p.Tags)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewOidcProvidersValueNull(), diags
	}
	value, d := ds.NewOidcProvidersValue(ds.OidcProvidersValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"key":             types.StringValue(p.Key),
		"url":             types.StringValue(p.Url),
		"client_id_list":  clientIDs,
		"thumbprint_list": thumbprints,
		"tags":            tags,
	})
	diags.Append(d...)
	return value, diags
}
