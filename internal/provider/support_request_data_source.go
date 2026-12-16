package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_support_request"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*supportRequestDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*supportRequestDataSource)(nil)

func NewSupportRequestDataSource() datasource.DataSource {
	return &supportRequestDataSource{}
}

type supportRequestDataSource struct {
	client *models.ClientWithResponses
}

type supportRequestDataSourceModel struct {
	datasource_support_request.SupportRequestModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (ds *supportRequestDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_support_request"
}

func (ds *supportRequestDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	ds.client = clients.v1
}

func (ds *supportRequestDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_support_request.SupportRequestDataSourceSchema(ctx)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (ds *supportRequestDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state supportRequestDataSourceModel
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

	// If ticket_id is unknown (depends on a resource not yet created), return early
	// with all computed attributes set to unknown so consumers don't treat them as real values.
	if state.TicketId.IsUnknown() {
		state.Id = types.Int64Unknown()
		state.CreateTime = types.Int64Unknown()
		state.Description = types.StringUnknown()
		state.IsPublic = types.BoolUnknown()
		state.PlatformInfo = types.StringUnknown()
		state.Product = types.StringUnknown()
		state.Requester = types.StringUnknown()
		state.Status = types.StringUnknown()
		state.Subject = types.StringUnknown()
		state.UpdateTime = types.Int64Unknown()
		state.UrlUi = types.StringUnknown()
		state.Platform = types.StringUnknown()
		state.Severity = types.StringUnknown()
		state.Tags = types.ListUnknown(types.StringType)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}

	ticketId := state.TicketId.ValueInt64()
	ticketResp, err := ds.client.GetTicketWithResponse(ctx, ticketId)
	if err != nil {
		resp.Diagnostics.AddError("Error reading support request", err.Error())
		return
	}
	if ticketResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Support request not found", fmt.Sprintf("Support request with ID %d not found", ticketId))
		return
	}
	if ticketResp.StatusCode() != 200 || ticketResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error reading support request",
			fmt.Sprintf("Unexpected status: %d, body: %s", ticketResp.StatusCode(), string(ticketResp.Body)),
		)
		return
	}

	ticket := ticketResp.JSON200
	resp.Diagnostics.Append(mapSupportRequestSummary(ctx, &models.TicketListItem{
		CreateTime: ticket.CreateTime,
		Id:         ticket.Id,
		IsPublic:   ticket.IsPublic,
		Platform:   (*models.TicketListItemPlatform)(ticket.Platform),
		Product:    ticket.Product,
		Requester:  ticket.Requester,
		Severity:   (*string)(ticket.Severity),
		Status:     ticket.Status,
		Subject:    ticket.Subject,
		Tags:       ticket.Tags,
		UpdateTime: ticket.UpdateTime,
		UrlUI:      ticket.UrlUI,
	}, &state.SupportRequestModel)...)
	state.Description = types.StringPointerValue(ticket.Description)
	state.PlatformInfo = types.StringPointerValue(ticket.PlatformInfo)

	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
