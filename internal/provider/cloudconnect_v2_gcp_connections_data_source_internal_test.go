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

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_connections"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestCloudconnectV2GcpConnectionsDataSourceRead(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	var mu sync.Mutex
	var queries []string
	server := newCCV2ListServerAt(t, testCCV2GcpConnectionsPath, func(query string) {
		mu.Lock()
		defer mu.Unlock()
		queries = append(queries, query)
	}, `{"items": [`+testCCV2GcpFullJSON+`, `+testCCV2GcpLegacyJSON+`], "rowCount": 2}`)

	// The value escapes are the user's: the provider sends the filter as
	// written, and the API decodes them.
	filter := "scopeKind:gcp_dataset|projectId:example.com%3Amy-project|datasetId:sales%7C2026|featureIds:core,bigquery-finops"
	state, diags := readTestCCV2DataSource(t, NewCloudconnectV2GcpConnectionsDataSource(), server,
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

	var data cloudconnectV2GcpConnectionsDataSourceModel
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
	full, ok := elems[0].(datasource_cloudconnect_v2_gcp_connections.ItemsValue)
	if !ok {
		t.Fatalf("item is %T", elems[0])
	}
	if full.Id.ValueString() != "google-cloud-107678493379958534672" || full.ScopeKind.ValueString() != "gcp_organization" ||
		full.OrganizationId.ValueString() != "604768222286" || !full.ProjectId.IsNull() ||
		full.ServiceAccount.UniqueId.ValueString() != "107678493379958534672" ||
		full.FeatureInputs.BigqueryFinops.Location.ValueString() != "EU" || full.RegisteredVia.ValueString() != "console" ||
		full.Health.Status.ValueString() != "partial" || len(full.Health.Features.Elements()) != 2 ||
		full.FeatureVerification.CheckedRevision.ValueString() != "3" || len(full.FollowUps.Elements()) != 1 {
		t.Errorf("items[0] = %v", full)
	}
	wantFeatures := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("bigquery-finops"), types.StringValue("core")})
	if !full.FeatureIds.Equal(wantFeatures) {
		t.Errorf("items[0].feature_ids = %v, want %v", full.FeatureIds, wantFeatures)
	}
	legacy, ok := elems[1].(datasource_cloudconnect_v2_gcp_connections.ItemsValue)
	if !ok {
		t.Fatalf("item is %T", elems[1])
	}
	if legacy.Id.ValueString() != "google-cloud-101699002648164440701" || legacy.ProjectId.ValueString() != "my-project" ||
		!legacy.RegisteredVia.IsNull() || !legacy.CatalogVersion.IsNull() || !legacy.FeatureInputs.IsNull() || !legacy.Health.IsNull() ||
		!legacy.BaselineChecks.CheckTime.IsNull() || legacy.FollowUps.IsNull() || len(legacy.FollowUps.Elements()) != 0 {
		t.Errorf("items[1] = %v", legacy)
	}
}

// TestCloudconnectV2GcpConnectionsDataSourceReadEmpty: no connections give
// items = [], which can be iterated, not null.
func TestCloudconnectV2GcpConnectionsDataSourceReadEmpty(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := newCCV2ListServerAt(t, testCCV2GcpConnectionsPath, nil, `{"items": [], "rowCount": 0}`)
	state, diags := readTestCCV2DataSource(t, NewCloudconnectV2GcpConnectionsDataSource(), server, nil)
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	var data cloudconnectV2GcpConnectionsDataSourceModel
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

// TestCloudconnectV2GcpConnectionsDataSourceReadErrors: the retry client
// returns a 400 as an error, so the hints are taken from its Problem Details.
func TestCloudconnectV2GcpConnectionsDataSourceReadErrors(t *testing.T) {
	t.Parallel()

	// A scope key without scopeKind, as the API answers it (probed 2026-12-11).
	const requiresKind = `{"type": "https://developer.doit.com/errors/validation_failed", "title": "The request body or parameters failed validation",
	  "status": 400, "detail": "projectId must be combined with scopeKind", "code": "validation_failed", "retryable": false,
	  "details": [{"field": "filter", "issue": "filter_requires_kind"}]}`
	const keysHint = "The filter keys are scopeKind, organizationId, projectId, datasetId and featureIds."
	const tokenHint = "The page_token may be invalid or expired."
	const kindHint = "organizationId, projectId and datasetId need scopeKind in the same filter"

	tests := []struct {
		name     string
		body     string
		code     string
		wantHint string
	}{
		{name: "unsupported filter key", body: testCCV2Problem(http.StatusBadRequest, problemCodeFilterKeyNotSupported, false),
			code: problemCodeFilterKeyNotSupported, wantHint: keysHint},
		{name: "invalid page token", body: testCCV2Problem(http.StatusBadRequest, problemCodePaginationTokenInvalid, false),
			code: problemCodePaginationTokenInvalid, wantHint: tokenHint},
		{name: "expired page token", body: testCCV2Problem(http.StatusBadRequest, problemCodePaginationTokenExpired, false),
			code: problemCodePaginationTokenExpired, wantHint: tokenHint},
		{name: "scope key without scopeKind", body: requiresKind, code: "validation_failed", wantHint: kindHint},
		{name: "other refusal", body: testCCV2Problem(http.StatusBadRequest, "validation_failed", false), code: "validation_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, http.StatusBadRequest, "application/problem+json", tt.body)
			_, diags := readTestCCV2DataSource(t, NewCloudconnectV2GcpConnectionsDataSource(), server,
				map[string]tftypes.Value{"filter": tftypes.NewValue(tftypes.String, "projectId:x")})
			errs := diags.Errors()
			if len(errs) != 1 {
				t.Fatalf("diagnostics = %v, want one error", diags)
			}
			if errs[0].Summary() != "Error Reading Cloud Connect GCP Connections" {
				t.Errorf("summary = %q", errs[0].Summary())
			}
			detail := errs[0].Detail()
			if !strings.Contains(detail, tt.code) || !strings.Contains(detail, "400") {
				t.Errorf("detail does not name the status and code:\n%s", detail)
			}
			for _, hint := range []string{keysHint, tokenHint, kindHint} {
				if got, want := strings.Contains(detail, hint), hint == tt.wantHint; got != want {
					t.Errorf("detail contains %q = %v, want %v:\n%s", hint, got, want, detail)
				}
			}
		})
	}
}

// TestProbeCloudconnectV2GcpConnections: the probe that sizes the tenant for
// the pagination acceptance test asks for the two items it needs, so it
// reports at least two even when the API omits the optional rowCount.
func TestProbeCloudconnectV2GcpConnections(t *testing.T) {
	t.Parallel()
	const total = 5
	for _, withRowCount := range []bool{false, true} {
		t.Run("rowCount "+strconv.FormatBool(withRowCount), func(t *testing.T) {
			t.Parallel()
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != testCCV2GcpConnectionsPath {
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
					items = append(items, fmt.Sprintf(`{"id":"google-cloud-%d","scopeKind":"gcp_project","projectId":"p%d",`+
						`"serviceAccount":{"email":"sa@p.iam.gserviceaccount.com","uniqueId":"%d","projectId":"p"},"featureIds":["core"]}`, i, i, i))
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

			count, apiTotal, err := probeCloudconnectV2GcpConnections(t.Context(), clients.v2)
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
