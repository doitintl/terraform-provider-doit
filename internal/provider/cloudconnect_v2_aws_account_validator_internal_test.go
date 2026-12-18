package provider

import (
	"context"
	"encoding/json"
	"testing"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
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

const (
	testCCV2Missing = "Missing Real-Time Data Inputs"
	testCCV2Without = "Real-Time Data Inputs Without the Feature"
	testCCV2Empty   = "Empty Feature Inputs"
)

func TestCloudconnectV2AwsEmptyFeatureInputsValidator(t *testing.T) {
	ctx := t.Context()
	set := func(values ...attr.Value) types.Set { return types.SetValueMust(types.StringType, values) }
	core, rtd := types.StringValue("core"), types.StringValue("real-time-data")

	tests := []struct {
		name       string
		featureIDs types.Set
		inputs     resource_cloudconnect_v2_aws_account.FeatureInputsValue
		want       string
	}{
		{"inputs omitted", set(core), resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull(), ""},
		{"inputs unknown", set(core), resource_cloudconnect_v2_aws_account.NewFeatureInputsValueUnknown(), ""},
		{"real_time_data unknown", set(core),
			testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueUnknown()), ""},
		{"real_time_data set", set(core, rtd),
			testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "bucket", "us-east-1")), ""},
		// The rule does not read feature_ids: an empty block fails with any of them.
		{"empty block, core", set(core),
			testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull()), testCCV2Empty},
		{"empty block, real-time-data", set(core, rtd),
			testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull()), testCCV2Empty},
		{"empty block, feature_ids unknown", types.SetUnknown(types.StringType),
			testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull()), testCCV2Empty},
		{"empty block, feature_ids null", types.SetNull(types.StringType),
			testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull()), testCCV2Empty},
		// The membership rules are checked on the plan, not here.
		{"real-time-data without inputs", set(core, rtd), resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull(), ""},
		{"inputs without real-time-data", set(core),
			testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "bucket", "us-east-1")), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := testCloudconnectV2AwsModel(ctx)
			m.FeatureIds = tt.featureIDs
			m.FeatureInputs = tt.inputs
			resp := &resource.ValidateConfigResponse{}
			cloudconnectV2AwsEmptyFeatureInputsValidator{}.ValidateResource(ctx,
				resource.ValidateConfigRequest{Config: testCloudconnectV2AwsConfig(t, m)}, resp)
			assertCCV2Diagnostic(t, resp.Diagnostics, tt.want, path.Root("feature_inputs"))
		})
	}
}

func TestCheckCloudconnectV2AwsRealTimeData(t *testing.T) {
	ctx := t.Context()

	set := func(values ...attr.Value) types.Set { return types.SetValueMust(types.StringType, values) }
	core, rtd, unknownID := types.StringValue("core"), types.StringValue("real-time-data"), types.StringUnknown()

	inputsNull := resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull()
	inputsUnknown := resource_cloudconnect_v2_aws_account.NewFeatureInputsValueUnknown()
	inputsRTDUnknown := testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueUnknown())
	inputsSet := testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "bucket", "us-east-1"))

	tests := []struct {
		name       string
		featureIDs types.Set
		inputs     resource_cloudconnect_v2_aws_account.FeatureInputsValue
		want       string // expected error summary; "" for none
	}{
		{"core, inputs omitted", set(core), inputsNull, ""},
		{"core, inputs unknown", set(core), inputsUnknown, ""},
		{"core, real_time_data unknown", set(core), inputsRTDUnknown, ""},
		{"core, real_time_data set", set(core), inputsSet, testCCV2Without},

		{"rtd, inputs omitted", set(core, rtd), inputsNull, testCCV2Missing},
		{"rtd, inputs unknown", set(core, rtd), inputsUnknown, ""},
		{"rtd, real_time_data unknown", set(core, rtd), inputsRTDUnknown, ""},
		{"rtd, real_time_data set", set(core, rtd), inputsSet, ""},

		{"feature_ids unknown, inputs omitted", types.SetUnknown(types.StringType), inputsNull, ""},
		{"feature_ids unknown, real_time_data set", types.SetUnknown(types.StringType), inputsSet, ""},
		// A null feature_ids is reported by Terraform as a missing Required attribute.
		{"feature_ids null, inputs omitted", types.SetNull(types.StringType), inputsNull, ""},
		{"feature_ids null, real_time_data set", types.SetNull(types.StringType), inputsSet, ""},

		// An unknown element may be real-time-data: it defers only the
		// "without the feature" rule.
		{"unknown element, real_time_data set", set(core, unknownID), inputsSet, ""},
		{"unknown element, inputs omitted", set(core, unknownID), inputsNull, ""},
		// The feature is selected whatever the unknown element is.
		{"rtd and unknown element, inputs omitted", set(rtd, unknownID), inputsNull, testCCV2Missing},
		{"rtd and unknown element, real_time_data set", set(rtd, unknownID), inputsSet, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertCCV2Diagnostic(t, checkCloudconnectV2AwsRealTimeData(tt.featureIDs, tt.inputs), tt.want,
				path.Root("feature_inputs").AtName("real_time_data"))
		})
	}
}

// TestValidateCloudconnectV2AwsRealTimeDataPlan runs the rule on framework-
// shaped plans: it reads the planned values (what lifecycle.ignore_changes
// leaves in the plan), and only for a plan that writes.
func TestValidateCloudconnectV2AwsRealTimeDataPlan(t *testing.T) {
	ctx := t.Context()
	rtdInputs := `{"realTimeData": {"bucketName": "bucket", "bucketRegion": "us-east-1"}}`
	stored := func(features, inputs string) cloudconnectV2AwsAccountResourceModel {
		t.Helper()
		var apiResp modelsv2.AwsCloudConnectAccount
		if err := json.Unmarshal([]byte(testCCV2AccountJSON(`"1.a"`, features, inputs, "[]")), &apiResp); err != nil {
			t.Fatal(err)
		}
		m := testCloudconnectV2AwsModel(ctx)
		if diags := mapCloudconnectV2AwsAccountToModel(ctx, &apiResp, &m); diags.HasError() {
			t.Fatalf("map: %v", diags)
		}
		return m
	}
	withFeatures := func(m cloudconnectV2AwsAccountResourceModel, ids ...string) cloudconnectV2AwsAccountResourceModel {
		values := make([]attr.Value, 0, len(ids))
		for _, id := range ids {
			values = append(values, types.StringValue(id))
		}
		m.FeatureIds = types.SetValueMust(types.StringType, values)
		return m
	}
	// legacy is a connection set up before the v2 API: real-time-data
	// selected, no inputs stored.
	legacy := stored(`["core","real-time-data"]`, "null")
	coreOnly := stored(`["core"]`, "null")
	withRTD := stored(`["core","real-time-data"]`, rtdInputs)

	createPlan := func(features []string, inputs resource_cloudconnect_v2_aws_account.FeatureInputsValue) *cloudconnectV2AwsAccountResourceModel {
		m := withFeatures(testCloudconnectV2AwsCreatePlan(ctx), features...)
		m.FeatureInputs = inputs
		return &m
	}
	rtdValue := testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "bucket", "us-east-1"))
	addQuotas := func(m cloudconnectV2AwsAccountResourceModel) *cloudconnectV2AwsAccountResourceModel {
		var ids []string
		for _, e := range m.FeatureIds.Elements() {
			ids = append(ids, e.(types.String).ValueString())
		}
		next := withFeatures(m, append(ids, "quotas")...)
		return &next
	}
	addInputs := func(m cloudconnectV2AwsAccountResourceModel) *cloudconnectV2AwsAccountResourceModel {
		m.FeatureInputs = rtdValue
		return &m
	}

	tests := []struct {
		name  string
		state *cloudconnectV2AwsAccountResourceModel // nil: create
		plan  *cloudconnectV2AwsAccountResourceModel // nil: destroy
		want  string
	}{
		{"create, real-time-data without inputs", nil, createPlan([]string{"core", "real-time-data"}, resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull()), testCCV2Missing},
		{"create, inputs without real-time-data", nil, createPlan([]string{"core"}, rtdValue), testCCV2Without},
		{"create, real-time-data with inputs", nil, createPlan([]string{"core", "real-time-data"}, rtdValue), ""},
		// A legacy connection plans without changes as it is (an import with
		// generated configuration, a refresh): nothing is sent.
		{"legacy, no change", &legacy, &legacy, ""},
		{"legacy, destroy", &legacy, nil, ""},
		// Its first change has to add the inputs.
		{"legacy, another change", &legacy, addQuotas(legacy), testCCV2Missing},
		{"legacy, change that adds the inputs", &legacy, addInputs(*addQuotas(legacy)), ""},
		// ignore_changes = [feature_ids]: the plan keeps the stored core-only
		// features while the configuration adds real-time-data and its inputs.
		{"feature_ids ignored, inputs added", &coreOnly, addInputs(coreOnly), testCCV2Without},
		// ignore_changes = [feature_inputs]: the plan keeps the stored inputs
		// although the configuration omits them.
		{"feature_inputs ignored, no change", &withRTD, &withRTD, ""},
		{"feature_inputs ignored, another change", &withRTD, addQuotas(withRTD), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := testCloudconnectV2AwsSchema(t)
			state := testCCV2EmptyState(t)
			if tt.state != nil {
				state = testCCV2State(t, *tt.state)
			}
			plan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
			if tt.plan != nil {
				plan = testCCV2Plan(t, *tt.plan)
			}
			req := resource.ModifyPlanRequest{State: state, Plan: plan}
			resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: plan.Raw.Copy()}}
			(&cloudconnectV2AwsAccountResource{}).ModifyPlan(ctx, req, resp)
			assertCCV2Diagnostic(t, resp.Diagnostics, tt.want, path.Root("feature_inputs").AtName("real_time_data"))

			want := plan.Raw
			if tt.want == "" && tt.state != nil && tt.plan != nil && !plan.Raw.Equal(state.Raw) {
				var fields map[string]tftypes.Value
				if err := want.As(&fields); err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{
					"etag", "revision", "health", "feature_verification", "follow_ups", "baseline_checks",
					"client_user_agent", "stack_name", "deployment_target_id", "catalog_version", "role_id", "registration",
				} {
					fields[name] = tftypes.NewValue(fields[name].Type(), tftypes.UnknownValue)
				}
				want = tftypes.NewValue(plan.Raw.Type(), fields)
			}
			if !resp.Plan.Raw.Equal(want) || len(resp.RequiresReplace) != 0 {
				t.Errorf("got plan %s, replacement paths %v, want %s with no replacement", resp.Plan.Raw, resp.RequiresReplace, want)
			}
		})
	}
}
