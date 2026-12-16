package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_support_request"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_support_requests"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*supportRequestsDataSource)(nil)

func NewSupportRequestsDataSource() datasource.DataSource {
	return &supportRequestsDataSource{}
}

type supportRequestsDataSource struct {
	client *models.ClientWithResponses
}

type supportRequestsDataSourceModel struct {
	datasource_support_requests.SupportRequestsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *supportRequestsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_support_requests"
}

func (d *supportRequestsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_support_requests.SupportRequestsDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *supportRequestsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *supportRequestsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data supportRequestsDataSourceModel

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
		data.Tickets = types.ListUnknown(datasource_support_requests.TicketsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	// Build query parameters
	params := &models.ListTicketsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.MinCreationTime.IsNull() {
		params.MinCreationTime = new(data.MinCreationTime.ValueString())
	}
	if !data.MaxCreationTime.IsNull() {
		params.MaxCreationTime = new(data.MaxCreationTime.ValueString())
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountPage,
		func(pageToken *string) ([]models.TicketListItem, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListTicketsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Support Requests",
					fmt.Sprintf("Unable to read support requests: %v", err),
				)
				return nil, nil, nil, false
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Support Requests",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			var items []models.TicketListItem
			if result.Tickets != nil {
				items = *result.Tickets
			}
			return items, result.PageToken, result.RowCount, true
		},
	)
	if !ok {
		return
	}
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	values, diags := convertGeneratedList(ctx, res.items, datasource_support_requests.TicketsValue{}.Type(ctx),
		schemaAttrTypes(datasource_support_request.SupportRequestDataSourceSchema(ctx).Attributes), supportRequestItemTerraformValue)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Tickets = values
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
