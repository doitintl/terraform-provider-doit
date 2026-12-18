package provider

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Compare actual Terraform values so every field in the list adapter is
// exercised, including nested nulls and zero-valued counters.
func TestDatahubWarehouseIntegrationsDataSourceItems(t *testing.T) {
	const filter = "warehouseType:bigquery,snowflake|dataset:Metrics"
	server := newRecordingServer(t, func(w http.ResponseWriter, q url.Values) {
		switch q.Get("pageToken") {
		case "":
			writeJSON(w, 200, `{"items":[`+warehouseBigQueryJSON+`],"pageToken":"next","rowCount":2}`)
		case "next":
			writeJSON(w, 200, `{"items":[`+warehouseSnowflakeJSON+`],"rowCount":2}`)
		default:
			writeJSON(w, 400, "{}")
		}
	})
	state, diags := readTestDataSource(t, NewDatahubWarehouseIntegrationsDataSource(), server.Server, map[string]tftypes.Value{
		"filter": tfString(filter), "sort_by": tfString("createTime"), "sort_order": tfString("asc"),
	})
	requireNoDiags(t, "list", diags)
	want := []url.Values{
		{"filter": {filter}, "sortBy": {"createTime"}, "sortOrder": {"asc"}},
		{"filter": {filter}, "sortBy": {"createTime"}, "sortOrder": {"asc"}, "pageToken": {"next"}},
	}
	if got := server.calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("requests = %v, want %v", got, want)
	}
	var items []tftypes.Value
	if err := dataSourceStateValues(t, state)["items"].As(&items); err != nil || len(items) != 2 {
		t.Fatalf("items = %v, error = %v", items, err)
	}
	for i, tc := range []struct{ id, body string }{{"w1", warehouseBigQueryJSON}, {"w2", warehouseSnowflakeJSON}} {
		var data datahubWarehouseIntegrationDataSourceModel
		readDataSourceFixture(t, NewDatahubWarehouseIntegrationDataSource(), tc.id, json.RawMessage(tc.body), &data)
		expected, d := generatedModelTerraformValue(t.Context(), data.DatahubWarehouseIntegrationModel, datahubWarehouseIntegrationAttrTypes(t.Context()))
		requireNoDiags(t, "singular", d)
		if !items[i].Equal(expected) {
			t.Errorf("list item %d differs from lookup: %v, want %v", i, items[i], expected)
		}
	}
}

func TestDatahubWarehouseIntegrationsDataSourceNoFilters(t *testing.T) {
	server := newRecordingServer(t, func(w http.ResponseWriter, _ url.Values) {
		writeJSON(w, 200, `{"items":[]}`)
	})
	state, diags := readTestDataSource(t, NewDatahubWarehouseIntegrationsDataSource(), server.Server, nil)
	requireNoDiags(t, "read", diags)
	if calls := server.calls(); len(calls) != 1 || len(calls[0]) != 0 {
		t.Errorf("unexpected query: %v", calls)
	}
	var data datahubWarehouseIntegrationsDataSourceModel
	requireNoDiags(t, "state", state.Get(t.Context(), &data))
	if data.Items.IsNull() || data.Items.IsUnknown() || len(data.Items.Elements()) != 0 || !data.SortBy.IsNull() || !data.SortOrder.IsNull() || !data.Filter.IsNull() {
		t.Fatalf("unexpected empty state: %+v", data)
	}
}

func TestDatahubWarehouseIntegrationsDataSourceErrors(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		body, detail string
		hint         bool
	}{
		{"invalid", 400, testCCV2Problem(400, "pagination_token_invalid", false), "pagination_token_invalid", true},
		{"expired", 400, testCCV2Problem(400, "pagination_token_expired", false), "pagination_token_expired", true},
		{"filter", 400, testCCV2Problem(400, "filter_key_not_supported", false), "filter_key_not_supported", false},
		{"empty", 200, "", "status: 200", false},
		{"incomplete", 200, `{"items":[{}]}`, "missing an integration ID", false},
		{"bigquery", 200, `{"items":[` + strings.Replace(warehouseBigQueryJSON, `"projectId":"project",`, "", 1) + `]}`, "BigQuery source", false},
		{"snowflake", 200, `{"items":[` + strings.Replace(warehouseSnowflakeJSON, `"schema":"PUBLIC",`, "", 1) + `]}`, "Snowflake source", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newRecordingServer(t, func(w http.ResponseWriter, q url.Values) {
				if q.Get("pageToken") == "" {
					writeJSON(w, 200, `{"items":[`+warehouseBigQueryJSON+`],"pageToken":"next"}`)
					return
				}
				if tc.status == 400 {
					w.Header().Set("Content-Type", "application/problem+json")
				}
				if tc.body == "" {
					w.Header().Set("Content-Type", "text/plain")
				}
				writeJSON(w, tc.status, tc.body)
			})
			state, diags := readTestDataSource(t, NewDatahubWarehouseIntegrationsDataSource(), server.Server, nil)
			if !state.Raw.IsNull() || diags.ErrorsCount() != 1 {
				t.Fatalf("expected no partial state and one error, got %v and %v", state.Raw, diags)
			}
			if detail := diags.Errors()[0].Detail(); !strings.Contains(detail, tc.detail) || strings.Contains(detail, "page_token may be invalid or expired") != tc.hint {
				t.Errorf("unexpected detail: %s", detail)
			}
		})
	}
}

func TestDatahubWarehouseIntegrationsDataSourceValidation(t *testing.T) {
	server, err := testUnitProvidersProtoV6Factories["doit"]()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ config, invalid string }{
		{`{"sort_by":"createTime","sort_order":"asc","max_results":1}`, ""},
		{`{"sort_by":"updateTime","sort_order":"desc","max_results":500}`, ""},
		{`{"sort_by":"dataset"}`, "sort_by"},
		{`{"sort_order":"ascending"}`, "sort_order"},
		{`{"max_results":0}`, "max_results"},
		{`{"max_results":501}`, "max_results"},
	} {
		t.Run(tc.config, func(t *testing.T) {
			resp, err := server.ValidateDataResourceConfig(t.Context(), &tfprotov6.ValidateDataResourceConfigRequest{
				TypeName: "doit_datahub_warehouse_integrations", Config: &tfprotov6.DynamicValue{JSON: []byte(tc.config)},
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(resp.Diagnostics) == 0 && tc.invalid == "" {
				return
			}
			if len(resp.Diagnostics) != 1 {
				t.Fatalf("expected invalid attribute %q, got %v", tc.invalid, resp.Diagnostics)
			}
			d := resp.Diagnostics[0]
			wantSummary := "Invalid Attribute Value"
			if tc.invalid == "sort_by" || tc.invalid == "sort_order" {
				wantSummary = "Invalid Attribute Value Match"
			}
			if d.Severity != tfprotov6.DiagnosticSeverityError || d.Summary != wantSummary || d.Attribute == nil || tfPath("", d.Attribute) != tc.invalid {
				t.Errorf("expected invalid attribute %q, got %+v", tc.invalid, d)
			}
		})
	}
}
