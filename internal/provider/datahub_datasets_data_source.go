package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_datahub_datasets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*datahubDatasetsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*datahubDatasetsDataSource)(nil)

func NewDatahubDatasetsDataSource() datasource.DataSource {
	return &datahubDatasetsDataSource{}
}

type datahubDatasetsDataSource struct {
	client *models.ClientWithResponses
}

type datahubDatasetsDataSourceModel struct {
	datasource_datahub_datasets.DatahubDatasetsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *datahubDatasetsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_datahub_datasets"
}

func (d *datahubDatasetsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *datahubDatasetsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_datahub_datasets.DatahubDatasetsDataSourceSchema(ctx)

	// Replace the generated "absent when none" wording of the nested lists.
	if datasets, ok := s.Attributes["datasets"].(schema.ListNestedAttribute); ok {
		for name, description := range map[string]string{"dimensions": datahubDimensionsDescription, "metrics": datahubMetricsDescription} {
			if attr, ok := datasets.NestedObject.Attributes[name].(schema.ListNestedAttribute); ok {
				attr.Description = description
				attr.MarkdownDescription = description
				datasets.NestedObject.Attributes[name] = attr
			}
		}
		s.Attributes["datasets"] = datasets
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
	resp.Schema.Description = "Lists all DataHub datasets for the customer."
	resp.Schema.MarkdownDescription = resp.Schema.Description
}

func (d *datahubDatasetsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data datahubDatasetsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, diags := data.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	if !req.Config.Raw.IsFullyKnown() {
		data.Datasets = types.ListUnknown(datasource_datahub_datasets.DatasetsValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// The list endpoint has no parameters — no pagination, no filters.
	apiResp, err := d.client.ListDatahubDatasetsWithResponse(ctx)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading DataHub Datasets",
			fmt.Sprintf("Unable to read DataHub datasets: %v", err),
		)
		return
	}

	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading DataHub Datasets",
			fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	values, diags := convertGeneratedList(ctx, sliceFromPointer(apiResp.JSON200.Datasets), datasource_datahub_datasets.DatasetsValue{}.Type(ctx),
		datahubDatasetAttrTypes(ctx), datahubDatasetItemTerraformValue)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Datasets = values
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
