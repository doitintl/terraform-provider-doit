// Package provider implements the DoiT Terraform provider.
package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_allocation"
	"github.com/oapi-codegen/nullable"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// overlayAllocationComputedFields uses the two-phase overlay pattern to reconcile
// the Terraform plan with the API response after Create or Update.
//
// Phase 1 (Resolve): Build a fully-resolved state from the API response using
// mapAllocationToModel — the same mapping function used by Read/ImportState. This
// guarantees consistency between Create/Update and Read paths.
//
// Phase 2 (Overlay): Walk the plan field-by-field. Known (user-configured)
// values are preserved as-is. Unknown (user-omitted) values are replaced with
// the resolved counterpart. Computed-only fields always come from resolved.
//
// Used by: Create, Update
// NOT used by: Read, ImportState (which use populateState → mapAllocationToModel).
//
// NOTE: Unlike most resources, this overlay retains the receiver because
// mapAllocationToModel needs the API client to fetch full allocation rule
// details for multi-rule allocations.
func (r *allocationResource) overlayAllocationComputedFields(ctx context.Context, apiResp *models.Allocation, plan *allocationResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	// Phase 1: Build fully-resolved state from API response.
	// Copy the plan so that mapAllocationToModel's sentinel restoration and alias
	// normalization can compare against user-configured values in the existing state.
	resolved := *plan
	diags.Append(mapAllocationToModel(ctx, r.client, apiResp, &resolved)...)

	// Phase 2: Overlay known plan values on top of resolved state.

	// ── Computed-only fields: always from resolved ──
	plan.Id = resolved.Id
	plan.CreateTime = resolved.CreateTime
	// update_time: volatile, marked unknown on every update by ModifyPlan, including
	// a modifier-triggered one (e.g. clearing anomaly_detection).
	if plan.UpdateTime.IsUnknown() {
		plan.UpdateTime = resolved.UpdateTime
	}
	plan.Type = resolved.Type
	plan.AllocationType = resolved.AllocationType

	// ── Optional+Computed scalar fields: only when Unknown ──
	if plan.UnallocatedCosts.IsUnknown() {
		plan.UnallocatedCosts = resolved.UnallocatedCosts
	}
	if plan.AnomalyDetection.IsUnknown() {
		plan.AnomalyDetection = resolved.AnomalyDetection
	}

	// ── Rule (single nested object): use resolved when Unknown, overlay subfields when Known ──
	if plan.Rule.IsUnknown() {
		plan.Rule = resolved.Rule
	} else if !plan.Rule.IsNull() {
		diags.Append(overlayAllocationSingleRule(ctx, &resolved.Rule, &plan.Rule)...)
	}

	// ── Rules (list): resolve whole list when Unknown, overlay elements when Known ──
	if plan.Rules.IsUnknown() {
		plan.Rules = resolved.Rules
	} else if !plan.Rules.IsNull() {
		diags.Append(overlayListElements(ctx, &resolved.Rules, &plan.Rules, overlayAllocationRule)...)
	}

	// ── Splits (list): resolve whole list when Unknown, overlay elements when Known ──
	if plan.Splits.IsUnknown() {
		plan.Splits = resolved.Splits
	} else if !plan.Splits.IsNull() {
		diags.Append(overlayListElements(ctx, &resolved.Splits, &plan.Splits, overlayAllocationSplit)...)
	}

	return diags
}

// ── Allocation list element overlay helpers ──
// Each helper resolves Unknown subfields from the resolved element.
// Known values are never touched — the user's plan is the source of truth.

func overlayAllocationSingleRule(ctx context.Context, resolved, plan *resource_allocation.RuleValue) diag.Diagnostics {
	var diags diag.Diagnostics
	if resolved.IsNull() || resolved.IsUnknown() {
		return diags
	}
	if plan.Components.IsUnknown() {
		plan.Components = resolved.Components
	}
	if plan.ValidityPeriods.IsUnknown() {
		plan.ValidityPeriods = resolved.ValidityPeriods
	} else if !plan.ValidityPeriods.IsNull() && !resolved.ValidityPeriods.IsNull() && !resolved.ValidityPeriods.IsUnknown() {
		diags.Append(overlayListElements(ctx, &resolved.ValidityPeriods, &plan.ValidityPeriods, overlayAllocationValidityPeriod)...)
	}
	if plan.ValueExtraction.IsUnknown() {
		plan.ValueExtraction = resolved.ValueExtraction
	} else if !plan.ValueExtraction.IsNull() && !resolved.ValueExtraction.IsNull() && !resolved.ValueExtraction.IsUnknown() {
		diags.Append(overlayAllocationValueExtraction(ctx, &resolved.ValueExtraction, &plan.ValueExtraction)...)
	}
	return diags
}

func overlayAllocationRule(ctx context.Context, resolved, plan *resource_allocation.RulesValue) diag.Diagnostics {
	var diags diag.Diagnostics
	if resolved.IsNull() || resolved.IsUnknown() {
		return diags
	}
	if plan.Description.IsUnknown() {
		plan.Description = resolved.Description
	}
	if plan.Formula.IsUnknown() {
		plan.Formula = resolved.Formula
	}
	if plan.Id.IsUnknown() {
		plan.Id = resolved.Id
	}
	if plan.Name.IsUnknown() {
		plan.Name = resolved.Name
	}
	if plan.Components.IsUnknown() {
		plan.Components = resolved.Components
	}
	if plan.ValidityPeriods.IsUnknown() {
		plan.ValidityPeriods = resolved.ValidityPeriods
	} else if !plan.ValidityPeriods.IsNull() && !resolved.ValidityPeriods.IsNull() && !resolved.ValidityPeriods.IsUnknown() {
		diags.Append(overlayListElements(ctx, &resolved.ValidityPeriods, &plan.ValidityPeriods, overlayAllocationValidityPeriod)...)
	}
	if plan.ValueExtraction.IsUnknown() {
		plan.ValueExtraction = resolved.ValueExtraction
	} else if !plan.ValueExtraction.IsNull() && !resolved.ValueExtraction.IsNull() && !resolved.ValueExtraction.IsUnknown() {
		diags.Append(overlayAllocationValueExtraction(ctx, &resolved.ValueExtraction, &plan.ValueExtraction)...)
	}
	return diags
}

func overlayAllocationValidityPeriod(_ context.Context, resolved, plan *resource_allocation.ValidityPeriodsValue) diag.Diagnostics {
	var diags diag.Diagnostics
	if resolved.IsNull() || resolved.IsUnknown() {
		return diags
	}
	if plan.EndDate.IsUnknown() {
		plan.EndDate = resolved.EndDate
	}
	if plan.StartDate.IsUnknown() {
		plan.StartDate = resolved.StartDate
	}
	return diags
}

func overlayAllocationValueExtraction(ctx context.Context, resolved, plan *resource_allocation.ValueExtractionValue) diag.Diagnostics {
	var diags diag.Diagnostics
	if resolved.IsNull() || resolved.IsUnknown() {
		return diags
	}
	if plan.Fallback.IsUnknown() {
		plan.Fallback = resolved.Fallback
	}
	if plan.Sources.IsUnknown() {
		plan.Sources = resolved.Sources
	} else if !plan.Sources.IsNull() && !resolved.Sources.IsNull() && !resolved.Sources.IsUnknown() {
		diags.Append(overlayListElements(ctx, &resolved.Sources, &plan.Sources, overlayAllocationSource)...)
	}
	return diags
}

func overlayAllocationSource(_ context.Context, resolved, plan *resource_allocation.SourcesValue) diag.Diagnostics {
	var diags diag.Diagnostics
	if resolved.IsNull() || resolved.IsUnknown() {
		return diags
	}
	if plan.Providers.IsUnknown() {
		plan.Providers = resolved.Providers
	}
	return diags
}

func (plan *allocationResourceModel) toCreateRequest(ctx context.Context) (req models.CreateAllocationRequest, diags diag.Diagnostics) {
	// Create request uses value types for Description/Name, Update uses pointers.
	// We use the common helper to generate the complex Rule/Rules structures (which are shared types)
	// and then map the simple fields.

	common := models.UpdateAllocationRequest{}
	// Note: We deliberately use fillAllocationCommon to populate Rule and Rules,
	// so that the logic is shared between Create and Update.
	diags = plan.fillAllocationCommon(ctx, &common)
	if diags.HasError() {
		return req, diags
	}

	req.Description = ""
	if desc := nullableToPointer(common.Description); desc != nil {
		req.Description = *desc
	}
	req.Name = ""
	if name := nullableToPointer(common.Name); name != nil {
		req.Name = *name
	}
	req.UnallocatedCosts = common.UnallocatedCosts
	req.FolderId = common.FolderId
	req.Rule = common.Rule
	req.Rules = common.Rules
	req.AnomalyDetection = common.AnomalyDetection
	// An allocation is created without splits unless some are configured.
	if splits := nullableToPointer(common.Splits); splits != nil && len(*splits) > 0 {
		req.Splits = splits
	}

	return req, diags
}

func (plan *allocationResourceModel) toUpdateRequest(ctx context.Context) (req models.UpdateAllocationRequest, diags diag.Diagnostics) {
	// Update request is structurally identical to the common request helper
	diags = plan.fillAllocationCommon(ctx, &req)
	return req, diags
}

// Helper to convert a slice of ComponentsValue to a slice of AllocationComponent models.
func convertComponentsToModels(ctx context.Context, components []resource_allocation.ComponentsValue) (result []models.AllocationComponent, diags diag.Diagnostics) {
	result = make([]models.AllocationComponent, len(components))
	for i := range components {
		result[i] = models.AllocationComponent{
			CaseInsensitive: components[i].CaseInsensitive.ValueBoolPointer(),
			IncludeNull:     components[i].IncludeNull.ValueBoolPointer(),
			Inverse:         components[i].Inverse.ValueBoolPointer(),
			Key:             components[i].Key.ValueString(),
			Mode:            models.AllocationComponentMode(components[i].Mode.ValueString()),
			Type:            models.AllocationDimensionsTypes(components[i].ComponentsType.ValueString()),
		}
		d := components[i].Values.ElementsAs(ctx, &result[i].Values, true)
		diags.Append(d...)
		if diags.HasError() {
			return
		}
	}
	return
}

func convertValidityPeriodsToModels(ctx context.Context, list basetypes.ListValue) (nullable.Nullable[[]models.AllocationRulePeriod], diag.Diagnostics) {
	var diags diag.Diagnostics
	if list.IsNull() || list.IsUnknown() {
		return nullable.Nullable[[]models.AllocationRulePeriod]{}, diags
	}
	var values []resource_allocation.ValidityPeriodsValue
	diags.Append(list.ElementsAs(ctx, &values, false)...)
	if diags.HasError() {
		return nullable.Nullable[[]models.AllocationRulePeriod]{}, diags
	}
	if len(values) == 0 {
		return valueToNullable([]models.AllocationRulePeriod{}), diags
	}
	periods := make([]models.AllocationRulePeriod, 0, len(values))
	for _, v := range values {
		if v.IsNull() || v.IsUnknown() {
			continue
		}
		var p models.AllocationRulePeriod
		if !v.StartDate.IsNull() && !v.StartDate.IsUnknown() {
			p.StartDate = valueToNullable(v.StartDate.ValueString())
		}
		if !v.EndDate.IsNull() && !v.EndDate.IsUnknown() {
			p.EndDate = valueToNullable(v.EndDate.ValueString())
		}
		periods = append(periods, p)
	}
	return valueToNullable(periods), diags
}

func toValidityPeriodsListValue(ctx context.Context, nullablePeriods nullable.Nullable[[]models.AllocationRulePeriod]) (basetypes.ListValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	periods := nullableToPointer(nullablePeriods)
	if periods == nil || len(*periods) == 0 {
		return types.ListValueFrom(ctx, resource_allocation.ValidityPeriodsValue{}.Type(ctx), []resource_allocation.ValidityPeriodsValue{})
	}
	vals := make([]attr.Value, len(*periods))
	for i, p := range *periods {
		m := map[string]attr.Value{
			"start_date": types.StringPointerValue(nullableToPointer(p.StartDate)),
			"end_date":   types.StringPointerValue(nullableToPointer(p.EndDate)),
		}
		vpVal, d := resource_allocation.NewValidityPeriodsValue(resource_allocation.ValidityPeriodsValue{}.AttributeTypes(ctx), m)
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(resource_allocation.ValidityPeriodsValue{}.Type(ctx)), diags
		}
		vals[i] = vpVal
	}
	res, d := types.ListValue(resource_allocation.ValidityPeriodsValue{}.Type(ctx), vals)
	diags.Append(d...)
	return res, diags
}

func convertValueExtractionToModel(ctx context.Context, ve resource_allocation.ValueExtractionValue) (nullable.Nullable[models.AllocationValueExtraction], diag.Diagnostics) {
	var diags diag.Diagnostics
	if ve.IsNull() || ve.IsUnknown() {
		return nullable.Nullable[models.AllocationValueExtraction]{}, diags
	}

	var sources []resource_allocation.SourcesValue
	diags.Append(ve.Sources.ElementsAs(ctx, &sources, false)...)
	if diags.HasError() {
		return nullable.Nullable[models.AllocationValueExtraction]{}, diags
	}

	modelSources := make([]models.AllocationValueExtractionSource, 0, len(sources))
	for i, s := range sources {
		if s.IsNull() {
			diags.AddError(
				"Invalid extraction source",
				fmt.Sprintf("sources[%d]: null element is not permitted", i),
			)
			continue
		}
		if s.IsUnknown() {
			continue
		}
		src := models.AllocationValueExtractionSource{
			Key:  s.Key.ValueString(),
			Type: models.AllocationValueExtractionSourceType(s.SourcesType.ValueString()),
		}
		provs, d := stringListPointer(ctx, s.Providers)
		diags.Append(d...)
		if diags.HasError() {
			return nullable.Nullable[models.AllocationValueExtraction]{}, diags
		}
		src.Providers = pointerToNullable(provs)
		modelSources = append(modelSources, src)
	}

	onMissingStr := string(models.AllocationValueExtractionOnMissingUseFallback)
	// on_missing has a schema Default, so the plan never holds an unknown here.
	if !ve.OnMissing.IsNull() && ve.OnMissing.ValueString() != "" {
		onMissingStr = ve.OnMissing.ValueString()
	}
	modelVE := models.AllocationValueExtraction{
		OnMissing: new(models.AllocationValueExtractionOnMissing(onMissingStr)),
		Sources:   modelSources,
	}

	// Omit Fallback when on_missing is "nextRule", per API requirements:
	// "Fallback is not allowed with onMissing 'nextRule'".
	if onMissingStr != string(models.AllocationValueExtractionOnMissingNextRule) {
		if !ve.Fallback.IsNull() && !ve.Fallback.IsUnknown() {
			modelVE.Fallback = valueToNullable(ve.Fallback.ValueString())
		}
	}

	return valueToNullable(modelVE), diags
}

func toValueExtractionValue(ctx context.Context, nullableVE nullable.Nullable[models.AllocationValueExtraction], target mappingTarget) (resource_allocation.ValueExtractionValue, diag.Diagnostics) {
	var diags diag.Diagnostics
	ve := nullableToPointer(nullableVE)
	if ve == nil {
		return resource_allocation.NewValueExtractionValueNull(), diags
	}

	sourceVals := make([]attr.Value, len(ve.Sources))
	for i, s := range ve.Sources {
		var provList basetypes.ListValue
		if provs := nullableToPointer(s.Providers); provs != nil || target == dataSourceMapping {
			var d diag.Diagnostics
			provList, d = mapStringList(ctx, provs)
			diags.Append(d...)
			if diags.HasError() {
				return resource_allocation.NewValueExtractionValueNull(), diags
			}
		} else {
			provList = types.ListNull(types.StringType)
		}

		mSource := map[string]attr.Value{
			"key":       types.StringValue(s.Key),
			"type":      types.StringValue(string(s.Type)),
			"providers": provList,
		}
		sVal, d := resource_allocation.NewSourcesValue(resource_allocation.SourcesValue{}.AttributeTypes(ctx), mSource)
		diags.Append(d...)
		if diags.HasError() {
			return resource_allocation.NewValueExtractionValueNull(), diags
		}
		sourceVals[i] = sVal
	}

	sourcesList, d := types.ListValue(resource_allocation.SourcesValue{}.Type(ctx), sourceVals)
	diags.Append(d...)
	if diags.HasError() {
		return resource_allocation.NewValueExtractionValueNull(), diags
	}

	onMissingVal := types.StringValue("useFallback")
	if ve.OnMissing != nil {
		onMissingVal = types.StringValue(string(*ve.OnMissing))
	}

	fallbackVal := types.StringPointerValue(nullableToPointer(ve.Fallback))

	mVE := map[string]attr.Value{
		"fallback":   fallbackVal,
		"on_missing": onMissingVal,
		"sources":    sourcesList,
	}

	return resource_allocation.NewValueExtractionValue(resource_allocation.ValueExtractionValue{}.AttributeTypes(ctx), mVE)
}

// Helper to fill common fields into UpdateAllocationRequest model (which uses pointers).
func (plan *allocationResourceModel) fillAllocationCommon(ctx context.Context, req *models.UpdateAllocationRequest) (diags diag.Diagnostics) {
	req.Description = pointerToNullable(plan.Description.ValueStringPointer())
	req.Name = pointerToNullable(plan.Name.ValueStringPointer())
	req.FolderId = plan.FolderId.ValueStringPointer()
	// UnallocatedCosts is only sent if not empty because it is invalid for "single" allocations.
	if !plan.UnallocatedCosts.IsNull() && !plan.UnallocatedCosts.IsUnknown() {
		if v := plan.UnallocatedCosts.ValueString(); v != "" {
			req.UnallocatedCosts = valueToNullable(v)
		}
	}

	// AnomalyDetection is only valid for "single" allocations — the API returns a
	// 400 ("group allocation can not have 'anomalyDetection' field") if it is
	// present at all on a group allocation, so it must be omitted rather than sent
	// as false. A ConfigValidator keeps it null whenever rules is set.
	// ValueBoolPointer() is nil when Null/Unknown, which the *bool field omits from
	// the request — never an explicit JSON null, since the API ignores that anyway
	// (clearing goes through the plan modifier's explicit false instead).
	if !plan.AnomalyDetection.IsUnknown() {
		req.AnomalyDetection = plan.AnomalyDetection.ValueBoolPointer()
	}

	// Populate single Rule if present
	if !plan.Rule.IsNull() && !plan.Rule.IsUnknown() {
		var rule models.AllocationRule
		rule.Formula = plan.Rule.Formula.ValueString()
		if !plan.Rule.Components.IsNull() {
			planComponents := []resource_allocation.ComponentsValue{}
			d := plan.Rule.Components.ElementsAs(ctx, &planComponents, false)
			diags.Append(d...)
			if diags.HasError() {
				return diags
			}
			rule.Components, diags = convertComponentsToModels(ctx, planComponents)
			if diags.HasError() {
				return diags
			}
		}
		if !plan.Rule.ValidityPeriods.IsNull() && !plan.Rule.ValidityPeriods.IsUnknown() {
			var vpDiags diag.Diagnostics
			rule.ValidityPeriods, vpDiags = convertValidityPeriodsToModels(ctx, plan.Rule.ValidityPeriods)
			diags.Append(vpDiags...)
			if diags.HasError() {
				return diags
			}
		} else if plan.Rule.ValidityPeriods.IsNull() {
			// The API treats a null (like an omitted) validityPeriods as "keep the
			// stored periods"; only an empty array clears them.
			//
			// Terraform does not plan null here today: useNullForUnknownListWhenConfigNull
			// plans [] once a prior value exists, and an omitted attribute otherwise plans
			// unknown whenever anything else changes (so this branch is not reachable from
			// an acceptance test). It stays as a guard so that a future change that makes
			// null reachable clears the periods instead of silently keeping them;
			// TestFillAllocationCommon_SingleRule_ValidityPeriodsNullSendsEmptyArray pins it.
			rule.ValidityPeriods = valueToNullable([]models.AllocationRulePeriod{})
		}
		// An omitted valueExtraction keeps the stored value on the API side, so a null
		// plan must send an explicit null to clear it. Unknown is left out (keep).
		if !plan.Rule.ValueExtraction.IsNull() && !plan.Rule.ValueExtraction.IsUnknown() {
			var veDiags diag.Diagnostics
			rule.ValueExtraction, veDiags = convertValueExtractionToModel(ctx, plan.Rule.ValueExtraction)
			diags.Append(veDiags...)
			if diags.HasError() {
				return diags
			}
		} else if plan.Rule.ValueExtraction.IsNull() {
			rule.ValueExtraction.SetNull()
		}
		req.Rule.Set(rule)
	}

	// Populate Group Rules if present.
	// Only send rules when the list is non-null, non-unknown, AND non-empty.
	// For single-rule allocations, Rules should be null (omitted from request).
	// Sending "rules": [] causes a 500 error from the API.
	if !plan.Rules.IsNull() && !plan.Rules.IsUnknown() {
		var planRules []resource_allocation.RulesValue
		d := plan.Rules.ElementsAs(ctx, &planRules, false)
		diags.Append(d...)
		if diags.HasError() {
			return diags
		}
		if len(planRules) > 0 {
			rules := make([]nullable.Nullable[models.GroupAllocationRule], len(planRules))
			for i := range planRules {
				var rule models.GroupAllocationRule
				rule.Name = planRules[i].Name.ValueStringPointer()
				rule.Formula = planRules[i].Formula.ValueStringPointer()
				rule.Action = models.GroupAllocationRuleAction(planRules[i].Action.ValueString())
				rule.Description = planRules[i].Description.ValueStringPointer()

				// If rule has an existing Known, non-empty ID from state (via plan modifier or HCL) and action is "create",
				// convert action to "update" for the API request payload so the API updates the
				// existing single allocation instead of attempting to create a duplicate one.
				if !planRules[i].Id.IsUnknown() && !planRules[i].Id.IsNull() {
					idVal := planRules[i].Id.ValueString()
					if idVal != "" {
						rule.Id = &idVal
						if rule.Action == models.GroupAllocationRuleActionCreate || rule.Action == "create" {
							rule.Action = models.GroupAllocationRuleActionUpdate
						}
					}
				}

				// Don't send components if selecting existing allocation (action "select")
				// But for "create" or "update" action, components are required/allowed.
				if !planRules[i].Components.IsNull() && planRules[i].Action.ValueString() != "select" {
					var ruleComponents []resource_allocation.ComponentsValue
					d := planRules[i].Components.ElementsAs(ctx, &ruleComponents, true)
					diags.Append(d...)
					if diags.HasError() {
						return diags
					}
					createComponents, d := convertComponentsToModels(ctx, ruleComponents)
					diags.Append(d...)
					if diags.HasError() {
						return diags
					}
					rule.Components = &createComponents
				}
				if !planRules[i].ValidityPeriods.IsNull() && !planRules[i].ValidityPeriods.IsUnknown() {
					var vpDiags diag.Diagnostics
					rule.ValidityPeriods, vpDiags = convertValidityPeriodsToModels(ctx, planRules[i].ValidityPeriods)
					diags.Append(vpDiags...)
					if diags.HasError() {
						return diags
					}
				} else if planRules[i].ValidityPeriods.IsNull() && planRules[i].Action.ValueString() != "select" {
					rule.ValidityPeriods.SetNull()
				}
				if !planRules[i].ValueExtraction.IsNull() && !planRules[i].ValueExtraction.IsUnknown() {
					var veDiags diag.Diagnostics
					rule.ValueExtraction, veDiags = convertValueExtractionToModel(ctx, planRules[i].ValueExtraction)
					diags.Append(veDiags...)
					if diags.HasError() {
						return diags
					}
				} else if planRules[i].ValueExtraction.IsNull() && planRules[i].Action.ValueString() != "select" {
					rule.ValueExtraction.SetNull()
				}
				rules[i].Set(rule)
			}
			req.Rules = &rules
		}

		// Splits belong to group allocations only: the API rejects the field, even
		// an empty list, on a single allocation update. The API replaces the stored
		// splits with the list it receives, keeps them when the field is omitted
		// (unknown plan) and also when it is null, so a null plan sends [] to clear.
		// The clearing modifier plans [] rather than null, so null is a guard only.
		if !plan.Splits.IsUnknown() {
			splits := []models.AllocationSplit{}
			if !plan.Splits.IsNull() {
				var d diag.Diagnostics
				splits, d = convertSplitsToModels(ctx, plan.Splits)
				diags.Append(d...)
				if diags.HasError() {
					return diags
				}
			}
			req.Splits.Set(splits)
		}
	}
	return diags
}

// populateState fetches the allocation from the API and populates the Terraform state.
// This is used by Read and ImportState. Create and Update use overlayAllocationComputedFields
// with the API response instead.
//
// On 404, state.Id is set to null to signal Terraform to remove the resource from state.
func (r *allocationResource) populateState(ctx context.Context, state *allocationResourceModel) (diags diag.Diagnostics) {
	// Get refreshed allocation value from DoiT using the ID from the state.
	httpResp, err := r.client.GetAllocationWithResponse(ctx, state.Id.ValueString())
	if err != nil {
		diags.AddError(
			"Error Reading Doit Console Allocation",
			"Could not read Doit Console Allocation ID "+state.Id.ValueString()+": "+err.Error(),
		)
		return
	}

	// Handle externally deleted resource
	if httpResp.StatusCode() == 404 {
		state.Id = types.StringNull()
		return
	}

	// Check for successful response
	if httpResp.StatusCode() != 200 {
		diags.AddError(
			"Error Reading Allocation",
			fmt.Sprintf("Unexpected status code %d for allocation ID %s: %s",
				httpResp.StatusCode(), state.Id.ValueString(), string(httpResp.Body)),
		)
		return
	}

	if httpResp.JSON200 == nil {
		diags.AddError(
			"Error Reading DoiT Allocation",
			"Received empty response body for allocation ID "+state.Id.ValueString(),
		)
		return
	}

	return mapAllocationToModel(ctx, r.client, httpResp.JSON200, state)
}

func allocationAttrTypes(ctx context.Context) map[string]attr.Type {
	return schemaAttrTypes(resource_allocation.AllocationResourceSchema(ctx).Attributes)
}

// allocationTerraformValue maps a data source read without prior resource state.
func allocationTerraformValue(ctx context.Context, client *models.ClientWithResponses, apiResp *models.Allocation, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model allocationResourceModel
	diags := mapAllocationToModelFor(ctx, client, apiResp, &model, dataSourceMapping)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model.AllocationModel, attrTypes)
	diags.Append(d...)
	return tv, diags
}

func mapAllocationToModel(ctx context.Context, client *models.ClientWithResponses, resp *models.Allocation, state *allocationResourceModel) diag.Diagnostics {
	return mapAllocationToModelFor(ctx, client, resp, state, resourceMapping)
}

func mapAllocationToModelFor(ctx context.Context, client *models.ClientWithResponses, resp *models.Allocation, state *allocationResourceModel, target mappingTarget) (diags diag.Diagnostics) {
	state.Id = types.StringPointerValue(resp.Id)
	state.Type = types.StringPointerValue(resp.Type)
	state.Description = types.StringPointerValue(resp.Description)
	state.AnomalyDetection = types.BoolPointerValue(resp.AnomalyDetection)
	state.CreateTime = types.Int64PointerValue(resp.CreateTime)
	state.UpdateTime = types.Int64PointerValue(resp.UpdateTime)
	state.Name = types.StringPointerValue(resp.Name)
	state.UnallocatedCosts = types.StringPointerValue(nullableToPointer(resp.UnallocatedCosts))
	state.FolderId = target.folderID(resp.FolderId)

	if resp.AllocationType != nil {
		state.AllocationType = types.StringValue(string(*resp.AllocationType))
	} else {
		state.AllocationType = types.StringNull()
	}

	if rule := nullableToPointer(resp.Rule); rule != nil {
		m := map[string]attr.Value{
			"formula": types.StringValue(rule.Formula),
		}
		var vpDiags diag.Diagnostics
		m["validity_periods"], vpDiags = toValidityPeriodsListValue(ctx, rule.ValidityPeriods)
		diags.Append(vpDiags...)
		if vpDiags.HasError() {
			return
		}
		// The single GET returns rule.valueExtraction itself (no detail fetch needed,
		// unlike group members); an absent or null value maps to a typed null.
		var veDiags diag.Diagnostics
		m["value_extraction"], veDiags = toValueExtractionValue(ctx, rule.ValueExtraction, target)
		diags.Append(veDiags...)
		if veDiags.HasError() {
			return
		}
		if rule.Components != nil || target == dataSourceMapping {
			// Preserve existing component values from state for alias-type normalization.
			// - includeNull, inverse, caseInsensitive: use API value (reliably echoed),
			//   falling back to state only when API returns nil.
			// - type: normalizeDimensionsType keeps the configured spelling; without
			//   a prior component (import, data sources) it stores the current one.
			var existingComponents []resource_allocation.ComponentsValue
			if !state.Rule.IsNull() && !state.Rule.IsUnknown() &&
				!state.Rule.Components.IsNull() && !state.Rule.Components.IsUnknown() {
				if d := state.Rule.Components.ElementsAs(ctx, &existingComponents, false); d.HasError() {
					diags.Append(d...)
					return
				}
			}
			var d diag.Diagnostics
			m["components"], d = toAllocationRuleComponentsListValue(ctx, rule.Components, existingComponents, target)
			diags.Append(d...)
			if d.HasError() {
				return
			}
		}
		var d diag.Diagnostics
		state.Rule, d = resource_allocation.NewRuleValue(resource_allocation.RuleValue{}.AttributeTypes(ctx), m)
		diags.Append(d...)
		if d.HasError() {
			return
		}
	} else {
		state.Rule = resource_allocation.NewRuleValueNull()
	}

	if resp.Rules != nil && len(*resp.Rules) > 0 {
		// Parse state rules once for action and metadata recovery.
		var stateRules []resource_allocation.RulesValue
		stateRuleIndexByID := make(map[string]int)

		if !state.Rules.IsNull() && !state.Rules.IsUnknown() {
			// We try to extract existing rules to preserve the "action" field which is not returned by the API.
			// If this fails, we proceed without existing actions.
			if d := state.Rules.ElementsAs(ctx, &stateRules, false); !d.HasError() {
				for i, rule := range stateRules {
					if !rule.Id.IsNull() && !rule.Id.IsUnknown() && rule.Id.ValueString() != "" {
						stateRuleIndexByID[rule.Id.ValueString()] = i
					}
				}
			}
		}

		rules := make([]attr.Value, 0, len(*resp.Rules))
		ruleIndex := 0
		for _, ruleNullable := range *resp.Rules {
			rulePtr := nullableToPointer(ruleNullable)
			if rulePtr == nil {
				ruleIndex++
				continue
			}
			rule := *rulePtr
			// A known ID identifies the prior rule even if the API reorders members.
			// Position is safe only while the prior rule has no assigned ID.
			var priorRule *resource_allocation.RulesValue
			if rule.Id != nil {
				if i, ok := stateRuleIndexByID[*rule.Id]; ok {
					priorRule = &stateRules[i]
				}
			}
			if priorRule == nil && ruleIndex < len(stateRules) {
				candidate := &stateRules[ruleIndex]
				if candidate.Id.IsNull() || candidate.Id.IsUnknown() || candidate.Id.ValueString() == "" {
					priorRule = candidate
				}
			}
			var action string
			if priorRule != nil {
				action = priorRule.Action.ValueString()
			}
			if action == "" {
				// Default to "select" if we can't determine the action (e.g. import)
				action = "select"
			}

			// Fetch details if missing (API response for group allocation rules often lacks formula/components)
			var formula string
			var components []models.AllocationComponent

			if rule.Formula != nil {
				formula = *rule.Formula
			}
			if rule.Components != nil {
				components = *rule.Components
			}

			detailFailed := false
			detailSucceeded := false
			// The group response carries each rule's id, name and description, but
			// not its formula, components, validity periods or value extraction
			// (measured on the API), so those come from the rule's single allocation.
			// Data sources read them for every rule. Resource rules with action
			// "select" (and imports, which default to "select") skip the read: those
			// values belong to the single allocation, which is managed on its own,
			// and storing them in the group's state too would manage one object
			// from two places.
			missingFormula := rule.Formula == nil
			missingDetails := rule.Components == nil || !rule.ValidityPeriods.IsSpecified() || !rule.ValueExtraction.IsSpecified()
			if target == resourceMapping {
				missingFormula = formula == ""
				missingDetails = missingDetails || rule.Name == nil || rule.Description == nil
			}
			if (missingFormula || missingDetails) && rule.Id != nil && client != nil && (target == dataSourceMapping || action != "select") {
				// Fetch full allocation to get formula, components, validity periods, and value extraction
				respHTTPFullAlloc, err := client.GetAllocationWithResponse(ctx, *rule.Id)
				if err != nil {
					detailFailed = true
					diags.AddError(
						"Error Reading Allocation Rule Details",
						"Could not read child allocation ID "+*rule.Id+": "+err.Error(),
					)
				} else if respHTTPFullAlloc.StatusCode() != 200 || respHTTPFullAlloc.JSON200 == nil {
					detailFailed = true
					diags.AddError(
						"Error Reading Allocation Rule Details",
						fmt.Sprintf("Could not read child allocation ID %s, status: %d, body: %s", *rule.Id, respHTTPFullAlloc.StatusCode(), string(respHTTPFullAlloc.Body)),
					)
				} else {
					fullAlloc := respHTTPFullAlloc.JSON200
					if rule.Name == nil {
						rule.Name = fullAlloc.Name
					}
					if rule.Description == nil {
						rule.Description = fullAlloc.Description
					}
					if rulePtr := nullableToPointer(fullAlloc.Rule); rulePtr != nil {
						if missingFormula {
							formula = rulePtr.Formula
						}
						if components == nil && rulePtr.Components != nil {
							components = rulePtr.Components
						}
						if !rule.ValidityPeriods.IsSpecified() && rulePtr.ValidityPeriods.IsSpecified() {
							rule.ValidityPeriods = rulePtr.ValidityPeriods
						}
						if !rule.ValueExtraction.IsSpecified() && rulePtr.ValueExtraction.IsSpecified() {
							rule.ValueExtraction = rulePtr.ValueExtraction
						}
					}
					detailSucceeded = true
				}
				if detailFailed && target == dataSourceMapping {
					return diags
				}
			}

			// Recover prior values only after a failed detail read. A successful read
			// with omitted metadata means the field was cleared outside Terraform.
			if detailFailed && formula == "" && priorRule != nil && !priorRule.Formula.IsNull() && !priorRule.Formula.IsUnknown() {
				formula = priorRule.Formula.ValueString()
			}

			var validityPeriodsList basetypes.ListValue
			if detailFailed && !rule.ValidityPeriods.IsSpecified() && priorRule != nil && !priorRule.ValidityPeriods.IsNull() && !priorRule.ValidityPeriods.IsUnknown() {
				validityPeriodsList = priorRule.ValidityPeriods
			} else {
				var vpDiags diag.Diagnostics
				validityPeriodsList, vpDiags = toValidityPeriodsListValue(ctx, rule.ValidityPeriods)
				diags.Append(vpDiags...)
				if vpDiags.HasError() {
					return
				}
			}

			var valueExtractionVal resource_allocation.ValueExtractionValue
			if detailFailed && !rule.ValueExtraction.IsSpecified() && priorRule != nil && !priorRule.ValueExtraction.IsNull() && !priorRule.ValueExtraction.IsUnknown() {
				valueExtractionVal = priorRule.ValueExtraction
			} else {
				var veDiags diag.Diagnostics
				valueExtractionVal, veDiags = toValueExtractionValue(ctx, rule.ValueExtraction, target)
				diags.Append(veDiags...)
				if veDiags.HasError() {
					return
				}
			}

			descVal := types.StringPointerValue(rule.Description)
			if !detailSucceeded && rule.Description == nil && priorRule != nil && !priorRule.Description.IsNull() && !priorRule.Description.IsUnknown() {
				descVal = priorRule.Description
			}

			nameVal := types.StringPointerValue(rule.Name)
			if !detailSucceeded && rule.Name == nil && priorRule != nil && !priorRule.Name.IsNull() && !priorRule.Name.IsUnknown() {
				nameVal = priorRule.Name
			}

			m := map[string]attr.Value{
				"action":           types.StringValue(action),
				"description":      descVal,
				"formula":          types.StringValue(formula),
				"id":               types.StringPointerValue(rule.Id),
				"name":             nameVal,
				"validity_periods": validityPeriodsList,
				"value_extraction": valueExtractionVal,
			}
			if len(components) > 0 {
				// Get existing component values from state for alias normalization and state preservation.
				// Preserve aliases only from the matching prior rule.
				var existingComponents []resource_allocation.ComponentsValue
				if priorRule != nil {
					if !priorRule.Components.IsNull() && !priorRule.Components.IsUnknown() {
						if d := priorRule.Components.ElementsAs(ctx, &existingComponents, false); d.HasError() {
							diags.Append(d...)
							return
						}
					}
				}
				var d diag.Diagnostics
				m["components"], d = toAllocationRuleComponentsListValue(ctx, components, existingComponents, target)
				diags.Append(d...)
				if d.HasError() {
					return
				}
			} else if detailFailed && priorRule != nil && !priorRule.Components.IsNull() && !priorRule.Components.IsUnknown() {
				m["components"] = priorRule.Components
			} else {
				var d diag.Diagnostics
				m["components"], d = types.ListValueFrom(ctx, resource_allocation.ComponentsValue{}.Type(ctx), []resource_allocation.ComponentsValue{})
				diags.Append(d...)
				if d.HasError() {
					return
				}
			}
			ruleVal, d := resource_allocation.NewRulesValue(resource_allocation.RulesValue{}.AttributeTypes(ctx), m)
			diags.Append(d...)
			if d.HasError() {
				return
			}
			rules = append(rules, ruleVal)
			ruleIndex++
		}
		var d diag.Diagnostics
		state.Rules, d = types.ListValueFrom(ctx, resource_allocation.RulesValue{}.Type(ctx), rules)
		diags.Append(d...)
		if d.HasError() {
			return
		}
	} else if target == resourceMapping && nullableToPointer(resp.Rule) != nil {
		// Single-rule allocation: the API returns rules=nil because this isn't a
		// group allocation. Keep state.Rules null so it's omitted from subsequent
		// update requests. Sending "rules": [] to the API causes a 500 error.
		state.Rules = types.ListNull(resource_allocation.RulesValue{}.Type(ctx)) //nolint:listnullread // intentional: single-rule allocations use null (sending [] causes API 500)
	} else {
		// API returned nil or empty slice for a group allocation (no rules left) -
		// return empty list to avoid inconsistent result if user sets [].
		// Pattern B: Normalize to empty list for user-configurable attributes.
		emptyRules, d := types.ListValueFrom(ctx, resource_allocation.RulesValue{}.Type(ctx), []resource_allocation.RulesValue{})
		diags.Append(d...)
		state.Rules = emptyRules
	}

	isGroup := nullableToPointer(resp.Rule) == nil
	if resp.AllocationType != nil {
		isGroup = *resp.AllocationType == models.AllocationAllocationTypeGroup
	}
	var d diag.Diagnostics
	state.Splits, d = toAllocationSplitsListValue(ctx, resp.Splits, isGroup || target == dataSourceMapping)
	diags.Append(d...)
	return
}

func (target mappingTarget) componentFlag(api *bool, prior types.Bool) types.Bool {
	if api == nil && target == resourceMapping {
		return types.BoolValue(prior.ValueBool())
	}
	return types.BoolPointerValue(api)
}

func toAllocationRuleComponentsListValue(ctx context.Context, components []models.AllocationComponent, existingComponents []resource_allocation.ComponentsValue, target mappingTarget) (res basetypes.ListValue, diags diag.Diagnostics) {
	// Handle empty slice: return an empty list without indexing stateComponents[0].
	if len(components) == 0 {
		res, diags = types.ListValueFrom(ctx, resource_allocation.ComponentsValue{}.Type(ctx), []resource_allocation.ComponentsValue{})
		return
	}
	priorIndices, matchDiags := matchAllocationComponents(ctx, components, existingComponents)
	diags.Append(matchDiags...)
	if diags.HasError() {
		return
	}
	stateComponents := make([]attr.Value, len(components))
	for i, component := range components {
		var prior *resource_allocation.ComponentsValue
		if priorIndices[i] >= 0 {
			prior = &existingComponents[priorIndices[i]]
		}
		// Keep the configured spelling of an alias type. Without a prior
		// component (import, a component added outside Terraform, data sources)
		// the type takes its current spelling.
		priorType := ""
		if prior != nil {
			priorType = prior.ComponentsType.ValueString()
		}
		compType := normalizeDimensionsType(string(component.Type), priorType)

		// Field echo behavior (verified via API probe): includeNull, inverse and
		// caseInsensitive are echoed correctly by the API. We use the API value as
		// the source of truth, falling back to state only when the API returns nil
		// (shouldn't happen, but defensive). This ensures real drift (e.g. external
		// modifications) is detected.
		var priorFlags resource_allocation.ComponentsValue
		if prior != nil {
			priorFlags = *prior
		}
		caseInsensitiveVal := target.componentFlag(component.CaseInsensitive, priorFlags.CaseInsensitive)
		includeNullVal := target.componentFlag(component.IncludeNull, priorFlags.IncludeNull)
		inverseVal := target.componentFlag(component.Inverse, priorFlags.Inverse)

		m := map[string]attr.Value{
			"case_insensitive": caseInsensitiveVal,
			"include_null":     includeNullVal,
			"inverse":          inverseVal,
			"key":              types.StringValue(component.Key),
			"mode":             types.StringValue(string(component.Mode)),
			"type":             types.StringValue(compType),
		}
		// Merge API values with prior state to restore any NullFallback sentinels
		// that the API strips during normalization. This is needed for the Read path
		// to prevent perpetual plan drift when the user's config contains sentinels.
		// The Create/Update path uses plan-first state and doesn't need this.
		apiIncludeNull := includeNullVal.ValueBool()
		apiValues := component.Values
		if prior != nil {
			var stateVals []string
			stateValsDiags := prior.Values.ElementsAs(ctx, &stateVals, false)
			diags.Append(stateValsDiags...)
			if diags.HasError() {
				return
			}
			// The shared merge helper preserves the entire prior list when the API
			// returns empty. Here a successful read must expose external clears.
			apiSet := make(map[string]struct{}, len(apiValues))
			for _, value := range apiValues {
				apiSet[value] = struct{}{}
			}
			eligiblePrior := make([]string, 0, len(stateVals))
			for _, value := range stateVals {
				if _, present := apiSet[value]; present || isNAFallback(value) {
					eligiblePrior = append(eligiblePrior, value)
				}
			}
			apiValues = mergeSentinelValues(apiValues, eligiblePrior, apiIncludeNull)
		}
		var d diag.Diagnostics
		m["values"], d = mapStringSlice(ctx, apiValues)
		diags.Append(d...)
		if diags.HasError() {
			return
		}
		stateComponents[i], d = resource_allocation.NewComponentsValue(resource_allocation.ComponentsValue{}.AttributeTypes(ctx), m)
		diags.Append(d...)
		if diags.HasError() {
			return
		}
	}
	var d diag.Diagnostics
	res, d = types.ListValueFrom(ctx, stateComponents[0].Type(ctx), stateComponents)
	diags.Append(d...)
	return
}

// matchAllocationComponents finds prior values only when the response identifies
// them unambiguously. Match the entire list before using a loose identity match:
// a newly inserted duplicate may precede the component whose sentinel or type
// alias must be preserved.
func matchAllocationComponents(ctx context.Context, components []models.AllocationComponent, prior []resource_allocation.ComponentsValue) (matches []int, diags diag.Diagnostics) {
	matches = make([]int, len(components))
	for i := range matches {
		matches[i] = -1
	}
	used := make([]bool, len(prior))
	priorValues := make([][]string, len(prior))
	for j := range prior {
		if prior[j].Values.IsNull() || prior[j].Values.IsUnknown() {
			continue
		}
		diags.Append(prior[j].Values.ElementsAs(ctx, &priorValues[j], false)...)
		if diags.HasError() {
			return
		}
	}
	identityMatches := func(i, j int) bool {
		return prior[j].Key.ValueString() == components[i].Key &&
			prior[j].Mode.ValueString() == string(components[i].Mode) &&
			normalizeDimensionsType(string(components[i].Type), prior[j].ComponentsType.ValueString()) == prior[j].ComponentsType.ValueString()
	}
	valuesMatch := func(i, j int) bool {
		apiValues := components[i].Values
		stateValues := priorValues[j]
		counts := make(map[string]int, len(apiValues))
		for _, value := range apiValues {
			counts[value]++
		}
		for _, value := range stateValues {
			if !isNAFallback(value) {
				counts[value]--
			}
		}
		for _, count := range counts {
			if count != 0 {
				return false
			}
		}
		return true
	}
	flagsMatch := func(i, j int) bool {
		api := components[i]
		state := prior[j]
		return (api.CaseInsensitive == nil || *api.CaseInsensitive == state.CaseInsensitive.ValueBool()) &&
			(api.IncludeNull == nil || *api.IncludeNull == state.IncludeNull.ValueBool()) &&
			(api.Inverse == nil || *api.Inverse == state.Inverse.ValueBool())
	}
	equivalentPrior := func(a, b int) bool {
		if prior[a].Equal(prior[b]) {
			return true
		}
		left, right := prior[a], prior[b]
		if left.Values.IsNull() || left.Values.IsUnknown() || right.Values.IsNull() || right.Values.IsUnknown() ||
			!left.Key.Equal(right.Key) || !left.Mode.Equal(right.Mode) || !left.ComponentsType.Equal(right.ComponentsType) ||
			!left.CaseInsensitive.Equal(right.CaseInsensitive) || !left.IncludeNull.Equal(right.IncludeNull) || !left.Inverse.Equal(right.Inverse) {
			return false
		}
		counts := make(map[string]int, len(priorValues[a]))
		normalizedLength := 0
		for _, value := range priorValues[a] {
			if left.IncludeNull.ValueBool() && isNAFallback(value) {
				continue
			}
			counts[value]++
			normalizedLength++
		}
		for _, value := range priorValues[b] {
			if right.IncludeNull.ValueBool() && isNAFallback(value) {
				continue
			}
			counts[value]--
			normalizedLength--
		}
		if normalizedLength != 0 {
			return false
		}
		for _, count := range counts {
			if count != 0 {
				return false
			}
		}
		return true
	}
	criteria := []func(int, int) bool{
		func(i, j int) bool { return identityMatches(i, j) && valuesMatch(i, j) && flagsMatch(i, j) },
		func(i, j int) bool { return identityMatches(i, j) && valuesMatch(i, j) },
		func(i, j int) bool { return identityMatches(i, j) && flagsMatch(i, j) },
		identityMatches,
	}
	for _, criterion := range criteria {
		// Resolve one-to-one pairs first. A pass can expose another unique pair.
		for {
			progress := false
			for i := range components {
				if matches[i] >= 0 {
					continue
				}
				candidate := -1
				for j := range prior {
					if used[j] || !criterion(i, j) {
						continue
					}
					if candidate >= 0 {
						candidate = -1
						break
					}
					candidate = j
				}
				if candidate < 0 {
					continue
				}
				otherResponses := 0
				for k := range components {
					if matches[k] < 0 && criterion(k, candidate) {
						otherResponses++
					}
				}
				if otherResponses == 1 {
					matches[i], used[candidate], progress = candidate, true, true
				}
			}
			if !progress {
				break
			}
		}
		// Responses with the same candidates cannot reveal value order. Pair
		// equal-sized groups in order when prior components differ only by
		// value order or stripped sentinels. Exactly equal prior components
		// can also supply metadata for fewer surviving responses.
		for i := range components {
			if matches[i] >= 0 {
				continue
			}
			var candidates []int
			for j := range prior {
				if !used[j] && criterion(i, j) {
					candidates = append(candidates, j)
				}
			}
			if len(candidates) < 2 {
				continue
			}
			interchangeable := true
			identical := true
			for _, j := range candidates[1:] {
				if !prior[candidates[0]].Equal(prior[j]) {
					identical = false
				}
				if !equivalentPrior(candidates[0], j) {
					interchangeable = false
					break
				}
			}
			if !interchangeable {
				continue
			}
			var responses []int
			for k := range components {
				if matches[k] >= 0 {
					continue
				}
				sameCandidates := true
				for j := range prior {
					if used[j] || criterion(k, j) == criterion(i, j) {
						continue
					}
					sameCandidates = false
					break
				}
				if sameCandidates {
					responses = append(responses, k)
				}
			}
			if len(responses) == len(candidates) || (len(responses) < len(candidates) && identical) {
				for k, responseIndex := range responses {
					matches[responseIndex] = candidates[k]
					used[candidates[k]] = true
				}
			}
		}
	}
	return
}
