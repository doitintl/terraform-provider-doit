package provider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_sharing"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// sharingResetForbiddenHint explains a 403 from the reset in Delete. The reset
// changes public access, so a service account without Cloud Analytics Admin is
// refused (omni#75521, CMP-58194). Probed on the CI tenant 2026-12-15: a
// cloudAnalyticsUser service account resetting a report shared as editor, and
// an allocationsAdmin service account resetting an allocation to viewer, both
// got 403 "changing public access with a service account requires the Cloud
// Analytics Admin permission"; a cloudAnalyticsAdmin service account got 200.
// Every other error gets no hint.
func sharingResetForbiddenHint(err error, resType string) string {
	apiErr, ok := asAPIError(err)
	if !ok || apiErr.StatusCode != http.StatusForbidden {
		return ""
	}
	reset := "removes public access"
	if resType == sharingAllocationsResourceType {
		reset = `sets public access to "viewer"`
	}
	return "\n\nDestroying doit_sharing resets the permissions to the owner alone and " + reset + ". " +
		"A service account token can change public access only with the Cloud Analytics Admin permission " +
		"(cloudAnalyticsAdmin). Destroy with a user token or such a service account, or stop managing the sharing " +
		"without resetting it with a removed block and lifecycle { destroy = false }."
}

// populateState reads the current permissions from the API and populates the state model.
// On 404, sets Id to null to signal the caller to call RemoveResource().
func (r *sharingResource) populateState(ctx context.Context, state *sharingResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	resType := state.ResourceType.ValueString()
	resID := state.ResourceId.ValueString()

	getResp, err := r.client.GetResourcePermissionWithResponse(
		ctx,
		models.GetResourcePermissionParamsResourceType(resType),
		resID,
	)
	if err != nil {
		diags.AddError(
			"Error Reading Resource Sharing",
			"Could not read resource permissions: "+err.Error(),
		)
		return diags
	}

	// Handle externally deleted resource
	if getResp.StatusCode() == 404 {
		state.Id = types.StringNull()
		return diags
	}

	if getResp.StatusCode() != 200 || getResp.JSON200 == nil {
		diags.AddError(
			"Error Reading Resource Sharing",
			fmt.Sprintf("Could not read resource permissions, status: %d, body: %s", getResp.StatusCode(), string(getResp.Body)),
		)
		return diags
	}

	diags.Append(mapSharingToModel(ctx, getResp.JSON200, state)...)
	return diags
}

// mapSharingToModel maps the full API response to the Terraform model.
// Used by Read and ImportState (not by Create/Update, which use the overlay pattern).
func mapSharingToModel(ctx context.Context, apiResp *models.ResourcePermissionsResponse, state *sharingResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	// Computed-only fields from the response
	state.Id = types.StringPointerValue(apiResp.Id)
	state.Name = types.StringPointerValue(apiResp.Name)
	state.Description = types.StringPointerValue(apiResp.Description)

	if apiResp.CreateTime != nil {
		state.CreateTime = types.Int64Value(*apiResp.CreateTime)
	} else {
		state.CreateTime = types.Int64Null()
	}

	if apiResp.UpdateTime != nil {
		state.UpdateTime = types.Int64Value(*apiResp.UpdateTime)
	} else {
		state.UpdateTime = types.Int64Null()
	}

	// Map permissions
	state.Permissions = mapPermissionsToList(ctx, apiResp.Permissions, &diags)

	// Map public — normalize empty string to null.
	// Allocations always return at least "viewer"; other resource types return null
	// for "no public access". An empty string is not expected from the API, but is
	// normalized to null defensively to prevent spurious drift.
	if publicVal := nullableToPointer(apiResp.Public); publicVal != nil && string(*publicVal) != "" {
		state.Public = types.StringValue(string(*publicVal))
	} else {
		state.Public = types.StringNull()
	}

	return diags
}

// overlaySharingComputedFields overlays only the Computed-only fields from the
// API response onto the plan. User-configured values (permissions, public, resource_type,
// resource_id) are preserved from the plan exactly as-is.
func overlaySharingComputedFields(ctx context.Context, apiResp *models.ResourcePermissionsResponse, plan *sharingResourceModel) diag.Diagnostics {
	// Phase 1: Build fully-resolved state from API response.
	var resolved sharingResourceModel
	diags := mapSharingToModel(ctx, apiResp, &resolved)
	if diags.HasError() {
		return diags
	}

	// Phase 2: Overlay computed-only fields — always from resolved.
	plan.Id = resolved.Id
	plan.Name = resolved.Name
	plan.Description = resolved.Description
	plan.CreateTime = resolved.CreateTime
	plan.UpdateTime = resolved.UpdateTime

	// Required (permissions) and explicit Optional (public when set): never touch — plan values preserved

	// Optional+Computed (public): resolve only when unknown (user omitted it)
	if plan.Public.IsUnknown() {
		plan.Public = resolved.Public
	}

	return diags
}

// buildSharingRequest converts the Terraform model into an API request body.
func buildSharingRequest(ctx context.Context, plan *sharingResourceModel) (models.UpdateResourcePermissionJSONRequestBody, diag.Diagnostics) {
	var diags diag.Diagnostics
	var reqBody models.UpdateResourcePermissionJSONRequestBody

	// Map permissions from plan to API type
	if !plan.Permissions.IsNull() {
		var permVals []resource_sharing.PermissionsValue
		diags.Append(plan.Permissions.ElementsAs(ctx, &permVals, false)...)
		if diags.HasError() {
			return reqBody, diags
		}

		perms := make([]models.ResourcePermission, 0, len(permVals))
		for _, pv := range permVals {
			if pv.IsNull() || pv.IsUnknown() {
				continue
			}

			perm := models.ResourcePermission{}
			if !pv.User.IsNull() && !pv.User.IsUnknown() {
				perm.User = new(pv.User.ValueString())
			}
			if !pv.Role.IsNull() && !pv.Role.IsUnknown() {
				perm.Role = new(models.ResourcePermissionRole(pv.Role.ValueString()))
			}

			perms = append(perms, perm)
		}
		reqBody.Permissions = &perms
	}

	// Map public from plan to API type.
	if !plan.Public.IsNull() && !plan.Public.IsUnknown() {
		reqBody.Public = valueToNullable(models.UpdateResourcePermissionRequestBodyPublic(plan.Public.ValueString()))
	}
	// A null/unknown public is omitted from the request. For allocations the API then
	// keeps the stored value (always at least "viewer"); an explicit null is rejected.

	return reqBody, diags
}

// mapPermissionsToList converts the API permissions array to a Terraform list.
func mapPermissionsToList(ctx context.Context, apiPerms *[]models.ResourcePermission, diags *diag.Diagnostics) types.List {
	elemType := resource_sharing.PermissionsValue{}.Type(ctx)

	if apiPerms == nil || len(*apiPerms) == 0 {
		emptyList, d := types.ListValueFrom(ctx, elemType, []resource_sharing.PermissionsValue{})
		diags.Append(d...)
		return emptyList
	}

	vals := make([]resource_sharing.PermissionsValue, 0, len(*apiPerms))
	for _, p := range *apiPerms {
		var user, role types.String
		if p.User != nil {
			user = types.StringValue(*p.User)
		} else {
			user = types.StringNull()
		}
		if p.Role != nil {
			role = types.StringValue(string(*p.Role))
		} else {
			role = types.StringNull()
		}

		permVal, d := resource_sharing.NewPermissionsValue(
			resource_sharing.PermissionsValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"user": user,
				"role": role,
			},
		)
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(elemType)
		}
		vals = append(vals, permVal)
	}

	listVal, d := types.ListValueFrom(ctx, elemType, vals)
	diags.Append(d...)
	return listVal
}

func sharingAttrTypes(ctx context.Context) map[string]attr.Type {
	return schemaAttrTypes(resource_sharing.SharingResourceSchema(ctx).Attributes)
}

func sharingTerraformValue(ctx context.Context, api *models.ResourcePermissionsResponse, attrTypes map[string]attr.Type, resourceType, resourceID types.String) (tftypes.Value, diag.Diagnostics) {
	var model sharingResourceModel
	// The API does not echo the requested resource path.
	model.ResourceType, model.ResourceId = resourceType, resourceID
	diags := mapSharingToModel(ctx, api, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model.SharingModel, attrTypes)
	diags.Append(d...)
	return tv, diags
}
