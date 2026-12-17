package provider

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestServiceAccountDataSourceNonJSONResponse(t *testing.T) {
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("wrong content type"))
	}))
	_, diags := readTestDataSource(t, NewServiceAccountDataSource(), server, map[string]tftypes.Value{"id": tfString("sa-1")})
	if !diags.HasError() || !strings.Contains(diags.Errors()[0].Detail(), "status 200") {
		t.Fatalf("diagnostics = %v, want error with status 200", diags)
	}
}
