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

// The mappers below build the nested objects the requirements responses of
// every cloud share (features, artifacts, identity, preconditions,
// follow-ups, roles). They return this data source's generated types; the
// Azure requirements data source converts their results to its own types
// (mapCloudconnectV2AzureRequirementsToModel).

// mapCloudconnectV2RequirementsList maps items to a list of elemType, [] for
// none.
func mapCloudconnectV2RequirementsList[T any, V attr.Value](ctx context.Context, elemType attr.Type, items []T, mapItem func(context.Context, T) (V, diag.Diagnostics)) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	values := make([]attr.Value, 0, len(items))
	for _, item := range items {
		value, d := mapItem(ctx, item)
		diags.Append(d...)
		if d.HasError() {
			return types.ListNull(elemType), diags
		}
		values = append(values, value)
	}
	list, d := types.ListValue(elemType, values)
	diags.Append(d...)
	return list, diags
}

// mapCloudconnectV2RequirementsStringMap maps a map of strings, {} for none:
// a nil pointer, or a pointer to a nil map (a non-pointer field the API sent
// as null or left out).
func mapCloudconnectV2RequirementsStringMap(ctx context.Context, m *map[string]string) (types.Map, diag.Diagnostics) {
	if m == nil || *m == nil {
		return types.MapValueFrom(ctx, types.StringType, map[string]string{})
	}
	return types.MapValueFrom(ctx, types.StringType, *m)
}

func mapCloudconnectV2RequirementsPreconditions(ctx context.Context, p modelsv2.RequirementsPreconditions) (ds.PreconditionsValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	findings, d := mapCloudconnectV2RequirementsList(ctx, ds.FindingsValue{}.Type(ctx), p.Findings, mapCloudconnectV2RequirementsFinding)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewPreconditionsValueNull(), diags
	}
	value, d := ds.NewPreconditionsValue(ds.PreconditionsValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"status":   types.StringValue(string(p.Status)),
		"findings": findings,
	})
	diags.Append(d...)
	return value, diags
}

func mapCloudconnectV2RequirementsIdentity(ctx context.Context, i modelsv2.RequirementsIdentity) (ds.IdentityValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	findings, d := mapCloudconnectV2RequirementsList(ctx, ds.FindingsValue{}.Type(ctx), sliceFromPointer(i.Findings), mapCloudconnectV2RequirementsFinding)
	diags.Append(d...)
	trustedPrincipals, d := mapStringList(ctx, i.TrustedPrincipals)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewIdentityValueNull(), diags
	}
	kind := types.StringNull()
	if i.Kind != nil {
		kind = types.StringValue(string(*i.Kind))
	}
	value, d := ds.NewIdentityValue(ds.IdentityValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"status":                     types.StringValue(string(i.Status)),
		"kind":                       kind,
		"role_name":                  types.StringPointerValue(i.RoleName),
		"external_id":                types.StringPointerValue(i.ExternalId),
		"trusted_principals":         trustedPrincipals,
		"application_id":             types.StringPointerValue(i.ApplicationId),
		"customer_binding":           types.StringPointerValue(i.CustomerBinding),
		"service_account_email":      types.StringPointerValue(i.ServiceAccountEmail),
		"service_account_project_id": types.StringPointerValue(i.ServiceAccountProjectId),
		"service_account_id":         types.StringPointerValue(i.ServiceAccountId),
		"impersonation_principal":    types.StringPointerValue(i.ImpersonationPrincipal),
		"impersonation_role":         types.StringPointerValue(i.ImpersonationRole),
		"findings":                   findings,
	})
	diags.Append(d...)
	return value, diags
}

func mapCloudconnectV2RequirementsFinding(ctx context.Context, f modelsv2.OnboardingFinding) (ds.FindingsValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	missingInputs, d := mapStringList(ctx, f.MissingInputs)
	diags.Append(d...)
	missingPermissions, d := mapStringList(ctx, f.MissingPermissions)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewFindingsValueNull(), diags
	}
	value, d := ds.NewFindingsValue(ds.FindingsValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"code":                types.StringValue(f.Code),
		"message":             types.StringValue(f.Message),
		"field":               types.StringPointerValue(f.Field),
		"feature_id":          types.StringPointerValue(f.FeatureId),
		"missing_inputs":      missingInputs,
		"missing_permissions": missingPermissions,
	})
	diags.Append(d...)
	return value, diags
}

func mapCloudconnectV2RequirementsFeature(ctx context.Context, f modelsv2.RequirementsFeature) (ds.FeaturesValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	requiredInputs, d := mapCloudconnectV2RequirementsList(ctx, ds.RequiredInputsValue{}.Type(ctx), sliceFromPointer(f.RequiredInputs), mapCloudconnectV2RequirementsRequiredInput)
	diags.Append(d...)
	resolvedInputs, d := mapCloudconnectV2RequirementsStringMap(ctx, f.ResolvedInputs)
	diags.Append(d...)
	permissions, d := mapStringList(ctx, f.Permissions)
	diags.Append(d...)
	managedPolicies, d := mapStringList(ctx, f.ManagedPolicies)
	diags.Append(d...)
	roles, d := mapCloudconnectV2RequirementsList(ctx, ds.RolesValue{}.Type(ctx), sliceFromPointer(f.Roles), mapCloudconnectV2RequirementsRole)
	diags.Append(d...)
	healthChecks, d := mapStringList(ctx, f.HealthChecks)
	diags.Append(d...)
	additionalScopes, d := mapCloudconnectV2RequirementsList(ctx, ds.AdditionalScopesValue{}.Type(ctx), sliceFromPointer(f.AdditionalScopes), mapCloudconnectV2RequirementsAdditionalScope)
	diags.Append(d...)
	findings, d := mapCloudconnectV2RequirementsList(ctx, ds.FindingsValue{}.Type(ctx), sliceFromPointer(f.Findings), mapCloudconnectV2RequirementsFinding)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewFeaturesValueNull(), diags
	}
	value, d := ds.NewFeaturesValue(ds.FeaturesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"id":                     types.StringValue(f.Id),
		"status":                 types.StringValue(string(f.Status)),
		"requirements_satisfied": types.BoolValue(f.RequirementsSatisfied),
		"required_inputs":        requiredInputs,
		"resolved_inputs":        resolvedInputs,
		"permissions":            permissions,
		"managed_policies":       managedPolicies,
		"roles":                  roles,
		"health_checks":          healthChecks,
		"additional_scopes":      additionalScopes,
		"findings":               findings,
	})
	diags.Append(d...)
	return value, diags
}

func mapCloudconnectV2RequirementsRequiredInput(ctx context.Context, i modelsv2.RequiredInput) (ds.RequiredInputsValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	allowedValues, d := mapStringList(ctx, i.AllowedValues)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewRequiredInputsValueNull(), diags
	}
	value, d := ds.NewRequiredInputsValue(ds.RequiredInputsValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"name":           types.StringValue(i.Name),
		"type":           types.StringValue(string(i.Type)),
		"required":       types.BoolValue(i.Required),
		"description":    types.StringPointerValue(i.Description),
		"allowed_values": allowedValues,
		"default":        types.StringPointerValue(i.Default),
	})
	diags.Append(d...)
	return value, diags
}

func mapCloudconnectV2RequirementsRole(ctx context.Context, r modelsv2.AzureRoleRequirement) (ds.RolesValue, diag.Diagnostics) {
	return ds.NewRolesValue(ds.RolesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"name":               types.StringValue(r.Name),
		"role_definition_id": types.StringValue(r.RoleDefinitionId.String()),
	})
}

func mapCloudconnectV2RequirementsAdditionalScope(ctx context.Context, s modelsv2.PermissionFragment) (ds.AdditionalScopesValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	permissions, d := mapStringList(ctx, &s.Permissions)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewAdditionalScopesValueNull(), diags
	}
	value, d := ds.NewAdditionalScopesValue(ds.AdditionalScopesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"scope_kind":  types.StringValue(s.ScopeKind),
		"permissions": permissions,
		"recipient":   types.StringValue(s.Recipient),
		"phase":       types.StringValue(s.Phase),
	})
	diags.Append(d...)
	return value, diags
}

func mapCloudconnectV2RequirementsArtifact(ctx context.Context, a modelsv2.RequirementsArtifact) (ds.ArtifactsValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	requiredTools, d := mapStringList(ctx, a.RequiredTools)
	diags.Append(d...)
	files, d := mapCloudconnectV2RequirementsList(ctx, ds.FilesValue{}.Type(ctx), sliceFromPointer(a.Files), mapCloudconnectV2RequirementsFile)
	diags.Append(d...)
	changes, d := mapCloudconnectV2RequirementsList(ctx, ds.ChangesValue{}.Type(ctx), sliceFromPointer(a.Changes), mapCloudconnectV2RequirementsChange)
	diags.Append(d...)
	trustStatements, d := mapCloudconnectV2RequirementsList(ctx, ds.TrustStatementsValue{}.Type(ctx), sliceFromPointer(a.TrustStatements), mapCloudconnectV2RequirementsTrustStatement)
	diags.Append(d...)
	registrationHandoff, d := mapCloudconnectV2RequirementsRegistrationHandoff(ctx, nullableToPointer(a.RegistrationHandoff))
	diags.Append(d...)
	findings, d := mapCloudconnectV2RequirementsList(ctx, ds.FindingsValue{}.Type(ctx), sliceFromPointer(a.Findings), mapCloudconnectV2RequirementsFinding)
	diags.Append(d...)
	update, d := mapCloudconnectV2RequirementsUpdate(ctx, a.Update)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewArtifactsValueNull(), diags
	}
	value, d := ds.NewArtifactsValue(ds.ArtifactsValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"artifact_id":            types.StringValue(a.ArtifactId),
		"kind":                   types.StringValue(string(a.Kind)),
		"source":                 types.StringPointerValue(a.Source),
		"registration":           types.StringValue(string(a.Registration)),
		"requirements_satisfied": types.BoolValue(a.RequirementsSatisfied),
		"version":                types.StringPointerValue(a.Version),
		"entrypoint":             types.StringPointerValue(a.Entrypoint),
		"template_url":           types.StringPointerValue(a.TemplateUrl),
		"inline_content":         types.StringPointerValue(a.InlineContent),
		"required_tools":         requiredTools,
		"files":                  files,
		"changes":                changes,
		"parameters":             mapFreeformJSON(a.Parameters),
		"trust_statements":       trustStatements,
		"registration_handoff":   registrationHandoff,
		"findings":               findings,
		"update":                 update,
	})
	diags.Append(d...)
	return value, diags
}

func mapCloudconnectV2RequirementsFile(ctx context.Context, f modelsv2.ArtifactFile) (ds.FilesValue, diag.Diagnostics) {
	return ds.NewFilesValue(ds.FilesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"path":   types.StringValue(f.Path),
		"url":    types.StringValue(f.Url),
		"sha256": types.StringValue(f.Sha256),
	})
}

func mapCloudconnectV2RequirementsChange(ctx context.Context, c modelsv2.ArtifactChange) (ds.ChangesValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	values, d := mapStringList(ctx, c.Values)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewChangesValueNull(), diags
	}
	value, d := ds.NewChangesValue(ds.ChangesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"action":   types.StringValue(c.Action),
		"resource": types.StringValue(c.Resource),
		"role":     types.StringPointerValue(c.Role),
		"member":   types.StringPointerValue(c.Member),
		"values":   values,
	})
	diags.Append(d...)
	return value, diags
}

func mapCloudconnectV2RequirementsTrustStatement(ctx context.Context, s modelsv2.RequirementsArtifactTrustStatementsItem) (ds.TrustStatementsValue, diag.Diagnostics) {
	return ds.NewTrustStatementsValue(ds.TrustStatementsValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"principal":   types.StringValue(s.Principal),
		"external_id": types.StringPointerValue(s.ExternalId),
	})
}

// mapCloudconnectV2RequirementsRegistrationHandoff maps registrationHandoff,
// null when the API sends none.
func mapCloudconnectV2RequirementsRegistrationHandoff(ctx context.Context, h *modelsv2.RegistrationHandoff) (ds.RegistrationHandoffValue, diag.Diagnostics) {
	if h == nil {
		return ds.NewRegistrationHandoffValueNull(), nil
	}
	var diags diag.Diagnostics
	formFields, d := mapCloudconnectV2RequirementsStringMap(ctx, h.FormFields)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewRegistrationHandoffValueNull(), diags
	}
	value, d := ds.NewRegistrationHandoffValue(ds.RegistrationHandoffValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"method":          types.StringValue(string(h.Method)),
		"endpoint_path":   types.StringValue(h.EndpointPath),
		"connection_id":   types.StringPointerValue(h.ConnectionId),
		"descriptor_file": types.StringPointerValue(h.DescriptorFile),
		"form_fields":     formFields,
	})
	diags.Append(d...)
	return value, diags
}

// mapCloudconnectV2RequirementsUpdate maps the CloudFormation update
// instructions, null when the API sends none.
func mapCloudconnectV2RequirementsUpdate(ctx context.Context, u *modelsv2.CloudFormationUpdate) (ds.UpdateValue, diag.Diagnostics) {
	if u == nil {
		return ds.NewUpdateValueNull(), nil
	}
	var diags diag.Diagnostics
	parameters, d := mapCloudconnectV2RequirementsList(ctx, ds.ParametersValue{}.Type(ctx), u.Parameters, mapCloudconnectV2RequirementsCloudFormationParameter)
	diags.Append(d...)
	preserved, d := mapStringList(ctx, u.PreservedParameters)
	diags.Append(d...)
	stackSet := ds.NewStackSetValueNull()
	if u.StackSet != nil {
		var stackSetParameters types.List
		stackSetParameters, d = mapCloudconnectV2RequirementsList(ctx, ds.ParametersValue{}.Type(ctx), u.StackSet.Parameters, mapCloudconnectV2RequirementsCloudFormationParameter)
		diags.Append(d...)
		if diags.HasError() {
			return ds.NewUpdateValueNull(), diags
		}
		stackSet, d = ds.NewStackSetValue(ds.StackSetValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"stack_set_name": types.StringValue(u.StackSet.StackSetName),
			"parameters":     stackSetParameters,
		})
		diags.Append(d...)
	}
	if diags.HasError() {
		return ds.NewUpdateValueNull(), diags
	}
	value, d := ds.NewUpdateValue(ds.UpdateValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"stack_name":           types.StringValue(u.StackName),
		"parameters":           parameters,
		"preserved_parameters": preserved,
		"stack_set":            stackSet,
	})
	diags.Append(d...)
	return value, diags
}

func mapCloudconnectV2RequirementsCloudFormationParameter(ctx context.Context, p modelsv2.CloudFormationParameter) (ds.ParametersValue, diag.Diagnostics) {
	usePrevious := types.BoolNull()
	if p.UsePreviousValue != nil {
		usePrevious = types.BoolValue(bool(*p.UsePreviousValue))
	}
	return ds.NewParametersValue(ds.ParametersValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"parameter_key":      types.StringValue(p.ParameterKey),
		"parameter_value":    types.StringPointerValue(p.ParameterValue),
		"use_previous_value": usePrevious,
	})
}

func mapCloudconnectV2RequirementsFollowUp(ctx context.Context, f modelsv2.RequirementsFollowUp) (ds.FollowUpsValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	requiredFor, d := mapStringList(ctx, &f.RequiredFor)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewFollowUpsValueNull(), diags
	}
	value, d := ds.NewFollowUpsValue(ds.FollowUpsValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"kind":         types.StringValue(f.Kind),
		"executor":     types.StringValue(string(f.Executor)),
		"required_for": requiredFor,
	})
	diags.Append(d...)
	return value, diags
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
