package provider

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// headerRecorder is an httptest handler that records the headers of every
// request.
type headerRecorder struct {
	mu      sync.Mutex
	headers []http.Header
}

func (h *headerRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	h.headers = append(h.headers, r.Header.Clone())
	h.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"email":"test@example.com"}`))
}

// sendV2 sends a request the way the generated v2 operations do: built for
// the client's server, edited by the client's request editors, sent through its
// doer. The v2 client has no generated operations until a v2 resource or data
// source is configured, so the test goes through the client's fields.
func sendV2(t *testing.T, client *modelsv2.ClientWithResponses) {
	t.Helper()
	base, ok := client.ClientInterface.(*modelsv2.Client)
	if !ok {
		t.Fatalf("v2 ClientInterface is %T, want *modelsv2.Client", client.ClientInterface)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base.Server+"onboarding/v2/billing/gcp/accounts/x", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range base.RequestEditors {
		if editErr := edit(t.Context(), req); editErr != nil {
			t.Fatalf("request editor: %v", editErr)
		}
	}
	resp, err := base.Client.Do(req)
	if err != nil {
		t.Fatalf("v2 request: %v", err)
	}
	_ = resp.Body.Close()
}

// TestNewAPIClients_SharedSettings checks that the v1 and v2 clients share one
// transport and send the same host, token, User-Agent and tenant header.
func TestNewAPIClients_SharedSettings(t *testing.T) {
	// Not parallel — uses t.Setenv
	t.Setenv("TF_APPEND_USER_AGENT", "ci/1")

	for _, tenant := range []string{"tenant-1", ""} {
		recorder := &headerRecorder{}
		server := httptest.NewTestServer(t, recorder)
		httpClient := server.Client()

		clients, err := newAPIClientsWithHTTPClient(server.URL, "test-token", tenant, "1.9.0", "1.0.0", httpClient)
		if err != nil {
			t.Fatalf("newAPIClientsWithHTTPClient() error = %v", err)
		}

		v1, ok := clients.v1.ClientInterface.(*models.Client)
		if !ok {
			t.Fatalf("v1 ClientInterface is %T", clients.v1.ClientInterface)
		}
		v2, ok := clients.v2.ClientInterface.(*modelsv2.Client)
		if !ok {
			t.Fatalf("v2 ClientInterface is %T", clients.v2.ClientInterface)
		}
		if v1.Client != v2.Client {
			t.Error("v1 and v2 clients use different transports, want one shared DCIRetryClient")
		}
		if _, ok := v2.Client.(*DCIRetryClient); !ok {
			t.Errorf("v2 transport is %T, want *DCIRetryClient", v2.Client)
		}
		if v1.Server != v2.Server {
			t.Errorf("servers differ: v1 %q, v2 %q", v1.Server, v2.Server)
		}

		resp, err := clients.v1.Validate(t.Context())
		if err != nil {
			t.Fatalf("v1 Validate() error = %v", err)
		}
		_ = resp.Body.Close()
		sendV2(t, clients.v2)

		if len(recorder.headers) != 2 {
			t.Fatalf("requests = %d, want 2", len(recorder.headers))
		}
		for i, h := range recorder.headers {
			name := []string{"v1", "v2"}[i]
			if got := h.Get("Authorization"); got != "Bearer test-token" {
				t.Errorf("%s Authorization = %q", name, got)
			}
			if got, want := h.Get("User-Agent"), "Terraform/1.9.0 terraform-provider-doit/1.0.0 ci/1"; got != want {
				t.Errorf("%s User-Agent = %q, want %q", name, got, want)
			}
			if got, present := h.Get("X-Tenant-Id"), len(h.Values("X-Tenant-Id")) > 0; got != tenant || (tenant == "" && present) {
				t.Errorf("%s X-Tenant-Id = %q (present %v), want %q", name, got, present, tenant)
			}
		}
	}
}

// TestProviderDataHelpers covers the provider data contract of Configure.
func TestProviderDataHelpers(t *testing.T) {
	t.Parallel()

	clients := &apiClients{}
	for _, tt := range []struct {
		name        string
		helper      func(any) (*apiClients, diag.Diagnostics)
		wantSummary string
	}{
		{"resource", resourceClients, "Unexpected Resource Configure Type"},
		{"data source", dataSourceClients, "Unexpected Data Source Configure Type"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, diags := tt.helper(nil)
			if got != nil || diags.HasError() {
				t.Errorf("nil provider data = %v, %v; want nil without diagnostics", got, diags)
			}

			got, diags = tt.helper(clients)
			if got != clients || diags.HasError() {
				t.Errorf("*apiClients = %v, %v; want it back without diagnostics", got, diags)
			}

			for _, wrong := range []any{&models.ClientWithResponses{}, (*apiClients)(nil), "x"} {
				got, diags = tt.helper(wrong)
				if got != nil || !diags.HasError() {
					t.Errorf("%T: got %v, %v; want nil and an error", wrong, got, diags)
					continue
				}
				if summary := diags.Errors()[0].Summary(); summary != tt.wantSummary {
					t.Errorf("%T: summary = %q, want %q", wrong, summary, tt.wantSummary)
				}
				if _, typedNil := wrong.(*apiClients); typedNil {
					if detail := diags.Errors()[0].Detail(); !strings.Contains(detail, "got: nil *provider.apiClients") {
						t.Errorf("typed nil: detail = %q, want it to say nil", detail)
					}
				}
			}
		})
	}
}

// TestProviderConfigureContract configures every resource and data source the
// provider registers. ProviderData is typed any, so a Configure that still
// expects another type compiles and only fails when Terraform runs.
func TestProviderConfigureContract(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	p := &doitProvider{}
	clients := &apiClients{v1: &models.ClientWithResponses{}, v2: &modelsv2.ClientWithResponses{}}

	for _, newResource := range p.Resources(ctx) {
		r := newResource()
		configurable, ok := r.(resource.ResourceWithConfigure)
		if !ok {
			continue
		}
		var meta resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "doit"}, &meta)

		for _, tt := range []struct {
			data        any
			wantSummary string // empty: no diagnostics
		}{
			{data: nil}, // as during validation, before the provider is configured
			{data: clients},
			{data: clients.v1, wantSummary: "Unexpected Resource Configure Type"},
		} {
			var resp resource.ConfigureResponse
			configurable.Configure(ctx, resource.ConfigureRequest{ProviderData: tt.data}, &resp)
			checkConfigureDiagnostics(t, meta.TypeName, tt.data, resp.Diagnostics, tt.wantSummary)
		}
	}

	for _, newDataSource := range p.DataSources(ctx) {
		d := newDataSource()
		configurable, ok := d.(datasource.DataSourceWithConfigure)
		if !ok {
			continue
		}
		var meta datasource.MetadataResponse
		d.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "doit"}, &meta)

		for _, tt := range []struct {
			data        any
			wantSummary string // empty: no diagnostics
		}{
			{data: nil}, // as during validation, before the provider is configured
			{data: clients},
			{data: clients.v1, wantSummary: "Unexpected Data Source Configure Type"},
		} {
			var resp datasource.ConfigureResponse
			configurable.Configure(ctx, datasource.ConfigureRequest{ProviderData: tt.data}, &resp)
			checkConfigureDiagnostics(t, meta.TypeName, tt.data, resp.Diagnostics, tt.wantSummary)
		}
	}
}

// checkConfigureDiagnostics checks the diagnostics of one Configure call of
// TestProviderConfigureContract: none when wantSummary is empty, otherwise
// exactly one error with that summary.
func checkConfigureDiagnostics(t *testing.T, typeName string, data any, diags diag.Diagnostics, wantSummary string) {
	t.Helper()
	if wantSummary == "" {
		if diags.HasError() {
			t.Errorf("%s: Configure(%T) = %v, want no diagnostics", typeName, data, diags)
		}
		return
	}
	if errs := diags.Errors(); len(errs) != 1 || errs[0].Summary() != wantSummary {
		t.Errorf("%s: Configure(%T) = %v, want one error %q", typeName, data, diags, wantSummary)
	}
}
