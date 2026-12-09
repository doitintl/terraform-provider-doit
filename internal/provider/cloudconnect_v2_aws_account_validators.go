package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_aws_account"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// cloudconnectV2AwsRealTimeDataValidator requires feature_inputs.real_time_data
// exactly when feature_ids contains "real-time-data".
//
// The API rejects both mismatches, but not in the same way: a create with
// inputs for an unselected feature, and any request that selects the feature
// without inputs, fail with 422 validation_failed. A PATCH that keeps the
// inputs while deselecting the feature drops them silently, so the plan would
// never converge. Checking it here reports both at plan time.
//
// It also rejects a feature_inputs block without inputs (feature_inputs = {}
// or real_time_data = null): the API stores no inputs as null, so the empty
// block would plan the same change on every run. Read never writes an empty
// block, so configuration generated on import is not affected.
type cloudconnectV2AwsRealTimeDataValidator struct{}

var _ resource.ConfigValidator = cloudconnectV2AwsRealTimeDataValidator{}

func (v cloudconnectV2AwsRealTimeDataValidator) Description(_ context.Context) string {
	return `feature_inputs.real_time_data is required when feature_ids contains "real-time-data", and must not be set otherwise; feature_inputs must not be empty`
}

func (v cloudconnectV2AwsRealTimeDataValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v cloudconnectV2AwsRealTimeDataValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var featureIDs types.Set
	diags := req.Config.GetAttribute(ctx, path.Root("feature_ids"), &featureIDs)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	var inputs resource_cloudconnect_v2_aws_account.FeatureInputsValue
	diags = req.Config.GetAttribute(ctx, path.Root("feature_inputs"), &inputs)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	if inputs.IsUnknown() {
		return
	}

	realTimeData := resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull()
	if !inputs.IsNull() {
		realTimeData = inputs.RealTimeData
	}
	if realTimeData.IsUnknown() {
		return
	}

	// An empty block is never valid, whatever the features are, so this
	// check does not wait for unknown feature IDs.
	if !inputs.IsUnknown() && !inputs.IsNull() && realTimeData.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("feature_inputs"),
			"Empty Feature Inputs",
			`feature_inputs sets no inputs, and the API stores that as no inputs, so the block would show a change on every plan. `+
				`Omit feature_inputs, or set feature_inputs.real_time_data together with "real-time-data" in feature_ids.`,
		)
		return
	}

	if featureIDs.IsNull() || featureIDs.IsUnknown() {
		return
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
		resp.Diagnostics.AddAttributeError(inputsPath,
			"Missing Real-Time Data Inputs",
			`feature_ids contains "real-time-data", which needs feature_inputs.real_time_data (bucket_name and bucket_region of the S3 bucket that receives the CloudTrail logs).`,
		)
		return
	}

	if !selected && !hasUnknownFeature && !realTimeData.IsUnknown() && !realTimeData.IsNull() {
		resp.Diagnostics.AddAttributeError(inputsPath,
			"Real-Time Data Inputs Without the Feature",
			`feature_inputs.real_time_data can only be set when feature_ids contains "real-time-data". Add the feature, or remove the inputs.`,
		)
	}
}
