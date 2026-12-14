package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_gcp_billing_accounts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*ps4cGcpBillingAccountsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*ps4cGcpBillingAccountsDataSource)(nil)

func NewPs4cGcpBillingAccountsDataSource() datasource.DataSource {
	return &ps4cGcpBillingAccountsDataSource{}
}

type ps4cGcpBillingAccountsDataSource struct {
	client *models.ClientWithResponses
}

type ps4cGcpBillingAccountsDataSourceModel struct {
	datasource_ps4c_gcp_billing_accounts.Ps4cGcpBillingAccountsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *ps4cGcpBillingAccountsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ps4c_gcp_billing_accounts"
}

func (d *ps4cGcpBillingAccountsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *ps4cGcpBillingAccountsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_ps4c_gcp_billing_accounts.Ps4cGcpBillingAccountsDataSourceSchema(ctx)

	s.MarkdownDescription = "List GCP Billing Accounts tracked by PerfectScale for Commitments (PS4C)."
	s.Description = "List GCP Billing Accounts tracked by PerfectScale for Commitments (PS4C)."

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "A `page_token` expires. An invalid or expired one fails the read; read again without `page_token` to start over.")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *ps4cGcpBillingAccountsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data ps4cGcpBillingAccountsDataSourceModel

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

	// The results are not yet known. page_token is one of them in every mode:
	// a read replaces it with the next page's token, or null. The inputs stay
	// as configured.
	if !req.Config.Raw.IsFullyKnown() {
		data.Items = types.ListUnknown(datasource_ps4c_gcp_billing_accounts.ItemsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	params := &models.ListGcpBillingAccountsParams{}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(int(data.MaxResults.ValueInt64()))
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountTotal,
		func(pageToken *string) ([]models.GcpBillingAccount, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListGcpBillingAccountsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError("Error Reading PS4C GCP Billing Accounts", fmt.Sprintf("Unable to read PS4C GCP billing accounts: %v", err))
				return nil, nil, nil, false
			}
			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError("Error Reading PS4C GCP Billing Accounts", fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)))
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			return result.Items, nullableToPointer(result.PageToken), nullableToPointer(result.RowCount), true
		},
	)
	if !ok {
		return
	}
	allAccounts := res.items
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	itemsList, itemsDiags := mapGcpBillingAccountsToItemsList(ctx, allAccounts)
	resp.Diagnostics.Append(itemsDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = itemsList

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
