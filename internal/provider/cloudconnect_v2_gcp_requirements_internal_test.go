package provider

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	awsds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_requirements"
	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_requirements"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const testCCV2GcpReqPath = "/onboarding/v2/cloud-connect/gcp/requirements"

// testCCV2GcpReqDiscoveryResponse is a discovery response: a scope kind
// without ids, as `{"scopeKind": "gcp_project"}` returns it.
const testCCV2GcpReqDiscoveryResponse = `{
  "catalogVersion": "sha256-abc",
  "policyVersion": "2026-12-01",
  "scopeKind": "gcp_project",
  "organizationId": null,
  "projectId": null,
  "datasetId": null,
  "preconditions": {"status": "satisfied", "findings": []},
  "identity": {"status": "unresolved"},
  "features": [],
  "artifacts": [],
  "followUps": [],
  "permissions": [],
  "additionalScopes": []
}`

// testCCV2GcpReqDiscoveryState is the state of
// testCCV2GcpReqDiscoveryResponse for a configuration with only scope_kind:
// every list is [], every optional object and scalar null.
const testCCV2GcpReqDiscoveryState = `{
  "scope_kind": "gcp_project",
  "organization_id": null,
  "project_id": null,
  "dataset_id": null,
  "policy_version": "2026-12-01",
  "feature_ids": null,
  "feature_inputs": null,
  "identity_inputs": null,
  "timeouts": null,
  "catalog_version": "sha256-abc",
  "preconditions": {"status": "satisfied", "findings": []},
  "identity": {"status": "unresolved", "kind": null, "role_name": null, "external_id": null, "trusted_principals": [],
    "application_id": null, "customer_binding": null, "service_account_email": null, "service_account_project_id": null,
    "service_account_id": null, "impersonation_principal": null, "impersonation_role": null, "findings": []},
  "features": [],
  "artifacts": [],
  "follow_ups": [],
  "permissions": [],
  "additional_scopes": []
}`

// testCCV2GcpReqScopedResponse is modeled on a response for an organization
// with two features. The second artifact has the fields of the shared
// artifact that Google Cloud does not use today: empty parameters and
// CloudFormation update instructions.
const testCCV2GcpReqScopedResponse = `{
  "catalogVersion": "sha256-abc",
  "policyVersion": "2026-12-01",
  "scopeKind": "gcp_organization",
  "organizationId": "123456789012",
  "projectId": null,
  "datasetId": null,
  "preconditions": {"status": "satisfied", "findings": [
    {"code": "precondition_note", "message": "Note", "field": "organizationId", "featureId": "core", "missingInputs": ["x"], "missingPermissions": ["y"]}
  ]},
  "identity": {"status": "resolved", "kind": "gcp_service_account",
    "customerBinding": "doit-cloud-connect-owner:abc",
    "serviceAccountEmail": "doit-connect@example-admin-project.iam.gserviceaccount.com",
    "serviceAccountProjectId": "example-admin-project", "serviceAccountId": "doit-connect",
    "impersonationPrincipal": "serviceAccount:doit-connect@example-doit-project.iam.gserviceaccount.com",
    "impersonationRole": "roles/iam.serviceAccountTokenCreator"},
  "features": [
    {"id": "bigquery-finops", "status": "available", "requirementsSatisfied": true, "resolvedInputs": {"location": "EU"},
     "permissions": ["bigquery.datasets.get", "bigquery.jobs.create"],
     "healthChecks": ["service_account_impersonation", "effective_permissions"],
     "additionalScopes": [{"scopeKind": "gcp_project", "permissions": ["logging.sinks.create"], "recipient": "customer_identity", "phase": "registration"}]},
    {"id": "core", "status": "available", "requirementsSatisfied": true,
     "permissions": ["compute.addresses.list"], "healthChecks": ["service_account_impersonation"]}
  ],
  "artifacts": [
    {"artifactId": "gcp-gcloud-setup", "kind": "shell", "registration": "manual", "requirementsSatisfied": true,
     "version": "sha256-def", "inlineContent": "#!/usr/bin/env bash", "requiredTools": ["bash", "gcloud"],
     "changes": [
       {"action": "ensure_service_account", "resource": "projects/example-admin-project/serviceAccounts/doit-connect@example-admin-project.iam.gserviceaccount.com",
        "values": ["doit-cloud-connect-owner:abc"]},
       {"action": "ensure_custom_role", "resource": "organizations/123456789012", "role": "doit_connect",
        "member": "serviceAccount:doit-connect@example-admin-project.iam.gserviceaccount.com"}
     ],
     "parameters": {"organizationId": "123456789012", "permissions": ["bigquery.datasets.get"], "schemaVersion": 2},
     "registrationHandoff": {"method": "api_register", "endpointPath": "/onboarding/v2/cloud-connect/gcp/connections",
       "descriptorFile": "doit_cmp_sa_details.json", "formFields": {"location": "EU"}}},
    {"artifactId": "shared-fields", "kind": "cloudformation", "registration": "manual", "requirementsSatisfied": false,
     "parameters": {},
     "update": {"stackName": "doit-stack", "parameters": [{"parameterKey": "RoleName", "usePreviousValue": true}]}}
  ],
  "followUps": [{"kind": "create_bigquery_lens_log_sink", "executor": "doit_backend", "requiredFor": ["bigquery-finops"]}],
  "permissions": ["bigquery.datasets.get", "bigquery.jobs.create", "compute.addresses.list"],
  "additionalScopes": [{"scopeKind": "gcp_project", "permissions": ["logging.sinks.create"], "recipient": "customer_identity", "phase": "registration"}]
}`

const testCCV2GcpReqScopedState = `{
  "scope_kind": "gcp_organization",
  "organization_id": "123456789012",
  "project_id": null,
  "dataset_id": null,
  "policy_version": "2026-12-01",
  "feature_ids": null,
  "feature_inputs": null,
  "identity_inputs": null,
  "timeouts": null,
  "catalog_version": "sha256-abc",
  "preconditions": {"status": "satisfied", "findings": [
    {"code": "precondition_note", "message": "Note", "field": "organizationId", "feature_id": "core", "missing_inputs": ["x"], "missing_permissions": ["y"]}
  ]},
  "identity": {"status": "resolved", "kind": "gcp_service_account", "role_name": null, "external_id": null, "trusted_principals": [],
    "application_id": null, "customer_binding": "doit-cloud-connect-owner:abc",
    "service_account_email": "doit-connect@example-admin-project.iam.gserviceaccount.com",
    "service_account_project_id": "example-admin-project", "service_account_id": "doit-connect",
    "impersonation_principal": "serviceAccount:doit-connect@example-doit-project.iam.gserviceaccount.com",
    "impersonation_role": "roles/iam.serviceAccountTokenCreator", "findings": []},
  "features": [
    {"id": "bigquery-finops", "status": "available", "requirements_satisfied": true, "required_inputs": [], "resolved_inputs": {"location": "EU"},
     "permissions": ["bigquery.datasets.get", "bigquery.jobs.create"], "managed_policies": [], "roles": [],
     "health_checks": ["service_account_impersonation", "effective_permissions"],
     "additional_scopes": [{"scope_kind": "gcp_project", "permissions": ["logging.sinks.create"], "recipient": "customer_identity", "phase": "registration"}],
     "findings": []},
    {"id": "core", "status": "available", "requirements_satisfied": true, "required_inputs": [], "resolved_inputs": {},
     "permissions": ["compute.addresses.list"], "managed_policies": [], "roles": [],
     "health_checks": ["service_account_impersonation"], "additional_scopes": [], "findings": []}
  ],
  "artifacts": [
    {"artifact_id": "gcp-gcloud-setup", "kind": "shell", "source": null, "registration": "manual", "requirements_satisfied": true,
     "version": "sha256-def", "entrypoint": null, "template_url": null, "inline_content": "#!/usr/bin/env bash", "required_tools": ["bash", "gcloud"],
     "files": [],
     "changes": [
       {"action": "ensure_service_account", "resource": "projects/example-admin-project/serviceAccounts/doit-connect@example-admin-project.iam.gserviceaccount.com",
        "role": null, "member": null, "values": ["doit-cloud-connect-owner:abc"]},
       {"action": "ensure_custom_role", "resource": "organizations/123456789012", "role": "doit_connect",
        "member": "serviceAccount:doit-connect@example-admin-project.iam.gserviceaccount.com", "values": []}
     ],
     "parameters": "{\"organizationId\":\"123456789012\",\"permissions\":[\"bigquery.datasets.get\"],\"schemaVersion\":2}",
     "trust_statements": [],
     "registration_handoff": {"method": "api_register", "endpoint_path": "/onboarding/v2/cloud-connect/gcp/connections",
       "connection_id": null, "descriptor_file": "doit_cmp_sa_details.json", "form_fields": {"location": "EU"}},
     "findings": [], "update": null},
    {"artifact_id": "shared-fields", "kind": "cloudformation", "source": null, "registration": "manual", "requirements_satisfied": false,
     "version": null, "entrypoint": null, "template_url": null, "inline_content": null, "required_tools": [],
     "files": [], "changes": [], "parameters": null, "trust_statements": [], "registration_handoff": null, "findings": [],
     "update": {"stack_name": "doit-stack",
       "parameters": [{"parameter_key": "RoleName", "parameter_value": null, "use_previous_value": true}],
       "preserved_parameters": [], "stack_set": null}}
  ],
  "follow_ups": [{"kind": "create_bigquery_lens_log_sink", "executor": "doit_backend", "required_for": ["bigquery-finops"]}],
  "permissions": ["bigquery.datasets.get", "bigquery.jobs.create", "compute.addresses.list"],
  "additional_scopes": [{"scope_kind": "gcp_project", "permissions": ["logging.sinks.create"], "recipient": "customer_identity", "phase": "registration"}]
}`

func testCCV2GcpReqSchema(t *testing.T) schema.Schema {
	t.Helper()
	return testCCV2ReqSchemaOf(t, NewCloudconnectV2GcpRequirementsDataSource)
}

func testCCV2GcpReqServer(t *testing.T, status int, contentType, body string) *testCCV2ReqServer {
	t.Helper()
	return newTestCCV2ReqServerAt(t, testCCV2GcpReqPath, status, contentType, body)
}

func testCCV2GcpReqRead(t *testing.T, server *httptest.Server, config tfsdk.Config) datasource.ReadResponse {
	t.Helper()
	return testCCV2ReqReadWith(t, NewCloudconnectV2GcpRequirementsDataSource, server, config)
}

// testCCV2GcpReqFeatureInputs is feature_inputs with bigquery_finops set to
// location, or to an object without location when location is null.
func testCCV2GcpReqFeatureInputs(t *testing.T, s schema.Schema, location types.String) types.Object {
	t.Helper()
	objectType := testCCV2ReqObjectType(t, s, "feature_inputs")
	finopsType, ok := objectType.AttrTypes["bigquery_finops"].(types.ObjectType)
	if !ok {
		t.Fatal("bigquery_finops is not an object")
	}
	return types.ObjectValueMust(objectType.AttrTypes, map[string]attr.Value{
		"bigquery_finops": types.ObjectValueMust(finopsType.AttrTypes, map[string]attr.Value{"location": location}),
	})
}

func testCCV2GcpReqIdentityInputs(t *testing.T, s schema.Schema, projectID, serviceAccountID, roleID types.String) types.Object {
	t.Helper()
	return types.ObjectValueMust(testCCV2ReqObjectType(t, s, "identity_inputs").AttrTypes, map[string]attr.Value{
		"project_id":         projectID,
		"service_account_id": serviceAccountID,
		"role_id":            roleID,
	})
}

func TestCloudconnectV2GcpRequirementsRead_RequestBody(t *testing.T) {
	s := testCCV2GcpReqSchema(t)
	for _, tc := range []struct {
		name   string
		config map[string]attr.Value
		want   string
	}{
		{
			name:   "discovery",
			config: map[string]attr.Value{"scope_kind": types.StringValue("gcp_project")},
			want:   `{"scopeKind":"gcp_project"}`,
		},
		{
			name: "project with features",
			config: map[string]attr.Value{
				"scope_kind":  types.StringValue("gcp_project"),
				"project_id":  types.StringValue("example-project"),
				"feature_ids": testCCV2ReqFeatureIDs(types.StringValue("core"), types.StringValue("cloud-diagrams")),
			},
			want: `{"scopeKind":"gcp_project","projectId":"example-project","featureIds":["core","cloud-diagrams"]}`,
		},
		{
			name: "organization",
			config: map[string]attr.Value{
				"scope_kind":      types.StringValue("gcp_organization"),
				"organization_id": types.StringValue("123456789012"),
			},
			want: `{"scopeKind":"gcp_organization","organizationId":"123456789012"}`,
		},
		{
			name: "dataset",
			config: map[string]attr.Value{
				"scope_kind": types.StringValue("gcp_dataset"),
				"project_id": types.StringValue("example-project"),
				"dataset_id": types.StringValue("example_dataset"),
			},
			want: `{"scopeKind":"gcp_dataset","projectId":"example-project","datasetId":"example_dataset"}`,
		},
		{
			name: "empty feature_ids is sent",
			config: map[string]attr.Value{
				"scope_kind":  types.StringValue("gcp_project"),
				"feature_ids": testCCV2ReqFeatureIDs(),
			},
			want: `{"scopeKind":"gcp_project","featureIds":[]}`,
		},
		{
			name: "feature_inputs",
			config: map[string]attr.Value{
				"scope_kind":     types.StringValue("gcp_organization"),
				"feature_ids":    testCCV2ReqFeatureIDs(types.StringValue("bigquery-finops")),
				"feature_inputs": testCCV2GcpReqFeatureInputs(t, s, types.StringValue("EU")),
			},
			want: `{"scopeKind":"gcp_organization","featureIds":["bigquery-finops"],"featureInputs":{"bigqueryFinops":{"location":"EU"}}}`,
		},
		{
			name: "feature_inputs without a location",
			config: map[string]attr.Value{
				"scope_kind":     types.StringValue("gcp_organization"),
				"feature_inputs": testCCV2GcpReqFeatureInputs(t, s, types.StringNull()),
			},
			want: `{"scopeKind":"gcp_organization","featureInputs":{"bigqueryFinops":{}}}`,
		},
		{
			name: "identity_inputs",
			config: map[string]attr.Value{
				"scope_kind": types.StringValue("gcp_organization"),
				"identity_inputs": testCCV2GcpReqIdentityInputs(t, s,
					types.StringValue("example-admin-project"), types.StringValue("doit-connect"), types.StringValue("doit_connect")),
			},
			want: `{"scopeKind":"gcp_organization","identityInputs":{"projectId":"example-admin-project","serviceAccountId":"doit-connect","roleId":"doit_connect"}}`,
		},
		{
			name: "identity_inputs with only a project",
			config: map[string]attr.Value{
				"scope_kind": types.StringValue("gcp_organization"),
				"identity_inputs": testCCV2GcpReqIdentityInputs(t, s,
					types.StringValue("example-admin-project"), types.StringNull(), types.StringNull()),
			},
			want: `{"scopeKind":"gcp_organization","identityInputs":{"projectId":"example-admin-project"}}`,
		},
		{
			name: "pinned policy version",
			config: map[string]attr.Value{
				"scope_kind":     types.StringValue("gcp_project"),
				"policy_version": types.StringValue("2026-12-01"),
			},
			want: `{"scopeKind":"gcp_project","policyVersion":"2026-12-01"}`,
		},
		{
			name:   "a scope kind the provider does not know is sent",
			config: map[string]attr.Value{"scope_kind": types.StringValue("gcp_folder")},
			want:   `{"scopeKind":"gcp_folder"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testCCV2GcpReqServer(t, http.StatusOK, "application/json", testCCV2GcpReqDiscoveryResponse)
			resp := testCCV2GcpReqRead(t, server.Server, testCCV2ReqConfig(t, s, tc.config))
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

func TestCloudconnectV2GcpRequirementsRead_Mapping(t *testing.T) {
	s := testCCV2GcpReqSchema(t)
	for _, tc := range []struct {
		name      string
		scopeKind string
		response  string
		want      string
	}{
		{name: "organization", scopeKind: "gcp_organization", response: testCCV2GcpReqScopedResponse, want: testCCV2GcpReqScopedState},
		{name: "discovery", scopeKind: "gcp_project", response: testCCV2GcpReqDiscoveryResponse, want: testCCV2GcpReqDiscoveryState},
		{
			// The required lists and the ids are left out: the lists still
			// map to [], the ids to null.
			name:      "required lists absent",
			scopeKind: "gcp_project",
			response: `{"catalogVersion": "sha256-abc", "policyVersion": "2026-12-01", "scopeKind": "gcp_project",
			  "preconditions": {"status": "satisfied"}, "identity": {"status": "unresolved"}}`,
			want: testCCV2GcpReqDiscoveryState,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testCCV2GcpReqServer(t, http.StatusOK, "application/json", tc.response)
			resp := testCCV2GcpReqRead(t, server.Server, testCCV2ReqConfig(t, s, map[string]attr.Value{
				"scope_kind": types.StringValue(tc.scopeKind),
			}))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), testCCV2ReqDecode(t, tc.want))
		})
	}
}

// TestCloudconnectV2GcpRequirementsRead_EchoedInputs checks that a configured
// echoed input is kept even when the response says otherwise, and that an
// omitted one takes the response's value.
func TestCloudconnectV2GcpRequirementsRead_EchoedInputs(t *testing.T) {
	s := testCCV2GcpReqSchema(t)
	response := `{"catalogVersion": "sha256-abc", "policyVersion": "2026-12-03", "scopeKind": "gcp_dataset",
	  "organizationId": "123456789012", "projectId": "example-project", "datasetId": "example_dataset",
	  "preconditions": {"status": "satisfied"}, "identity": {"status": "unresolved"}}`
	for _, tc := range []struct {
		name     string
		config   map[string]attr.Value
		response string
		want     map[string]any
	}{
		{
			name: "configured",
			config: map[string]attr.Value{
				"scope_kind":      types.StringValue("gcp_dataset"),
				"organization_id": types.StringValue("210987654321"),
				"project_id":      types.StringValue("Example-Project"),
				"dataset_id":      types.StringValue("Example_Dataset"),
				"policy_version":  types.StringValue("2026-12-01"),
			},
			response: response,
			want: map[string]any{
				"organization_id": "210987654321", "project_id": "Example-Project", "dataset_id": "Example_Dataset", "policy_version": "2026-12-01",
			},
		},
		{
			name:     "omitted",
			config:   map[string]attr.Value{"scope_kind": types.StringValue("gcp_dataset")},
			response: response,
			want: map[string]any{
				"organization_id": "123456789012", "project_id": "example-project", "dataset_id": "example_dataset", "policy_version": "2026-12-03",
			},
		},
		{
			name:     "omitted on discovery",
			config:   map[string]attr.Value{"scope_kind": types.StringValue("gcp_project")},
			response: testCCV2GcpReqDiscoveryResponse,
			want:     map[string]any{"organization_id": nil, "project_id": nil, "dataset_id": nil, "policy_version": "2026-12-01"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testCCV2GcpReqServer(t, http.StatusOK, "application/json", tc.response)
			resp := testCCV2GcpReqRead(t, server.Server, testCCV2ReqConfig(t, s, tc.config))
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

func TestCloudconnectV2GcpRequirementsRead_Errors(t *testing.T) {
	s := testCCV2GcpReqSchema(t)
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
				"Could not resolve GCP Cloud Connect requirements: The request body or parameters failed validation (HTTP 400, validation_failed).",
				"- featureIds: feature_unsupported_at_scope",
				"Request ID: req_1",
			},
		},
		{
			name:        "unknown scope kind",
			status:      http.StatusBadRequest,
			contentType: "application/problem+json",
			body: `{"type":"https://developer.doit.com/errors/validation_failed","title":"The request body or parameters failed validation",` +
				`"status":400,"detail":"The request body failed schema validation.","instance":"https://api.doit.com/requests/req_3",` +
				`"code":"validation_failed","retryable":false,"details":[{"field":"scopeKind","issue":"invalid_value"}]}`,
			want: []string{
				"(HTTP 400, validation_failed)",
				"- scopeKind: invalid_value",
			},
		},
		{
			name:        "unknown policy version",
			status:      http.StatusUnprocessableEntity,
			contentType: "application/problem+json",
			body: `{"type":"https://developer.doit.com/errors/validation_failed","title":"The request body or parameters failed validation",` +
				`"status":422,"detail":"Unknown policyVersion \"2020-01-01\" for gcp. Supported versions: 2026-12-01",` +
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
			want:        []string{"Unable to resolve GCP Cloud Connect requirements, status: 200, body: unexpected"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testCCV2GcpReqServer(t, tc.status, tc.contentType, tc.body)
			resp := testCCV2GcpReqRead(t, server.Server, testCCV2ReqConfig(t, s, map[string]attr.Value{
				"scope_kind":     types.StringValue("gcp_folder"),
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

// TestCloudconnectV2GcpRequirementsRead_UnknownConfig checks the defensive
// guard: no request, every result unknown, the inputs as configured, and an
// omitted echoed input unknown because a read would fill it.
func TestCloudconnectV2GcpRequirementsRead_UnknownConfig(t *testing.T) {
	s := testCCV2GcpReqSchema(t)
	results := map[string]any{
		"catalog_version": testCCV2ReqUnknown, "preconditions": testCCV2ReqUnknown, "identity": testCCV2ReqUnknown,
		"features": testCCV2ReqUnknown, "artifacts": testCCV2ReqUnknown, "follow_ups": testCCV2ReqUnknown,
		"permissions": testCCV2ReqUnknown, "additional_scopes": testCCV2ReqUnknown,
	}
	for _, tc := range []struct {
		name   string
		config map[string]attr.Value
		inputs map[string]any
	}{
		{
			name: "unknown project_id",
			config: map[string]attr.Value{
				"scope_kind": types.StringValue("gcp_project"),
				"project_id": types.StringUnknown(),
			},
			inputs: map[string]any{
				"scope_kind": "gcp_project", "organization_id": testCCV2ReqUnknown, "project_id": testCCV2ReqUnknown,
				"dataset_id": testCCV2ReqUnknown, "policy_version": testCCV2ReqUnknown,
				"feature_ids": nil, "feature_inputs": nil, "identity_inputs": nil, "timeouts": nil,
			},
		},
		{
			name: "unknown feature_ids element with configured echoes",
			config: map[string]attr.Value{
				"scope_kind":      types.StringValue("gcp_dataset"),
				"organization_id": types.StringValue("123456789012"),
				"project_id":      types.StringValue("example-project"),
				"dataset_id":      types.StringValue("example_dataset"),
				"policy_version":  types.StringValue("2026-12-01"),
				"feature_ids":     testCCV2ReqFeatureIDs(types.StringValue("core"), types.StringUnknown()),
			},
			inputs: map[string]any{
				"scope_kind": "gcp_dataset", "organization_id": "123456789012", "project_id": "example-project",
				"dataset_id": "example_dataset", "policy_version": "2026-12-01",
				"feature_ids": []any{"core", testCCV2ReqUnknown}, "feature_inputs": nil, "identity_inputs": nil, "timeouts": nil,
			},
		},
		{
			name: "only timeouts unknown",
			config: map[string]attr.Value{
				"scope_kind": types.StringValue("gcp_project"),
				"project_id": types.StringValue("example-project"),
				"timeouts": timeouts.Value{Object: types.ObjectValueMust(
					map[string]attr.Type{"read": types.StringType},
					map[string]attr.Value{"read": types.StringUnknown()})},
			},
			inputs: map[string]any{
				"scope_kind": "gcp_project", "organization_id": testCCV2ReqUnknown, "project_id": "example-project",
				"dataset_id": testCCV2ReqUnknown, "policy_version": testCCV2ReqUnknown,
				"feature_ids": nil, "feature_inputs": nil, "identity_inputs": nil, "timeouts": map[string]any{"read": testCCV2ReqUnknown},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := testCCV2GcpReqServer(t, http.StatusOK, "application/json", testCCV2GcpReqDiscoveryResponse)
			resp := testCCV2GcpReqRead(t, server.Server, testCCV2ReqConfig(t, s, tc.config))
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

func TestCloudconnectV2GcpRequirementsSchema_Inputs(t *testing.T) {
	s := testCCV2GcpReqSchema(t)
	for name, want := range map[string]struct{ required, optional, computed bool }{
		"scope_kind":      {required: true},
		"organization_id": {optional: true, computed: true},
		"project_id":      {optional: true, computed: true},
		"dataset_id":      {optional: true, computed: true},
		"policy_version":  {optional: true, computed: true},
		"feature_ids":     {optional: true},
		"feature_inputs":  {optional: true},
		"identity_inputs": {optional: true},
		"catalog_version": {computed: true},
		"identity":        {computed: true},
		"permissions":     {computed: true},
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
	scopeKind, ok := s.Attributes["scope_kind"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("scope_kind is %T", s.Attributes["scope_kind"])
	}
	if got := len(scopeKind.Validators); got != 0 {
		t.Errorf("scope_kind has %d validators, want none: the API decides which scopes exist", got)
	}
	if _, ok := s.Attributes["dry_run"]; ok {
		t.Error("dry_run must not be an attribute")
	}
}

// TestCloudconnectV2GcpRequirementsSharedShapes checks that every nested
// object the GCP data source converts from the AWS data source's types has
// the same Terraform type in both schemas. A generator change that makes them
// differ fails here, not only in a read.
func TestCloudconnectV2GcpRequirementsSharedShapes(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name     string
		aws, gcp attr.Type
	}{
		{"features", awsds.FeaturesValue{}.Type(ctx), ds.FeaturesValue{}.Type(ctx)},
		{"artifacts", awsds.ArtifactsValue{}.Type(ctx), ds.ArtifactsValue{}.Type(ctx)},
		{"follow_ups", awsds.FollowUpsValue{}.Type(ctx), ds.FollowUpsValue{}.Type(ctx)},
		{"additional_scopes", awsds.AdditionalScopesValue{}.Type(ctx), ds.AdditionalScopesValue{}.Type(ctx)},
		{"identity", awsds.IdentityValue{}.Type(ctx), ds.IdentityValue{}.Type(ctx)},
		{"preconditions", awsds.PreconditionsValue{}.Type(ctx), ds.PreconditionsValue{}.Type(ctx)},
	} {
		if aws, gcp := tc.aws.TerraformType(ctx), tc.gcp.TerraformType(ctx); !aws.Equal(gcp) {
			t.Errorf("%s: AWS type %s, GCP type %s", tc.name, aws, gcp)
		}
	}
}
