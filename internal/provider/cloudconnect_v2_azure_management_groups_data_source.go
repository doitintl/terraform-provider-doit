package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_management_groups"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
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

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "")...)
	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"filter": "Returns only the connections that match. The keys are `tenantId` (the Microsoft Entra tenant ID), " +
			"`managementGroupId` (both compared ignoring case) and `featureIds` (connections whose `feature_ids` contain the feature). " +
			"Write `key:value`; separate values of one key with `,` (any of them matches) and keys with `|` (all must match), " +
			"for example `tenantId:11111111-1111-4111-8111-111111111111|featureIds:advisor,composer`. Other keys are rejected.",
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
	if !data.PageToken.IsNull() {
		params.PageToken = new(data.PageToken.ValueString())
	}

	var items []modelsv2.AzureCloudConnectManagementGroup

	// Smart pagination: honor a user-provided max_results with a single page,
	// otherwise fetch every page.
	if !data.MaxResults.IsNull() {
		params.MaxResults = new(int(data.MaxResults.ValueInt64()))

		page, ok := d.listPage(ctx, params, &resp.Diagnostics)
		if !ok {
			return
		}
		items = page.Items
		data.PageToken = types.StringPointerValue(page.PageToken)
		data.RowCount = listRowCount(nullableToPointer(page.RowCount), len(items))
	} else {
		// row_count is the API's total across all pages, so it is taken from the
		// first page even when a page_token starts the read after the first item.
		// Without a count from the API, the number of items fetched over all
		// pages stands in for it.
		var apiRowCount *int64
		for first := true; ; first = false {
			page, ok := d.listPage(ctx, params, &resp.Diagnostics)
			if !ok {
				return
			}
			if first {
				apiRowCount = nullableToPointer(page.RowCount)
			}
			items = append(items, page.Items...)
			if page.PageToken == nil || *page.PageToken == "" {
				break
			}
			params.PageToken = page.PageToken
		}
		data.RowCount = listRowCount(apiRowCount, len(items))
		data.PageToken = types.StringNull()
		data.MaxResults = types.Int64Null()
	}

	itemList, mapDiags := mapCloudconnectV2AzureManagementGroupsToItems(ctx, items)
	resp.Diagnostics.Append(mapDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = itemList
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listPage fetches one page and validates the response.
func (d *cloudconnectV2AzureManagementGroupsDataSource) listPage(ctx context.Context, params *modelsv2.ListAzureCloudConnectManagementGroupsParams, diags *diag.Diagnostics) (*modelsv2.AzureCloudConnectManagementGroupListResponse, bool) {
	apiResp, err := d.client.ListAzureCloudConnectManagementGroupsWithResponse(ctx, params)
	if err != nil {
		detail := apiErrorDetail("Could not list Azure management group connections", err)
		if problem, ok := problemFromError(err); ok {
			switch problem.Code {
			case problemCodeFilterKeyNotSupported:
				detail += "\nThe filter keys are tenantId, managementGroupId and featureIds."
			case problemCodePaginationTokenInvalid, problemCodePaginationTokenExpired:
				detail += "\nThe page_token may be invalid or expired."
			}
		}
		diags.AddError("Error Reading Cloud Connect Azure Management Groups", detail)
		return nil, false
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		diags.AddError("Error Reading Cloud Connect Azure Management Groups",
			fmt.Sprintf("Could not list Azure management group connections, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)))
		return nil, false
	}
	return apiResp.JSON200, true
}

// mapCloudconnectV2AzureManagementGroupsToItems maps each connection with the
// resource's mapper and converts it into the list's item type. No connections
// give an empty list, not null.
func mapCloudconnectV2AzureManagementGroupsToItems(ctx context.Context, apiItems []modelsv2.AzureCloudConnectManagementGroup) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	itemType := datasource_cloudconnect_v2_azure_management_groups.ItemsValue{}.Type(ctx)
	attrTypes := cloudconnectV2AzureManagementGroupAttrTypes(ctx)

	values := make([]attr.Value, 0, len(apiItems))
	for i := range apiItems {
		tv, d := cloudconnectV2AzureManagementGroupTerraformValue(ctx, &apiItems[i], attrTypes)
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(itemType), diags
		}
		item, d := convertGeneratedValue[datasource_cloudconnect_v2_azure_management_groups.ItemsValue](ctx, tv, itemType)
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(itemType), diags
		}
		values = append(values, item)
	}
	list, d := types.ListValue(itemType, values)
	diags.Append(d...)
	return list, diags
}
