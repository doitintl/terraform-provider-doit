package provider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestBillingV2AzureSubscriptionsDataSourceRead(t *testing.T) {
	t.Parallel()

	body := `{"items": [` + testBillingAzureDefaultJSON(`"314c"`) + `, ` + testBillingAzureLegacyJSON + `], "rowCount": 2}`
	server, requests := testCCV2JSONServer(t, http.StatusOK, "application/json", body)
	state, diags := readTestCCV2DataSource(t, NewBillingV2AzureSubscriptionsDataSource(), server, nil)
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("made %d requests, want 1", n)
	}
	want := map[string]any{
		"items": []any{
			testBillingAzureDataSourceItem(testBillingAzureSubscriptionID, `"314c"`),
			testBillingAzureLegacyDataSourceItem(),
		},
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

// TestBillingV2AzureSubscriptionsDataSourceReadEmpty: a customer without
// connections gets {"items": [], "rowCount": 0} (checked 2026-12-11), which
// is an empty list, not null.
func TestBillingV2AzureSubscriptionsDataSourceReadEmpty(t *testing.T) {
	t.Parallel()
	server, _ := testCCV2JSONServer(t, http.StatusOK, "application/json", `{"items": [], "rowCount": 0}`)
	state, diags := readTestCCV2DataSource(t, NewBillingV2AzureSubscriptionsDataSource(), server, nil)
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	v := stateRawAt(t, state, path.Root("items"))
	var elems []tftypes.Value
	if v.IsNull() || !v.IsKnown() || v.As(&elems) != nil || len(elems) != 0 {
		t.Errorf("items = %v, want []", v)
	}
}

func TestBillingV2AzureSubscriptionsDataSourceReadErrors(t *testing.T) {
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
			wantNone:   []string{"Azure."},
		},
		{
			name:       "plan without Azure",
			status:     http.StatusForbidden,
			body:       `{"title": "Forbidden", "status": 403, "code": "forbidden", "details": [{"issue": "capability_not_entitled"}]}`,
			wantDetail: []string{"403", "Your DoiT plan does not include Azure."},
			wantNone:   []string{"page_token"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, tt.status, "application/problem+json", tt.body)
			_, diags := readTestCCV2DataSource(t, NewBillingV2AzureSubscriptionsDataSource(), server, tt.config)
			errs := diags.Errors()
			if len(errs) != 1 {
				t.Fatalf("diagnostics = %v, want one error", diags)
			}
			if got := errs[0].Summary(); got != "Error Reading Azure Billing Subscriptions" {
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
