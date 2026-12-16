// Package provider implements the DoiT Terraform provider.
package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_label"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// populateState fetches the label from the API and populates the Terraform state.
// On 404, state.Id is set to null to signal Terraform to remove the resource from state.
func (r *labelResource) populateState(ctx context.Context, state *labelResourceModel) diag.Diagnostics {
	labelResp, err := r.client.GetLabelWithResponse(ctx, state.Id.ValueString())
	if err != nil {
		return diag.Diagnostics{
			diag.NewErrorDiagnostic("Error Reading Label", "Could not read label ID "+state.Id.ValueString()+": "+err.Error()),
		}
	}

	if labelResp.StatusCode() == 404 {
		state.Id = types.StringNull()
		return nil
	}

	if labelResp.StatusCode() != 200 {
		return diag.Diagnostics{
			diag.NewErrorDiagnostic("Error Reading Label", fmt.Sprintf("Unexpected status code %d for label ID %s: %s", labelResp.StatusCode(), state.Id.ValueString(), string(labelResp.Body))),
		}
	}

	if labelResp.JSON200 == nil {
		return diag.Diagnostics{
			diag.NewErrorDiagnostic("Error Reading Label", "Received empty response body for label ID "+state.Id.ValueString()),
		}
	}

	mapLabelToModel(labelResp.JSON200, state)
	return nil
}

// mapLabelToModel maps the API response to the Terraform model.
func mapLabelToModel(resp *models.LabelListItem, state *labelResourceModel) {
	mapLabelToModelWithTime(resp, state, func(t *time.Time) types.String {
		if t == nil {
			return types.StringNull()
		}
		return types.StringValue(t.Format(time.RFC3339Nano))
	})
}

func mapLabelToModelWithTime(resp *models.LabelListItem, state *labelResourceModel, formatTime func(*time.Time) types.String) {
	state.Id = types.StringValue(resp.Id)
	state.Name = types.StringValue(resp.Name)
	state.Color = types.StringValue(string(resp.Color))

	if resp.Type != nil {
		state.Type = types.StringValue(string(*resp.Type))
	} else {
		state.Type = types.StringNull()
	}

	state.CreateTime = formatTime(resp.CreateTime)
	state.UpdateTime = formatTime(resp.UpdateTime)
}

// Both label data sources use whole seconds. Only the singular read converts to UTC.
func labelTimeUTC(t *time.Time) types.String {
	if t == nil {
		return types.StringNull()
	}
	return types.StringValue(t.UTC().Format(time.RFC3339)) //nolint:forbidigo // preserve whole seconds
}

func labelItemTerraformValue(ctx context.Context, api *models.LabelListItem, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	return labelTerraformValue(ctx, api, attrTypes, apiTimeWholeSeconds)
}

// overlayLabelComputedFields uses the two-phase overlay pattern to reconcile
// the Terraform plan with the API response after Create/Update.
//
// Label has no Optional+Computed fields — all non-Required fields are
// Computed-only — so the overlay simply sets Computed fields from the
// resolved model while preserving the plan's Required fields.
func overlayLabelComputedFields(apiResp *models.LabelListItem, plan *labelResourceModel) {
	// Phase 1: Build fully-resolved state from API response.
	resolved := *plan
	mapLabelToModel(apiResp, &resolved)

	// Phase 2: Overlay Computed-only fields.
	plan.Id = resolved.Id
	plan.Type = resolved.Type
	plan.CreateTime = resolved.CreateTime
	plan.UpdateTime = resolved.UpdateTime

	// Name, Color: Required — never touch.
}

// toCreateRequest converts the TF model to a CreateLabelRequest.
func (plan *labelResourceModel) toCreateRequest() models.CreateLabelRequest {
	return models.CreateLabelRequest{
		Color: models.CreateLabelRequestColor(plan.Color.ValueString()),
		Name:  plan.Name.ValueString(),
	}
}

// toUpdateRequest converts the TF model to an UpdateLabelRequest.
func (plan *labelResourceModel) toUpdateRequest() models.UpdateLabelRequest {
	return models.UpdateLabelRequest{
		Color: valueToNullable(models.UpdateLabelRequestColor(plan.Color.ValueString())),
		Name:  valueToNullable(plan.Name.ValueString()),
	}
}

func labelAttrTypes(ctx context.Context) map[string]attr.Type {
	return schemaAttrTypes(resource_label.LabelResourceSchema(ctx).Attributes)
}

func labelTerraformValue(ctx context.Context, api *models.LabelListItem, attrTypes map[string]attr.Type, formatTime func(*time.Time) types.String) (tftypes.Value, diag.Diagnostics) {
	var model labelResourceModel
	mapLabelToModelWithTime(api, &model, formatTime)
	return generatedModelTerraformValue(ctx, model.LabelModel, attrTypes)
}
