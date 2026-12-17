package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Shared helpers for unit tests across internal/provider.

var testUnitProvidersProtoV6Factories = map[string]func() (tfprotov6.ProviderServer, error){
	"doit": providerserver.NewProtocol6WithError(New("dev")()),
}

// assertJSONEqual compares v's JSON encoding with want, ignoring key order.
func assertJSONEqual(t *testing.T, v any, want string) {
	t.Helper()
	gotBytes, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got, exp any
	if err := json.Unmarshal(gotBytes, &got); err != nil {
		t.Fatalf("unmarshal got: %v", err)
	}
	if err := json.Unmarshal([]byte(want), &exp); err != nil {
		t.Fatalf("unmarshal want: %v", err)
	}
	if !reflect.DeepEqual(got, exp) {
		t.Errorf("JSON mismatch\n got: %s\nwant: %s", gotBytes, want)
	}
}

func stringList(t *testing.T, elements ...attr.Value) types.List {
	t.Helper()
	l, diags := types.ListValue(types.StringType, elements)
	if diags.HasError() {
		t.Fatalf("list: %v", diags)
	}
	return l
}

func testStrings(t *testing.T, values ...string) types.List {
	t.Helper()
	elements := make([]attr.Value, 0, len(values))
	for _, v := range values {
		elements = append(elements, types.StringValue(v))
	}
	return stringList(t, elements...)
}

func stringListValues(t *testing.T, list types.List) []string {
	t.Helper()
	var out []string
	if diags := list.ElementsAs(t.Context(), &out, false); diags.HasError() {
		t.Fatalf("list: %v", diags)
	}
	return out
}

func assertSingleError(t *testing.T, diags diag.Diagnostics, summary, pathSuffix string) {
	t.Helper()
	if summary == "" {
		if diags.HasError() {
			t.Errorf("unexpected diagnostics: %v", diags)
		}
		return
	}
	if diags.ErrorsCount() != 1 {
		t.Fatalf("errors = %d, want 1: %v", diags.ErrorsCount(), diags)
	}
	d := diags.Errors()[0]
	if d.Summary() != summary {
		t.Errorf("summary = %q, want %q", d.Summary(), summary)
	}
	withPath, ok := d.(diag.DiagnosticWithPath)
	if !ok {
		t.Fatalf("diagnostic has no path: %v", d)
	}
	if got := withPath.Path().String(); !strings.HasSuffix(got, pathSuffix) {
		t.Errorf("path = %q, want suffix %q", got, pathSuffix)
	}
}

// testRequestRecorder records the requests a test server receives.
type testRequestRecorder struct {
	mu       sync.Mutex
	requests []recordedRequest
}

type recordedRequest struct {
	index                     int
	method, path, query, body string
	header                    http.Header
}

func (s *testRequestRecorder) record(r *http.Request) recordedRequest {
	body, _ := io.ReadAll(r.Body)
	req := recordedRequest{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: string(body), header: r.Header.Clone()}
	s.mu.Lock()
	req.index = len(s.requests)
	s.requests = append(s.requests, req)
	s.mu.Unlock()
	return req
}

func (s *testRequestRecorder) all() []recordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recordedRequest(nil), s.requests...)
}

// recordingServer answers every request through handler and records the query
// of each one. It uses the in-memory test network: only a client built from
// server.Client() can reach it, so the recorded calls are complete.
type recordingServer struct {
	*httptest.Server
	mu      sync.Mutex
	queries []url.Values
	paths   []string
}

func newRecordingServer(t *testing.T, handler func(w http.ResponseWriter, q url.Values)) *recordingServer {
	t.Helper()
	rs := &recordingServer{}
	rs.Server = httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rs.mu.Lock()
		rs.queries = append(rs.queries, r.URL.Query())
		rs.paths = append(rs.paths, r.URL.Path)
		rs.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		handler(w, r.URL.Query())
	}))
	return rs
}

func (rs *recordingServer) calls() []url.Values {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return append([]url.Values(nil), rs.queries...)
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// tfPath renders a tftypes path as "config.filters[0].type".
func tfPath(prefix string, p *tftypes.AttributePath) string {
	var b strings.Builder
	b.WriteString(prefix)
	for _, step := range p.Steps() {
		switch s := step.(type) {
		case tftypes.AttributeName:
			if b.Len() > 0 {
				b.WriteString(".")
			}
			b.WriteString(string(s))
		case tftypes.ElementKeyInt:
			fmt.Fprintf(&b, "[%d]", int64(s))
		default:
			fmt.Fprintf(&b, "<%v>", s)
		}
	}
	return b.String()
}

func tfString(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }

func tfNumber(n int64) tftypes.Value { return tftypes.NewValue(tftypes.Number, n) }

// getAttributeTypes returns attribute types from schema attributes.
func getAttributeTypes(ctx context.Context, attrs map[string]schema.Attribute) map[string]tftypes.Type {
	result := make(map[string]tftypes.Type)
	for name, attr := range attrs {
		result[name] = attr.GetType().TerraformType(ctx)
	}
	return result
}

// newTestState builds a state for r with the given top-level string attributes
// set and every other attribute null.
func newTestState(ctx context.Context, t *testing.T, r resource.Resource, values map[string]string) tfsdk.State {
	t.Helper()

	fields := make(map[string]tftypes.Value, len(values))
	for name, value := range values {
		fields[name] = tfString(value)
	}
	return newTypedTestState(ctx, t, r, fields)
}

// newTypedTestState fills unspecified attributes with typed nulls, as in stored state.
func newTypedTestState(ctx context.Context, t *testing.T, r resource.Resource, values map[string]tftypes.Value) tfsdk.State {
	t.Helper()
	var resp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &resp)
	requireNoDiags(t, "resource schema", resp.Diagnostics)

	attrs := getAttributeTypes(ctx, resp.Schema.Attributes)
	fields := make(map[string]tftypes.Value, len(attrs))
	for name, typ := range attrs {
		fields[name] = tftypes.NewValue(typ, nil)
	}
	for name, value := range values {
		typ, ok := attrs[name]
		if !ok {
			t.Fatalf("attribute %q is not in the schema", name)
		}
		if !typ.Equal(value.Type()) {
			t.Fatalf("%s: got %s, want %s", name, value.Type(), typ)
		}
		fields[name] = value
	}
	return tfsdk.State{Schema: resp.Schema, Raw: tftypes.NewValue(tftypes.Object{AttributeTypes: attrs}, fields)}
}

func derefBool(b *bool) any {
	if b == nil {
		return "nil"
	}
	return *b
}

type resourceWithSchema interface {
	Schema(context.Context, resource.SchemaRequest, *resource.SchemaResponse)
}

func resourceSchemaForTest(ctx context.Context, providerResource resourceWithSchema) schema.Schema {
	var response resource.SchemaResponse
	providerResource.Schema(ctx, resource.SchemaRequest{}, &response)
	return response.Schema
}

func assertStringPtr(t *testing.T, label string, got, want *string) {
	t.Helper()
	switch {
	case got == nil && want == nil:
	case got == nil || want == nil:
		t.Errorf("%s data_source = %v, want %v", label, got, want)
	case *got != *want:
		t.Errorf("%s data_source = %q, want %q", label, *got, *want)
	}
}

func requireNoDiags(t *testing.T, what string, diags diag.Diagnostics) {
	t.Helper()
	if diags.HasError() {
		t.Fatalf("%s: %v", what, diags)
	}
}

// newTestAPIClients uses the production retry client for both API versions.
func newTestAPIClients(t *testing.T, server *httptest.Server) *apiClients {
	t.Helper()
	httpClient := server.Client() // starts the server and sets server.URL
	clients, err := newAPIClientsWithHTTPClient(server.URL, "token", "", "test", "dev", httpClient)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	return clients
}

func dataSourceNameForTest(t *testing.T, ds datasource.DataSource) string {
	t.Helper()
	var meta datasource.MetadataResponse
	ds.Metadata(t.Context(), datasource.MetadataRequest{ProviderTypeName: "doit"}, &meta)
	name, ok := strings.CutPrefix(meta.TypeName, "doit_")
	if !ok || name == "" {
		t.Fatalf("%T returned invalid data source type %q, want doit_<name>", ds, meta.TypeName)
	}
	return name
}

func registeredDataSources(t *testing.T) map[string]func() datasource.DataSource {
	t.Helper()
	registered := map[string]func() datasource.DataSource{}
	for _, factory := range (&doitProvider{}).DataSources(t.Context()) {
		name := dataSourceNameForTest(t, factory())
		if _, ok := registered[name]; ok {
			t.Errorf("duplicate data source registration: doit_%s", name)
		}
		registered[name] = factory
	}
	return registered
}

func dataSourceSchemaForTest(ctx context.Context, t *testing.T, ds datasource.DataSource) dsschema.Schema {
	t.Helper()
	var resp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	return resp.Schema
}

// Decode against the actual schema so omitted fields, including nested
// attributes in report queries, get typed nulls.
func dataSourceConfigFromJSON(t *testing.T, typ tftypes.Type, raw string) map[string]tftypes.Value {
	t.Helper()
	config, err := tfprotov6.DynamicValue{JSON: []byte(raw)}.Unmarshal(typ)
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]tftypes.Value
	if inputErr := config.As(&input); inputErr != nil {
		t.Fatal(inputErr)
	}
	return input
}

func dataSourceStateValues(t *testing.T, state tfsdk.State) map[string]tftypes.Value {
	t.Helper()
	var values map[string]tftypes.Value
	if err := state.Raw.As(&values); err != nil {
		t.Fatal(err)
	}
	if values == nil {
		t.Fatal("read did not populate state")
	}
	return values
}

// A read replaces results even when configured (e.g. page_token). Echoed
// inputs take their API value only when omitted. Other inputs stay intact.
func assertDeferredDataSourceState(t *testing.T, s dsschema.Schema, state, config map[string]tftypes.Value, results, echoes []string) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(s.Attributes)) {
		a := s.Attributes[name]
		typ := a.GetType().TerraformType(t.Context())
		want, configured := config[name]
		if !configured {
			want = tftypes.NewValue(typ, nil)
		}
		if (a.IsComputed() && !a.IsOptional() && !a.IsRequired()) ||
			slices.Contains(results, name) || (want.IsNull() && slices.Contains(echoes, name)) {
			want = tftypes.NewValue(typ, tftypes.UnknownValue)
		}
		if got, ok := state[name]; !ok || !got.Equal(want) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
}

// readTestDataSource configures ds with both API clients that reach server
// through the provider's retry client and reads it with config on top of an
// all-null configuration.
func readTestDataSource(t *testing.T, ds datasource.DataSource, server *httptest.Server, config map[string]tftypes.Value) (tfsdk.State, diag.Diagnostics) {
	t.Helper()
	ctx := t.Context()
	clients := newTestAPIClients(t, server)
	configurable, ok := ds.(datasource.DataSourceWithConfigure)
	if !ok {
		t.Fatal("data source does not implement Configure")
	}
	var configureResp datasource.ConfigureResponse
	configurable.Configure(ctx, datasource.ConfigureRequest{ProviderData: clients}, &configureResp)
	if configureResp.Diagnostics.HasError() {
		t.Fatal(configureResp.Diagnostics)
	}

	s := dataSourceSchemaForTest(ctx, t, ds)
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

// readDataSourceFixture serves one JSON response and decodes the resulting
// Terraform state. List data sources take an empty id.
func readDataSourceFixture(t *testing.T, ds datasource.DataSource, id string, fixture, out any) {
	t.Helper()
	body, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	server := newRecordingServer(t, func(w http.ResponseWriter, _ url.Values) {
		writeJSON(w, http.StatusOK, string(body))
	})
	config := map[string]tftypes.Value{}
	if id != "" {
		config["id"] = tftypes.NewValue(tftypes.String, id)
	}
	state, diags := readTestDataSource(t, ds, server.Server, config)
	if diags.HasError() {
		t.Fatalf("Read: %v", diags)
	}
	if diags := state.Get(t.Context(), out); diags.HasError() {
		t.Fatalf("state: %v", diags)
	}
}
