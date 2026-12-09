package provider

import (
	"maps"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// readGcpRequirementsTestConfig reads the data source with a configuration in
// which every attribute is null except overrides.
func readGcpRequirementsTestConfig(t *testing.T, d *cloudconnectV2GcpRequirementsDataSource, overrides map[string]tftypes.Value) *datasource.ReadResponse {
	t.Helper()
	ctx := t.Context()

	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", schemaResp.Diagnostics)
	}

	attrTypes := map[string]tftypes.Type{}
	values := map[string]tftypes.Value{}
	for name, a := range schemaResp.Schema.Attributes {
		tfType := a.GetType().TerraformType(ctx)
		attrTypes[name] = tfType
		values[name] = tftypes.NewValue(tfType, nil)
	}
	maps.Copy(values, overrides)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(tftypes.Object{AttributeTypes: attrTypes}, values),
	}}, resp)
	return resp
}

func TestCloudconnectV2GcpRequirementsDataSource_UnknownConfig(t *testing.T) {
	server, recorder := newBillingTestServer(t, nil)
	d := &cloudconnectV2GcpRequirementsDataSource{client: newTestV2Client(t, server, "")}

	tests := []struct {
		name              string
		policyVersion     tftypes.Value
		wantPolicyVersion types.String
	}{
		{name: "policy version omitted", policyVersion: tftypes.NewValue(tftypes.String, nil), wantPolicyVersion: types.StringUnknown()},
		{name: "policy version pinned", policyVersion: tftypes.NewValue(tftypes.String, "2026-12-01"), wantPolicyVersion: types.StringValue("2026-12-01")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := readGcpRequirementsTestConfig(t, d, map[string]tftypes.Value{
				"scope_kind":     tftypes.NewValue(tftypes.String, "gcp_project"),
				"project_id":     tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
				"policy_version": tt.policyVersion,
			})
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}

			var data cloudconnectV2GcpRequirementsDataSourceModel
			if diags := resp.State.Get(t.Context(), &data); diags.HasError() {
				t.Fatalf("state: %v", diags)
			}
			if !data.PolicyVersion.Equal(tt.wantPolicyVersion) {
				t.Errorf("policy_version = %v, want %v", data.PolicyVersion, tt.wantPolicyVersion)
			}
			if !data.CatalogVersion.IsUnknown() || !data.Permissions.IsUnknown() || !data.AdditionalScopes.IsUnknown() ||
				!data.Features.IsUnknown() || !data.Artifacts.IsUnknown() || !data.FollowUps.IsUnknown() ||
				!data.Identity.IsUnknown() || !data.Preconditions.IsUnknown() {
				t.Errorf("results are not all unknown: %+v", data)
			}
		})
	}

	if got := len(recorder.requestKeys(http.MethodPost)); got != 0 {
		t.Errorf("requests = %d, want 0 while the configuration is not fully known", got)
	}
}

func TestCloudconnectV2GcpRequirementsDataSource_ReportsARefusal(t *testing.T) {
	server, _ := newBillingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodPost: {problemResponse(http.StatusUnprocessableEntity, "validation_failed", false)},
	})
	d := &cloudconnectV2GcpRequirementsDataSource{client: newTestV2Client(t, server, "")}

	resp := readGcpRequirementsTestConfig(t, d, map[string]tftypes.Value{
		"scope_kind": tftypes.NewValue(tftypes.String, "gcp_project"),
		"project_id": tftypes.NewValue(tftypes.String, "example-project"),
	})

	errs := resp.Diagnostics.Errors()
	if len(errs) != 1 || errs[0].Summary() != "Error Reading GCP Cloud Connect Requirements" {
		t.Fatalf("errors = %v, want one read error", errs)
	}
}

func TestCloudconnectV2GcpRequirementsToRequest_PolicyVersion(t *testing.T) {
	tests := []struct {
		name          string
		policyVersion types.String
		want          any
		wantSent      bool
	}{
		{name: "omitted is left out", policyVersion: types.StringNull()},
		{name: "pinned is sent", policyVersion: types.StringValue("2026-12-01"), want: "2026-12-01", wantSent: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var data cloudconnectV2GcpRequirementsDataSourceModel
			data.ScopeKind = types.StringValue("gcp_project")
			data.ProjectId = types.StringValue("example-project")
			data.PolicyVersion = tt.policyVersion
			data.FeatureIds = types.SetNull(types.StringType)
			data.FeatureInputs = types.ObjectNull(nil)
			data.IdentityInputs = types.ObjectNull(nil)

			body, diags := data.toRequest(t.Context())
			if diags.HasError() {
				t.Fatalf("diagnostics: %v", diags)
			}
			got := requestJSON(t, body)
			value, sent := got["policyVersion"]
			if sent != tt.wantSent || value != tt.want {
				t.Errorf("policyVersion = %v (sent %v), want %v (sent %v)", value, sent, tt.want, tt.wantSent)
			}
		})
	}
}
