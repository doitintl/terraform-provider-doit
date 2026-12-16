// Package provider implements the DoiT Terraform provider.
package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_datahub_dataset"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// populateState fetches the dataset from the API and populates the Terraform state.
// On 404, state.Name is set to null to signal Terraform to remove the resource from state.
func (r *datahubDatasetResource) populateState(ctx context.Context, state *datahubDatasetResourceModel) diag.Diagnostics {
	datasetResp, err := r.client.GetDatahubDatasetWithResponse(ctx, state.Name.ValueString())
	if err != nil {
		return diag.Diagnostics{
			diag.NewErrorDiagnostic("Error Reading DataHub Dataset", "Could not read dataset "+state.Name.ValueString()+": "+err.Error()),
		}
	}

	if datasetResp.StatusCode() == 404 {
		state.Name = types.StringNull()
		return nil
	}

	if datasetResp.StatusCode() != 200 {
		return diag.Diagnostics{
			diag.NewErrorDiagnostic("Error Reading DataHub Dataset", fmt.Sprintf("Unexpected status code %d for dataset %s: %s", datasetResp.StatusCode(), state.Name.ValueString(), string(datasetResp.Body))),
		}
	}

	if datasetResp.JSON200 == nil {
		return diag.Diagnostics{
			diag.NewErrorDiagnostic("Error Reading DataHub Dataset", "Received empty response body for dataset "+state.Name.ValueString()),
		}
	}

	return mapDatahubDatasetToModel(ctx, datahubFieldsFromGet(datasetResp.JSON200), state)
}

func datahubFieldsFromGet(d *models.GetDatahubDataset200Response) datahubDatasetFields {
	return datahubDatasetFields{
		Name:             d.Name,
		Description:      d.Description,
		DisplayName:      d.DisplayName,
		LogoName:         d.LogoName,
		AnomalyDetection: d.AnomalyDetection,
		Records:          d.Records,
		UpdatedBy:        d.UpdatedBy,
		LastUpdated:      d.LastUpdated,
		Dimensions: mapPtrSlice(d.Dimensions, func(i models.GetDatahubDataset200ResponseDimensionsItem) datahubDimension {
			return datahubDimension(i)
		}),
		Metrics: mapPtrSlice(d.Metrics, func(i models.GetDatahubDataset200ResponseMetricsItem) datahubMetric {
			return datahubMetric(i)
		}),
	}
}

func datahubDatasetItemTerraformValue(ctx context.Context, d *models.ListDatahubDatasets200ResponseDatasetsItem, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	return datahubDatasetTerraformValue(ctx, datahubDatasetFields{
		Name:             d.Name,
		Description:      d.Description,
		DisplayName:      d.DisplayName,
		LogoName:         d.LogoName,
		AnomalyDetection: d.AnomalyDetection,
		Records:          d.Records,
		UpdatedBy:        d.UpdatedBy,
		LastUpdated:      d.LastUpdated,
		Dimensions: mapPtrSlice(d.Dimensions, func(i models.ListDatahubDatasets200ResponseDatasetsItemDimensionsItem) datahubDimension {
			return datahubDimension(i)
		}),
		Metrics: mapPtrSlice(d.Metrics, func(i models.ListDatahubDatasets200ResponseDatasetsItemMetricsItem) datahubMetric {
			return datahubMetric(i)
		}),
	}, attrTypes)
}

// The generated descriptions say the lists are "absent" when nothing is
// materialized; the provider returns empty lists.
const (
	datahubDimensionsDescription = "Dimensions that DoiT's DataHub metadata pipeline has materialized for this dataset: the keys usable in Cloud Analytics filters, groupings and allocations. " +
		"Empty until the pipeline has materialized any, and a new dataset has none. The list can change without a change to the configuration."
	datahubMetricsDescription = "Metrics that DoiT's DataHub metadata pipeline has materialized for this dataset, with the number of ingested events that reported each. " +
		"Includes the standard billing metrics (`cost`, `usage`, `savings`) and custom metric keys usable as extended metrics in Cloud Analytics reports and custom metrics. " +
		"Empty until the pipeline has materialized any, and a new dataset has none. The list can change without a change to the configuration."
)

// datahubDimension and datahubMetric are the API's dimension and metric entries
// without the per-endpoint type names, so one mapping serves every response. The
// field order matches the generated item types, which makes them convertible.
type (
	datahubDimension struct {
		Key  string
		Type string
	}
	datahubMetric struct {
		Count int64
		Key   string
	}
)

// datahubDatasetFields holds the values of a dataset response. Every endpoint
// returns the same fields under its own Go type, so callers fill this in.
// Dimensions and Metrics are nil when the API omits them: the create response
// never has them and the others leave them out until something is materialized.
type datahubDatasetFields struct {
	Name, Description, DisplayName, LogoName *string
	AnomalyDetection                         *bool
	Records                                  *int64
	UpdatedBy, LastUpdated                   *string
	Dimensions                               []datahubDimension
	Metrics                                  []datahubMetric
}

// datahubValueList builds a list of generated nested values. An empty or nil
// input gives an empty list, never null: these are computed-only lists that
// configurations iterate over.
func datahubValueList[In any, V attr.Value](ctx context.Context, elemType attr.Type, in []In, build func(In) (V, diag.Diagnostics)) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	values := make([]V, 0, len(in))
	for _, item := range in {
		v, d := build(item)
		diags.Append(d...)
		values = append(values, v)
	}
	if diags.HasError() {
		return types.ListNull(elemType), diags
	}
	list, d := types.ListValueFrom(ctx, elemType, values)
	diags.Append(d...)
	return list, diags
}

func resourceDatahubDimensionValue(ctx context.Context) func(datahubDimension) (resource_datahub_dataset.DimensionsValue, diag.Diagnostics) {
	return func(d datahubDimension) (resource_datahub_dataset.DimensionsValue, diag.Diagnostics) {
		return resource_datahub_dataset.NewDimensionsValue(resource_datahub_dataset.DimensionsValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"key":  types.StringValue(d.Key),
			"type": types.StringValue(d.Type),
		})
	}
}

func resourceDatahubMetricValue(ctx context.Context) func(datahubMetric) (resource_datahub_dataset.MetricsValue, diag.Diagnostics) {
	return func(m datahubMetric) (resource_datahub_dataset.MetricsValue, diag.Diagnostics) {
		return resource_datahub_dataset.NewMetricsValue(resource_datahub_dataset.MetricsValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"count": types.Int64Value(m.Count),
			"key":   types.StringValue(m.Key),
		})
	}
}

// mapDatahubDatasetToModel maps the API response to the Terraform model.
func mapDatahubDatasetToModel(ctx context.Context, f datahubDatasetFields, state *datahubDatasetResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	state.Name = types.StringPointerValue(f.Name)
	state.Description = types.StringPointerValue(f.Description)
	state.DisplayName = types.StringPointerValue(f.DisplayName)
	state.LogoName = types.StringPointerValue(f.LogoName)
	state.AnomalyDetection = types.BoolPointerValue(f.AnomalyDetection)
	state.Records = types.Int64PointerValue(f.Records)
	state.UpdatedBy = types.StringPointerValue(f.UpdatedBy)
	state.LastUpdated = types.StringPointerValue(f.LastUpdated)

	var d diag.Diagnostics
	state.Dimensions, d = datahubValueList(ctx, resource_datahub_dataset.DimensionsValue{}.Type(ctx), f.Dimensions, resourceDatahubDimensionValue(ctx))
	diags.Append(d...)
	state.Metrics, d = datahubValueList(ctx, resource_datahub_dataset.MetricsValue{}.Type(ctx), f.Metrics, resourceDatahubMetricValue(ctx))
	diags.Append(d...)
	return diags
}

// overlayDatahubDatasetComputedFields uses the two-phase overlay pattern to
// reconcile the Terraform plan with the API response after Create/Update.
func overlayDatahubDatasetComputedFields(ctx context.Context, f datahubDatasetFields, plan *datahubDatasetResourceModel) diag.Diagnostics {
	// Phase 1: Build fully-resolved state from API response.
	resolved := *plan
	diags := mapDatahubDatasetToModel(ctx, f, &resolved)
	if diags.HasError() {
		return diags
	}

	// Phase 2: Overlay.
	// Name: Required — never touch.
	// Records, UpdatedBy, LastUpdated, Dimensions, Metrics: Computed-only — always
	// from resolved. A create response has no dimensions or metrics, so they
	// resolve to empty lists: a new dataset has nothing materialized.
	plan.Records = resolved.Records
	plan.UpdatedBy = resolved.UpdatedBy
	plan.LastUpdated = resolved.LastUpdated
	plan.Dimensions = resolved.Dimensions
	plan.Metrics = resolved.Metrics

	// Description: Optional+Computed — resolve when Unknown.
	if plan.Description.IsUnknown() {
		plan.Description = resolved.Description
	}

	// DisplayName: Optional+Computed — resolve when Unknown.
	if plan.DisplayName.IsUnknown() {
		plan.DisplayName = resolved.DisplayName
	}

	// LogoName: Optional+Computed — resolve when Unknown.
	if plan.LogoName.IsUnknown() {
		plan.LogoName = resolved.LogoName
	}

	// AnomalyDetection: Optional+Computed — resolve when Unknown (create with the
	// attribute omitted; the clearing modifier plans a known false on update).
	if plan.AnomalyDetection.IsUnknown() {
		plan.AnomalyDetection = resolved.AnomalyDetection
	}
	return diags
}

// toCreateRequest converts the TF model to a CreateDatahubDatasetRequestBody.
func (plan *datahubDatasetResourceModel) toCreateRequest() models.CreateDatahubDatasetRequestBody {
	req := models.CreateDatahubDatasetRequestBody{
		Name: plan.Name.ValueString(),
	}
	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		req.Description = new(plan.Description.ValueString())
	}
	if !plan.DisplayName.IsNull() && !plan.DisplayName.IsUnknown() {
		req.DisplayName = new(plan.DisplayName.ValueString())
	}
	if !plan.LogoName.IsNull() && !plan.LogoName.IsUnknown() {
		req.LogoName = new(models.CreateDatahubDatasetRequestBodyLogoName(plan.LogoName.ValueString()))
	}
	if !plan.AnomalyDetection.IsNull() && !plan.AnomalyDetection.IsUnknown() {
		req.AnomalyDetection = new(plan.AnomalyDetection.ValueBool())
	}
	return req
}

// toUpdateRequest converts the TF model to an UpdateDatahubDatasetRequestBody.
//
// anomaly_detection is sent only when the plan changes it. The API checks the
// entitlement and the dataset name only when detection is turned on, and the
// update is a merge PATCH (an omitted field keeps its value, an explicit null is
// ignored), so leaving an unchanged value out keeps a description-only edit
// independent of both. Turning it off needs an explicit false.
func (plan *datahubDatasetResourceModel) toUpdateRequest(state *datahubDatasetResourceModel) models.UpdateDatahubDatasetRequestBody {
	req := models.UpdateDatahubDatasetRequestBody{}
	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		req.Description = new(plan.Description.ValueString())
	}
	if !plan.DisplayName.IsNull() && !plan.DisplayName.IsUnknown() {
		req.DisplayName = new(plan.DisplayName.ValueString())
	}
	if !plan.LogoName.IsNull() && !plan.LogoName.IsUnknown() {
		req.LogoName = new(models.UpdateDatahubDatasetRequestBodyLogoName(plan.LogoName.ValueString()))
	}
	if !plan.AnomalyDetection.IsNull() && !plan.AnomalyDetection.IsUnknown() && !plan.AnomalyDetection.Equal(state.AnomalyDetection) {
		req.AnomalyDetection = new(plan.AnomalyDetection.ValueBool())
	}
	return req
}

func datahubDatasetAttrTypes(ctx context.Context) map[string]attr.Type {
	return schemaAttrTypes(resource_datahub_dataset.DatahubDatasetResourceSchema(ctx).Attributes)
}

func datahubDatasetTerraformValue(ctx context.Context, api datahubDatasetFields, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model datahubDatasetResourceModel
	diags := mapDatahubDatasetToModel(ctx, api, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model.DatahubDatasetModel, attrTypes)
	diags.Append(d...)
	return tv, diags
}
