package provider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_management_group"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_management_groups"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// testCCV2AzureFullJSON is a connection with every optional field and every
// nested object set, so a conversion that drops or mistypes one shows. The
// management group id has upper-case letters (the API sends lower case), so
// a data source that rewrites the API's spelling fails.
const testCCV2AzureFullJSON = `{
  "id": "microsoft-azure-22222222-2222-4222-8222-222222222222", "etag": "\"3.b\"", "revision": "3",
  "tenantId": "22222222-2222-4222-8222-222222222222", "managementGroupId": "MG-FinOps",
  "bindingId": "binding_azure_management_group_full",
  "featureIds": ["advisor", "composer"],
  "catalogVersion": "sha256-full", "registeredVia": "console", "clientUserAgent": "terraform-provider-doit/1.0",
  "registration": {"status": "registered", "registrationTime": "2026-12-01T10:00:00Z"},
  "baselineChecks": {"status": "partial", "checkTime": "2026-12-01T10:00:05Z"},
  "featureVerification": {"status": "partial", "observationTime": "2026-12-02T08:00:00Z",
    "checkedRevision": "3", "catalogVersion": "sha256-verified",
    "checks": [{"bindingId": "binding_azure_management_group_full", "featureId": "composer", "status": "failed",
      "errorCode": "missing_permissions",
      "missingPermissions": ["Microsoft.Resources/subscriptions/read", "Microsoft.Management/managementGroups/read"],
      "observationTime": "2026-12-02T08:00:01Z"}]},
  "followUps": [{"bindingId": "binding_azure_management_group_full", "featureId": "composer",
    "kind": "role_assignment", "status": "failed",
    "lastError": {"code": "access_denied", "message": "Access Denied", "operation": "ListRoleAssignments"}}]
}`

// testCCV2AzureLegacyJSON is a connection set up before the v2 API, as the
// CI tenant's record is: no registeredVia, catalog version or client user
// agent, a baseline check without time, and no checks or follow-ups.
const testCCV2AzureLegacyJSON = `{
  "id": "microsoft-azure-33333333-3333-4333-8333-333333333333", "etag": "\"0.a\"", "revision": "0",
  "tenantId": "33333333-3333-4333-8333-333333333333", "managementGroupId": "33333333-3333-4333-8333-333333333333",
  "bindingId": "binding_azure_management_group_legacy",
  "featureIds": ["advisor"], "catalogVersion": null, "clientUserAgent": null,
  "registration": {"status": "registered", "registrationTime": "2026-05-06T03:39:13.845204Z"},
  "baselineChecks": {"status": "passed"}, "featureVerification": {"status": "not_checked"}
}`

// TestCloudconnectV2AzureManagementGroupDataSourceSchemasMatchResource pins
// what the conversion relies on: the resource's generated schema, the
// singular data source's and the list's items have the same Terraform type.
// A spec change that gives one of them an attribute the others lack fails
// here.
func TestCloudconnectV2AzureManagementGroupDataSourceSchemasMatchResource(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	resourceType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
	for name, a := range cloudconnectV2AzureManagementGroupAttrTypes(ctx) {
		resourceType.AttributeTypes[name] = a.TerraformType(ctx)
	}
	for name, got := range map[string]tftypes.Type{
		"doit_cloudconnect_v2_azure_management_group":          cloudconnectV2AzureManagementGroupDataSourceObjectType(ctx).TerraformType(ctx),
		"doit_cloudconnect_v2_azure_management_groups (items)": datasource_cloudconnect_v2_azure_management_groups.ItemsValue{}.Type(ctx).TerraformType(ctx),
	} {
		if !got.Equal(resourceType) {
			t.Errorf("%s has type\n%s\nthe resource has\n%s", name, got, resourceType)
		}
	}
}

func TestCloudconnectV2AzureManagementGroupDataSourceRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		id   string
		// want maps attribute paths to the expected string ("<null>" for null).
		want map[string]string
		// wantEmpty lists list attributes that must be [] (not null).
		wantEmpty []path.Path
	}{
		{
			name: "every field set",
			body: testCCV2AzureFullJSON,
			id:   "microsoft-azure-22222222-2222-4222-8222-222222222222",
			want: map[string]string{
				"id":                                    "microsoft-azure-22222222-2222-4222-8222-222222222222",
				"etag":                                  `"3.b"`,
				"revision":                              "3",
				"tenant_id":                             "22222222-2222-4222-8222-222222222222",
				"management_group_id":                   "MG-FinOps",
				"binding_id":                            "binding_azure_management_group_full",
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
			},
		},
		{
			name: "connection set up before the v2 API",
			body: testCCV2AzureLegacyJSON,
			id:   "microsoft-azure-33333333-3333-4333-8333-333333333333",
			want: map[string]string{
				"id":                                    "microsoft-azure-33333333-3333-4333-8333-333333333333",
				"tenant_id":                             "33333333-3333-4333-8333-333333333333",
				"registered_via":                        "<null>",
				"catalog_version":                       "<null>",
				"client_user_agent":                     "<null>",
				"baseline_checks.status":                "passed",
				"baseline_checks.check_time":            "<null>",
				"feature_verification.status":           "not_checked",
				"feature_verification.checked_revision": "<null>",
			},
			wantEmpty: []path.Path{path.Root("follow_ups"), path.Root("feature_verification").AtName("checks")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, http.StatusOK, "application/json", tt.body)
			state, diags := readTestCCV2DataSource(t, NewCloudconnectV2AzureManagementGroupDataSource(), server,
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
		})
	}
}

// TestCloudconnectV2AzureManagementGroupDataSourceReadNestedLists checks the
// elements of the nested lists and the set, which the path checks above
// cannot reach.
func TestCloudconnectV2AzureManagementGroupDataSourceReadNestedLists(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server, _ := testCCV2JSONServer(t, http.StatusOK, "application/json", testCCV2AzureFullJSON)
	state, diags := readTestCCV2DataSource(t, NewCloudconnectV2AzureManagementGroupDataSource(), server,
		map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "microsoft-azure-22222222-2222-4222-8222-222222222222")})
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}

	var data cloudconnectV2AzureManagementGroupDataSourceModel
	if d := state.Get(ctx, &data); d.HasError() {
		t.Fatalf("state: %v", d)
	}

	wantFeatures := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("advisor"), types.StringValue("composer")})
	if !data.FeatureIds.Equal(wantFeatures) {
		t.Errorf("feature_ids = %v, want %v", data.FeatureIds, wantFeatures)
	}

	checks := data.FeatureVerification.Checks.Elements()
	if len(checks) != 1 {
		t.Fatalf("feature_verification.checks has %d elements, want 1", len(checks))
	}
	check, ok := checks[0].(datasource_cloudconnect_v2_azure_management_group.ChecksValue)
	if !ok {
		t.Fatalf("check is %T", checks[0])
	}
	wantMissing := types.ListValueMust(types.StringType, []attr.Value{
		types.StringValue("Microsoft.Resources/subscriptions/read"), types.StringValue("Microsoft.Management/managementGroups/read"),
	})
	if !check.MissingPermissions.Equal(wantMissing) || check.ErrorCode.ValueString() != "missing_permissions" ||
		check.FeatureId.ValueString() != "composer" || check.BindingId.ValueString() != "binding_azure_management_group_full" ||
		check.Status.ValueString() != "failed" || check.ObservationTime.ValueString() != "2026-12-02T08:00:01Z" {
		t.Errorf("check = %v", check)
	}

	followUps := data.FollowUps.Elements()
	if len(followUps) != 1 {
		t.Fatalf("follow_ups has %d elements, want 1", len(followUps))
	}
	followUp, ok := followUps[0].(datasource_cloudconnect_v2_azure_management_group.FollowUpsValue)
	if !ok {
		t.Fatalf("follow-up is %T", followUps[0])
	}
	if followUp.Kind.ValueString() != "role_assignment" || followUp.Status.ValueString() != "failed" ||
		followUp.FeatureId.ValueString() != "composer" || followUp.LastError.Code.ValueString() != "access_denied" ||
		followUp.LastError.Message.ValueString() != "Access Denied" || followUp.LastError.Operation.ValueString() != "ListRoleAssignments" {
		t.Errorf("follow-up = %v", followUp)
	}
}

func TestCloudconnectV2AzureManagementGroupDataSourceReadErrors(t *testing.T) {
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
			name:        "unknown id",
			status:      http.StatusNotFound,
			contentType: "application/problem+json",
			body:        `{"type": "https://developer.doit.com/errors/not_found", "title": "Not found", "status": 404, "code": "not_found", "detail": "The connection does not exist for this tenant."}`,
			wantSummary: "Cloud Connect Azure Management Group Not Found",
			wantDetail: []string{
				`"missing-id"`, "status: 404", "The connection does not exist for this tenant.",
				"The id is case-sensitive.", `filter = "tenantId:<tenant_id>"`,
			},
		},
		{
			// The retry client returns a 403 as an error, not as a response.
			name:        "refused",
			status:      http.StatusForbidden,
			contentType: "application/problem+json",
			body:        testCCV2Problem(http.StatusForbidden, "forbidden", false),
			wantSummary: "Error Reading Cloud Connect Azure Management Group",
			wantDetail:  []string{"missing-id", "403", "forbidden"},
		},
		{
			// The generated client parses only a JSON body into JSON200.
			name:        "200 without a JSON body",
			status:      http.StatusOK,
			contentType: "text/plain",
			body:        "ok",
			wantSummary: "Error Reading Cloud Connect Azure Management Group",
			wantDetail:  []string{"missing-id", "status: 200", "body: ok"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, tt.status, tt.contentType, tt.body)
			_, diags := readTestCCV2DataSource(t, NewCloudconnectV2AzureManagementGroupDataSource(), server,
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

// TestCloudconnectV2AzureManagementGroupDataSourceUnknownConfig: with unknown
// configuration the read makes no request, marks everything it would take
// from the API unknown and keeps id as configured.
func TestCloudconnectV2AzureManagementGroupDataSourceUnknownConfig(t *testing.T) {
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
				"id":       tftypes.NewValue(tftypes.String, "microsoft-azure-22222222-2222-4222-8222-222222222222"),
				"timeouts": tftypes.NewValue(timeoutsType, tftypes.UnknownValue),
			},
			wantID: "microsoft-azure-22222222-2222-4222-8222-222222222222",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, requests := testCCV2JSONServer(t, http.StatusOK, "application/json", testCCV2AzureFullJSON)
			state, diags := readTestCCV2DataSource(t, NewCloudconnectV2AzureManagementGroupDataSource(), server, tt.config)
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
