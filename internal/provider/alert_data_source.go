package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alert"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*alertDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*alertDataSource)(nil)

func NewAlertDataSource() datasource.DataSource {
	return &alertDataSource{}
}

type alertDataSource struct {
	client *models.ClientWithResponses
}

type alertDataSourceModel struct {
	datasource_alert.AlertModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (ds *alertDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alert"
}

func (ds *alertDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	ds.client = clients.v1
}

func (ds *alertDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_alert.AlertDataSourceSchema(ctx)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (ds *alertDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data alertDataSourceModel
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
		data.CreateTime = types.Int64Unknown()
		data.UpdateTime = types.Int64Unknown()
		data.LastAlerted = types.Int64Unknown()
		data.Recipients = types.ListUnknown(types.StringType)
		data.RecipientsSlackChannels = types.ListUnknown(datasource_alert.RecipientsSlackChannelsValue{}.Type(ctx))
		data.Config = datasource_alert.NewConfigValueUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	id := data.Id.ValueString()
	alertResp, err := ds.client.GetAlertWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading alert", err.Error())
		return
	}
	if alertResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Alert not found", fmt.Sprintf("Alert with ID %s not found", id))
		return
	}
	if alertResp.StatusCode() != 200 || alertResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error reading alert",
			fmt.Sprintf("Unexpected status: %d, body: %s", alertResp.StatusCode(), string(alertResp.Body)),
		)
		return
	}

	tv, diags := alertTerraformValue(ctx, alertResp.JSON200, alertAttrTypes(ctx))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_alert.AlertDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.AlertModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
