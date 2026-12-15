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
	data.RolePath = types.StringUnknown()
	data.RoleDescription = types.StringUnknown()
	data.TrustPolicyDocument = types.StringUnknown()
	data.Policies = types.ListUnknown(ds.PoliciesValue{}.Type(ctx))
	data.Export = ds.NewExportValueUnknown()
	data.Prerequisites = types.ListUnknown(types.StringType)
}

// mapBillingV2AwsRequirementsToModel maps the response into data. The
// documents are kept as the API sends them, so they can be used in IAM
// resources unchanged. Every list and map is [] or {} rather than null when
// the API sends none, so it can be iterated with for_each.
func mapBillingV2AwsRequirementsToModel(ctx context.Context, apiResp *modelsv2.AwsBillingRequirementsResponse, data *billingV2AwsRequirementsDataSourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	var d diag.Diagnostics

	data.ExternalId = types.StringValue(apiResp.ExternalId)
	data.RoleName = types.StringValue(apiResp.RoleName)
	data.RolePath = types.StringValue(apiResp.RolePath)
	data.RoleDescription = types.StringValue(apiResp.RoleDescription)
	data.TrustPolicyDocument = types.StringValue(apiResp.TrustPolicyDocument)

	data.Policies, d = mapCloudconnectV2RequirementsList(ctx, ds.PoliciesValue{}.Type(ctx), apiResp.Policies, mapBillingV2AwsRequirementsPolicy)
	diags.Append(d...)
	data.Export, d = mapBillingV2AwsRequirementsExport(ctx, apiResp.Export)
	diags.Append(d...)
	data.Prerequisites, d = mapStringList(ctx, &apiResp.Prerequisites)
	diags.Append(d...)

	return diags
}

func mapBillingV2AwsRequirementsPolicy(ctx context.Context, p modelsv2.AwsBillingIamPolicyDocument) (ds.PoliciesValue, diag.Diagnostics) {
	return ds.NewPoliciesValue(ds.PoliciesValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"name":        types.StringValue(p.Name),
		"path":        types.StringValue(p.Path),
		"description": types.StringPointerValue(p.Description),
		"document":    types.StringValue(p.Document),
	})
}

// mapBillingV2AwsRequirementsExport maps the recommended Data Export
// configuration. The spec makes export, dataExport and recommendedFormat
// required, but the generated model has pointers for them; a response without
// one maps it to null rather than failing the read.
func mapBillingV2AwsRequirementsExport(ctx context.Context, e *modelsv2.AwsBillingExportRequirements) (ds.ExportValue, diag.Diagnostics) {
	if e == nil {
		return ds.NewExportValueNull(), nil
	}
	var diags diag.Diagnostics
	dataExport, d := mapBillingV2AwsRequirementsDataExport(ctx, e.DataExport)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewExportValueNull(), diags
	}
	v, d := ds.NewExportValue(ds.ExportValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"default_version": types.StringValue(e.DefaultVersion),
		"s3encryption":    types.StringValue(e.S3Encryption),
		"data_export":     dataExport,
	})
	diags.Append(d...)
	return v, diags
}

func mapBillingV2AwsRequirementsDataExport(ctx context.Context, e *modelsv2.AwsBillingDataExportConfig) (ds.DataExportValue, diag.Diagnostics) {
	if e == nil {
		return ds.NewDataExportValueNull(), nil
	}
	var diags diag.Diagnostics
	var d diag.Diagnostics

	recommended := ds.NewRecommendedFormatValueNull()
	if e.RecommendedFormat != nil {
		recommended, d = ds.NewRecommendedFormatValue(ds.RecommendedFormatValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"format":      types.StringValue(e.RecommendedFormat.Format),
			"compression": types.StringValue(e.RecommendedFormat.Compression),
		})
		diags.Append(d...)
	}
	supported, d := mapCloudconnectV2RequirementsList(ctx, ds.SupportedFormatsValue{}.Type(ctx), e.SupportedFormats,
		func(ctx context.Context, f modelsv2.AwsBillingExportFormat) (ds.SupportedFormatsValue, diag.Diagnostics) {
			return ds.NewSupportedFormatsValue(ds.SupportedFormatsValue{}.AttributeTypes(ctx), map[string]attr.Value{
				"format":      types.StringValue(f.Format),
				"compression": types.StringValue(f.Compression),
			})
		})
	diags.Append(d...)
	columns, d := mapStringList(ctx, &e.RequiredColumns)
	diags.Append(d...)
	recommendedColumns, d := mapStringList(ctx, &e.RecommendedColumns)
	diags.Append(d...)
	tableConfigurations, d := mapCloudconnectV2RequirementsStringMap(ctx, &e.TableConfigurations)
	diags.Append(d...)
	if diags.HasError() {
		return ds.NewDataExportValueNull(), diags
	}

	v, d := ds.NewDataExportValue(ds.DataExportValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"table":                    types.StringValue(e.Table),
		"supported_formats":        supported,
		"recommended_format":       recommended,
		"overwrite":                types.StringValue(e.Overwrite),
		"output_type":              types.StringValue(e.OutputType),
		"refresh_cadence":          types.StringValue(e.RefreshCadence),
		"table_configurations":     tableConfigurations,
		"required_columns":         columns,
		"recommended_columns":      recommendedColumns,
		"s3bucket_policy_document": types.StringValue(e.S3BucketPolicyDocument),
	})
	diags.Append(d...)
	return v, diags
}
