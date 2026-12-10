package provider

import (
	"context"

	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_gcp_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// setBillingV2GcpRequirementsUnknown sets every value a read takes from the
// API to unknown, for a configuration that is not fully known. timeouts stays
// as configured.
func setBillingV2GcpRequirementsUnknown(ctx context.Context, data *billingV2GcpRequirementsDataSourceModel) {
	data.ServiceAccountEmail = types.StringUnknown()
	data.Grants = types.ListUnknown(ds.GrantsValue{}.Type(ctx))
	data.Prerequisites = types.ListUnknown(types.StringType)
}

// mapBillingV2GcpRequirementsToModel maps the requirements response. Lists are
// empty, never null, when the API returns none.
func mapBillingV2GcpRequirementsToModel(ctx context.Context, resp *modelsv2.GcpBillingRequirementsResponse, data *billingV2GcpRequirementsDataSourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	var d diag.Diagnostics

	data.ServiceAccountEmail = types.StringValue(string(resp.ServiceAccountEmail))

	data.Grants, d = mapCloudconnectV2RequirementsList(ctx, ds.GrantsValue{}.Type(ctx), resp.Grants,
		func(ctx context.Context, grant modelsv2.GcpBillingGrant) (ds.GrantsValue, diag.Diagnostics) {
			return ds.NewGrantsValue(ds.GrantsValue{}.AttributeTypes(ctx), map[string]attr.Value{
				"role":   types.StringValue(grant.Role),
				"target": types.StringValue(string(grant.Target)),
			})
		})
	diags.Append(d...)

	data.Prerequisites, d = mapStringList(ctx, &resp.Prerequisites)
	diags.Append(d...)

	return diags
}
