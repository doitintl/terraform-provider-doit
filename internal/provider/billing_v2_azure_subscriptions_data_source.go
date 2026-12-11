package provider

import (
	"context"
	"fmt"
	"maps"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_azure_subscriptions"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*billingV2AzureSubscriptionsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*billingV2AzureSubscriptionsDataSource)(nil)
)

// NewBillingV2AzureSubscriptionsDataSource creates the Azure billing
// subscriptions list data source.
func NewBillingV2AzureSubscriptionsDataSource() datasource.DataSource {
	return &billingV2AzureSubscriptionsDataSource{}
}

type (
	billingV2AzureSubscriptionsDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	billingV2AzureSubscriptionsDataSourceModel struct {
		datasource_billing_v2_azure_subscriptions.BillingV2AzureSubscriptionsModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *billingV2AzureSubscriptionsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_azure_subscriptions"
}

func (d *billingV2AzureSubscriptionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *billingV2AzureSubscriptionsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_billing_v2_azure_subscriptions.BillingV2AzureSubscriptionsDataSourceSchema(ctx)

	s.Description = "Lists the Microsoft Azure subscriptions with an Azure billing connection (onboarding API v2), ordered by subscription ID. " +
		"Without max_results every page is fetched; with it, a single page is returned together with the page_token of the next one."
	s.MarkdownDescription = "Lists the Microsoft Azure subscriptions with an Azure billing connection (onboarding API v2), ordered by subscription ID.\n\n" +
		"Without `max_results` every page is fetched; with it, a single page is returned together with the `page_token` of the next one. " +
		"It lists connections made with `doit_billing_v2_azure_subscription` as well as in the DoiT console."

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "")...)
	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"items": "The connections, with the same attributes as `doit_billing_v2_azure_subscription`.",
	})
	if items, ok := s.Attributes["items"].(schema.ListNestedAttribute); ok {
		descriptions := map[string]string{
			"id": "ID of the connection: the Azure subscription ID in lower case, the `id` of `doit_billing_v2_azure_subscription`.",
		}
		maps.Copy(descriptions, billingV2AzureSubscriptionDataSourceDescriptions)
		setDataSourceAttributeDescriptions(items.NestedObject.Attributes, descriptions)
		s.Attributes["items"] = items
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *billingV2AzureSubscriptionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data billingV2AzureSubscriptionsDataSourceModel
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
		data.Items = types.ListUnknown(datasource_billing_v2_azure_subscriptions.ItemsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		// page_token is a result in every mode: a read replaces it with the
		// next page's token, or null. The inputs stay as configured.
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	params := &modelsv2.ListAzureBillingSubscriptionsParams{}
	if !data.PageToken.IsNull() {
		params.PageToken = new(data.PageToken.ValueString())
	}

	var items []modelsv2.AzureBillingSubscription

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
		// rowCount is the total across all pages, the same on every page
		// (doiteng/omni services/cloud-onboarding/internal/transport/azure_billing.go,
		// checked 2026-12-11), so it is taken from the first page even when a
		// page_token starts the read after the first connection. Without a
		// count from the API, the number of connections fetched over all pages
		// stands in for it.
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

	itemList, mapDiags := mapBillingV2AzureSubscriptionsToItems(ctx, items)
	resp.Diagnostics.Append(mapDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = itemList
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listPage fetches one page and validates the response. A page_token that
// cannot be decoded gets 400 pagination_token_invalid (checked 2026-12-11).
func (d *billingV2AzureSubscriptionsDataSource) listPage(ctx context.Context, params *modelsv2.ListAzureBillingSubscriptionsParams, diags *diag.Diagnostics) (*modelsv2.AzureBillingSubscriptionListResponse, bool) {
	apiResp, err := d.client.ListAzureBillingSubscriptionsWithResponse(ctx, params)
	if err != nil {
		detail := apiErrorDetail("Could not list the Azure billing connections", err)
		if problem, ok := problemFromError(err); ok {
			switch problem.Code {
			case problemCodePaginationTokenInvalid, problemCodePaginationTokenExpired:
				detail += "\nThe page_token may be invalid or expired."
			}
		}
		diags.AddError("Error Reading Azure Billing Subscriptions", detail+billingV2AzureEntitlementHint(err))
		return nil, false
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		diags.AddError("Error Reading Azure Billing Subscriptions",
			fmt.Sprintf("Could not list the Azure billing connections, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)))
		return nil, false
	}
	return apiResp.JSON200, true
}

// mapBillingV2AzureSubscriptionsToItems maps each connection with the
// resource's mapper and converts it into the list's item type. No connections
// give an empty list, not null.
func mapBillingV2AzureSubscriptionsToItems(ctx context.Context, apiItems []modelsv2.AzureBillingSubscription) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	itemType := datasource_billing_v2_azure_subscriptions.ItemsValue{}.Type(ctx)

	values := make([]attr.Value, 0, len(apiItems))
	for i := range apiItems {
		tv, d := billingV2AzureSubscriptionTerraformValue(ctx, &apiItems[i])
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(itemType), diags
		}
		item, d := convertGeneratedValue[datasource_billing_v2_azure_subscriptions.ItemsValue](ctx, tv, itemType)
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
