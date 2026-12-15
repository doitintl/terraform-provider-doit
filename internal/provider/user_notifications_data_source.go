package provider

import (
	"context"
	"fmt"
	"maps"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_user_notifications"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var _ datasource.DataSource = (*userNotificationsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*userNotificationsDataSource)(nil)

func NewUserNotificationsDataSource() datasource.DataSource {
	return &userNotificationsDataSource{}
}

type userNotificationsDataSource struct{ client *models.ClientWithResponses }

type userNotificationsDataSourceModel struct {
	datasource_user_notifications.UserNotificationsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *userNotificationsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user_notifications"
}

func (d *userNotificationsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *userNotificationsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_user_notifications.UserNotificationsDataSourceSchema(ctx)

	// The spec text for these endpoints also mentions organization-wide
	// notifications, which are a separate resource (doit_customer_notification).
	s.Description = "Personal notification configs of a user, with the notification types each one subscribes to."
	s.MarkdownDescription = s.Description

	// The generated settings text is written for API clients (camelCase
	// names, permission IDs).
	if items, ok := s.Attributes["items"].(schema.ListNestedAttribute); ok {
		if settings, ok := items.NestedObject.Attributes["settings"].(schema.SingleNestedAttribute); ok {
			settings.Description = userNotificationDataSourceSettingsDescription
			settings.MarkdownDescription = settings.Description
			items.NestedObject.Attributes["settings"] = settings
		}
		s.Attributes["items"] = items
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *userNotificationsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data userNotificationsDataSourceModel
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

	if data.UserId.IsUnknown() {
		data.Items = types.ListUnknown(datasource_user_notifications.ItemsValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	userID := data.UserId.ValueString()

	// The endpoint is not paginated: it returns every notification of the user.
	apiResp, err := d.client.ListUserNotificationsWithResponse(ctx, userID)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading User Notifications", fmt.Sprintf("Could not list notifications of user %s: %v", userID, err))
		return
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Reading User Notifications", fmt.Sprintf("User %s: status %d, body: %s", userID, apiResp.StatusCode(), string(apiResp.Body)))
		return
	}

	items, diags := convertGeneratedList(ctx, apiResp.JSON200.Items, datasource_user_notifications.ItemsValue{}.Type(ctx),
		userNotificationAttrTypes(ctx), userNotificationItemTerraformValue)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = items
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// userNotificationItemTerraformValue omits user_id because it belongs to
// the outer list model. The source attribute types are shared by all items.
func userNotificationItemTerraformValue(ctx context.Context, apiResp *models.UserNotification, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model userNotificationResourceModel
	diags := mapUserNotificationToModel(ctx, apiResp, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	obj, d := types.ObjectValueFrom(ctx, attrTypes, model.UserNotificationModel)
	diags.Append(d...)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}

	attrs := obj.Attributes()
	delete(attrs, "user_id")
	itemTypes := maps.Clone(attrTypes)
	delete(itemTypes, "user_id")
	item, d := types.ObjectValue(itemTypes, attrs)
	diags.Append(d...)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, err := item.ToTerraformValue(ctx)
	if err != nil {
		diags.AddError("Error Converting Value", fmt.Sprintf("Could not convert the user notification to a Terraform value: %v", err))
	}
	return tv, diags
}
