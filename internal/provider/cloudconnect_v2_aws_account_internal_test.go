package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_aws_account"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	testCCV2AccountID = "123456789012"
	testCCV2RoleArn   = "arn:aws:iam::123456789012:role/doit"
	testCCV2ID        = "amazon-web-services-AROAEXAMPLE"
)

func testCloudconnectV2AwsSchema(t *testing.T) schema.Schema {
	t.Helper()
	ctx := t.Context()
	resp := &resource.SchemaResponse{}
	(&cloudconnectV2AwsAccountResource{}).Schema(ctx, resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", resp.Diagnostics)
	}
	return resp.Schema
}

// testCloudconnectV2AwsModel returns a model with the Required attributes set
// (feature_ids = ["core"]) and every other attribute null.
func testCloudconnectV2AwsModel(ctx context.Context) cloudconnectV2AwsAccountResourceModel {
	var m cloudconnectV2AwsAccountResourceModel
	m.AccountId = types.StringValue(testCCV2AccountID)
	m.RoleArn = types.StringValue(testCCV2RoleArn)
	m.FeatureIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("core")})
	m.FeatureInputs = resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull()
	m.BaselineChecks = resource_cloudconnect_v2_aws_account.NewBaselineChecksValueNull()
	m.FeatureVerification = resource_cloudconnect_v2_aws_account.NewFeatureVerificationValueNull()
	m.Health = resource_cloudconnect_v2_aws_account.NewHealthValueNull()
	m.Registration = resource_cloudconnect_v2_aws_account.NewRegistrationValueNull()
	m.FollowUps = types.ListNull(testCCV2FollowUpType(ctx))
	for _, s := range []*types.String{&m.BindingId, &m.CatalogVersion, &m.ClientUserAgent, &m.DeploymentTargetId,
		&m.Etag, &m.Id, &m.RegisteredVia, &m.Revision, &m.RoleId, &m.StackName} {
		*s = types.StringNull()
	}
	m.Timeouts = timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{
		"create": types.StringType, "read": types.StringType, "update": types.StringType, "delete": types.StringType,
	})}
	return m
}

func testCCV2FollowUpType(ctx context.Context) resource_cloudconnect_v2_aws_account.FollowUpsType {
	return resource_cloudconnect_v2_aws_account.FollowUpsType{
		AttrTypes: resource_cloudconnect_v2_aws_account.FollowUpsValue{}.AttributeTypes(ctx),
	}
}

// testCloudconnectV2AwsCreatePlan is the plan of a create: every attribute the
// configuration does not set, and that no plan modifier sets, is unknown.
func testCloudconnectV2AwsCreatePlan(ctx context.Context) cloudconnectV2AwsAccountResourceModel {
	m := testCloudconnectV2AwsModel(ctx)
	m.BaselineChecks = resource_cloudconnect_v2_aws_account.NewBaselineChecksValueUnknown()
	m.FeatureVerification = resource_cloudconnect_v2_aws_account.NewFeatureVerificationValueUnknown()
	m.Health = resource_cloudconnect_v2_aws_account.NewHealthValueUnknown()
	m.Registration = resource_cloudconnect_v2_aws_account.NewRegistrationValueUnknown()
	m.FollowUps = types.ListUnknown(testCCV2FollowUpType(ctx))
	for _, s := range []*types.String{&m.BindingId, &m.CatalogVersion, &m.ClientUserAgent, &m.DeploymentTargetId,
		&m.Etag, &m.Id, &m.RegisteredVia, &m.Revision, &m.RoleId, &m.StackName} {
		*s = types.StringUnknown()
	}
	return m
}

// testCCV2AccountJSON is an API response for the connection.
func testCCV2AccountJSON(etag, featureIDs, featureInputs, followUps string) string {
	return `{
  "id": "` + testCCV2ID + `", "etag": ` + jsonString(etag) + `, "revision": "1",
  "accountId": "` + testCCV2AccountID + `", "roleArn": "` + testCCV2RoleArn + `",
  "roleId": "AROAEXAMPLE", "bindingId": "binding_aws_account_` + testCCV2AccountID + `",
  "featureIds": ` + featureIDs + `, "featureInputs": ` + featureInputs + `,
  "catalogVersion": "sha256-abc", "registeredVia": "api", "clientUserAgent": "test",
  "registration": {"status": "registered", "registrationTime": "2026-12-09T07:01:16.758382Z"},
  "baselineChecks": {"status": "passed", "checkTime": "2026-12-09T07:01:16Z"},
  "featureVerification": {"status": "not_checked", "observationTime": null, "checkedRevision": null, "catalogVersion": null,
    "checks": [{"bindingId": "b", "featureId": "core", "status": "not_checked", "observationTime": null}]},
  "followUps": ` + followUps + `,
  "health": {"status": "not_configured", "features": []}, "stackName": null, "deploymentTargetId": null
}`
}

// testCCV2Problem is a Problem Details body with code.
func testCCV2Problem(status int, code string, retryable bool) string {
	r := "false"
	if retryable {
		r = "true"
	}
	return `{"type": "about:blank", "title": "Refused", "status": ` + strconv.Itoa(status) + `,
	  "code": "` + code + `", "retryable": ` + r + `, "details": [{"issue": "refused"}]}`
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// testCCV2Server records the requests a test server receives.
type testCCV2Server struct {
	mu       sync.Mutex
	requests []testCCV2Request
}

type testCCV2Request struct {
	method, path, query, body string
	header                    http.Header
}

func (s *testCCV2Server) record(r *http.Request) testCCV2Request {
	body, _ := io.ReadAll(r.Body)
	req := testCCV2Request{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: string(body), header: r.Header.Clone()}
	s.mu.Lock()
	s.requests = append(s.requests, req)
	s.mu.Unlock()
	return req
}

func (s *testCCV2Server) all() []testCCV2Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]testCCV2Request(nil), s.requests...)
}

func writeCCV2Response(w http.ResponseWriter, status int, contentType, body string) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// newTestCCV2Resource returns the resource with a v2 client that reaches server
// through the provider's retry client.
func newTestCCV2Resource(t *testing.T, server *httptest.Server) *cloudconnectV2AwsAccountResource {
	t.Helper()
	httpClient := server.Client() // starts the server and sets server.URL
	clients, err := newAPIClientsWithHTTPClient(server.URL, "token", "", "test", "dev", httpClient)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	return &cloudconnectV2AwsAccountResource{client: clients.v2}
}

func testCCV2Plan(t *testing.T, m cloudconnectV2AwsAccountResourceModel) tfsdk.Plan {
	t.Helper()
	ctx := t.Context()
	s := testCloudconnectV2AwsSchema(t)
	p := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := p.Set(ctx, &m); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}
	return p
}

func testCCV2State(t *testing.T, m cloudconnectV2AwsAccountResourceModel) tfsdk.State {
	t.Helper()
	ctx := t.Context()
	s := testCloudconnectV2AwsSchema(t)
	st := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := st.Set(ctx, &m); diags.HasError() {
		t.Fatalf("state: %v", diags)
	}
	return st
}

func testCCV2EmptyState(t *testing.T) tfsdk.State {
	t.Helper()
	ctx := t.Context()
	s := testCloudconnectV2AwsSchema(t)
	return tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
}

// testCCV2StoredModel is the state of a connection with feature_ids ["core"].
func testCCV2StoredModel(t *testing.T, etag string) cloudconnectV2AwsAccountResourceModel {
	t.Helper()
	ctx := t.Context()
	var apiResp modelsv2.AwsCloudConnectAccount
	if err := json.Unmarshal([]byte(testCCV2AccountJSON(etag, `["core"]`, "null", "[]")), &apiResp); err != nil {
		t.Fatal(err)
	}
	m := testCloudconnectV2AwsModel(ctx)
	if diags := mapCloudconnectV2AwsAccountToModel(ctx, &apiResp, &m); diags.HasError() {
		t.Fatalf("map: %v", diags)
	}
	return m
}

func summaries(diags diag.Diagnostics) []string {
	var out []string
	for _, d := range diags {
		out = append(out, d.Severity().String()+": "+d.Summary())
	}
	return out
}

func TestCloudconnectV2AwsAccountSchema_CreateOnlyAttributesRequireReplace(t *testing.T) {
	ctx := t.Context()
	s := testCloudconnectV2AwsSchema(t)
	want := stringplanmodifier.RequiresReplace().Description(ctx)
	for _, name := range []string{"account_id", "role_arn"} {
		attr, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s is %T", name, s.Attributes[name])
		}
		found := false
		for _, m := range attr.PlanModifiers {
			if m.Description(ctx) == want {
				found = true
			}
		}
		if !found {
			t.Errorf("%s has no RequiresReplace modifier", name)
		}
	}
}

// catalog_version is read-only (CMP-57943): the API does not store the
// catalogVersion a request sends.
// role_id and registration can change without a new revision (an IAM role
// stack updated at the same ARN), so they are volatile, not stable: no
// UseStateForUnknown, and ModifyPlan marks them unknown on updates.
func TestCloudconnectV2AwsAccountSchema_RoleIDAndRegistrationAreVolatile(t *testing.T) {
	ctx := t.Context()
	s := testCloudconnectV2AwsSchema(t)
	usfu := stringplanmodifier.UseStateForUnknown().Description(ctx)
	if attr, ok := s.Attributes["role_id"].(schema.StringAttribute); !ok || len(attr.PlanModifiers) != 0 {
		t.Errorf("role_id plan modifiers = %v, want none (UseStateForUnknown is %q)", attr.PlanModifiers, usfu)
	}
	if attr, ok := s.Attributes["registration"].(schema.SingleNestedAttribute); !ok || len(attr.PlanModifiers) != 0 {
		t.Errorf("registration plan modifiers = %v, want none", attr.PlanModifiers)
	}
}

func TestCloudconnectV2AwsAccountSchema_CatalogVersionIsReadOnly(t *testing.T) {
	attr, ok := testCloudconnectV2AwsSchema(t).Attributes["catalog_version"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("catalog_version is %T", testCloudconnectV2AwsSchema(t).Attributes["catalog_version"])
	}
	if attr.Optional || attr.Required || !attr.Computed {
		t.Errorf("catalog_version: Optional=%v Required=%v Computed=%v, want Computed only", attr.Optional, attr.Required, attr.Computed)
	}
}

func TestCloudconnectV2AwsAccountToCreateRequest(t *testing.T) {
	ctx := t.Context()

	tests := []struct {
		name   string
		modify func(*cloudconnectV2AwsAccountResourceModel)
		want   string
	}{
		{
			name:   "no inputs, catalog version unknown",
			modify: func(m *cloudconnectV2AwsAccountResourceModel) { m.CatalogVersion = types.StringUnknown() },
			want:   `{"accountId":"123456789012","featureIds":["core"],"roleArn":"arn:aws:iam::123456789012:role/doit"}`,
		},
		{
			name: "empty inputs block",
			modify: func(m *cloudconnectV2AwsAccountResourceModel) {
				m.FeatureInputs = testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull())
			},
			want: `{"accountId":"123456789012","featureIds":["core"],"roleArn":"arn:aws:iam::123456789012:role/doit"}`,
		},
		{
			name: "real-time data inputs; a known catalog version is not sent",
			modify: func(m *cloudconnectV2AwsAccountResourceModel) {
				m.FeatureIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("real-time-data")})
				m.FeatureInputs = testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "bucket", "eu-west-1"))
				m.CatalogVersion = types.StringValue("sha256-abc")
			},
			want: `{"accountId":"123456789012","featureIds":["real-time-data"],` +
				`"featureInputs":{"realTimeData":{"bucketName":"bucket","bucketRegion":"eu-west-1"}},"roleArn":"arn:aws:iam::123456789012:role/doit"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := testCloudconnectV2AwsModel(ctx)
			tt.modify(&m)
			req, diags := m.toCreateRequest(ctx)
			if diags.HasError() {
				t.Fatalf("diagnostics: %v", diags)
			}
			assertJSONEqual(t, req, tt.want)
		})
	}
}

func TestCloudconnectV2AwsAccountToUpdateRequest(t *testing.T) {
	ctx := t.Context()

	rtdA := testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "bucket-a", "us-east-1"))
	rtdB := testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "bucket-b", "us-east-1"))
	empty := testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull())
	null := resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull()
	unknown := resource_cloudconnect_v2_aws_account.NewFeatureInputsValueUnknown()

	tests := []struct {
		name        string
		state, plan resource_cloudconnect_v2_aws_account.FeatureInputsValue
		want        string
	}{
		{"inputs unchanged", rtdA, rtdA, `{"featureIds":["core"]}`},
		{"inputs unchanged, both null", null, null, `{"featureIds":["core"]}`},
		{"inputs unknown", rtdA, unknown, `{"featureIds":["core"]}`},
		{"inputs removed", rtdA, null, `{"featureIds":["core"],"featureInputs":null}`},
		{"real_time_data removed, block kept", rtdA, empty, `{"featureIds":["core"],"featureInputs":{"realTimeData":null}}`},
		{"inputs added", null, rtdA,
			`{"featureIds":["core"],"featureInputs":{"realTimeData":{"bucketName":"bucket-a","bucketRegion":"us-east-1"}}}`},
		{"inputs changed", rtdA, rtdB,
			`{"featureIds":["core"],"featureInputs":{"realTimeData":{"bucketName":"bucket-b","bucketRegion":"us-east-1"}}}`},
	}

	// catalog_version is read-only: a known value is never sent, so it cannot
	// turn into the API's freshness check.
	t.Run("catalog version known", func(t *testing.T) {
		state := testCloudconnectV2AwsModel(ctx)
		state.CatalogVersion = types.StringValue("sha256-old")
		plan := state
		plan.CatalogVersion = types.StringValue("sha256-new")
		req, diags := plan.toUpdateRequest(ctx, &state)
		if diags.HasError() {
			t.Fatalf("diagnostics: %v", diags)
		}
		assertJSONEqual(t, req, `{"featureIds":["core"]}`)
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := testCloudconnectV2AwsModel(ctx)
			state.FeatureInputs = tt.state
			plan := testCloudconnectV2AwsModel(ctx)
			plan.FeatureInputs = tt.plan
			req, diags := plan.toUpdateRequest(ctx, &state)
			if diags.HasError() {
				t.Fatalf("diagnostics: %v", diags)
			}
			assertJSONEqual(t, req, tt.want)
		})
	}
}

func TestMapCloudconnectV2AwsAccountToModel(t *testing.T) {
	ctx := t.Context()

	t.Run("legacy record without region, registeredVia and lists", func(t *testing.T) {
		body := `{"id": "x", "etag": "\"1.a\"", "revision": "1", "accountId": "123456789012", "roleArn": "arn",
		  "featureIds": ["core", "real-time-data"],
		  "featureInputs": {"realTimeData": {"bucketName": "legacy-bucket"}},
		  "catalogVersion": null, "registration": {"status": "registered"},
		  "baselineChecks": {"status": "not_checked"}, "featureVerification": {"status": "not_checked"}}`
		var apiResp modelsv2.AwsCloudConnectAccount
		if err := json.Unmarshal([]byte(body), &apiResp); err != nil {
			t.Fatal(err)
		}
		m := testCloudconnectV2AwsModel(ctx)
		if diags := mapCloudconnectV2AwsAccountToModel(ctx, &apiResp, &m); diags.HasError() {
			t.Fatalf("diagnostics: %v", diags)
		}

		wantInputs := testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueMust(
			resource_cloudconnect_v2_aws_account.RealTimeDataValue{}.AttributeTypes(ctx),
			map[string]attr.Value{"bucket_name": types.StringValue("legacy-bucket"), "bucket_region": types.StringNull()}))
		if !m.FeatureInputs.Equal(wantInputs) {
			t.Errorf("feature_inputs = %v, want %v", m.FeatureInputs, wantInputs)
		}
		if !m.RegisteredVia.IsNull() || !m.CatalogVersion.IsNull() {
			t.Errorf("registered_via = %v, catalog_version = %v, want null", m.RegisteredVia, m.CatalogVersion)
		}
		wantFollowUps := types.ListValueMust(testCCV2FollowUpType(ctx), []attr.Value{})
		if !m.FollowUps.Equal(wantFollowUps) {
			t.Errorf("follow_ups = %v, want []", m.FollowUps)
		}
		wantChecks := types.ListValueMust(resource_cloudconnect_v2_aws_account.ChecksType{
			AttrTypes: resource_cloudconnect_v2_aws_account.ChecksValue{}.AttributeTypes(ctx),
		}, []attr.Value{})
		if !m.FeatureVerification.Checks.Equal(wantChecks) {
			t.Errorf("feature_verification.checks = %v, want []", m.FeatureVerification.Checks)
		}
		if !m.Health.IsNull() {
			t.Errorf("health = %v, want null", m.Health)
		}
	})

	t.Run("no feature inputs", func(t *testing.T) {
		var apiResp modelsv2.AwsCloudConnectAccount
		if err := json.Unmarshal([]byte(testCCV2AccountJSON(`"1.a"`, `["core"]`, "null", "[]")), &apiResp); err != nil {
			t.Fatal(err)
		}
		m := testCloudconnectV2AwsModel(ctx)
		m.FeatureInputs = testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "old", "us-east-1"))
		if diags := mapCloudconnectV2AwsAccountToModel(ctx, &apiResp, &m); diags.HasError() {
			t.Fatalf("diagnostics: %v", diags)
		}
		if !m.FeatureInputs.Equal(resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull()) {
			t.Errorf("feature_inputs = %v, want null", m.FeatureInputs)
		}
		if got := m.Registration.RegistrationTime.ValueString(); got != "2026-12-09T07:01:16.758382Z" {
			t.Errorf("registration_time = %q", got)
		}
	})
}

func TestOverlayCloudconnectV2AwsFeatureInputs(t *testing.T) {
	ctx := t.Context()
	stored := testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "api", "us-east-1"))
	null := resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull()

	tests := []struct {
		name           string
		plan, resolved resource_cloudconnect_v2_aws_account.FeatureInputsValue
		want           resource_cloudconnect_v2_aws_account.FeatureInputsValue
	}{
		{"unknown takes the response", resource_cloudconnect_v2_aws_account.NewFeatureInputsValueUnknown(), stored,
			testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "api", "us-east-1"))},
		{"null stays null", null, stored, resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull()},
		{"known stays", testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "plan", "eu-west-1")), stored,
			testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "plan", "eu-west-1"))},
		{"unknown real_time_data takes the response",
			testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueUnknown()), stored,
			testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "api", "us-east-1"))},
		{"unknown real_time_data, no inputs in the response",
			testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueUnknown()), null,
			testCloudconnectV2AwsFeatureInputs(ctx, resource_cloudconnect_v2_aws_account.NewRealTimeDataValueNull())},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, resolved := tt.plan, tt.resolved
			overlayCloudconnectV2AwsFeatureInputs(&resolved, &plan)
			if !plan.Equal(tt.want) {
				t.Errorf("plan = %v, want %v", plan, tt.want)
			}
		})
	}
}

func TestFailedCloudconnectV2AwsFollowUps(t *testing.T) {
	rtdNotification := `{"bindingId": "b", "featureId": "real-time-data", "kind": "bucket_notification", "status": "failed",
	  "lastError": {"code": "access_denied", "message": "denied"}}`
	rtdRemoval := `{"bindingId": "b", "featureId": "real-time-data", "kind": "remove_bucket_notification", "status": "failed",
	  "lastError": {"code": "access_denied", "message": "denied"}}`
	rtdSucceeded := `{"bindingId": "b", "featureId": "real-time-data", "kind": "delete_realtime_records", "status": "succeeded"}`
	otherFeature := `{"bindingId": "b", "featureId": "security-hub-insights", "kind": "enable_feature_consumers", "status": "failed"}`
	noFeature := `{"bindingId": "b", "kind": "register_binding", "status": "failed"}`

	parse := func(items ...string) *[]modelsv2.FollowUp {
		var out []modelsv2.FollowUp
		if err := json.Unmarshal([]byte("["+strings.Join(items, ",")+"]"), &out); err != nil {
			t.Fatal(err)
		}
		return &out
	}
	set := func(ids ...string) types.Set {
		values := make([]attr.Value, 0, len(ids))
		for _, id := range ids {
			values = append(values, types.StringValue(id))
		}
		return types.SetValueMust(types.StringType, values)
	}

	tests := []struct {
		name       string
		response   *[]modelsv2.FollowUp
		featureIDs []types.Set
		want       []string // kinds
	}{
		{"create: failed steps of selected features", parse(rtdNotification, rtdSucceeded),
			[]types.Set{set("core", "real-time-data")}, []string{"bucket_notification"}},
		// The same failed entry as in state: the backend reran the step for
		// the still selected feature, so it is reported again.
		{"update, feature still selected", parse(rtdNotification),
			[]types.Set{set("core", "quotas", "real-time-data"), set("core", "real-time-data")}, []string{"bucket_notification"}},
		{"update deselects the feature: its removal steps", parse(rtdNotification, rtdRemoval),
			[]types.Set{set("core"), set("core", "real-time-data")}, []string{"bucket_notification", "remove_bucket_notification"}},
		{"feature deselected by an earlier write", parse(rtdRemoval, otherFeature),
			[]types.Set{set("core", "quotas"), set("core")}, nil},
		{"step without a feature", parse(noFeature), []types.Set{set("core")}, []string{"register_binding"}},
		{"unknown feature ids touch nothing", parse(rtdNotification), []types.Set{types.SetUnknown(types.StringType)}, nil},
		{"nothing failed", parse(rtdSucceeded), []types.Set{set("real-time-data")}, nil},
		{"no follow-ups", nil, []types.Set{set("real-time-data")}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var kinds []string
			for _, f := range failedCloudconnectV2AwsFollowUps(tt.response, tt.featureIDs...) {
				kinds = append(kinds, f.Kind)
			}
			if strings.Join(kinds, ",") != strings.Join(tt.want, ",") {
				t.Errorf("failed follow-ups = %v, want %v", kinds, tt.want)
			}
		})
	}
}

// TestCloudconnectV2AwsAccountUpdate_RepeatedFollowUpFailureWarns: a step
// that failed before and fails again on this update (same feature, kind and
// error code, so the entry equals the one in state) is reported, and the
// connection is saved.
func TestCloudconnectV2AwsAccountUpdate_RepeatedFollowUpFailureWarns(t *testing.T) {
	ctx := t.Context()
	failed := `[{"bindingId": "b", "featureId": "real-time-data", "kind": "bucket_notification", "status": "failed",
	  "lastError": {"code": "access_denied", "message": "PutBucketNotificationConfiguration was denied"}}]`
	inputs := `{"realTimeData": {"bucketName": "bucket", "bucketRegion": "us-east-1"}}`
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeCCV2Response(w, http.StatusOK, "application/json",
			testCCV2AccountJSON(`"3.a"`, `["core","quotas","real-time-data"]`, inputs, failed))
	}))
	r := newTestCCV2Resource(t, server)

	var stored modelsv2.AwsCloudConnectAccount
	if err := json.Unmarshal([]byte(testCCV2AccountJSON(`"2.a"`, `["core","real-time-data"]`, inputs, failed)), &stored); err != nil {
		t.Fatal(err)
	}
	state := testCloudconnectV2AwsModel(ctx)
	if diags := mapCloudconnectV2AwsAccountToModel(ctx, &stored, &state); diags.HasError() {
		t.Fatalf("map: %v", diags)
	}
	plan := state
	plan.FeatureIds = types.SetValueMust(types.StringType, []attr.Value{
		types.StringValue("core"), types.StringValue("quotas"), types.StringValue("real-time-data"),
	})
	plan.Etag = types.StringUnknown()
	plan.Revision = types.StringUnknown()
	plan.FollowUps = types.ListUnknown(testCCV2FollowUpType(ctx))
	config := testCloudconnectV2AwsModel(ctx)
	config.FeatureIds = plan.FeatureIds
	config.FeatureInputs = plan.FeatureInputs

	resp := &resource.UpdateResponse{State: testCCV2State(t, state)}
	r.Update(ctx, resource.UpdateRequest{
		Config: testCloudconnectV2AwsConfig(t, config),
		Plan:   testCCV2Plan(t, plan),
		State:  testCCV2State(t, state),
	}, resp)

	if got := summaries(resp.Diagnostics); len(got) != 1 || got[0] != "Warning: Cloud Connect Follow-Up Step Failed" {
		t.Fatalf("diagnostics = %v, want one follow-up warning", got)
	}
	var saved cloudconnectV2AwsAccountResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &saved)...)
	if saved.Etag.ValueString() != `"3.a"` {
		t.Errorf("state etag = %v, want the updated connection saved", saved.Etag)
	}
}

// TestCloudconnectV2AwsAccountCreate_RetriesRetryableRefusals: a retryable
// gate refusal (an IAM role that has not propagated yet) and a busy connection
// are retried with a new Idempotency-Key after problemRetryInterval; other
// refusals are not.
func TestCloudconnectV2AwsAccountCreate_RetriesRetryableRefusals(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		code         string
		retryable    bool
		wantRequests int
		wantElapsed  time.Duration
		wantError    bool
	}{
		{"gate, retryable", http.StatusUnprocessableEntity, "onboarding.registration_gate_failed", true, 2, problemRetryInterval, false},
		{"gate, not retryable", http.StatusUnprocessableEntity, "onboarding.registration_gate_failed", false, 1, 0, true},
		// Another create of the same account still holds its placeholder.
		{"connection busy", http.StatusConflict, "onboarding.connection_busy", true, 2, problemRetryInterval, false},
		{"connection exists is final", http.StatusConflict, "onboarding.connection_exists", false, 1, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				rec := &testCCV2Server{}
				server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					rec.record(r)
					if r.Method == http.MethodGet {
						// The import hint of connection_exists lists the account.
						writeCCV2Response(w, http.StatusOK, "application/json", `{"items": [], "rowCount": 0}`)
						return
					}
					if len(rec.all()) == 1 {
						writeCCV2Response(w, tt.status, "application/problem+json", testCCV2Problem(tt.status, tt.code, tt.retryable))
						return
					}
					writeCCV2Response(w, http.StatusCreated, "application/json", testCCV2AccountJSON(`"1.a"`, `["core"]`, "null", "[]"))
				}))
				r := newTestCCV2Resource(t, server)

				resp := &resource.CreateResponse{State: testCCV2EmptyState(t)}
				start := time.Now()
				r.Create(ctx, resource.CreateRequest{Plan: testCCV2Plan(t, testCloudconnectV2AwsCreatePlan(ctx))}, resp)
				elapsed := time.Since(start)

				if resp.Diagnostics.HasError() != tt.wantError {
					t.Fatalf("diagnostics = %v, want error %v", resp.Diagnostics, tt.wantError)
				}
				var requests []testCCV2Request
				for _, req := range rec.all() {
					if req.method == http.MethodPost {
						requests = append(requests, req)
					}
				}
				if len(requests) != tt.wantRequests {
					t.Fatalf("requests = %d, want %d", len(requests), tt.wantRequests)
				}
				if elapsed != tt.wantElapsed {
					t.Errorf("elapsed = %v, want %v", elapsed, tt.wantElapsed)
				}
				keys := map[string]bool{}
				for _, req := range requests {
					key := req.header.Get("Idempotency-Key")
					if key == "" || keys[key] {
						t.Errorf("Idempotency-Key %q is empty or reused", key)
					}
					keys[key] = true
				}
				if tt.wantError {
					if !strings.Contains(resp.Diagnostics[0].Detail(), tt.code) {
						t.Errorf("detail = %q, want the problem code", resp.Diagnostics[0].Detail())
					}
					return
				}
				var state cloudconnectV2AwsAccountResourceModel
				resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
				if state.Id.ValueString() != testCCV2ID || state.Etag.ValueString() != `"1.a"` {
					t.Errorf("state id = %v, etag = %v", state.Id, state.Etag)
				}
			})
		})
	}
}

// TestCloudconnectV2AwsAccount_RetriesConnectionBusy: while a follow-up step
// of an earlier write is still running, PATCH and DELETE are refused with a
// retryable 409 onboarding.connection_busy that does not change the
// revision. Both are retried with the same If-Match and a new key.
func TestCloudconnectV2AwsAccount_RetriesConnectionBusy(t *testing.T) {
	busy := testCCV2Problem(http.StatusConflict, "onboarding.connection_busy", true)

	tests := []struct {
		name   string
		method string
		run    func(t *testing.T, ctx context.Context, r *cloudconnectV2AwsAccountResource) diag.Diagnostics
	}{
		{"update", http.MethodPatch, func(t *testing.T, ctx context.Context, r *cloudconnectV2AwsAccountResource) diag.Diagnostics {
			stored := testCCV2StoredModel(t, `"1.a"`)
			plan := stored
			plan.FeatureIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("core"), types.StringValue("quotas")})
			plan.Etag = types.StringUnknown()
			config := testCloudconnectV2AwsModel(ctx)
			config.FeatureIds = plan.FeatureIds
			resp := &resource.UpdateResponse{State: testCCV2State(t, stored)}
			r.Update(ctx, resource.UpdateRequest{
				Config: testCloudconnectV2AwsConfig(t, config),
				Plan:   testCCV2Plan(t, plan),
				State:  testCCV2State(t, stored),
			}, resp)
			return resp.Diagnostics
		}},
		{"delete", http.MethodDelete, func(t *testing.T, ctx context.Context, r *cloudconnectV2AwsAccountResource) diag.Diagnostics {
			resp := &resource.DeleteResponse{}
			r.Delete(ctx, resource.DeleteRequest{State: testCCV2State(t, testCCV2StoredModel(t, `"1.a"`))}, resp)
			return resp.Diagnostics
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				rec := &testCCV2Server{}
				server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					rec.record(r)
					if len(rec.all()) == 1 {
						writeCCV2Response(w, http.StatusConflict, "application/problem+json", busy)
						return
					}
					if r.Method == http.MethodDelete {
						w.WriteHeader(http.StatusNoContent)
						return
					}
					writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AccountJSON(`"2.a"`, `["core","quotas"]`, "null", "[]"))
				}))
				r := newTestCCV2Resource(t, server)

				start := time.Now()
				diags := tt.run(t, ctx, r)
				elapsed := time.Since(start)

				if diags.HasError() {
					t.Fatalf("diagnostics: %v", diags)
				}
				requests := rec.all()
				if len(requests) != 2 {
					t.Fatalf("requests = %d, want 2", len(requests))
				}
				if elapsed != problemRetryInterval {
					t.Errorf("elapsed = %v, want %v", elapsed, problemRetryInterval)
				}
				for _, req := range requests {
					if req.method != tt.method {
						t.Errorf("method = %s, want %s", req.method, tt.method)
					}
					if got := req.header.Get("If-Match"); got != `"1.a"` {
						t.Errorf("If-Match = %q, want the stored etag on every attempt", got)
					}
				}
				if a, b := requests[0].header.Get("Idempotency-Key"), requests[1].header.Get("Idempotency-Key"); a == "" || a == b {
					t.Errorf("Idempotency-Keys %q, %q: want a new key per attempt", a, b)
				}
			})
		})
	}
}

func TestCloudconnectV2AwsAccountCreate_FailedFollowUpWarns(t *testing.T) {
	ctx := t.Context()
	followUps := `[{"bindingId": "b", "featureId": "real-time-data", "kind": "bucket_notification", "status": "failed",
	  "lastError": {"code": "access_denied", "message": "PutBucketNotificationConfiguration was denied"}},
	  {"bindingId": "b", "kind": "enable_feature_consumers", "status": "succeeded"}]`
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeCCV2Response(w, http.StatusCreated, "application/json", testCCV2AccountJSON(`"1.a"`, `["core","real-time-data"]`,
			`{"realTimeData": {"bucketName": "bucket", "bucketRegion": "us-east-1"}}`, followUps))
	}))
	r := newTestCCV2Resource(t, server)

	plan := testCloudconnectV2AwsCreatePlan(ctx)
	plan.FeatureIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("core"), types.StringValue("real-time-data")})
	plan.FeatureInputs = testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "bucket", "us-east-1"))
	resp := &resource.CreateResponse{State: testCCV2EmptyState(t)}
	r.Create(ctx, resource.CreateRequest{Plan: testCCV2Plan(t, plan)}, resp)

	if got := summaries(resp.Diagnostics); len(got) != 1 || got[0] != "Warning: Cloud Connect Follow-Up Step Failed" {
		t.Fatalf("diagnostics = %v, want one follow-up warning", got)
	}
	if detail := resp.Diagnostics[0].Detail(); !strings.Contains(detail, "bucket_notification") || !strings.Contains(detail, "access_denied") {
		t.Errorf("detail = %q", detail)
	}
	var state cloudconnectV2AwsAccountResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if state.Id.ValueString() != testCCV2ID {
		t.Errorf("state not saved: id = %v", state.Id)
	}
}

func TestCloudconnectV2AwsAccountCreate_ConnectionExistsHint(t *testing.T) {
	ctx := t.Context()
	rec := &testCCV2Server{}
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := rec.record(r)
		if req.method == http.MethodPost {
			writeCCV2Response(w, http.StatusConflict, "application/problem+json", `{"title": "A connection is already registered for this scope",
			  "status": 409, "code": "onboarding.connection_exists", "retryable": false}`)
			return
		}
		writeCCV2Response(w, http.StatusOK, "application/json",
			`{"items": [`+testCCV2AccountJSON(`"3.a"`, `["core"]`, "null", "[]")+`], "rowCount": 1}`)
	}))
	r := newTestCCV2Resource(t, server)

	resp := &resource.CreateResponse{State: testCCV2EmptyState(t)}
	r.Create(ctx, resource.CreateRequest{Plan: testCCV2Plan(t, testCloudconnectV2AwsCreatePlan(ctx))}, resp)

	if got := summaries(resp.Diagnostics); len(got) != 1 || got[0] != "Error: Error Creating Cloud Connect AWS Account" {
		t.Fatalf("diagnostics = %v", got)
	}
	if detail := resp.Diagnostics[0].Detail(); !strings.Contains(detail, "terraform import <resource address> "+testCCV2ID) {
		t.Errorf("detail = %q, want an import hint with the id", detail)
	}
	requests := rec.all()
	if len(requests) != 2 || requests[1].method != http.MethodGet || requests[1].query != "filter=accountId%3A"+testCCV2AccountID {
		t.Errorf("requests = %+v, want the create and a list filtered by account id", requests)
	}
}

// TestCloudconnectV2AwsAccountUpdate covers the PATCH: If-Match from state,
// merge-patch body, and a stale ETag reported without a retry.
func TestCloudconnectV2AwsAccountUpdate(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		wantSummary []string
	}{
		{"updated", http.StatusOK, nil},
		{"stale etag", http.StatusPreconditionFailed, []string{"Error: Cloud Connect AWS Account Changed Outside Terraform"}},
		{"deleted outside terraform", http.StatusNotFound, []string{"Error: Cloud Connect AWS Account Not Found"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			rec := &testCCV2Server{}
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rec.record(r)
				if tt.status != http.StatusOK {
					writeCCV2Response(w, tt.status, "application/problem+json", `{"title": "x", "status": 412, "code": "precondition_failed", "retryable": false}`)
					return
				}
				writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AccountJSON(`"2.a"`, `["core","quotas"]`, "null", "[]"))
			}))
			r := newTestCCV2Resource(t, server)

			stored := testCCV2StoredModel(t, `"1.a"`)
			stored.FeatureInputs = testCloudconnectV2AwsFeatureInputs(ctx, testCloudconnectV2AwsRealTimeData(ctx, "bucket", "us-east-1"))
			plan := stored
			plan.FeatureIds = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("core"), types.StringValue("quotas")})
			plan.FeatureInputs = resource_cloudconnect_v2_aws_account.NewFeatureInputsValueNull()
			plan.Etag = types.StringUnknown()
			plan.Revision = types.StringUnknown()

			// The configuration omits feature_inputs.
			config := testCloudconnectV2AwsModel(ctx)
			config.FeatureIds = plan.FeatureIds

			resp := &resource.UpdateResponse{State: testCCV2State(t, stored)}
			r.Update(ctx, resource.UpdateRequest{
				Config: testCloudconnectV2AwsConfig(t, config),
				Plan:   testCCV2Plan(t, plan),
				State:  testCCV2State(t, stored),
			}, resp)

			if got := summaries(resp.Diagnostics); strings.Join(got, "|") != strings.Join(tt.wantSummary, "|") {
				t.Fatalf("diagnostics = %v, want %v", got, tt.wantSummary)
			}
			requests := rec.all()
			if len(requests) != 1 {
				t.Fatalf("requests = %d, want 1 (no retry)", len(requests))
			}
			req := requests[0]
			if req.method != http.MethodPatch || req.path != "/onboarding/v2/cloud-connect/aws/accounts/"+testCCV2ID {
				t.Errorf("request = %s %s", req.method, req.path)
			}
			if got := req.header.Get("If-Match"); got != `"1.a"` {
				t.Errorf("If-Match = %q, want the stored etag", got)
			}
			if got := req.header.Get("Content-Type"); got != "application/merge-patch+json" {
				t.Errorf("Content-Type = %q", got)
			}
			if req.header.Get("Idempotency-Key") == "" {
				t.Error("no Idempotency-Key")
			}
			var body, want any
			_ = json.Unmarshal([]byte(req.body), &body)
			_ = json.Unmarshal([]byte(`{"featureIds":["core","quotas"],"featureInputs":null}`), &want)
			gotNorm, _ := json.Marshal(body)
			wantNorm, _ := json.Marshal(want)
			if string(gotNorm) != string(wantNorm) {
				t.Errorf("body = %s, want %s", gotNorm, wantNorm)
			}
			if tt.status != http.StatusOK {
				return
			}
			var state cloudconnectV2AwsAccountResourceModel
			resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
			if state.Etag.ValueString() != `"2.a"` || !state.FeatureInputs.IsNull() {
				t.Errorf("state etag = %v, feature_inputs = %v", state.Etag, state.FeatureInputs)
			}
		})
	}
}

func TestCloudconnectV2AwsAccountDelete(t *testing.T) {
	tests := []struct {
		name string
		// statuses answers the DELETE requests in order.
		statuses    []int
		wantDeletes int
		wantIfMatch []string
		wantSummary []string
	}{
		{"deleted", []int{http.StatusNoContent}, 1, []string{`"1.a"`}, nil},
		{"already gone", []int{http.StatusNotFound}, 1, []string{`"1.a"`}, nil},
		{"stale etag, retried once with the current one", []int{http.StatusPreconditionFailed, http.StatusNoContent}, 2,
			[]string{`"1.a"`, `"5.a"`}, nil},
		{"refused", []int{http.StatusForbidden}, 1, []string{`"1.a"`}, []string{"Error: Error Deleting Cloud Connect AWS Account"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			rec := &testCCV2Server{}
			var deletes int
			var mu sync.Mutex
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				req := rec.record(r)
				if req.method == http.MethodGet {
					writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AccountJSON(`"5.a"`, `["core"]`, "null", "[]"))
					return
				}
				mu.Lock()
				status := tt.statuses[deletes]
				deletes++
				mu.Unlock()
				if status == http.StatusNoContent {
					w.WriteHeader(status)
					return
				}
				writeCCV2Response(w, status, "application/problem+json", `{"title": "x", "status": 400, "code": "x", "retryable": false}`)
			}))
			r := newTestCCV2Resource(t, server)

			resp := &resource.DeleteResponse{}
			r.Delete(ctx, resource.DeleteRequest{State: testCCV2State(t, testCCV2StoredModel(t, `"1.a"`))}, resp)

			if got := summaries(resp.Diagnostics); strings.Join(got, "|") != strings.Join(tt.wantSummary, "|") {
				t.Fatalf("diagnostics = %v, want %v", got, tt.wantSummary)
			}
			var ifMatch []string
			keys := map[string]bool{}
			for _, req := range rec.all() {
				if req.method != http.MethodDelete {
					continue
				}
				ifMatch = append(ifMatch, req.header.Get("If-Match"))
				if req.query != "cleanupScope=doit_only" {
					t.Errorf("query = %q, want cleanupScope=doit_only", req.query)
				}
				key := req.header.Get("Idempotency-Key")
				if key == "" || keys[key] {
					t.Errorf("Idempotency-Key %q is empty or reused", key)
				}
				keys[key] = true
			}
			if strings.Join(ifMatch, ",") != strings.Join(tt.wantIfMatch, ",") {
				t.Errorf("If-Match = %v, want %v", ifMatch, tt.wantIfMatch)
			}
		})
	}
}

func TestCloudconnectV2AwsAccountRead_NotFoundRemovesResource(t *testing.T) {
	ctx := t.Context()
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeCCV2Response(w, http.StatusNotFound, "application/problem+json", `{"title": "not found", "status": 404, "code": "not_found"}`)
	}))
	r := newTestCCV2Resource(t, server)

	stored := testCCV2State(t, testCCV2StoredModel(t, `"1.a"`))
	resp := &resource.ReadResponse{State: stored}
	r.Read(ctx, resource.ReadRequest{State: stored}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("diagnostics: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("resource not removed from state")
	}
}
