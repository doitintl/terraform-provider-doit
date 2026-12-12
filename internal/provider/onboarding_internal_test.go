package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// newTestV2Client builds the v2 client the way the provider does: on the
// retrying client, so non-2xx statuses become errors as in production.
func newTestV2Client(t *testing.T, server *httptest.Server) *modelsv2.ClientWithResponses {
	t.Helper()
	// NewTestServer starts on the first Client() call and sets server.URL then.
	httpClient := server.Client()
	clients, err := newAPIClientsWithHTTPClient(server.URL, "test-token", "", "1.9.0", "dev", httpClient)
	if err != nil {
		t.Fatalf("failed to create clients: %v", err)
	}
	return clients.v2
}

// onboardingTestRaw builds a plan or state value for a resource schema the way
// the framework plans a create: Computed attributes are unknown, every other
// attribute is null, and overrides replace both.
func onboardingTestRaw(t *testing.T, s schema.Schema, overrides map[string]tftypes.Value) tftypes.Value {
	t.Helper()
	ctx := t.Context()
	attrTypes := map[string]tftypes.Type{}
	values := map[string]tftypes.Value{}
	for name, a := range s.Attributes {
		tfType := a.GetType().TerraformType(ctx)
		attrTypes[name] = tfType
		if override, ok := overrides[name]; ok {
			values[name] = override
			continue
		}
		if a.IsComputed() {
			values[name] = tftypes.NewValue(tfType, tftypes.UnknownValue)
			continue
		}
		values[name] = tftypes.NewValue(tfType, nil)
	}
	for name := range overrides {
		if _, ok := s.Attributes[name]; !ok {
			t.Fatalf("override %q is not an attribute of the schema", name)
		}
	}
	return tftypes.NewValue(tftypes.Object{AttributeTypes: attrTypes}, values)
}

// onboardingTestServer answers each request with the next response of its method
// and records the Idempotency-Key of every request.
type onboardingTestServer struct {
	mu        sync.Mutex
	responses map[string][]func(http.ResponseWriter)
	keys      map[string][]string
}

func newOnboardingTestServer(t *testing.T, responses map[string][]func(http.ResponseWriter)) (*httptest.Server, *onboardingTestServer) {
	t.Helper()
	recorder := &onboardingTestServer{responses: responses, keys: map[string][]string{}}
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.mu.Lock()
		recorder.keys[r.Method] = append(recorder.keys[r.Method], r.Header.Get("Idempotency-Key"))
		queue := recorder.responses[r.Method]
		var respond func(http.ResponseWriter)
		if len(queue) > 0 {
			respond = queue[0]
			if len(queue) > 1 {
				recorder.responses[r.Method] = queue[1:]
			}
		}
		recorder.mu.Unlock()
		if respond == nil {
			w.WriteHeader(http.StatusNotImplemented)
			return
		}
		respond(w)
	}))
	return server, recorder
}

func (s *onboardingTestServer) requestKeys(method string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.keys[method]...)
}

func jsonResponse(status int, body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func problemResponse(status int, code string, retryable bool) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		writeCCV2Response(w, status, "application/problem+json", testCCV2Problem(status, code, retryable))
	}
}

// testCCV2Problem is a Problem Details body with code.
func testCCV2Problem(status int, code string, retryable bool) string {
	r := "false"
	if retryable {
		r = "true"
	}
	return `{"type": "about:blank", "title": "Refused", "status": ` + strconv.Itoa(status) + `,
	  "code": "` + code + `", "retryable": ` + r + `, "details": [{"issue": "refused"}]}`
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// testCCV2Server records the requests a test server receives.
type testCCV2Server struct {
	mu       sync.Mutex
	requests []testCCV2Request
}

type testCCV2Request struct {
	method, path, query, body string
	header                    http.Header
}

func (s *testCCV2Server) record(r *http.Request) testCCV2Request {
	body, _ := io.ReadAll(r.Body)
	req := testCCV2Request{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: string(body), header: r.Header.Clone()}
	s.mu.Lock()
	s.requests = append(s.requests, req)
	s.mu.Unlock()
	return req
}

func (s *testCCV2Server) all() []testCCV2Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]testCCV2Request(nil), s.requests...)
}

func writeCCV2Response(w http.ResponseWriter, status int, contentType, body string) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func summaries(diags diag.Diagnostics) []string {
	var out []string
	for _, d := range diags {
		out = append(out, d.Severity().String()+": "+d.Summary())
	}
	return out
}

// assertCCV2Diagnostic checks that diags is empty (want "") or exactly one
// error with summary want on the attribute path wantPath.
func assertCCV2Diagnostic(t *testing.T, diags diag.Diagnostics, want string, wantPath path.Path) {
	t.Helper()
	if want == "" {
		if len(diags) != 0 {
			t.Fatalf("diagnostics = %v, want none", diags)
		}
		return
	}
	if len(diags) != 1 || diags.ErrorsCount() != 1 {
		t.Fatalf("diagnostics = %v, want exactly one error %q", diags, want)
	}
	if diags[0].Summary() != want {
		t.Errorf("summary = %q, want %q", diags[0].Summary(), want)
	}
	withPath, ok := diags[0].(interface{ Path() path.Path })
	if !ok || !withPath.Path().Equal(wantPath) {
		t.Errorf("diagnostic path = %v, want %s", diags[0], wantPath)
	}
}

func assertDistinctKeys(t *testing.T, keys []string, want int) {
	t.Helper()
	if len(keys) != want {
		t.Fatalf("requests = %d, want %d", len(keys), want)
	}
	seen := map[string]bool{}
	for _, key := range keys {
		if key == "" || seen[key] {
			t.Errorf("Idempotency-Keys = %v, want %d distinct non-empty keys", keys, want)
			return
		}
		seen[key] = true
	}
}

// testDataSourceStateJSON renders the whole state as JSON for exact
// comparisons.
func testDataSourceStateJSON(t *testing.T, state tfsdk.State) string {
	t.Helper()
	return testJSON(t, testTerraformValueToAny(t, state.Raw))
}

func testJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// testTerraformValueToAny converts a known tftypes value to Go values for JSON.
func testTerraformValueToAny(t *testing.T, v tftypes.Value) any {
	t.Helper()
	if !v.IsKnown() {
		return "<unknown>"
	}
	if v.IsNull() {
		return nil
	}
	switch {
	case v.Type().Is(tftypes.String):
		var s string
		_ = v.As(&s)
		return s
	case v.Type().Is(tftypes.Bool):
		var b bool
		_ = v.As(&b)
		return b
	case v.Type().Is(tftypes.Object{}), v.Type().Is(tftypes.Map{}):
		var m map[string]tftypes.Value
		_ = v.As(&m)
		out := map[string]any{}
		for k, e := range m {
			out[k] = testTerraformValueToAny(t, e)
		}
		return out
	case v.Type().Is(tftypes.List{}):
		var l []tftypes.Value
		_ = v.As(&l)
		out := []any{}
		for _, e := range l {
			out = append(out, testTerraformValueToAny(t, e))
		}
		return out
	}
	t.Fatalf("unsupported type %s", v.Type())
	return nil
}

// testTerraformValueToAnyWithNumbers is testTerraformValueToAny for a state
// whose only number is row_count, which it replaces with "<number>" (checked
// separately).
func testTerraformValueToAnyWithNumbers(t *testing.T, raw tftypes.Value) map[string]any {
	t.Helper()
	var attrs map[string]tftypes.Value
	if err := raw.As(&attrs); err != nil {
		t.Fatal(err)
	}
	out := map[string]any{}
	for name, v := range attrs {
		if v.Type().Is(tftypes.Number) {
			if v.IsNull() {
				out[name] = nil
			} else {
				out[name] = "<number>"
			}
			continue
		}
		out[name] = testTerraformValueToAny(t, v)
	}
	return out
}
