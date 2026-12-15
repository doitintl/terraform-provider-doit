package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_notification"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*customerNotificationDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*customerNotificationDataSource)(nil)

func NewCustomerNotificationDataSource() datasource.DataSource {
	return &customerNotificationDataSource{}
}

type customerNotificationDataSource struct{ client *models.ClientWithResponses }

type customerNotificationDataSourceModel struct {
	datasource_customer_notification.CustomerNotificationModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *customerNotificationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_customer_notification"
}

func (d *customerNotificationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *customerNotificationDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_customer_notification.CustomerNotificationDataSourceSchema(ctx)

	s.Description = "Organization-wide notification config: the notification types it subscribes to, delivered by email, Slack and Microsoft Teams. Requires the Manage settings permission."
	s.MarkdownDescription = s.Description

	// The generated settings text is written for API clients (camelCase names).
	if settings, ok := s.Attributes["settings"].(schema.SingleNestedAttribute); ok {
		settings.Description = customerNotificationDataSourceSettingsDescription
		settings.MarkdownDescription = settings.Description
		s.Attributes["settings"] = settings
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *customerNotificationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data customerNotificationDataSourceModel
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

	if data.Id.IsUnknown() {
		data.Name = types.StringUnknown()
		data.CreateTime = types.StringUnknown()
		data.UpdateTime = types.StringUnknown()
		data.Etag = types.StringUnknown()
		data.Destinations = datasource_customer_notification.NewDestinationsValueUnknown()
		data.Settings = datasource_customer_notification.NewSettingsValueUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	id := data.Id.ValueString()

	apiResp, err := d.client.GetCustomerNotificationWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Customer Notification", fmt.Sprintf("Could not read notification %s: %v", id, err))
		return
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Reading Customer Notification", fmt.Sprintf("Notification %s: status %d, body: %s", id, apiResp.StatusCode(), string(apiResp.Body)))
		return
	}

	if got := nullableToPointer(apiResp.JSON200.Id); got == nil || *got != id {
		returned := ""
		if got != nil {
			returned = *got
		}
		resp.Diagnostics.AddError("Invalid Customer Notification Response", fmt.Sprintf("Requested notification %s but API returned ID %q", id, returned))
		return
	}

	tv, diags := customerNotificationTerraformValue(ctx, apiResp.JSON200, customerNotificationAttrTypes(ctx))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_customer_notification.CustomerNotificationDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.CustomerNotificationModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
