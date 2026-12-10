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

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_aws_accounts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// newCCV2ListServer answers the AWS list path with body and passes each
// request's raw query to record (when set).
func newCCV2ListServer(t *testing.T, record func(query string), body string) *httptest.Server {
	t.Helper()
	return newCCV2ListServerAt(t, "/onboarding/v2/cloud-connect/aws/accounts", record, body)
}

// newCCV2ListServerAt answers listPath with body, any other path with 404,
// and passes each request's raw query to record (when set).
func newCCV2ListServerAt(t *testing.T, listPath string, record func(query string), body string) *httptest.Server {
	t.Helper()
	return httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != listPath {
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
			return
		}
		if record != nil {
			record(r.URL.RawQuery)
		}
		writeCCV2Response(w, http.StatusOK, "application/json", body)
	}))
}

func TestCloudconnectV2AwsAccountsDataSourceRead(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	var mu sync.Mutex
	var queries []string
	server := newCCV2ListServer(t, func(query string) {
		mu.Lock()
		defer mu.Unlock()
		queries = append(queries, query)
	}, `{"items": [`+testCCV2FullAccountJSON+`, `+testCCV2LegacyAccountJSON+`], "rowCount": 2}`)

	filter := "accountId:123456789012|featureIds:core,real-time-data"
	state, diags := readTestCCV2DataSource(t, NewCloudconnectV2AwsAccountsDataSource(), server,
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

	var data cloudconnectV2AwsAccountsDataSourceModel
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
	full, ok := elems[0].(datasource_cloudconnect_v2_aws_accounts.ItemsValue)
	if !ok {
		t.Fatalf("item is %T", elems[0])
	}
	if full.Id.ValueString() != "amazon-web-services-AROAFULL" || full.RegisteredVia.ValueString() != "console" ||
		full.FeatureInputs.RealTimeData.BucketName.ValueString() != "trail-bucket" ||
		full.FeatureInputs.RealTimeData.BucketRegion.ValueString() != "eu-west-1" ||
		full.Health.Status.ValueString() != "partial" || len(full.FollowUps.Elements()) != 1 {
		t.Errorf("items[0] = %v", full)
	}
	wantFeatures := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("core"), types.StringValue("real-time-data")})
	if !full.FeatureIds.Equal(wantFeatures) {
		t.Errorf("items[0].feature_ids = %v, want %v", full.FeatureIds, wantFeatures)
	}
	legacy, ok := elems[1].(datasource_cloudconnect_v2_aws_accounts.ItemsValue)
	if !ok {
		t.Fatalf("item is %T", elems[1])
	}
	if legacy.Id.ValueString() != "amazon-web-services-AROALEGACY" || !legacy.RegisteredVia.IsNull() ||
		!legacy.FeatureInputs.IsNull() || !legacy.Health.IsNull() ||
		legacy.FollowUps.IsNull() || len(legacy.FollowUps.Elements()) != 0 {
		t.Errorf("items[1] = %v", legacy)
	}
}

// TestCloudconnectV2AwsAccountsDataSourceReadEmpty: no connections give
// items = [], which can be iterated, not null.
func TestCloudconnectV2AwsAccountsDataSourceReadEmpty(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := newCCV2ListServer(t, nil, `{"items": [], "rowCount": 0}`)
	state, diags := readTestCCV2DataSource(t, NewCloudconnectV2AwsAccountsDataSource(), server, nil)
	if diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	var data cloudconnectV2AwsAccountsDataSourceModel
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

// TestCloudconnectV2AwsAccountsDataSourceReadErrors: the retry client returns
// a 400 as an error, so the hints are taken from its Problem Details code.
func TestCloudconnectV2AwsAccountsDataSourceReadErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		code     string
		wantHint string
	}{
		{name: "unsupported filter key", code: problemCodeFilterKeyNotSupported, wantHint: "The filter keys are accountId and featureIds."},
		{name: "invalid page token", code: problemCodePaginationTokenInvalid, wantHint: "The page_token may be invalid or expired."},
		{name: "expired page token", code: problemCodePaginationTokenExpired, wantHint: "The page_token may be invalid or expired."},
		{name: "other refusal", code: "validation_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, http.StatusBadRequest, "application/problem+json", testCCV2Problem(http.StatusBadRequest, tt.code, false))
			_, diags := readTestCCV2DataSource(t, NewCloudconnectV2AwsAccountsDataSource(), server,
				map[string]tftypes.Value{"filter": tftypes.NewValue(tftypes.String, "bogus:x")})
			errs := diags.Errors()
			if len(errs) != 1 {
				t.Fatalf("diagnostics = %v, want one error", diags)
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
			}
		})
	}
}

// TestProbeCloudconnectV2AwsAccounts: the probe that sizes the tenant for the
// pagination acceptance test asks for the two items it needs, so it reports
// at least two even when the API omits the optional rowCount.
func TestProbeCloudconnectV2AwsAccounts(t *testing.T) {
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
					items = append(items, fmt.Sprintf(`{"id":"c%d","accountId":"123456789012","roleArn":"arn","featureIds":["core"]}`, i))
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

			count, apiTotal, err := probeCloudconnectV2AwsAccounts(t.Context(), clients.v2)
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
