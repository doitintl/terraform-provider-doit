package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_support_request"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func mapSupportRequestSummary(ctx context.Context, api *models.TicketListItem, state *datasource_support_request.SupportRequestModel) diag.Diagnostics {
	state.Id = types.Int64PointerValue(api.Id)
	state.CreateTime = types.Int64PointerValue(api.CreateTime)
	state.IsPublic = types.BoolPointerValue(api.IsPublic)
	state.Platform = mapEnumPointerValue(api.Platform)
	state.Product = types.StringPointerValue(api.Product)
	state.Requester = types.StringPointerValue(api.Requester)
	state.Severity = mapEnumPointerValue(api.Severity)
	state.Status = types.StringPointerValue(api.Status)
	state.Subject = types.StringPointerValue(api.Subject)
	state.UpdateTime = types.Int64PointerValue(api.UpdateTime)
	state.UrlUi = types.StringPointerValue(api.UrlUI)
	tags, diags := mapStringList(ctx, api.Tags)
	state.Tags = tags
	return diags
}

func supportRequestItemTerraformValue(ctx context.Context, item *models.TicketListItem, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model datasource_support_request.SupportRequestModel
	diags := mapSupportRequestSummary(ctx, item, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValueWithout(ctx, model, attrTypes, "description", "platform_info", "ticket_id")
	diags.Append(d...)
	return tv, diags
}
