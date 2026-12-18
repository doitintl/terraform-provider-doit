package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_datahub_warehouse_integration"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = (*datahubWarehouseIntegrationDataSource)(nil)
var _ datasource.DataSource = (*datahubWarehouseIntegrationDataSource)(nil)

func NewDatahubWarehouseIntegrationDataSource() datasource.DataSource {
	return &datahubWarehouseIntegrationDataSource{}
}

type datahubWarehouseIntegrationDataSource struct{ client *modelsv2.ClientWithResponses }

type datahubWarehouseIntegrationDataSourceModel struct {
	datasource_datahub_warehouse_integration.DatahubWarehouseIntegrationModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *datahubWarehouseIntegrationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_datahub_warehouse_integration"
}

func (d *datahubWarehouseIntegrationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients != nil {
		d.client = clients.v2
	}
}

func (d *datahubWarehouseIntegrationDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_datahub_warehouse_integration.DatahubWarehouseIntegrationDataSourceSchema(ctx)
	s.Description = "Reads a DataHub warehouse integration by ID using the beta v2 API. To find an ID, filter `doit_datahub_warehouse_integrations` by the target dataset.\n\n" +
		"The latest run can change between reads even when the configuration ETag stays the same."
	s.MarkdownDescription = s.Description
	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"id": "Integration ID from the `doit_datahub_warehouse_integration` resource or the `doit_datahub_warehouse_integrations` data source.",
	})
	setWarehouseIntegrationDescriptions(s.Attributes)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

// Both the individual lookup and each list item describe a complete integration.
func setWarehouseIntegrationDescriptions(attrs map[string]schema.Attribute) {
	setDataSourceAttributeDescriptions(attrs, map[string]string{
		"warehouse_type":    "Source warehouse, either `bigquery` or `snowflake`.",
		"dataset":           "Target DataHub dataset name.",
		"bigquery":          "BigQuery source and execution settings, or null for Snowflake.",
		"snowflake":         "Snowflake source and execution settings, or null for BigQuery.",
		"etag":              "Current configuration ETag. Ingestion runs can change run statistics without changing this value.",
		"status":            "Current integration status (`active`, `paused` or `disabled`).",
		"lookback_days":     "Maximum number of UTC days before today scanned on a scheduled run.",
		"run_cadence_hours": "Minimum hours between scheduled runs.",
	})
}

func (d *datahubWarehouseIntegrationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data datahubWarehouseIntegrationDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !req.Config.Raw.IsFullyKnown() {
		data.Bigquery = datasource_datahub_warehouse_integration.NewBigqueryValueUnknown()
		data.Snowflake = datasource_datahub_warehouse_integration.NewSnowflakeValueUnknown()
		data.CreateTime = types.StringUnknown()
		data.CreatedBy = types.StringUnknown()
		data.Dataset = types.StringUnknown()
		data.Etag = types.StringUnknown()
		data.LastBatchId = types.StringUnknown()
		data.LastDispatchTime = types.StringUnknown()
		data.LastError = types.StringUnknown()
		data.LastErrorCode = types.StringUnknown()
		data.LastRowsDuplicate = types.Int64Unknown()
		data.LastRowsIngested = types.Int64Unknown()
		data.LastRowsSkipped = types.Int64Unknown()
		data.LastRunStatus = types.StringUnknown()
		data.LastRunTime = types.StringUnknown()
		data.LastSuccessTime = types.StringUnknown()
		data.LatestDataTime = types.StringUnknown()
		data.LookbackDays = types.Int64Unknown()
		data.RunCadenceHours = types.Int64Unknown()
		data.Status = types.StringUnknown()
		data.UpdateTime = types.StringUnknown()
		data.WarehouseType = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	readTimeout, diags := data.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	id := data.Id.ValueString()
	const summary = "Error Reading DataHub Warehouse Integration"
	result, err := d.client.GetDatahubWarehouseIntegrationWithResponse(ctx, id, &modelsv2.GetDatahubWarehouseIntegrationParams{})
	if err != nil {
		resp.Diagnostics.AddError(summary, apiErrorDetail("Could not read DataHub warehouse integration "+id, err))
		return
	}
	if result.StatusCode() == 404 {
		resp.Diagnostics.AddError("DataHub Warehouse Integration Not Found", fmt.Sprintf("No integration with ID %q was found for this customer (status 404). Use doit_datahub_warehouse_integrations with a dataset filter to find the integration ID.", id))
		return
	}
	if result.StatusCode() != 200 || result.JSON200 == nil {
		resp.Diagnostics.AddError(summary, fmt.Sprintf("Could not read DataHub warehouse integration %s, status: %d, body: %s", id, result.StatusCode(), result.Body))
		return
	}
	if got := result.JSON200.Id; got == nil || *got != id {
		resp.Diagnostics.AddError(summary, fmt.Sprintf("The response did not contain the requested integration ID %q.", id))
		return
	}

	tv, diags := datahubWarehouseIntegrationTerraformValue(ctx, result.JSON200, datahubWarehouseIntegrationAttrTypes(ctx))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_datahub_warehouse_integration.DatahubWarehouseIntegrationDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.DatahubWarehouseIntegrationModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
