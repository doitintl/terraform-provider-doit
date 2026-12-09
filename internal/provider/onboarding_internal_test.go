package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// newTestV2Client builds the v2 client the way the provider does: on the
// retrying client, so non-2xx statuses become errors as in production.
func newTestV2Client(t *testing.T, server *httptest.Server, customerContext string) *modelsv2.ClientWithResponses {
	t.Helper()
	// NewTestServer starts on the first Client() call and sets server.URL then.
	httpClient := server.Client()
	clients, err := newAPIClientsWithHTTPClient(server.URL, "test-token", customerContext, "1.9.0", "dev", httpClient)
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

// writeProblem writes an RFC 9457 Problem Details body.
func writeProblem(w http.ResponseWriter, status int, code string, retryable bool) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"type":"https://developer.doit.com/errors/%[2]s","title":"t","status":%[1]d,"detail":"d","instance":"https://api.doit.com/requests/req_1","code":%[2]q,"retryable":%[3]t}`, status, code, retryable)
}
