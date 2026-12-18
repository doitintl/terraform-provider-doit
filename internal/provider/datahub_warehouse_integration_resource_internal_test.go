package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

const warehouseSnowflakeJSON = `{
 "id":"w2","etag":"\"1\"","warehouseType":"snowflake","dataset":"Metrics",
 "lookbackDays":3,"runCadenceHours":8,"status":"active",
 "bigquery":null,"snowflake":{"orgId":"Org","accountId":"Account","database":"DOIT_DATAHUB","schema":"PUBLIC","view":"DATAHUB_METRICS","warehouse":"DOIT_WAREHOUSE"},
 "createdBy":null,"createTime":"2026-12-01T01:02:03Z","updateTime":"2026-12-01T01:02:03Z",
 "lastRowsIngested":0,"lastRowsSkipped":0,"lastRowsDuplicate":0
}`

// Inject the in-memory transport while exercising real Terraform plans.
type warehouseTestProvider struct {
	*doitProvider
	clients *apiClients
}

func (p *warehouseTestProvider) Configure(_ context.Context, _ provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	resp.ResourceData = p.clients
}

func TestDatahubWarehouseIntegrationSnowflake(t *testing.T) {
	var mu sync.Mutex
	var recorder testRequestRecorder
	var current string
	var patches int
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		req := recorder.record(r)
		status := 200
		switch req.method {
		case "POST":
			status = 201
			current = warehouseSnowflakeJSON
			if strings.Contains(req.body, `"warehouseType":"bigquery"`) {
				current = warehouseBigQueryJSON
			}
		case "PATCH":
			patches++
			current = strings.Replace(current, `"etag":"\"1\""`, `"etag":"\"2\""`, 1)
			current = strings.Replace(current, "DOIT_WAREHOUSE", "CUSTOM", 1)
			if patches == 2 {
				current = strings.Replace(current, `"etag":"\"2\""`, `"etag":"\"3\""`, 1)
				current = strings.Replace(current, `"lookbackDays":3`, `"lookbackDays":4`, 1)
			}
		case "DELETE":
			current = ""
			w.WriteHeader(204)
			return
		case "GET":
			if current == "" {
				w.WriteHeader(404)
				return
			}
		default:
			t.Errorf("unexpected method %s", req.method)
			w.WriteHeader(405)
			return
		}
		jsonResponse(status, current)(w)
	}))
	p := &warehouseTestProvider{doitProvider: &doitProvider{version: "test"}, clients: newTestAPIClients(t, server)}
	const addr = "doit_datahub_warehouse_integration.this"
	const minimal = `
resource "doit_datahub_warehouse_integration" "this" {
  dataset        = "Metrics"
  warehouse_type = "snowflake"
  snowflake = {
    org_id     = "Org"
    account_id = "Account"
  }
}
`
	const bigquery = `
resource "doit_datahub_warehouse_integration" "this" {
  dataset        = "Metrics"
  warehouse_type = "bigquery"
  bigquery = {
    project_id         = "project"
    dataset            = "source"
    view               = "metrics"
    location           = "us"
    billing_project_id = "bill"
    connection_id      = "conn"
    max_bytes_billed   = 10737418240
  }
}
`
	custom := strings.Replace(minimal, "snowflake = {", "snowflake = {\n warehouse = \"CUSTOM\"", 1)
	schedule := strings.Replace(minimal, "snowflake = {", "lookback_days = 4\n snowflake = {", 1)
	checkWarehouse := resource.TestCheckResourceAttr(addr, "snowflake.warehouse", "CUSTOM")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){"doit": providerserver.NewProtocol6WithError(p)},
		Steps: []resource.TestStep{
			{Config: minimal, Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(addr, "snowflake.warehouse", "DOIT_WAREHOUSE"),
				resource.TestCheckResourceAttr(addr, "snowflake.database", "DOIT_DATAHUB"),
				resource.TestCheckResourceAttr(addr, "snowflake.schema", "PUBLIC"),
				resource.TestCheckResourceAttr(addr, "snowflake.view", "DATAHUB_METRICS"),
			)},
			{ResourceName: addr, ImportState: true, ImportStateVerify: true},
			{ResourceName: addr, ImportState: true, ImportStateKind: resource.ImportBlockWithID, GenerateConfig: true},
			{Config: custom, Check: checkWarehouse},
			{Config: minimal, Check: checkWarehouse, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
			{Config: schedule, Check: checkWarehouse},
			{Config: bigquery, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionDestroyBeforeCreate)}}},
		},
	})
	var keys []string
	var writes []recordedRequest
	for _, req := range recorder.all() {
		if req.method == "GET" {
			continue
		}
		writes = append(writes, req)
		keys = append(keys, req.header.Get("Idempotency-Key"))
	}
	assertDistinctKeys(t, keys, 6)
	for i, want := range []struct{ method, tag string }{
		{"POST", ""}, {"PATCH", `"1"`}, {"PATCH", `"2"`}, {"DELETE", `"3"`},
		{"POST", ""}, {"DELETE", `"1"`},
	} {
		if writes[i].method != want.method || writes[i].header.Get("If-Match") != want.tag {
			t.Errorf("write %d = %s with If-Match %q, want %s with %q", i, writes[i].method, writes[i].header.Get("If-Match"), want.method, want.tag)
		}
	}
	assertJSONEqual(t, json.RawMessage(writes[0].body), `{"warehouseType":"snowflake","dataset":"Metrics","lookbackDays":3,"runCadenceHours":8,"snowflake":{"orgId":"Org","accountId":"Account"}}`)
	assertJSONEqual(t, json.RawMessage(writes[1].body), `{"snowflake":{"warehouse":"CUSTOM"}}`)
	assertJSONEqual(t, json.RawMessage(writes[2].body), `{"lookbackDays":4}`)
	if writes[1].header.Get("Content-Type") != "application/merge-patch+json" {
		t.Error("expected a merge patch")
	}
}

func TestDatahubWarehouseIntegrationWhitespace(t *testing.T) {
	const prefix = `
provider "doit" {
 host = "http://127.0.0.1:1"
 api_token = "test-token"
}
resource "doit_datahub_warehouse_integration" "this" {
 dataset = "Metrics"
`
	const bigquery = "warehouse_type = \"bigquery\"\n bigquery = "
	const snowflake = "warehouse_type = \"snowflake\"\n snowflake = "
	configs := []string{
		bigquery + `{project_id = " project"}`,
		snowflake + `{org_id = " Org", account_id = "Account"}`,
		snowflake + `{org_id = "Org", account_id = "Account "}`,
	}
	for _, name := range []string{"dataset", "view", "billing_project_id", "connection_id", "location"} {
		configs = append(configs, bigquery+`{project_id = "project", `+name+` = " value"}`)
	}
	for _, name := range []string{"database", "schema", "view", "warehouse"} {
		configs = append(configs, snowflake+`{org_id = "Org", account_id = "Account", `+name+` = "value "}`)
	}
	var steps []resource.TestStep
	for _, config := range configs {
		steps = append(steps, resource.TestStep{Config: prefix + config + "\n}", PlanOnly: true, ExpectError: regexp.MustCompile(`leading\s+or\s+trailing\s+whitespace`)})
	}
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testUnitProvidersProtoV6Factories, Steps: steps})
}

func TestDatahubWarehouseIntegrationDeleteStaleETag(t *testing.T) {
	var recorder testRequestRecorder
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := recorder.record(r)
		switch req.index {
		case 0:
			w.WriteHeader(412)
		case 1:
			jsonResponse(200, warehouseBigQueryJSON)(w)
		default:
			w.WriteHeader(204)
		}
	}))
	r := &datahubWarehouseIntegrationResource{client: newTestAPIClients(t, server).v2}
	state := newTestState(t.Context(), t, r, map[string]string{"id": "w1", "etag": `"old"`})
	var resp fwresource.DeleteResponse
	r.Delete(t.Context(), fwresource.DeleteRequest{State: state}, &resp)
	requireNoDiags(t, "delete", resp.Diagnostics)
	calls := recorder.all()
	if len(calls) != 3 || calls[0].method != "DELETE" || calls[1].method != "GET" || calls[2].method != "DELETE" ||
		calls[0].header.Get("If-Match") != `"old"` || calls[2].header.Get("If-Match") != `"1"` {
		t.Fatalf("expected DELETE, GET and DELETE with refreshed ETag, got %+v", calls)
	}
	assertDistinctKeys(t, []string{calls[0].header.Get("Idempotency-Key"), calls[2].header.Get("Idempotency-Key")}, 2)
}

func TestDatahubWarehouseIntegrationErrors(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		status       int
		body, detail string
	}{
		{"duplicate", "POST", 409, testCCV2Problem(409, "datahub.duplicate_integration", false), `doit_datahub_warehouse_integrations data source using filter = "dataset:Daily%20Metrics"`},
		{"empty create", "POST", 201, "", "empty response"},
		{"empty update", "PATCH", 200, "", "empty response"},
		{"stale update", "PATCH", 412, "", "changed outside Terraform"},
		{"stale timeout change", "GET", 200, warehouseBigQueryJSON, "changed outside Terraform"},
		{"missing on timeout change", "GET", 404, "", "no longer exists"},
		{"empty read", "GET", 200, "", "empty response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var recorder testRequestRecorder
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				recorder.record(r)
				if tc.status == 409 {
					writeCCV2Response(w, tc.status, "application/problem+json", tc.body)
					return
				}
				if tc.body == "" {
					w.WriteHeader(tc.status)
					return
				}
				jsonResponse(tc.status, tc.body)(w)
			}))
			r := &datahubWarehouseIntegrationResource{client: newTestAPIClients(t, server).v2}
			ctx := t.Context()
			state := newTypedTestState(ctx, t, r, map[string]tftypes.Value{"id": tfString("w1"), "etag": tfString(`"old"`), "lookback_days": tfNumber(3), "dataset": tfString("Metrics")})
			plan := tfsdk.Plan{Schema: state.Schema, Raw: state.Raw.Copy()}
			var errs diag.Diagnostics
			if tc.method == "POST" {
				requireNoDiags(t, "dataset", plan.SetAttribute(ctx, path.Root("dataset"), types.StringValue("Daily Metrics")))
				var resp fwresource.CreateResponse
				r.Create(ctx, fwresource.CreateRequest{Plan: plan}, &resp)
				errs = resp.Diagnostics
			} else {
				if tc.method == "PATCH" {
					requireNoDiags(t, "plan", plan.SetAttribute(ctx, path.Root("lookback_days"), types.Int64Value(6)))
				}
				resp := fwresource.UpdateResponse{State: state}
				r.Update(ctx, fwresource.UpdateRequest{Plan: plan, State: state}, &resp)
				errs = resp.Diagnostics
			}
			if len(errs) != 1 || !errs.HasError() || !strings.Contains(errs[0].Detail(), tc.detail) {
				t.Fatalf("want %q, got %v", tc.detail, errs)
			}
			calls := recorder.all()
			if len(calls) != 1 || calls[0].method != tc.method {
				t.Fatalf("expected only %s, got %+v", tc.method, calls)
			}
			if tc.method == "PATCH" && calls[0].header.Get("If-Match") != `"old"` {
				t.Error("wrong If-Match")
			}
		})
	}
}
