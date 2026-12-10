package provider

import (
	"context"
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_aws_account"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/oapi-codegen/nullable"
)

// cloudconnectV2AwsRealTimeDataFeature is the feature that needs
// feature_inputs.real_time_data.
const cloudconnectV2AwsRealTimeDataFeature = "real-time-data"

// Problem codes of the Cloud Connect v2 API that the resource acts on.
const (
	// problemCodeRegistrationGateFailed refuses a create (or an update that
	// needs new access) while the customer-side identity has not propagated
	// yet. It says "retryable": true only when every failed check is
	// propagation-sensitive; retryOnProblemCodes retries only then.
	problemCodeRegistrationGateFailed = "onboarding.registration_gate_failed"
	// problemCodeConnectionExists refuses a create for an account that already
	// has a connection.
	problemCodeConnectionExists = "onboarding.connection_exists"
	// problemCodeConnectionBusy refuses a write while another request is
	// applying changes to the connection: a follow-up step of an earlier
	// write still running (for up to 90 seconds), or another create of the
	// same account in flight (for up to 2 minutes). It is retryable and does
	// not change the revision.
	problemCodeConnectionBusy = "onboarding.connection_busy"
)

// populateState fetches the connection and maps it into state. On 404 it sets
// state.Id to null, so Read removes the resource.
func (r *cloudconnectV2AwsAccountResource) populateState(ctx context.Context, state *cloudconnectV2AwsAccountResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	getResp, err := r.client.GetAwsCloudConnectAccountWithResponse(ctx, state.Id.ValueString(), &modelsv2.GetAwsCloudConnectAccountParams{})
	if err != nil {
		diags.AddError("Error Reading Cloud Connect AWS Account",
			apiErrorDetail("Could not read AWS account connection "+state.Id.ValueString(), err))
		return diags
	}

	if getResp.StatusCode() == 404 {
		state.Id = types.StringNull()
		return diags
	}

	if getResp.StatusCode() != 200 {
		diags.AddError("Error Reading Cloud Connect AWS Account",
			fmt.Sprintf("Could not read AWS account connection %s, status: %d, body: %s",
				state.Id.ValueString(), getResp.StatusCode(), string(getResp.Body)))
		return diags
	}

	if getResp.JSON200 == nil {
		diags.AddError("Error Reading Cloud Connect AWS Account",
			"Received an empty response body for AWS account connection "+state.Id.ValueString())
		return diags
	}

	diags.Append(mapCloudconnectV2AwsAccountToModel(ctx, getResp.JSON200, state)...)
	return diags
}

// mapCloudconnectV2AwsAccountToModel maps every field of the API response into
// the model. Used by populateState (Read, import) and as phase 1 of the overlay.
func mapCloudconnectV2AwsAccountToModel(ctx context.Context, apiResp *modelsv2.AwsCloudConnectAccount, state *cloudconnectV2AwsAccountResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	state.Id = types.StringPointerValue(apiResp.Id)
	state.Etag = types.StringPointerValue(apiResp.Etag)
	state.Revision = types.StringPointerValue(apiResp.Revision)
	state.AccountId = types.StringValue(apiResp.AccountId)
	state.RoleArn = types.StringValue(apiResp.RoleArn)
	state.RoleId = types.StringPointerValue(apiResp.RoleId)
	state.BindingId = types.StringPointerValue(apiResp.BindingId)
	state.CatalogVersion = types.StringPointerValue(nullableToPointer(apiResp.CatalogVersion))
	state.ClientUserAgent = types.StringPointerValue(nullableToPointer(apiResp.ClientUserAgent))
	state.StackName = types.StringPointerValue(nullableToPointer(apiResp.StackName))
	state.DeploymentTargetId = types.StringPointerValue(nullableToPointer(apiResp.DeploymentTargetId))

	// Legacy records (created through the console or the v1 API) have no
	// registeredVia.
	state.RegisteredVia = types.StringNull()
	if apiResp.RegisteredVia != nil {
		state.RegisteredVia = types.StringValue(string(*apiResp.RegisteredVia))
	}

	featureIDs, d := types.SetValueFrom(ctx, types.StringType, apiResp.FeatureIds)
	diags.Append(d...)
	state.FeatureIds = featureIDs

	inputs, d := mapCloudconnectV2AwsFeatureInputs(ctx, apiResp.FeatureInputs)
	diags.Append(d...)
	state.FeatureInputs = inputs

	health, d := mapCloudconnectV2AwsHealth(ctx, apiResp.Health)
	diags.Append(d...)
	state.Health = health

	registration, d := mapCloudconnectV2AwsRegistration(ctx, apiResp.Registration)
	diags.Append(d...)
	state.Registration = registration

	baselineChecks, d := mapCloudconnectV2AwsBaselineChecks(ctx, apiResp.BaselineChecks)
	diags.Append(d...)
	state.BaselineChecks = baselineChecks

	verification, d := mapCloudconnectV2AwsFeatureVerification(ctx, apiResp.FeatureVerification)
	diags.Append(d...)
	state.FeatureVerification = verification

	followUps, d := mapCloudconnectV2AwsFollowUps(ctx, apiResp.FollowUps)
	diags.Append(d...)
	state.FollowUps = followUps

	return diags
}

// cloudconnectV2AwsAccountTerraformValue maps a connection with the
// resource's mapper and returns it as a Terraform value of the resource's
// generated schema. The data sources build their own generated types from it
// (convertGeneratedValue), so all three read the API the same way.
func cloudconnectV2AwsAccountTerraformValue(ctx context.Context, apiResp *modelsv2.AwsCloudConnectAccount, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model cloudconnectV2AwsAccountResourceModel
	diags := mapCloudconnectV2AwsAccountToModel(ctx, apiResp, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model.CloudconnectV2AwsAccountModel, attrTypes)
	diags.Append(d...)
	return tv, diags
}

// cloudconnectV2AwsAccountAttrTypes returns the attribute types of the
// resource's generated schema (without timeouts, which Schema adds), the
// source shape of cloudconnectV2AwsAccountTerraformValue.
func cloudconnectV2AwsAccountAttrTypes(ctx context.Context) map[string]attr.Type {
	s := resource_cloudconnect_v2_aws_account.CloudconnectV2AwsAccountResourceSchema(ctx)
	attrTypes := make(map[string]attr.Type, len(s.Attributes))
	for name, a := range s.Attributes {
		attrTypes[name] = a.GetType()
	}
	return attrTypes
}

// mapCloudconnectV2AwsFeatureInputs maps featureInputs. A null featureInputs
// stays null (not an empty object): the attribute is clearable, and its plan
// modifier plans null for an omitted block.
func mapCloudconnectV2AwsFeatureInputs(ctx context.Context, apiInputs nullable.Nullable[modelsv2.AwsFeatureInputs]) (resource_cloudconnect_v2_aws_account.FeatureInputsValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	inputs := nullableToPointer(apiInputs)
	if inputs == nil {
		return resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull(), diags
	}

	realTimeData := resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull()
	if rtd := nullableToPointer(inputs.RealTimeData); rtd != nil {
		// The API returns no inputs at all for a legacy record whose realtime
		// data has no region or more than one bucket (omni#73545), so an empty
		// bucketRegion is not expected; it is mapped to null rather than "" in
		// case it ever arrives.
		bucketRegion := types.StringNull()
		if rtd.BucketRegion != "" {
			bucketRegion = types.StringValue(rtd.BucketRegion)
		}
		v, d := resource_cloudconnect_v2_aws_account.NewRealTimeDataValue(
			resource_cloudconnect_v2_aws_account.RealTimeDataValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"bucket_name":   types.StringValue(rtd.BucketName),
				"bucket_region": bucketRegion,
			},
		)
		diags.Append(d...)
		if d.HasError() {
			return resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull(), diags
		}
		realTimeData = v
	}

	v, d := resource_cloudconnect_v2_aws_account.NewFeatureInputsValue(
		resource_cloudconnect_v2_aws_account.FeatureInputsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"real_time_data": realTimeData,
		},
	)
	diags.Append(d...)
	return v, diags
}

func mapCloudconnectV2AwsHealth(ctx context.Context, apiHealth nullable.Nullable[modelsv2.AwsCachedHealth]) (resource_cloudconnect_v2_aws_account.HealthValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	health := nullableToPointer(apiHealth)
	if health == nil {
		return resource_cloudconnect_v2_aws_account.NewHealthValueNull(), diags
	}

	featureType := resource_cloudconnect_v2_aws_account.FeaturesType{
		AttrTypes: resource_cloudconnect_v2_aws_account.FeaturesValue{}.AttributeTypes(ctx),
	}
	features := make([]attr.Value, 0, len(health.Features))
	for _, f := range health.Features {
		v, d := resource_cloudconnect_v2_aws_account.NewFeaturesValue(
			resource_cloudconnect_v2_aws_account.FeaturesValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"feature_id":               types.StringValue(f.FeatureId),
				"has_required_permissions": types.BoolValue(f.HasRequiredPermissions),
			},
		)
		diags.Append(d...)
		if d.HasError() {
			return resource_cloudconnect_v2_aws_account.NewHealthValueNull(), diags
		}
		features = append(features, v)
	}
	featureList, d := types.ListValue(featureType, features)
	diags.Append(d...)
	if d.HasError() {
		return resource_cloudconnect_v2_aws_account.NewHealthValueNull(), diags
	}

	v, d := resource_cloudconnect_v2_aws_account.NewHealthValue(
		resource_cloudconnect_v2_aws_account.HealthValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"features": featureList,
			"status":   types.StringValue(string(health.Status)),
		},
	)
	diags.Append(d...)
	return v, diags
}

func mapCloudconnectV2AwsRegistration(ctx context.Context, apiRegistration *modelsv2.Registration) (resource_cloudconnect_v2_aws_account.RegistrationValue, diag.Diagnostics) {
	if apiRegistration == nil {
		return resource_cloudconnect_v2_aws_account.NewRegistrationValueNull(), nil
	}
	return resource_cloudconnect_v2_aws_account.NewRegistrationValue(
		resource_cloudconnect_v2_aws_account.RegistrationValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"registration_time": nullableTimeToString(apiRegistration.RegistrationTime),
			"status":            types.StringValue(string(apiRegistration.Status)),
		},
	)
}

func mapCloudconnectV2AwsBaselineChecks(ctx context.Context, apiChecks *modelsv2.BaselineChecks) (resource_cloudconnect_v2_aws_account.BaselineChecksValue, diag.Diagnostics) {
	if apiChecks == nil {
		return resource_cloudconnect_v2_aws_account.NewBaselineChecksValueNull(), nil
	}
	return resource_cloudconnect_v2_aws_account.NewBaselineChecksValue(
		resource_cloudconnect_v2_aws_account.BaselineChecksValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"check_time": nullableTimeToString(apiChecks.CheckTime),
			"status":     types.StringValue(string(apiChecks.Status)),
		},
	)
}

func mapCloudconnectV2AwsFeatureVerification(ctx context.Context, apiVerification *modelsv2.VerificationSummary) (resource_cloudconnect_v2_aws_account.FeatureVerificationValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	if apiVerification == nil {
		return resource_cloudconnect_v2_aws_account.NewFeatureVerificationValueNull(), diags
	}

	checkType := resource_cloudconnect_v2_aws_account.ChecksType{
		AttrTypes: resource_cloudconnect_v2_aws_account.ChecksValue{}.AttributeTypes(ctx),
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
				return resource_cloudconnect_v2_aws_account.NewFeatureVerificationValueNull(), diags
			}
			v, d := resource_cloudconnect_v2_aws_account.NewChecksValue(
				resource_cloudconnect_v2_aws_account.ChecksValue{}.AttributeTypes(ctx),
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
				return resource_cloudconnect_v2_aws_account.NewFeatureVerificationValueNull(), diags
			}
			checks = append(checks, v)
		}
	}
	checkList, d := types.ListValue(checkType, checks)
	diags.Append(d...)
	if d.HasError() {
		return resource_cloudconnect_v2_aws_account.NewFeatureVerificationValueNull(), diags
	}

	v, d := resource_cloudconnect_v2_aws_account.NewFeatureVerificationValue(
		resource_cloudconnect_v2_aws_account.FeatureVerificationValue{}.AttributeTypes(ctx),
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

func mapCloudconnectV2AwsFollowUps(ctx context.Context, apiFollowUps *[]modelsv2.FollowUp) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics

	followUpType := resource_cloudconnect_v2_aws_account.FollowUpsType{
		AttrTypes: resource_cloudconnect_v2_aws_account.FollowUpsValue{}.AttributeTypes(ctx),
	}
	followUps := make([]attr.Value, 0)
	if apiFollowUps != nil {
		for _, f := range *apiFollowUps {
			lastError := resource_cloudconnect_v2_aws_account.NewLastErrorValueNull()
			if e := nullableToPointer(f.LastError); e != nil {
				v, d := resource_cloudconnect_v2_aws_account.NewLastErrorValue(
					resource_cloudconnect_v2_aws_account.LastErrorValue{}.AttributeTypes(ctx),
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
			v, d := resource_cloudconnect_v2_aws_account.NewFollowUpsValue(
				resource_cloudconnect_v2_aws_account.FollowUpsValue{}.AttributeTypes(ctx),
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

// overlayCloudconnectV2AwsAccountComputedFields reconciles the plan with the
// API response after Create and Update (plan-first overlay).
//
//   - account_id, role_arn, feature_ids: Required → never touched.
//   - id, binding_id, registered_via: stable Computed-only → always from the
//     API.
//   - etag, revision, health, feature_verification, follow_ups,
//     baseline_checks, client_user_agent, stack_name, deployment_target_id,
//     catalog_version, role_id, registration:
//     volatile Computed-only → from the API when unknown (ModifyPlan makes
//     them unknown on every update).
//   - feature_inputs (and feature_inputs.real_time_data):
//     Optional+Computed → from the API when unknown.
func overlayCloudconnectV2AwsAccountComputedFields(ctx context.Context, apiResp *modelsv2.AwsCloudConnectAccount, plan *cloudconnectV2AwsAccountResourceModel) diag.Diagnostics {
	// Phase 1: the fully resolved state.
	resolved := *plan
	diags := mapCloudconnectV2AwsAccountToModel(ctx, apiResp, &resolved)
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
	if plan.Health.IsUnknown() {
		plan.Health = resolved.Health
	}
	if plan.FeatureVerification.IsUnknown() {
		plan.FeatureVerification = resolved.FeatureVerification
	}
	if plan.FollowUps.IsUnknown() {
		plan.FollowUps = resolved.FollowUps
	}
	if plan.BaselineChecks.IsUnknown() {
		plan.BaselineChecks = resolved.BaselineChecks
	}
	if plan.ClientUserAgent.IsUnknown() {
		plan.ClientUserAgent = resolved.ClientUserAgent
	}
	if plan.StackName.IsUnknown() {
		plan.StackName = resolved.StackName
	}
	if plan.DeploymentTargetId.IsUnknown() {
		plan.DeploymentTargetId = resolved.DeploymentTargetId
	}

	if plan.CatalogVersion.IsUnknown() {
		plan.CatalogVersion = resolved.CatalogVersion
	}
	if plan.RoleId.IsUnknown() {
		plan.RoleId = resolved.RoleId
	}
	if plan.Registration.IsUnknown() {
		plan.Registration = resolved.Registration
	}

	// Optional+Computed.
	overlayCloudconnectV2AwsFeatureInputs(&resolved.FeatureInputs, &plan.FeatureInputs)

	return diags
}

// overlayCloudconnectV2AwsFeatureInputs resolves an unknown feature_inputs,
// or an unknown real_time_data inside a known one, from the API response.
func overlayCloudconnectV2AwsFeatureInputs(resolved, plan *resource_cloudconnect_v2_aws_account.FeatureInputsValue) {
	if plan.IsUnknown() {
		*plan = *resolved
		return
	}
	if plan.IsNull() {
		return
	}
	if plan.RealTimeData.IsUnknown() {
		plan.RealTimeData = resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull()
		if !resolved.IsNull() && !resolved.IsUnknown() {
			plan.RealTimeData = resolved.RealTimeData
		}
	}
}

// toCreateRequest builds the create body from the plan.
func (plan *cloudconnectV2AwsAccountResourceModel) toCreateRequest(ctx context.Context) (modelsv2.AwsCloudConnectAccountCreate, diag.Diagnostics) {
	var diags diag.Diagnostics

	req := modelsv2.AwsCloudConnectAccountCreate{
		AccountId: plan.AccountId.ValueString(),
		RoleArn:   plan.RoleArn.ValueString(),
	}
	diags.Append(plan.FeatureIds.ElementsAs(ctx, &req.FeatureIds, false)...)

	// feature_inputs = {} or an omitted block sends nothing: there is nothing
	// stored to clear on create.
	if !plan.FeatureInputs.IsUnknown() && !plan.FeatureInputs.IsNull() {
		realTimeData := plan.FeatureInputs.RealTimeData
		if !realTimeData.IsUnknown() && !realTimeData.IsNull() {
			req.FeatureInputs = valueToNullable(modelsv2.AwsFeatureInputs{
				RealTimeData: valueToNullable(toCloudconnectV2AwsRealTimeDataInputs(realTimeData)),
			})
		}
	}

	return req, diags
}

// toUpdateRequest builds the JSON Merge Patch body. feature_ids is always sent
// (it replaces the stored set, so sending an unchanged one is a no-op and the
// body is never empty). feature_inputs is sent only when it differs from
// state: null removes the stored inputs. catalogVersion, the API's catalog
// freshness check, is never sent (see catalog_version in Schema).
func (plan *cloudconnectV2AwsAccountResourceModel) toUpdateRequest(ctx context.Context, state *cloudconnectV2AwsAccountResourceModel) (modelsv2.AwsCloudConnectAccountPatch, diag.Diagnostics) {
	var diags diag.Diagnostics

	var req modelsv2.AwsCloudConnectAccountPatch

	var featureIDs []string
	diags.Append(plan.FeatureIds.ElementsAs(ctx, &featureIDs, false)...)
	req.FeatureIds = &featureIDs

	setCloudconnectV2AwsFeatureInputsPatch(&req, plan.FeatureInputs, state.FeatureInputs)

	return req, diags
}

// setCloudconnectV2AwsFeatureInputsPatch sets the featureInputs member of the
// merge patch: left out (no change) when the plan equals the state or is
// unknown, null when the plan removes the inputs, and the inputs otherwise,
// with realTimeData null when the plan removes only those.
func setCloudconnectV2AwsFeatureInputsPatch(req *modelsv2.AwsCloudConnectAccountPatch, plan, state resource_cloudconnect_v2_aws_account.FeatureInputsValue) {
	if plan.IsUnknown() || plan.Equal(state) {
		return
	}
	if plan.IsNull() {
		req.FeatureInputs.SetNull()
		return
	}
	var inputs modelsv2.AwsFeatureInputs
	if plan.RealTimeData.IsNull() {
		inputs.RealTimeData.SetNull()
	} else if !plan.RealTimeData.IsUnknown() {
		inputs.RealTimeData.Set(toCloudconnectV2AwsRealTimeDataInputs(plan.RealTimeData))
	}
	req.FeatureInputs.Set(inputs)
}

func toCloudconnectV2AwsRealTimeDataInputs(v resource_cloudconnect_v2_aws_account.RealTimeDataValue) modelsv2.AwsRealTimeDataInputs {
	return modelsv2.AwsRealTimeDataInputs{
		BucketName:   v.BucketName.ValueString(),
		BucketRegion: v.BucketRegion.ValueString(),
	}
}

// failedCloudconnectV2AwsFollowUps returns the failed follow-up steps of the
// API response that the write may have run: steps of a feature in one of
// featureIDs (the features before and after the write, so the removal steps
// of a feature the write deselects count too) and steps without a feature.
//
// The API keeps one entry per feature and step kind, and the backend reruns
// failed steps of selected features when the connection is written
// (retryableSteps in doiteng/omni server/shared/cloudconnect). The response
// has no attempt time, so a failed entry that state already shows can be a
// new failure of the same step; it is reported again. Only entries of
// features that an earlier write deselected are left out: no current write
// touches them.
func failedCloudconnectV2AwsFollowUps(apiFollowUps *[]modelsv2.FollowUp, featureIDs ...types.Set) []modelsv2.FollowUp {
	if apiFollowUps == nil {
		return nil
	}
	touched := map[string]bool{}
	for _, ids := range featureIDs {
		if ids.IsNull() || ids.IsUnknown() {
			continue
		}
		for _, element := range ids.Elements() {
			id, ok := element.(types.String)
			if !ok || id.IsNull() || id.IsUnknown() {
				continue
			}
			touched[id.ValueString()] = true
		}
	}

	var failed []modelsv2.FollowUp
	for _, f := range *apiFollowUps {
		if f.Status != modelsv2.FollowUpStatusFailed {
			continue
		}
		if id := nullableToPointer(f.FeatureId); id != nil && !touched[*id] {
			continue
		}
		failed = append(failed, f)
	}
	return failed
}

// addCloudconnectV2AwsFollowUpWarnings warns about each failed follow-up. The
// connection itself is saved: the API committed it, and a follow-up step (an
// S3 bucket notification, for example) failed afterwards.
func addCloudconnectV2AwsFollowUpWarnings(diags *diag.Diagnostics, failed []modelsv2.FollowUp) {
	for _, f := range failed {
		feature := "the connection"
		if id := nullableToPointer(f.FeatureId); id != nil {
			feature = fmt.Sprintf("feature %q", *id)
		}
		detail := fmt.Sprintf("The connection was saved, but the follow-up step %q for %s failed.", f.Kind, feature)
		if e := nullableToPointer(f.LastError); e != nil {
			detail += fmt.Sprintf(" %s (%s)", e.Message, e.Code)
		}
		detail += " follow_ups in state records the step; check the connection in the DoiT console."
		diags.AddWarning("Cloud Connect Follow-Up Step Failed", detail)
	}
}
