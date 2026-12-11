package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestBillingV2AwsAccountsDataSourceRead(t *testing.T) {
	t.Parallel()

	body := `{"items": [` + testBillingAwsActiveJSON(`"b1.a"`, false) + `, ` + testBillingAwsPendingJSON + `], "rowCount": 2}`
	server, requests := testCCV2JSONServer(t, http.StatusOK, "application/json", body)
	state, diags := readTestCCV2DataSource(t, NewBillingV2AwsAccountsDataSource(), server, nil)
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("made %d requests, want 1", n)
	}
	want := map[string]any{
		"items":       []any{testBillingAwsActiveDataSourceItem(`"b1.a"`), testBillingAwsPendingDataSourceItem()},
		"row_count":   "<number>",
		"page_token":  nil,
		"max_results": nil,
		"timeouts":    nil,
	}
	got := testTerraformValueToAnyWithNumbers(t, state.Raw)
	if gotJSON, wantJSON := testJSON(t, got), testJSON(t, want); gotJSON != wantJSON {
		t.Errorf("state =\n%s\nwant\n%s", gotJSON, wantJSON)
	}
	var rowCount int64
	if d := state.GetAttribute(t.Context(), path.Root("row_count"), &rowCount); d.HasError() || rowCount != 2 {
		t.Errorf("row_count = %d (%v), want 2", rowCount, d)
	}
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

func TestBillingV2AwsAccountsDataSourceReadEmpty(t *testing.T) {
	t.Parallel()
	server, _ := testCCV2JSONServer(t, http.StatusOK, "application/json", `{"items": [], "rowCount": 0}`)
	state, diags := readTestCCV2DataSource(t, NewBillingV2AwsAccountsDataSource(), server, nil)
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	v := stateRawAt(t, state, path.Root("items"))
	var elems []tftypes.Value
	if v.IsNull() || !v.IsKnown() || v.As(&elems) != nil || len(elems) != 0 {
		t.Errorf("items = %v, want []", v)
	}
}

func TestBillingV2AwsAccountsDataSourceReadErrors(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name       string
		status     int
		body       string
		config     map[string]tftypes.Value
		wantDetail []string
		wantNone   []string
	}{
		{
			// The API answers a token it did not issue, or one from another
			// list, with 400 pagination_token_invalid (checked 2026-12-11).
			name:       "invalid page token",
			status:     http.StatusBadRequest,
			body:       `{"title": "Bad token", "status": 400, "code": "pagination_token_invalid", "detail": "pageToken is not a valid pagination token; restart from the first page"}`,
			config:     map[string]tftypes.Value{"page_token": tftypes.NewValue(tftypes.String, "garbage")},
			wantDetail: []string{"400", "pageToken is not a valid pagination token", "The page_token may be invalid or expired."},
			wantNone:   []string{"DoiT console"},
		},
		{
			name:       "reseller customer",
			status:     http.StatusForbidden,
			body:       `{"title": "Forbidden", "status": 403, "code": "onboarding.billing_customer_type_unsupported"}`,
			wantDetail: []string{"403", "onboard AWS billing in the DoiT console"},
			wantNone:   []string{"page_token"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, tt.status, "application/problem+json", tt.body)
			_, diags := readTestCCV2DataSource(t, NewBillingV2AwsAccountsDataSource(), server, tt.config)
			errs := diags.Errors()
			if len(errs) != 1 {
				t.Fatalf("diagnostics = %v, want one error", diags)
			}
			if got := errs[0].Summary(); got != "Error Reading AWS Billing Accounts" {
				t.Errorf("summary = %q", got)
			}
			for _, want := range tt.wantDetail {
				if !strings.Contains(errs[0].Detail(), want) {
					t.Errorf("detail does not contain %q:\n%s", want, errs[0].Detail())
				}
			}
			for _, unwanted := range tt.wantNone {
				if strings.Contains(errs[0].Detail(), unwanted) {
					t.Errorf("detail contains %q:\n%s", unwanted, errs[0].Detail())
				}
			}
		})
	}
}

// TestProbeBillingV2AwsAccounts: the probe that sizes the tenant for the
// pagination acceptance test asks for the two accounts it needs, so it
// reports at least two even when the API omits the optional rowCount.
func TestProbeBillingV2AwsAccounts(t *testing.T) {
	t.Parallel()
	const total = 5
	for _, withRowCount := range []bool{false, true} {
		t.Run("rowCount "+strconv.FormatBool(withRowCount), func(t *testing.T) {
			t.Parallel()
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				limit := total
				if v := r.URL.Query().Get("maxResults"); v != "" {
					n, err := strconv.Atoi(v)
					if err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					limit = min(n, total)
				}
				items := make([]string, 0, limit)
				for i := range limit {
					items = append(items, fmt.Sprintf(`{"id":"%012d","accountId":"%012d","readyToActivate":false}`, i, i))
				}
				body := `{"items":[` + strings.Join(items, ",") + `]`
				if limit < total {
					body += `,"pageToken":"next"`
				}
				if withRowCount {
					body += fmt.Sprintf(`,"rowCount":%d`, total)
				}
				writeCCV2Response(w, http.StatusOK, "application/json", body+"}")
			}))
			httpClient := server.Client() // starts the server and sets server.URL
			clients, err := newAPIClientsWithHTTPClient(server.URL, "token", "", "test", "dev", httpClient)
			if err != nil {
				t.Fatal(err)
			}

			count, apiTotal, err := probeBillingV2AwsAccounts(t.Context(), clients.v2)
			if err != nil {
				t.Fatal(err)
			}
			wantCount := 2
			if withRowCount {
				wantCount = total
			}
			if count != wantCount || apiTotal != withRowCount {
				t.Errorf("probe = (%d, %v), want (%d, %v)", count, apiTotal, wantCount, withRowCount)
			}
		})
	}
}
