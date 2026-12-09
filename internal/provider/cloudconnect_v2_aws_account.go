package provider

import (
	"context"
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_aws_account"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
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
		// For a legacy record whose realtime data has no region the API leaves
		// bucketRegion unset (omni#73545) instead of inventing one. State shows
		// that as null; the configuration has to set the real region.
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
//   - id, binding_id, role_id, registered_via, registration: stable
//     Computed-only → always from the API.
//   - etag, revision, health, feature_verification, follow_ups,
//     baseline_checks, client_user_agent, stack_name, deployment_target_id:
//     volatile Computed-only → from the API when unknown (ModifyPlan makes
//     them unknown on every update).
//   - catalog_version, feature_inputs (and feature_inputs.real_time_data):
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
	plan.RoleId = resolved.RoleId
	plan.RegisteredVia = resolved.RegisteredVia
	plan.Registration = resolved.Registration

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

	// Optional+Computed.
	if plan.CatalogVersion.IsUnknown() {
		plan.CatalogVersion = resolved.CatalogVersion
	}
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

	if !plan.CatalogVersion.IsUnknown() && !plan.CatalogVersion.IsNull() {
		req.CatalogVersion = valueToNullable(plan.CatalogVersion.ValueString())
	}

	return req, diags
}

// toUpdateRequest builds the JSON Merge Patch body. feature_ids is always sent
// (it replaces the stored set, so sending an unchanged one is a no-op and the
// body is never empty). feature_inputs is sent only when it differs from
// state: null removes the stored inputs. catalog_version is sent only when the
// configuration sets it (configCatalogVersion): it is a freshness check, and
// the plan can hold the stored value of an omitted catalog_version (an update
// that only a plan modifier caused), which would turn into a check the user
// never asked for and fail once the catalog moves on.
func (plan *cloudconnectV2AwsAccountResourceModel) toUpdateRequest(ctx context.Context, state *cloudconnectV2AwsAccountResourceModel, configCatalogVersion types.String) (modelsv2.AwsCloudConnectAccountPatch, diag.Diagnostics) {
	var diags diag.Diagnostics

	var req modelsv2.AwsCloudConnectAccountPatch

	var featureIDs []string
	diags.Append(plan.FeatureIds.ElementsAs(ctx, &featureIDs, false)...)
	req.FeatureIds = &featureIDs

	setCloudconnectV2AwsFeatureInputsPatch(&req, plan.FeatureInputs, state.FeatureInputs)

	if !configCatalogVersion.IsUnknown() && !configCatalogVersion.IsNull() {
		req.CatalogVersion = valueToNullable(configCatalogVersion.ValueString())
	}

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

// newFailedCloudconnectV2AwsFollowUps returns the follow-ups of the API
// response that failed and are not in prior. The API keeps the follow-ups of
// earlier revisions in the list, so a failure that state already shows was
// reported before.
func newFailedCloudconnectV2AwsFollowUps(ctx context.Context, apiFollowUps *[]modelsv2.FollowUp, prior types.List) []modelsv2.FollowUp {
	if apiFollowUps == nil {
		return nil
	}
	seen := map[string]bool{}
	if !prior.IsNull() && !prior.IsUnknown() {
		var priorValues []resource_cloudconnect_v2_aws_account.FollowUpsValue
		if diags := prior.ElementsAs(ctx, &priorValues, false); !diags.HasError() {
			for _, p := range priorValues {
				code := ""
				if !p.LastError.IsNull() && !p.LastError.IsUnknown() {
					code = p.LastError.Code.ValueString()
				}
				seen[cloudconnectV2AwsFollowUpKey(p.BindingId.ValueString(), p.FeatureId.ValueString(), p.Kind.ValueString(), p.Status.ValueString(), code)] = true
			}
		}
	}

	var failed []modelsv2.FollowUp
	for _, f := range *apiFollowUps {
		if f.Status != modelsv2.FollowUpStatusFailed {
			continue
		}
		featureID := ""
		if id := nullableToPointer(f.FeatureId); id != nil {
			featureID = *id
		}
		code := ""
		if e := nullableToPointer(f.LastError); e != nil {
			code = e.Code
		}
		if seen[cloudconnectV2AwsFollowUpKey(f.BindingId, featureID, f.Kind, string(f.Status), code)] {
			continue
		}
		failed = append(failed, f)
	}
	return failed
}

func cloudconnectV2AwsFollowUpKey(bindingID, featureID, kind, status, code string) string {
	return bindingID + "\x00" + featureID + "\x00" + kind + "\x00" + status + "\x00" + code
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
