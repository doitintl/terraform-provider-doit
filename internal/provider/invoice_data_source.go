package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_invoice"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*invoiceDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*invoiceDataSource)(nil)

func NewInvoiceDataSource() datasource.DataSource {
	return &invoiceDataSource{}
}

type invoiceDataSource struct {
	client *models.ClientWithResponses
}

type invoiceDataSourceModel struct {
	datasource_invoice.InvoiceModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (ds *invoiceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_invoice"
}

func (ds *invoiceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	ds.client = clients.v1
}

func (ds *invoiceDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_invoice.InvoiceDataSourceSchema(ctx)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (ds *invoiceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state invoiceDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, diags := state.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	// If ID is unknown (depends on a resource not yet created), set all computed
	// attributes to unknown so consumers don't treat null as a real value during planning.
	if state.Id.IsUnknown() {
		state.BalanceAmount = types.Float64Unknown()
		state.Currency = types.StringUnknown()
		state.DueDate = types.Int64Unknown()
		state.InvoiceDate = types.Int64Unknown()
		state.LineItems = types.ListUnknown(datasource_invoice.LineItemsValue{}.Type(ctx))
		state.Platform = types.StringUnknown()
		state.Status = types.StringUnknown()
		state.TotalAmount = types.Float64Unknown()
		state.Url = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}

	id := state.Id.ValueString()
	invoiceResp, err := ds.client.GetInvoiceWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading invoice", err.Error())
		return
	}
	if invoiceResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Invoice not found", fmt.Sprintf("Invoice with ID %s not found", id))
		return
	}
	if invoiceResp.StatusCode() != 200 || invoiceResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error reading invoice",
			fmt.Sprintf("Unexpected status: %d, body: %s", invoiceResp.StatusCode(), string(invoiceResp.Body)),
		)
		return
	}

	invoice := invoiceResp.JSON200
	mapInvoiceSummary(&models.InvoiceListItem{
		BalanceAmount: invoice.BalanceAmount,
		Currency:      invoice.Currency,
		DueDate:       invoice.DueDate,
		Id:            invoice.Id,
		InvoiceDate:   invoice.InvoiceDate,
		Platform:      invoice.Platform,
		Status:        (*models.InvoiceListItemStatus)(invoice.Status),
		TotalAmount:   invoice.TotalAmount,
		Url:           invoice.Url,
	}, &state.InvoiceModel)
	lines := sliceFromPointer(invoice.LineItems)
	elem := datasource_invoice.LineItemsValue{}
	list, d := buildObjectList(elem.Type(ctx), elem.AttributeTypes(ctx), len(lines), func(i int) (map[string]attr.Value, diag.Diagnostics) {
		li := lines[i]
		return map[string]attr.Value{
			"currency":    types.StringPointerValue(li.Currency),
			"description": types.StringPointerValue(li.Description),
			"details":     types.StringPointerValue(li.Details),
			"price":       float64DecimalPointer(li.Price),
			"qty":         float64DecimalPointer(li.Qty),
			"type":        types.StringPointerValue(li.Type),
		}, nil
	}, datasource_invoice.NewLineItemsValue)
	resp.Diagnostics.Append(d...)
	state.LineItems = list

	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
