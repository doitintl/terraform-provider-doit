package provider

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_accounts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// testCCV2FullAccountJSON is a connection with every optional field and every
// nested object set, so a conversion that drops or mistypes one shows.
const testCCV2FullAccountJSON = `{
  "id": "amazon-web-services-AROAFULL", "etag": "\"3.b\"", "revision": "3",
  "accountId": "123456789012", "roleArn": "arn:aws:iam::123456789012:role/doit",
  "roleId": "AROAFULL", "bindingId": "binding_aws_account_123456789012",
  "featureIds": ["core", "real-time-data"],
  "featureInputs": {"realTimeData": {"bucketName": "trail-bucket", "bucketRegion": "eu-west-1"}},
  "catalogVersion": "sha256-full", "registeredVia": "console", "clientUserAgent": "terraform-provider-doit/1.0",
  "stackName": "doit-cloudconnect", "deploymentTargetId": "ou-abcd-12345678",
  "registration": {"status": "registered", "registrationTime": "2026-12-01T10:00:00Z"},
  "baselineChecks": {"status": "partial", "checkTime": "2026-12-01T10:00:05Z"},
  "featureVerification": {"status": "partial", "observationTime": "2026-12-02T08:00:00Z",
    "checkedRevision": "3", "catalogVersion": "sha256-verified",
    "checks": [{"bindingId": "binding_aws_account_123456789012", "featureId": "real-time-data", "status": "failed",
      "errorCode": "missing_permissions", "missingPermissions": ["s3:GetBucketNotification", "s3:PutBucketNotification"],
      "observationTime": "2026-12-02T08:00:01Z"}]},
  "followUps": [{"bindingId": "binding_aws_account_123456789012", "featureId": "real-time-data",
    "kind": "bucket_notification", "status": "failed",
    "lastError": {"code": "access_denied", "message": "Access Denied", "operation": "PutBucketNotificationConfiguration"}}],
  "health": {"status": "partial", "features": [{"featureId": "core", "hasRequiredPermissions": true},
    {"featureId": "real-time-data", "hasRequiredPermissions": false}]}
}`

// testCCV2LegacyAccountJSON is a connection set up before the v2 API, as the
// CI tenant's records are: no registeredVia, inputs, catalog version, lists
// or health.
const testCCV2LegacyAccountJSON = `{
  "id": "amazon-web-services-AROALEGACY", "etag": "\"1.a\"", "revision": "1",
  "accountId": "210987654321", "roleArn": "arn:aws:iam::210987654321:role/doit",
  "featureIds": ["core"], "featureInputs": null, "catalogVersion": null,
  "registration": {"status": "registered"},
  "baselineChecks": {"status": "not_checked"}, "featureVerification": {"status": "not_checked"}
}`

// readTestCCV2DataSource configures ds with a v2 client that reaches server
// through the provider's retry client and reads it with config on top of an
// all-null configuration.
func readTestCCV2DataSource(t *testing.T, ds datasource.DataSource, server *httptest.Server, config map[string]tftypes.Value) (tfsdk.State, diag.Diagnostics) {
	t.Helper()
	ctx := t.Context()
	httpClient := server.Client() // starts the server and sets server.URL
	clients, err := newAPIClientsWithHTTPClient(server.URL, "token", "", "test", "dev", httpClient)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	configurable, ok := ds.(datasource.DataSourceWithConfigure)
	if !ok {
		t.Fatal("data source does not implement Configure")
	}
	var configureResp datasource.ConfigureResponse
	configurable.Configure(ctx, datasource.ConfigureRequest{ProviderData: clients}, &configureResp)
	if configureResp.Diagnostics.HasError() {
		t.Fatal(configureResp.Diagnostics)
	}

	s := listDataSourceSchema(ctx, t, ds)
	objectType, ok := s.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatalf("schema type is %T", s.Type().TerraformType(ctx))
	}
	values := map[string]tftypes.Value{}
	for name, attrType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attrType, nil)
	}
	maps.Copy(values, config)
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(objectType, nil)}}
	ds.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: tftypes.NewValue(objectType, values)}}, &resp)
	return resp.State, resp.Diagnostics
}

// testCCV2JSONServer answers every request with status and body and counts
// the requests.
func testCCV2JSONServer(t *testing.T, status int, contentType, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		writeCCV2Response(w, status, contentType, body)
	}))
	return server, &requests
}

// stateString returns the string at p, or "<null>" / "<unknown>".
func stateString(t *testing.T, state tfsdk.State, p path.Path) string {
	t.Helper()
	var v types.String
	if diags := state.GetAttribute(t.Context(), p, &v); diags.HasError() {
		t.Fatalf("%s: %v", p, diags)
	}
	switch {
	case v.IsUnknown():
		return "<unknown>"
	case v.IsNull():
		return "<null>"
	}
	return v.ValueString()
}

// stateRawAt returns the Terraform value at p, an attribute path without
// list or set steps.
func stateRawAt(t *testing.T, state tfsdk.State, p path.Path) tftypes.Value {
	t.Helper()
	tfPath := tftypes.NewAttributePath()
	for _, step := range p.Steps() {
		name, ok := step.(path.PathStepAttributeName)
		if !ok {
			t.Fatalf("%s: only attribute names are supported", p)
		}
		tfPath = tfPath.WithAttributeName(string(name))
	}
	got, _, err := tftypes.WalkAttributePath(state.Raw, tfPath)
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	v, ok := got.(tftypes.Value)
	if !ok {
		t.Fatalf("%s is %T", p, got)
	}
	return v
}

// TestCloudconnectV2AwsAccountDataSourceSchemasMatchResource pins what the
// conversion relies on: the resource's generated schema, the singular data
// source's and the list's items have the same Terraform type. A spec change
// that gives one of them an attribute the others lack fails here.
func TestCloudconnectV2AwsAccountDataSourceSchemasMatchResource(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	resourceType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
	for name, a := range cloudconnectV2AwsAccountAttrTypes(ctx) {
		resourceType.AttributeTypes[name] = a.TerraformType(ctx)
	}
	for name, got := range map[string]tftypes.Type{
		"doit_cloudconnect_v2_aws_account":          cloudconnectV2AwsAccountDataSourceObjectType(ctx).TerraformType(ctx),
		"doit_cloudconnect_v2_aws_accounts (items)": datasource_cloudconnect_v2_aws_accounts.ItemsValue{}.Type(ctx).TerraformType(ctx),
	} {
		if !got.Equal(resourceType) {
			t.Errorf("%s has type\n%s\nthe resource has\n%s", name, got, resourceType)
		}
	}
}

func TestCloudconnectV2AwsAccountDataSourceRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		id   string
		// want maps attribute paths to the expected string ("<null>" for null).
		want map[string]string
		// wantEmpty lists list attributes that must be [] (not null).
		wantEmpty []path.Path
		// wantNull lists object attributes that must be null.
		wantNull []path.Path
	}{
		{
			name: "every field set",
			body: testCCV2FullAccountJSON,
			id:   "amazon-web-services-AROAFULL",
			want: map[string]string{
				"id":                   "amazon-web-services-AROAFULL",
				"etag":                 `"3.b"`,
				"account_id":           "123456789012",
				"role_id":              "AROAFULL",
				"registered_via":       "console",
				"stack_name":           "doit-cloudconnect",
				"deployment_target_id": "ou-abcd-12345678",
				"catalog_version":      "sha256-full",
				"feature_inputs.real_time_data.bucket_name":   "trail-bucket",
				"feature_inputs.real_time_data.bucket_region": "eu-west-1",
				"registration.registration_time":              "2026-12-01T10:00:00Z",
				"baseline_checks.status":                      "partial",
				"feature_verification.checked_revision":       "3",
				"feature_verification.catalog_version":        "sha256-verified",
			},
		},
		{
			name: "connection set up before the v2 API",
			body: testCCV2LegacyAccountJSON,
			id:   "amazon-web-services-AROALEGACY",
			want: map[string]string{
				"id":                             "amazon-web-services-AROALEGACY",
				"account_id":                     "210987654321",
				"registered_via":                 "<null>",
				"catalog_version":                "<null>",
				"role_id":                        "<null>",
				"stack_name":                     "<null>",
				"registration.registration_time": "<null>",
			},
			wantEmpty: []path.Path{path.Root("follow_ups"), path.Root("feature_verification").AtName("checks")},
			wantNull:  []path.Path{path.Root("feature_inputs"), path.Root("health")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, http.StatusOK, "application/json", tt.body)
			state, diags := readTestCCV2DataSource(t, NewCloudconnectV2AwsAccountDataSource(), server,
				map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, tt.id)})
			if diags.HasError() {
				t.Fatalf("read: %v", diags)
			}
			for p, want := range tt.want {
				steps := strings.Split(p, ".")
				attrPath := path.Root(steps[0])
				for _, step := range steps[1:] {
					attrPath = attrPath.AtName(step)
				}
				if got := stateString(t, state, attrPath); got != want {
					t.Errorf("%s = %q, want %q", p, got, want)
				}
			}
			for _, p := range tt.wantEmpty {
				v := stateRawAt(t, state, p)
				var elems []tftypes.Value
				if v.IsNull() || !v.IsKnown() || v.As(&elems) != nil || len(elems) != 0 {
					t.Errorf("%s = %v, want []", p, v)
				}
			}
			for _, p := range tt.wantNull {
				if v := stateRawAt(t, state, p); !v.IsNull() {
					t.Errorf("%s = %v, want null", p, v)
				}
			}
		})
	}
}

// TestCloudconnectV2AwsAccountDataSourceReadNestedLists checks the elements of
// the nested lists and the set, which the path checks above cannot reach.
func TestCloudconnectV2AwsAccountDataSourceReadNestedLists(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server, _ := testCCV2JSONServer(t, http.StatusOK, "application/json", testCCV2FullAccountJSON)
	state, diags := readTestCCV2DataSource(t, NewCloudconnectV2AwsAccountDataSource(), server,
		map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "amazon-web-services-AROAFULL")})
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}

	var data cloudconnectV2AwsAccountDataSourceModel
	if d := state.Get(ctx, &data); d.HasError() {
		t.Fatalf("state: %v", d)
	}

	wantFeatures := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("core"), types.StringValue("real-time-data")})
	if !data.FeatureIds.Equal(wantFeatures) {
		t.Errorf("feature_ids = %v, want %v", data.FeatureIds, wantFeatures)
	}

	checks := data.FeatureVerification.Checks.Elements()
	if len(checks) != 1 {
		t.Fatalf("feature_verification.checks has %d elements, want 1", len(checks))
	}
	check, ok := checks[0].(datasource_cloudconnect_v2_aws_account.ChecksValue)
	if !ok {
		t.Fatalf("check is %T", checks[0])
	}
	wantMissing := types.ListValueMust(types.StringType, []attr.Value{
		types.StringValue("s3:GetBucketNotification"), types.StringValue("s3:PutBucketNotification"),
	})
	if !check.MissingPermissions.Equal(wantMissing) || check.ErrorCode.ValueString() != "missing_permissions" ||
		check.Status.ValueString() != "failed" || check.ObservationTime.ValueString() != "2026-12-02T08:00:01Z" {
		t.Errorf("check = %v", check)
	}

	followUps := data.FollowUps.Elements()
	if len(followUps) != 1 {
		t.Fatalf("follow_ups has %d elements, want 1", len(followUps))
	}
	followUp, ok := followUps[0].(datasource_cloudconnect_v2_aws_account.FollowUpsValue)
	if !ok {
		t.Fatalf("follow-up is %T", followUps[0])
	}
	if followUp.Kind.ValueString() != "bucket_notification" || followUp.LastError.Code.ValueString() != "access_denied" ||
		followUp.LastError.Operation.ValueString() != "PutBucketNotificationConfiguration" {
		t.Errorf("follow-up = %v", followUp)
	}

	features := data.Health.Features.Elements()
	if len(features) != 2 {
		t.Fatalf("health.features has %d elements, want 2", len(features))
	}
	second, ok := features[1].(datasource_cloudconnect_v2_aws_account.FeaturesValue)
	if !ok {
		t.Fatalf("feature is %T", features[1])
	}
	if second.FeatureId.ValueString() != "real-time-data" || second.HasRequiredPermissions.ValueBool() {
		t.Errorf("health.features[1] = %v", second)
	}
	if data.Health.Status.ValueString() != "partial" {
		t.Errorf("health.status = %v", data.Health.Status)
	}
}

func TestCloudconnectV2AwsAccountDataSourceReadErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		status      int
		body        string
		wantSummary string
		wantDetail  []string
	}{
		{
			name:        "unknown id",
			status:      http.StatusNotFound,
			body:        `{"type": "https://developer.doit.com/errors/not_found", "title": "Not found", "status": 404, "code": "not_found", "detail": "The connection does not exist for this tenant."}`,
			wantSummary: "Cloud Connect AWS Account Not Found",
			wantDetail:  []string{`"missing-id"`, "status: 404", "The connection does not exist for this tenant.", `filter = "accountId:<account_id>"`},
		},
		{
			// The retry client returns a 403 as an error, not as a response.
			name:        "refused",
			status:      http.StatusForbidden,
			body:        testCCV2Problem(http.StatusForbidden, "forbidden", false),
			wantSummary: "Error Reading Cloud Connect AWS Account",
			wantDetail:  []string{"missing-id", "403", "forbidden"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, tt.status, "application/problem+json", tt.body)
			_, diags := readTestCCV2DataSource(t, NewCloudconnectV2AwsAccountDataSource(), server,
				map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "missing-id")})
			errs := diags.Errors()
			if len(errs) != 1 {
				t.Fatalf("diagnostics = %v, want one error", diags)
			}
			if errs[0].Summary() != tt.wantSummary {
				t.Errorf("summary = %q, want %q", errs[0].Summary(), tt.wantSummary)
			}
			for _, want := range tt.wantDetail {
				if !strings.Contains(errs[0].Detail(), want) {
					t.Errorf("detail does not contain %q:\n%s", want, errs[0].Detail())
				}
			}
		})
	}
}

// TestCloudconnectV2AwsAccountDataSourceUnknownConfig: with unknown
// configuration the read makes no request, marks everything it would take
// from the API unknown and keeps id as configured.
func TestCloudconnectV2AwsAccountDataSourceUnknownConfig(t *testing.T) {
	t.Parallel()

	timeoutsType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"read": tftypes.String}}
	tests := []struct {
		name   string
		config map[string]tftypes.Value
		wantID string
	}{
		{
			name:   "unknown id",
			config: map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, tftypes.UnknownValue)},
			wantID: "<unknown>",
		},
		{
			name: "known id, unknown timeouts",
			config: map[string]tftypes.Value{
				"id":       tftypes.NewValue(tftypes.String, "amazon-web-services-AROAFULL"),
				"timeouts": tftypes.NewValue(timeoutsType, tftypes.UnknownValue),
			},
			wantID: "amazon-web-services-AROAFULL",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, requests := testCCV2JSONServer(t, http.StatusOK, "application/json", testCCV2FullAccountJSON)
			state, diags := readTestCCV2DataSource(t, NewCloudconnectV2AwsAccountDataSource(), server, tt.config)
			if diags.HasError() {
				t.Fatalf("read: %v", diags)
			}
			if n := requests.Load(); n != 0 {
				t.Errorf("made %d requests, want none", n)
			}
			if got := stateString(t, state, path.Root("id")); got != tt.wantID {
				t.Errorf("id = %q, want %q", got, tt.wantID)
			}
			var attrs map[string]tftypes.Value
			if err := state.Raw.As(&attrs); err != nil {
				t.Fatal(err)
			}
			for name, v := range attrs {
				if name == "id" || name == "timeouts" {
					continue
				}
				if v.IsKnown() {
					t.Errorf("%s = %v, want unknown", name, v)
				}
			}
		})
	}
}
