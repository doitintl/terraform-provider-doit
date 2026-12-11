package provider

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_aws_accounts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_azure_subscriptions"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_gcp_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_accounts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_management_groups"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_connections"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_aws_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_gcp_account"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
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

// TestOnboardingDataSourceSchemasMatchResource pins what the data sources'
// conversion relies on (convertGeneratedModel, convertGeneratedList): the
// resource's generated schema, the singular data source's and the list's
// items have the same Terraform type, apart from the resource attributes in
// without, which a read does not return. A spec change that gives one of them
// an attribute the others lack fails here.
func TestOnboardingDataSourceSchemasMatchResource(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	tests := map[string]struct {
		resource map[string]attr.Type
		// without are resource attributes the data sources do not have.
		without  []string
		singular map[string]attr.Type
		// items is the list data source's item type; nil without a list.
		items attr.Type
	}{
		"cloudconnect_v2_aws_account": {
			resource: cloudconnectV2AwsAccountAttrTypes(ctx),
			singular: cloudconnectV2AwsAccountDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_cloudconnect_v2_aws_accounts.ItemsValue{}.Type(ctx),
		},
		"cloudconnect_v2_azure_management_group": {
			resource: cloudconnectV2AzureManagementGroupAttrTypes(ctx),
			singular: cloudconnectV2AzureManagementGroupDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_cloudconnect_v2_azure_management_groups.ItemsValue{}.Type(ctx),
		},
		"cloudconnect_v2_gcp_connection": {
			resource: cloudconnectV2GcpConnectionAttrTypes(ctx),
			singular: cloudconnectV2GcpConnectionDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_cloudconnect_v2_gcp_connections.ItemsValue{}.Type(ctx),
		},
		// activation is only in the response of a create (see
		// billingV2AwsAccountTerraformValue).
		"billing_v2_aws_account": {
			resource: schemaAttrTypes(resource_billing_v2_aws_account.BillingV2AwsAccountResourceSchema(ctx).Attributes),
			without:  []string{"activation"},
			singular: billingV2AwsAccountDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_billing_v2_aws_accounts.ItemsValue{}.Type(ctx),
		},
		"billing_v2_azure_subscription": {
			resource: billingV2AzureSubscriptionAttrTypes(ctx),
			singular: billingV2AzureSubscriptionDataSourceObjectType(ctx).AttrTypes,
			items:    datasource_billing_v2_azure_subscriptions.ItemsValue{}.Type(ctx),
		},
		// The data source converts the resource's model by a Go type
		// conversion, which holds while both have the same attributes.
		"billing_v2_gcp_account": {
			resource: schemaAttrTypes(resource_billing_v2_gcp_account.BillingV2GcpAccountResourceSchema(ctx).Attributes),
			singular: schemaAttrTypes(datasource_billing_v2_gcp_account.BillingV2GcpAccountDataSourceSchema(ctx).Attributes),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
			for attrName, a := range tt.resource {
				want.AttributeTypes[attrName] = a.TerraformType(ctx)
			}
			for _, attrName := range tt.without {
				if _, ok := want.AttributeTypes[attrName]; !ok {
					t.Fatalf("the resource has no %s: drop it from without and the special case in its mapping", attrName)
				}
				delete(want.AttributeTypes, attrName)
			}
			got := map[string]tftypes.Type{"singular": basetypes.ObjectType{AttrTypes: tt.singular}.TerraformType(ctx)}
			if tt.items != nil {
				got["list items"] = tt.items.TerraformType(ctx)
			}
			for label, gotType := range got {
				if !gotType.Equal(want) {
					t.Errorf("%s has type\n%s\nthe resource has\n%s", label, gotType, want)
				}
			}
		})
	}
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
