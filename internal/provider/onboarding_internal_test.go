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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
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
