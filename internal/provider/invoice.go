package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_invoice"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func mapInvoiceSummary(api *models.InvoiceListItem, state *datasource_invoice.InvoiceModel) {
	state.Id = types.StringPointerValue(api.Id)
	state.BalanceAmount = float64DecimalPointer(api.BalanceAmount)
	state.TotalAmount = float64DecimalPointer(api.TotalAmount)
	state.DueDate = types.Int64PointerValue(api.DueDate)
	state.InvoiceDate = types.Int64PointerValue(api.InvoiceDate)
	state.Url = types.StringPointerValue(api.Url)
	state.Currency = mapEnumPointerValue(api.Currency)
	state.Platform = mapEnumPointerValue(api.Platform)
	state.Status = mapEnumPointerValue(api.Status)
}

func invoiceItemTerraformValue(ctx context.Context, item *models.InvoiceListItem, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model datasource_invoice.InvoiceModel
	mapInvoiceSummary(item, &model)
	model.LineItems = types.ListNull(datasource_invoice.LineItemsValue{}.Type(ctx))
	return generatedModelTerraformValueWithout(ctx, model, attrTypes, "line_items")
}
