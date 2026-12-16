package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloud_incident"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func mapCloudIncidentSummary(api *models.CloudIncidentListItem, state *datasource_cloud_incident.CloudIncidentModel) {
	state.Id = types.StringPointerValue(api.Id)
	state.CreateTime = types.Int64PointerValue(api.CreateTime)
	state.Product = types.StringPointerValue(api.Product)
	state.Title = types.StringPointerValue(api.Title)
	state.Platform = mapEnumPointerValue(api.Platform)
	state.Status = mapEnumPointerValue(api.Status)
}

func cloudIncidentItemTerraformValue(ctx context.Context, item *models.CloudIncidentListItem, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model datasource_cloud_incident.CloudIncidentModel
	mapCloudIncidentSummary(item, &model)
	return generatedModelTerraformValueWithout(ctx, model, attrTypes, "description", "summary", "symptoms", "workaround")
}
