package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_ps4c_aws_organizations"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*ps4cAwsOrganizationsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*ps4cAwsOrganizationsDataSource)(nil)

func NewPs4cAwsOrganizationsDataSource() datasource.DataSource {
	return &ps4cAwsOrganizationsDataSource{}
}

type ps4cAwsOrganizationsDataSource struct {
	client *models.ClientWithResponses
}

type ps4cAwsOrganizationsDataSourceModel struct {
	datasource_ps4c_aws_organizations.Ps4cAwsOrganizationsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *ps4cAwsOrganizationsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ps4c_aws_organizations"
}

func (d *ps4cAwsOrganizationsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *ps4cAwsOrganizationsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_ps4c_aws_organizations.Ps4cAwsOrganizationsDataSourceSchema(ctx)

	s.MarkdownDescription = "List AWS Organizations tracked by PerfectScale for Commitments (PS4C)."
	s.Description = "List AWS Organizations tracked by PerfectScale for Commitments (PS4C)."

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "A `page_token` expires. An invalid or expired one fails the read; read again without `page_token` to start over.")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *ps4cAwsOrganizationsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data ps4cAwsOrganizationsDataSourceModel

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
		data.Items = types.ListUnknown(datasource_ps4c_aws_organizations.ItemsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	params := &models.ListAwsOrganizationsParams{}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(int(data.MaxResults.ValueInt64()))
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountTotal,
		func(pageToken *string) ([]models.AwsOrganization, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListAwsOrganizationsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError("Error Reading PS4C AWS Organizations", fmt.Sprintf("Unable to read PS4C AWS organizations: %v", err))
				return nil, nil, nil, false
			}
			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError("Error Reading PS4C AWS Organizations", fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)))
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			return result.Items, nullableToPointer(result.PageToken), nullableToPointer(result.RowCount), true
		},
	)
	if !ok {
		return
	}
	allOrgs := res.items
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	itemsList, itemsDiags := mapAwsOrganizationsToItemsList(ctx, allOrgs)
	resp.Diagnostics.Append(itemsDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = itemsList

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
