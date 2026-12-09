package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_aws_account"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// cloudconnectV2AwsEmptyFeatureInputsValidator rejects a feature_inputs block
// without inputs (feature_inputs = {} or real_time_data = null): the API
// stores no inputs as null, so the empty block would plan the same change on
// every run. Read never writes an empty block, so configuration generated on
// import is not affected. This is a rule about the configuration as written,
// so it is checked in ValidateConfig; the rule that ties real_time_data to
// the real-time-data feature is checked on the planned values in ModifyPlan
// (validateCloudconnectV2AwsRealTimeDataPlan).
type cloudconnectV2AwsEmptyFeatureInputsValidator struct{}

var _ resource.ConfigValidator = cloudconnectV2AwsEmptyFeatureInputsValidator{}

func (v cloudconnectV2AwsEmptyFeatureInputsValidator) Description(_ context.Context) string {
	return "feature_inputs must set at least one input"
}

func (v cloudconnectV2AwsEmptyFeatureInputsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v cloudconnectV2AwsEmptyFeatureInputsValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var inputs resource_cloudconnect_v2_aws_account.FeatureInputsValue
	diags := req.Config.GetAttribute(ctx, path.Root("feature_inputs"), &inputs)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	if inputs.IsNull() || inputs.IsUnknown() {
		return
	}
	if inputs.RealTimeData.IsUnknown() {
		return
	}
	if inputs.RealTimeData.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("feature_inputs"),
			"Empty Feature Inputs",
			`feature_inputs sets no inputs, and the API stores that as no inputs, so the block would show a change on every plan. `+
				`Omit feature_inputs, or set feature_inputs.real_time_data together with "real-time-data" in feature_ids.`,
		)
	}
}

// validateCloudconnectV2AwsRealTimeDataPlan requires feature_inputs.real_time_data
// exactly when feature_ids contains "real-time-data", on the planned values of a
// plan that writes to the connection (a create, or an update).
//
// The API rejects a request that selects the feature without inputs, and a
// create with inputs for an unselected feature, with 422 validation_failed; a
// PATCH that sends inputs while the feature is not selected drops them
// silently, so the plan would never converge.
//
// It reads the plan, not the configuration: with lifecycle.ignore_changes the
// configuration Terraform hands ValidateConfig differs from what the request
// sends (ignored feature_ids keep the stored features, ignored feature_inputs
// keep the stored inputs). It is skipped when the plan does not write: a
// connection set up before the v2 API can read back with real-time-data
// selected and no inputs (no stored bucket region, or more than one bucket),
// and an import of it, or a plan without changes, must not fail; the next
// change to it does, before the API would refuse it. The trade-off is that
// terraform validate does not report this rule.
func validateCloudconnectV2AwsRealTimeDataPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return // destroy
	}
	if !req.State.Raw.IsNull() && req.Plan.Raw.Equal(req.State.Raw) {
		return // no change: nothing is sent
	}

	var featureIDs types.Set
	diags := req.Plan.GetAttribute(ctx, path.Root("feature_ids"), &featureIDs)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}
	var inputs resource_cloudconnect_v2_aws_account.FeatureInputsValue
	diags = req.Plan.GetAttribute(ctx, path.Root("feature_inputs"), &inputs)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	resp.Diagnostics.Append(checkCloudconnectV2AwsRealTimeData(featureIDs, inputs)...)
}

// checkCloudconnectV2AwsRealTimeData checks that real_time_data is set exactly
// when featureIDs contains "real-time-data". Unknown values defer the rules
// that read them.
func checkCloudconnectV2AwsRealTimeData(featureIDs types.Set, inputs resource_cloudconnect_v2_aws_account.FeatureInputsValue) diag.Diagnostics {
	var diags diag.Diagnostics

	if featureIDs.IsNull() || featureIDs.IsUnknown() || inputs.IsUnknown() {
		return diags
	}
	realTimeData := resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull()
	if !inputs.IsNull() {
		realTimeData = inputs.RealTimeData
	}
	if realTimeData.IsUnknown() {
		return diags
	}

	selected := false
	hasUnknownFeature := false
	for _, element := range featureIDs.Elements() {
		id, ok := element.(types.String)
		if !ok {
			continue
		}
		if id.IsUnknown() {
			hasUnknownFeature = true
			continue
		}
		if id.ValueString() == cloudconnectV2AwsRealTimeDataFeature {
			selected = true
		}
	}

	inputsPath := path.Root("feature_inputs").AtName("real_time_data")
	if selected && realTimeData.IsNull() {
		diags.AddAttributeError(inputsPath,
			"Missing Real-Time Data Inputs",
			`feature_ids contains "real-time-data", which needs feature_inputs.real_time_data (bucket_name and bucket_region of the S3 bucket that receives the CloudTrail logs). `+
				`A connection set up before the v2 API can be stored without them; set them before changing it.`,
		)
		return diags
	}

	if !selected && !hasUnknownFeature && !realTimeData.IsUnknown() && !realTimeData.IsNull() {
		diags.AddAttributeError(inputsPath,
			"Real-Time Data Inputs Without the Feature",
			`feature_inputs.real_time_data can only be set when feature_ids contains "real-time-data". Add the feature, or remove the inputs. `+
				`With lifecycle.ignore_changes on feature_ids, the stored features count.`,
		)
	}
	return diags
}
