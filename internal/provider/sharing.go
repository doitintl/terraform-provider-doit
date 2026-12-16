package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_sharing"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func sharingAttrTypes(ctx context.Context) map[string]attr.Type {
	return schemaAttrTypes(resource_sharing.SharingResourceSchema(ctx).Attributes)
}

func sharingTerraformValue(ctx context.Context, api *models.ResourcePermissionsResponse, attrTypes map[string]attr.Type, resourceType, resourceID types.String) (tftypes.Value, diag.Diagnostics) {
	var model sharingResourceModel
	// The API does not echo the requested resource path.
	model.ResourceType, model.ResourceId = resourceType, resourceID
	diags := mapSharingToModel(ctx, api, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model.SharingModel, attrTypes)
	diags.Append(d...)
	return tv, diags
}
