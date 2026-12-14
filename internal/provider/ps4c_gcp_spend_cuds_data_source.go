package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_gcp_spend_cuds"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*ps4cGcpSpendCudsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*ps4cGcpSpendCudsDataSource)(nil)

func NewPs4cGcpSpendCudsDataSource() datasource.DataSource {
	return &ps4cGcpSpendCudsDataSource{}
}

type ps4cGcpSpendCudsDataSource struct {
	client *models.ClientWithResponses
}

type ps4cGcpSpendCudsDataSourceModel struct {
	datasource_ps4c_gcp_spend_cuds.Ps4cGcpSpendCudsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *ps4cGcpSpendCudsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ps4c_gcp_spend_cuds"
}

func (d *ps4cGcpSpendCudsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *ps4cGcpSpendCudsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_ps4c_gcp_spend_cuds.Ps4cGcpSpendCudsDataSourceSchema(ctx)

	s.MarkdownDescription = "List spend-based commitments (CUDs) for a GCP billing account tracked by PerfectScale for Commitments (PS4C)."
	s.Description = "List spend-based commitments (CUDs) for a GCP billing account tracked by PerfectScale for Commitments (PS4C)."

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "A `page_token` expires. An invalid or expired one fails the read; read again without `page_token` to start over.")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *ps4cGcpSpendCudsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data ps4cGcpSpendCudsDataSourceModel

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
		data.Items = types.ListUnknown(datasource_ps4c_gcp_spend_cuds.ItemsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	billingAccountId := data.BillingAccountId.ValueString()
	params := &models.ListGcpSpendCudsParams{}

	if !data.Status.IsNull() {
		params.Status = new(models.ListGcpSpendCudsParamsStatus(data.Status.ValueString()))
	}
	if !data.GcpService.IsNull() {
		params.GcpService = new(models.ListGcpSpendCudsParamsGcpService(data.GcpService.ValueString()))
	}
	if !data.Region.IsNull() {
		params.Region = new(data.Region.ValueString())
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(int(data.MaxResults.ValueInt64()))
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountTotal,
		func(pageToken *string) ([]models.GcpSpendCud, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListGcpSpendCudsWithResponse(ctx, billingAccountId, params)
			if err != nil {
				resp.Diagnostics.AddError("Error Reading PS4C GCP Spend CUDs", fmt.Sprintf("Unable to read PS4C GCP spend CUDs: %v", err))
				return nil, nil, nil, false
			}
			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError("Error Reading PS4C GCP Spend CUDs", fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)))
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			return result.Items, nullableToPointer(result.PageToken), nullableToPointer(result.RowCount), true
		},
	)
	if !ok {
		return
	}
	allCuds := res.items
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	itemsList, itemsDiags := mapGcpSpendCudsToItemsList(ctx, allCuds)
	resp.Diagnostics.Append(itemsDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = itemsList

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
