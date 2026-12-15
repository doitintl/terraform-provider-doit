package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_budget"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// overlayBudgetComputedFields uses the two-phase overlay pattern to reconcile
// the Terraform plan with the API response after Create/Update.
//
// Phase 1 (Resolve): Build a fully-resolved state from the API response using
// mapBudgetToModel — the same mapping function used by Read/ImportState. This
// guarantees consistency between Create/Update and Read paths.
//
// Phase 2 (Overlay): Preserve known configuration, fill unknown values from
// the resolved copy and take stable computed fields from the API.
//
// This prevents "Provider produced inconsistent result" errors caused by the API
// normalizing user-provided values (e.g. stripping [Service N/A] sentinels,
// renaming alias types like allocation_rule → attribution).
//
// Used by: Create, Update
// NOT used by: Read, ImportState (which use populateState → mapBudgetToModel).
func overlayBudgetComputedFields(ctx context.Context, apiResp *models.BudgetAPI, plan *budgetResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	// Phase 1: Build fully-resolved state from API response.
	// Copy the plan so that mapBudgetToModel's sentinel restoration and alias
	// normalization can compare against user-configured values in the existing state.
	resolved := *plan
	diags.Append(mapBudgetToModel(ctx, apiResp, &resolved)...)
	if diags.HasError() {
		return diags
	}

	// Phase 2: Overlay known plan values on top of resolved state.

	// ── Computed-only fields ──
	plan.Id = resolved.Id
	plan.CreateTime = resolved.CreateTime
	// update_time, current_period_amount and the utilizations change over
	// time: ModifyPlan marks them unknown on every update, and a known plan
	// value is the stored one of a resource that is not being updated.
	if plan.UpdateTime.IsUnknown() {
		plan.UpdateTime = resolved.UpdateTime
	}
	if plan.CurrentPeriodAmount.IsUnknown() {
		plan.CurrentPeriodAmount = resolved.CurrentPeriodAmount
	}
	if plan.CurrentUtilization.IsUnknown() {
		plan.CurrentUtilization = resolved.CurrentUtilization
	}
	if plan.ForecastedUtilization.IsUnknown() {
		plan.ForecastedUtilization = resolved.ForecastedUtilization
	}

	// ── Optional+Computed scalar fields: only when Unknown ──
	if plan.AllowGrowth.IsUnknown() {
		plan.AllowGrowth = resolved.AllowGrowth
	}

	if plan.Amount.IsUnknown() {
		plan.Amount = resolved.Amount
	}

	if plan.DataSource.IsUnknown() {
		plan.DataSource = resolved.DataSource
	}

	if plan.EndPeriod.IsUnknown() {
		plan.EndPeriod = resolved.EndPeriod
	}

	if plan.Public.IsUnknown() {
		plan.Public = resolved.Public
	}

	// rollover: planned null when omitted (useNullForOmittedBudgetRollover).
	if plan.Rollover.IsUnknown() {
		plan.Rollover = resolved.Rollover
	}

	if plan.TimeInterval.IsUnknown() {
		plan.TimeInterval = resolved.TimeInterval
	}

	// ── List fields: resolve whole list when Unknown, overlay elements when Known ──

	if plan.Alerts.IsUnknown() {
		plan.Alerts = resolved.Alerts
	} else if !plan.Alerts.IsNull() {
		diags.Append(overlayListElements(ctx, &resolved.Alerts, &plan.Alerts, overlayBudgetAlert)...)
	}

	if plan.Collaborators.IsUnknown() {
		plan.Collaborators = resolved.Collaborators
	} else if !plan.Collaborators.IsNull() {
		diags.Append(overlayListElements(ctx, &resolved.Collaborators, &plan.Collaborators, overlayBudgetCollaborator)...)
	}

	if plan.Recipients.IsUnknown() {
		plan.Recipients = resolved.Recipients
	}

	if plan.RecipientsSlackChannels.IsUnknown() {
		plan.RecipientsSlackChannels = resolved.RecipientsSlackChannels
	} else if !plan.RecipientsSlackChannels.IsNull() {
		diags.Append(overlayListElements(ctx, &resolved.RecipientsSlackChannels, &plan.RecipientsSlackChannels, overlayBudgetSlackChannel)...)
	}

	// scopes is Required; only its Optional+Computed elements can be unknown.
	diags.Append(overlayListElements(ctx, &resolved.Scopes, &plan.Scopes, overlayBudgetScope)...)

	if plan.SeasonalAmounts.IsUnknown() {
		plan.SeasonalAmounts = resolved.SeasonalAmounts
	}

	return diags
}

// ── Budget list element overlay helpers ──
// Each helper resolves Unknown subfields from the resolved element.
// Known values are never touched — the user's plan is the source of truth.

func overlayBudgetAlert(_ context.Context, resolved, plan *resource_budget.AlertsValue) diag.Diagnostics {
	// percentage: Optional+Computed — resolve only when Unknown.
	if plan.Percentage.IsUnknown() {
		plan.Percentage = resolved.Percentage
	}
	// forecasted_date and triggered: Computed-only — always from resolved.
	plan.ForecastedDate = resolved.ForecastedDate
	plan.Triggered = resolved.Triggered
	return nil
}

func overlayBudgetCollaborator(_ context.Context, resolved, plan *resource_budget.CollaboratorsValue) diag.Diagnostics {
	if plan.Email.IsUnknown() {
		plan.Email = resolved.Email
	}
	if plan.Role.IsUnknown() {
		plan.Role = resolved.Role
	}
	return nil
}

func overlayBudgetSlackChannel(_ context.Context, resolved, plan *resource_budget.RecipientsSlackChannelsValue) diag.Diagnostics {
	if plan.CustomerId.IsUnknown() {
		plan.CustomerId = resolved.CustomerId
	}
	if plan.Name.IsUnknown() {
		plan.Name = resolved.Name
	}
	if plan.Shared.IsUnknown() {
		plan.Shared = resolved.Shared
	}
	if plan.RecipientsSlackChannelsType.IsUnknown() {
		plan.RecipientsSlackChannelsType = resolved.RecipientsSlackChannelsType
	}
	if plan.Workspace.IsUnknown() {
		plan.Workspace = resolved.Workspace
	}
	return nil
}

func overlayBudgetScope(_ context.Context, resolved, plan *resource_budget.ScopesValue) diag.Diagnostics {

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

// budgetRequestParts holds the request fragments that POST and PATCH share.
// The two request types differ only in which fields are required and in their
// per-type enum types, so the conversions that do not depend on either live here.
type budgetRequestParts struct {
	alerts        *[]models.BudgetCreateUpdateAlert
	collaborators *[]models.Collaborator
	recipients    *[]string
	slackChannels *[]models.SlackChannel
	scopes        []models.ExternalScopeFilter
	seasonal      *[]float64
	allowGrowth   *bool
	rollover      *models.BudgetRollover
}

func (plan *budgetResourceModel) toRequestParts(ctx context.Context, isUpdate bool) (parts budgetRequestParts, diags diag.Diagnostics) {
	if !plan.Alerts.IsNull() && !plan.Alerts.IsUnknown() {
		var alerts []resource_budget.AlertsValue
		diags.Append(plan.Alerts.ElementsAs(ctx, &alerts, false)...)
		if diags.HasError() {
			return parts, diags
		}

		reqAlerts := make([]models.BudgetCreateUpdateAlert, len(alerts))
		for i, alert := range alerts {
			reqAlerts[i] = models.BudgetCreateUpdateAlert{
				Percentage: alert.Percentage.ValueFloat64Pointer(),
			}
		}
		parts.alerts = &reqAlerts
	}

	if !plan.Collaborators.IsNull() && !plan.Collaborators.IsUnknown() {
		var collaborators []resource_budget.CollaboratorsValue
		diags.Append(plan.Collaborators.ElementsAs(ctx, &collaborators, false)...)
		if diags.HasError() {
			return parts, diags
		}

		reqCollaborators := make([]models.Collaborator, len(collaborators))
		for i, collaborator := range collaborators {
			reqCollaborators[i] = models.Collaborator{
				Email: collaborator.Email.ValueStringPointer(),
				Role:  new(models.CollaboratorRole(collaborator.Role.ValueString())),
			}
		}
		parts.collaborators = &reqCollaborators
	}

	if !plan.Recipients.IsNull() && !plan.Recipients.IsUnknown() {
		var recipients []string
		diags.Append(plan.Recipients.ElementsAs(ctx, &recipients, false)...)
		if diags.HasError() {
			return parts, diags
		}
		parts.recipients = &recipients
	}

	if !plan.RecipientsSlackChannels.IsNull() && !plan.RecipientsSlackChannels.IsUnknown() {
		var slackChannels []resource_budget.RecipientsSlackChannelsValue
		diags.Append(plan.RecipientsSlackChannels.ElementsAs(ctx, &slackChannels, false)...)
		if diags.HasError() {
			return parts, diags
		}

		reqSlackChannels := make([]models.SlackChannel, len(slackChannels))
		for i, channel := range slackChannels {
			reqSlackChannels[i] = models.SlackChannel{
				CustomerId: channel.CustomerId.ValueStringPointer(),
				Id:         channel.Id.ValueString(),
				Name:       channel.Name.ValueStringPointer(),
				Shared:     channel.Shared.ValueBoolPointer(),
				Workspace:  channel.Workspace.ValueStringPointer(),
				Type:       channel.RecipientsSlackChannelsType.ValueStringPointer(),
			}
		}
		parts.slackChannels = &reqSlackChannels
	}

	// scopes is Required, so it is known at apply time.
	var scopes []resource_budget.ScopesValue
	diags.Append(plan.Scopes.ElementsAs(ctx, &scopes, false)...)
	if diags.HasError() {
		return parts, diags
	}

	parts.scopes = make([]models.ExternalScopeFilter, len(scopes))
	for i, scope := range scopes {
		parts.scopes[i] = models.ExternalScopeFilter{
			CaseInsensitive: scope.CaseInsensitive.ValueBoolPointer(),
			Id:              scope.Id.ValueString(),
			IncludeNull:     scope.IncludeNull.ValueBoolPointer(),
			Inverse:         scope.Inverse.ValueBoolPointer(),
			Type:            models.ScopeDimensionsTypes(scope.ScopesType.ValueString()),
		}
		if !scope.Mode.IsNull() && !scope.Mode.IsUnknown() {
			parts.scopes[i].Mode = new(models.ExternalScopeFilterMode(scope.Mode.ValueString()))
		}
		if !scope.Values.IsNull() && !scope.Values.IsUnknown() {
			var values []string
			diags.Append(scope.Values.ElementsAs(ctx, &values, false)...)
			if diags.HasError() {
				return parts, diags
			}
			parts.scopes[i].Values = &values
		}
	}

	if !plan.SeasonalAmounts.IsNull() && !plan.SeasonalAmounts.IsUnknown() {
		var seasonalAmounts []float64
		diags.Append(plan.SeasonalAmounts.ElementsAs(ctx, &seasonalAmounts, false)...)
		if diags.HasError() {
			return parts, diags
		}
		parts.seasonal = &seasonalAmounts
	}

	parts.allowGrowth = plan.requestAllowGrowth(isUpdate)

	// A null rollover is left out here; toUpdateRequest turns it into a
	// disabled one.
	if !plan.Rollover.IsNull() && !plan.Rollover.IsUnknown() {
		parts.rollover = &models.BudgetRollover{
			Enabled: plan.Rollover.Enabled.ValueBool(),
			Limit:   plan.Rollover.Limit.ValueInt64(),
		}
	}

	return parts, diags
}

// requestAllowGrowth returns the allowGrowth to send, or nil to leave it out.
//
// The API checks growthPerPeriod against allowGrowth after merging the request
// into the stored budget. Create turns growth on for a rate above 0 when
// allowGrowth is omitted, but an update never does: it keeps the stored
// allowGrowth, and a rate above 0 next to a stored false is a 400. An omitted
// allow_growth plans as unknown on an update that changes something else, so
// the rate decides, as it does on create. A fixed budget cannot have growth,
// and a switch to fixed must turn it off in the same request.
func (plan *budgetResourceModel) requestAllowGrowth(isUpdate bool) *bool {
	if !plan.AllowGrowth.IsNull() && !plan.AllowGrowth.IsUnknown() {
		return plan.AllowGrowth.ValueBoolPointer()
	}
	// growth_per_period has a schema default and type is Required, so both are
	// known here.
	if plan.GrowthPerPeriod.ValueFloat64() > 0 {
		return new(true)
	}
	if isUpdate && plan.Type.ValueString() == "fixed" {
		return new(false)
	}
	return nil
}

// toCreateRequest converts the Terraform model to the API BudgetCreateRequest.
// name, currency, type, start_period and scopes are Required in the schema, so
// they are copied unconditionally.
func (plan *budgetResourceModel) toCreateRequest(ctx context.Context) (req models.BudgetCreateRequest, diags diag.Diagnostics) {
	parts, d := plan.toRequestParts(ctx, false)
	diags.Append(d...)
	if diags.HasError() {
		return req, diags
	}

	req.Alerts = parts.alerts
	req.Collaborators = parts.collaborators
	req.Recipients = parts.recipients
	req.RecipientsSlackChannels = parts.slackChannels
	req.Scopes = parts.scopes
	req.SeasonalAmounts = parts.seasonal
	req.AllowGrowth = parts.allowGrowth
	req.Rollover = parts.rollover

	req.Name = plan.Name.ValueString()
	req.Currency = models.Currency(plan.Currency.ValueString())
	req.Type = plan.Type.ValueString()
	req.StartPeriod = plan.StartPeriod.ValueInt64()

	if !plan.Amount.IsNull() && !plan.Amount.IsUnknown() {
		req.Amount = plan.Amount.ValueFloat64Pointer()
	}
	if !plan.DataSource.IsNull() && !plan.DataSource.IsUnknown() {
		req.DataSource = new(models.CloudAnalyticsBudgetDataSource(plan.DataSource.ValueString()))
	}
	req.Description = plan.Description.ValueStringPointer()
	if !plan.EndPeriod.IsNull() && !plan.EndPeriod.IsUnknown() {
		req.EndPeriod = plan.EndPeriod.ValueInt64Pointer()
	}
	req.GrowthPerPeriod = plan.GrowthPerPeriod.ValueFloat64Pointer()
	if !plan.Metric.IsNull() {
		req.Metric = new(models.BudgetCreateRequestMetric(plan.Metric.ValueString()))
	}
	if !plan.Public.IsNull() && !plan.Public.IsUnknown() {
		req.Public = new(models.BudgetCreateRequestPublic(plan.Public.ValueString()))
	}
	if !plan.TimeInterval.IsNull() && !plan.TimeInterval.IsUnknown() {
		req.TimeInterval = plan.TimeInterval.ValueStringPointer()
	}
	req.UsePrevSpend = plan.UsePrevSpend.ValueBoolPointer()

	return req, diags
}

// toUpdateRequest converts the Terraform model to the API BudgetUpdateRequest.
// The plan is always sent in full: PATCH only changes supplied fields, and every
// Required attribute is known in the plan. Unknown Optional+Computed values are
// left out, which keeps them unchanged: amount is unknown on a seasonal budget
// whose configuration omits it, and the API rejects any amount there. Update
// then drops the unchanged parts the API authorizes per caller
// (omitUnchangedBudgetUpdateParts).
func (plan *budgetResourceModel) toUpdateRequest(ctx context.Context) (req models.BudgetUpdateRequest, diags diag.Diagnostics) {
	parts, d := plan.toRequestParts(ctx, true)
	diags.Append(d...)
	if diags.HasError() {
		return req, diags
	}

	req.Alerts = parts.alerts
	req.Collaborators = parts.collaborators
	req.Recipients = parts.recipients
	req.RecipientsSlackChannels = parts.slackChannels
	req.Scopes = &parts.scopes
	req.SeasonalAmounts = parts.seasonal
	req.AllowGrowth = parts.allowGrowth
	req.Rollover = parts.rollover
	// A null rollover means the block is omitted, which disables rollover. The
	// API has no null for it and keeps the stored rollover when it is left out.
	if plan.Rollover.IsNull() {
		req.Rollover = &models.BudgetRollover{Enabled: false, Limit: 0}
	}

	req.Name = plan.Name.ValueStringPointer()
	req.Currency = new(models.Currency(plan.Currency.ValueString()))
	req.Type = plan.Type.ValueStringPointer()
	req.StartPeriod = plan.StartPeriod.ValueInt64Pointer()

	if !plan.Amount.IsNull() && !plan.Amount.IsUnknown() {
		req.Amount = plan.Amount.ValueFloat64Pointer()
	}
	if !plan.DataSource.IsNull() && !plan.DataSource.IsUnknown() {
		req.DataSource = new(models.CloudAnalyticsBudgetDataSource(plan.DataSource.ValueString()))
	}
	req.Description = plan.Description.ValueStringPointer()
	if !plan.EndPeriod.IsNull() && !plan.EndPeriod.IsUnknown() {
		req.EndPeriod = plan.EndPeriod.ValueInt64Pointer()
	}
	req.GrowthPerPeriod = plan.GrowthPerPeriod.ValueFloat64Pointer()
	if !plan.Metric.IsNull() {
		req.Metric = new(models.BudgetUpdateRequestMetric(plan.Metric.ValueString()))
	}
	if !plan.Public.IsNull() && !plan.Public.IsUnknown() {
		req.Public = new(models.BudgetUpdateRequestPublic(plan.Public.ValueString()))
	}
	if !plan.TimeInterval.IsNull() && !plan.TimeInterval.IsUnknown() {
		req.TimeInterval = plan.TimeInterval.ValueStringPointer()
	}
	req.UsePrevSpend = plan.UsePrevSpend.ValueBoolPointer()

	return req, diags
}

// omitUnchangedBudgetUpdateParts leaves collaborators and public out of an
// update request when the plan holds the stored value. The API authorizes these
// two parts per caller: only the owner can change the owner, and only the
// owner, an editor collaborator or a Cloud Analytics admin can change public.
// Leaving an unchanged part out keeps the stored value and keeps a caller that
// may not change it (a service account is never the owner) from being judged on
// it. Both request fields are omitempty pointers, so nil drops them.
//
// Collaborators compare in order, as the API does: the first entry for an email
// decides its role. A reordered list is a change and is sent.
func omitUnchangedBudgetUpdateParts(req *models.BudgetUpdateRequest, plan, state *budgetResourceModel) {
	if plan.Collaborators.Equal(state.Collaborators) {
		req.Collaborators = nil
	}
	if plan.Public.Equal(state.Public) {
		req.Public = nil
	}
}

// recipientsInPriorOrder returns the prior recipients when they have the same
// members as the API's, counting duplicates, and the API's otherwise. The API
// compares recipients as a set and writes nothing for a reordered list
// (omni#75520), so it keeps returning the stored order; mapping that order
// would plan the reordered configuration again on every run. A real change
// and an import (no prior) take the API order.
func recipientsInPriorOrder(prior types.List, api []string) []string {
	if prior.IsNull() || prior.IsUnknown() || len(prior.Elements()) != len(api) {
		return api
	}
	counts := make(map[string]int, len(api))
	for _, email := range api {
		counts[email]++
	}
	ordered := make([]string, 0, len(api))
	for _, elem := range prior.Elements() {
		s, ok := elem.(types.String)
		if !ok || s.IsNull() || s.IsUnknown() {
			return api
		}
		email := s.ValueString()
		if counts[email] == 0 {
			return api
		}
		counts[email]--
		ordered = append(ordered, email)
	}
	return ordered
}

// populateState fetches the budget from the API and populates the state.
func (r *budgetResource) populateState(ctx context.Context, state *budgetResourceModel) (diags diag.Diagnostics) {
	// Get refreshed budget value from API
	budgetResp, err := r.client.GetBudgetWithResponse(ctx, state.Id.ValueString())
	if err != nil {
		diags.AddError(
			"Error Reading Budget",
			"Could not read budget ID "+state.Id.ValueString()+": "+err.Error(),
		)
		return
	}

	// Handle externally deleted resource - remove from state
	if budgetResp.StatusCode() == 404 {
		state.Id = types.StringNull()
		return
	}

	// Check for successful response
	if budgetResp.StatusCode() != 200 {
		diags.AddError(
			"Error Reading Budget",
			fmt.Sprintf("Unexpected status code %d for budget ID %s: %s",
				budgetResp.StatusCode(), state.Id.ValueString(), string(budgetResp.Body)),
		)
		return
	}

	resp := budgetResp.JSON200
	if resp == nil {
		diags.AddError(
			"Error Reading DoiT Budget",
			"Received empty response body for budget ID "+state.Id.ValueString(),
		)
		return
	}

	return mapBudgetToModel(ctx, resp, state)
}

func budgetAttrTypes(ctx context.Context) map[string]attr.Type {
	return schemaAttrTypes(resource_budget.BudgetResourceSchema(ctx).Attributes)
}

// budgetTerraformValue maps a data source read without prior resource state.
func budgetTerraformValue(ctx context.Context, apiResp *models.BudgetAPI, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model budgetResourceModel
	diags := mapBudgetToModelFor(ctx, apiResp, &model, dataSourceMapping)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model.BudgetModel, attrTypes)
	diags.Append(d...)
	return tv, diags
}

// mapBudgetToModel refreshes the full resource state on Read, including after
// import. Create and Update must use overlayBudgetComputedFields, which calls
// this mapper on a copy of the plan. Writing that copy directly to state would
// let API normalization overwrite known planned values.
func mapBudgetToModel(ctx context.Context, resp *models.BudgetAPI, state *budgetResourceModel) diag.Diagnostics {
	return mapBudgetToModelFor(ctx, resp, state, resourceMapping)
}

// mapBudgetToModelFor uses target to distinguish resource defaults from API
// values. For example, an omitted metric becomes "cost" on a resource and
// stays null on a data source, even when both start with an empty model.
func mapBudgetToModelFor(ctx context.Context, resp *models.BudgetAPI, state *budgetResourceModel, target mappingTarget) (diags diag.Diagnostics) {
	if resp == nil {
		diags.AddError(
			"Error converting budget API response to Terraform model",
			"Received nil response body for budget",
		)
		return diags
	}
	state.Id = types.StringPointerValue(resp.Id)

	// Convert alerts with computed fields (forecasted_date, triggered)
	if resp.Alerts != nil && len(*resp.Alerts) > 0 {
		alertsList := make([]resource_budget.AlertsValue, len(*resp.Alerts))
		for i, alert := range *resp.Alerts {
			alertAttrs := map[string]attr.Value{
				"forecasted_date": types.Int64PointerValue(alert.ForecastedDate),
				"percentage":      float64DecimalPointer(alert.Percentage),
				"triggered":       types.BoolPointerValue(alert.Triggered),
			}
			var d diag.Diagnostics
			alertsList[i], d = resource_budget.NewAlertsValue(resource_budget.AlertsValue{}.AttributeTypes(ctx), alertAttrs)
			diags.Append(d...)
		}
		alertsListValue, d := types.ListValueFrom(ctx, resource_budget.AlertsValue{}.Type(ctx), alertsList)
		diags.Append(d...)
		state.Alerts = alertsListValue
	} else {
		// API returned nil or empty slice - return empty list to avoid inconsistent result if user sets [].
		// Pattern B: Normalize to empty list for user-configurable attributes.
		emptyAlerts, d := types.ListValueFrom(ctx, resource_budget.AlertsValue{}.Type(ctx), []resource_budget.AlertsValue{})
		diags.Append(d...)
		state.Alerts = emptyAlerts
	}

	if resp.AllowGrowth != nil {
		state.AllowGrowth = types.BoolValue(*resp.AllowGrowth)
	} else if target == dataSourceMapping {
		state.AllowGrowth = types.BoolNull()
	} else {
		state.AllowGrowth = types.BoolValue(false)
	}

	// The API omits amount for seasonal and previous-spend budgets; current_period_amount holds
	// the amount of the current period for every budget.
	state.Amount = float64DecimalPointer(resp.Amount)
	state.CurrentPeriodAmount = float64DecimalPointer(resp.CurrentPeriodAmount)

	// Convert collaborators
	if resp.Collaborators != nil && len(*resp.Collaborators) > 0 {
		collaboratorsList := make([]resource_budget.CollaboratorsValue, len(*resp.Collaborators))
		for i, collab := range *resp.Collaborators {
			collabAttrs := map[string]attr.Value{
				"email": types.StringPointerValue(collab.Email),
				"role":  types.StringPointerValue((*string)(collab.Role)),
			}
			var d diag.Diagnostics
			collaboratorsList[i], d = resource_budget.NewCollaboratorsValue(resource_budget.CollaboratorsValue{}.AttributeTypes(ctx), collabAttrs)
			diags.Append(d...)
		}
		collaboratorsListValue, d := types.ListValueFrom(ctx, resource_budget.CollaboratorsValue{}.Type(ctx), collaboratorsList)
		diags.Append(d...)
		state.Collaborators = collaboratorsListValue
	} else {
		// Return empty list for nil to avoid inconsistent result if user sets []
		emptyCollabs, d := types.ListValueFrom(ctx, resource_budget.CollaboratorsValue{}.Type(ctx), []resource_budget.CollaboratorsValue{})
		diags.Append(d...)
		state.Collaborators = emptyCollabs
	}

	state.Currency = types.StringValue(string(resp.Currency))
	state.DataSource = types.StringPointerValue((*string)(resp.DataSource))
	if resp.Description != nil {
		state.Description = types.StringValue(*resp.Description)
	} else if target == dataSourceMapping {
		state.Description = types.StringNull()
	} else {
		state.Description = types.StringValue("")
	}

	if resp.EndPeriod != nil && *resp.EndPeriod > 0 {
		state.EndPeriod = types.Int64PointerValue(resp.EndPeriod)
	} else {
		state.EndPeriod = types.Int64Null()
	}

	if resp.GrowthPerPeriod != nil {
		state.GrowthPerPeriod = float64Decimal(*resp.GrowthPerPeriod)
	} else if target == dataSourceMapping {
		state.GrowthPerPeriod = types.Float64Null()
	} else {
		state.GrowthPerPeriod = float64Decimal(0)
	}
	if resp.Metric != nil {
		state.Metric = types.StringValue(*resp.Metric)
	} else if target == dataSourceMapping {
		state.Metric = types.StringNull()
	} else {
		state.Metric = types.StringValue("cost")
	}
	state.Name = types.StringValue(resp.Name)

	if resp.Public != nil && *resp.Public != "" {
		state.Public = types.StringValue(string(*resp.Public))
	} else {
		state.Public = types.StringNull()
	}

	var d diag.Diagnostics
	state.Rollover, d = mapBudgetRollover(ctx, resp.Rollover, state.Rollover, target)
	diags.Append(d...)

	// Convert recipients list
	if resp.Recipients != nil {
		recipientsList, listDiags := types.ListValueFrom(ctx, types.StringType, recipientsInPriorOrder(state.Recipients, *resp.Recipients))
		diags.Append(listDiags...)
		state.Recipients = recipientsList
	} else {
		// Return empty list for nil to avoid inconsistent result if user sets []
		var emptyDiags diag.Diagnostics
		state.Recipients, emptyDiags = types.ListValue(types.StringType, []attr.Value{})
		diags.Append(emptyDiags...)
	}

	// Convert recipients_slack_channels
	if resp.RecipientsSlackChannels != nil && len(*resp.RecipientsSlackChannels) > 0 {
		slackChannelsList := make([]resource_budget.RecipientsSlackChannelsValue, len(*resp.RecipientsSlackChannels))
		for i, slack := range *resp.RecipientsSlackChannels {
			slackAttrs := map[string]attr.Value{
				"customer_id": types.StringPointerValue(slack.CustomerId),
				"id":          types.StringValue(slack.Id),
				"name":        types.StringPointerValue(slack.Name),
				"shared":      types.BoolPointerValue(slack.Shared),
				"type":        types.StringPointerValue(slack.Type),
				"workspace":   types.StringPointerValue(slack.Workspace),
			}
			var d diag.Diagnostics
			slackChannelsList[i], d = resource_budget.NewRecipientsSlackChannelsValue(resource_budget.RecipientsSlackChannelsValue{}.AttributeTypes(ctx), slackAttrs)
			diags.Append(d...)
		}
		slackChannelsListValue, d := types.ListValueFrom(ctx, resource_budget.RecipientsSlackChannelsValue{}.Type(ctx), slackChannelsList)
		diags.Append(d...)
		state.RecipientsSlackChannels = slackChannelsListValue
	} else {
		// Return empty list for nil to avoid inconsistent result if user sets []
		emptyChannels, d := types.ListValueFrom(ctx, resource_budget.RecipientsSlackChannelsValue{}.Type(ctx), []resource_budget.RecipientsSlackChannelsValue{})
		diags.Append(d...)
		state.RecipientsSlackChannels = emptyChannels
	}

	var scopeDiags diag.Diagnostics
	state.Scopes, scopeDiags = budgetScopesValue(ctx, resp.Scopes, state.Scopes, target)
	diags.Append(scopeDiags...)

	// Convert seasonal_amounts list
	if resp.SeasonalAmounts != nil {
		seasonalAmountsList, listDiags := float64DecimalList(*resp.SeasonalAmounts)
		diags.Append(listDiags...)
		state.SeasonalAmounts = seasonalAmountsList
	} else {
		// Return empty list for nil to avoid inconsistent result if user sets []
		var emptyDiags diag.Diagnostics
		state.SeasonalAmounts, emptyDiags = types.ListValue(types.Float64Type, []attr.Value{})
		diags.Append(emptyDiags...)
	}

	state.StartPeriod = types.Int64Value(resp.StartPeriod)
	state.TimeInterval = types.StringValue(resp.TimeInterval)
	state.Type = types.StringValue(resp.Type)
	if resp.UsePrevSpend != nil {
		state.UsePrevSpend = types.BoolValue(*resp.UsePrevSpend)
	} else if target == dataSourceMapping {
		state.UsePrevSpend = types.BoolNull()
	} else {
		state.UsePrevSpend = types.BoolValue(false)
	}

	// Populate read-only fields
	state.CreateTime = types.Int64PointerValue(resp.CreateTime)
	state.UpdateTime = types.Int64PointerValue(resp.UpdateTime)
	state.CurrentUtilization = float64DecimalPointer(resp.CurrentUtilization)
	state.ForecastedUtilization = float64DecimalPointer(resp.ForecastedUtilization)

	return diags
}

// mapBudgetRollover maps the rollover of an API budget. The API returns a
// disabled rollover ({enabled: false, limit: 0}) for every budget that does
// not use it. Because the leaves of rollover are Required, Terraform plans to
// remove a stored rollover that the configuration omits, so a disabled one is
// kept out of state unless the prior state (or plan) already holds a rollover:
// that is a configured one, such as {enabled = false, limit = 3}, and is
// mapped as returned. An enabled rollover is always mapped, so one enabled
// outside Terraform shows up as a change. Data sources always expose the
// returned object, including a disabled rollover.
func mapBudgetRollover(ctx context.Context, apiRollover *models.BudgetRollover, prior resource_budget.RolloverValue, target mappingTarget) (resource_budget.RolloverValue, diag.Diagnostics) {
	if apiRollover == nil {
		return resource_budget.NewRolloverValueNull(), nil
	}
	if target == resourceMapping && !apiRollover.Enabled && (prior.IsNull() || prior.IsUnknown()) {
		return resource_budget.NewRolloverValueNull(), nil
	}
	return resource_budget.NewRolloverValue(resource_budget.RolloverValue{}.AttributeTypes(ctx), map[string]attr.Value{
		"enabled": types.BoolValue(apiRollover.Enabled),
		"limit":   types.Int64Value(apiRollover.Limit),
	})
}

// budgetScopesValue also maps the scopes in budget list summaries.
func budgetScopesValue(ctx context.Context, scopes []models.ExternalConfigFilter, prior types.List, target mappingTarget) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	// Convert scopes list
	if len(scopes) > 0 {
		// Extract existing scope types, IDs, and includeNull from state for alias normalization
		// and preserving user-configured values the API does not echo back.
		// When called from Create/Update, state already contains the user's plan values
		// (e.g. "allocation_rule"), while the API returns canonical names ("attribution").
		var existingScopeTypes []string
		var existingScopeIDs []string
		var existingScopeIncludeNull []*bool
		var existingScopeCaseInsensitive []*bool
		var existingScopeValues []types.List
		if !prior.IsNull() && !prior.IsUnknown() {
			var existingScopes []resource_budget.ScopesValue
			if d := prior.ElementsAs(ctx, &existingScopes, false); !d.HasError() {
				for _, es := range existingScopes {
					existingScopeTypes = append(existingScopeTypes, es.ScopesType.ValueString())
					existingScopeIDs = append(existingScopeIDs, es.Id.ValueString())
					existingScopeIncludeNull = append(existingScopeIncludeNull, es.IncludeNull.ValueBoolPointer())
					existingScopeCaseInsensitive = append(existingScopeCaseInsensitive, es.CaseInsensitive.ValueBoolPointer())
					existingScopeValues = append(existingScopeValues, es.Values)
				}
			}
		}

		scopesList := make([]resource_budget.ScopesValue, len(scopes))
		for i, scope := range scopes {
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
			scopesList[i], d = resource_budget.NewScopesValue(resource_budget.ScopesValue{}.AttributeTypes(ctx), scopeAttrs)
			diags.Append(d...)
		}
		result, d := types.ListValueFrom(ctx, resource_budget.ScopesValue{}.Type(ctx), scopesList)
		diags.Append(d...)
		return result, diags
	}
	return types.ListValueFrom(ctx, resource_budget.ScopesValue{}.Type(ctx), []resource_budget.ScopesValue{})
}
