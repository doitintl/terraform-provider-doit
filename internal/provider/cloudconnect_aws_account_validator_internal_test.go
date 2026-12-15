package provider

import (
	"context"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_aws_account"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func buildCloudconnectAwsValidatorConfig(ctx context.Context, t *testing.T, values map[string]attr.Value) tfsdk.Config {
	t.Helper()

	cloudconnectSchema := resource_cloudconnect_aws_account.CloudconnectAwsAccountResourceSchema(ctx)
	schemaType := cloudconnectSchema.Type().TerraformType(ctx)
	objectType, ok := schemaType.(tftypes.Object)
	if !ok {
		t.Fatalf("expected schema to be tftypes.Object, got %T", schemaType)
	}

	terraformValues := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
	for name, attributeType := range objectType.AttributeTypes {
		terraformValues[name] = tftypes.NewValue(attributeType, nil)
	}
	for name, value := range values {
		terraformValue, err := value.ToTerraformValue(ctx)
		if err != nil {
			t.Fatalf("convert %s to Terraform value: %v", name, err)
		}
		terraformValues[name] = terraformValue
	}

	return tfsdk.Config{
		Schema: cloudconnectSchema,
		Raw:    tftypes.NewValue(schemaType, terraformValues),
	}
}

func TestCloudconnectAwsS3RealTimeValidator(t *testing.T) {
	features := func(values ...attr.Value) types.List {
		return types.ListValueMust(types.StringType, values)
	}

	noRealTime := features(types.StringValue("billing"))
	realTime := features(types.StringValue("real-time-data"))
	unknownFeatures := types.ListUnknown(types.StringType)
	unknownFeatureElement := features(types.StringUnknown())
	realTimeThenUnknown := features(types.StringValue("real-time-data"), types.StringUnknown())
	unknownThenRealTime := features(types.StringUnknown(), types.StringValue("real-time-data"))
	noRealTimeThenUnknown := features(types.StringValue("billing"), types.StringUnknown())

	tests := []struct {
		name            string
		enabledFeatures types.List
		s3bucket        types.String
		s3bucketRegion  types.String
		wantError       bool
		wantSummary     string
	}{
		{name: "no real-time with unknown S3 fields is deferred", enabledFeatures: noRealTime, s3bucket: types.StringUnknown(), s3bucketRegion: types.StringUnknown()},
		{name: "no real-time with known bucket fails", enabledFeatures: noRealTime, s3bucket: types.StringValue("bucket"), s3bucketRegion: types.StringUnknown(), wantError: true, wantSummary: "S3 Configuration Without Real-Time Data"},
		{name: "no real-time with known region fails", enabledFeatures: noRealTime, s3bucket: types.StringUnknown(), s3bucketRegion: types.StringValue("us-east-1"), wantError: true, wantSummary: "S3 Configuration Without Real-Time Data"},
		{name: "real-time with unknown S3 fields is deferred", enabledFeatures: realTime, s3bucket: types.StringUnknown(), s3bucketRegion: types.StringUnknown()},
		{name: "real-time with known-null bucket fails", enabledFeatures: realTime, s3bucket: types.StringNull(), s3bucketRegion: types.StringUnknown(), wantError: true, wantSummary: "Missing S3 Configuration for Real-Time Data"},
		{name: "real-time with known-null region fails", enabledFeatures: realTime, s3bucket: types.StringUnknown(), s3bucketRegion: types.StringNull(), wantError: true, wantSummary: "Missing S3 Configuration for Real-Time Data"},
		{name: "unknown feature list is deferred", enabledFeatures: unknownFeatures, s3bucket: types.StringNull(), s3bucketRegion: types.StringNull()},
		{name: "unknown feature element is deferred", enabledFeatures: unknownFeatureElement, s3bucket: types.StringNull(), s3bucketRegion: types.StringNull()},
		{name: "unknown feature element with known S3 is deferred", enabledFeatures: unknownFeatureElement, s3bucket: types.StringValue("bucket"), s3bucketRegion: types.StringValue("us-east-1")},
		{name: "unknown feature with bucket set and region null is invalid", enabledFeatures: unknownFeatureElement, s3bucket: types.StringValue("bucket"), s3bucketRegion: types.StringNull(), wantError: true, wantSummary: "Incomplete S3 Configuration"},
		{name: "unknown feature with bucket null and region set is invalid", enabledFeatures: unknownFeatureElement, s3bucket: types.StringNull(), s3bucketRegion: types.StringValue("us-east-1"), wantError: true, wantSummary: "Incomplete S3 Configuration"},
		{name: "known real-time before unknown still requires bucket", enabledFeatures: realTimeThenUnknown, s3bucket: types.StringNull(), s3bucketRegion: types.StringUnknown(), wantError: true, wantSummary: "Missing S3 Configuration for Real-Time Data"},
		{name: "known real-time after unknown still requires region", enabledFeatures: unknownThenRealTime, s3bucket: types.StringUnknown(), s3bucketRegion: types.StringNull(), wantError: true, wantSummary: "Missing S3 Configuration for Real-Time Data"},
		{name: "known real-time with unknown feature and complete S3 passes", enabledFeatures: realTimeThenUnknown, s3bucket: types.StringValue("bucket"), s3bucketRegion: types.StringValue("us-east-1")},
		{name: "non-real-time plus unknown with known S3 is deferred", enabledFeatures: noRealTimeThenUnknown, s3bucket: types.StringValue("bucket"), s3bucketRegion: types.StringValue("us-east-1")},
		{name: "known real-time configuration passes", enabledFeatures: realTime, s3bucket: types.StringValue("bucket"), s3bucketRegion: types.StringValue("us-east-1")},
		{name: "known real-time configuration missing both fields fails", enabledFeatures: realTime, s3bucket: types.StringNull(), s3bucketRegion: types.StringNull(), wantError: true, wantSummary: "Missing S3 Configuration for Real-Time Data"},
		{name: "known non-real-time configuration without S3 passes", enabledFeatures: noRealTime, s3bucket: types.StringNull(), s3bucketRegion: types.StringNull()},
		{name: "known non-real-time configuration with S3 fails", enabledFeatures: noRealTime, s3bucket: types.StringValue("bucket"), s3bucketRegion: types.StringValue("us-east-1"), wantError: true, wantSummary: "S3 Configuration Without Real-Time Data"},
	}

	ctx := t.Context()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := buildCloudconnectAwsValidatorConfig(ctx, t, map[string]attr.Value{
				"enabled_features": tt.enabledFeatures,
				"s3bucket":         tt.s3bucket,
				"s3bucket_region":  tt.s3bucketRegion,
			})
			resp := &resource.ValidateConfigResponse{}
			cloudconnectAwsS3RealTimeValidator{}.ValidateResource(ctx, resource.ValidateConfigRequest{Config: config}, resp)

			if got := resp.Diagnostics.HasError(); got != tt.wantError {
				t.Fatalf("HasError() = %v, want %v (diagnostics: %v)", got, tt.wantError, resp.Diagnostics)
			}
			errorCount := 0
			for _, diagnostic := range resp.Diagnostics {
				if diagnostic.Severity() != diag.SeverityError {
					continue
				}
				errorCount++
				if diagnostic.Summary() != tt.wantSummary {
					t.Errorf("error summary = %q, want %q", diagnostic.Summary(), tt.wantSummary)
				}
			}
			wantErrorCount := 0
			if tt.wantError {
				wantErrorCount = 1
			}
			if errorCount != wantErrorCount {
				t.Errorf("error count = %d, want %d (diagnostics: %v)", errorCount, wantErrorCount, resp.Diagnostics)
			}
		})
	}
}

func TestCloudconnectAwsNoFindingsFeatureValidator(t *testing.T) {
	features := func(values ...attr.Value) types.List {
		return types.ListValueMust(types.StringType, values)
	}
	str := types.StringValue
	unknown := types.StringUnknown()
	attrPath := path.Root("enabled_features")

	const summary = `Unsupported Feature "findings"`

	tests := []struct {
		name      string
		features  types.List
		wantPaths []path.Path
	}{
		{name: "null list", features: types.ListNull(types.StringType)},
		{name: "unknown list", features: types.ListUnknown(types.StringType)},
		{name: "empty list", features: features()},
		{name: "billing", features: features(str("billing"))},
		{name: "real-time-data", features: features(str("real-time-data"))},
		{name: "unknown element", features: features(unknown)},
		{name: "null element", features: features(types.StringNull())},
		{name: "similar names are not findings", features: features(str("Findings"), str("finding"), str("findings-v2"), str(""))},
		{name: "findings", features: features(str("findings")), wantPaths: []path.Path{attrPath.AtListIndex(0)}},
		{name: "findings after another feature", features: features(str("billing"), str("findings")), wantPaths: []path.Path{attrPath.AtListIndex(1)}},
		{name: "findings before another feature", features: features(str("findings"), str("billing")), wantPaths: []path.Path{attrPath.AtListIndex(0)}},
		{name: "findings with real-time-data", features: features(str("real-time-data"), str("findings")), wantPaths: []path.Path{attrPath.AtListIndex(1)}},
		{name: "findings after unknown element", features: features(unknown, str("findings")), wantPaths: []path.Path{attrPath.AtListIndex(1)}},
		{name: "findings before unknown element", features: features(str("findings"), unknown), wantPaths: []path.Path{attrPath.AtListIndex(0)}},
		{name: "findings after null element", features: features(types.StringNull(), str("findings")), wantPaths: []path.Path{attrPath.AtListIndex(1)}},
		{name: "findings listed twice", features: features(str("findings"), str("billing"), str("findings")), wantPaths: []path.Path{attrPath.AtListIndex(0), attrPath.AtListIndex(2)}},
	}

	ctx := t.Context()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &validator.ListResponse{}
			cloudconnectAwsNoFindingsFeatureValidator{}.ValidateList(ctx, validator.ListRequest{
				Path:           attrPath,
				PathExpression: attrPath.Expression(),
				ConfigValue:    tt.features,
			}, resp)

			if len(resp.Diagnostics) != len(tt.wantPaths) {
				t.Fatalf("diagnostics = %d, want %d (%v)", len(resp.Diagnostics), len(tt.wantPaths), resp.Diagnostics)
			}
			for i, d := range resp.Diagnostics {
				if d.Severity() != diag.SeverityError {
					t.Errorf("diagnostic %d severity = %v, want error", i, d.Severity())
				}
				if d.Summary() != summary {
					t.Errorf("diagnostic %d summary = %q, want %q", i, d.Summary(), summary)
				}
				withPath, ok := d.(diag.DiagnosticWithPath)
				if !ok {
					t.Fatalf("diagnostic %d has no attribute path", i)
				}
				if !withPath.Path().Equal(tt.wantPaths[i]) {
					t.Errorf("diagnostic %d path = %s, want %s", i, withPath.Path(), tt.wantPaths[i])
				}
			}
		})
	}
}

// TestCloudconnectAwsAccountSchemaRejectsFindingsFeature checks that the schema
// of the resource carries the validator, so a configuration with "findings" is
// rejected at validate time.
func TestCloudconnectAwsAccountSchemaRejectsFindingsFeature(t *testing.T) {
	ctx := t.Context()
	resp := &resource.SchemaResponse{}
	NewCloudconnectAwsAccountResource().Schema(ctx, resource.SchemaRequest{}, resp)

	attribute, ok := resp.Schema.Attributes["enabled_features"].(schema.ListAttribute)
	if !ok {
		t.Fatalf("enabled_features is %T, want schema.ListAttribute", resp.Schema.Attributes["enabled_features"])
	}
	found := 0
	for _, v := range attribute.Validators {
		if _, ok := v.(cloudconnectAwsNoFindingsFeatureValidator); ok {
			found++
		}
	}
	if found != 1 {
		t.Errorf("enabled_features carries %d findings validators, want 1", found)
	}
}
