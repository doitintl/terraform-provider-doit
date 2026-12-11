package provider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// readBillingV2GcpAccountTestConfig reads the data source for id, or for an
// unknown id when id is empty.
func readBillingV2GcpAccountTestConfig(t *testing.T, d *billingV2GcpAccountDataSource, id string) (billingV2GcpAccountDataSourceModel, *datasource.ReadResponse) {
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
	values["id"] = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	if id != "" {
		values["id"] = tftypes.NewValue(tftypes.String, id)
	}

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(tftypes.Object{AttributeTypes: attrTypes}, values),
	}}, resp)

	var data billingV2GcpAccountDataSourceModel
	if !resp.Diagnostics.HasError() {
		if diags := resp.State.Get(ctx, &data); diags.HasError() {
			t.Fatalf("state: %v", diags)
		}
	}
	return data, resp
}

func TestBillingV2GcpAccountDataSource_Read(t *testing.T) {
	server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodGet: {jsonResponse(http.StatusOK, testBillingAccountJSON)},
	})
	d := &billingV2GcpAccountDataSource{client: newTestV2Client(t, server)}

	data, resp := readBillingV2GcpAccountTestConfig(t, d, testBillingAccountID)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	got := []string{data.Id.ValueString(), data.BillingAccountId.ValueString(), data.ExportProjectId.ValueString(), data.ExportDatasetId.ValueString(), data.Status.ValueString()}
	if want := testBillingAccountID + " " + testBillingAccountID + " example-project billing_export pending"; strings.Join(got, " ") != want {
		t.Errorf("read = %v, want %s", got, want)
	}
	if !data.FailureReason.IsNull() {
		t.Errorf("failure_reason = %v, want null", data.FailureReason)
	}
}

// A failed connection whose export is no longer known reads with the reason
// and without the export.
func TestBillingV2GcpAccountDataSource_FailedWithoutExport(t *testing.T) {
	server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodGet: {jsonResponse(http.StatusOK, `{"id":"012345-6789AB-CDEF01","billingAccountId":"012345-6789AB-CDEF01","status":"failed","failureReason":"connect again"}`)},
	})
	d := &billingV2GcpAccountDataSource{client: newTestV2Client(t, server)}

	data, resp := readBillingV2GcpAccountTestConfig(t, d, testBillingAccountID)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if !data.ExportProjectId.IsNull() || !data.ExportDatasetId.IsNull() {
		t.Errorf("export = %v / %v, want null / null", data.ExportProjectId, data.ExportDatasetId)
	}
	if data.Status.ValueString() != "failed" || data.FailureReason.ValueString() != "connect again" {
		t.Errorf("status = %v, failure_reason = %v", data.Status, data.FailureReason)
	}
}

// The spec does not require id in the response; the configured id stays.
func TestBillingV2GcpAccountDataSource_ResponseWithoutID(t *testing.T) {
	server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodGet: {jsonResponse(http.StatusOK, `{"billingAccountId":"012345-6789AB-CDEF01","status":"active"}`)},
	})
	d := &billingV2GcpAccountDataSource{client: newTestV2Client(t, server)}

	data, resp := readBillingV2GcpAccountTestConfig(t, d, testBillingAccountID)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if data.Id.ValueString() != testBillingAccountID {
		t.Errorf("id = %v, want the configured %s", data.Id, testBillingAccountID)
	}
}

func TestBillingV2GcpAccountDataSource_UnknownConfig(t *testing.T) {
	server, recorder := newOnboardingTestServer(t, nil)
	d := &billingV2GcpAccountDataSource{client: newTestV2Client(t, server)}

	data, resp := readBillingV2GcpAccountTestConfig(t, d, "")
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if !data.Id.IsUnknown() || !data.BillingAccountId.IsUnknown() || !data.ExportProjectId.IsUnknown() ||
		!data.ExportDatasetId.IsUnknown() || !data.Status.IsUnknown() || !data.FailureReason.IsUnknown() {
		t.Errorf("results are not all unknown: %+v", data)
	}
	if got := len(recorder.requestKeys(http.MethodGet)); got != 0 {
		t.Errorf("requests = %d, want 0 while the configuration is not fully known", got)
	}
}

func TestBillingV2GcpAccountDataSource_NotConnected(t *testing.T) {
	server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodGet: {problemResponse(http.StatusNotFound, "not_found", false)},
	})
	d := &billingV2GcpAccountDataSource{client: newTestV2Client(t, server)}

	_, resp := readBillingV2GcpAccountTestConfig(t, d, testBillingAccountID)

	errs := resp.Diagnostics.Errors()
	if len(errs) != 1 || errs[0].Summary() != "GCP Billing Account Not Found" {
		t.Fatalf("errors = %v, want one not found error", errs)
	}
	if want := testBillingAccountID + " is not connected to DoiT"; !strings.Contains(errs[0].Detail(), want) {
		t.Errorf("detail %q does not contain %q", errs[0].Detail(), want)
	}
}

func TestBillingV2GcpAccountDataSource_ReportsARefusal(t *testing.T) {
	server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodGet: {problemResponse(http.StatusForbidden, "forbidden", false)},
	})
	d := &billingV2GcpAccountDataSource{client: newTestV2Client(t, server)}

	_, resp := readBillingV2GcpAccountTestConfig(t, d, testBillingAccountID)

	errs := resp.Diagnostics.Errors()
	if len(errs) != 1 || errs[0].Summary() != "Error Reading GCP Billing Account" {
		t.Fatalf("errors = %v, want one read error", errs)
	}
}

// The data source converts the resource's generated model, which holds while
// both have the same attributes of the same types.
func TestBillingV2GcpAccountDataSourceSchemaMatchesResource(t *testing.T) {
	ctx := t.Context()

	want := map[string]tftypes.Type{}
	for name, a := range billingTestSchema(t).Attributes {
		if name != "timeouts" {
			want[name] = a.GetType().TerraformType(ctx)
		}
	}
	got := map[string]tftypes.Type{}
	for name, a := range listDataSourceSchema(ctx, t, NewBillingV2GcpAccountDataSource()).Attributes {
		if name != "timeouts" {
			got[name] = a.GetType().TerraformType(ctx)
		}
	}
	if gotType, wantType := (tftypes.Object{AttributeTypes: got}), (tftypes.Object{AttributeTypes: want}); !gotType.Equal(wantType) {
		t.Errorf("the data source has type\n%s\nwant the resource's\n%s", gotType, wantType)
	}
}
