package provider

import (
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Helpers shared by the unit tests of the onboarding (v2) requirements data
// sources across clouds and products.

// testCCV2ReqUnknown stands for an unknown value in the JSON form of a state.
const testCCV2ReqUnknown = "<unknown>"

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

func testCCV2ReqFeatureIDs(values ...attr.Value) types.Set {
	return types.SetValueMust(types.StringType, values)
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
