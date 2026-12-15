package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_customer_notification"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

type customerNotificationResourceModel struct {
	resource_customer_notification.CustomerNotificationModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

// populateState fetches the notification from the API and populates the Terraform state.
// On 404, state.Id is set to null to signal Terraform to remove the resource from state.
func (r *customerNotificationResource) populateState(ctx context.Context, state *customerNotificationResourceModel) diag.Diagnostics {
	id := state.Id.ValueString()

	getResp, err := r.client.GetCustomerNotificationWithResponse(ctx, id)
	if err != nil {
		return diag.Diagnostics{
			diag.NewErrorDiagnostic("Error Reading Customer Notification", fmt.Sprintf("Could not read notification %s: %s", id, err)),
		}
	}

	if getResp.StatusCode() == 404 {
		state.Id = types.StringNull()
		return nil
	}

	if getResp.StatusCode() != 200 {
		return diag.Diagnostics{
			diag.NewErrorDiagnostic("Error Reading Customer Notification", fmt.Sprintf("Unexpected status code %d for notification %s: %s", getResp.StatusCode(), id, string(getResp.Body))),
		}
	}

	if getResp.JSON200 == nil {
		return diag.Diagnostics{
			diag.NewErrorDiagnostic("Error Reading Customer Notification", fmt.Sprintf("Received empty response body for notification %s", id)),
		}
	}

	return mapCustomerNotificationToModel(ctx, getResp.JSON200, state)
}

func customerNotificationAttrTypes(ctx context.Context) map[string]attr.Type {
	return schemaAttrTypes(resource_customer_notification.CustomerNotificationResourceSchema(ctx).Attributes)
}

// customerNotificationTerraformValue maps a read for either data source without prior resource state.
func customerNotificationTerraformValue(ctx context.Context, apiResp *models.CustomerNotification, attrTypes map[string]attr.Type) (tftypes.Value, diag.Diagnostics) {
	var model customerNotificationResourceModel
	diags := mapCustomerNotificationToModel(ctx, apiResp, &model)
	if diags.HasError() {
		return tftypes.Value{}, diags
	}
	tv, d := generatedModelTerraformValue(ctx, model.CustomerNotificationModel, attrTypes)
	diags.Append(d...)
	return tv, diags
}

// mapCustomerNotificationToModel maps the API response to the Terraform model.
func mapCustomerNotificationToModel(ctx context.Context, resp *models.CustomerNotification, state *customerNotificationResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	state.Id = types.StringPointerValue(nullableToPointer(resp.Id))
	state.Name = types.StringValue(resp.Name)
	state.CreateTime = nullableTimeToString(resp.CreateTime)
	state.UpdateTime = nullableTimeToString(resp.UpdateTime)
	state.Etag = types.StringPointerValue(nullableToPointer(resp.Etag))

	destinations, d := buildCustomerNotificationDestinations(ctx, resp.Destinations, state.Destinations)
	diags.Append(d...)
	state.Destinations = destinations

	settings, d := buildCustomerNotificationSettings(ctx, &resp.Settings, state.Settings.CostAnomalies)
	diags.Append(d...)
	state.Settings = settings

	return diags
}

// buildCustomerNotificationDestinations maps the destinations object. prior is
// the value currently in state: the API lowercases emails, so an email keeps the
// prior spelling when it only differs in case.
func buildCustomerNotificationDestinations(ctx context.Context, destinations models.CustomerNotificationDestinations, prior resource_customer_notification.DestinationsValue) (resource_customer_notification.DestinationsValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	priorEmails := []string{}
	if !prior.Emails.IsNull() && !prior.Emails.IsUnknown() {
		diags.Append(prior.Emails.ElementsAs(ctx, &priorEmails, false)...)
	}
	emails := make([]string, len(destinations.Emails))
	for i, email := range destinations.Emails {
		emails[i] = preserveCustomerNotificationEmail(priorEmails, i, string(email))
	}

	emailList, d := types.ListValueFrom(ctx, types.StringType, emails)
	diags.Append(d...)
	slackList, d := types.ListValueFrom(ctx, types.StringType, nonNilStrings(destinations.SlackChannels))
	diags.Append(d...)
	teamsList, d := types.ListValueFrom(ctx, types.StringType, nonNilStrings(destinations.TeamsChannels))
	diags.Append(d...)

	v, d := resource_customer_notification.NewDestinationsValue(
		resource_customer_notification.DestinationsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"emails":         emailList,
			"slack_channels": slackList,
			"teams_channels": teamsList,
		},
	)
	diags.Append(d...)

	return v, diags
}

// buildCustomerNotificationSettings maps the subscribed types. prior is the
// cost-anomaly value currently in state; it only decides how amounts are spelled.
func buildCustomerNotificationSettings(ctx context.Context, s *models.CustomerNotificationSettings, prior resource_customer_notification.CostAnomaliesValue) (resource_customer_notification.SettingsValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	attrTypes := resource_customer_notification.SettingsValue{}.AttributeTypes(ctx)
	objects, d := notificationSettingsObjects(ctx, customerNotificationSettingsSource(s))
	diags.Append(d...)
	values, d := notificationSettingsValues(ctx, attrTypes, objects)
	diags.Append(d...)

	costAnomalies, d := buildCustomerNotificationCostAnomalies(ctx, s.CostAnomalies, prior)
	diags.Append(d...)
	values["cost_anomalies"] = costAnomalies

	if diags.HasError() {
		return resource_customer_notification.NewSettingsValueNull(), diags
	}

	settings, d := resource_customer_notification.NewSettingsValue(attrTypes, values)
	diags.Append(d...)

	return settings, diags
}

// buildCustomerNotificationCostAnomalies maps the cost-anomaly settings; nil
// (not subscribed) maps to null.
func buildCustomerNotificationCostAnomalies(ctx context.Context, ca *models.CostAnomalySettings, prior resource_customer_notification.CostAnomaliesValue) (resource_customer_notification.CostAnomaliesValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	if ca == nil {
		return resource_customer_notification.NewCostAnomaliesValueNull(), diags
	}

	ids := []string{}
	if ca.Allocations.Ids != nil {
		ids = ca.Allocations.Ids
	}
	idList, d := types.ListValueFrom(ctx, types.StringType, ids)
	diags.Append(d...)
	allocations, d := resource_customer_notification.NewAllocationsValue(
		resource_customer_notification.AllocationsValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"ids":  idList,
			"mode": types.StringValue(string(ca.Allocations.Mode)),
		},
	)
	diags.Append(d...)

	minExcessCost, d := resource_customer_notification.NewMinExcessCostValue(
		resource_customer_notification.MinExcessCostValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"amount":   preserveCostAnomalyAmount(prior.MinExcessCost.Amount, ca.MinExcessCost.Amount),
			"currency": types.StringValue(ca.MinExcessCost.Currency),
		},
	)
	diags.Append(d...)

	repeat, d := buildCustomerNotificationRepeat(ctx, ca.Repeat, prior.Repeat)
	diags.Append(d...)

	costAnomalies, d := resource_customer_notification.NewCostAnomaliesValue(
		resource_customer_notification.CostAnomaliesValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"allocations":     allocations,
			"min_excess_cost": minExcessCost,
			"min_severity":    types.StringValue(string(ca.MinSeverity)),
			"repeat":          repeat,
		},
	)
	diags.Append(d...)

	return costAnomalies, diags
}

func buildCustomerNotificationRepeat(ctx context.Context, repeat *models.CostAnomalyRepeat, prior resource_customer_notification.RepeatValue) (resource_customer_notification.RepeatValue, diag.Diagnostics) {
	var diags diag.Diagnostics

	// The API omits repeat when no resend control is set.
	if repeat == nil {
		return resource_customer_notification.NewRepeatValueNull(), diags
	}

	whenCostGrows := resource_customer_notification.NewWhenCostGrowsValueNull()
	if wcg := repeat.WhenCostGrows; wcg != nil {
		minIncrease := resource_customer_notification.NewMinIncreaseValueNull()
		if wcg.MinIncrease != nil {
			var d diag.Diagnostics
			minIncrease, d = resource_customer_notification.NewMinIncreaseValue(
				resource_customer_notification.MinIncreaseValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"amount":   preserveCostAnomalyAmount(prior.WhenCostGrows.MinIncrease.Amount, wcg.MinIncrease.Amount),
					"currency": types.StringValue(wcg.MinIncrease.Currency),
				},
			)
			diags.Append(d...)
		}

		match := types.StringNull()
		if wcg.Match != nil {
			match = types.StringValue(string(*wcg.Match))
		}

		var d diag.Diagnostics
		whenCostGrows, d = resource_customer_notification.NewWhenCostGrowsValue(
			resource_customer_notification.WhenCostGrowsValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"match":            match,
				"min_increase":     minIncrease,
				"percent_increase": intPointerToInt64(wcg.PercentIncrease),
				"within_hours":     intPointerToInt64(wcg.WithinHours),
			},
		)
		diags.Append(d...)
	}

	v, d := resource_customer_notification.NewRepeatValue(
		resource_customer_notification.RepeatValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"every_hours":     intPointerToInt64(repeat.EveryHours),
			"when_cost_grows": whenCostGrows,
		},
	)
	diags.Append(d...)

	return v, diags
}

// overlayCustomerNotificationComputedFields applies the plan-first overlay for Create/Update.
func overlayCustomerNotificationComputedFields(ctx context.Context, apiResp *models.CustomerNotification, plan *customerNotificationResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	// Phase 1: Build fully-resolved state from API response.
	resolved := *plan
	diags.Append(mapCustomerNotificationToModel(ctx, apiResp, &resolved)...)
	if diags.HasError() {
		return diags
	}

	// Phase 2: Overlay Computed-only fields unconditionally from resolved.
	plan.Id = resolved.Id
	plan.CreateTime = resolved.CreateTime

	// update_time and etag: volatile, marked unknown on every update by ModifyPlan.
	if plan.UpdateTime.IsUnknown() {
		plan.UpdateTime = resolved.UpdateTime
	}
	if plan.Etag.IsUnknown() {
		plan.Etag = resolved.Etag
	}

	// name and destinations: Required — never touch. settings is Required,
	// but the repeat controls under it are Optional+Computed.
	if plan.Settings.IsUnknown() {
		plan.Settings = resolved.Settings
	} else if !plan.Settings.IsNull() {
		overlayCustomerNotificationSettings(ctx, &resolved.Settings, &plan.Settings)
	}

	return diags
}

// overlayCustomerNotificationSettings resolves the settings the plan leaves
// unknown. A type is unknown only while its configuration is; the filter lists
// of a type that is new in this plan are unknown when omitted.
func overlayCustomerNotificationSettings(ctx context.Context, resolved, plan *resource_customer_notification.SettingsValue) {
	if plan.CreditUtilization.IsUnknown() {
		plan.CreditUtilization = resolved.CreditUtilization
	}
	if plan.QuotaUtilization.IsUnknown() {
		plan.QuotaUtilization = resolved.QuotaUtilization
	}
	if plan.CloudIncidents.IsUnknown() {
		plan.CloudIncidents = resolved.CloudIncidents
	}
	if plan.NewSkuUsage.IsUnknown() {
		plan.NewSkuUsage = resolved.NewSkuUsage
	}
	if plan.MonthlyDigest.IsUnknown() {
		plan.MonthlyDigest = resolved.MonthlyDigest
	}
	if plan.ExpertInsights.IsUnknown() {
		plan.ExpertInsights = resolved.ExpertInsights
	}
	if plan.SavingsPlanApproval.IsUnknown() {
		plan.SavingsPlanApproval = resolved.SavingsPlanApproval
	}
	if plan.SavingsPlanPurchased.IsUnknown() {
		plan.SavingsPlanPurchased = resolved.SavingsPlanPurchased
	}
	if plan.CudApproval.IsUnknown() {
		plan.CudApproval = resolved.CudApproval
	}
	if plan.CudPurchased.IsUnknown() {
		plan.CudPurchased = resolved.CudPurchased
	}
	if plan.DataIntegrationSyncFailure.IsUnknown() {
		plan.DataIntegrationSyncFailure = resolved.DataIntegrationSyncFailure
	}
	if plan.DailyDigest.IsUnknown() {
		plan.DailyDigest = resolved.DailyDigest
	}
	if plan.WeeklyDigest.IsUnknown() {
		plan.WeeklyDigest = resolved.WeeklyDigest
	}
	if plan.NewInvoices.IsUnknown() {
		plan.NewInvoices = resolved.NewInvoices
	} else if !plan.NewInvoices.IsNull() {
		overlayCustomerNotificationNewInvoices(ctx, &resolved.NewInvoices, &plan.NewInvoices)
	}
	if plan.NewProformaInvoices.IsUnknown() {
		plan.NewProformaInvoices = resolved.NewProformaInvoices
	} else if !plan.NewProformaInvoices.IsNull() {
		overlayCustomerNotificationNewProformaInvoices(ctx, &resolved.NewProformaInvoices, &plan.NewProformaInvoices)
	}
	if plan.PaymentReminders.IsUnknown() {
		plan.PaymentReminders = resolved.PaymentReminders
	} else if !plan.PaymentReminders.IsNull() {
		overlayCustomerNotificationPaymentReminders(ctx, &resolved.PaymentReminders, &plan.PaymentReminders)
	}
	if plan.AwsBillingDataImport.IsUnknown() {
		plan.AwsBillingDataImport = resolved.AwsBillingDataImport
	} else if !plan.AwsBillingDataImport.IsNull() {
		overlayCustomerNotificationAwsBillingDataImport(ctx, &resolved.AwsBillingDataImport, &plan.AwsBillingDataImport)
	}
	if plan.Insights.IsUnknown() {
		plan.Insights = resolved.Insights
	} else if !plan.Insights.IsNull() {
		overlayCustomerNotificationInsights(ctx, &resolved.Insights, &plan.Insights)
	}
	if plan.CostAnomalies.IsUnknown() {
		plan.CostAnomalies = resolved.CostAnomalies
	} else if !plan.CostAnomalies.IsNull() {
		overlayCustomerNotificationCostAnomalies(ctx, &resolved.CostAnomalies, &plan.CostAnomalies)
	}
}

func overlayCustomerNotificationNewInvoices(_ context.Context, resolved, plan *resource_customer_notification.NewInvoicesValue) {
	if plan.BillingProfileIds.IsUnknown() {
		plan.BillingProfileIds = resolved.BillingProfileIds
	}
}

func overlayCustomerNotificationNewProformaInvoices(_ context.Context, resolved, plan *resource_customer_notification.NewProformaInvoicesValue) {
	if plan.BillingProfileIds.IsUnknown() {
		plan.BillingProfileIds = resolved.BillingProfileIds
	}
}

func overlayCustomerNotificationPaymentReminders(_ context.Context, resolved, plan *resource_customer_notification.PaymentRemindersValue) {
	if plan.BillingProfileIds.IsUnknown() {
		plan.BillingProfileIds = resolved.BillingProfileIds
	}
}

func overlayCustomerNotificationAwsBillingDataImport(_ context.Context, resolved, plan *resource_customer_notification.AwsBillingDataImportValue) {
	if plan.BillingProfileIds.IsUnknown() {
		plan.BillingProfileIds = resolved.BillingProfileIds
	}
}

func overlayCustomerNotificationInsights(_ context.Context, resolved, plan *resource_customer_notification.InsightsValue) {
	if plan.Pillars.IsUnknown() {
		plan.Pillars = resolved.Pillars
	}
	if plan.Severities.IsUnknown() {
		plan.Severities = resolved.Severities
	}
	if plan.Providers.IsUnknown() {
		plan.Providers = resolved.Providers
	}
}

func overlayCustomerNotificationCostAnomalies(ctx context.Context, resolved, plan *resource_customer_notification.CostAnomaliesValue) {
	if plan.Repeat.IsUnknown() {
		plan.Repeat = resolved.Repeat
	} else if !plan.Repeat.IsNull() {
		overlayCustomerNotificationRepeat(ctx, &resolved.Repeat, &plan.Repeat)
	}
}

func overlayCustomerNotificationRepeat(ctx context.Context, resolved, plan *resource_customer_notification.RepeatValue) {
	if plan.EveryHours.IsUnknown() {
		plan.EveryHours = resolved.EveryHours
	}
	if plan.WhenCostGrows.IsUnknown() {
		plan.WhenCostGrows = resolved.WhenCostGrows
	} else if !plan.WhenCostGrows.IsNull() {
		overlayCustomerNotificationWhenCostGrows(ctx, &resolved.WhenCostGrows, &plan.WhenCostGrows)
	}
}

func overlayCustomerNotificationWhenCostGrows(_ context.Context, resolved, plan *resource_customer_notification.WhenCostGrowsValue) {
	if plan.Match.IsUnknown() {
		plan.Match = resolved.Match
	}
	if plan.PercentIncrease.IsUnknown() {
		plan.PercentIncrease = resolved.PercentIncrease
	}
	if plan.WithinHours.IsUnknown() {
		plan.WithinHours = resolved.WithinHours
	}
	if plan.MinIncrease.IsUnknown() {
		plan.MinIncrease = resolved.MinIncrease
	}
}

// toCreateRequest converts the TF model to a CreateCustomerNotificationRequest.
func (plan *customerNotificationResourceModel) toCreateRequest(ctx context.Context) (models.CreateCustomerNotificationJSONRequestBody, diag.Diagnostics) {
	var diags diag.Diagnostics

	destinations, d := plan.customerNotificationDestinations(ctx)
	diags.Append(d...)

	req := models.CreateCustomerNotificationJSONRequestBody{
		Name:         plan.Name.ValueString(),
		Destinations: destinations,
	}

	diags.Append(toCustomerNotificationCreateSettings(ctx, plan.Settings, &req.Settings)...)

	return req, diags
}

// toCreateCustomerNotificationCostAnomalies builds the cost-anomaly settings
// of a create request.
func toCreateCustomerNotificationCostAnomalies(ctx context.Context, ca resource_customer_notification.CostAnomaliesValue) (models.CostAnomalySettings, diag.Diagnostics) {
	ids, diags := customerNotificationAllocationIDs(ctx, ca.Allocations)

	out := models.CostAnomalySettings{
		MinSeverity: models.CostAnomalySettingsMinSeverity(ca.MinSeverity.ValueString()),
		MinExcessCost: models.Money{
			Amount:   ca.MinExcessCost.Amount.ValueString(),
			Currency: ca.MinExcessCost.Currency.ValueString(),
		},
		Allocations: models.CostAnomalyAllocations{
			Mode: models.CostAnomalyAllocationsMode(ca.Allocations.Mode.ValueString()),
			Ids:  ids,
		},
	}

	if !ca.Repeat.IsNull() && !ca.Repeat.IsUnknown() {
		repeat := &models.CostAnomalyRepeat{
			EveryHours: int64ToIntPointer(ca.Repeat.EveryHours),
		}
		if wcg := ca.Repeat.WhenCostGrows; !wcg.IsNull() && !wcg.IsUnknown() {
			repeat.WhenCostGrows = &models.CostAnomalyWhenCostGrows{
				PercentIncrease: int64ToIntPointer(wcg.PercentIncrease),
				WithinHours:     int64ToIntPointer(wcg.WithinHours),
			}
			if !wcg.Match.IsNull() && !wcg.Match.IsUnknown() {
				repeat.WhenCostGrows.Match = new(models.CostAnomalyWhenCostGrowsMatch(wcg.Match.ValueString()))
			}
			if !wcg.MinIncrease.IsNull() && !wcg.MinIncrease.IsUnknown() {
				repeat.WhenCostGrows.MinIncrease = &models.Money{
					Amount:   wcg.MinIncrease.Amount.ValueString(),
					Currency: wcg.MinIncrease.Currency.ValueString(),
				}
			}
		}
		out.Repeat = repeat
	}

	return out, diags
}

// toUpdateRequest converts the TF model to a JSON merge patch (RFC 7396).
//
// The patch always carries the full desired name, destinations (which replace
// the stored object) and settings. Nested objects are deep-merged
// server-side, so every type the plan does not subscribe to, every filter
// list, and every optional member of repeat is sent as an explicit value or an
// explicit null: omitting it would keep the stored value.
func (plan *customerNotificationResourceModel) toUpdateRequest(ctx context.Context) (models.UpdateCustomerNotificationApplicationMergePatchPlusJSONRequestBody, diag.Diagnostics) {
	var diags diag.Diagnostics

	settings := &models.PatchCustomerNotificationSettings{}
	diags.Append(toCustomerNotificationPatchSettings(ctx, plan.Settings, settings)...)

	destinations, d := plan.customerNotificationDestinations(ctx)
	diags.Append(d...)

	req := models.UpdateCustomerNotificationApplicationMergePatchPlusJSONRequestBody{
		Name:         new(plan.Name.ValueString()),
		Destinations: &destinations,
		Settings:     settings,
	}

	return req, diags
}

// toPatchCustomerNotificationCostAnomalies builds the cost-anomaly part of the
// merge patch. Every optional member of repeat is sent as an explicit value or
// an explicit null: omitting it would keep the stored value.
func toPatchCustomerNotificationCostAnomalies(ctx context.Context, ca resource_customer_notification.CostAnomaliesValue) (models.PatchCostAnomalySettings, diag.Diagnostics) {
	ids, diags := customerNotificationAllocationIDs(ctx, ca.Allocations)

	patch := models.PatchCostAnomalySettings{
		MinSeverity: new(models.PatchCostAnomalySettingsMinSeverity(ca.MinSeverity.ValueString())),
		MinExcessCost: &models.Money{
			Amount:   ca.MinExcessCost.Amount.ValueString(),
			Currency: ca.MinExcessCost.Currency.ValueString(),
		},
		Allocations: &models.PatchCostAnomalyAllocations{
			Mode: new(models.PatchCostAnomalyAllocationsMode(ca.Allocations.Mode.ValueString())),
			Ids:  &ids,
		},
	}

	if ca.Repeat.IsNull() || ca.Repeat.IsUnknown() {
		patch.Repeat.SetNull()
	} else {
		repeat := models.PatchCostAnomalyRepeat{
			EveryHours: int64ToNullableInt(ca.Repeat.EveryHours),
		}
		if wcg := ca.Repeat.WhenCostGrows; wcg.IsNull() || wcg.IsUnknown() {
			repeat.WhenCostGrows.SetNull()
		} else {
			patchWCG := models.PatchCostAnomalyWhenCostGrows{
				PercentIncrease: int64ToNullableInt(wcg.PercentIncrease),
				WithinHours:     int64ToNullableInt(wcg.WithinHours),
			}
			if wcg.Match.IsNull() || wcg.Match.IsUnknown() {
				patchWCG.Match.SetNull()
			} else {
				patchWCG.Match.Set(models.PatchCostAnomalyWhenCostGrowsMatch(wcg.Match.ValueString()))
			}
			if wcg.MinIncrease.IsNull() || wcg.MinIncrease.IsUnknown() {
				patchWCG.MinIncrease.SetNull()
			} else {
				patchWCG.MinIncrease.Set(models.Money{
					Amount:   wcg.MinIncrease.Amount.ValueString(),
					Currency: wcg.MinIncrease.Currency.ValueString(),
				})
			}
			repeat.WhenCostGrows.Set(patchWCG)
		}
		patch.Repeat.Set(repeat)
	}

	return patch, diags
}

// customerNotificationDestinations converts the destinations object. The API
// requires all three arrays, so they are never nil.
func (plan *customerNotificationResourceModel) customerNotificationDestinations(ctx context.Context) (models.CustomerNotificationDestinations, diag.Diagnostics) {
	var diags diag.Diagnostics

	var emails, slack, teams []string
	diags.Append(plan.Destinations.Emails.ElementsAs(ctx, &emails, false)...)
	diags.Append(plan.Destinations.SlackChannels.ElementsAs(ctx, &slack, false)...)
	diags.Append(plan.Destinations.TeamsChannels.ElementsAs(ctx, &teams, false)...)

	addresses := make([]openapi_types.Email, len(emails))
	for i, email := range emails {
		addresses[i] = openapi_types.Email(email)
	}

	return models.CustomerNotificationDestinations{
		Emails:        addresses,
		SlackChannels: nonNilStrings(slack),
		TeamsChannels: nonNilStrings(teams),
	}, diags
}

// customerNotificationAllocationIDs returns the configured allocation IDs, never nil:
// the API requires the ids array even when it is empty (mode "all").
func customerNotificationAllocationIDs(ctx context.Context, allocations resource_customer_notification.AllocationsValue) ([]string, diag.Diagnostics) {
	ids := []string{}
	diags := allocations.Ids.ElementsAs(ctx, &ids, false)
	return ids, diags
}
