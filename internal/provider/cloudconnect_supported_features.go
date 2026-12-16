package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_supported_features"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_aws_account"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func mapCloudconnectSupportedFeaturesToModel(ctx context.Context, resp *models.SupportedFeaturesResponse, data *cloudconnectSupportedFeaturesDataSourceModel) diag.Diagnostics {
	features := mapPtrSlice(resp.SupportedFeatures, func(f models.SupportedFeature) models.AwsSupportedFeature {
		return models.AwsSupportedFeature(f)
	})
	supported, diags := cloudconnectSupportedFeatures(ctx, features)
	if diags.HasError() {
		return diags
	}
	list, d := convertGeneratedAttrValue[types.List](ctx, supported, types.ListType{ElemType: datasource_cloudconnect_supported_features.SupportedFeaturesValue{}.Type(ctx)})
	diags.Append(d...)
	data.SupportedFeatures = list
	return diags
}

func cloudconnectSupportedFeatures(ctx context.Context, features []models.AwsSupportedFeature) (types.List, diag.Diagnostics) {
	feature := resource_cloudconnect_aws_account.SupportedFeaturesValue{}
	return buildObjectList(feature.Type(ctx), feature.AttributeTypes(ctx), len(features),
		func(i int) (map[string]attr.Value, diag.Diagnostics) {
			f := features[i]
			return map[string]attr.Value{
				"name":                     types.StringPointerValue(f.Name),
				"has_required_permissions": types.BoolPointerValue(f.HasRequiredPermissions),
			}, nil
		}, resource_cloudconnect_aws_account.NewSupportedFeaturesValue)
}
