package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_gcp_connection"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const testGcpConnectionJSON = `{"id":"google-cloud-100000000000000000001","etag":"\"2.b7c2d9e0\"","revision":"2",` +
	`"scopeKind":"gcp_project","organizationId":null,"projectId":"example-project","datasetId":null,` +
	`"serviceAccount":{"email":"doit-cmp@example-project.iam.gserviceaccount.com","uniqueId":"100000000000000000001","projectId":"example-project"},` +
	`"roleId":"doit_cmp_role","bindingId":"binding_gcp_project_example","featureIds":["bigquery-finops","core"],` +
	`"featureInputs":{"bigqueryFinops":{"location":"EU"}},"catalogVersion":"sha256:abc","registeredVia":"api",` +
	`"clientUserAgent":"terraform-provider-doit/dev","registration":{"status":"registered","registrationTime":"2026-11-23T12:00:00Z"},` +
	`"baselineChecks":{"status":"passed","checkTime":"2026-11-23T12:00:00Z"},"featureVerification":{"status":"not_checked"},` +
	`"followUps":[{"bindingId":"binding_gcp_project_example","featureId":"bigquery-finops","kind":"create_log_sink","status":"failed",` +
	`"lastError":{"code":"required_permission_missing","message":"Missing logging.sinks.create."}}]}`

func gcpConnectionTestSchema(t *testing.T) schema.Schema {
	t.Helper()
	schemaResp := &resource.SchemaResponse{}
	(&cloudconnectV2GcpConnectionResource{}).Schema(t.Context(), resource.SchemaRequest{}, schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", schemaResp.Diagnostics)
	}
	return schemaResp.Schema
}

func tfValue(t *testing.T, value attr.Value) tftypes.Value {
	t.Helper()
	tfv, err := value.ToTerraformValue(t.Context())
	if err != nil {
		t.Fatalf("ToTerraformValue: %v", err)
	}
	return tfv
}

func gcpFeatureInputsValue(t *testing.T, location string) resource_cloudconnect_v2_gcp_connection.FeatureInputsValue {
	t.Helper()
	ctx := t.Context()
	finops := resource_cloudconnect_v2_gcp_connection.NewBigqueryFinopsValueMust(
		resource_cloudconnect_v2_gcp_connection.BigqueryFinopsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{"location": types.StringValue(location)},
	)
	return resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueMust(
		resource_cloudconnect_v2_gcp_connection.FeatureInputsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{"bigquery_finops": finops},
	)
}

// gcpConnectionTestPlan plans a create of a project connection.
func gcpConnectionTestPlan(t *testing.T, featureIDs []string, featureInputs attr.Value) tfsdk.Plan {
	t.Helper()
	ctx := t.Context()
	s := gcpConnectionTestSchema(t)

	serviceAccount := resource_cloudconnect_v2_gcp_connection.NewServiceAccountValueMust(
		resource_cloudconnect_v2_gcp_connection.ServiceAccountValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"email":      types.StringValue("doit-cmp@example-project.iam.gserviceaccount.com"),
			"unique_id":  types.StringValue("100000000000000000001"),
			"project_id": types.StringValue("example-project"),
		},
	)
	ids, diags := types.SetValueFrom(ctx, types.StringType, featureIDs)
	if diags.HasError() {
		t.Fatalf("feature_ids: %v", diags)
	}

	return tfsdk.Plan{Schema: s, Raw: onboardingTestRaw(t, s, map[string]tftypes.Value{
		"scope_kind":      tftypes.NewValue(tftypes.String, "gcp_project"),
		"project_id":      tftypes.NewValue(tftypes.String, "example-project"),
		"service_account": tfValue(t, serviceAccount),
		"feature_ids":     tfValue(t, ids),
		"feature_inputs":  tfValue(t, featureInputs),
	})}
}

func TestCloudconnectV2GcpConnectionCreate_StoresTheRegisteredConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, recorder := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
			http.MethodPost: {jsonResponse(http.StatusCreated, testGcpConnectionJSON)},
		})

		r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}
		plan := gcpConnectionTestPlan(t, []string{"core", "bigquery-finops"}, gcpFeatureInputsValue(t, "EU"))
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema, Raw: tftypes.NewValue(plan.Raw.Type(), nil)}}

		r.Create(t.Context(), resource.CreateRequest{Plan: plan}, resp)

		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected errors: %v", resp.Diagnostics)
		}
		assertDistinctKeys(t, recorder.requestKeys(http.MethodPost), 1)

		warnings := resp.Diagnostics.Warnings()
		if len(warnings) != 1 || warnings[0].Summary() != "Cloud Connect Follow-Up Step Failed" {
			t.Fatalf("warnings = %v, want one failed follow-up warning", warnings)
		}
		if detail := warnings[0].Detail(); !strings.Contains(detail, `the follow-up step "create_log_sink" for feature "bigquery-finops" failed. Missing logging.sinks.create. (required_permission_missing)`) {
			t.Errorf("warning detail = %q", detail)
		}

		var state cloudconnectV2GcpConnectionResourceModel
		resp.Diagnostics.Append(resp.State.Get(t.Context(), &state)...)
		if resp.Diagnostics.HasError() {
			t.Fatalf("state: %v", resp.Diagnostics)
		}
		if got := state.Id.ValueString(); got != "google-cloud-100000000000000000001" {
			t.Errorf("id = %q", got)
		}
		if got := state.Etag.ValueString(); got != `"2.b7c2d9e0"` {
			t.Errorf("etag = %q", got)
		}
		if got := state.RoleId.ValueString(); got != "doit_cmp_role" {
			t.Errorf("role_id = %q, want the API default", got)
		}
		if !state.OrganizationId.IsNull() || !state.DatasetId.IsNull() {
			t.Errorf("organization_id = %v, dataset_id = %v, want null", state.OrganizationId, state.DatasetId)
		}
		if got := state.FeatureInputs.BigqueryFinops.Location.ValueString(); got != "EU" {
			t.Errorf("feature_inputs.bigquery_finops.location = %q, want EU", got)
		}
		if got := len(state.FollowUps.Elements()); got != 1 {
			t.Errorf("follow_ups = %d elements, want 1", got)
		}
	})
}

func TestCloudconnectV2GcpConnectionCreate_DoesNotRetryAGateFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, recorder := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
			http.MethodPost: {problemResponse(http.StatusUnprocessableEntity, "onboarding.registration_gate_failed", false)},
		})

		r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}
		plan := gcpConnectionTestPlan(t, []string{"core"}, resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueNull())
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema, Raw: tftypes.NewValue(plan.Raw.Type(), nil)}}

		start := time.Now()
		r.Create(t.Context(), resource.CreateRequest{Plan: plan}, resp)

		if !resp.Diagnostics.HasError() {
			t.Fatal("expected an error")
		}
		if got := len(recorder.requestKeys(http.MethodPost)); got != 1 {
			t.Errorf("requests = %d, want 1", got)
		}
		if elapsed := time.Since(start); elapsed != 0 {
			t.Errorf("elapsed = %v, want 0", elapsed)
		}
	})
}

func TestCloudconnectV2GcpConnectionCreate_RetriesAccessNotPropagated(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, recorder := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
			http.MethodPost: {
				problemResponse(http.StatusUnprocessableEntity, "onboarding.registration_gate_failed", true),
				problemResponse(http.StatusConflict, "onboarding.connection_busy", true),
				jsonResponse(http.StatusCreated, testGcpConnectionJSON),
			},
		})

		r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}
		plan := gcpConnectionTestPlan(t, []string{"core", "bigquery-finops"}, gcpFeatureInputsValue(t, "EU"))
		resp := &resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema, Raw: tftypes.NewValue(plan.Raw.Type(), nil)}}

		start := time.Now()
		r.Create(t.Context(), resource.CreateRequest{Plan: plan}, resp)

		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected errors: %v", resp.Diagnostics)
		}
		assertDistinctKeys(t, recorder.requestKeys(http.MethodPost), 3)
		if elapsed, want := time.Since(start), 2*problemRetryInterval; elapsed != want {
			t.Errorf("elapsed = %v, want %v", elapsed, want)
		}
	})
}

func TestCloudconnectV2GcpConnectionUpdate_ReportsAStaleEtag(t *testing.T) {
	var ifMatch []string
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ifMatch = append(ifMatch, r.Header.Get("If-Match"))
		writeCCV2Response(w, http.StatusPreconditionFailed, "application/problem+json", testCCV2Problem(http.StatusPreconditionFailed, "precondition_failed", false))
	}))

	r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}
	plan := gcpConnectionTestPlan(t, []string{"core"}, resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueNull())
	s := gcpConnectionTestSchema(t)
	state := tfsdk.State{Schema: s, Raw: onboardingTestRaw(t, s, map[string]tftypes.Value{
		"id":   tftypes.NewValue(tftypes.String, "google-cloud-100000000000000000001"),
		"etag": tftypes.NewValue(tftypes.String, `"1.stale"`),
	})}
	resp := &resource.UpdateResponse{State: state}

	r.Update(t.Context(), resource.UpdateRequest{Plan: plan, State: state}, resp)

	errs := resp.Diagnostics.Errors()
	if len(errs) != 1 || errs[0].Summary() != "GCP Cloud Connect Connection Changed Outside Terraform" {
		t.Fatalf("errors = %v, want one changed-outside-Terraform error", errs)
	}
	if want := []string{`"1.stale"`}; strings.Join(ifMatch, " ") != strings.Join(want, " ") {
		t.Errorf("If-Match = %v, want %v: a stale update must not be repeated", ifMatch, want)
	}
}

// requestJSON marshals a request body to a generic map, to check which keys it sends.
func requestJSON(t *testing.T, body any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(encoded, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}

func TestCloudconnectV2GcpConnectionToUpdateRequest_FeatureInputs(t *testing.T) {
	ctx := t.Context()
	eu := gcpFeatureInputsValue(t, "EU")
	us := gcpFeatureInputsValue(t, "US")
	null := resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueNull()
	unknown := resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueUnknown()

	tests := []struct {
		name      string
		planned   resource_cloudconnect_v2_gcp_connection.FeatureInputsValue
		stored    resource_cloudconnect_v2_gcp_connection.FeatureInputsValue
		wantKey   bool
		wantValue any
	}{
		{name: "removed block sends null", planned: null, stored: eu, wantKey: true, wantValue: nil},
		{name: "unchanged block is left out", planned: eu, stored: eu},
		{name: "never set is left out", planned: null, stored: null},
		{name: "changed location is sent", planned: us, stored: eu, wantKey: true, wantValue: map[string]any{"bigqueryFinops": map[string]any{"location": "US"}}},
		{name: "added block is sent", planned: eu, stored: null, wantKey: true, wantValue: map[string]any{"bigqueryFinops": map[string]any{"location": "EU"}}},
		{name: "unknown block is left out", planned: unknown, stored: eu},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var plan, state cloudconnectV2GcpConnectionResourceModel
			plan.FeatureIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("core")})
			plan.FeatureInputs = tt.planned
			state.FeatureInputs = tt.stored

			req, diags := plan.toUpdateRequest(ctx, &state)
			if diags.HasError() {
				t.Fatalf("diagnostics: %v", diags)
			}
			got := requestJSON(t, req)

			value, ok := got["featureInputs"]
			if ok != tt.wantKey {
				t.Fatalf("featureInputs sent = %v, want %v (body %v)", ok, tt.wantKey, got)
			}
			if tt.wantKey {
				wantJSON, _ := json.Marshal(tt.wantValue)
				gotJSON, _ := json.Marshal(value)
				if string(gotJSON) != string(wantJSON) {
					t.Errorf("featureInputs = %s, want %s", gotJSON, wantJSON)
				}
			}
			if ids, ok := got["featureIds"].([]any); !ok || len(ids) != 1 || ids[0] != "core" {
				t.Errorf("featureIds = %v, want [core]", got["featureIds"])
			}
		})
	}
}

func TestCloudconnectV2GcpConnectionToCreateRequest_OmittedAttributes(t *testing.T) {
	ctx := t.Context()
	plan := gcpConnectionTestPlan(t, []string{"core"}, resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueNull())
	var model cloudconnectV2GcpConnectionResourceModel
	if diags := plan.Get(ctx, &model); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}

	req, diags := model.toCreateRequest(ctx)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}
	got := requestJSON(t, req)

	want := map[string]any{
		"scopeKind": "gcp_project",
		"projectId": "example-project",
		"serviceAccount": map[string]any{
			"email":     "doit-cmp@example-project.iam.gserviceaccount.com",
			"uniqueId":  "100000000000000000001",
			"projectId": "example-project",
		},
		"featureIds": []any{"core"},
	}
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("create body = %s, want %s", gotJSON, wantJSON)
	}
}

func TestBuildGcpFeatureInputs(t *testing.T) {
	ctx := t.Context()

	got, diags := buildGcpFeatureInputs(ctx, nil)
	if diags.HasError() || !got.IsNull() {
		t.Errorf("nil inputs = %v (%v), want null", got, diags)
	}

	inputs := &modelsv2.GcpFeatureInputs{}
	inputs.BigqueryFinops.Set(modelsv2.GcpBigQueryFinOpsInputs{Location: valueToNullable("EU")})
	got, diags = buildGcpFeatureInputs(ctx, inputs)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}
	if want := gcpFeatureInputsValue(t, "EU"); !got.Equal(want) {
		t.Errorf("inputs = %v, want %v", got, want)
	}
}

func TestPlanGcpFeatureInputsDefaultsWhenConfigNull(t *testing.T) {
	eu := gcpFeatureInputsValue(t, "EU")
	us := gcpFeatureInputsValue(t, "US")
	attrTypes := resource_cloudconnect_v2_gcp_connection.FeatureInputsValue{}.AttributeTypes(t.Context())
	objectNull := types.ObjectNull(attrTypes)
	objectUnknown := types.ObjectUnknown(attrTypes)

	toObject := func(v resource_cloudconnect_v2_gcp_connection.FeatureInputsValue) types.Object {
		obj, diags := v.ToObjectValue(t.Context())
		if diags.HasError() {
			t.Fatalf("ToObjectValue: %v", diags)
		}
		return obj
	}

	s := gcpConnectionTestSchema(t)
	setType := tftypes.Set{ElementType: tftypes.String}
	featureIDs := func(ids ...string) tftypes.Value {
		values := make([]tftypes.Value, 0, len(ids))
		for _, id := range ids {
			values = append(values, tftypes.NewValue(tftypes.String, id))
		}
		return tftypes.NewValue(setType, values)
	}
	core := featureIDs("core")
	finops := featureIDs("core", "bigquery-finops")
	unknownIDs := tftypes.NewValue(setType, tftypes.UnknownValue)
	unknownElement := tftypes.NewValue(setType, []tftypes.Value{tftypes.NewValue(tftypes.String, tftypes.UnknownValue)})

	tests := []struct {
		name       string
		featureIDs tftypes.Value
		config     types.Object
		plan       types.Object
		state      types.Object
		want       types.Object
	}{
		{name: "create, omitted without bigquery-finops: null", featureIDs: core, config: objectNull, plan: objectUnknown, state: objectNull, want: objectNull},
		{name: "create, omitted with bigquery-finops: default location", featureIDs: finops, config: objectNull, plan: objectUnknown, state: objectNull, want: toObject(us)},
		{name: "update, removed with bigquery-finops: default location instead of the stored value", featureIDs: finops, config: objectNull, plan: toObject(eu), state: toObject(eu), want: toObject(us)},
		{name: "update, removed together with bigquery-finops: null", featureIDs: core, config: objectNull, plan: objectUnknown, state: toObject(eu), want: objectNull},
		{name: "unknown feature_ids: plan left unknown", featureIDs: unknownIDs, config: objectNull, plan: objectUnknown, state: toObject(eu), want: objectUnknown},
		{name: "unknown feature ID: plan left unknown", featureIDs: unknownElement, config: objectNull, plan: objectUnknown, state: toObject(eu), want: objectUnknown},
		{name: "configured value is kept", featureIDs: finops, config: toObject(us), plan: toObject(us), state: toObject(eu), want: toObject(us)},
		{name: "unknown configured value is kept", featureIDs: finops, config: objectUnknown, plan: objectUnknown, state: toObject(eu), want: objectUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := tfsdk.Config{Schema: s, Raw: onboardingTestRaw(t, s, map[string]tftypes.Value{
				"feature_ids":    tt.featureIDs,
				"feature_inputs": tfValue(t, tt.config),
			})}
			req := planmodifier.ObjectRequest{Config: config, ConfigValue: tt.config, PlanValue: tt.plan, StateValue: tt.state}
			resp := &planmodifier.ObjectResponse{PlanValue: tt.plan}
			planGcpFeatureInputsDefaultsWhenConfigNull().PlanModifyObject(t.Context(), req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if !resp.PlanValue.Equal(tt.want) {
				t.Errorf("plan = %v, want %v", resp.PlanValue, tt.want)
			}
		})
	}
}

// A connection registered before the API recorded a location has the feature
// and no inputs: omitting feature_inputs must not plan the default for it.
func TestPlanGcpFeatureInputsDefaultsWhenConfigNull_ConnectionWithoutStoredInputs(t *testing.T) {
	s := gcpConnectionTestSchema(t)
	objectNull := types.ObjectNull(resource_cloudconnect_v2_gcp_connection.FeatureInputsValue{}.AttributeTypes(t.Context()))
	us, diags := gcpFeatureInputsValue(t, "US").ToObjectValue(t.Context())
	if diags.HasError() {
		t.Fatalf("ToObjectValue: %v", diags)
	}
	raw := func(ids ...string) tftypes.Value {
		return onboardingTestRaw(t, s, map[string]tftypes.Value{
			"feature_ids":    tfValue(t, types.SetValueMust(types.StringType, stringValues(ids))),
			"feature_inputs": tfValue(t, objectNull),
		})
	}

	eu, diags := gcpFeatureInputsValue(t, "EU").ToObjectValue(t.Context())
	if diags.HasError() {
		t.Fatalf("ToObjectValue: %v", diags)
	}

	tests := []struct {
		name        string
		stateIDs    []string
		stateInputs types.Object
		want        types.Object
	}{
		{name: "the feature was already enabled: left without inputs", stateIDs: []string{"core", "bigquery-finops"}, stateInputs: objectNull, want: objectNull},
		{name: "the feature is being added: default location", stateIDs: []string{"core"}, stateInputs: objectNull, want: us},
		{name: "stored inputs are removed: default location", stateIDs: []string{"core", "bigquery-finops"}, stateInputs: eu, want: us},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := planmodifier.ObjectRequest{
				Config:      tfsdk.Config{Schema: s, Raw: raw("core", "bigquery-finops")},
				ConfigValue: objectNull,
				State:       tfsdk.State{Schema: s, Raw: raw(tt.stateIDs...)},
				StateValue:  tt.stateInputs,
				PlanValue:   objectNull,
			}
			resp := &planmodifier.ObjectResponse{PlanValue: req.PlanValue}
			planGcpFeatureInputsDefaultsWhenConfigNull().PlanModifyObject(t.Context(), req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if !resp.PlanValue.Equal(tt.want) {
				t.Errorf("plan = %v, want %v", resp.PlanValue, tt.want)
			}
		})
	}
}

func stringValues(values []string) []attr.Value {
	out := make([]attr.Value, 0, len(values))
	for _, v := range values {
		out = append(out, types.StringValue(v))
	}
	return out
}

func TestCheckCloudconnectV2GcpBigQueryFinOps(t *testing.T) {
	ctx := t.Context()
	eu := gcpFeatureInputsValue(t, "EU")
	finopsNull := resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueMust(
		resource_cloudconnect_v2_gcp_connection.FeatureInputsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{"bigquery_finops": resource_cloudconnect_v2_gcp_connection.NewBigqueryFinopsValueNull()},
	)
	// bigquery_finops = {}: the location is not configured, so it plans its default.
	finopsEmpty := gcpFeatureInputsValue(t, gcpBigQueryFinOpsDefaultLocation)
	ids := func(values ...attr.Value) types.Set { return types.SetValueMust(types.StringType, values) }
	core := types.StringValue("core")
	finops := types.StringValue(gcpBigQueryFinOpsFeatureID)

	tests := []struct {
		name          string
		featureInputs resource_cloudconnect_v2_gcp_connection.FeatureInputsValue
		featureIDs    types.Set
		wantError     bool
	}{
		{name: "no inputs", featureInputs: resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueNull(), featureIDs: ids(core)},
		{name: "unknown inputs are deferred", featureInputs: resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueUnknown(), featureIDs: ids(core)},
		{name: "inputs without bigquery_finops", featureInputs: finopsNull, featureIDs: ids(core)},
		{name: "feature enabled", featureInputs: eu, featureIDs: ids(core, finops)},
		{name: "feature missing", featureInputs: eu, featureIDs: ids(core), wantError: true},
		{name: "empty bigquery_finops, feature enabled", featureInputs: finopsEmpty, featureIDs: ids(core, finops)},
		{name: "empty bigquery_finops, feature missing", featureInputs: finopsEmpty, featureIDs: ids(core), wantError: true},
		{name: "unknown feature list is deferred", featureInputs: eu, featureIDs: types.SetUnknown(types.StringType)},
		{name: "unknown element is deferred", featureInputs: eu, featureIDs: ids(core, types.StringUnknown())},
		{name: "unknown element and the feature", featureInputs: eu, featureIDs: ids(types.StringUnknown(), finops)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := ""
			if tt.wantError {
				want = testGcpFinOpsWithout
			}
			assertCCV2Diagnostic(t, checkCloudconnectV2GcpBigQueryFinOps(tt.featureIDs, tt.featureInputs), want,
				path.Root("feature_inputs").AtName("bigquery_finops"))
		})
	}
}

const testGcpFinOpsWithout = "BigQuery FinOps Inputs Without the Feature"

// gcpConnectionStoredModel is the state of a connection the API returns as body.
func gcpConnectionStoredModel(t *testing.T, body string) cloudconnectV2GcpConnectionResourceModel {
	t.Helper()
	var apiResp modelsv2.GcpCloudConnectConnection
	if err := json.Unmarshal([]byte(body), &apiResp); err != nil {
		t.Fatal(err)
	}
	m := cloudconnectV2GcpConnectionResourceModel{Timeouts: gcpConnectionTestTimeouts(types.StringNull())}
	if diags := mapCloudconnectV2GcpConnectionToModel(t.Context(), &apiResp, &m); diags.HasError() {
		t.Fatalf("map: %v", diags)
	}
	return m
}

func gcpConnectionTestTimeouts(update types.String) timeouts.Value {
	return timeouts.Value{Object: types.ObjectValueMust(
		map[string]attr.Type{"create": types.StringType, "read": types.StringType, "update": types.StringType, "delete": types.StringType},
		map[string]attr.Value{"create": types.StringNull(), "read": types.StringNull(), "update": update, "delete": types.StringNull()},
	)}
}

// testGcpConnectionCoreOnlyJSON is the connection with the core feature only
// and no stored inputs.
var testGcpConnectionCoreOnlyJSON = strings.NewReplacer(
	`"featureIds":["bigquery-finops","core"]`, `"featureIds":["core"]`,
	`"featureInputs":{"bigqueryFinops":{"location":"EU"}}`, `"featureInputs":null`,
).Replace(testGcpConnectionJSON)

func gcpConnectionModelPlan(t *testing.T, m cloudconnectV2GcpConnectionResourceModel) tfsdk.Plan {
	t.Helper()
	ctx := t.Context()
	s := gcpConnectionTestSchema(t)
	p := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := p.Set(ctx, &m); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}
	return p
}

func gcpConnectionModelState(t *testing.T, m cloudconnectV2GcpConnectionResourceModel) tfsdk.State {
	t.Helper()
	return tfsdk.State(gcpConnectionModelPlan(t, m))
}

// The rule reads the planned values, so lifecycle.ignore_changes on feature_ids
// counts the stored features, and a plan that sends nothing is not checked.
func TestValidateCloudconnectV2GcpBigQueryFinOpsPlan(t *testing.T) {
	ctx := t.Context()
	s := gcpConnectionTestSchema(t)
	eu := gcpFeatureInputsValue(t, "EU")
	coreOnly := gcpConnectionStoredModel(t, testGcpConnectionCoreOnlyJSON)
	withFinOps := gcpConnectionStoredModel(t, testGcpConnectionJSON)
	inputsWithoutFeature := coreOnly
	inputsWithoutFeature.FeatureInputs = eu

	createPlan := func(featureIDs []string, inputs attr.Value) *tfsdk.Plan {
		p := gcpConnectionTestPlan(t, featureIDs, inputs)
		return &p
	}
	updatePlan := func(m cloudconnectV2GcpConnectionResourceModel, change func(*cloudconnectV2GcpConnectionResourceModel)) *tfsdk.Plan {
		change(&m)
		p := gcpConnectionModelPlan(t, m)
		return &p
	}

	tests := []struct {
		name  string
		state *cloudconnectV2GcpConnectionResourceModel // nil: create
		plan  *tfsdk.Plan                               // nil: destroy
		want  string
	}{
		{"create, inputs without the feature", nil, createPlan([]string{"core"}, eu), testGcpFinOpsWithout},
		{"create, inputs with the feature", nil, createPlan([]string{"core", "bigquery-finops"}, eu), ""},
		{"create, the feature without inputs", nil, createPlan([]string{"core", "bigquery-finops"}, resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueNull()), ""},
		// ignore_changes = [feature_ids]: the plan keeps the stored core-only
		// features while the configuration adds bigquery-finops and its inputs.
		{"feature_ids ignored, inputs added", &coreOnly, updatePlan(coreOnly, func(m *cloudconnectV2GcpConnectionResourceModel) { m.FeatureInputs = eu }), testGcpFinOpsWithout},
		// ignore_changes = [feature_ids]: the plan keeps the stored
		// bigquery-finops although the configuration drops it and keeps the inputs.
		{"feature_ids ignored, feature dropped in the configuration", &withFinOps, updatePlan(withFinOps, func(*cloudconnectV2GcpConnectionResourceModel) {}), ""},
		{"feature_ids ignored, another change", &withFinOps, updatePlan(withFinOps, func(m *cloudconnectV2GcpConnectionResourceModel) {
			m.Timeouts = gcpConnectionTestTimeouts(types.StringValue("30m"))
		}), ""},
		{"update removes the feature and keeps the inputs", &withFinOps, updatePlan(withFinOps, func(m *cloudconnectV2GcpConnectionResourceModel) {
			m.FeatureIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("core")})
		}), testGcpFinOpsWithout},
		// A state the rule would refuse is left alone while nothing is sent.
		{"no change, inputs stored without the feature", &inputsWithoutFeature, updatePlan(inputsWithoutFeature, func(*cloudconnectV2GcpConnectionResourceModel) {}), ""},
		{"destroy, inputs stored without the feature", &inputsWithoutFeature, nil, ""},
		{"another change, inputs stored without the feature", &inputsWithoutFeature, updatePlan(inputsWithoutFeature, func(m *cloudconnectV2GcpConnectionResourceModel) {
			m.Timeouts = gcpConnectionTestTimeouts(types.StringValue("30m"))
		}), testGcpFinOpsWithout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
			if tt.state != nil {
				state = gcpConnectionModelState(t, *tt.state)
			}
			plan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
			if tt.plan != nil {
				plan = *tt.plan
			}
			req := resource.ModifyPlanRequest{State: state, Plan: plan}
			resp := &resource.ModifyPlanResponse{Plan: req.Plan}
			(&cloudconnectV2GcpConnectionResource{}).ModifyPlan(ctx, req, resp)
			assertCCV2Diagnostic(t, resp.Diagnostics, tt.want, path.Root("feature_inputs").AtName("bigquery_finops"))
		})
	}
}

// A feature_inputs block has to set bigquery_finops: it is the only input.
func TestCloudconnectV2GcpConnectionSchema_FeatureInputsRequiresBigQueryFinOps(t *testing.T) {
	ctx := t.Context()
	s := gcpConnectionTestSchema(t)
	featureInputs, ok := s.Attributes["feature_inputs"].(schema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("feature_inputs is %T", s.Attributes["feature_inputs"])
	}
	empty := resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueMust(
		resource_cloudconnect_v2_gcp_connection.FeatureInputsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{"bigquery_finops": resource_cloudconnect_v2_gcp_connection.NewBigqueryFinopsValueNull()},
	)

	tests := []struct {
		name       string
		value      resource_cloudconnect_v2_gcp_connection.FeatureInputsValue
		wantErrors int
	}{
		{"feature_inputs = {}", empty, 1},
		{"bigquery_finops set", gcpFeatureInputsValue(t, "EU"), 0},
		{"feature_inputs omitted", resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueNull(), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := tfsdk.Config{Schema: s, Raw: onboardingTestRaw(t, s, map[string]tftypes.Value{
				"feature_inputs": tfValue(t, tt.value),
			})}
			object, diags := tt.value.ToObjectValue(ctx)
			if diags.HasError() {
				t.Fatalf("object: %v", diags)
			}
			resp := &validator.ObjectResponse{}
			for _, v := range featureInputs.Validators {
				v.ValidateObject(ctx, validator.ObjectRequest{
					Path:           path.Root("feature_inputs"),
					PathExpression: path.MatchRoot("feature_inputs"),
					Config:         config,
					ConfigValue:    object,
				}, resp)
			}
			if got := resp.Diagnostics.ErrorsCount(); got != tt.wantErrors {
				t.Errorf("errors = %d (%v), want %d", got, resp.Diagnostics, tt.wantErrors)
			}
		})
	}
}

func TestCloudconnectV2GcpConnectionDelete_RefreshesStaleEtag(t *testing.T) {
	var deleteQueries, deleteEtags []string
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			jsonResponse(http.StatusOK, testGcpConnectionJSON)(w)
			return
		}
		deleteQueries = append(deleteQueries, r.URL.RawQuery)
		deleteEtags = append(deleteEtags, r.Header.Get("If-Match"))
		if len(deleteEtags) == 1 {
			writeCCV2Response(w, http.StatusPreconditionFailed, "application/problem+json", testCCV2Problem(http.StatusPreconditionFailed, "precondition_failed", false))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}
	s := gcpConnectionTestSchema(t)
	state := tfsdk.State{Schema: s, Raw: onboardingTestRaw(t, s, map[string]tftypes.Value{
		"id":   tftypes.NewValue(tftypes.String, "google-cloud-100000000000000000001"),
		"etag": tftypes.NewValue(tftypes.String, `"1.stale"`),
	})}
	resp := &resource.DeleteResponse{State: state}
	r.Delete(t.Context(), resource.DeleteRequest{State: state}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if want := []string{`"1.stale"`, `"2.b7c2d9e0"`}; strings.Join(deleteEtags, " ") != strings.Join(want, " ") {
		t.Errorf("If-Match = %v, want %v", deleteEtags, want)
	}
	for _, query := range deleteQueries {
		if query != "cleanupScope=doit_only" {
			t.Errorf("query = %q, want cleanupScope=doit_only", query)
		}
	}
}

func gcpConnectionTestState(t *testing.T, etag string) tfsdk.State {
	t.Helper()
	s := gcpConnectionTestSchema(t)
	return tfsdk.State{Schema: s, Raw: onboardingTestRaw(t, s, map[string]tftypes.Value{
		"id":   tftypes.NewValue(tftypes.String, "google-cloud-100000000000000000001"),
		"etag": tftypes.NewValue(tftypes.String, etag),
	})}
}

func TestCloudconnectV2GcpConnectionCreate_SuggestsImportWhenTheConnectionExists(t *testing.T) {
	server, recorder := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodPost: {problemResponse(http.StatusConflict, problemCodeConnectionExists, false)},
	})

	r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}
	plan := gcpConnectionTestPlan(t, []string{"core"}, resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueNull())
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema, Raw: tftypes.NewValue(plan.Raw.Type(), nil)}}

	r.Create(t.Context(), resource.CreateRequest{Plan: plan}, resp)

	errs := resp.Diagnostics.Errors()
	if len(errs) != 1 || !strings.Contains(errs[0].Detail(), "terraform import <resource address> google-cloud-100000000000000000001") {
		t.Fatalf("errors = %v, want one error with the import command", errs)
	}
	if got := len(recorder.requestKeys(http.MethodPost)); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
}

func TestCloudconnectV2GcpConnectionUpdate_RetriesABusyConnectionWithTheSameEtag(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var ifMatch []string
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ifMatch = append(ifMatch, r.Header.Get("If-Match"))
			if len(ifMatch) == 1 {
				writeCCV2Response(w, http.StatusConflict, "application/problem+json", testCCV2Problem(http.StatusConflict, problemCodeConnectionBusy, true))
				return
			}
			jsonResponse(http.StatusOK, testGcpConnectionJSON)(w)
		}))

		r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}
		plan := gcpConnectionTestPlan(t, []string{"core", "bigquery-finops"}, gcpFeatureInputsValue(t, "EU"))
		state := gcpConnectionTestState(t, `"1.current"`)
		resp := &resource.UpdateResponse{State: state}

		r.Update(t.Context(), resource.UpdateRequest{Plan: plan, State: state}, resp)

		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected errors: %v", resp.Diagnostics)
		}
		if want := []string{`"1.current"`, `"1.current"`}; strings.Join(ifMatch, " ") != strings.Join(want, " ") {
			t.Errorf("If-Match = %v, want %v", ifMatch, want)
		}
	})
}

func TestCloudconnectV2GcpConnectionDelete_Canceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	state := gcpConnectionTestState(t, `"1.current"`)
	resp := &resource.DeleteResponse{State: state}
	r := &cloudconnectV2GcpConnectionResource{}
	r.Delete(ctx, resource.DeleteRequest{State: state}, resp)

	errs := resp.Diagnostics.Errors()
	const want = "Could not disconnect GCP Cloud Connect connection google-cloud-100000000000000000001: context canceled"
	if len(errs) != 1 || errs[0].Detail() != want {
		t.Fatalf("errors = %v, want one error with detail %q", errs, want)
	}
}

func TestCloudconnectV2GcpConnectionDelete_RetriesABusyConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, recorder := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
			http.MethodDelete: {
				problemResponse(http.StatusConflict, problemCodeConnectionBusy, true),
				jsonResponse(http.StatusNoContent, ""),
			},
		})

		r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}
		state := gcpConnectionTestState(t, `"1.current"`)
		resp := &resource.DeleteResponse{State: state}

		start := time.Now()
		r.Delete(t.Context(), resource.DeleteRequest{State: state}, resp)

		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected errors: %v", resp.Diagnostics)
		}
		assertDistinctKeys(t, recorder.requestKeys(http.MethodDelete), 2)
		if elapsed := time.Since(start); elapsed != problemRetryInterval {
			t.Errorf("elapsed = %v, want %v", elapsed, problemRetryInterval)
		}
	})
}

// A connection that is gone when its ETag is looked up counts as deleted.
func TestCloudconnectV2GcpConnectionDelete_ConnectionAlreadyGone(t *testing.T) {
	tests := []struct {
		name        string
		stateEtag   tftypes.Value
		wantDeletes int
	}{
		{name: "no ETag in state", stateEtag: tftypes.NewValue(tftypes.String, nil), wantDeletes: 0},
		{name: "removed after a stale ETag", stateEtag: tftypes.NewValue(tftypes.String, `"1.stale"`), wantDeletes: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, recorder := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
				http.MethodGet:    {problemResponse(http.StatusNotFound, "not_found", false)},
				http.MethodDelete: {problemResponse(http.StatusPreconditionFailed, "precondition_failed", false)},
			})

			r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}
			s := gcpConnectionTestSchema(t)
			state := tfsdk.State{Schema: s, Raw: onboardingTestRaw(t, s, map[string]tftypes.Value{
				"id":   tftypes.NewValue(tftypes.String, "google-cloud-100000000000000000001"),
				"etag": tt.stateEtag,
			})}
			resp := &resource.DeleteResponse{State: state}

			r.Delete(t.Context(), resource.DeleteRequest{State: state}, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected errors: %v", resp.Diagnostics)
			}
			if got := len(recorder.requestKeys(http.MethodDelete)); got != tt.wantDeletes {
				t.Errorf("DELETE requests = %d, want %d", got, tt.wantDeletes)
			}
		})
	}
}

// An update that changes neither feature_ids nor feature_inputs writes nothing.
func TestCloudconnectV2GcpConnectionUpdate_TimeoutsOnly(t *testing.T) {
	stored := gcpConnectionStoredModel(t, testGcpConnectionJSON)
	currentEtag := stored.Etag.ValueString()

	tests := []struct {
		name        string
		status      int
		body        string
		wantSummary []string
	}{
		{"unchanged connection", http.StatusOK, testGcpConnectionJSON, nil},
		{"changed outside terraform", http.StatusOK, strings.Replace(testGcpConnectionJSON, `"etag":"\"2.b7c2d9e0\""`, `"etag":"\"3.c\""`, 1),
			[]string{"Error: GCP Cloud Connect Connection Changed Outside Terraform"}},
		{"deleted outside terraform", http.StatusNotFound, testCCV2Problem(http.StatusNotFound, "not_found", false),
			[]string{"Error: GCP Cloud Connect Connection Not Found"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			rec := &testRequestRecorder{}
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rec.record(r)
				contentType := "application/json"
				if tt.status != http.StatusOK {
					contentType = "application/problem+json"
				}
				writeCCV2Response(w, tt.status, contentType, tt.body)
			}))
			r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}

			plan := stored
			plan.Timeouts = gcpConnectionTestTimeouts(types.StringValue("30m"))
			// ModifyPlan marks the volatile attributes unknown on an update.
			plan.Etag = types.StringUnknown()
			plan.Revision = types.StringUnknown()

			resp := &resource.UpdateResponse{State: gcpConnectionModelState(t, stored)}
			r.Update(ctx, resource.UpdateRequest{
				Plan:  gcpConnectionModelPlan(t, plan),
				State: gcpConnectionModelState(t, stored),
			}, resp)

			if got := summaries(resp.Diagnostics); strings.Join(got, "|") != strings.Join(tt.wantSummary, "|") {
				t.Fatalf("diagnostics = %v, want %v", got, tt.wantSummary)
			}
			if requests := rec.all(); len(requests) != 1 || requests[0].method != http.MethodGet {
				t.Fatalf("requests = %+v, want one GET and no PATCH", requests)
			}
			if tt.wantSummary != nil {
				return
			}
			var saved cloudconnectV2GcpConnectionResourceModel
			if diags := resp.State.Get(ctx, &saved); diags.HasError() {
				t.Fatalf("state: %v", diags)
			}
			if !saved.Timeouts.Equal(plan.Timeouts) || saved.Etag.ValueString() != currentEtag || saved.Revision.IsUnknown() ||
				!saved.FeatureIds.Equal(stored.FeatureIds) || !saved.FeatureInputs.Equal(stored.FeatureInputs) {
				t.Errorf("state timeouts=%v etag=%v revision=%v feature_ids=%v feature_inputs=%v, want the planned timeouts, the stored features and the volatile values resolved",
					saved.Timeouts, saved.Etag, saved.Revision, saved.FeatureIds, saved.FeatureInputs)
			}
		})
	}
}

// A change of feature_inputs alone is written.
func TestCloudconnectV2GcpConnectionUpdate_FeatureInputsOnly(t *testing.T) {
	tests := []struct {
		name     string
		inputs   resource_cloudconnect_v2_gcp_connection.FeatureInputsValue
		wantBody string
	}{
		{"another location", gcpFeatureInputsValue(t, "US"), `{"featureIds":["bigquery-finops","core"],"featureInputs":{"bigqueryFinops":{"location":"US"}}}`},
		{"inputs removed", resource_cloudconnect_v2_gcp_connection.NewFeatureInputsValueNull(), `{"featureIds":["bigquery-finops","core"],"featureInputs":null}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &testRequestRecorder{}
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rec.record(r)
				writeCCV2Response(w, http.StatusOK, "application/json", testGcpConnectionJSON)
			}))
			r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}

			stored := gcpConnectionStoredModel(t, testGcpConnectionJSON)
			plan := stored
			plan.FeatureInputs = tt.inputs
			plan.Etag = types.StringUnknown()

			resp := &resource.UpdateResponse{State: gcpConnectionModelState(t, stored)}
			r.Update(t.Context(), resource.UpdateRequest{
				Plan:  gcpConnectionModelPlan(t, plan),
				State: gcpConnectionModelState(t, stored),
			}, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics = %v", summaries(resp.Diagnostics))
			}
			requests := rec.all()
			if len(requests) != 1 || requests[0].method != http.MethodPatch {
				t.Fatalf("requests = %+v, want one PATCH", requests)
			}
			var got, want map[string]any
			if err := json.Unmarshal([]byte(requests[0].body), &got); err != nil {
				t.Fatalf("body %q: %v", requests[0].body, err)
			}
			if err := json.Unmarshal([]byte(tt.wantBody), &want); err != nil {
				t.Fatal(err)
			}
			if ids, ok := got["featureIds"].([]any); ok {
				slices.SortFunc(ids, func(a, b any) int { return strings.Compare(a.(string), b.(string)) })
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("body = %s, want %s", requests[0].body, tt.wantBody)
			}
		})
	}
}

// A connection that is deleted between the refresh and the PATCH is reported
// as gone, with what to do next.
func TestCloudconnectV2GcpConnectionUpdate_NotFound(t *testing.T) {
	rec := &testRequestRecorder{}
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		writeCCV2Response(w, http.StatusNotFound, "application/problem+json", testCCV2Problem(http.StatusNotFound, "not_found", false))
	}))
	r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}

	stored := gcpConnectionStoredModel(t, testGcpConnectionCoreOnlyJSON)
	plan := stored
	plan.FeatureIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("core"), types.StringValue("quotas")})
	plan.Etag = types.StringUnknown()

	resp := &resource.UpdateResponse{State: gcpConnectionModelState(t, stored)}
	r.Update(t.Context(), resource.UpdateRequest{
		Plan:  gcpConnectionModelPlan(t, plan),
		State: gcpConnectionModelState(t, stored),
	}, resp)

	errs := resp.Diagnostics.Errors()
	if len(errs) != 1 || errs[0].Summary() != "GCP Cloud Connect Connection Not Found" ||
		!strings.Contains(errs[0].Detail(), "Run terraform plan or apply again to create it.") {
		t.Fatalf("errors = %v, want one not-found error that says what to do", errs)
	}
	if requests := rec.all(); len(requests) != 1 || requests[0].method != http.MethodPatch {
		t.Errorf("requests = %+v, want one PATCH", requests)
	}
}

// A connection that reads back without an ETag is not deleted with an empty If-Match.
func TestCloudconnectV2GcpConnectionDelete_NoEtag(t *testing.T) {
	for name, etag := range map[string]string{"etag missing": `"revision":"2",`, "etag empty": `"etag":"","revision":"2",`} {
		t.Run(name, func(t *testing.T) {
			rec := &testRequestRecorder{}
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rec.record(r)
				writeCCV2Response(w, http.StatusOK, "application/json",
					strings.Replace(testGcpConnectionJSON, `"etag":"\"2.b7c2d9e0\"","revision":"2",`, etag, 1))
			}))
			r := &cloudconnectV2GcpConnectionResource{client: newTestV2Client(t, server)}
			s := gcpConnectionTestSchema(t)
			state := tfsdk.State{Schema: s, Raw: onboardingTestRaw(t, s, map[string]tftypes.Value{
				"id":   tftypes.NewValue(tftypes.String, "google-cloud-100000000000000000001"),
				"etag": tftypes.NewValue(tftypes.String, nil),
			})}
			resp := &resource.DeleteResponse{State: state}

			r.Delete(t.Context(), resource.DeleteRequest{State: state}, resp)

			errs := resp.Diagnostics.Errors()
			if len(errs) != 1 || !strings.Contains(errs[0].Detail(), "Received no ETag") {
				t.Fatalf("errors = %v, want one no-ETag error", errs)
			}
			if requests := rec.all(); len(requests) != 1 || requests[0].method != http.MethodGet {
				t.Errorf("requests = %+v, want one GET and no DELETE", requests)
			}
		})
	}
}
