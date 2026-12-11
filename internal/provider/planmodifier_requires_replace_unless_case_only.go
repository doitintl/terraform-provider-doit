package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
)

// requiresReplaceUnlessCaseOnly replaces the resource when a create-only
// string changes, except when the value differs from the stored one only in
// case. It is for identifiers the API stores in lower case (the Azure tenant
// and management group ids of doit_cloudconnect_v2_azure_management_group, the
// subscription id of doit_billing_v2_azure_subscription):
// such a change names the same remote object, so it plans an in-place update
// instead of deleting and recreating the connection.
//
// stringplanmodifier.RequiresReplaceIf calls the function only on an update
// whose planned value differs from the stored one (it returns first on create,
// on destroy and for equal values; terraform-plugin-framework v1.19.0,
// resource/schema/stringplanmodifier/requires_replace_if.go). An unknown
// planned value or a null stored one replaces, as RequiresReplace does.
func requiresReplaceUnlessCaseOnly() planmodifier.String {
	const description = "Changing the value replaces the resource, unless only its case changes."
	return stringplanmodifier.RequiresReplaceIf(
		func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
			if req.PlanValue.IsUnknown() || req.PlanValue.IsNull() || req.StateValue.IsUnknown() || req.StateValue.IsNull() {
				resp.RequiresReplace = true
				return
			}
			resp.RequiresReplace = !strings.EqualFold(req.PlanValue.ValueString(), req.StateValue.ValueString())
		},
		description,
		description,
	)
}
