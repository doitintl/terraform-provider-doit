package provider

import (
	"context"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_aws_account"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// testCloudconnectV2AwsConfig builds a configuration of the resource from a
// model, the way Terraform hands it to ValidateConfig.
func testCloudconnectV2AwsConfig(t *testing.T, m cloudconnectV2AwsAccountResourceModel) tfsdk.Config {
	t.Helper()
	ctx := t.Context()
	s := testCloudconnectV2AwsSchema(t)
	p := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := p.Set(ctx, &m); diags.HasError() {
		t.Fatalf("building config: %v", diags)
	}
	return tfsdk.Config{Schema: s, Raw: p.Raw}
}

func testCloudconnectV2AwsRealTimeData(ctx context.Context, name, region string) resource_cloudconnect_v2_aws_account.RealTimeDataValue {
	return resource_cloudconnect_v2_aws_account.NewRealTimeDataValueMust(
		resource_cloudconnect_v2_aws_account.RealTimeDataValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"bucket_name":   types.StringValue(name),
			"bucket_region": types.StringValue(region),
		})
}

func testCloudconnectV2AwsFeatureInputs(ctx context.Context, realTimeData resource_cloudconnect_v2_aws_account.RealTimeDataValue) resource_cloudconnect_v2_aws_account.FeatureInputsValue {
	return resource_cloudconnect_v2_aws_account.NewFeatureInputsValueMust(
		resource_cloudconnect_v2_aws_account.FeatureInputsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{"real_time_data": realTimeData})
}

func TestCloudconnectV2AwsRealTimeDataValidator(t *testing.T) {
	ctx := t.Context()

	set := func(values ...attr.Value) types.Set { return types.SetValueMust(types.StringType, values) }
	core, rtd, unknownID := types.StringValue("core"), types.StringValue("real-time-data"), types.StringUnknown()

	inputsNull := resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull()
	inputsUnknown := resource_cloudconnect_v2_aws_account.NewFeatureInputsValueUnknown()
	inputsEmpty := testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull())
	inputsRTDUnknown := testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueUnknown())
	inputsSet := testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "bucket", "us-east-1"))

	const (
		missing = "Missing Real-Time Data Inputs"
		without = "Real-Time Data Inputs Without the Feature"
		empty   = "Empty Feature Inputs"
	)

	tests := []struct {
		name       string
		featureIDs types.Set
		inputs     resource_cloudconnect_v2_aws_account.FeatureInputsValue
		want       string // expected error summary; "" for none
	}{
		{"core, inputs omitted", set(core), inputsNull, ""},
		{"core, inputs unknown", set(core), inputsUnknown, ""},
		{"core, empty inputs block", set(core), inputsEmpty, empty},
		{"core, real_time_data unknown", set(core), inputsRTDUnknown, ""},
		{"core, real_time_data set", set(core), inputsSet, without},

		{"rtd, inputs omitted", set(core, rtd), inputsNull, missing},
		{"rtd, inputs unknown", set(core, rtd), inputsUnknown, ""},
		{"rtd, empty inputs block", set(core, rtd), inputsEmpty, empty},
		{"rtd, real_time_data unknown", set(core, rtd), inputsRTDUnknown, ""},
		{"rtd, real_time_data set", set(core, rtd), inputsSet, ""},

		{"feature_ids unknown, inputs omitted", types.SetUnknown(types.StringType), inputsNull, ""},
		// A null feature_ids (a null variable, or terraform validate of an
		// incomplete configuration) is reported by Terraform as a missing
		// Required attribute; only the empty-block rule, which does not read
		// feature_ids, applies.
		{"feature_ids null, inputs omitted", types.SetNull(types.StringType), inputsNull, ""},
		{"feature_ids null, real_time_data set", types.SetNull(types.StringType), inputsSet, ""},
		{"feature_ids null, empty inputs block", types.SetNull(types.StringType), inputsEmpty, empty},
		{"feature_ids unknown, real_time_data set", types.SetUnknown(types.StringType), inputsSet, ""},

		// An unknown element may be real-time-data: it defers only the
		// "without the feature" rule.
		{"unknown element, real_time_data set", set(core, unknownID), inputsSet, ""},
		{"unknown element, inputs omitted", set(core, unknownID), inputsNull, ""},
		// An empty block is invalid whatever the unknown element is.
		{"unknown element, empty inputs block", set(core, unknownID), inputsEmpty, empty},
		// The empty-block rule does not read feature_ids.
		{"feature_ids unknown, empty inputs block", types.SetUnknown(types.StringType), inputsEmpty, empty},
		// The feature is selected whatever the unknown element is.
		{"rtd and unknown element, inputs omitted", set(rtd, unknownID), inputsNull, missing},
		{"rtd and unknown element, real_time_data set", set(rtd, unknownID), inputsSet, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := testCloudconnectV2AwsModel(ctx)
			m.FeatureIds = tt.featureIDs
			m.FeatureInputs = tt.inputs

			resp := &resource.ValidateConfigResponse{}
			cloudconnectV2AwsRealTimeDataValidator{}.ValidateResource(ctx,
				resource.ValidateConfigRequest{Config: testCloudconnectV2AwsConfig(t, m)}, resp)

			if tt.want == "" {
				if len(resp.Diagnostics) != 0 {
					t.Fatalf("diagnostics = %v, want none", resp.Diagnostics)
				}
				return
			}
			if len(resp.Diagnostics) != 1 || resp.Diagnostics.ErrorsCount() != 1 {
				t.Fatalf("diagnostics = %v, want exactly one error %q", resp.Diagnostics, tt.want)
			}
			d := resp.Diagnostics[0]
			if d.Summary() != tt.want {
				t.Errorf("summary = %q, want %q", d.Summary(), tt.want)
			}
			wantPath := path.Root("feature_inputs").AtName("real_time_data")
			if tt.want == empty {
				wantPath = path.Root("feature_inputs")
			}
			withPath, ok := d.(interface{ Path() path.Path })
			if !ok || !withPath.Path().Equal(wantPath) {
				t.Errorf("diagnostic path = %v, want %s", d, wantPath)
			}
		})
	}
}
