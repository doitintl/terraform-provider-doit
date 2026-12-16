package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_label"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*labelDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*labelDataSource)(nil)

func NewLabelDataSource() datasource.DataSource {
	return &labelDataSource{}
}

type (
	labelDataSource struct {
		client *models.ClientWithResponses
	}
	labelDataSourceModel struct {
		datasource_label.LabelModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *labelDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_label"
}

func (d *labelDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_label.LabelDataSourceSchema(ctx)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *labelDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *labelDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data labelDataSourceModel

	// Read Terraform configuration data into the model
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

	// If ID is unknown (depends on a resource not yet created), set all computed
	// attributes to unknown so consumers don't treat null as a real value during planning.
	if data.Id.IsUnknown() {
		data.Name = types.StringUnknown()
		data.Color = types.StringUnknown()
		data.Type = types.StringUnknown()
		data.CreateTime = types.StringUnknown()
		data.UpdateTime = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// Call API to get label
	labelResp, err := d.client.GetLabelWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Label",
			"Could not read label ID "+data.Id.ValueString()+": "+err.Error(),
		)
		return
	}

	if labelResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error Reading Label",
			fmt.Sprintf("Could not read label ID %s, status: %d, body: %s", data.Id.ValueString(), labelResp.StatusCode(), string(labelResp.Body)),
		)
		return
	}

	if labelResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Label",
			"Received empty response body for label ID "+data.Id.ValueString(),
		)
		return
	}

	tv, diags := labelTerraformValue(ctx, labelResp.JSON200, labelAttrTypes(ctx), labelTimeUTC)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_label.LabelDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.LabelModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
