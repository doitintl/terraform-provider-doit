package provider

import (
	"encoding/json"
	"testing"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_datahub_warehouse_integration"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const warehouseBigQueryJSON = `{
 "id":"w1","etag":"\"1\"","warehouseType":"bigquery","dataset":"Metrics",
 "lookbackDays":3,"runCadenceHours":8,"status":"active",
 "bigquery":{"projectId":"project","dataset":"source","view":"metrics","billingProjectId":"bill","connectionId":"conn","location":"us","maxBytesBilled":10737418240},
 "snowflake":null,"createdBy":"creator","createTime":"2026-12-01T01:02:03.123456Z","updateTime":"2026-12-02T00:00:00Z",
 "lastRunTime":"2026-12-03T00:01:00Z","lastDispatchTime":"2026-12-03T00:00:00Z","lastSuccessTime":null,"latestDataTime":null,
 "lastRunStatus":"failed","lastError":"missing view","lastErrorCode":"view_not_found","lastBatchId":"batch",
 "lastRowsIngested":0,"lastRowsSkipped":2,"lastRowsDuplicate":3
}`

func warehouseBigQueryModel(t *testing.T) (modelsv2.WarehouseIntegration, datahubWarehouseIntegrationResourceModel) {
	t.Helper()
	var api modelsv2.WarehouseIntegration
	if err := json.Unmarshal([]byte(warehouseBigQueryJSON), &api); err != nil {
		t.Fatal(err)
	}
	var state datahubWarehouseIntegrationResourceModel
	requireNoDiags(t, "map", mapDatahubWarehouseIntegrationToModel(t.Context(), &api, &state))
	return api, state
}

func TestDatahubWarehouseIntegrationMapping(t *testing.T) {
	api, state := warehouseBigQueryModel(t)
	if !state.Snowflake.IsNull() || state.CreatedBy.ValueString() != "creator" || state.CreateTime.ValueString() != "2026-12-01T01:02:03.123456Z" ||
		state.LastRunStatus.ValueString() != "failed" || state.LastError.ValueString() != "missing view" || state.LastErrorCode.ValueString() != "view_not_found" ||
		state.LastBatchId.ValueString() != "batch" || !state.LastRowsIngested.Equal(types.Int64Value(0)) || state.LastRowsSkipped.ValueInt64() != 2 || state.LastRowsDuplicate.ValueInt64() != 3 ||
		!state.LastSuccessTime.IsNull() || !state.LatestDataTime.IsNull() {
		t.Fatalf("unexpected state: %+v", state)
	}
	assertJSONEqual(t, state.toCreateRequest(), `{
 "warehouseType":"bigquery","dataset":"Metrics","lookbackDays":3,"runCadenceHours":8,
 "bigquery":{"projectId":"project","dataset":"source","view":"metrics","billingProjectId":"bill","connectionId":"conn","location":"us","maxBytesBilled":10737418240}
 }`)

	// Refresh run output even when the ETag has not changed.
	api.LastError.SetNull()
	api.LastErrorCode.SetNull()
	api.LastRunStatus.Set("succeeded")
	api.LatestDataTime = api.LastRunTime
	api.LastSuccessTime = api.LastRunTime
	api.LastRowsIngested = new(123)
	requireNoDiags(t, "remap", mapDatahubWarehouseIntegrationToModel(t.Context(), &api, &state))
	if !state.LastError.IsNull() || !state.LastErrorCode.IsNull() || state.LastRunStatus.ValueString() != "succeeded" ||
		state.LatestDataTime.ValueString() != "2026-12-03T00:01:00Z" || !state.LastSuccessTime.Equal(state.LatestDataTime) || state.LastRowsIngested.ValueInt64() != 123 {
		t.Fatalf("stale telemetry: %+v", state)
	}
}

func TestDatahubWarehouseIntegrationOverlay(t *testing.T) {
	api, plan := warehouseBigQueryModel(t)
	plan.Snowflake = resource_datahub_warehouse_integration.NewSnowflakeValueUnknown()
	plan.Bigquery.Dataset = types.StringUnknown()
	plan.Bigquery.View = types.StringUnknown()
	plan.Bigquery.ConnectionId = types.StringUnknown()
	plan.Bigquery.Location = types.StringUnknown()
	plan.Bigquery.BillingProjectId = types.StringNull()
	plan.Bigquery.MaxBytesBilled = types.Int64Unknown()
	plan.Etag = types.StringUnknown()
	plan.LastError = types.StringUnknown()
	assertJSONEqual(t, plan.toCreateRequest(), `{"warehouseType":"bigquery","dataset":"Metrics","lookbackDays":3,"runCadenceHours":8,"bigquery":{"projectId":"project"}}`)
	plan.Bigquery.Location = types.StringValue("US")
	requireNoDiags(t, "overlay", overlayDatahubWarehouseIntegrationComputedFields(t.Context(), &api, &plan))
	if !plan.Snowflake.IsNull() || plan.Bigquery.Location.ValueString() != "US" || !plan.Bigquery.BillingProjectId.IsNull() ||
		plan.Bigquery.Dataset.ValueString() != "source" || plan.Bigquery.View.ValueString() != "metrics" || plan.Bigquery.ConnectionId.ValueString() != "conn" ||
		plan.Bigquery.MaxBytesBilled.ValueInt64() != 10737418240 || plan.Etag.ValueString() != `"1"` || plan.LastError.ValueString() != "missing view" {
		t.Fatalf("overlay: %+v", plan)
	}
}

func TestDatahubWarehouseIntegrationPatch(t *testing.T) {
	_, state := warehouseBigQueryModel(t)
	assertJSONEqual(t, state.toUpdateRequest(&state), `{}`)
	plan := state
	plan.Bigquery.Dataset = types.StringUnknown()
	plan.Bigquery.Location = types.StringUnknown()
	plan.Bigquery.MaxBytesBilled = types.Int64Unknown()
	plan.Snowflake = resource_datahub_warehouse_integration.NewSnowflakeValueUnknown()
	assertJSONEqual(t, plan.toUpdateRequest(&state), `{}`)

	plan.Bigquery.Location = types.StringNull()
	assertJSONEqual(t, plan.toUpdateRequest(&state), `{"bigquery":{"location":null}}`)
	plan.Bigquery.BillingProjectId = types.StringNull()
	plan.Bigquery.ConnectionId = types.StringNull()
	plan.Bigquery.MaxBytesBilled = types.Int64Null()
	plan.LookbackDays = types.Int64Value(7)
	assertJSONEqual(t, plan.toUpdateRequest(&state), `{"lookbackDays":7,"bigquery":{"billingProjectId":null,"connectionId":null,"location":null,"maxBytesBilled":null}}`)
	assertJSONEqual(t, state.toUpdateRequest(&plan), `{"lookbackDays":3,"bigquery":{"billingProjectId":"bill","connectionId":"conn","location":"us","maxBytesBilled":10737418240}}`)
}

func TestDatahubWarehouseIntegrationSnowflakeRequests(t *testing.T) {
	var api modelsv2.WarehouseIntegration
	if err := json.Unmarshal([]byte(warehouseSnowflakeJSON), &api); err != nil {
		t.Fatal(err)
	}
	var state datahubWarehouseIntegrationResourceModel
	requireNoDiags(t, "map", mapDatahubWarehouseIntegrationToModel(t.Context(), &api, &state))
	if !state.Bigquery.IsNull() || !state.CreatedBy.IsNull() || !state.LastRunStatus.IsNull() {
		t.Fatalf("expected inactive source and absent metadata to be null: %+v", state)
	}
	plan := state
	plan.Snowflake.Database = types.StringValue("Analytics")
	plan.Snowflake.Schema = types.StringValue("Custom")
	plan.Snowflake.View = types.StringValue("Events")
	plan.Snowflake.Warehouse = types.StringValue("Reporting")
	assertJSONEqual(t, plan.toCreateRequest(), `{
 "warehouseType":"snowflake","dataset":"Metrics","lookbackDays":3,"runCadenceHours":8,
 "snowflake":{"orgId":"Org","accountId":"Account","database":"Analytics","schema":"Custom","view":"Events","warehouse":"Reporting"}
 }`)
	assertJSONEqual(t, plan.toUpdateRequest(&state), `{"snowflake":{"warehouse":"Reporting"}}`)
	plan.Snowflake.Warehouse = types.StringUnknown()
	assertJSONEqual(t, plan.toUpdateRequest(&state), `{}`)
	requireNoDiags(t, "overlay", overlayDatahubWarehouseIntegrationComputedFields(t.Context(), &api, &plan))
	if plan.Snowflake.Warehouse.ValueString() != "DOIT_WAREHOUSE" || plan.Snowflake.Database.ValueString() != "Analytics" || plan.Snowflake.Schema.ValueString() != "Custom" || plan.Snowflake.View.ValueString() != "Events" {
		t.Fatalf("unexpected Snowflake overlay: %+v", plan.Snowflake)
	}
}
