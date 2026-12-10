package provider

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	awsds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"
	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_requirements"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const testCCV2AzureReqPath = "/onboarding/v2/cloud-connect/azure/requirements"

// testCCV2AzureReqDiscoveryResponse is a discovery response: only the
// required fields, the ids null, as `{}` returns them.
const testCCV2AzureReqDiscoveryResponse = `{
  "catalogVersion": "sha256-abc",
  "policyVersion": "2026-12-01",
  "tenantId": null,
  "managementGroupId": null,
  "preconditions": {"status": "satisfied", "findings": []},
  "identity": {"status": "resolved"},
  "features": [],
  "artifacts": [],
  "followUps": [],
  "roles": []
}`

// testCCV2AzureReqDiscoveryState is the state of
// testCCV2AzureReqDiscoveryResponse for an empty configuration: every list
// is [], every optional object and scalar null.
const testCCV2AzureReqDiscoveryState = `{
  "tenant_id": null,
  "management_group_id": null,
  "policy_version": "2026-12-01",
  "feature_ids": null,
  "timeouts": null,
  "catalog_version": "sha256-abc",
  "preconditions": {"status": "satisfied", "findings": []},
  "identity": {"status": "resolved", "kind": null, "role_name": null, "external_id": null, "trusted_principals": [],
    "application_id": null, "customer_binding": null, "service_account_email": null, "service_account_project_id": null,
    "service_account_id": null, "impersonation_principal": null, "impersonation_role": null, "findings": []},
  "features": [],
  "artifacts": [],
  "follow_ups": [],
  "roles": []
}`

// testCCV2AzureReqScopedResponse is modeled on a response for a tenant, a
// management group and two features.
const testCCV2AzureReqScopedResponse = `{
  "catalogVersion": "sha256-abc",
  "policyVersion": "2026-12-01",
  "tenantId": "11111111-1111-4111-8111-111111111111",
  "managementGroupId": "example-platform",
  "preconditions": {"status": "satisfied", "findings": [
    {"code": "precondition_note", "message": "Note", "field": "tenantId", "featureId": "advisor", "missingInputs": ["x"], "missingPermissions": ["y"]}
  ]},
  "identity": {"status": "resolved", "kind": "azure_service_principal", "applicationId": "00000000-0000-4000-8000-000000000001",
    "customerBinding": "doit-cloud-connect:abc"},
  "features": [
    {"id": "advisor", "status": "available", "requirementsSatisfied": true,
     "roles": [{"name": "Reader", "roleDefinitionId": "acdd72a7-3385-48ef-bd42-f606fba81ae7"}], "healthChecks": ["azure_role_assignments"]},
    {"id": "attribute", "status": "available", "requirementsSatisfied": true,
     "roles": [{"name": "Monitoring Reader", "roleDefinitionId": "43d0d8ad-25c7-4714-9337-8ba259a9fe05"}], "healthChecks": ["azure_role_assignments"]}
  ],
  "artifacts": [{"artifactId": "azure-cli-management-group-setup", "kind": "shell", "registration": "manual", "requirementsSatisfied": true,
    "version": "sha256-def", "inlineContent": "#!/usr/bin/env bash", "requiredTools": ["bash", "az"],
    "changes": [
      {"action": "ensure_service_principal", "resource": "11111111-1111-4111-8111-111111111111", "member": "00000000-0000-4000-8000-000000000001"},
      {"action": "ensure_role_assignment", "resource": "/providers/Microsoft.Management/managementGroups/example-platform",
       "role": "acdd72a7-3385-48ef-bd42-f606fba81ae7", "member": "00000000-0000-4000-8000-000000000001", "values": ["doit-cloud-connect:abc"]}
    ],
    "parameters": {"managementGroupId": "example-platform", "roles": [{"name": "Reader"}], "schemaVersion": 1},
    "registrationHandoff": {"method": "api_register", "endpointPath": "/onboarding/v2/cloud-connect/azure/management-groups"}}],
  "followUps": [{"kind": "verify_role_assignments", "executor": "doit_backend", "requiredFor": ["advisor"]}],
  "roles": [
    {"name": "Monitoring Reader", "roleDefinitionId": "43d0d8ad-25c7-4714-9337-8ba259a9fe05"},
    {"name": "Reader", "roleDefinitionId": "acdd72a7-3385-48ef-bd42-f606fba81ae7"}
  ]
}`

const testCCV2AzureReqScopedState = `{
  "tenant_id": "11111111-1111-4111-8111-111111111111",
  "management_group_id": "example-platform",
  "policy_version": "2026-12-01",
  "feature_ids": null,
  "timeouts": null,
  "catalog_version": "sha256-abc",
  "preconditions": {"status": "satisfied", "findings": [
    {"code": "precondition_note", "message": "Note", "field": "tenantId", "feature_id": "advisor", "missing_inputs": ["x"], "missing_permissions": ["y"]}
  ]},
  "identity": {"status": "resolved", "kind": "azure_service_principal", "role_name": null, "external_id": null, "trusted_principals": [],
    "application_id": "00000000-0000-4000-8000-000000000001", "customer_binding": "doit-cloud-connect:abc",
    "service_account_email": null, "service_account_project_id": null, "service_account_id": null,
    "impersonation_principal": null, "impersonation_role": null, "findings": []},
  "features": [
    {"id": "advisor", "status": "available", "requirements_satisfied": true, "required_inputs": [], "resolved_inputs": {},
     "permissions": [], "managed_policies": [], "roles": [{"name": "Reader", "role_definition_id": "acdd72a7-3385-48ef-bd42-f606fba81ae7"}],
     "health_checks": ["azure_role_assignments"], "additional_scopes": [], "findings": []},
    {"id": "attribute", "status": "available", "requirements_satisfied": true, "required_inputs": [], "resolved_inputs": {},
     "permissions": [], "managed_policies": [], "roles": [{"name": "Monitoring Reader", "role_definition_id": "43d0d8ad-25c7-4714-9337-8ba259a9fe05"}],
     "health_checks": ["azure_role_assignments"], "additional_scopes": [], "findings": []}
  ],
  "artifacts": [{"artifact_id": "azure-cli-management-group-setup", "kind": "shell", "source": null, "registration": "manual", "requirements_satisfied": true,
    "version": "sha256-def", "entrypoint": null, "template_url": null, "inline_content": "#!/usr/bin/env bash", "required_tools": ["bash", "az"],
    "files": [],
    "changes": [
      {"action": "ensure_service_principal", "resource": "11111111-1111-4111-8111-111111111111", "role": null, "member": "00000000-0000-4000-8000-000000000001", "values": []},
      {"action": "ensure_role_assignment", "resource": "/providers/Microsoft.Management/managementGroups/example-platform",
       "role": "acdd72a7-3385-48ef-bd42-f606fba81ae7", "member": "00000000-0000-4000-8000-000000000001", "values": ["doit-cloud-connect:abc"]}
    ],
    "parameters": "{\"managementGroupId\":\"example-platform\",\"roles\":[{\"name\":\"Reader\"}],\"schemaVersion\":1}",
    "trust_statements": [],
    "registration_handoff": {"method": "api_register", "endpoint_path": "/onboarding/v2/cloud-connect/azure/management-groups",
      "connection_id": null, "descriptor_file": null, "form_fields": {}},
    "findings": [], "update": null}],
  "follow_ups": [{"kind": "verify_role_assignments", "executor": "doit_backend", "required_for": ["advisor"]}],
  "roles": [
    {"name": "Monitoring Reader", "role_definition_id": "43d0d8ad-25c7-4714-9337-8ba259a9fe05"},
    {"name": "Reader", "role_definition_id": "acdd72a7-3385-48ef-bd42-f606fba81ae7"}
  ]
}`

func testCCV2AzureReqSchema(t *testing.T) schema.Schema {
	t.Helper()
	return testCCV2ReqSchemaOf(t, NewCloudconnectV2AzureRequirementsDataSource)
}

func testCCV2AzureReqServer(t *testing.T, status int, contentType, body string) *testCCV2ReqServer {
	t.Helper()
	return newTestCCV2ReqServerAt(t, testCCV2AzureReqPath, status, contentType, body)
}

func testCCV2AzureReqRead(t *testing.T, server *httptest.Server, config tfsdk.Config) datasource.ReadResponse {
	t.Helper()
	return testCCV2ReqReadWith(t, NewCloudconnectV2AzureRequirementsDataSource, server, config)
}

func TestCloudconnectV2AzureRequirementsRead_RequestBody(t *testing.T) {
	s := testCCV2AzureReqSchema(t)
	for _, tc := range []struct {
		name   string
		config map[string]attr.Value
		want   string
	}{
		{
			name:   "discovery",
			config: map[string]attr.Value{},
			want:   `{}`,
		},
		{
			name: "management group with features",
			config: map[string]attr.Value{
				"tenant_id":           types.StringValue("11111111-1111-4111-8111-111111111111"),
				"management_group_id": types.StringValue("example-platform"),
				"feature_ids":         testCCV2ReqFeatureIDs(types.StringValue("advisor"), types.StringValue("attribute")),
			},
			want: `{"tenantId":"11111111-1111-4111-8111-111111111111","managementGroupId":"example-platform","featureIds":["advisor","attribute"]}`,
		},
		{
			name:   "empty feature_ids is sent",
			config: map[string]attr.Value{"feature_ids": testCCV2ReqFeatureIDs()},
			want:   `{"featureIds":[]}`,
		},
		{
			name: "mixed-case ids are sent as configured",
			config: map[string]attr.Value{
				"tenant_id":           types.StringValue("11111111-1111-4111-8111-11111111ABCD"),
				"management_group_id": types.StringValue("Example-Platform"),
			},
			want: `{"tenantId":"11111111-1111-4111-8111-11111111ABCD","managementGroupId":"Example-Platform"}`,
		},
		{
			name:   "pinned policy version",
			config: map[string]attr.Value{"policy_version": types.StringValue("2026-12-01")},
			want:   `{"policyVersion":"2026-12-01"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testCCV2AzureReqServer(t, http.StatusOK, "application/json", testCCV2AzureReqDiscoveryResponse)
			resp := testCCV2AzureReqRead(t, server.Server, testCCV2ReqConfig(t, s, tc.config))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if got := server.calls.Load(); got != 1 {
				t.Fatalf("requests = %d, want 1", got)
			}
			assertCCV2ReqEqualJSON(t, "request body", testCCV2ReqDecode(t, string(<-server.bodies)), testCCV2ReqDecode(t, tc.want))
		})
	}
}

func TestCloudconnectV2AzureRequirementsRead_Mapping(t *testing.T) {
	s := testCCV2AzureReqSchema(t)
	for _, tc := range []struct {
		name     string
		response string
		want     string
	}{
		{name: "management group", response: testCCV2AzureReqScopedResponse, want: testCCV2AzureReqScopedState},
		{name: "discovery", response: testCCV2AzureReqDiscoveryResponse, want: testCCV2AzureReqDiscoveryState},
		{
			// The required lists and the ids are left out: the lists still
			// map to [], the ids to null.
			name: "required lists absent",
			response: `{"catalogVersion": "sha256-abc", "policyVersion": "2026-12-01",
			  "preconditions": {"status": "satisfied"}, "identity": {"status": "resolved"}}`,
			want: testCCV2AzureReqDiscoveryState,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testCCV2AzureReqServer(t, http.StatusOK, "application/json", tc.response)
			resp := testCCV2AzureReqRead(t, server.Server, testCCV2ReqConfig(t, s, map[string]attr.Value{}))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), testCCV2ReqDecode(t, tc.want))
		})
	}
}

// TestCloudconnectV2AzureRequirementsRead_EchoedInputs checks that a
// configured echoed input is kept even when the response says otherwise (in
// another case, or another policy version), and that an omitted one takes the
// response's value.
func TestCloudconnectV2AzureRequirementsRead_EchoedInputs(t *testing.T) {
	s := testCCV2AzureReqSchema(t)
	response := `{"catalogVersion": "sha256-abc", "policyVersion": "2026-12-03",
	  "tenantId": "11111111-1111-4111-8111-11111111abcd", "managementGroupId": "example-platform",
	  "preconditions": {"status": "satisfied"}, "identity": {"status": "resolved"}}`
	for _, tc := range []struct {
		name     string
		config   map[string]attr.Value
		response string
		want     map[string]any
	}{
		{
			name: "configured",
			config: map[string]attr.Value{
				"tenant_id":           types.StringValue("11111111-1111-4111-8111-11111111ABCD"),
				"management_group_id": types.StringValue("Example-Platform"),
				"policy_version":      types.StringValue("2026-12-01"),
			},
			response: response,
			want: map[string]any{
				"tenant_id": "11111111-1111-4111-8111-11111111ABCD", "management_group_id": "Example-Platform", "policy_version": "2026-12-01",
			},
		},
		{
			name:     "omitted",
			config:   map[string]attr.Value{},
			response: response,
			want: map[string]any{
				"tenant_id": "11111111-1111-4111-8111-11111111abcd", "management_group_id": "example-platform", "policy_version": "2026-12-03",
			},
		},
		{
			name:     "omitted on discovery",
			config:   map[string]attr.Value{},
			response: testCCV2AzureReqDiscoveryResponse,
			want:     map[string]any{"tenant_id": nil, "management_group_id": nil, "policy_version": "2026-12-01"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testCCV2AzureReqServer(t, http.StatusOK, "application/json", tc.response)
			resp := testCCV2AzureReqRead(t, server.Server, testCCV2ReqConfig(t, s, tc.config))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			state, ok := testCCV2ReqJSON(t, resp.State.Raw).(map[string]any)
			if !ok {
				t.Fatal("state is not an object")
			}
			got := map[string]any{}
			for name := range tc.want {
				got[name] = state[name]
			}
			assertCCV2ReqEqualJSON(t, "echoed inputs", got, tc.want)
		})
	}
}

func TestCloudconnectV2AzureRequirementsRead_Errors(t *testing.T) {
	s := testCCV2AzureReqSchema(t)
	for _, tc := range []struct {
		name        string
		status      int
		contentType string
		body        string
		want        []string
	}{
		{
			name:        "unsupported feature",
			status:      http.StatusBadRequest,
			contentType: "application/problem+json",
			body: `{"type":"https://developer.doit.com/errors/validation_failed","title":"The request body or parameters failed validation",` +
				`"status":400,"detail":"The requirements request failed validation.","instance":"https://api.doit.com/requests/req_1",` +
				`"code":"validation_failed","retryable":false,"details":[{"field":"featureIds","issue":"feature_unsupported_at_scope"}]}`,
			want: []string{
				"Could not resolve the Azure Cloud Connect requirements: The request body or parameters failed validation (HTTP 400, validation_failed).",
				"- featureIds: feature_unsupported_at_scope",
				"Request ID: req_1",
			},
		},
		{
			name:        "unknown policy version",
			status:      http.StatusUnprocessableEntity,
			contentType: "application/problem+json",
			body: `{"type":"https://developer.doit.com/errors/validation_failed","title":"The request body or parameters failed validation",` +
				`"status":422,"detail":"Unknown policyVersion \"2020-01-01\" for azure. Supported versions: 2026-12-01",` +
				`"instance":"https://api.doit.com/requests/req_2","code":"validation_failed","retryable":false,` +
				`"details":[{"field":"policyVersion","issue":"unknown_policy_version","supportedVersions":["2026-12-01"]}]}`,
			want: []string{
				"(HTTP 422, validation_failed)",
				"Supported versions: 2026-12-01",
				"- policyVersion: unknown_policy_version",
			},
		},
		{
			name:        "success without JSON",
			status:      http.StatusOK,
			contentType: "text/plain",
			body:        "unexpected",
			want:        []string{"Could not resolve the Azure Cloud Connect requirements, status: 200, body: unexpected"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testCCV2AzureReqServer(t, tc.status, tc.contentType, tc.body)
			resp := testCCV2AzureReqRead(t, server.Server, testCCV2ReqConfig(t, s, map[string]attr.Value{
				"feature_ids":    testCCV2ReqFeatureIDs(types.StringValue("core")),
				"policy_version": types.StringValue("2020-01-01"),
			}))
			if got := resp.Diagnostics.ErrorsCount(); got != 1 {
				t.Fatalf("errors = %d, want 1: %v", got, resp.Diagnostics)
			}
			detail := resp.Diagnostics.Errors()[0].Detail()
			for _, want := range tc.want {
				if !strings.Contains(detail, want) {
					t.Errorf("detail %q does not contain %q", detail, want)
				}
			}
			if !resp.State.Raw.IsNull() {
				t.Fatal("a failed read must not write state")
			}
		})
	}
}

// TestCloudconnectV2AzureRequirementsRead_UnknownConfig checks the defensive
// guard: no request, every result unknown, the inputs as configured, and an
// omitted echoed input unknown because a read would fill it.
func TestCloudconnectV2AzureRequirementsRead_UnknownConfig(t *testing.T) {
	s := testCCV2AzureReqSchema(t)
	results := map[string]any{
		"catalog_version": testCCV2ReqUnknown, "preconditions": testCCV2ReqUnknown, "identity": testCCV2ReqUnknown,
		"features": testCCV2ReqUnknown, "artifacts": testCCV2ReqUnknown, "follow_ups": testCCV2ReqUnknown, "roles": testCCV2ReqUnknown,
	}
	for _, tc := range []struct {
		name   string
		config map[string]attr.Value
		inputs map[string]any
	}{
		{
			name:   "unknown tenant_id",
			config: map[string]attr.Value{"tenant_id": types.StringUnknown()},
			inputs: map[string]any{
				"tenant_id": testCCV2ReqUnknown, "management_group_id": testCCV2ReqUnknown, "policy_version": testCCV2ReqUnknown,
				"feature_ids": nil, "timeouts": nil,
			},
		},
		{
			name: "unknown feature_ids element with configured echoes",
			config: map[string]attr.Value{
				"tenant_id":           types.StringValue("11111111-1111-4111-8111-111111111111"),
				"management_group_id": types.StringValue("example-platform"),
				"policy_version":      types.StringValue("2026-12-01"),
				"feature_ids":         testCCV2ReqFeatureIDs(types.StringValue("advisor"), types.StringUnknown()),
			},
			inputs: map[string]any{
				"tenant_id": "11111111-1111-4111-8111-111111111111", "management_group_id": "example-platform", "policy_version": "2026-12-01",
				"feature_ids": []any{"advisor", testCCV2ReqUnknown}, "timeouts": nil,
			},
		},
		{
			name: "only timeouts unknown",
			config: map[string]attr.Value{
				"management_group_id": types.StringValue("example-platform"),
				"timeouts": timeouts.Value{Object: types.ObjectValueMust(
					map[string]attr.Type{"read": types.StringType},
					map[string]attr.Value{"read": types.StringUnknown()})},
			},
			inputs: map[string]any{
				"tenant_id": testCCV2ReqUnknown, "management_group_id": "example-platform", "policy_version": testCCV2ReqUnknown,
				"feature_ids": nil, "timeouts": map[string]any{"read": testCCV2ReqUnknown},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testCCV2AzureReqServer(t, http.StatusOK, "application/json", testCCV2AzureReqDiscoveryResponse)
			resp := testCCV2AzureReqRead(t, server.Server, testCCV2ReqConfig(t, s, tc.config))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if got := server.calls.Load(); got != 0 {
				t.Fatalf("requests = %d, want 0", got)
			}
			want := map[string]any{}
			maps.Copy(want, results)
			maps.Copy(want, tc.inputs)
			assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), want)
		})
	}
}

func TestCloudconnectV2AzureRequirementsSchema_Inputs(t *testing.T) {
	s := testCCV2AzureReqSchema(t)
	for name, want := range map[string]struct{ required, optional, computed bool }{
		"tenant_id":           {optional: true, computed: true},
		"management_group_id": {optional: true, computed: true},
		"policy_version":      {optional: true, computed: true},
		"feature_ids":         {optional: true},
		"catalog_version":     {computed: true},
		"identity":            {computed: true},
		"roles":               {computed: true},
	} {
		a, ok := s.Attributes[name]
		if !ok {
			t.Errorf("%s: missing", name)
			continue
		}
		if a.IsRequired() != want.required || a.IsOptional() != want.optional || a.IsComputed() != want.computed {
			t.Errorf("%s: required=%v optional=%v computed=%v, want %+v", name, a.IsRequired(), a.IsOptional(), a.IsComputed(), want)
		}
	}
	if _, ok := s.Attributes["dry_run"]; ok {
		t.Error("dry_run must not be an attribute")
	}
}

// TestCloudconnectV2AzureRequirementsSharedShapes checks that every nested
// object the Azure data source converts from the AWS data source's types has
// the same Terraform type in both schemas. A generator change that makes them
// differ fails here, not only in a read.
func TestCloudconnectV2AzureRequirementsSharedShapes(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name     string
		aws, azr attr.Type
	}{
		{"features", awsds.FeaturesValue{}.Type(ctx), ds.FeaturesValue{}.Type(ctx)},
		{"artifacts", awsds.ArtifactsValue{}.Type(ctx), ds.ArtifactsValue{}.Type(ctx)},
		{"follow_ups", awsds.FollowUpsValue{}.Type(ctx), ds.FollowUpsValue{}.Type(ctx)},
		{"roles", awsds.RolesValue{}.Type(ctx), ds.RolesValue{}.Type(ctx)},
		{"identity", awsds.IdentityValue{}.Type(ctx), ds.IdentityValue{}.Type(ctx)},
		{"preconditions", awsds.PreconditionsValue{}.Type(ctx), ds.PreconditionsValue{}.Type(ctx)},
	} {
		if aws, azr := tc.aws.TerraformType(ctx), tc.azr.TerraformType(ctx); !aws.Equal(azr) {
			t.Errorf("%s: AWS type %s, Azure type %s", tc.name, aws, azr)
		}
	}
}

// TestConvertGeneratedAttrValue_ShapeMismatch checks that a value of another
// shape is an error, not a silently wrong value.
func TestConvertGeneratedAttrValue_ShapeMismatch(t *testing.T) {
	ctx := t.Context()
	roles := types.ListValueMust(awsds.RolesValue{}.Type(ctx), []attr.Value{})
	_, diags := convertGeneratedAttrValue[types.List](ctx, roles, types.ListType{ElemType: ds.FeaturesValue{}.Type(ctx)})
	if !diags.HasError() {
		t.Fatal("converting roles to features succeeded, want an error")
	}
}
