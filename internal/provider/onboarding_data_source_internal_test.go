package provider

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Helpers shared by the unit tests of the onboarding (v2) data sources.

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

// newCCV2ListServerAt answers listPath with body, any other path with 404,
// and passes each request's raw query to record (when set).
func newCCV2ListServerAt(t *testing.T, listPath string, record func(query string), body string) *httptest.Server {
	t.Helper()
	return httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != listPath {
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
			return
		}
		if record != nil {
			record(r.URL.RawQuery)
		}
		writeCCV2Response(w, http.StatusOK, "application/json", body)
	}))
}

// TestOnboardingListPageTokenDescriptions checks the page_token notes of the
// onboarding list data sources: every list fails the read on an invalid
// token, and the Cloud Connect lists also bind a token to its filter.
func TestOnboardingListPageTokenDescriptions(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		newDS      func() datasource.DataSource
		filterNote bool
	}{
		"cloudconnect_v2_aws_accounts":            {NewCloudconnectV2AwsAccountsDataSource, true},
		"cloudconnect_v2_azure_management_groups": {NewCloudconnectV2AzureManagementGroupsDataSource, true},
		"cloudconnect_v2_gcp_connections":         {NewCloudconnectV2GcpConnectionsDataSource, true},
		"billing_v2_aws_accounts":                 {NewBillingV2AwsAccountsDataSource, false},
		"billing_v2_azure_subscriptions":          {NewBillingV2AzureSubscriptionsDataSource, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var resp datasource.SchemaResponse
			tc.newDS().Schema(t.Context(), datasource.SchemaRequest{}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			got := resp.Schema.Attributes["page_token"].GetMarkdownDescription()
			if !strings.Contains(got, "fails the read; read again without `page_token` to start over.") {
				t.Errorf("page_token description %q does not say that an invalid token fails the read", got)
			}
			if gotFilter := strings.Contains(got, "works only with the `filter` it was returned for"); gotFilter != tc.filterNote {
				t.Errorf("page_token description %q: filter note = %v, want %v", got, gotFilter, tc.filterNote)
			}
		})
	}
}
