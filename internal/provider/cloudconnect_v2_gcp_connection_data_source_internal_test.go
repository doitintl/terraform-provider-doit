package provider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_connection"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const testCCV2GcpConnectionsPath = "/onboarding/v2/cloud-connect/gcp/connections"

// testCCV2GcpFullJSON is a connection with every optional field and every
// nested object set, so a conversion that drops or mistypes one shows.
const testCCV2GcpFullJSON = `{
  "id": "google-cloud-107678493379958534672", "etag": "\"3.b\"", "revision": "3",
  "scopeKind": "gcp_organization", "organizationId": "604768222286", "projectId": null, "datasetId": null,
  "serviceAccount": {"email": "doit-cmp@sa-project.iam.gserviceaccount.com", "uniqueId": "107678493379958534672", "projectId": "sa-project"},
  "roleId": "doit_cmp_role", "bindingId": "binding_gcp_organization_full",
  "featureIds": ["bigquery-finops", "core"],
  "featureInputs": {"bigqueryFinops": {"location": "EU"}},
  "catalogVersion": "sha256-full", "registeredVia": "console", "clientUserAgent": "terraform-provider-doit/1.0",
  "registration": {"status": "registered", "registrationTime": "2026-12-01T10:00:00Z"},
  "baselineChecks": {"status": "partial", "checkTime": "2026-12-01T10:00:05Z"},
  "featureVerification": {"status": "partial", "observationTime": "2026-12-02T08:00:00Z",
    "checkedRevision": "3", "catalogVersion": "sha256-verified",
    "checks": [{"bindingId": "binding_gcp_organization_full", "featureId": "bigquery-finops", "status": "failed",
      "errorCode": "missing_permissions", "missingPermissions": ["logging.sinks.create", "bigquery.datasets.create"],
      "observationTime": "2026-12-02T08:00:01Z"}]},
  "followUps": [{"bindingId": "binding_gcp_organization_full", "featureId": "bigquery-finops",
    "kind": "enable_feature_consumers", "status": "failed",
    "lastError": {"code": "access_denied", "message": "Permission denied", "operation": "CreateSink"}}],
  "health": {"status": "partial", "workloadIdentityFederation": "healthy", "vpcServiceControls": "critical",
    "features": [{"featureId": "core", "status": "healthy"}, {"featureId": "bigquery-finops", "status": "critical"}]}
}`

// testCCV2GcpLegacyJSON is a project connection set up before the v2 API: no
// registeredVia, catalog version, client user agent, inputs, health, checks or
// follow-ups, and a baseline check without time.
const testCCV2GcpLegacyJSON = `{
  "id": "google-cloud-101699002648164440701", "etag": "\"0.a\"", "revision": "0",
  "scopeKind": "gcp_project", "organizationId": null, "projectId": "my-project", "datasetId": null,
  "serviceAccount": {"email": "doit-cmp@my-project.iam.gserviceaccount.com", "uniqueId": "101699002648164440701", "projectId": "my-project"},
  "bindingId": "binding_gcp_project_legacy",
  "featureIds": ["core"], "featureInputs": null, "catalogVersion": null, "clientUserAgent": null,
  "registration": {"status": "registered"},
  "baselineChecks": {"status": "passed"}, "featureVerification": {"status": "not_checked"}
}`

func TestCloudconnectV2GcpConnectionDataSourceRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		id   string
		// want maps attribute paths to the expected string ("<null>" for null).
		want map[string]string
		// wantNull lists object attributes that must be null.
		wantNull []path.Path
		// wantEmpty lists list attributes that must be [] (not null).
		wantEmpty []path.Path
	}{
		{
			name: "every field set",
			body: testCCV2GcpFullJSON,
			id:   "google-cloud-107678493379958534672",
			want: map[string]string{
				"id":                         "google-cloud-107678493379958534672",
				"etag":                       `"3.b"`,
				"revision":                   "3",
				"scope_kind":                 "gcp_organization",
				"organization_id":            "604768222286",
				"project_id":                 "<null>",
				"dataset_id":                 "<null>",
				"service_account.email":      "doit-cmp@sa-project.iam.gserviceaccount.com",
				"service_account.unique_id":  "107678493379958534672",
				"service_account.project_id": "sa-project",
				"role_id":                    "doit_cmp_role",
				"binding_id":                 "binding_gcp_organization_full",
				"feature_inputs.bigquery_finops.location": "EU",
				"registered_via":                        "console",
				"client_user_agent":                     "terraform-provider-doit/1.0",
				"catalog_version":                       "sha256-full",
				"registration.status":                   "registered",
				"registration.registration_time":        "2026-12-01T10:00:00Z",
				"baseline_checks.status":                "partial",
				"baseline_checks.check_time":            "2026-12-01T10:00:05Z",
				"feature_verification.status":           "partial",
				"feature_verification.observation_time": "2026-12-02T08:00:00Z",
				"feature_verification.checked_revision": "3",
				"feature_verification.catalog_version":  "sha256-verified",
				"health.status":                         "partial",
				"health.workload_identity_federation":   "healthy",
				"health.vpc_service_controls":           "critical",
			},
		},
		{
			name: "connection set up before the v2 API",
			body: testCCV2GcpLegacyJSON,
			id:   "google-cloud-101699002648164440701",
			want: map[string]string{
				"id":                                    "google-cloud-101699002648164440701",
				"scope_kind":                            "gcp_project",
				"organization_id":                       "<null>",
				"project_id":                            "my-project",
				"role_id":                               "<null>",
				"registered_via":                        "<null>",
				"catalog_version":                       "<null>",
				"client_user_agent":                     "<null>",
				"registration.registration_time":        "<null>",
				"baseline_checks.status":                "passed",
				"baseline_checks.check_time":            "<null>",
				"feature_verification.status":           "not_checked",
				"feature_verification.checked_revision": "<null>",
			},
			wantNull:  []path.Path{path.Root("feature_inputs"), path.Root("health")},
			wantEmpty: []path.Path{path.Root("follow_ups"), path.Root("feature_verification").AtName("checks")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, http.StatusOK, "application/json", tt.body)
			state, diags := readTestCCV2DataSource(t, NewCloudconnectV2GcpConnectionDataSource(), server,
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
			for _, p := range tt.wantNull {
				if v := stateRawAt(t, state, p); !v.IsNull() {
					t.Errorf("%s = %v, want null", p, v)
				}
			}
			for _, p := range tt.wantEmpty {
				v := stateRawAt(t, state, p)
				var elems []tftypes.Value
				if v.IsNull() || !v.IsKnown() || v.As(&elems) != nil || len(elems) != 0 {
					t.Errorf("%s = %v, want []", p, v)
				}
			}
		})
	}
}

// TestCloudconnectV2GcpConnectionDataSourceReadNestedLists checks the elements
// of the nested lists and the set, which the path checks above cannot reach.
func TestCloudconnectV2GcpConnectionDataSourceReadNestedLists(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server, _ := testCCV2JSONServer(t, http.StatusOK, "application/json", testCCV2GcpFullJSON)
	state, diags := readTestCCV2DataSource(t, NewCloudconnectV2GcpConnectionDataSource(), server,
		map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "google-cloud-107678493379958534672")})
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}

	var data cloudconnectV2GcpConnectionDataSourceModel
	if d := state.Get(ctx, &data); d.HasError() {
		t.Fatalf("state: %v", d)
	}

	wantFeatures := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("bigquery-finops"), types.StringValue("core")})
	if !data.FeatureIds.Equal(wantFeatures) {
		t.Errorf("feature_ids = %v, want %v", data.FeatureIds, wantFeatures)
	}

	checks := data.FeatureVerification.Checks.Elements()
	if len(checks) != 1 {
		t.Fatalf("feature_verification.checks has %d elements, want 1", len(checks))
	}
	check, ok := checks[0].(datasource_cloudconnect_v2_gcp_connection.ChecksValue)
	if !ok {
		t.Fatalf("check is %T", checks[0])
	}
	wantMissing := types.ListValueMust(types.StringType, []attr.Value{
		types.StringValue("logging.sinks.create"), types.StringValue("bigquery.datasets.create"),
	})
	if !check.MissingPermissions.Equal(wantMissing) || check.ErrorCode.ValueString() != "missing_permissions" ||
		check.FeatureId.ValueString() != "bigquery-finops" || check.BindingId.ValueString() != "binding_gcp_organization_full" ||
		check.Status.ValueString() != "failed" || check.ObservationTime.ValueString() != "2026-12-02T08:00:01Z" {
		t.Errorf("check = %v", check)
	}

	followUps := data.FollowUps.Elements()
	if len(followUps) != 1 {
		t.Fatalf("follow_ups has %d elements, want 1", len(followUps))
	}
	followUp, ok := followUps[0].(datasource_cloudconnect_v2_gcp_connection.FollowUpsValue)
	if !ok {
		t.Fatalf("follow-up is %T", followUps[0])
	}
	if followUp.Kind.ValueString() != "enable_feature_consumers" || followUp.Status.ValueString() != "failed" ||
		followUp.FeatureId.ValueString() != "bigquery-finops" || followUp.LastError.Code.ValueString() != "access_denied" ||
		followUp.LastError.Message.ValueString() != "Permission denied" || followUp.LastError.Operation.ValueString() != "CreateSink" {
		t.Errorf("follow-up = %v", followUp)
	}

	healthFeatures := data.Health.Features.Elements()
	if len(healthFeatures) != 2 {
		t.Fatalf("health.features has %d elements, want 2", len(healthFeatures))
	}
	for i, want := range [][2]string{{"core", "healthy"}, {"bigquery-finops", "critical"}} {
		feature, ok := healthFeatures[i].(datasource_cloudconnect_v2_gcp_connection.FeaturesValue)
		if !ok {
			t.Fatalf("health feature is %T", healthFeatures[i])
		}
		if feature.FeatureId.ValueString() != want[0] || feature.Status.ValueString() != want[1] {
			t.Errorf("health.features[%d] = %v, want %s %s", i, feature, want[0], want[1])
		}
	}
}

func TestCloudconnectV2GcpConnectionDataSourceReadErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		status      int
		contentType string
		body        string
		wantSummary string
		wantDetail  []string
	}{
		{
			// The body as the API sends it (probed 2026-12-11).
			name:        "unknown id",
			status:      http.StatusNotFound,
			contentType: "application/problem+json",
			body:        `{"type": "https://developer.doit.com/errors/not_found", "title": "The requested resource does not exist or is not visible to the caller", "status": 404, "code": "not_found", "retryable": false, "detail": "The connection does not exist for this tenant."}`,
			wantSummary: "Cloud Connect GCP Connection Not Found",
			wantDetail: []string{
				`"missing-id"`, "status: 404", "The connection does not exist for this tenant.",
				"google-cloud-<unique_id>", `filter = "scopeKind:gcp_project|projectId:<project_id>"`,
			},
		},
		{
			// The retry client returns a 403 as an error, not as a response.
			name:        "refused",
			status:      http.StatusForbidden,
			contentType: "application/problem+json",
			body:        testCCV2Problem(http.StatusForbidden, "forbidden", false),
			wantSummary: "Error Reading Cloud Connect GCP Connection",
			wantDetail:  []string{"missing-id", "403", "forbidden"},
		},
		{
			// The generated client parses only a JSON body into JSON200.
			name:        "200 without a JSON body",
			status:      http.StatusOK,
			contentType: "text/plain",
			body:        "ok",
			wantSummary: "Error Reading Cloud Connect GCP Connection",
			wantDetail:  []string{"missing-id", "status: 200", "body: ok"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, tt.status, tt.contentType, tt.body)
			_, diags := readTestCCV2DataSource(t, NewCloudconnectV2GcpConnectionDataSource(), server,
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

// TestCloudconnectV2GcpConnectionDataSourceUnknownConfig: with unknown
// configuration the read makes no request, marks everything it would take from
// the API unknown and keeps id as configured.
func TestCloudconnectV2GcpConnectionDataSourceUnknownConfig(t *testing.T) {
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
				"id":       tftypes.NewValue(tftypes.String, "google-cloud-107678493379958534672"),
				"timeouts": tftypes.NewValue(timeoutsType, tftypes.UnknownValue),
			},
			wantID: "google-cloud-107678493379958534672",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, requests := testCCV2JSONServer(t, http.StatusOK, "application/json", testCCV2GcpFullJSON)
			state, diags := readTestCCV2DataSource(t, NewCloudconnectV2GcpConnectionDataSource(), server, tt.config)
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
