package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_management_groups"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*cloudconnectV2AzureManagementGroupsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*cloudconnectV2AzureManagementGroupsDataSource)(nil)
)

// NewCloudconnectV2AzureManagementGroupsDataSource creates the Cloud Connect
// v2 Azure management groups list data source.
func NewCloudconnectV2AzureManagementGroupsDataSource() datasource.DataSource {
	return &cloudconnectV2AzureManagementGroupsDataSource{}
}

type (
	cloudconnectV2AzureManagementGroupsDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	cloudconnectV2AzureManagementGroupsDataSourceModel struct {
		datasource_cloudconnect_v2_azure_management_groups.CloudconnectV2AzureManagementGroupsModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *cloudconnectV2AzureManagementGroupsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_azure_management_groups"
}

func (d *cloudconnectV2AzureManagementGroupsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *cloudconnectV2AzureManagementGroupsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_cloudconnect_v2_azure_management_groups.CloudconnectV2AzureManagementGroupsDataSourceSchema(ctx)

	s.Description = "Lists the Azure management group connections of DoiT Cloud Connect (onboarding API v2), ordered by id. " +
		"Without max_results every page is fetched; with it, a single page is returned together with the page_token of the next one."
	s.MarkdownDescription = "Lists the Azure management group connections of DoiT Cloud Connect (onboarding API v2), ordered by `id`.\n\n" +
		"Without `max_results` every page is fetched; with it, a single page is returned together with the `page_token` of the next one."

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, cloudconnectV2PageTokenNote)...)
	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"filter": cloudconnectV2FilterDescription(
			"The keys are `tenantId` (the Microsoft Entra tenant ID), `managementGroupId` (both compared ignoring case) and "+
				"`featureIds` (connections whose `feature_ids` contain the feature).",
			"tenantId:11111111-1111-4111-8111-111111111111|featureIds:advisor,composer"),
		"items": "The connections, with the same attributes as `doit_cloudconnect_v2_azure_management_group`.",
	})
	if items, ok := s.Attributes["items"].(schema.ListNestedAttribute); ok {
		setDataSourceAttributeDescriptions(items.NestedObject.Attributes, cloudconnectV2AzureManagementGroupDataSourceDescriptions)
		s.Attributes["items"] = items
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *cloudconnectV2AzureManagementGroupsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data cloudconnectV2AzureManagementGroupsDataSourceModel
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
		data.Items = types.ListUnknown(datasource_cloudconnect_v2_azure_management_groups.ItemsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		// page_token is a result in every mode: a read replaces it with the
		// next page's token, or null. The inputs stay as configured.
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	params := &modelsv2.ListAzureCloudConnectManagementGroupsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.MaxResults.IsNull() {
		params.MaxResults = new(int(data.MaxResults.ValueInt64()))
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountTotal,
		func(pageToken *string) ([]modelsv2.AzureCloudConnectManagementGroup, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListAzureCloudConnectManagementGroupsWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError("Error Reading Cloud Connect Azure Management Groups",
					apiErrorDetail("Could not list Azure management group connections", err)+cloudconnectV2ListHint(err, "tenantId, managementGroupId and featureIds"))
				return nil, nil, nil, false
			}
			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError("Error Reading Cloud Connect Azure Management Groups",
					fmt.Sprintf("Could not list Azure management group connections, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)))
				return nil, nil, nil, false
			}
			page := apiResp.JSON200
			return page.Items, page.PageToken, nullableToPointer(page.RowCount), true
		},
	)
	if !ok {
		return
	}
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	itemList, mapDiags := mapCloudconnectV2AzureManagementGroupsToItems(ctx, res.items)
	resp.Diagnostics.Append(mapDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = itemList
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapCloudconnectV2AzureManagementGroupsToItems maps each connection with the
// resource's mapper and converts it into the list's item type. No connections
// give an empty list, not null.
func mapCloudconnectV2AzureManagementGroupsToItems(ctx context.Context, apiItems []modelsv2.AzureCloudConnectManagementGroup) (types.List, diag.Diagnostics) {
	return convertGeneratedList(ctx, apiItems, datasource_cloudconnect_v2_azure_management_groups.ItemsValue{}.Type(ctx), cloudconnectV2AzureManagementGroupAttrTypes(ctx), cloudconnectV2AzureManagementGroupTerraformValue)
}
