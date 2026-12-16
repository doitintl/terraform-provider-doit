package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_commitment"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_commitments"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*commitmentsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*commitmentsDataSource)(nil)

func NewCommitmentsDataSource() datasource.DataSource {
	return &commitmentsDataSource{}
}

type commitmentsDataSource struct {
	client *models.ClientWithResponses
}

type commitmentsDataSourceModel struct {
	datasource_commitments.CommitmentsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *commitmentsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_commitments"
}

func (d *commitmentsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *commitmentsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_commitments.CommitmentsDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
	resp.Schema.Description = "Lists commitment contracts with optional filtering and pagination."
	resp.Schema.MarkdownDescription = resp.Schema.Description
}

func (d *commitmentsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data commitmentsDataSourceModel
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
		data.Commitments = types.ListUnknown(datasource_commitments.CommitmentsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// Build API params
	params := &models.ListCommitmentsParams{}

	// Optional filter
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}

	// Optional sort_by
	if !data.SortBy.IsNull() {
		params.SortBy = new(models.ListCommitmentsParamsSortBy(data.SortBy.ValueString()))
	}

	// Optional sort_order
	if !data.SortOrder.IsNull() {
		params.SortOrder = new(models.ListCommitmentsParamsSortOrder(data.SortOrder.ValueString()))
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountPage,
		func(pageToken *string) ([]models.CommitmentExternalListItem, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListCommitmentsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError("Error listing commitments", err.Error())
				return nil, nil, nil, false
			}
			if apiResp.JSON200 == nil {
				resp.Diagnostics.AddError("Unexpected API response",
					fmt.Sprintf("Status: %d, Body: %s", apiResp.StatusCode(), string(apiResp.Body)))
				return nil, nil, nil, false
			}

			var items []models.CommitmentExternalListItem
			if apiResp.JSON200.Commitments != nil {
				items = *apiResp.JSON200.Commitments
			}
			return items, apiResp.JSON200.PageToken, apiResp.JSON200.RowCount, true
		},
	)
	if !ok {
		return
	}
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	values, diags := convertGeneratedList(ctx, res.items, datasource_commitments.CommitmentsValue{}.Type(ctx),
		schemaAttrTypes(datasource_commitment.CommitmentDataSourceSchema(ctx).Attributes), commitmentItemTerraformValue)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Commitments = values
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
