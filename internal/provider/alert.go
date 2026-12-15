package provider

import (
	"context"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_alert"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// overlayAlertComputedFields uses the two-phase overlay pattern to reconcile
// the Terraform plan with the API response after Create/Update.
//
// Phase 1 (Resolve): Build a fully-resolved state from the API response using
// mapAlertToModel — the same mapping function used by Read/ImportState. This
// guarantees consistency between Create/Update and Read paths.
//
// Phase 2 (Overlay): Walk the plan field-by-field. Known (user-configured)
// values are preserved as-is. Unknown (user-omitted) values are replaced with
// the resolved counterpart. Computed-only fields always come from resolved.
//
// Used by: Create, Update
// NOT used by: Read, ImportState (which use populateState → mapAlertToModel).
func overlayAlertComputedFields(ctx context.Context, apiResp *models.Alert, plan *alertResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	// Phase 1: Build fully-resolved state from API response.
	resolved := *plan
	diags.Append(mapAlertToModel(ctx, apiResp, &resolved)...)
	if diags.HasError() {
		return diags
	}

	// Phase 2: Overlay known plan values on top of resolved state.

	// ── Computed-only fields: always from resolved ──
	plan.Id = resolved.Id
	plan.CreateTime = resolved.CreateTime
	// update_time and last_alerted: volatile, marked unknown on every update by
	// ModifyPlan.
	if plan.UpdateTime.IsUnknown() {
		plan.UpdateTime = resolved.UpdateTime
	}
	if plan.LastAlerted.IsUnknown() {
		plan.LastAlerted = resolved.LastAlerted
	}

	// ── Name: Required — never touch ──

	// ── Recipients: Optional+Computed list ──
	if plan.Recipients.IsUnknown() {
		plan.Recipients = resolved.Recipients
	}

	// ── RecipientsSlackChannels: Optional+Computed list ──
	if plan.RecipientsSlackChannels.IsUnknown() {
		plan.RecipientsSlackChannels = resolved.RecipientsSlackChannels
	} else if !plan.RecipientsSlackChannels.IsNull() {
		diags.Append(overlayListElements(ctx, &resolved.RecipientsSlackChannels, &plan.RecipientsSlackChannels, overlayAlertSlackChannel)...)
	}

	// ── Config: Required nested object — overlay subfields individually ──
	if plan.Config.IsUnknown() {
		plan.Config = resolved.Config
	} else if !plan.Config.IsNull() {
		diags.Append(overlayAlertConfig(ctx, &resolved.Config, &plan.Config)...)
	}

	return diags
}

// overlayAlertConfig overlays Known config subfields from the plan,
// replacing only Unknown values with the resolved counterpart.
func overlayAlertConfig(ctx context.Context, resolved, plan *resource_alert.ConfigValue) diag.Diagnostics {
	var diags diag.Diagnostics

	// ── Optional+Computed scalar fields: only when Unknown ──
	if plan.Currency.IsUnknown() {
		plan.Currency = resolved.Currency
	}
	if plan.DataSource.IsUnknown() {
		plan.DataSource = resolved.DataSource
	}
	if plan.EvaluateForEach.IsUnknown() {
		plan.EvaluateForEach = resolved.EvaluateForEach
	}

	// ── IgnoreValuesRange: Optional+Computed single-nested object ──
	if plan.IgnoreValuesRange.IsUnknown() {
		plan.IgnoreValuesRange = resolved.IgnoreValuesRange
	}

	// ── Metric: Required nested — subfields are both Required, never Unknown ──
	// Defensive: overlay if Unknown.
	if plan.Metric.IsUnknown() {
		plan.Metric = resolved.Metric
	}

	// ── Value: Required float64 — never Unknown ──

	// ── Scopes: Optional+Computed list ──
	if plan.Scopes.IsUnknown() {
		plan.Scopes = resolved.Scopes
	} else if !plan.Scopes.IsNull() {
		diags.Append(overlayListElements(ctx, &resolved.Scopes, &plan.Scopes, overlayAlertScope)...)
	}

	return diags
}

// overlayAlertSlackChannel resolves Unknown subfields in alert Slack channel elements.
func overlayAlertSlackChannel(_ context.Context, resolved, plan *resource_alert.RecipientsSlackChannelsValue) diag.Diagnostics {
	plan.Name = resolved.Name
	plan.RecipientsSlackChannelsType = resolved.RecipientsSlackChannelsType

	if plan.CustomerId.IsUnknown() {
		plan.CustomerId = resolved.CustomerId
	}
	if plan.Shared.ValueBool() {
		plan.Workspace = types.StringNull()
	} else if plan.Workspace.IsUnknown() {
		plan.Workspace = resolved.Workspace
	}
	return nil
}

// overlayAlertScope resolves Unknown subfields in alert scope elements.
func overlayAlertScope(_ context.Context, resolved, plan *resource_alert.ScopesValue) diag.Diagnostics {

	if plan.Inverse.IsUnknown() {
		plan.Inverse = resolved.Inverse
	}

	if plan.Mode.IsUnknown() {
		plan.Mode = resolved.Mode
	}

	if plan.Values.IsUnknown() {
		plan.Values = resolved.Values
	}
	return nil
}

// toAlertRequest converts the Terraform model to the API AlertRequest.
// This is used for create operations.
func (plan *alertResourceModel) toAlertRequest(ctx context.Context) (req models.AlertRequest, diags diag.Diagnostics) {
	req.Name = plan.Name.ValueString()

	// Convert recipients
	if !plan.Recipients.IsNull() && !plan.Recipients.IsUnknown() {
		var recipients []string
		diags.Append(plan.Recipients.ElementsAs(ctx, &recipients, false)...)
		if diags.HasError() {
			return req, diags
		}
		req.Recipients = &recipients
	}

	// Convert recipients_slack_channels
	if !plan.RecipientsSlackChannels.IsNull() && !plan.RecipientsSlackChannels.IsUnknown() {
		var channels []resource_alert.RecipientsSlackChannelsValue
		diags.Append(plan.RecipientsSlackChannels.ElementsAs(ctx, &channels, false)...)
		if diags.HasError() {
			return req, diags
		}
		apiChannels := make([]models.AlertSlackChannelRequest, len(channels))
		for i, ch := range channels {
			apiChannels[i] = models.AlertSlackChannelRequest{
				CustomerId: ch.CustomerId.ValueStringPointer(),
				Id:         ch.Id.ValueString(),
				Shared:     ch.Shared.ValueBoolPointer(),
				Workspace:  ch.Workspace.ValueStringPointer(),
			}
		}
		req.RecipientsSlackChannels = &apiChannels
	}

	// Convert config
	req.Config, diags = plan.toAlertConfig(ctx)

	return req, diags
}

// toAlertUpdateRequest converts the Terraform model to the API AlertUpdateRequest.
// This is used for update operations.
func (plan *alertResourceModel) toAlertUpdateRequest(ctx context.Context) (req models.AlertUpdateRequest, diags diag.Diagnostics) {
	req.Name = new(plan.Name.ValueString())

	// Convert recipients
	if plan.Recipients.IsNull() || (!plan.Recipients.IsUnknown() && len(plan.Recipients.Elements()) == 0) {
		emptyRecipients := []string{}
		req.Recipients = &emptyRecipients
	} else if !plan.Recipients.IsUnknown() {
		var recipients []string
		diags.Append(plan.Recipients.ElementsAs(ctx, &recipients, false)...)
		if diags.HasError() {
			return req, diags
		}
		req.Recipients = &recipients
	}

	// Convert recipients_slack_channels
	if plan.RecipientsSlackChannels.IsNull() || (!plan.RecipientsSlackChannels.IsUnknown() && len(plan.RecipientsSlackChannels.Elements()) == 0) {
		emptyChannels := []models.AlertSlackChannelRequest{}
		req.RecipientsSlackChannels = &emptyChannels
	} else if !plan.RecipientsSlackChannels.IsUnknown() {
		var channels []resource_alert.RecipientsSlackChannelsValue
		diags.Append(plan.RecipientsSlackChannels.ElementsAs(ctx, &channels, false)...)
		if diags.HasError() {
			return req, diags
		}
		apiChannels := make([]models.AlertSlackChannelRequest, len(channels))
		for i, ch := range channels {
			apiChannels[i] = models.AlertSlackChannelRequest{
				CustomerId: ch.CustomerId.ValueStringPointer(),
				Id:         ch.Id.ValueString(),
				Shared:     ch.Shared.ValueBoolPointer(),
				Workspace:  ch.Workspace.ValueStringPointer(),
			}
		}
		req.RecipientsSlackChannels = &apiChannels
	}

	// Convert config
	req.Config, diags = plan.toAlertConfigUpdate(ctx)

	return req, diags
}

// toAlertConfig converts the Terraform config object to the API AlertConfig.
func (plan *alertResourceModel) toAlertConfig(ctx context.Context) (config models.AlertConfig, diags diag.Diagnostics) {
	if plan.Config.IsNull() {
		diags.AddError("Config Required", "Alert config is required")
		return config, diags
	}

	// Extract config attributes
	configVal := plan.Config

	// Required fields
	config.Value = configVal.Value.ValueFloat64()
	config.TimeInterval = models.AlertConfigTimeInterval(configVal.TimeInterval.ValueString())
	config.Operator = models.MetricFilterText(configVal.Operator.ValueString())

	// Metric (required nested object)
	if !configVal.Metric.IsNull() {
		metricVal := configVal.Metric
		config.Metric = models.MetricConfig{
			Type:  metricVal.MetricType.ValueString(),
			Value: metricVal.Value.ValueString(),
		}
	}

	// Optional fields
	if !configVal.Condition.IsNull() {
		config.Condition = new(models.Condition(configVal.Condition.ValueString()))
	}

	if !configVal.Currency.IsNull() && !configVal.Currency.IsUnknown() {
		config.Currency = new(models.Currency(configVal.Currency.ValueString()))
	}

	if !configVal.DataSource.IsNull() && !configVal.DataSource.IsUnknown() {
		config.DataSource = new(models.CloudAnalyticsAlertConfigDataSource(configVal.DataSource.ValueString()))
	}

	if !configVal.EvaluateForEach.IsNull() && !configVal.EvaluateForEach.IsUnknown() {
		config.EvaluateForEach = new(configVal.EvaluateForEach.ValueString())
	}

	if !configVal.IgnoreValuesRange.IsNull() && !configVal.IgnoreValuesRange.IsUnknown() {
		config.IgnoreValuesRange.Set(models.AlertIgnoreValuesRange{
			LowerBound: configVal.IgnoreValuesRange.LowerBound.ValueFloat64(),
			UpperBound: configVal.IgnoreValuesRange.UpperBound.ValueFloat64(),
		})
	}

	// Scopes
	if !configVal.Scopes.IsNull() && !configVal.Scopes.IsUnknown() {
		var scopes []resource_alert.ScopesValue
		diags.Append(configVal.Scopes.ElementsAs(ctx, &scopes, false)...)
		if diags.HasError() {
			return config, diags
		}

		apiScopes := make([]models.ExternalScopeFilter, len(scopes))
		for i, scope := range scopes {
			filterType := models.ScopeDimensionsTypes(scope.ScopesType.ValueString())

			apiScopes[i] = models.ExternalScopeFilter{
				CaseInsensitive: scope.CaseInsensitive.ValueBoolPointer(),
				Id:              scope.Id.ValueString(),
				IncludeNull:     scope.IncludeNull.ValueBoolPointer(),
				Inverse:         scope.Inverse.ValueBoolPointer(),
				Type:            filterType,
			}
			if !scope.Mode.IsNull() && !scope.Mode.IsUnknown() {
				apiScopes[i].Mode = new(models.ExternalScopeFilterMode(scope.Mode.ValueString()))
			}
			if !scope.Values.IsNull() && !scope.Values.IsUnknown() {
				var values []string
				diags.Append(scope.Values.ElementsAs(ctx, &values, false)...)
				if diags.HasError() {
					return config, diags
				}
				apiScopes[i].Values = &values
			}
		}
		config.Scopes = &apiScopes
	}

	return config, diags
}

// toAlertConfigUpdate converts the Terraform config object to the API AlertConfigUpdate.
func (plan *alertResourceModel) toAlertConfigUpdate(ctx context.Context) (config *models.AlertConfigUpdate, diags diag.Diagnostics) {
	if plan.Config.IsNull() {
		return nil, diags
	}

	configVal := plan.Config
	cfg := &models.AlertConfigUpdate{}

	if !configVal.Value.IsNull() {
		cfg.Value = new(configVal.Value.ValueFloat64())
	}
	if !configVal.TimeInterval.IsNull() {
		cfg.TimeInterval = (*models.AlertConfigUpdateTimeInterval)(configVal.TimeInterval.ValueStringPointer())
	}
	if !configVal.Metric.IsNull() {
		cfg.Metric = &models.MetricConfig{
			Type:  configVal.Metric.MetricType.ValueString(),
			Value: configVal.Metric.Value.ValueString(),
		}
	}
	if !configVal.Condition.IsNull() {
		cfg.Condition = (*models.AlertConfigUpdateCondition)(configVal.Condition.ValueStringPointer())
	}
	if !configVal.Currency.IsNull() && !configVal.Currency.IsUnknown() {
		cfg.Currency = (*models.Currency)(configVal.Currency.ValueStringPointer())
	}
	if !configVal.DataSource.IsNull() && !configVal.DataSource.IsUnknown() {
		cfg.DataSource = (*models.AlertConfigUpdateDataSource)(configVal.DataSource.ValueStringPointer())
	}
	if !configVal.EvaluateForEach.IsNull() && !configVal.EvaluateForEach.IsUnknown() {
		cfg.EvaluateForEach = configVal.EvaluateForEach.ValueStringPointer()
	}
	if !configVal.Operator.IsNull() {
		cfg.Operator = (*models.MetricFilterText)(configVal.Operator.ValueStringPointer())
	}
	if configVal.IgnoreValuesRange.IsNull() {
		cfg.IgnoreValuesRange.SetNull()
	} else if !configVal.IgnoreValuesRange.IsUnknown() {
		cfg.IgnoreValuesRange.Set(models.AlertIgnoreValuesRange{
			LowerBound: configVal.IgnoreValuesRange.LowerBound.ValueFloat64(),
			UpperBound: configVal.IgnoreValuesRange.UpperBound.ValueFloat64(),
		})
	}

	// Scopes
	if !configVal.Scopes.IsNull() && !configVal.Scopes.IsUnknown() {
		var scopes []resource_alert.ScopesValue
		diags.Append(configVal.Scopes.ElementsAs(ctx, &scopes, false)...)
		if diags.HasError() {
			return nil, diags
		}

		apiScopes := make([]models.ExternalScopeFilter, len(scopes))
		for i, scope := range scopes {
			filterType := models.ScopeDimensionsTypes(scope.ScopesType.ValueString())

			apiScopes[i] = models.ExternalScopeFilter{
				CaseInsensitive: scope.CaseInsensitive.ValueBoolPointer(),
				Id:              scope.Id.ValueString(),
				IncludeNull:     scope.IncludeNull.ValueBoolPointer(),
				Inverse:         scope.Inverse.ValueBoolPointer(),
				Type:            filterType,
			}
			if !scope.Mode.IsNull() && !scope.Mode.IsUnknown() {
				apiScopes[i].Mode = new(models.ExternalScopeFilterMode(scope.Mode.ValueString()))
			}
			if !scope.Values.IsNull() && !scope.Values.IsUnknown() {
				var values []string
				diags.Append(scope.Values.ElementsAs(ctx, &values, false)...)
				if diags.HasError() {
					return nil, diags
				}
				apiScopes[i].Values = &values
			}
		}
		cfg.Scopes = &apiScopes
	}

	return cfg, diags
}

// populateState fetches the alert from the API and populates the state.
// If the resource is not found (404), state.Id is set to null to trigger removal.
func (r *alertResource) populateState(ctx context.Context, state *alertResourceModel) (diags diag.Diagnostics) {
	// Get refreshed alert value from API
	alertResp, err := r.client.GetAlertWithResponse(ctx, state.Id.ValueString())
	if err != nil {
		diags.AddError(
			"Error Reading Alert",
			"Could not read alert ID "+state.Id.ValueString()+": "+err.Error(),
		)
		return
	}

	// Handle externally deleted resource - remove from state
	if alertResp.StatusCode() == 404 {
		state.Id = types.StringNull()
		return
	}

	resp := alertResp.JSON200
	if resp == nil {
		diags.AddError(
			"Error Reading DoiT Alert",
			"Received empty response body for alert ID "+state.Id.ValueString(),
		)
		return
	}

	return mapAlertToModel(ctx, resp, state)
}

func alertAttrTypes(ctx context.Context) map[string]attr.Type {
	return schemaAttrTypes(resource_alert.AlertResourceSchema(ctx).Attributes)
}

// alertTerraformValue maps a data source read without prior resource state.
func alertTerraformValue(ctx context.Context, apiResp *models.Alert, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model alertResourceModel
	diags := mapAlertToModelFor(ctx, apiResp, &model, dataSourceMapping)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model.AlertModel, attrTypes)
	diags.Append(d...)
	return tv, diags
}

func mapAlertToModel(ctx context.Context, resp *models.Alert, state *alertResourceModel) diag.Diagnostics {
	return mapAlertToModelFor(ctx, resp, state, resourceMapping)
}

func mapAlertToModelFor(ctx context.Context, resp *models.Alert, state *alertResourceModel, target mappingTarget) (diags diag.Diagnostics) {
	if resp == nil {
		diags.AddError(
			"Error converting alert API response to Terraform model",
			"Received nil response body for alert",
		)
		return diags
	}

	state.Id = types.StringPointerValue(resp.Id)
	state.Name = types.StringValue(resp.Name)
	state.CreateTime = types.Int64PointerValue(resp.CreateTime)
	state.UpdateTime = types.Int64PointerValue(resp.UpdateTime)
	state.LastAlerted = types.Int64PointerValue(nullableToPointer(resp.LastAlerted))

	// Convert recipients list
	if resp.Recipients != nil {
		recipientsList, listDiags := types.ListValueFrom(ctx, types.StringType, *resp.Recipients)
		diags.Append(listDiags...)
		state.Recipients = recipientsList
	} else {
		// Use empty list instead of null to match user config if they set recipients = []
		var listDiags diag.Diagnostics
		state.Recipients, listDiags = types.ListValue(types.StringType, []attr.Value{})
		diags.Append(listDiags...)
	}

	// Convert recipients_slack_channels list
	if resp.RecipientsSlackChannels != nil && len(*resp.RecipientsSlackChannels) > 0 {
		channels := make([]resource_alert.RecipientsSlackChannelsValue, len(*resp.RecipientsSlackChannels))
		for i, ch := range *resp.RecipientsSlackChannels {
			var d diag.Diagnostics
			channels[i], d = resource_alert.NewRecipientsSlackChannelsValue(
				resource_alert.RecipientsSlackChannelsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"customer_id": types.StringPointerValue(ch.CustomerId),
					"id":          types.StringValue(ch.Id),
					"name":        types.StringPointerValue(ch.Name),
					"shared":      normalizeSlackChannelShared(ch.Shared),
					"type":        types.StringPointerValue((*string)(ch.Type)),
					"workspace":   normalizeSlackChannelWorkspace(ch.Workspace),
				},
			)
			diags.Append(d...)
		}
		var listDiags diag.Diagnostics
		state.RecipientsSlackChannels, listDiags = types.ListValueFrom(ctx, resource_alert.RecipientsSlackChannelsValue{}.Type(ctx), channels)
		diags.Append(listDiags...)
	} else {
		var listDiags diag.Diagnostics
		state.RecipientsSlackChannels, listDiags = types.ListValueFrom(ctx, resource_alert.RecipientsSlackChannelsValue{}.Type(ctx), []resource_alert.RecipientsSlackChannelsValue{})
		diags.Append(listDiags...)
	}

	// Convert config
	if resp.Config != nil {
		// Extract existing scope types/IDs/includeNull from state for alias normalization
		// and preserving user-configured values the API does not echo back.
		// When called from Create/Update, state already contains the user's plan values
		// (e.g. "allocation_rule"), while the API returns canonical names ("attribution").
		var existingScopeTypes, existingScopeIDs []string
		var existingScopeIncludeNull []*bool
		var existingScopeCaseInsensitive []*bool
		var existingScopeValues []types.List
		if !state.Config.IsNull() && !state.Config.IsUnknown() &&
			!state.Config.Scopes.IsNull() && !state.Config.Scopes.IsUnknown() {
			var existingScopes []resource_alert.ScopesValue
			if d := state.Config.Scopes.ElementsAs(ctx, &existingScopes, false); !d.HasError() {
				for _, es := range existingScopes {
					existingScopeTypes = append(existingScopeTypes, es.ScopesType.ValueString())
					existingScopeIDs = append(existingScopeIDs, es.Id.ValueString())
					existingScopeIncludeNull = append(existingScopeIncludeNull, es.IncludeNull.ValueBoolPointer())
					existingScopeCaseInsensitive = append(existingScopeCaseInsensitive, es.CaseInsensitive.ValueBoolPointer())
					existingScopeValues = append(existingScopeValues, es.Values)
				}
			}
		}
		configVal, configDiags := mapAlertConfigToModel(ctx, resp.Config, target, existingScopeTypes, existingScopeIDs, existingScopeIncludeNull, existingScopeCaseInsensitive, existingScopeValues)
		diags.Append(configDiags...)
		state.Config = configVal
	}

	return diags
}

// mapAlertConfigToModel maps the API AlertConfig to the Terraform ConfigValue.
func mapAlertConfigToModel(ctx context.Context, config *models.AlertConfig, target mappingTarget, existingScopeTypes, existingScopeIDs []string, existingScopeIncludeNull []*bool, existingScopeCaseInsensitive []*bool, existingScopeValues []types.List) (resource_alert.ConfigValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	// Build scopes list
	var scopesVal types.List
	if config.Scopes != nil {
		scopesList := make([]resource_alert.ScopesValue, len(*config.Scopes))
		for i, scope := range *config.Scopes {
			// Sentinel-restoration logic (mirrors report.go):
			// The API strips legacy "[... N/A]" NullFallback sentinels from scope values
			// and converts them to includeNull=true. We restore any stripped sentinels
			// by comparing the API response against the prior state.
			// See: https://doitintl.atlassian.net/browse/CMP-38116
			apiIncludeNull := scope.IncludeNull != nil && *scope.IncludeNull
			var apiValues []string
			if scope.Values != nil {
				apiValues = *scope.Values
			}
			mergedValues := apiValues
			if i < len(existingScopeValues) && !existingScopeValues[i].IsNull() && !existingScopeValues[i].IsUnknown() {
				var stateVals []string
				if d := existingScopeValues[i].ElementsAs(ctx, &stateVals, false); !d.HasError() {
					mergedValues = mergeSentinelValues(apiValues, stateVals, apiIncludeNull)
				}
			}
			var valuesVal types.List
			if len(mergedValues) > 0 {
				var listDiags diag.Diagnostics
				valuesVal, listDiags = types.ListValueFrom(ctx, types.StringType, mergedValues)
				diags.Append(listDiags...)
			} else {
				var emptyDiags diag.Diagnostics
				valuesVal, emptyDiags = types.ListValue(types.StringType, []attr.Value{})
				diags.Append(emptyDiags...)
			}

			// Normalize alias types and IDs to preserve user's configured value.
			// E.g. user configures "allocation_rule", API returns "attribution" — preserve user's value.
			// Without a prior element, both get the current spelling.
			scopeType := normalizeDimensionsType(string(scope.Type), priorString(existingScopeTypes, i))
			scopeID := normalizeDimensionsID(scope.Id, priorString(existingScopeIDs, i), string(scope.Type), priorString(existingScopeTypes, i))

			// The API does not reliably echo includeNull — it returns false as a default
			// regardless of the value sent. Always prefer the plan/state value when available.
			// The API response is only used as a fallback (e.g., during ImportState when there
			// is no prior plan/state).
			includeNullVal := target.filterBool(scope.IncludeNull, existingScopeIncludeNull, i)

			// The API may not reliably echo caseInsensitive — always prefer the plan/state
			// value when available.
			caseInsensitiveVal := target.filterBool(scope.CaseInsensitive, existingScopeCaseInsensitive, i)

			scopeAttrs := map[string]attr.Value{
				"case_insensitive": caseInsensitiveVal,
				"id":               types.StringValue(scopeID),
				"include_null":     includeNullVal,
				"inverse":          types.BoolPointerValue(scope.Inverse),
				"mode":             types.StringPointerValue((*string)(scope.Mode)),
				"type":             types.StringValue(scopeType),
				"values":           valuesVal,
			}
			var d diag.Diagnostics
			scopesList[i], d = resource_alert.NewScopesValue(resource_alert.ScopesValue{}.AttributeTypes(ctx), scopeAttrs)
			diags.Append(d...)
		}
		var listDiags diag.Diagnostics
		scopesVal, listDiags = types.ListValueFrom(ctx, resource_alert.ScopesValue{}.Type(ctx), scopesList)
		diags.Append(listDiags...)
	} else {
		// Return empty list for nil to avoid inconsistent result if user sets []
		emptyScopes, emptyDiags := types.ListValueFrom(ctx, resource_alert.ScopesValue{}.Type(ctx), []resource_alert.ScopesValue{})
		diags.Append(emptyDiags...)
		scopesVal = emptyScopes
	}

	// Build metric value
	metricAttrs := map[string]attr.Value{
		"type":  types.StringValue(config.Metric.Type),
		"value": types.StringValue(config.Metric.Value),
	}
	metricVal, d := resource_alert.NewMetricValue(resource_alert.MetricValue{}.AttributeTypes(ctx), metricAttrs)
	diags.Append(d...)

	var ignoreValuesRangeVal resource_alert.IgnoreValuesRangeValue
	if ivr := nullableToPointer(config.IgnoreValuesRange); ivr != nil {
		var ivrDiags diag.Diagnostics
		ignoreValuesRangeVal, ivrDiags = resource_alert.NewIgnoreValuesRangeValue(
			resource_alert.IgnoreValuesRangeValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"lower_bound": float64Decimal(ivr.LowerBound),
				"upper_bound": float64Decimal(ivr.UpperBound),
			},
		)
		diags.Append(ivrDiags...)
	} else {
		ignoreValuesRangeVal = resource_alert.NewIgnoreValuesRangeValueNull()
	}

	// Build config value
	configAttrs := map[string]attr.Value{
		"condition":           types.StringPointerValue((*string)(config.Condition)),
		"currency":            types.StringPointerValue((*string)(config.Currency)),
		"data_source":         types.StringPointerValue((*string)(config.DataSource)),
		"evaluate_for_each":   types.StringPointerValue(config.EvaluateForEach),
		"ignore_values_range": ignoreValuesRangeVal,
		"metric":              metricVal,
		"operator":            types.StringValue(string(config.Operator)),
		"scopes":              scopesVal,
		"time_interval":       types.StringValue(string(config.TimeInterval)),
		"value":               float64Decimal(config.Value),
	}

	configVal, d := resource_alert.NewConfigValue(resource_alert.ConfigValue{}.AttributeTypes(ctx), configAttrs)
	diags.Append(d...)

	return configVal, diags
}

// normalizeSlackChannelShared normalizes the API's Slack channel shared pointer to a types.Bool.
// The API omits shared (nil) for workspace channels, which normalizes to false to match schema semantics.
func normalizeSlackChannelShared(shared *bool) types.Bool {
	if shared != nil {
		return types.BoolValue(*shared)
	}
	return types.BoolValue(false)
}

// normalizeSlackChannelWorkspace normalizes the API's Slack channel workspace pointer to a types.String.
// The API returns an empty string ("") for shared channels, which normalizes to null to match schema semantics.
func normalizeSlackChannelWorkspace(workspace *string) types.String {
	if workspace != nil && *workspace != "" {
		return types.StringValue(*workspace)
	}
	return types.StringNull()
}
