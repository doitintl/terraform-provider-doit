package provider

import (
	"encoding/json"
	"io"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const testCCV2ReqPath = "/onboarding/v2/cloud-connect/aws/requirements"

// testCCV2ReqUnknown stands for an unknown value in the JSON form of a state.
const testCCV2ReqUnknown = "<unknown>"

// testCCV2ReqMinimalResponse has only the required fields, as a discovery
// call returns them.
const testCCV2ReqMinimalResponse = `{
  "catalogVersion": "sha256-abc",
  "policyVersion": "2026-12-03",
  "scopeKind": "aws_account",
  "accountId": null,
  "preconditions": {"status": "satisfied", "findings": []},
  "identity": {"status": "resolved"},
  "features": [],
  "artifacts": [],
  "followUps": [],
  "trustPolicyDocument": null,
  "inlinePolicies": [],
  "managedPolicyArns": [],
  "policies": [],
  "auxiliaryRoles": [],
  "oidcProviders": []
}`

func testCCV2ReqSchema(t *testing.T) schema.Schema {
	t.Helper()
	return testCCV2ReqSchemaOf(t, NewCloudconnectV2AwsRequirementsDataSource)
}

// testCCV2ReqSchemaOf returns the validated schema of the data source that
// newDataSource creates.
func testCCV2ReqSchemaOf(t *testing.T, newDataSource func() datasource.DataSource) schema.Schema {
	t.Helper()
	var resp datasource.SchemaResponse
	newDataSource().Schema(t.Context(), datasource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if diags := resp.Schema.ValidateImplementation(t.Context()); diags.HasError() {
		t.Fatal(diags)
	}
	return resp.Schema
}

// testCCV2ReqConfig builds a configuration that sets the attributes in values
// and leaves every other attribute null.
func testCCV2ReqConfig(t *testing.T, s schema.Schema, values map[string]attr.Value) tfsdk.Config {
	t.Helper()
	ctx := t.Context()
	objectType, ok := s.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatalf("schema type is %T", s.Type().TerraformType(ctx))
	}
	raw := map[string]tftypes.Value{}
	for name, attrType := range objectType.AttributeTypes {
		raw[name] = tftypes.NewValue(attrType, nil)
	}
	for name, value := range values {
		if _, ok := objectType.AttributeTypes[name]; !ok {
			t.Fatalf("no attribute %q", name)
		}
		v, err := value.ToTerraformValue(ctx)
		if err != nil {
			t.Fatal(err)
		}
		raw[name] = v
	}
	return tfsdk.Config{Schema: s, Raw: tftypes.NewValue(objectType, raw)}
}

func testCCV2ReqObjectType(t *testing.T, s schema.Schema, name string) types.ObjectType {
	t.Helper()
	objectType, ok := s.Attributes[name].GetType().(types.ObjectType)
	if !ok {
		t.Fatalf("%s has type %T", name, s.Attributes[name].GetType())
	}
	return objectType
}

func testCCV2ReqFeatureInputs(t *testing.T, s schema.Schema, bucketName types.String) types.Object {
	t.Helper()
	objectType := testCCV2ReqObjectType(t, s, "feature_inputs")
	rtdType, ok := objectType.AttrTypes["real_time_data"].(types.ObjectType)
	if !ok {
		t.Fatal("real_time_data is not an object")
	}
	return types.ObjectValueMust(objectType.AttrTypes, map[string]attr.Value{
		"real_time_data": types.ObjectValueMust(rtdType.AttrTypes, map[string]attr.Value{
			"bucket_name":   bucketName,
			"bucket_region": types.StringValue("us-east-1"),
		}),
	})
}

func testCCV2ReqFeatureIDs(values ...attr.Value) types.Set {
	return types.SetValueMust(types.StringType, values)
}

// testCCV2ReqRead runs Read against server through the provider's retry
// client.
func testCCV2ReqRead(t *testing.T, server *httptest.Server, config tfsdk.Config) datasource.ReadResponse {
	t.Helper()
	return testCCV2ReqReadWith(t, NewCloudconnectV2AwsRequirementsDataSource, server, config)
}

// testCCV2ReqReadWith runs Read of the data source that newDataSource
// creates against server through the provider's retry client.
func testCCV2ReqReadWith(t *testing.T, newDataSource func() datasource.DataSource, server *httptest.Server, config tfsdk.Config) datasource.ReadResponse {
	t.Helper()
	ctx := t.Context()
	httpClient := server.Client() // starts the server and sets server.URL
	clients, err := newAPIClientsWithHTTPClient(server.URL, "token", "", "test", "dev", httpClient)
	if err != nil {
		t.Fatal(err)
	}
	d := newDataSource()
	var configureResp datasource.ConfigureResponse
	d.(datasource.DataSourceWithConfigure).Configure(ctx, datasource.ConfigureRequest{ProviderData: clients}, &configureResp)
	if configureResp.Diagnostics.HasError() {
		t.Fatal(configureResp.Diagnostics)
	}
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: config.Schema}}
	d.Read(ctx, datasource.ReadRequest{Config: config}, &resp)
	return resp
}

// testCCV2ReqServer answers every request with status and body, and records
// the request bodies.
type testCCV2ReqServer struct {
	*httptest.Server
	calls  atomic.Int32
	bodies chan []byte
}

func newTestCCV2ReqServer(t *testing.T, status int, contentType, body string) *testCCV2ReqServer {
	t.Helper()
	return newTestCCV2ReqServerAt(t, testCCV2ReqPath, status, contentType, body)
}

// newTestCCV2ReqServerAt is newTestCCV2ReqServer for requests to path.
func newTestCCV2ReqServerAt(t *testing.T, path string, status int, contentType, body string) *testCCV2ReqServer {
	t.Helper()
	s := &testCCV2ReqServer{bodies: make(chan []byte, 10)}
	s.Server = httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != path || r.URL.RawQuery != "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		if key := r.Header.Get("Idempotency-Key"); key != "" {
			t.Errorf("Idempotency-Key = %q, want none", key)
		}
		reqBody, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		s.bodies <- reqBody
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	return s
}

// testCCV2ReqJSON converts a Terraform value into its JSON form: null as nil,
// unknown as testCCV2ReqUnknown, lists and sets as []any, maps and objects as
// map[string]any, numbers as float64 (as encoding/json decodes them).
func testCCV2ReqJSON(t *testing.T, v tftypes.Value) any {
	t.Helper()
	if !v.IsKnown() {
		return testCCV2ReqUnknown
	}
	if v.IsNull() {
		return nil
	}
	switch v.Type().(type) {
	case tftypes.List, tftypes.Set:
		var elements []tftypes.Value
		if err := v.As(&elements); err != nil {
			t.Fatal(err)
		}
		out := []any{}
		for _, e := range elements {
			out = append(out, testCCV2ReqJSON(t, e))
		}
		return out
	case tftypes.Map, tftypes.Object:
		var attributes map[string]tftypes.Value
		if err := v.As(&attributes); err != nil {
			t.Fatal(err)
		}
		out := map[string]any{}
		for k, e := range attributes {
			out[k] = testCCV2ReqJSON(t, e)
		}
		return out
	}
	switch {
	case v.Type().Is(tftypes.String):
		var s string
		if err := v.As(&s); err != nil {
			t.Fatal(err)
		}
		return s
	case v.Type().Is(tftypes.Bool):
		var b bool
		if err := v.As(&b); err != nil {
			t.Fatal(err)
		}
		return b
	case v.Type().Is(tftypes.Number):
		var n big.Float
		if err := v.As(&n); err != nil {
			t.Fatal(err)
		}
		f, _ := n.Float64()
		return f
	}
	t.Fatalf("unsupported type %s", v.Type())
	return nil
}

func testCCV2ReqDecode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("decoding %s: %v", s, err)
	}
	return v
}

func assertCCV2ReqEqualJSON(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.MarshalIndent(got, "", "  ")
		wantJSON, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("%s:\ngot  %s\nwant %s", what, gotJSON, wantJSON)
	}
}

func TestCloudconnectV2AwsRequirementsRead_RequestBody(t *testing.T) {
	s := testCCV2ReqSchema(t)
	for _, tc := range []struct {
		name   string
		config map[string]attr.Value
		want   string
	}{
		{
			name: "account with features",
			config: map[string]attr.Value{
				"scope_kind":  types.StringValue("aws_account"),
				"account_id":  types.StringValue("123456789012"),
				"feature_ids": testCCV2ReqFeatureIDs(types.StringValue("core")),
			},
			want: `{"scopeKind":"aws_account","accountId":"123456789012","featureIds":["core"]}`,
		},
		{
			name:   "discovery",
			config: map[string]attr.Value{"scope_kind": types.StringValue("aws_account")},
			want:   `{"scopeKind":"aws_account"}`,
		},
		{
			name: "empty feature_ids is sent",
			config: map[string]attr.Value{
				"scope_kind":  types.StringValue("aws_account"),
				"feature_ids": testCCV2ReqFeatureIDs(),
			},
			want: `{"scopeKind":"aws_account","featureIds":[]}`,
		},
		{
			name: "organization",
			config: map[string]attr.Value{
				"scope_kind":            types.StringValue("aws_organization"),
				"management_account_id": types.StringValue("210987654321"),
				"target_id":             types.StringValue("ou-ab12-cdef3456"),
				"feature_ids":           testCCV2ReqFeatureIDs(types.StringValue("core")),
			},
			want: `{"scopeKind":"aws_organization","managementAccountId":"210987654321","targetId":"ou-ab12-cdef3456","featureIds":["core"]}`,
		},
		{
			name: "real-time-data inputs",
			config: map[string]attr.Value{
				"scope_kind":     types.StringValue("aws_account"),
				"account_id":     types.StringValue("123456789012"),
				"feature_ids":    testCCV2ReqFeatureIDs(types.StringValue("core"), types.StringValue("real-time-data")),
				"feature_inputs": testCCV2ReqFeatureInputs(t, s, types.StringValue("my-bucket")),
			},
			want: `{"scopeKind":"aws_account","accountId":"123456789012","featureIds":["core","real-time-data"],` +
				`"featureInputs":{"realTimeData":{"bucketName":"my-bucket","bucketRegion":"us-east-1"}}}`,
		},
		{
			name: "feature_inputs without real_time_data",
			config: map[string]attr.Value{
				"scope_kind": types.StringValue("aws_account"),
				"feature_inputs": types.ObjectValueMust(testCCV2ReqObjectType(t, s, "feature_inputs").AttrTypes, map[string]attr.Value{
					"real_time_data": types.ObjectNull(testCCV2ReqObjectType(t, s, "feature_inputs").AttrTypes["real_time_data"].(types.ObjectType).AttrTypes),
				}),
			},
			want: `{"scopeKind":"aws_account","featureInputs":{}}`,
		},
		{
			name: "discovery inputs",
			config: map[string]attr.Value{
				"scope_kind": types.StringValue("aws_account"),
				"discovery_inputs": types.ObjectValueMust(testCCV2ReqObjectType(t, s, "discovery_inputs").AttrTypes, map[string]attr.Value{
					"management_account_id": types.StringValue("210987654321"),
				}),
			},
			want: `{"scopeKind":"aws_account","discoveryInputs":{"managementAccountId":"210987654321"}}`,
		},
		{
			name: "pinned policy version",
			config: map[string]attr.Value{
				"scope_kind":     types.StringValue("aws_account"),
				"account_id":     types.StringValue("123456789012"),
				"policy_version": types.StringValue("2026-12-01"),
			},
			want: `{"scopeKind":"aws_account","accountId":"123456789012","policyVersion":"2026-12-01"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestCCV2ReqServer(t, http.StatusOK, "application/json", testCCV2ReqMinimalResponse)
			resp := testCCV2ReqRead(t, server.Server, testCCV2ReqConfig(t, s, tc.config))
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

// testCCV2ReqFullResponse sets every field of the response.
const testCCV2ReqFullResponse = `{
  "catalogVersion": "sha256-abc",
  "policyVersion": "2026-12-03",
  "scopeKind": "aws_account",
  "accountId": "123456789012",
  "managementAccountId": null,
  "targetId": null,
  "variant": "organization_member",
  "payerAccountId": "210987654321",
  "preconditions": {"status": "blocked", "findings": [
    {"code": "aws_asset_not_associated", "message": "Not associated", "field": "accountId", "featureId": "core",
     "missingPermissions": ["iam:GetRole"], "missingInputs": ["bucketName"]}
  ]},
  "identity": {"status": "resolved", "kind": "aws_iam_role", "roleName": "doitintl_dci_cloudconnect", "externalId": "ext-1",
    "trustedPrincipals": ["arn:aws:iam::068664126052:root"], "applicationId": "app-1", "customerBinding": "doit-cloud-connect:abc",
    "serviceAccountEmail": "sa@example.com", "serviceAccountProjectId": "proj-1", "serviceAccountId": "sa-1",
    "impersonationPrincipal": "principal-1", "impersonationRole": "role-1",
    "findings": [{"code": "identity_note", "message": "Identity note"}]},
  "features": [{"id": "real-time-data", "status": "inputs_required", "requirementsSatisfied": false,
    "requiredInputs": [{"name": "bucketRegion", "type": "enum", "required": true, "description": "Region", "allowedValues": ["us-east-1"], "default": "us-east-1"}],
    "resolvedInputs": {"bucketRegion": "us-east-1"},
    "permissions": ["s3:GetObject"],
    "managedPolicies": ["arn:aws:iam::aws:policy/ReadOnlyAccess"],
    "roles": [{"name": "Reader", "roleDefinitionId": "acdd72a7-3385-48ef-bd42-f606fba81ae7"}],
    "healthChecks": ["bucket_access"],
    "additionalScopes": [{"scopeKind": "gcp_project", "permissions": ["resourcemanager.projects.get"], "recipient": "service_account", "phase": "runtime"}],
    "findings": [{"code": "missing_required_inputs", "message": "Inputs missing"}]}],
  "artifacts": [{"artifactId": "aws-terraform", "kind": "terraform", "source": "git::https://github.com/doitintl/terraform-aws-doit-cloudconnect.git?ref=abc",
    "registration": "provider", "requirementsSatisfied": true, "version": "1.0.0", "entrypoint": "main.tf",
    "templateUrl": "https://example.com/template.yml", "inlineContent": "#!/bin/sh", "requiredTools": ["terraform"],
    "files": [{"path": "management.yml", "url": "https://example.com/management.yml", "sha256": "deadbeef"}],
    "changes": [{"action": "add", "resource": "role", "role": "roles/viewer", "member": "sa", "values": ["v1"]}],
    "parameters": {"account_id": "123456789012", "additional_features": ["real-time-data"], "feature_config": {"bucket": "b"}},
    "trustStatements": [{"principal": "arn:aws:iam::068664126052:root", "externalId": "ext-1"}],
    "registrationHandoff": {"method": "api_register", "endpointPath": "/onboarding/v2/cloud-connect/aws/accounts", "connectionId": "conn-1",
      "descriptorFile": "descriptor.json", "formFields": {"location": "US"}},
    "findings": [{"code": "artifact_note", "message": "Artifact note"}],
    "update": {"stackName": "doit-stack",
      "parameters": [{"parameterKey": "RealTimeData", "parameterValue": "true"}, {"parameterKey": "ExpertAdvice", "usePreviousValue": true}],
      "preservedParameters": ["ExpertAdvice"],
      "stackSet": {"stackSetName": "doit-members", "parameters": [{"parameterKey": "FeatureFlags", "parameterValue": "core"}]}}}],
  "followUps": [{"kind": "configure_bucket_notification", "executor": "doit_backend", "requiredFor": ["real-time-data"]}],
  "trustPolicyDocument": "{\"Version\":\"2012-10-17\"}",
  "inlinePolicies": [{"name": "PartnerAccess", "description": "Partner access", "document": "{\"a\":1}"}],
  "managedPolicyArns": ["arn:aws:iam::aws:policy/SecurityAudit"],
  "policies": [{"name": "core", "document": "{\"b\":2}"}],
  "auxiliaryRoles": [{"key": "aux", "roleName": "aux-role", "description": "Aux", "maxSessionDuration": "PT12H",
    "trustPolicyDocument": "{\"c\":3}", "managedPolicyArns": [], "inlinePolicies": [{"name": "aux-inline", "document": "{\"d\":4}"}],
    "tags": {"team": "finops"}}],
  "oidcProviders": [{"key": "oidc", "url": "https://oidc.example.com", "clientIdList": ["sts.amazonaws.com"], "thumbprintList": ["abc"], "tags": {"k": "v"}}]
}`

const testCCV2ReqFullState = `{
  "scope_kind": "aws_account",
  "account_id": "123456789012",
  "management_account_id": null,
  "target_id": null,
  "policy_version": "2026-12-03",
  "feature_ids": null,
  "feature_inputs": null,
  "discovery_inputs": null,
  "timeouts": null,
  "catalog_version": "sha256-abc",
  "variant": "organization_member",
  "payer_account_id": "210987654321",
  "trust_policy_document": "{\"Version\":\"2012-10-17\"}",
  "preconditions": {"status": "blocked", "findings": [
    {"code": "aws_asset_not_associated", "message": "Not associated", "field": "accountId", "feature_id": "core",
     "missing_permissions": ["iam:GetRole"], "missing_inputs": ["bucketName"]}
  ]},
  "identity": {"status": "resolved", "kind": "aws_iam_role", "role_name": "doitintl_dci_cloudconnect", "external_id": "ext-1",
    "trusted_principals": ["arn:aws:iam::068664126052:root"], "application_id": "app-1", "customer_binding": "doit-cloud-connect:abc",
    "service_account_email": "sa@example.com", "service_account_project_id": "proj-1", "service_account_id": "sa-1",
    "impersonation_principal": "principal-1", "impersonation_role": "role-1",
    "findings": [{"code": "identity_note", "message": "Identity note", "field": null, "feature_id": null, "missing_permissions": [], "missing_inputs": []}]},
  "features": [{"id": "real-time-data", "status": "inputs_required", "requirements_satisfied": false,
    "required_inputs": [{"name": "bucketRegion", "type": "enum", "required": true, "description": "Region", "allowed_values": ["us-east-1"], "default": "us-east-1"}],
    "resolved_inputs": {"bucketRegion": "us-east-1"},
    "permissions": ["s3:GetObject"],
    "managed_policies": ["arn:aws:iam::aws:policy/ReadOnlyAccess"],
    "roles": [{"name": "Reader", "role_definition_id": "acdd72a7-3385-48ef-bd42-f606fba81ae7"}],
    "health_checks": ["bucket_access"],
    "additional_scopes": [{"scope_kind": "gcp_project", "permissions": ["resourcemanager.projects.get"], "recipient": "service_account", "phase": "runtime"}],
    "findings": [{"code": "missing_required_inputs", "message": "Inputs missing", "field": null, "feature_id": null, "missing_permissions": [], "missing_inputs": []}]}],
  "artifacts": [{"artifact_id": "aws-terraform", "kind": "terraform", "source": "git::https://github.com/doitintl/terraform-aws-doit-cloudconnect.git?ref=abc",
    "registration": "provider", "requirements_satisfied": true, "version": "1.0.0", "entrypoint": "main.tf",
    "template_url": "https://example.com/template.yml", "inline_content": "#!/bin/sh", "required_tools": ["terraform"],
    "files": [{"path": "management.yml", "url": "https://example.com/management.yml", "sha256": "deadbeef"}],
    "changes": [{"action": "add", "resource": "role", "role": "roles/viewer", "member": "sa", "values": ["v1"]}],
    "parameters": "{\"account_id\":\"123456789012\",\"additional_features\":[\"real-time-data\"],\"feature_config\":{\"bucket\":\"b\"}}",
    "trust_statements": [{"principal": "arn:aws:iam::068664126052:root", "external_id": "ext-1"}],
    "registration_handoff": {"method": "api_register", "endpoint_path": "/onboarding/v2/cloud-connect/aws/accounts", "connection_id": "conn-1",
      "descriptor_file": "descriptor.json", "form_fields": {"location": "US"}},
    "findings": [{"code": "artifact_note", "message": "Artifact note", "field": null, "feature_id": null, "missing_permissions": [], "missing_inputs": []}],
    "update": {"stack_name": "doit-stack",
      "parameters": [{"parameter_key": "RealTimeData", "parameter_value": "true", "use_previous_value": null},
                     {"parameter_key": "ExpertAdvice", "parameter_value": null, "use_previous_value": true}],
      "preserved_parameters": ["ExpertAdvice"],
      "stack_set": {"stack_set_name": "doit-members", "parameters": [{"parameter_key": "FeatureFlags", "parameter_value": "core", "use_previous_value": null}]}}}],
  "follow_ups": [{"kind": "configure_bucket_notification", "executor": "doit_backend", "required_for": ["real-time-data"]}],
  "inline_policies": [{"name": "PartnerAccess", "description": "Partner access", "document": "{\"a\":1}"}],
  "managed_policy_arns": ["arn:aws:iam::aws:policy/SecurityAudit"],
  "policies": [{"name": "core", "description": null, "document": "{\"b\":2}"}],
  "auxiliary_roles": [{"key": "aux", "role_name": "aux-role", "description": "Aux", "max_session_duration": "PT12H",
    "trust_policy_document": "{\"c\":3}", "managed_policy_arns": [], "inline_policies": [{"name": "aux-inline", "description": null, "document": "{\"d\":4}"}],
    "tags": {"team": "finops"}}],
  "oidc_providers": [{"key": "oidc", "url": "https://oidc.example.com", "client_id_list": ["sts.amazonaws.com"], "thumbprint_list": ["abc"], "tags": {"k": "v"}}]
}`

// testCCV2ReqMinimalState is the state of testCCV2ReqMinimalResponse for a
// configuration with only scope_kind: every list is [], every optional object
// and scalar null.
const testCCV2ReqMinimalState = `{
  "scope_kind": "aws_account",
  "account_id": null,
  "management_account_id": null,
  "target_id": null,
  "policy_version": "2026-12-03",
  "feature_ids": null,
  "feature_inputs": null,
  "discovery_inputs": null,
  "timeouts": null,
  "catalog_version": "sha256-abc",
  "variant": null,
  "payer_account_id": null,
  "trust_policy_document": null,
  "preconditions": {"status": "satisfied", "findings": []},
  "identity": {"status": "resolved", "kind": null, "role_name": null, "external_id": null, "trusted_principals": [],
    "application_id": null, "customer_binding": null, "service_account_email": null, "service_account_project_id": null,
    "service_account_id": null, "impersonation_principal": null, "impersonation_role": null, "findings": []},
  "features": [],
  "artifacts": [],
  "follow_ups": [],
  "inline_policies": [],
  "managed_policy_arns": [],
  "policies": [],
  "auxiliary_roles": [],
  "oidc_providers": []
}`

func TestCloudconnectV2AwsRequirementsRead_Mapping(t *testing.T) {
	s := testCCV2ReqSchema(t)
	scopeOnly := map[string]attr.Value{"scope_kind": types.StringValue("aws_account")}
	for _, tc := range []struct {
		name     string
		response string
		want     string
	}{
		{name: "every field", response: testCCV2ReqFullResponse, want: testCCV2ReqFullState},
		{name: "required fields only", response: testCCV2ReqMinimalResponse, want: testCCV2ReqMinimalState},
		{
			// The required lists are left out: they still map to [].
			name: "required lists absent",
			response: `{"catalogVersion": "sha256-abc", "policyVersion": "2026-12-03", "scopeKind": "aws_account",
			  "preconditions": {"status": "satisfied"}, "identity": {"status": "resolved"}, "trustPolicyDocument": null}`,
			want: testCCV2ReqMinimalState,
		},
		{
			// Nested optional lists, maps and objects left out.
			name: "nested optional fields absent",
			response: `{"catalogVersion": "sha256-abc", "policyVersion": "2026-12-03", "scopeKind": "aws_account",
			  "preconditions": {"status": "satisfied", "findings": [{"code": "c", "message": "m"}]},
			  "identity": {"status": "resolved"},
			  "features": [{"id": "core", "status": "available", "requirementsSatisfied": true}],
			  "artifacts": [{"artifactId": "a", "kind": "cloudformation", "registration": "callback", "requirementsSatisfied": false,
			    "registrationHandoff": null, "update": {"stackName": "s", "parameters": []}}],
			  "followUps": [], "trustPolicyDocument": null, "inlinePolicies": [], "managedPolicyArns": [], "policies": [],
			  "auxiliaryRoles": [{"key": "k", "roleName": "r", "trustPolicyDocument": "{}", "managedPolicyArns": [], "inlinePolicies": []}],
			  "oidcProviders": [{"key": "o", "url": "https://o", "clientIdList": [], "thumbprintList": []}]}`,
			want: strings.NewReplacer(
				`"preconditions": {"status": "satisfied", "findings": []}`,
				`"preconditions": {"status": "satisfied", "findings": [{"code": "c", "message": "m", "field": null, "feature_id": null, "missing_permissions": [], "missing_inputs": []}]}`,
				`"features": []`,
				`"features": [{"id": "core", "status": "available", "requirements_satisfied": true, "required_inputs": [], "resolved_inputs": {},
				  "permissions": [], "managed_policies": [], "roles": [], "health_checks": [], "additional_scopes": [], "findings": []}]`,
				`"artifacts": []`,
				`"artifacts": [{"artifact_id": "a", "kind": "cloudformation", "source": null, "registration": "callback", "requirements_satisfied": false,
				  "version": null, "entrypoint": null, "template_url": null, "inline_content": null, "required_tools": [], "files": [], "changes": [],
				  "parameters": null, "trust_statements": [], "registration_handoff": null, "findings": [],
				  "update": {"stack_name": "s", "parameters": [], "preserved_parameters": [], "stack_set": null}}]`,
				`"auxiliary_roles": []`,
				`"auxiliary_roles": [{"key": "k", "role_name": "r", "description": null, "max_session_duration": null, "trust_policy_document": "{}",
				  "managed_policy_arns": [], "inline_policies": [], "tags": {}}]`,
				`"oidc_providers": []`,
				`"oidc_providers": [{"key": "o", "url": "https://o", "client_id_list": [], "thumbprint_list": [], "tags": {}}]`,
			).Replace(testCCV2ReqMinimalState),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestCCV2ReqServer(t, http.StatusOK, "application/json", tc.response)
			resp := testCCV2ReqRead(t, server.Server, testCCV2ReqConfig(t, s, scopeOnly))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), testCCV2ReqDecode(t, tc.want))
		})
	}
}

// TestCloudconnectV2AwsRequirementsRead_EchoedInputs checks that a configured
// echoed input is kept even when the response says otherwise, and that an
// omitted one takes the response's value.
func TestCloudconnectV2AwsRequirementsRead_EchoedInputs(t *testing.T) {
	s := testCCV2ReqSchema(t)
	response := `{"catalogVersion": "sha256-abc", "policyVersion": "2026-12-03", "scopeKind": "aws_organization",
	  "accountId": null, "managementAccountId": "999999999999", "targetId": "r-zzzz",
	  "preconditions": {"status": "satisfied"}, "identity": {"status": "resolved"}, "trustPolicyDocument": null}`
	for _, tc := range []struct {
		name   string
		config map[string]attr.Value
		want   map[string]any
	}{
		{
			name: "configured",
			config: map[string]attr.Value{
				"management_account_id": types.StringValue("210987654321"),
				"target_id":             types.StringValue("r-ab12"),
				"policy_version":        types.StringValue("2026-12-01"),
			},
			want: map[string]any{"account_id": nil, "management_account_id": "210987654321", "target_id": "r-ab12", "policy_version": "2026-12-01"},
		},
		{
			name:   "omitted",
			config: map[string]attr.Value{},
			want:   map[string]any{"account_id": nil, "management_account_id": "999999999999", "target_id": "r-zzzz", "policy_version": "2026-12-03"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.config["scope_kind"] = types.StringValue("aws_organization")
			server := newTestCCV2ReqServer(t, http.StatusOK, "application/json", response)
			resp := testCCV2ReqRead(t, server.Server, testCCV2ReqConfig(t, s, tc.config))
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

func TestCloudconnectV2AwsRequirementsRead_Errors(t *testing.T) {
	s := testCCV2ReqSchema(t)
	for _, tc := range []struct {
		name        string
		status      int
		contentType string
		body        string
		want        []string
	}{
		{
			name:        "problem details",
			status:      http.StatusUnprocessableEntity,
			contentType: "application/problem+json",
			body: `{"type":"https://developer.doit.com/errors/validation_failed","title":"The request body or parameters failed validation",` +
				`"status":422,"detail":"Unknown policyVersion \"2020-01-01\" for aws. Supported versions: 2026-12-01, 2026-12-03",` +
				`"instance":"https://api.doit.com/requests/req_1","code":"validation_failed","retryable":false,` +
				`"details":[{"field":"policyVersion","issue":"unknown_policy_version"}]}`,
			want: []string{
				"Could not resolve the AWS Cloud Connect requirements: The request body or parameters failed validation (HTTP 422, validation_failed).",
				"Supported versions: 2026-12-01, 2026-12-03",
				"- policyVersion: unknown_policy_version",
				"Request ID: req_1",
			},
		},
		{
			name:        "success without JSON",
			status:      http.StatusOK,
			contentType: "text/plain",
			body:        "unexpected",
			want:        []string{"status: 200, body: unexpected"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestCCV2ReqServer(t, tc.status, tc.contentType, tc.body)
			resp := testCCV2ReqRead(t, server.Server, testCCV2ReqConfig(t, s, map[string]attr.Value{
				"scope_kind":     types.StringValue("aws_account"),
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

// TestCloudconnectV2AwsRequirementsRead_UnknownConfig checks the defensive
// guard: no request, every result unknown, the inputs as configured, and an
// omitted echoed input unknown because a read would fill it.
func TestCloudconnectV2AwsRequirementsRead_UnknownConfig(t *testing.T) {
	s := testCCV2ReqSchema(t)
	results := map[string]any{
		"catalog_version": testCCV2ReqUnknown, "variant": testCCV2ReqUnknown, "payer_account_id": testCCV2ReqUnknown,
		"trust_policy_document": testCCV2ReqUnknown, "preconditions": testCCV2ReqUnknown, "identity": testCCV2ReqUnknown,
		"features": testCCV2ReqUnknown, "artifacts": testCCV2ReqUnknown, "follow_ups": testCCV2ReqUnknown,
		"inline_policies": testCCV2ReqUnknown, "managed_policy_arns": testCCV2ReqUnknown, "policies": testCCV2ReqUnknown,
		"auxiliary_roles": testCCV2ReqUnknown, "oidc_providers": testCCV2ReqUnknown,
	}
	for _, tc := range []struct {
		name   string
		config map[string]attr.Value
		inputs map[string]any
	}{
		{
			name:   "unknown account_id",
			config: map[string]attr.Value{"account_id": types.StringUnknown()},
			inputs: map[string]any{
				"account_id": testCCV2ReqUnknown, "management_account_id": testCCV2ReqUnknown, "target_id": testCCV2ReqUnknown,
				"policy_version": testCCV2ReqUnknown, "feature_ids": nil, "feature_inputs": nil, "discovery_inputs": nil, "timeouts": nil,
			},
		},
		{
			name: "unknown feature_ids element with configured echoes",
			config: map[string]attr.Value{
				"account_id":     types.StringValue("123456789012"),
				"policy_version": types.StringValue("2026-12-01"),
				"feature_ids":    testCCV2ReqFeatureIDs(types.StringValue("core"), types.StringUnknown()),
			},
			inputs: map[string]any{
				"account_id": "123456789012", "management_account_id": testCCV2ReqUnknown, "target_id": testCCV2ReqUnknown,
				"policy_version": "2026-12-01", "feature_ids": []any{"core", testCCV2ReqUnknown},
				"feature_inputs": nil, "discovery_inputs": nil, "timeouts": nil,
			},
		},
		{
			name: "unknown bucket name",
			config: map[string]attr.Value{
				"feature_inputs": testCCV2ReqFeatureInputs(t, s, types.StringUnknown()),
			},
			inputs: map[string]any{
				"account_id": testCCV2ReqUnknown, "management_account_id": testCCV2ReqUnknown, "target_id": testCCV2ReqUnknown,
				"policy_version": testCCV2ReqUnknown, "feature_ids": nil,
				"feature_inputs":   map[string]any{"real_time_data": map[string]any{"bucket_name": testCCV2ReqUnknown, "bucket_region": "us-east-1"}},
				"discovery_inputs": nil, "timeouts": nil,
			},
		},
		{
			name: "only timeouts unknown",
			config: map[string]attr.Value{
				"account_id":            types.StringValue("123456789012"),
				"management_account_id": types.StringValue("210987654321"),
				"target_id":             types.StringValue("r-ab12"),
				"policy_version":        types.StringValue("2026-12-01"),
				"timeouts": timeouts.Value{Object: types.ObjectValueMust(
					map[string]attr.Type{"read": types.StringType},
					map[string]attr.Value{"read": types.StringUnknown()})},
			},
			inputs: map[string]any{
				"account_id": "123456789012", "management_account_id": "210987654321", "target_id": "r-ab12",
				"policy_version": "2026-12-01", "feature_ids": nil, "feature_inputs": nil, "discovery_inputs": nil,
				"timeouts": map[string]any{"read": testCCV2ReqUnknown},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.config["scope_kind"] = types.StringValue("aws_account")
			server := newTestCCV2ReqServer(t, http.StatusOK, "application/json", testCCV2ReqMinimalResponse)
			resp := testCCV2ReqRead(t, server.Server, testCCV2ReqConfig(t, s, tc.config))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if got := server.calls.Load(); got != 0 {
				t.Fatalf("requests = %d, want 0", got)
			}
			want := map[string]any{"scope_kind": "aws_account"}
			maps.Copy(want, results)
			maps.Copy(want, tc.inputs)
			assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), want)
		})
	}
}

func TestCloudconnectV2AwsRequirementsSchema_Inputs(t *testing.T) {
	s := testCCV2ReqSchema(t)
	for name, want := range map[string]struct{ required, optional, computed bool }{
		"scope_kind":            {required: true},
		"account_id":            {optional: true, computed: true},
		"management_account_id": {optional: true, computed: true},
		"target_id":             {optional: true, computed: true},
		"policy_version":        {optional: true, computed: true},
		"feature_ids":           {optional: true},
		"feature_inputs":        {optional: true},
		"discovery_inputs":      {optional: true},
		"catalog_version":       {computed: true},
		"policies":              {computed: true},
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
