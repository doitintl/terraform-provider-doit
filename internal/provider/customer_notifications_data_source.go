package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_notifications"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*customerNotificationsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*customerNotificationsDataSource)(nil)

func NewCustomerNotificationsDataSource() datasource.DataSource {
	return &customerNotificationsDataSource{}
}

type customerNotificationsDataSource struct{ client *models.ClientWithResponses }

type customerNotificationsDataSourceModel struct {
	datasource_customer_notifications.CustomerNotificationsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *customerNotificationsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_customer_notifications"
}

func (d *customerNotificationsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *customerNotificationsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_customer_notifications.CustomerNotificationsDataSourceSchema(ctx)

	s.Description = "Organization-wide notification configs: the notification types each subscribes to, delivered by email, Slack and Microsoft Teams. Configs that also hold a type the API does not expose (a dashboard, report or commitment subscription, or a prompt schedule) are not listed. Requires the Manage settings permission."
	s.MarkdownDescription = s.Description

	// The generated settings text is written for API clients (camelCase names).
	if items, ok := s.Attributes["items"].(schema.ListNestedAttribute); ok {
		if settings, ok := items.NestedObject.Attributes["settings"].(schema.SingleNestedAttribute); ok {
			settings.Description = customerNotificationDataSourceSettingsDescription
			settings.MarkdownDescription = settings.Description
			items.NestedObject.Attributes["settings"] = settings
		}
		s.Attributes["items"] = items
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *customerNotificationsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data customerNotificationsDataSourceModel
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

	// There are no inputs besides the timeouts; this guards direct protocol
	// clients that pass an unknown configuration.
	if !req.Config.Raw.IsFullyKnown() {
		data.Items = types.ListUnknown(datasource_customer_notifications.ItemsValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// The endpoint is not paginated: it returns every notification of the tenant.
	apiResp, err := d.client.ListCustomerNotificationsWithResponse(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Customer Notifications", fmt.Sprintf("Could not list customer notifications: %v", err))
		return
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Reading Customer Notifications", fmt.Sprintf("status %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)))
		return
	}

	items, diags := convertGeneratedList(ctx, apiResp.JSON200.Items, datasource_customer_notifications.ItemsValue{}.Type(ctx),
		customerNotificationAttrTypes(ctx), customerNotificationTerraformValue)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = items
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
