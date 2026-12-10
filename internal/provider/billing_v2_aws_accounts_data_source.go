package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_aws_accounts"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*billingV2AwsAccountsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*billingV2AwsAccountsDataSource)(nil)
)

// NewBillingV2AwsAccountsDataSource creates the AWS billing accounts list
// data source.
func NewBillingV2AwsAccountsDataSource() datasource.DataSource {
	return &billingV2AwsAccountsDataSource{}
}

type (
	billingV2AwsAccountsDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	billingV2AwsAccountsDataSourceModel struct {
		datasource_billing_v2_aws_accounts.BillingV2AwsAccountsModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *billingV2AwsAccountsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_aws_accounts"
}

func (d *billingV2AwsAccountsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *billingV2AwsAccountsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_billing_v2_aws_accounts.BillingV2AwsAccountsDataSourceSchema(ctx)

	s.Description = "Lists the AWS management (payer) accounts with an AWS billing onboarding (onboarding API v2), " +
		"those still onboarding and those with billing active, ordered by account ID. " +
		"Without max_results every page is fetched; with it, a single page is returned together with the page_token of the next one."
	s.MarkdownDescription = "Lists the AWS management (payer) accounts with an AWS billing onboarding (onboarding API v2), " +
		"those still onboarding and those with billing active, ordered by account ID.\n\n" +
		"Without `max_results` every page is fetched; with it, a single page is returned together with the `page_token` of the next one. " +
		"It lists accounts onboarded with `doit_billing_v2_aws_account` as well as with the CloudFormation stack or in the DoiT console."

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "")...)
	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"items": "The accounts, with the same attributes as `doit_billing_v2_aws_account`.",
	})
	if items, ok := s.Attributes["items"].(schema.ListNestedAttribute); ok {
		setBillingV2AwsAccountDataSourceDescriptions(items.NestedObject.Attributes, billingV2AwsAccountDataSourceDescriptions)
		s.Attributes["items"] = items
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *billingV2AwsAccountsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data billingV2AwsAccountsDataSourceModel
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
		data.Items = types.ListUnknown(datasource_billing_v2_aws_accounts.ItemsValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		// page_token is a result in every mode: a read replaces it with the
		// next page's token, or null. The inputs stay as configured.
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	params := &modelsv2.ListAwsBillingAccountsParams{}
	if !data.PageToken.IsNull() {
		params.PageToken = new(data.PageToken.ValueString())
	}

	var items []modelsv2.AwsBillingAccount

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
		// (checked 2026-12-10), so it is taken from the first page even when a
		// page_token starts the read after the first account. Without a count
		// from the API, the number of accounts fetched over all pages stands
		// in for it.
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

	itemList, mapDiags := mapBillingV2AwsAccountsToItems(ctx, items)
	resp.Diagnostics.Append(mapDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Items = itemList
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listPage fetches one page and validates the response.
func (d *billingV2AwsAccountsDataSource) listPage(ctx context.Context, params *modelsv2.ListAwsBillingAccountsParams, diags *diag.Diagnostics) (*modelsv2.AwsBillingAccountListResponse, bool) {
	apiResp, err := d.client.ListAwsBillingAccountsWithResponse(ctx, params)
	if err != nil {
		detail := apiErrorDetail("Could not list the AWS billing accounts", err)
		if problem, ok := problemFromError(err); ok {
			switch problem.Code {
			case problemCodePaginationTokenInvalid, problemCodePaginationTokenExpired:
				detail += "\nThe page_token may be invalid or expired."
			}
		}
		diags.AddError("Error Reading AWS Billing Accounts", detail+billingV2AwsCustomerTypeHint(err))
		return nil, false
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		diags.AddError("Error Reading AWS Billing Accounts",
			fmt.Sprintf("Could not list the AWS billing accounts, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)))
		return nil, false
	}
	return apiResp.JSON200, true
}

// mapBillingV2AwsAccountsToItems maps each account with the resource's mapper
// and converts it into the list's item type. No accounts give an empty list,
// not null.
func mapBillingV2AwsAccountsToItems(ctx context.Context, apiItems []modelsv2.AwsBillingAccount) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	itemType := datasource_billing_v2_aws_accounts.ItemsValue{}.Type(ctx)

	values := make([]attr.Value, 0, len(apiItems))
	for i := range apiItems {
		tv, d := billingV2AwsAccountTerraformValue(ctx, &apiItems[i])
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(itemType), diags
		}
		item, d := convertGeneratedValue[datasource_billing_v2_aws_accounts.ItemsValue](ctx, tv, itemType)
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
