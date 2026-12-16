package provider

import (
	"context"
	"fmt"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_users"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*usersDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*usersDataSource)(nil)

func NewUsersDataSource() datasource.DataSource {
	return &usersDataSource{}
}

type usersDataSource struct {
	client *models.ClientWithResponses
}

type usersDataSourceModel struct {
	datasource_users.UsersModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *usersDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_users"
}

func (d *usersDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_users.UsersDataSourceSchema(ctx)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	// Override email: it's an input-only filter, not a computed output.
	s.Attributes["email"] = schema.StringAttribute{
		Optional:            true,
		Description:         "Filter by exact email address. When provided, returns at most one user matching this email. The email is matched case-insensitively.",
		MarkdownDescription: "Filter by exact email address. When provided, returns at most one user matching this email. The email is matched case-insensitively.",
	}

	resp.Schema = s
}

func (d *usersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *usersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data usersDataSourceModel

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

	// If email is unknown (depends on an unresolved resource), defer the API call
	// and return unknown outputs to prevent Terraform from using incorrect data.
	if data.Email.IsUnknown() {
		data.RowCount = types.Int64Unknown()
		data.Users = types.ListUnknown(datasource_users.UsersValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// Build query params, passing email filter if provided
	var params *models.ListUsersParams
	if !data.Email.IsNull() {
		params = &models.ListUsersParams{
			Email: new(openapi_types.Email(data.Email.ValueString())),
		}
	}

	apiResp, err := d.client.ListUsersWithResponse(ctx, params)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Users",
			fmt.Sprintf("Unable to read users: %v", err),
		)
		return
	}

	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Users",
			fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	result := apiResp.JSON200

	userCount := int64(0)
	if result.Users != nil {
		userCount = int64(len(*result.Users))
	}

	// Map row count
	if result.RowCount != nil {
		data.RowCount = types.Int64Value(*result.RowCount)
	} else {
		data.RowCount = types.Int64Value(userCount)
	}

	users := sliceFromPointer(result.Users)
	elem := datasource_users.UsersValue{}
	list, diags := buildObjectList(elem.Type(ctx), elem.AttributeTypes(ctx), len(users),
		func(i int) (map[string]attr.Value, diag.Diagnostics) {
			var mapped userResourceModel
			mapUserToModelFor(&users[i], &mapped, dataSourceMapping)
			return map[string]attr.Value{
				"id":              mapped.Id,
				"email":           mapped.Email,
				"display_name":    mapped.DisplayName,
				"first_name":      mapped.FirstName,
				"last_name":       mapped.LastName,
				"job_title":       mapped.JobTitle,
				"language":        mapped.Language,
				"phone":           mapped.Phone,
				"phone_extension": mapped.PhoneExtension,
				"organization_id": mapped.OrganizationId,
				"role_id":         mapped.RoleId,
				"status":          mapped.Status,
			}, nil
		}, datasource_users.NewUsersValue)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Users = list
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
