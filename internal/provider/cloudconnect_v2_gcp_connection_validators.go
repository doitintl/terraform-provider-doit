package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_gcp_connection"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// gcpBigQueryFinOpsFeatureID is the feature that feature_inputs.bigquery_finops configures.
const gcpBigQueryFinOpsFeatureID = "bigquery-finops"

// validateCloudconnectV2GcpBigQueryFinOpsPlan rejects feature_inputs.bigquery_finops
// when feature_ids does not contain "bigquery-finops", on the planned values of
// a plan that writes to the connection (a create, or an update). The API drops
// the inputs of a feature that is not enabled, so the plan would never converge.
//
// It reads the plan, not the configuration: with lifecycle.ignore_changes on
// feature_ids or feature_inputs the request sends the stored value, not the
// configured one.
// It is skipped when the plan does not write (a destroy, or a plan without
// changes). The trade-off is that terraform validate does not report this rule.
func validateCloudconnectV2GcpBigQueryFinOpsPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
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
	var inputs resource_cloudconnect_v2_gcp_connection.FeatureInputsValue
	diags = req.Plan.GetAttribute(ctx, path.Root("feature_inputs"), &inputs)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	resp.Diagnostics.Append(checkCloudconnectV2GcpBigQueryFinOps(featureIDs, inputs)...)
}

// checkCloudconnectV2GcpBigQueryFinOps checks that bigquery_finops is set only
// when featureIDs contains "bigquery-finops". Unknown values defer the rule.
func checkCloudconnectV2GcpBigQueryFinOps(featureIDs types.Set, inputs resource_cloudconnect_v2_gcp_connection.FeatureInputsValue) diag.Diagnostics {
	var diags diag.Diagnostics

	if featureIDs.IsNull() || featureIDs.IsUnknown() || inputs.IsNull() || inputs.IsUnknown() {
		return diags
	}
	if inputs.BigqueryFinops.IsNull() || inputs.BigqueryFinops.IsUnknown() {
		return diags
	}

	for _, element := range featureIDs.Elements() {
		id, ok := element.(types.String)
		if !ok {
			continue
		}
		if id.IsUnknown() || id.ValueString() == gcpBigQueryFinOpsFeatureID {
			return diags
		}
	}

	diags.AddAttributeError(
		path.Root("feature_inputs").AtName("bigquery_finops"),
		"BigQuery FinOps Inputs Without the Feature",
		`feature_inputs.bigquery_finops can only be set when feature_ids contains "bigquery-finops". Add the feature, or remove the inputs. `+
			`With lifecycle.ignore_changes on feature_ids or feature_inputs, the stored value counts.`,
	)
	return diags
}
