package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_customer_subscriptions"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*customerSubscriptionsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*customerSubscriptionsDataSource)(nil)

func NewCustomerSubscriptionsDataSource() datasource.DataSource {
	return &customerSubscriptionsDataSource{}
}

type customerSubscriptionsDataSource struct{ client *models.ClientWithResponses }

type customerSubscriptionsDataSourceModel struct {
	datasource_customer_subscriptions.CustomerSubscriptionsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *customerSubscriptionsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_customer_subscriptions"
}

func (d *customerSubscriptionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *customerSubscriptionsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_customer_subscriptions.CustomerSubscriptionsDataSourceSchema(ctx)

	s.Description = "Organization-wide subscriptions visible to the caller. Alerts and budgets are listed too; their entries have type `alert` or `budget` and no schedule. Without `max_results` every page is fetched; with it, a single page is returned together with the `page_token` of the next one."
	s.MarkdownDescription = s.Description

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *customerSubscriptionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data customerSubscriptionsDataSourceModel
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
		data.Items = types.ListUnknown(datasource_customer_subscriptions.ItemsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	params := &models.ListCustomerSubscriptionsParams{}
	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountTotal,
		func(pageToken *string) ([]models.CustomerSubscription, *string, *int64, bool) {
			params.PageToken = pageToken
			page, pageOK := d.listPage(ctx, params, &resp.Diagnostics)
			if !pageOK {
				return nil, nil, nil, false
			}
			return page.Items, page.PageToken, &page.RowCount, true
		},
	)
	if !ok {
		return
	}
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	resp.Diagnostics.Append(mapCustomerSubscriptionsToDataSource(ctx, res.items, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listPage fetches one page and validates the response.
func (d *customerSubscriptionsDataSource) listPage(ctx context.Context, params *models.ListCustomerSubscriptionsParams, diags *diag.Diagnostics) (*models.CustomerSubscriptionListResponse, bool) {
	apiResp, err := d.client.ListCustomerSubscriptionsWithResponse(ctx, params)
	if err != nil {
		diags.AddError("Error Reading Customer Subscriptions", fmt.Sprintf("Could not list customer subscriptions: %v", err))
		return nil, false
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		diags.AddError("Error Reading Customer Subscriptions", fmt.Sprintf("status %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)))
		return nil, false
	}
	return apiResp.JSON200, true
}
