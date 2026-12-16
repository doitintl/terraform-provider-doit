package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_datahub_dataset"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*datahubDatasetDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*datahubDatasetDataSource)(nil)

func NewDatahubDatasetDataSource() datasource.DataSource {
	return &datahubDatasetDataSource{}
}

type datahubDatasetDataSource struct {
	client *models.ClientWithResponses
}

type datahubDatasetDataSourceModel struct {
	datasource_datahub_dataset.DatahubDatasetModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (ds *datahubDatasetDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_datahub_dataset"
}

func (ds *datahubDatasetDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	ds.client = clients.v1
}

func (ds *datahubDatasetDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_datahub_dataset.DatahubDatasetDataSourceSchema(ctx)

	if attr, ok := s.Attributes["dimensions"].(schema.ListNestedAttribute); ok {
		attr.Description = datahubDimensionsDescription
		attr.MarkdownDescription = attr.Description
		s.Attributes["dimensions"] = attr
	}
	if attr, ok := s.Attributes["metrics"].(schema.ListNestedAttribute); ok {
		attr.Description = datahubMetricsDescription
		attr.MarkdownDescription = attr.Description
		s.Attributes["metrics"] = attr
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
	resp.Schema.Description = "Retrieves a specific DataHub dataset by name."
	resp.Schema.MarkdownDescription = resp.Schema.Description
}

func (ds *datahubDatasetDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state datahubDatasetDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, diags := state.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	// If name is unknown (depends on a resource not yet created), set all computed
	// attributes to unknown so consumers don't treat null as a real value during planning.
	if state.Name.IsUnknown() {
		state.Description = types.StringUnknown()
		state.DisplayName = types.StringUnknown()
		state.LogoName = types.StringUnknown()
		state.AnomalyDetection = types.BoolUnknown()
		state.Records = types.Int64Unknown()
		state.UpdatedBy = types.StringUnknown()
		state.LastUpdated = types.StringUnknown()
		state.Dimensions = types.ListUnknown(datasource_datahub_dataset.DimensionsValue{}.Type(ctx))
		state.Metrics = types.ListUnknown(datasource_datahub_dataset.MetricsValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}

	name := state.Name.ValueString()
	datasetResp, err := ds.client.GetDatahubDatasetWithResponse(ctx, name)
	if err != nil {
		resp.Diagnostics.AddError("Error reading DataHub dataset", err.Error())
		return
	}
	if datasetResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("DataHub dataset not found", fmt.Sprintf("Dataset with name %q not found", name))
		return
	}
	if datasetResp.StatusCode() != 200 || datasetResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error reading DataHub dataset",
			fmt.Sprintf("Unexpected status: %d, body: %s", datasetResp.StatusCode(), string(datasetResp.Body)),
		)
		return
	}

	tv, diags := datahubDatasetTerraformValue(ctx, datahubFieldsFromGet(datasetResp.JSON200), datahubDatasetAttrTypes(ctx))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_datahub_dataset.DatahubDatasetDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &state.DatahubDatasetModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
