package provider

import (
	"encoding/json"
	"testing"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_gcp_connection"
)

func TestMapCloudconnectV2GcpConnectionToModel_HealthAndChecks(t *testing.T) {
	ctx := t.Context()
	body := `{"id":"google-cloud-100000000000000000001","scopeKind":"gcp_project","projectId":"example-project",` +
		`"serviceAccount":{"email":"doit-cmp@example-project.iam.gserviceaccount.com","uniqueId":"100000000000000000001","projectId":"example-project"},` +
		`"featureIds":["core"],` +
		`"featureVerification":{"status":"failed","checks":[{"bindingId":"binding_gcp_project_example","featureId":"core",` +
		`"status":"failed","errorCode":"required_permission_missing","missingPermissions":["resourcemanager.projects.get"],` +
		`"observationTime":"2026-12-08T10:00:00Z"}]},` +
		`"health":{"status":"healthy","features":[{"featureId":"core","status":"healthy"}],"vpcServiceControls":"not_applicable"}}`

	var resp modelsv2.GcpCloudConnectConnection
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	var state cloudconnectV2GcpConnectionResourceModel
	if diags := mapCloudconnectV2GcpConnectionToModel(ctx, &resp, &state); diags.HasError() {
		t.Fatalf("unexpected errors: %v", diags)
	}

	if got := state.Health.Status.ValueString(); got != "healthy" {
		t.Errorf("health.status = %q, want healthy", got)
	}
	if got := state.Health.VpcServiceControls.ValueString(); got != "not_applicable" {
		t.Errorf("health.vpc_service_controls = %q, want not_applicable", got)
	}
	if !state.Health.WorkloadIdentityFederation.IsNull() {
		t.Errorf("health.workload_identity_federation = %v, want null", state.Health.WorkloadIdentityFederation)
	}
	if got := len(state.Health.Features.Elements()); got != 1 {
		t.Errorf("health.features = %d elements, want 1", got)
	}

	checks := state.FeatureVerification.Checks.Elements()
	if len(checks) != 1 {
		t.Fatalf("feature_verification.checks = %d elements, want 1", len(checks))
	}
	check, ok := checks[0].(resource_cloudconnect_v2_gcp_connection.ChecksValue)
	if !ok {
		t.Fatalf("check type = %T", checks[0])
	}
	if got := check.ErrorCode.ValueString(); got != "required_permission_missing" {
		t.Errorf("check error_code = %q", got)
	}
	if got := len(check.MissingPermissions.Elements()); got != 1 {
		t.Errorf("check missing_permissions = %d elements, want 1", got)
	}
	if got := check.ObservationTime.ValueString(); got != "2026-12-08T10:00:00Z" {
		t.Errorf("check observation_time = %q", got)
	}
}

func TestMapCloudconnectV2GcpConnectionToModel_NoHealthYet(t *testing.T) {
	var resp modelsv2.GcpCloudConnectConnection
	if err := json.Unmarshal([]byte(testGcpConnectionJSON), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	var state cloudconnectV2GcpConnectionResourceModel
	if diags := mapCloudconnectV2GcpConnectionToModel(t.Context(), &resp, &state); diags.HasError() {
		t.Fatalf("unexpected errors: %v", diags)
	}

	if !state.Health.IsNull() {
		t.Errorf("health = %v, want null", state.Health)
	}
	if got := len(state.FeatureVerification.Checks.Elements()); got != 0 {
		t.Errorf("feature_verification.checks = %d elements, want none", got)
	}
}

func TestMapCloudconnectV2GcpRequirementsToModel_ScopeWidePermissions(t *testing.T) {
	body := `{"catalogVersion":"sha256:abc","policyVersion":"2026-12-01","scopeKind":"gcp_project","projectId":"example-project",` +
		`"preconditions":{"status":"satisfied","findings":[]},"identity":{"status":"satisfied"},"features":[],` +
		`"artifacts":[{"artifactId":"gcp-iam","kind":"iam_changes","registration":"api","requirementsSatisfied":true}],` +
		`"followUps":[],"permissions":["resourcemanager.projects.get","bigquery.jobs.create"],` +
		`"additionalScopes":[{"scopeKind":"gcp_billing_account","recipient":"service_account","phase":"registration","permissions":["billing.accounts.get"]}]}`

	var resp modelsv2.GcpRequirementsResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	var data cloudconnectV2GcpRequirementsDataSourceModel
	if diags := mapCloudconnectV2GcpRequirementsToModel(t.Context(), &resp, &data); diags.HasError() {
		t.Fatalf("unexpected errors: %v", diags)
	}

	if got := data.PolicyVersion.ValueString(); got != "2026-12-01" {
		t.Errorf("policy_version = %q", got)
	}
	if got := len(data.Permissions.Elements()); got != 2 {
		t.Errorf("permissions = %d elements, want 2", got)
	}
	if got := len(data.AdditionalScopes.Elements()); got != 1 {
		t.Errorf("additional_scopes = %d elements, want 1", got)
	}
	if got := len(data.Artifacts.Elements()); got != 1 {
		t.Errorf("artifacts = %d elements, want 1", got)
	}
}
