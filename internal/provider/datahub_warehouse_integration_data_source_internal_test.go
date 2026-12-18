package provider

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestDatahubWarehouseIntegrationDataSourceRead(t *testing.T) {
	var bq, sf datahubWarehouseIntegrationDataSourceModel
	readDataSourceFixture(t, NewDatahubWarehouseIntegrationDataSource(), "w1", json.RawMessage(warehouseBigQueryJSON), &bq)
	if !bq.Snowflake.IsNull() || bq.Bigquery.ProjectId.ValueString() != "project" || bq.Bigquery.ConnectionId.ValueString() != "conn" ||
		bq.Bigquery.MaxBytesBilled.ValueInt64() != 10737418240 || bq.CreateTime.ValueString() != "2026-12-01T01:02:03.123456Z" ||
		bq.LastRunStatus.ValueString() != "failed" || bq.LastErrorCode.ValueString() != "view_not_found" ||
		!bq.LastRowsIngested.Equal(types.Int64Value(0)) || !bq.LatestDataTime.IsNull() {
		t.Fatalf("unexpected BigQuery state: %+v", bq)
	}
	readDataSourceFixture(t, NewDatahubWarehouseIntegrationDataSource(), "w2", json.RawMessage(warehouseSnowflakeJSON), &sf)
	if !sf.Bigquery.IsNull() || sf.Snowflake.OrgId.ValueString() != "Org" || sf.Snowflake.AccountId.ValueString() != "Account" ||
		sf.Snowflake.Schema.ValueString() != "PUBLIC" || sf.Snowflake.Warehouse.ValueString() != "DOIT_WAREHOUSE" ||
		!sf.CreatedBy.IsNull() || !sf.LastRunStatus.IsNull() {
		t.Fatalf("unexpected Snowflake state: %+v", sf)
	}
}

func TestDatahubWarehouseIntegrationDataSourceTelemetry(t *testing.T) {
	// A background run does not change the ETag.
	success := strings.NewReplacer(`"failed"`, `"succeeded"`, `"missing view"`, "null", `"view_not_found"`, "null",
		`"latestDataTime":null`, `"latestDataTime":"2026-12-04T01:02:03Z"`).Replace(warehouseBigQueryJSON)
	ds := NewDatahubWarehouseIntegrationDataSource()
	var first, second datahubWarehouseIntegrationDataSourceModel
	readDataSourceFixture(t, ds, "w1", json.RawMessage(warehouseBigQueryJSON), &first)
	readDataSourceFixture(t, ds, "w1", json.RawMessage(success), &second)
	if !first.Etag.Equal(second.Etag) || first.LastRunStatus.ValueString() != "failed" || second.LastRunStatus.ValueString() != "succeeded" ||
		!second.LastError.IsNull() || !second.LastErrorCode.IsNull() || second.LatestDataTime.ValueString() != "2026-12-04T01:02:03Z" {
		t.Fatalf("unexpected telemetry: %+v", second)
	}
}

func TestDatahubWarehouseIntegrationDataSourceErrors(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		body, detail string
	}{
		{"missing", 404, "{}", "doit_datahub_warehouse_integrations"},
		{"wrong id", 200, warehouseSnowflakeJSON, "requested integration ID"},
		{"empty object", 200, "{}", "requested integration ID"},
		{"unparsed", 200, "", "status: 200"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newRecordingServer(t, func(w http.ResponseWriter, _ url.Values) {
				if tc.body == "" {
					w.Header().Set("Content-Type", "text/plain")
				}
				writeJSON(w, tc.status, tc.body)
			})
			state, diags := readTestDataSource(t, NewDatahubWarehouseIntegrationDataSource(), server.Server, map[string]tftypes.Value{"id": tfString("w1")})
			if !state.Raw.IsNull() || diags.ErrorsCount() != 1 || !strings.Contains(diags.Errors()[0].Detail(), tc.detail) {
				t.Fatalf("expected no state and an error containing %q, got %v and %v", tc.detail, state.Raw, diags)
			}
		})
	}
}
