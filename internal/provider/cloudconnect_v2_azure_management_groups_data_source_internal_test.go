package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_management_groups"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestCloudconnectV2AzureManagementGroupsDataSourceRead(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	var mu sync.Mutex
	var queries []string
	server := newCCV2ListServerAt(t, testCCV2AzurePath, func(query string) {
		mu.Lock()
		defer mu.Unlock()
		queries = append(queries, query)
	}, `{"items": [`+testCCV2AzureFullJSON+`, `+testCCV2AzureLegacyJSON+`], "rowCount": 2}`)

	filter := "tenantId:22222222-2222-4222-8222-222222222222|featureIds:advisor,composer"
	state, diags := readTestCCV2DataSource(t, NewCloudconnectV2AzureManagementGroupsDataSource(), server,
		map[string]tftypes.Value{"filter": tftypes.NewValue(tftypes.String, filter)})
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}

	mu.Lock()
	gotQueries := append([]string(nil), queries...)
	mu.Unlock()
	if len(gotQueries) != 1 || gotQueries[0] != "filter="+url.QueryEscape(filter) {
		t.Errorf("queries = %q, want one with filter=%s", gotQueries, url.QueryEscape(filter))
	}

	var data cloudconnectV2AzureManagementGroupsDataSourceModel
	if d := state.Get(ctx, &data); d.HasError() {
		t.Fatalf("state: %v", d)
	}
	if data.Filter.ValueString() != filter {
		t.Errorf("filter = %v, want %q as configured", data.Filter, filter)
	}
	if data.RowCount.ValueInt64() != 2 || !data.PageToken.IsNull() || !data.MaxResults.IsNull() {
		t.Errorf("row_count = %v, page_token = %v, max_results = %v; want 2, null, null", data.RowCount, data.PageToken, data.MaxResults)
	}

	elems := data.Items.Elements()
	if len(elems) != 2 {
		t.Fatalf("items has %d elements, want 2", len(elems))
	}
	full, ok := elems[0].(datasource_cloudconnect_v2_azure_management_groups.ItemsValue)
	if !ok {
		t.Fatalf("item is %T", elems[0])
	}
	if full.Id.ValueString() != "microsoft-azure-22222222-2222-4222-8222-222222222222" ||
		full.TenantId.ValueString() != "22222222-2222-4222-8222-222222222222" ||
		full.ManagementGroupId.ValueString() != "MG-FinOps" || full.RegisteredVia.ValueString() != "console" ||
		full.FeatureVerification.CheckedRevision.ValueString() != "3" || len(full.FollowUps.Elements()) != 1 {
		t.Errorf("items[0] = %v", full)
	}
	wantFeatures := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("advisor"), types.StringValue("composer")})
	if !full.FeatureIds.Equal(wantFeatures) {
		t.Errorf("items[0].feature_ids = %v, want %v", full.FeatureIds, wantFeatures)
	}
	legacy, ok := elems[1].(datasource_cloudconnect_v2_azure_management_groups.ItemsValue)
	if !ok {
		t.Fatalf("item is %T", elems[1])
	}
	if legacy.Id.ValueString() != "microsoft-azure-33333333-3333-4333-8333-333333333333" || !legacy.RegisteredVia.IsNull() ||
		!legacy.CatalogVersion.IsNull() || !legacy.BaselineChecks.CheckTime.IsNull() ||
		legacy.FollowUps.IsNull() || len(legacy.FollowUps.Elements()) != 0 {
		t.Errorf("items[1] = %v", legacy)
	}
}

// TestCloudconnectV2AzureManagementGroupsDataSourceReadEmpty: no connections
// give items = [], which can be iterated, not null.
func TestCloudconnectV2AzureManagementGroupsDataSourceReadEmpty(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := newCCV2ListServerAt(t, testCCV2AzurePath, nil, `{"items": [], "rowCount": 0}`)
	state, diags := readTestCCV2DataSource(t, NewCloudconnectV2AzureManagementGroupsDataSource(), server, nil)
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	var data cloudconnectV2AzureManagementGroupsDataSourceModel
	if d := state.Get(ctx, &data); d.HasError() {
		t.Fatalf("state: %v", d)
	}
	if data.Items.IsNull() || data.Items.IsUnknown() || len(data.Items.Elements()) != 0 {
		t.Errorf("items = %v, want []", data.Items)
	}
	if data.RowCount.ValueInt64() != 0 {
		t.Errorf("row_count = %v, want 0", data.RowCount)
	}
}

// TestCloudconnectV2AzureManagementGroupsDataSourceReadErrors: the retry
// client returns a 400 as an error, so the hints are taken from its Problem
// Details code.
func TestCloudconnectV2AzureManagementGroupsDataSourceReadErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		code     string
		wantHint string
	}{
		{name: "unsupported filter key", code: problemCodeFilterKeyNotSupported, wantHint: "The filter keys are tenantId, managementGroupId and featureIds."},
		{name: "invalid page token", code: problemCodePaginationTokenInvalid, wantHint: "The page_token may be invalid or expired."},
		{name: "expired page token", code: problemCodePaginationTokenExpired, wantHint: "The page_token may be invalid or expired."},
		{name: "other refusal", code: "validation_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, http.StatusBadRequest, "application/problem+json", testCCV2Problem(http.StatusBadRequest, tt.code, false))
			_, diags := readTestCCV2DataSource(t, NewCloudconnectV2AzureManagementGroupsDataSource(), server,
				map[string]tftypes.Value{"filter": tftypes.NewValue(tftypes.String, "bogus:x")})
			errs := diags.Errors()
			if len(errs) != 1 {
				t.Fatalf("diagnostics = %v, want one error", diags)
			}
			if errs[0].Summary() != "Error Reading Cloud Connect Azure Management Groups" {
				t.Errorf("summary = %q", errs[0].Summary())
			}
			detail := errs[0].Detail()
			if !strings.Contains(detail, tt.code) || !strings.Contains(detail, "400") {
				t.Errorf("detail does not name the status and code:\n%s", detail)
			}
			for _, hint := range []string{"The filter keys are", "The page_token may be"} {
				want := tt.wantHint != "" && strings.HasPrefix(tt.wantHint, hint)
				if got := strings.Contains(detail, hint); got != want {
					t.Errorf("detail contains %q = %v, want %v:\n%s", hint, got, want, detail)
				}
				if want && !strings.Contains(detail, tt.wantHint) {
					t.Errorf("detail does not contain %q:\n%s", tt.wantHint, detail)
				}
			}
		})
	}
}

// TestProbeCloudconnectV2AzureManagementGroups: the probe that sizes the
// tenant for the pagination acceptance test asks for the two items it needs,
// so it reports at least two even when the API omits the optional rowCount.
func TestProbeCloudconnectV2AzureManagementGroups(t *testing.T) {
	t.Parallel()
	const total = 5
	for _, withRowCount := range []bool{false, true} {
		t.Run("rowCount "+strconv.FormatBool(withRowCount), func(t *testing.T) {
			t.Parallel()
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != testCCV2AzurePath {
					http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
					return
				}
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
					items = append(items, fmt.Sprintf(`{"id":"c%d","tenantId":"t%d","managementGroupId":"mg","featureIds":["advisor"]}`, i, i))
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

			count, apiTotal, err := probeCloudconnectV2AzureManagementGroups(t.Context(), clients.v2)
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
