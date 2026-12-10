package provider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_gcp_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// readBillingV2GcpRequirementsTestConfig reads the data source. Its only input
// is timeouts.
func readBillingV2GcpRequirementsTestConfig(t *testing.T, d *billingV2GcpRequirementsDataSource, unknownTimeouts bool) (billingV2GcpRequirementsDataSourceModel, *datasource.ReadResponse) {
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
	if unknownTimeouts {
		values["timeouts"] = tftypes.NewValue(attrTypes["timeouts"], tftypes.UnknownValue)
	}

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(tftypes.Object{AttributeTypes: attrTypes}, values),
	}}, resp)

	var data billingV2GcpRequirementsDataSourceModel
	if !resp.Diagnostics.HasError() {
		if diags := resp.State.Get(ctx, &data); diags.HasError() {
			t.Fatalf("state: %v", diags)
		}
	}
	return data, resp
}

func TestBillingV2GcpRequirementsDataSource_Read(t *testing.T) {
	server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodPost: {jsonResponse(http.StatusOK, `{"serviceAccountEmail":"doit-billing@example-project.iam.gserviceaccount.com",`+
			`"grants":[{"role":"roles/billing.viewer","target":"billing_account"},{"role":"roles/bigquery.dataViewer","target":"export_dataset"}],`+
			`"prerequisites":["Enable the detailed usage cost export."]}`)},
	})
	d := &billingV2GcpRequirementsDataSource{client: newTestV2Client(t, server)}

	data, resp := readBillingV2GcpRequirementsTestConfig(t, d, false)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if got := data.ServiceAccountEmail.ValueString(); got != "doit-billing@example-project.iam.gserviceaccount.com" {
		t.Errorf("service_account_email = %q", got)
	}
	var grants []datasource_billing_v2_gcp_requirements.GrantsValue
	if diags := data.Grants.ElementsAs(t.Context(), &grants, false); diags.HasError() {
		t.Fatalf("grants: %v", diags)
	}
	var got []string
	for _, grant := range grants {
		got = append(got, grant.Role.ValueString()+" on "+grant.Target.ValueString())
	}
	if want := "roles/billing.viewer on billing_account, roles/bigquery.dataViewer on export_dataset"; strings.Join(got, ", ") != want {
		t.Errorf("grants = %v, want %s", got, want)
	}
	if got := len(data.Prerequisites.Elements()); got != 1 {
		t.Errorf("prerequisites = %d elements, want 1", got)
	}
}

func TestBillingV2GcpRequirementsDataSource_UnknownConfig(t *testing.T) {
	server, recorder := newOnboardingTestServer(t, nil)
	d := &billingV2GcpRequirementsDataSource{client: newTestV2Client(t, server)}

	data, resp := readBillingV2GcpRequirementsTestConfig(t, d, true)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if !data.ServiceAccountEmail.IsUnknown() || !data.Grants.IsUnknown() || !data.Prerequisites.IsUnknown() {
		t.Errorf("results are not all unknown: %+v", data)
	}
	if got := len(recorder.requestKeys(http.MethodPost)); got != 0 {
		t.Errorf("requests = %d, want 0 while the configuration is not fully known", got)
	}
}

func TestBillingV2GcpRequirementsDataSource_ReportsARefusal(t *testing.T) {
	server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodPost: {problemResponse(http.StatusForbidden, "forbidden", false)},
	})
	d := &billingV2GcpRequirementsDataSource{client: newTestV2Client(t, server)}

	_, resp := readBillingV2GcpRequirementsTestConfig(t, d, false)

	errs := resp.Diagnostics.Errors()
	if len(errs) != 1 || errs[0].Summary() != "Error Reading GCP Billing Requirements" {
		t.Fatalf("errors = %v, want one read error", errs)
	}
}

// Lists the API leaves out read as empty, never null, so that a module can
// iterate them.
func TestMapBillingV2GcpRequirementsToModel_NoGrantsOrPrerequisites(t *testing.T) {
	var data billingV2GcpRequirementsDataSourceModel
	diags := mapBillingV2GcpRequirementsToModel(t.Context(), &modelsv2.GcpBillingRequirementsResponse{
		ServiceAccountEmail: "doit-billing@example-project.iam.gserviceaccount.com",
	}, &data)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}

	if data.Grants.IsNull() || len(data.Grants.Elements()) != 0 {
		t.Errorf("grants = %v, want an empty list", data.Grants)
	}
	if data.Prerequisites.IsNull() || len(data.Prerequisites.Elements()) != 0 {
		t.Errorf("prerequisites = %v, want an empty list", data.Prerequisites)
	}
}
