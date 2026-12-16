package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_anomaly"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*anomalyDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*anomalyDataSource)(nil)

func NewAnomalyDataSource() datasource.DataSource {
	return &anomalyDataSource{}
}

type anomalyDataSource struct {
	client *models.ClientWithResponses
}

type anomalyDataSourceModel struct {
	datasource_anomaly.AnomalyModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (ds *anomalyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_anomaly"
}

func (ds *anomalyDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	ds.client = clients.v1
}

func (ds *anomalyDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_anomaly.AnomalyDataSourceSchema(ctx)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (ds *anomalyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data anomalyDataSourceModel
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
		data.Acknowledged = types.BoolUnknown()
		data.AcknowledgedAt = types.StringUnknown()
		data.AcknowledgedBy = types.StringUnknown()
		data.ActualCost = types.Float64Unknown()
		data.Allocations = types.ListUnknown(datasource_anomaly.AllocationsValue{}.Type(ctx))
		data.Attribution = types.StringUnknown()
		data.BillingAccount = types.StringUnknown()
		data.CostOfAnomaly = types.Float64Unknown()
		data.CustomerFeedback = datasource_anomaly.NewCustomerFeedbackValueUnknown()
		data.DeactivationReason = types.StringUnknown()
		data.EndTime = types.Int64Unknown()
		data.EntityLabel = types.StringUnknown()
		data.EntityName = types.StringUnknown()
		data.ExpectedMaxCost = types.Float64Unknown()
		data.InitialNotifications = types.ListUnknown(datasource_anomaly.InitialNotificationsValue{}.Type(ctx))
		data.LinkedAnomalies = types.ListUnknown(types.StringType)
		data.MonitorLevel = types.StringUnknown()
		data.Notifications = types.ListUnknown(datasource_anomaly.NotificationsValue{}.Type(ctx))
		data.Platform = types.StringUnknown()
		data.ProviderDisplayName = types.StringUnknown()
		data.ResourceData = types.ListUnknown(datasource_anomaly.ResourceDataValue{}.Type(ctx))
		data.Scope = types.StringUnknown()
		data.ServiceName = types.StringUnknown()
		data.SeverityLevel = types.StringUnknown()
		data.StartTime = types.Int64Unknown()
		data.Status = types.StringUnknown()
		data.TimeFrame = types.StringUnknown()
		data.Top3skus = types.ListUnknown(datasource_anomaly.Top3skusValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	id := data.Id.ValueString()
	anomalyResp, err := ds.client.GetAnomalyWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading anomaly", err.Error())
		return
	}
	if anomalyResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Anomaly not found", fmt.Sprintf("Anomaly with ID %s not found", id))
		return
	}
	if anomalyResp.StatusCode() != 200 || anomalyResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error reading anomaly",
			fmt.Sprintf("Unexpected status: %d, body: %s", anomalyResp.StatusCode(), string(anomalyResp.Body)),
		)
		return
	}

	api := anomalyResp.JSON200
	// The GET response omits the ID. Retain the requested one.
	resp.Diagnostics.Append(mapAnomalyToModel(ctx, new(anomalyFromDetail(api, id)), &data.AnomalyModel)...)
	data.CustomerFeedback, diags = mapAnomalyCustomerFeedback(ctx, api.CustomerFeedback)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
