package provider

import (
	"context"

	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Helpers shared across the onboarding v2 requirements data sources
// (doit_cloudconnect_v2_{aws,azure,gcp}_requirements and
// doit_billing_v2_{aws,azure,gcp}_requirements).
//
// The object mappers build the nested objects the Cloud Connect requirements
// responses of every cloud share (features, artifacts, identity,
// preconditions, follow-ups, roles, additional scopes). They return the AWS
// requirements data source's generated types as the canonical wire shape; the
// Azure and GCP requirements data sources convert their results to their own
// generated types via convertGeneratedAttrValue.

// cloudconnectV2RequirementsEchoedInput is an input that the response
// echoes: Optional+Computed, so an omitted input shows the API's value.
func cloudconnectV2RequirementsEchoedInput(description string) schema.StringAttribute {
	return schema.StringAttribute{
		Optional:            true,
		Computed:            true,
		Description:         description,
		MarkdownDescription: description,
	}
}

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
