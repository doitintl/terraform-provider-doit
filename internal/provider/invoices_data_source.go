package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_invoices"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*invoicesDataSource)(nil)

func NewInvoicesDataSource() datasource.DataSource {
	return &invoicesDataSource{}
}

type invoicesDataSource struct {
	client *models.ClientWithResponses
}

type invoicesDataSourceModel struct {
	datasource_invoices.InvoicesModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *invoicesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_invoices"
}

func (d *invoicesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_invoices.InvoicesDataSourceSchema(ctx)

	resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountPage, "")...)
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *invoicesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *invoicesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data invoicesDataSourceModel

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
		data.Invoices = types.ListUnknown(datasource_invoices.InvoicesValue{}.Type(ctx))
		data.RowCount = types.Int64Unknown()
		data.PageToken = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}
	// Build query parameters
	params := &models.ListInvoicesParams{}
	if !data.Filter.IsNull() {
		params.Filter = new(data.Filter.ValueString())
	}
	if !data.MinCreationTime.IsNull() {
		params.MinCreationTime = new(data.MinCreationTime.ValueInt64())
	}
	if !data.MaxCreationTime.IsNull() {
		params.MaxCreationTime = new(data.MaxCreationTime.ValueInt64())
	}

	if !data.MaxResults.IsNull() {
		params.MaxResults = new(data.MaxResults.ValueInt64())
	}

	res, ok := paginateList(
		data.MaxResults, data.PageToken, listRowCountPage,
		func(pageToken *string) ([]models.InvoiceListItem, *string, *int64, bool) {
			params.PageToken = pageToken
			apiResp, err := d.client.ListInvoicesWithResponse(ctx, params)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error Reading Invoices",
					fmt.Sprintf("Unable to read invoices: %v", err),
				)
				return nil, nil, nil, false
			}

			if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
				resp.Diagnostics.AddError(
					"Error Reading Invoices",
					fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
				)
				return nil, nil, nil, false
			}

			result := apiResp.JSON200
			var items []models.InvoiceListItem
			if result.Invoices != nil {
				items = *result.Invoices
			}
			return items, result.PageToken, result.RowCount, true
		},
	)
	if !ok {
		return
	}
	allInvoices := res.items
	data.RowCount = res.rowCount
	data.PageToken = res.pageToken
	data.MaxResults = res.maxResults

	// Map invoices list
	if len(allInvoices) > 0 {
		invoiceVals := make([]datasource_invoices.InvoicesValue, 0, len(allInvoices))
		for _, inv := range allInvoices {
			// Handle optional Currency enum
			var currencyVal types.String
			if inv.Currency != nil {
				currencyVal = types.StringValue(string(*inv.Currency))
			} else {
				currencyVal = types.StringNull()
			}

			// Handle optional Platform enum
			var platformVal types.String
			if inv.Platform != nil {
				platformVal = types.StringValue(string(*inv.Platform))
			} else {
				platformVal = types.StringNull()
			}

			// Handle optional Status enum
			var statusVal types.String
			if inv.Status != nil {
				statusVal = types.StringValue(string(*inv.Status))
			} else {
				statusVal = types.StringNull()
			}

			invVal, diags := datasource_invoices.NewInvoicesValue(
				datasource_invoices.InvoicesValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"id":             types.StringPointerValue(inv.Id),
					"balance_amount": float64DecimalPointer(inv.BalanceAmount),
					"total_amount":   float64DecimalPointer(inv.TotalAmount),
					"currency":       currencyVal,
					"due_date":       types.Int64PointerValue(inv.DueDate),
					"invoice_date":   types.Int64PointerValue(inv.InvoiceDate),
					"platform":       platformVal,
					"status":         statusVal,
					"url":            types.StringPointerValue(inv.Url),
				},
			)
			resp.Diagnostics.Append(diags...)
			invoiceVals = append(invoiceVals, invVal)
		}

		invoiceList, diags := types.ListValueFrom(ctx, datasource_invoices.InvoicesValue{}.Type(ctx), invoiceVals)
		resp.Diagnostics.Append(diags...)
		data.Invoices = invoiceList
	} else {
		emptyList, diags := types.ListValueFrom(ctx, datasource_invoices.InvoicesValue{}.Type(ctx), []datasource_invoices.InvoicesValue{})
		resp.Diagnostics.Append(diags...)
		data.Invoices = emptyList
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
