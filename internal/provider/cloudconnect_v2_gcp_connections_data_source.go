package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_gcp_connections"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*cloudconnectV2GcpConnectionsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*cloudconnectV2GcpConnectionsDataSource)(nil)
)

// NewCloudconnectV2GcpConnectionsDataSource creates the Cloud Connect v2
// Google Cloud connections list data source.
func NewCloudconnectV2GcpConnectionsDataSource() datasource.DataSource {
	return &cloudconnectV2GcpConnectionsDataSource{}
}

type (
	cloudconnectV2GcpConnectionsDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	cloudconnectV2GcpConnectionsDataSourceModel struct {
		datasource_cloudconnect_v2_gcp_connections.CloudconnectV2GcpConnectionsModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

// problemIssueFilterRequiresKind is the issue of a 400 validation_failed for a
// filter with organizationId, projectId or datasetId but without scopeKind.
const problemIssueFilterRequiresKind = "filter_requires_kind"

func (d *cloudconnectV2GcpConnectionsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_gcp_connections"
}

func (d *cloudconnectV2GcpConnectionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *cloudconnectV2GcpConnectionsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_cloudconnect_v2_gcp_connections.CloudconnectV2GcpConnectionsDataSourceSchema(ctx)

	s.Description = "Lists the Google Cloud connections of DoiT Cloud Connect (onboarding API v2), ordered by id. " +
		"Without max_results every page is fetched; with it, a single page is returned together with the page_token of the next one."
	s.MarkdownDescription = "Lists the Google Cloud connections of DoiT Cloud Connect (onboarding API v2), ordered by `id`.\n\n" +
		"Without `max_results` every page is fetched; with it, a single page is returned together with the `page_token` of the next one."

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, cloudconnectV2PageTokenNote)...)
	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"filter": cloudconnectV2FilterDescription(
			"The keys are `scopeKind` (`gcp_organization`, `gcp_project` or `gcp_dataset`), `organizationId`, `projectId`, `datasetId` "+
				"and `featureIds` (connections whose `feature_ids` contain the feature). "+
				"`organizationId`, `projectId` and `datasetId` need `scopeKind` in the same filter. "+
				"A domain-scoped project ID such as `example.com:my-project` is written `example.com%3Amy-project`.",
			"scopeKind:gcp_project|projectId:my-project|featureIds:core"),
		"items": "The connections, with the same attributes as `doit_cloudconnect_v2_gcp_connection`.",
	})
	if items, ok := s.Attributes["items"].(schema.ListNestedAttribute); ok {
		setCloudconnectV2GcpConnectionDataSourceDescriptions(items.NestedObject.Attributes, cloudconnectV2GcpConnectionDataSourceDescriptions)
		s.Attributes["items"] = items
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *cloudconnectV2GcpConnectionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data cloudconnectV2GcpConnectionsDataSourceModel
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
		data.Items = types.ListUnknown(datasource_cloudconnect_v2_gcp_connections.ItemsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		// page_token is a result in every mode: a read replaces it with the
		// next page's token, or null. The inputs stay as configured.
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	params := &modelsv2.ListGcpCloudConnectConnectionsParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.PageToken.IsNull() {
		params.PageToken = new(data.PageToken.ValueString())
	}

	var items []modelsv2.GcpCloudConnectConnection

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

	itemList, mapDiags := mapCloudconnectV2GcpConnectionsToItems(ctx, items)
	resp.Diagnostics.Append(mapDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = itemList
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listPage fetches one page and validates the response.
func (d *cloudconnectV2GcpConnectionsDataSource) listPage(ctx context.Context, params *modelsv2.ListGcpCloudConnectConnectionsParams, diags *diag.Diagnostics) (*modelsv2.GcpCloudConnectConnectionListResponse, bool) {
	apiResp, err := d.client.ListGcpCloudConnectConnectionsWithResponse(ctx, params)
	if err != nil {
		diags.AddError("Error Reading Cloud Connect GCP Connections",
			apiErrorDetail("Could not list Google Cloud connections", err)+cloudconnectV2GcpConnectionsListHint(err))
		return nil, false
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		diags.AddError("Error Reading Cloud Connect GCP Connections",
			fmt.Sprintf("Could not list Google Cloud connections, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)))
		return nil, false
	}
	return apiResp.JSON200, true
}

// cloudconnectV2GcpConnectionsListHint explains the refusals of a list request
// that the configuration can cause.
func cloudconnectV2GcpConnectionsListHint(err error) string {
	problem, ok := problemFromError(err)
	if !ok {
		return ""
	}
	switch problem.Code {
	case problemCodeFilterKeyNotSupported:
		return "\nThe filter keys are scopeKind, organizationId, projectId, datasetId and featureIds."
	case problemCodePaginationTokenInvalid, problemCodePaginationTokenExpired:
		return "\nThe page_token may be invalid or expired."
	}
	for _, detail := range problem.Details {
		if detail.Issue == problemIssueFilterRequiresKind {
			return "\norganizationId, projectId and datasetId need scopeKind in the same filter, " +
				"for example scopeKind:gcp_project|projectId:my-project."
		}
	}
	return ""
}

// mapCloudconnectV2GcpConnectionsToItems maps each connection with the
// resource's mapper and converts it into the list's item type. No connections
// give an empty list, not null.
func mapCloudconnectV2GcpConnectionsToItems(ctx context.Context, apiItems []modelsv2.GcpCloudConnectConnection) (types.List, diag.Diagnostics) {
	return convertGeneratedList(ctx, apiItems, datasource_cloudconnect_v2_gcp_connections.ItemsValue{}.Type(ctx), cloudconnectV2GcpConnectionAttrTypes(ctx), cloudconnectV2GcpConnectionTerraformValue)
}
