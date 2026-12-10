package provider

import (
	"context"

	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_aws_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// setBillingV2AwsRequirementsUnknown sets every value a read takes from the
// API to unknown, for a configuration that is not fully known. The inputs
// stay as configured: the response does not echo them.
func setBillingV2AwsRequirementsUnknown(ctx context.Context, data *billingV2AwsRequirementsDataSourceModel) {
	data.ExternalId = types.StringUnknown()
	data.RoleName = types.StringUnknown()
	data.TrustPolicyDocument = types.StringUnknown()
	data.Policies = types.ListUnknown(ds.PoliciesValue{}.Type(ctx))
	data.Prerequisites = types.ListUnknown(types.StringType)
}

// mapBillingV2AwsRequirementsToModel maps the response into data. The
// documents are kept as the API sends them, so they can be used in IAM
// resources unchanged. Every list is [] rather than null when the API sends
// none, so it can be iterated with for_each.
func mapBillingV2AwsRequirementsToModel(ctx context.Context, apiResp *modelsv2.AwsBillingRequirementsResponse, data *billingV2AwsRequirementsDataSourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	var d diag.Diagnostics

	data.ExternalId = types.StringValue(apiResp.ExternalId)
	data.RoleName = types.StringValue(apiResp.RoleName)
	data.TrustPolicyDocument = types.StringValue(apiResp.TrustPolicyDocument)

	data.Policies, d = mapCloudconnectV2RequirementsList(ctx, ds.PoliciesValue{}.Type(ctx), apiResp.Policies, mapBillingV2AwsRequirementsPolicy)
	diags.Append(d...)
	data.Prerequisites, d = mapStringList(ctx, &apiResp.Prerequisites)
	diags.Append(d...)

	return diags
}

func mapBillingV2AwsRequirementsPolicy(ctx context.Context, p modelsv2.AwsIamPolicyDocument) (ds.PoliciesValue, diag.Diagnostics) {
	return ds.NewPoliciesValue(ds.PoliciesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"name":        types.StringValue(p.Name),
		"description": types.StringPointerValue(p.Description),
		"document":    types.StringValue(p.Document),
	})
}
