package provider

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// readPs4cAwsOrganization runs Read of the data source against a fake server.
// The client is the provider's own retry client, so statuses behave as they do
// in production. overrides replace the configured value of an attribute;
// every other attribute is null.
func readPs4cAwsOrganization(t *testing.T, handler http.HandlerFunc, overrides map[string]tftypes.Value) (ps4cAwsOrganizationDataSourceModel, *datasource.ReadResponse) {
	t.Helper()

	server := httptest.NewTestServer(t, handler)
	httpClient := server.Client()
	client, err := newClientWithHTTPClient(server.URL, "test-token", "", "1.9.0", "dev", httpClient)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	d := &ps4cAwsOrganizationDataSource{client: client}
	ctx := t.Context()

	schemaResp := &datasource.SchemaResponse{}
	d.Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("failed to get schema: %v", schemaResp.Diagnostics)
	}

	attrTypes := map[string]tftypes.Type{}
	configValues := map[string]tftypes.Value{}
	for name, attr := range schemaResp.Schema.Attributes {
		tfType := attr.GetType().TerraformType(ctx)
		attrTypes[name] = tfType
		if override, ok := overrides[name]; ok {
			configValues[name] = override
			continue
		}
		configValues[name] = tftypes.NewValue(tfType, nil)
	}

	config := tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(tftypes.Object{AttributeTypes: attrTypes}, configValues),
	}
	readResp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	d.Read(ctx, datasource.ReadRequest{Config: config}, readResp)

	var data ps4cAwsOrganizationDataSourceModel
	if !readResp.Diagnostics.HasError() {
		if diags := readResp.State.Get(ctx, &data); diags.HasError() {
			t.Fatalf("failed to read state: %v", diags)
		}
	}
	return data, readResp
}

// requestLog records the queries of the requests a fake server saw.
type requestLog struct {
	mu      sync.Mutex
	queries []url.Values
}

func (l *requestLog) add(q url.Values) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queries = append(l.queries, q)
}

func (l *requestLog) all() []url.Values {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]url.Values(nil), l.queries...)
}

func stringConfig(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }

func orgDetailHandler(log *requestLog) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.add(r.URL.Query())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"managementAccountId":"123456789012"}`))
	}
}

// TestPs4cAwsOrganizationDataSource_DiscountViewQuery pins that discount_view
// is sent as the discountView query parameter exactly as configured, is left
// out when it is omitted, and that state keeps what was configured (the API
// never returns it).
func TestPs4cAwsOrganizationDataSource_DiscountViewQuery(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		discountView *string
	}{
		{name: "omitted"},
		{name: "none", discountView: new("none")},
		{name: "edp", discountView: new("edp")},
		{name: "ppa", discountView: new("ppa")},
		{name: "edp_ppa", discountView: new("edp_ppa")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			overrides := map[string]tftypes.Value{"management_account_id": stringConfig("123456789012")}
			if tc.discountView != nil {
				overrides["discount_view"] = stringConfig(*tc.discountView)
			}

			var log requestLog
			data, resp := readPs4cAwsOrganization(t, orgDetailHandler(&log), overrides)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}

			queries := log.all()
			if len(queries) != 1 {
				t.Fatalf("expected 1 request, got %d", len(queries))
			}
			got, present := queries[0]["discountView"]
			if tc.discountView == nil {
				if present {
					t.Errorf("discountView must not be sent when omitted, got %q", got)
				}
				if !data.DiscountView.IsNull() {
					t.Errorf("discount_view must stay null in state when omitted, got %v", data.DiscountView)
				}
				return
			}
			if len(got) != 1 || got[0] != *tc.discountView {
				t.Errorf("discountView query = %q, want [%q]", got, *tc.discountView)
			}
			if data.DiscountView.IsNull() || data.DiscountView.IsUnknown() || data.DiscountView.ValueString() != *tc.discountView {
				t.Errorf("discount_view in state = %v, want %q", data.DiscountView, *tc.discountView)
			}
		})
	}
}

// TestPs4cAwsOrganizationDataSource_UnknownInputGuard pins that an unknown
// configuration value, discount_view included, makes no request, sets every
// API-sourced attribute unknown and leaves the inputs as configured.
func TestPs4cAwsOrganizationDataSource_UnknownInputGuard(t *testing.T) {
	t.Parallel()

	unknownString := tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	unknownTimeouts := tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{"read": tftypes.String}}, tftypes.UnknownValue)
	cases := []struct {
		name             string
		managementID     tftypes.Value
		discountView     *tftypes.Value // nil: omitted
		timeouts         *tftypes.Value // nil: omitted
		wantDiscountView func(t *testing.T, data ps4cAwsOrganizationDataSourceModel)
	}{
		{
			name:         "unknown management_account_id, discount_view omitted",
			managementID: unknownString,
			wantDiscountView: func(t *testing.T, d ps4cAwsOrganizationDataSourceModel) {
				t.Helper()
				if !d.DiscountView.IsNull() {
					t.Errorf("discount_view = %v, want null", d.DiscountView)
				}
			},
		},
		{
			name:         "known management_account_id, unknown discount_view",
			managementID: stringConfig("123456789012"),
			discountView: &unknownString,
			wantDiscountView: func(t *testing.T, d ps4cAwsOrganizationDataSourceModel) {
				t.Helper()
				if !d.DiscountView.IsUnknown() {
					t.Errorf("discount_view = %v, want unknown", d.DiscountView)
				}
			},
		},
		{
			name:         "unknown management_account_id, known discount_view",
			managementID: unknownString,
			discountView: func() *tftypes.Value { v := stringConfig("edp"); return &v }(),
			wantDiscountView: func(t *testing.T, d ps4cAwsOrganizationDataSourceModel) {
				t.Helper()
				if d.DiscountView.IsNull() || d.DiscountView.IsUnknown() || d.DiscountView.ValueString() != "edp" {
					t.Errorf("discount_view = %v, want %q", d.DiscountView, "edp")
				}
			},
		},
		{
			name:         "known inputs, unknown timeouts",
			managementID: stringConfig("123456789012"),
			timeouts:     &unknownTimeouts,
			wantDiscountView: func(t *testing.T, d ps4cAwsOrganizationDataSourceModel) {
				t.Helper()
				if !d.DiscountView.IsNull() {
					t.Errorf("discount_view = %v, want null", d.DiscountView)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			overrides := map[string]tftypes.Value{"management_account_id": tc.managementID}
			if tc.timeouts != nil {
				overrides["timeouts"] = *tc.timeouts
			}
			if tc.discountView != nil {
				overrides["discount_view"] = *tc.discountView
			}

			var log requestLog
			data, resp := readPs4cAwsOrganization(t, orgDetailHandler(&log), overrides)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if n := len(log.all()); n != 0 {
				t.Errorf("expected no request for an unknown input, got %d", n)
			}

			for name, unknown := range map[string]bool{
				"display_name":              data.DisplayName.IsUnknown(),
				"savings_plans_sync_time":   data.SavingsPlansSyncTime.IsUnknown(),
				"onboarding_status":         data.OnboardingStatus.IsUnknown(),
				"stats30d":                  data.Stats30d.IsUnknown(),
				"savings_totals":            data.SavingsTotals.IsUnknown(),
				"monthly_potential_savings": data.MonthlyPotentialSavings.IsUnknown(),
				"monthly_stats":             data.MonthlyStats.IsUnknown(),
				"daily_coverage":            data.DailyCoverage.IsUnknown(),
			} {
				if !unknown {
					t.Errorf("%s must be unknown", name)
				}
			}
			tc.wantDiscountView(t, data)
		})
	}
}
