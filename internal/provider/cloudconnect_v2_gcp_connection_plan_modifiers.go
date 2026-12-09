package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_gcp_connection"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const gcpBigQueryFinOpsDefaultLocation = "US"

// planGcpFeatureInputsDefaultsWhenConfigNull plans the inputs the API stores
// when feature_inputs is omitted: the default location while feature_ids
// contains "bigquery-finops", no inputs otherwise. Omitting the block resets
// the stored inputs to these defaults. A connection that already has the
// feature and no stored inputs is left without them.
func planGcpFeatureInputsDefaultsWhenConfigNull() planmodifier.Object {
	return planGcpFeatureInputsDefaultsWhenConfigNullModifier{}
}

type planGcpFeatureInputsDefaultsWhenConfigNullModifier struct{}

func (m planGcpFeatureInputsDefaultsWhenConfigNullModifier) Description(_ context.Context) string {
	return "Plans the default inputs when feature_inputs is omitted, so that omitting the block resets the stored inputs."
}

func (m planGcpFeatureInputsDefaultsWhenConfigNullModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m planGcpFeatureInputsDefaultsWhenConfigNullModifier) PlanModifyObject(ctx context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
	if !req.ConfigValue.IsNull() {
		return
	}

	var featureIDSet types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("feature_ids"), &featureIDSet)...)
	if resp.Diagnostics.HasError() || featureIDSet.IsUnknown() {
		return
	}
	var featureIDs []types.String
	resp.Diagnostics.Append(featureIDSet.ElementsAs(ctx, &featureIDs, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	selected := false
	for _, id := range featureIDs {
		if id.IsUnknown() {
			return
		}
		if id.ValueString() == gcpBigQueryFinOpsFeatureID {
			selected = true
		}
	}
	if !selected {
		resp.PlanValue = req.ConfigValue
		return
	}

	// A connection registered before the API recorded a location has the
	// feature and no inputs. Planning the default there would store US and
	// run the log-sink step again, so it stays as it is.
	if !req.State.Raw.IsNull() && req.StateValue.IsNull() {
		var stateIDs types.Set
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("feature_ids"), &stateIDs)...)
		if resp.Diagnostics.HasError() {
			return
		}
		for _, element := range stateIDs.Elements() {
			if id, ok := element.(types.String); ok && id.ValueString() == gcpBigQueryFinOpsFeatureID {
				resp.PlanValue = req.ConfigValue
				return
			}
		}
	}

	finops, diags := resource_cloudconnect_v2_gcp_connection.NewBigqueryFinopsValue(
		resource_cloudconnect_v2_gcp_connection.BigqueryFinopsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{"location": types.StringValue(gcpBigQueryFinOpsDefaultLocation)},
	)
	resp.Diagnostics.Append(diags...)
	inputs, diags := resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValue(
		resource_cloudconnect_v2_gcp_connection.FeatureInputsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{"bigquery_finops": finops},
	)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	plan, diags := inputs.ToObjectValue(ctx)
	resp.Diagnostics.Append(diags...)
	resp.PlanValue = plan
}
