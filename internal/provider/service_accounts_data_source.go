package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_service_accounts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var _ datasource.DataSource = (*serviceAccountsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*serviceAccountsDataSource)(nil)

func NewServiceAccountsDataSource() datasource.DataSource { return &serviceAccountsDataSource{} }

type serviceAccountsDataSource struct{ client *models.ClientWithResponses }

type serviceAccountsDataSourceModel struct {
	datasource_service_accounts.ServiceAccountsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *serviceAccountsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_accounts"
}

func (d *serviceAccountsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *serviceAccountsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_service_accounts.ServiceAccountsDataSourceSchema(ctx)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *serviceAccountsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data serviceAccountsDataSourceModel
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
		data.Items = types.ListUnknown(datasource_service_accounts.ItemsValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	apiResp, err := d.client.ListServiceAccountsWithResponse(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Service Accounts", fmt.Sprintf("Could not list service accounts: %v", err))
		return
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Reading Service Accounts", fmt.Sprintf("status %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)))
		return
	}

	resp.Diagnostics.Append(mapServiceAccountsToModel(ctx, apiResp.JSON200.Items, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func mapServiceAccountsToModel(ctx context.Context, items []models.ServiceAccount, data *serviceAccountsDataSourceModel) diag.Diagnostics {
	list, diags := convertGeneratedList(ctx, items, datasource_service_accounts.ItemsValue{}.Type(ctx), serviceAccountAttrTypes(ctx),
		func(ctx context.Context, item *models.ServiceAccount, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
			var mapped serviceAccountResourceModel
			diags := mapServiceAccountToModel(ctx, item, &mapped)
			if diags.HasError() {
				return tftypes.Value{}, diags
			}
			if mapped.Id.IsNull() {
				diags.AddError("Invalid Service Accounts Response", "A service account in the list has no ID")
				return tftypes.Value{}, diags
			}
			tv, d := generatedModelTerraformValue(ctx, mapped.ServiceAccountModel, attrTypes)
			diags.Append(d...)
			return tv, diags
		})
	if !diags.HasError() {
		data.Items = list
	}
	return diags
}
