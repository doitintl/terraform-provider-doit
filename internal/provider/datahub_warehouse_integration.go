package provider

import (
	"context"
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_datahub_warehouse_integration"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

type datahubWarehouseIntegrationResourceModel struct {
	resource_datahub_warehouse_integration.DatahubWarehouseIntegrationModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (r *datahubWarehouseIntegrationResource) populateState(ctx context.Context, state *datahubWarehouseIntegrationResourceModel) diag.Diagnostics {
	apiResp, found, diags := r.get(ctx, state.Id.ValueString(), "Error Reading DataHub Warehouse Integration")
	if diags.HasError() {
		return diags
	}
	if !found {
		state.Id = types.StringNull()
		return diags
	}
	// Runs can change telemetry without advancing the configuration ETag.
	diags.Append(mapDatahubWarehouseIntegrationToModel(ctx, apiResp, state)...)
	return diags
}

func (r *datahubWarehouseIntegrationResource) get(ctx context.Context, id, summary string) (*modelsv2.WarehouseIntegration, bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	resp, err := r.client.GetDatahubWarehouseIntegrationWithResponse(ctx, id, &modelsv2.GetDatahubWarehouseIntegrationParams{})
	if err != nil {
		diags.AddError(summary, apiErrorDetail("Could not read DataHub warehouse integration "+id, err))
		return nil, false, diags
	}
	if resp.StatusCode() == 404 {
		return nil, false, diags
	}
	if resp.StatusCode() != 200 {
		diags.AddError(summary, fmt.Sprintf("Could not read DataHub warehouse integration %s, status: %d, body: %s", id, resp.StatusCode(), resp.Body))
		return nil, false, diags
	}
	if resp.JSON200 == nil {
		diags.AddError(summary, "Received an empty response for DataHub warehouse integration "+id)
		return nil, false, diags
	}
	return resp.JSON200, true, diags
}

func mapDatahubWarehouseIntegrationToModel(ctx context.Context, resp *modelsv2.WarehouseIntegration, state *datahubWarehouseIntegrationResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	state.Id = types.StringPointerValue(resp.Id)
	state.Etag = types.StringPointerValue(resp.Etag)
	state.WarehouseType = types.StringValue(string(resp.WarehouseType))
	state.Dataset = types.StringValue(resp.Dataset)
	state.LookbackDays = types.Int64Value(int64(resp.LookbackDays))
	state.RunCadenceHours = types.Int64Value(int64(resp.RunCadenceHours))
	state.Status = mapEnumPointerValue(resp.Status)
	state.CreateTime = apiTimePointer(resp.CreateTime)
	state.UpdateTime = apiTimePointer(resp.UpdateTime)
	state.CreatedBy = types.StringPointerValue(nullableToPointer(resp.CreatedBy))
	state.LastRunStatus = mapEnumPointerValue(nullableToPointer(resp.LastRunStatus))
	state.LastRunTime = apiTimeNullable(resp.LastRunTime)
	state.LastDispatchTime = apiTimeNullable(resp.LastDispatchTime)
	state.LastSuccessTime = apiTimeNullable(resp.LastSuccessTime)
	state.LatestDataTime = apiTimeNullable(resp.LatestDataTime)
	state.LastBatchId = types.StringPointerValue(nullableToPointer(resp.LastBatchId))
	state.LastError = types.StringPointerValue(nullableToPointer(resp.LastError))
	state.LastErrorCode = types.StringPointerValue(nullableToPointer(resp.LastErrorCode))
	state.LastRowsIngested = intPointerToInt64(resp.LastRowsIngested)
	state.LastRowsDuplicate = intPointerToInt64(resp.LastRowsDuplicate)
	state.LastRowsSkipped = intPointerToInt64(resp.LastRowsSkipped)

	state.Bigquery = resource_datahub_warehouse_integration.NewBigqueryValueNull()
	if cfg := nullableToPointer(resp.Bigquery); cfg != nil {
		v, d := resource_datahub_warehouse_integration.NewBigqueryValue(resource_datahub_warehouse_integration.BigqueryValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"project_id":         types.StringValue(cfg.ProjectId),
			"dataset":            types.StringValue(cfg.Dataset),
			"view":               types.StringValue(cfg.View),
			"billing_project_id": types.StringPointerValue(nullableToPointer(cfg.BillingProjectId)),
			"connection_id":      types.StringPointerValue(nullableToPointer(cfg.ConnectionId)),
			"location":           types.StringPointerValue(nullableToPointer(cfg.Location)),
			"max_bytes_billed":   types.Int64PointerValue(nullableToPointer(cfg.MaxBytesBilled)),
		})
		diags.Append(d...)
		state.Bigquery = v
	}
	state.Snowflake = resource_datahub_warehouse_integration.NewSnowflakeValueNull()
	if cfg := nullableToPointer(resp.Snowflake); cfg != nil {
		v, d := resource_datahub_warehouse_integration.NewSnowflakeValue(resource_datahub_warehouse_integration.SnowflakeValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"org_id":     types.StringValue(cfg.OrgId),
			"account_id": types.StringValue(cfg.AccountId),
			"database":   types.StringValue(cfg.Database),
			"schema":     types.StringValue(cfg.Schema),
			"view":       types.StringValue(cfg.View),
			"warehouse":  types.StringValue(cfg.Warehouse),
		})
		diags.Append(d...)
		state.Snowflake = v
	}
	return diags
}

func datahubWarehouseIntegrationAttrTypes(ctx context.Context) map[string]attr.Type {
	return schemaAttrTypes(resource_datahub_warehouse_integration.DatahubWarehouseIntegrationResourceSchema(ctx).Attributes)
}

func datahubWarehouseIntegrationTerraformValue(ctx context.Context, api *modelsv2.WarehouseIntegration, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model datahubWarehouseIntegrationResourceModel
	diags := mapDatahubWarehouseIntegrationToModel(ctx, api, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model.DatahubWarehouseIntegrationModel, attrTypes)
	diags.Append(d...)
	return tv, diags
}

// The list API allows sparse items when fields is set. We always request full
// items, so missing values needed by the canonical model are a response error.
func datahubWarehouseIntegrationItemTerraformValue(ctx context.Context, item *modelsv2.WarehouseIntegrationListItem, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var diags diag.Diagnostics
	const summary = "Incomplete DataHub Warehouse Integration"
	if item.Id == nil || item.WarehouseType == nil || item.Dataset == nil || item.LookbackDays == nil || item.RunCadenceHours == nil {
		diags.AddError(summary, "The list response is missing an integration ID, warehouse type, dataset or schedule.")
		return tftypes.Value{}, diags
	}
	api := modelsv2.WarehouseIntegration{
		Id:                item.Id,
		Etag:              item.Etag,
		WarehouseType:     *item.WarehouseType,
		Dataset:           *item.Dataset,
		LookbackDays:      *item.LookbackDays,
		RunCadenceHours:   *item.RunCadenceHours,
		Status:            item.Status,
		CreateTime:        item.CreateTime,
		UpdateTime:        item.UpdateTime,
		CreatedBy:         item.CreatedBy,
		LastRunStatus:     item.LastRunStatus,
		LastRunTime:       item.LastRunTime,
		LastDispatchTime:  item.LastDispatchTime,
		LastSuccessTime:   item.LastSuccessTime,
		LatestDataTime:    item.LatestDataTime,
		LastBatchId:       item.LastBatchId,
		LastError:         item.LastError,
		LastErrorCode:     item.LastErrorCode,
		LastRowsIngested:  item.LastRowsIngested,
		LastRowsDuplicate: item.LastRowsDuplicate,
		LastRowsSkipped:   item.LastRowsSkipped,
	}
	switch api.WarehouseType {
	case modelsv2.WarehouseTypeBigquery:
		bq := nullableToPointer(item.Bigquery)
		if bq == nil || bq.ProjectId == nil || bq.Dataset == nil || bq.View == nil {
			diags.AddError(summary, fmt.Sprintf("The list response is missing BigQuery source settings for integration %q.", *item.Id))
			return tftypes.Value{}, diags
		}
		api.Bigquery.Set(modelsv2.BigQueryConfig{
			ProjectId:        *bq.ProjectId,
			Dataset:          *bq.Dataset,
			View:             *bq.View,
			BillingProjectId: bq.BillingProjectId,
			ConnectionId:     bq.ConnectionId,
			Location:         bq.Location,
			MaxBytesBilled:   bq.MaxBytesBilled,
		})
	case modelsv2.WarehouseTypeSnowflake:
		sf := nullableToPointer(item.Snowflake)
		if sf == nil || sf.OrgId == nil || sf.AccountId == nil || sf.Database == nil || sf.Schema == nil || sf.View == nil || sf.Warehouse == nil {
			diags.AddError(summary, fmt.Sprintf("The list response is missing Snowflake source settings for integration %q.", *item.Id))
			return tftypes.Value{}, diags
		}
		api.Snowflake.Set(modelsv2.SnowflakeConfig{
			OrgId:     *sf.OrgId,
			AccountId: *sf.AccountId,
			Database:  *sf.Database,
			Schema:    *sf.Schema,
			View:      *sf.View,
			Warehouse: *sf.Warehouse,
		})
	}
	return datahubWarehouseIntegrationTerraformValue(ctx, &api, attrTypes)
}

func overlayDatahubWarehouseIntegrationComputedFields(ctx context.Context, resp *modelsv2.WarehouseIntegration, plan *datahubWarehouseIntegrationResourceModel) diag.Diagnostics {
	resolved := *plan
	diags := mapDatahubWarehouseIntegrationToModel(ctx, resp, &resolved)
	if diags.HasError() {
		return diags
	}
	plan.Id = resolved.Id
	plan.CreateTime = resolved.CreateTime
	plan.CreatedBy = resolved.CreatedBy
	if plan.Etag.IsUnknown() {
		plan.Etag = resolved.Etag
	}
	if plan.UpdateTime.IsUnknown() {
		plan.UpdateTime = resolved.UpdateTime
	}
	if plan.Status.IsUnknown() {
		plan.Status = resolved.Status
	}
	if plan.LastDispatchTime.IsUnknown() {
		plan.LastDispatchTime = resolved.LastDispatchTime
	}
	if plan.LastRunTime.IsUnknown() {
		plan.LastRunTime = resolved.LastRunTime
	}
	if plan.LastSuccessTime.IsUnknown() {
		plan.LastSuccessTime = resolved.LastSuccessTime
	}
	if plan.LatestDataTime.IsUnknown() {
		plan.LatestDataTime = resolved.LatestDataTime
	}
	if plan.LastRunStatus.IsUnknown() {
		plan.LastRunStatus = resolved.LastRunStatus
	}
	if plan.LastError.IsUnknown() {
		plan.LastError = resolved.LastError
	}
	if plan.LastErrorCode.IsUnknown() {
		plan.LastErrorCode = resolved.LastErrorCode
	}
	if plan.LastRowsIngested.IsUnknown() {
		plan.LastRowsIngested = resolved.LastRowsIngested
	}
	if plan.LastRowsSkipped.IsUnknown() {
		plan.LastRowsSkipped = resolved.LastRowsSkipped
	}
	if plan.LastRowsDuplicate.IsUnknown() {
		plan.LastRowsDuplicate = resolved.LastRowsDuplicate
	}
	if plan.LastBatchId.IsUnknown() {
		plan.LastBatchId = resolved.LastBatchId
	}
	if plan.Bigquery.IsUnknown() {
		plan.Bigquery = resolved.Bigquery
	} else if !plan.Bigquery.IsNull() {
		overlayDatahubBigquery(&resolved.Bigquery, &plan.Bigquery)
	}
	if plan.Snowflake.IsUnknown() {
		plan.Snowflake = resolved.Snowflake
	} else if !plan.Snowflake.IsNull() {
		overlayDatahubSnowflake(&resolved.Snowflake, &plan.Snowflake)
	}
	return diags
}

func overlayDatahubBigquery(resolved, plan *resource_datahub_warehouse_integration.BigqueryValue) {
	if plan.Dataset.IsUnknown() {
		plan.Dataset = resolved.Dataset
	}
	if plan.View.IsUnknown() {
		plan.View = resolved.View
	}
	if plan.BillingProjectId.IsUnknown() {
		plan.BillingProjectId = resolved.BillingProjectId
	}
	if plan.ConnectionId.IsUnknown() {
		plan.ConnectionId = resolved.ConnectionId
	}
	if plan.Location.IsUnknown() {
		plan.Location = resolved.Location
	}
	if plan.MaxBytesBilled.IsUnknown() {
		plan.MaxBytesBilled = resolved.MaxBytesBilled
	}
}

func overlayDatahubSnowflake(resolved, plan *resource_datahub_warehouse_integration.SnowflakeValue) {
	if plan.Database.IsUnknown() {
		plan.Database = resolved.Database
	}
	if plan.Schema.IsUnknown() {
		plan.Schema = resolved.Schema
	}
	if plan.View.IsUnknown() {
		plan.View = resolved.View
	}
	if plan.Warehouse.IsUnknown() {
		plan.Warehouse = resolved.Warehouse
	}
}

func (plan *datahubWarehouseIntegrationResourceModel) toCreateRequest() modelsv2.WarehouseIntegrationCreate {
	req := modelsv2.WarehouseIntegrationCreate{
		WarehouseType:   modelsv2.WarehouseType(plan.WarehouseType.ValueString()),
		Dataset:         plan.Dataset.ValueString(),
		LookbackDays:    int64ToIntPointer(plan.LookbackDays),
		RunCadenceHours: int64ToIntPointer(plan.RunCadenceHours),
	}
	if b := plan.Bigquery; !b.IsUnknown() && !b.IsNull() {
		cfg := modelsv2.BigQueryConfigCreate{ProjectId: b.ProjectId.ValueString()}
		if !b.Dataset.IsUnknown() {
			cfg.Dataset = b.Dataset.ValueStringPointer()
		}
		if !b.View.IsUnknown() {
			cfg.View = b.View.ValueStringPointer()
		}
		if !b.BillingProjectId.IsUnknown() {
			cfg.BillingProjectId = pointerToNullable(b.BillingProjectId.ValueStringPointer())
		}
		if !b.ConnectionId.IsUnknown() {
			cfg.ConnectionId = pointerToNullable(b.ConnectionId.ValueStringPointer())
		}
		if !b.Location.IsUnknown() {
			cfg.Location = pointerToNullable(b.Location.ValueStringPointer())
		}
		if !b.MaxBytesBilled.IsUnknown() {
			cfg.MaxBytesBilled = pointerToNullable(b.MaxBytesBilled.ValueInt64Pointer())
		}
		req.Bigquery.Set(cfg)
	}
	if s := plan.Snowflake; !s.IsUnknown() && !s.IsNull() {
		cfg := modelsv2.SnowflakeConfigCreate{OrgId: s.OrgId.ValueString(), AccountId: s.AccountId.ValueString()}
		if !s.Database.IsUnknown() {
			cfg.Database = s.Database.ValueStringPointer()
		}
		if !s.Schema.IsUnknown() {
			cfg.Schema = s.Schema.ValueStringPointer()
		}
		if !s.View.IsUnknown() {
			cfg.View = s.View.ValueStringPointer()
		}
		if !s.Warehouse.IsUnknown() {
			cfg.Warehouse = s.Warehouse.ValueStringPointer()
		}
		req.Snowflake.Set(cfg)
	}
	return req
}

// The API advances the ETag even for an empty merge patch. Leave unchanged
// groups out entirely so a zero request can be handled with a GET.
func (plan *datahubWarehouseIntegrationResourceModel) toUpdateRequest(state *datahubWarehouseIntegrationResourceModel) modelsv2.WarehouseIntegrationUpdate {
	var req modelsv2.WarehouseIntegrationUpdate
	if !plan.LookbackDays.Equal(state.LookbackDays) {
		req.LookbackDays = int64ToIntPointer(plan.LookbackDays)
	}
	if !plan.RunCadenceHours.Equal(state.RunCadenceHours) {
		req.RunCadenceHours = int64ToIntPointer(plan.RunCadenceHours)
	}
	if b := plan.Bigquery; !b.IsUnknown() && !b.IsNull() {
		var patch modelsv2.BigQueryConfigUpdate
		if !b.BillingProjectId.IsUnknown() && !b.BillingProjectId.Equal(state.Bigquery.BillingProjectId) {
			if b.BillingProjectId.IsNull() {
				patch.BillingProjectId.SetNull()
			} else {
				patch.BillingProjectId.Set(b.BillingProjectId.ValueString())
			}
			req.Bigquery = &patch
		}
		if !b.ConnectionId.IsUnknown() && !b.ConnectionId.Equal(state.Bigquery.ConnectionId) {
			if b.ConnectionId.IsNull() {
				patch.ConnectionId.SetNull()
			} else {
				patch.ConnectionId.Set(b.ConnectionId.ValueString())
			}
			req.Bigquery = &patch
		}
		if !b.Location.IsUnknown() && !b.Location.Equal(state.Bigquery.Location) {
			if b.Location.IsNull() {
				patch.Location.SetNull()
			} else {
				patch.Location.Set(b.Location.ValueString())
			}
			req.Bigquery = &patch
		}
		if !b.MaxBytesBilled.IsUnknown() && !b.MaxBytesBilled.Equal(state.Bigquery.MaxBytesBilled) {
			if b.MaxBytesBilled.IsNull() {
				patch.MaxBytesBilled.SetNull()
			} else {
				patch.MaxBytesBilled.Set(b.MaxBytesBilled.ValueInt64())
			}
			req.Bigquery = &patch
		}
	}
	if s := plan.Snowflake; !s.IsUnknown() && !s.IsNull() {
		if !s.Warehouse.IsUnknown() && !s.Warehouse.IsNull() && !s.Warehouse.Equal(state.Snowflake.Warehouse) {
			req.Snowflake = &modelsv2.SnowflakeConfigUpdate{Warehouse: valueToNullable(s.Warehouse.ValueString())}
		}
	}
	return req
}
