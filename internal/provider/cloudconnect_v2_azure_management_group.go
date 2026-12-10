package provider

import (
	"context"
	"fmt"
	"strings"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_azure_management_group"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// populateState fetches the connection and maps it into state. On 404 it sets
// state.Id to null, so Read removes the resource.
func (r *cloudconnectV2AzureManagementGroupResource) populateState(ctx context.Context, state *cloudconnectV2AzureManagementGroupResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	apiResp, found, d := r.get(ctx, state.Id.ValueString(), "Error Reading Cloud Connect Azure Management Group")
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}
	if !found {
		state.Id = types.StringNull()
		return diags
	}

	diags.Append(mapCloudconnectV2AzureManagementGroupToModel(ctx, apiResp, state)...)
	return diags
}

// get fetches the connection. found is false on 404.
func (r *cloudconnectV2AzureManagementGroupResource) get(ctx context.Context, id, summary string) (apiResp *modelsv2.AzureCloudConnectManagementGroup, found bool, diags diag.Diagnostics) {
	getResp, err := r.client.GetAzureCloudConnectManagementGroupWithResponse(ctx, id, &modelsv2.GetAzureCloudConnectManagementGroupParams{})
	if err != nil {
		diags.AddError(summary, apiErrorDetail("Could not read Azure management group connection "+id, err))
		return nil, false, diags
	}
	if getResp.StatusCode() == 404 {
		return nil, false, diags
	}
	if getResp.StatusCode() != 200 {
		diags.AddError(summary, fmt.Sprintf("Could not read Azure management group connection %s, status: %d, body: %s",
			id, getResp.StatusCode(), string(getResp.Body)))
		return nil, false, diags
	}
	if getResp.JSON200 == nil {
		diags.AddError(summary, "Received an empty response body for Azure management group connection "+id)
		return nil, false, diags
	}
	return getResp.JSON200, true, diags
}

// mapCloudconnectV2AzureManagementGroupToModel maps every field of the API
// response into the model. Used by populateState (Read, import) and as phase 1
// of the overlay.
//
// The API stores tenant_id and management_group_id in lower case. The model's
// spelling is kept when it differs from the API's only in case, so a
// configuration that spells an id in upper or mixed case reads back without a
// change (the attributes replace the connection when they change otherwise).
// With no prior value (import), the API's spelling is used.
func mapCloudconnectV2AzureManagementGroupToModel(ctx context.Context, apiResp *modelsv2.AzureCloudConnectManagementGroup, state *cloudconnectV2AzureManagementGroupResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	state.Id = types.StringPointerValue(apiResp.Id)
	state.Etag = types.StringPointerValue(apiResp.Etag)
	state.Revision = types.StringPointerValue(apiResp.Revision)
	state.TenantId = keepSpellingIfEqualFold(state.TenantId, apiResp.TenantId)
	state.ManagementGroupId = keepSpellingIfEqualFold(state.ManagementGroupId, apiResp.ManagementGroupId)
	state.BindingId = types.StringPointerValue(apiResp.BindingId)
	state.CatalogVersion = types.StringPointerValue(nullableToPointer(apiResp.CatalogVersion))
	state.ClientUserAgent = types.StringPointerValue(nullableToPointer(apiResp.ClientUserAgent))

	// Legacy records (created through the console) may have no registeredVia.
	state.RegisteredVia = types.StringNull()
	if apiResp.RegisteredVia != nil {
		state.RegisteredVia = types.StringValue(string(*apiResp.RegisteredVia))
	}

	featureIDs, d := types.SetValueFrom(ctx, types.StringType, apiResp.FeatureIds)
	diags.Append(d...)
	state.FeatureIds = featureIDs

	registration, d := mapCloudconnectV2AzureRegistration(ctx, apiResp.Registration)
	diags.Append(d...)
	state.Registration = registration

	baselineChecks, d := mapCloudconnectV2AzureBaselineChecks(ctx, apiResp.BaselineChecks)
	diags.Append(d...)
	state.BaselineChecks = baselineChecks

	verification, d := mapCloudconnectV2AzureFeatureVerification(ctx, apiResp.FeatureVerification)
	diags.Append(d...)
	state.FeatureVerification = verification

	followUps, d := mapCloudconnectV2AzureFollowUps(ctx, apiResp.FollowUps)
	diags.Append(d...)
	state.FollowUps = followUps

	return diags
}

// cloudconnectV2AzureManagementGroupTerraformValue maps a connection with the
// resource's mapper and returns it as a Terraform value of the resource's
// generated schema. The data sources build their own generated types from it
// (convertGeneratedValue), so all three read the API the same way. The model
// starts empty, so tenant_id and management_group_id are the API's spelling
// (lower case).
func cloudconnectV2AzureManagementGroupTerraformValue(ctx context.Context, apiResp *modelsv2.AzureCloudConnectManagementGroup, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model cloudconnectV2AzureManagementGroupResourceModel
	diags := mapCloudconnectV2AzureManagementGroupToModel(ctx, apiResp, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model.CloudconnectV2AzureManagementGroupModel, attrTypes)
	diags.Append(d...)
	return tv, diags
}

// cloudconnectV2AzureManagementGroupAttrTypes returns the attribute types of
// the resource's generated schema (without timeouts, which Schema adds), the
// source shape of cloudconnectV2AzureManagementGroupTerraformValue.
func cloudconnectV2AzureManagementGroupAttrTypes(ctx context.Context) map[string]attr.Type {
	s := resource_cloudconnect_v2_azure_management_group.CloudconnectV2AzureManagementGroupResourceSchema(ctx)
	attrTypes := make(map[string]attr.Type, len(s.Attributes))
	for name, a := range s.Attributes {
		attrTypes[name] = a.GetType()
	}
	return attrTypes
}

// keepSpellingIfEqualFold returns prior when it is known and equals apiValue
// apart from case, and apiValue otherwise. Used for the Azure ids and names
// that the API compares without case (Cloud Connect management groups, billing
// subscriptions).
func keepSpellingIfEqualFold(prior types.String, apiValue string) types.String {
	if !prior.IsNull() && !prior.IsUnknown() && strings.EqualFold(prior.ValueString(), apiValue) {
		return prior
	}
	return types.StringValue(apiValue)
}

func mapCloudconnectV2AzureRegistration(ctx context.Context, apiRegistration *modelsv2.Registration) (resource_cloudconnect_v2_azure_management_group.RegistrationValue, diag.Diagnostics) {
	if apiRegistration == nil {
		return resource_cloudconnect_v2_azure_management_group.NewRegistrationValueNull(), nil
	}
	return resource_cloudconnect_v2_azure_management_group.NewRegistrationValue(
		resource_cloudconnect_v2_azure_management_group.RegistrationValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"registration_time": nullableTimeToString(apiRegistration.RegistrationTime),
			"status":            types.StringValue(string(apiRegistration.Status)),
		},
	)
}

func mapCloudconnectV2AzureBaselineChecks(ctx context.Context, apiChecks *modelsv2.BaselineChecks) (resource_cloudconnect_v2_azure_management_group.BaselineChecksValue, diag.Diagnostics) {
	if apiChecks == nil {
		return resource_cloudconnect_v2_azure_management_group.NewBaselineChecksValueNull(), nil
	}
	return resource_cloudconnect_v2_azure_management_group.NewBaselineChecksValue(
		resource_cloudconnect_v2_azure_management_group.BaselineChecksValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"check_time": nullableTimeToString(apiChecks.CheckTime),
			"status":     types.StringValue(string(apiChecks.Status)),
		},
	)
}

func mapCloudconnectV2AzureFeatureVerification(ctx context.Context, apiVerification *modelsv2.VerificationSummary) (resource_cloudconnect_v2_azure_management_group.FeatureVerificationValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	if apiVerification == nil {
		return resource_cloudconnect_v2_azure_management_group.NewFeatureVerificationValueNull(), diags
	}

	checkType := resource_cloudconnect_v2_azure_management_group.ChecksType{
		AttrTypes: resource_cloudconnect_v2_azure_management_group.ChecksValue{}.AttributeTypes(ctx),
	}
	checks := make([]attr.Value, 0)
	if apiVerification.Checks != nil {
		for _, c := range *apiVerification.Checks {
			missing := []string{}
			if c.MissingPermissions != nil {
				missing = *c.MissingPermissions
			}
			missingList, d := types.ListValueFrom(ctx, types.StringType, missing)
			diags.Append(d...)
			if d.HasError() {
				return resource_cloudconnect_v2_azure_management_group.NewFeatureVerificationValueNull(), diags
			}
			v, d := resource_cloudconnect_v2_azure_management_group.NewChecksValue(
				resource_cloudconnect_v2_azure_management_group.ChecksValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"binding_id":          types.StringValue(c.BindingId),
					"error_code":          types.StringPointerValue(c.ErrorCode),
					"feature_id":          types.StringValue(c.FeatureId),
					"missing_permissions": missingList,
					"observation_time":    nullableTimeToString(c.ObservationTime),
					"status":              types.StringValue(string(c.Status)),
				},
			)
			diags.Append(d...)
			if d.HasError() {
				return resource_cloudconnect_v2_azure_management_group.NewFeatureVerificationValueNull(), diags
			}
			checks = append(checks, v)
		}
	}
	checkList, d := types.ListValue(checkType, checks)
	diags.Append(d...)
	if d.HasError() {
		return resource_cloudconnect_v2_azure_management_group.NewFeatureVerificationValueNull(), diags
	}

	v, d := resource_cloudconnect_v2_azure_management_group.NewFeatureVerificationValue(
		resource_cloudconnect_v2_azure_management_group.FeatureVerificationValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"catalog_version":  types.StringPointerValue(nullableToPointer(apiVerification.CatalogVersion)),
			"checked_revision": types.StringPointerValue(nullableToPointer(apiVerification.CheckedRevision)),
			"checks":           checkList,
			"observation_time": nullableTimeToString(apiVerification.ObservationTime),
			"status":           types.StringValue(string(apiVerification.Status)),
		},
	)
	diags.Append(d...)
	return v, diags
}

func mapCloudconnectV2AzureFollowUps(ctx context.Context, apiFollowUps *[]modelsv2.FollowUp) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics

	followUpType := resource_cloudconnect_v2_azure_management_group.FollowUpsType{
		AttrTypes: resource_cloudconnect_v2_azure_management_group.FollowUpsValue{}.AttributeTypes(ctx),
	}
	followUps := make([]attr.Value, 0)
	if apiFollowUps != nil {
		for _, f := range *apiFollowUps {
			lastError := resource_cloudconnect_v2_azure_management_group.NewLastErrorValueNull()
			if e := nullableToPointer(f.LastError); e != nil {
				v, d := resource_cloudconnect_v2_azure_management_group.NewLastErrorValue(
					resource_cloudconnect_v2_azure_management_group.LastErrorValue{}.AttributeTypes(ctx),
					map[string]attr.Value{
						"code":      types.StringValue(e.Code),
						"message":   types.StringValue(e.Message),
						"operation": types.StringPointerValue(e.Operation),
					},
				)
				diags.Append(d...)
				if d.HasError() {
					return types.ListNull(followUpType), diags
				}
				lastError = v
			}
			v, d := resource_cloudconnect_v2_azure_management_group.NewFollowUpsValue(
				resource_cloudconnect_v2_azure_management_group.FollowUpsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"binding_id": types.StringValue(f.BindingId),
					"feature_id": types.StringPointerValue(nullableToPointer(f.FeatureId)),
					"kind":       types.StringValue(f.Kind),
					"last_error": lastError,
					"status":     types.StringValue(string(f.Status)),
				},
			)
			diags.Append(d...)
			if d.HasError() {
				return types.ListNull(followUpType), diags
			}
			followUps = append(followUps, v)
		}
	}
	list, d := types.ListValue(followUpType, followUps)
	diags.Append(d...)
	return list, diags
}

// overlayCloudconnectV2AzureManagementGroupComputedFields reconciles the plan
// with the API response after Create and Update (plan-first overlay).
//
//   - tenant_id, management_group_id, feature_ids: Required → never touched
//     (the planned spelling of the ids is kept; the API lower-cases them).
//   - id, binding_id, registered_via: stable Computed-only → always from the
//     API.
//   - etag, revision, registration, baseline_checks, feature_verification,
//     follow_ups, client_user_agent, catalog_version: volatile Computed-only →
//     from the API when unknown (ModifyPlan makes them unknown on every
//     update).
func overlayCloudconnectV2AzureManagementGroupComputedFields(ctx context.Context, apiResp *modelsv2.AzureCloudConnectManagementGroup, plan *cloudconnectV2AzureManagementGroupResourceModel) diag.Diagnostics {
	// Phase 1: the fully resolved state.
	resolved := *plan
	diags := mapCloudconnectV2AzureManagementGroupToModel(ctx, apiResp, &resolved)
	if diags.HasError() {
		return diags
	}

	// Phase 2: stable Computed-only.
	plan.Id = resolved.Id
	plan.BindingId = resolved.BindingId
	plan.RegisteredVia = resolved.RegisteredVia

	// Volatile Computed-only.
	if plan.Etag.IsUnknown() {
		plan.Etag = resolved.Etag
	}
	if plan.Revision.IsUnknown() {
		plan.Revision = resolved.Revision
	}
	if plan.Registration.IsUnknown() {
		plan.Registration = resolved.Registration
	}
	if plan.BaselineChecks.IsUnknown() {
		plan.BaselineChecks = resolved.BaselineChecks
	}
	if plan.FeatureVerification.IsUnknown() {
		plan.FeatureVerification = resolved.FeatureVerification
	}
	if plan.FollowUps.IsUnknown() {
		plan.FollowUps = resolved.FollowUps
	}
	if plan.ClientUserAgent.IsUnknown() {
		plan.ClientUserAgent = resolved.ClientUserAgent
	}
	if plan.CatalogVersion.IsUnknown() {
		plan.CatalogVersion = resolved.CatalogVersion
	}

	return diags
}

// toCreateRequest builds the create body from the plan. The ids are sent as
// configured: the API lower-cases them.
func (plan *cloudconnectV2AzureManagementGroupResourceModel) toCreateRequest(ctx context.Context) (modelsv2.AzureCloudConnectManagementGroupCreate, diag.Diagnostics) {
	var diags diag.Diagnostics

	req := modelsv2.AzureCloudConnectManagementGroupCreate{
		TenantId:          plan.TenantId.ValueString(),
		ManagementGroupId: plan.ManagementGroupId.ValueString(),
	}
	diags.Append(plan.FeatureIds.ElementsAs(ctx, &req.FeatureIds, false)...)
	return req, diags
}

// toUpdateRequest builds the JSON Merge Patch body. feature_ids is always sent
// (it replaces the stored set).
func (plan *cloudconnectV2AzureManagementGroupResourceModel) toUpdateRequest(ctx context.Context) (modelsv2.AzureCloudConnectManagementGroupPatch, diag.Diagnostics) {
	var diags diag.Diagnostics

	var featureIDs []string
	diags.Append(plan.FeatureIds.ElementsAs(ctx, &featureIDs, false)...)
	return modelsv2.AzureCloudConnectManagementGroupPatch{FeatureIds: &featureIDs}, diags
}
