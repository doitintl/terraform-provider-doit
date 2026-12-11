package provider

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_azure_subscription"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Problem codes of the Azure billing API that the resource acts on. The 422
// codes and their retryable flags are from doiteng/omni
// services/cloud-onboarding/internal/transport/azure_billing.go; the flags
// were checked on the onboarding test tenant on 2026-12-10.
const (
	// problemCodeAzureSubscriptionExportMismatch refuses a create for a
	// subscription that this DoiT customer has connected with another storage
	// location (resource group, storage account or container). A PATCH moves
	// it. A create with only another directory prefix is accepted.
	problemCodeAzureSubscriptionExportMismatch = "onboarding.billing_subscription_export_mismatch"
	// problemCodeAzureSubscriptionAlreadyConnected refuses a create for a
	// subscription that another DoiT customer has connected.
	problemCodeAzureSubscriptionAlreadyConnected = "onboarding.billing_subscription_already_connected"

	// The 422 refusals below say "retryable": true. They clear once Azure has
	// propagated a new Lighthouse delegation, tag, container or permission.
	problemCodeAzureSubscriptionNotDelegated = "onboarding.azure_subscription_not_delegated"
	problemCodeAzureStorageAccountNotFound   = "onboarding.azure_storage_account_not_found"
	problemCodeAzureStorageAccountTagMissing = "onboarding.azure_storage_account_customer_tag_missing"
	problemCodeAzureContainerNotFound        = "onboarding.azure_container_not_found"
	problemCodeAzureContainerUnreachable     = "onboarding.azure_container_unreachable"
	problemCodeAzureManifestNotFound         = "onboarding.azure_manifest_not_found"
	problemCodeAzureActualCostExportMissing  = "onboarding.azure_actual_cost_export_missing"

	// problemCodeForbidden with issue capability_not_entitled refuses every
	// Azure billing operation for a customer whose plan has no Azure.
	problemCodeForbidden              = "forbidden"
	problemIssueCapabilityNotEntitled = "capability_not_entitled"
)

// billingV2AzurePropagationCodes are the retryable refusals of a create or
// PATCH that the resource retries until its timeout: they clear within
// minutes once Azure has propagated the access. azure_manifest_not_found and
// azure_actual_cost_export_missing also say "retryable": true, but they clear
// only when the export has run, which for a new export can be hours away
// (it runs on its schedule), so they are reported at once with a hint.
var billingV2AzurePropagationCodes = []string{
	problemCodeAzureSubscriptionNotDelegated,
	problemCodeAzureStorageAccountNotFound,
	problemCodeAzureStorageAccountTagMissing,
	problemCodeAzureContainerNotFound,
	problemCodeAzureContainerUnreachable,
}

// populateState fetches the connection and maps it into state. On 404 it sets
// state.Id to null, so Read removes the resource.
func (r *billingV2AzureSubscriptionResource) populateState(ctx context.Context, state *billingV2AzureSubscriptionResourceModel) diag.Diagnostics {
	apiResp, found, diags := r.getSubscription(ctx, state.Id.ValueString(), "Error Reading Azure Billing Subscription")
	if diags.HasError() {
		return diags
	}
	if !found {
		state.Id = types.StringNull()
		return diags
	}
	mapBillingV2AzureSubscriptionToModel(apiResp, state)
	return diags
}

// getSubscription fetches the connection. found is false on 404. The API
// matches the id case-insensitively.
func (r *billingV2AzureSubscriptionResource) getSubscription(ctx context.Context, id, summary string) (*modelsv2.AzureBillingSubscription, bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	getResp, err := r.client.GetAzureBillingSubscriptionWithResponse(ctx, id, &modelsv2.GetAzureBillingSubscriptionParams{})
	if err != nil {
		diags.AddError(summary, apiErrorDetail("Could not read the Azure billing connection of subscription "+id, err))
		return nil, false, diags
	}
	if getResp.StatusCode() == 404 {
		return nil, false, diags
	}
	if getResp.StatusCode() != 200 {
		diags.AddError(summary, fmt.Sprintf("Could not read the Azure billing connection of subscription %s, status: %d, body: %s",
			id, getResp.StatusCode(), string(getResp.Body)))
		return nil, false, diags
	}
	if getResp.JSON200 == nil {
		diags.AddError(summary, "Received an empty response body for the Azure billing connection of subscription "+id)
		return nil, false, diags
	}
	return getResp.JSON200, true, diags
}

// mapBillingV2AzureSubscriptionToModel maps the API response into the model.
// Used by populateState (Read, import) and as phase 1 of the overlay.
//
// The API stores the subscription id in lower case and keeps the spelling of
// the resource group it stored first (it compares resource groups without
// case, so a case-only change is not saved). Both keep the spelling of the
// prior value when it differs only in case.
func mapBillingV2AzureSubscriptionToModel(apiResp *modelsv2.AzureBillingSubscription, state *billingV2AzureSubscriptionResourceModel) {
	state.Id = types.StringPointerValue(apiResp.Id)
	state.Etag = types.StringPointerValue(apiResp.Etag)
	state.SubscriptionId = keepSpellingIfEqualFold(state.SubscriptionId, apiResp.SubscriptionId)
	state.ResourceGroup = keepSpellingIfEqualFold(state.ResourceGroup, apiResp.ResourceGroup)
	state.StorageAccount = types.StringValue(apiResp.StorageAccount)
	state.Container = types.StringValue(apiResp.Container)
	state.DirectoryPrefix = types.StringValue(apiResp.DirectoryPrefix)
	state.Directory = types.StringPointerValue(apiResp.Directory)
	state.FocusDirectory = types.StringPointerValue(nullableToPointer(apiResp.FocusDirectory))
	state.AmortizedCostEnabled = types.BoolPointerValue(apiResp.AmortizedCostEnabled)
	state.IsBillingIngested = types.BoolPointerValue(apiResp.IsBillingIngested)
	state.CreateTime = timePointerToString(nullableToPointer(apiResp.CreateTime))
}

// billingV2AzureSubscriptionTerraformValue maps a connection with the
// resource's mapper and returns its Terraform value, the source of the data
// sources' connection (convertGeneratedValue). Without a prior value, every
// attribute has the API's spelling.
func billingV2AzureSubscriptionTerraformValue(ctx context.Context, apiResp *modelsv2.AzureBillingSubscription) (tftypes.Value, diag.Diagnostics) {
	var model billingV2AzureSubscriptionResourceModel
	mapBillingV2AzureSubscriptionToModel(apiResp, &model)
	return generatedModelTerraformValue(ctx, model.BillingV2AzureSubscriptionModel, billingV2AzureSubscriptionAttrTypes(ctx))
}

// billingV2AzureSubscriptionAttrTypes returns the attribute types of the
// resource's generated schema (without timeouts, which Schema adds).
func billingV2AzureSubscriptionAttrTypes(ctx context.Context) map[string]attr.Type {
	s := resource_billing_v2_azure_subscription.BillingV2AzureSubscriptionResourceSchema(ctx)
	attrTypes := make(map[string]attr.Type, len(s.Attributes))
	for name, a := range s.Attributes {
		attrTypes[name] = a.GetType()
	}
	return attrTypes
}

// overlayBillingV2AzureSubscriptionComputedFields reconciles the plan with the
// API response after Create and Update (plan-first overlay).
//
//   - subscription_id, storage_account: Required → never touched (the plan
//     keeps its spelling of the subscription id).
//   - resource_group, container, directory_prefix: Optional+Computed with a
//     Default → known in every plan, never touched.
//   - id, create_time: stable Computed-only → always from the API.
//   - etag, directory, focus_directory, amortized_cost_enabled,
//     is_billing_ingested: volatile Computed-only → from the API when unknown.
func overlayBillingV2AzureSubscriptionComputedFields(apiResp *modelsv2.AzureBillingSubscription, plan *billingV2AzureSubscriptionResourceModel) {
	// Phase 1: the fully resolved state.
	resolved := *plan
	mapBillingV2AzureSubscriptionToModel(apiResp, &resolved)

	// Phase 2: Computed-only, always from the API.
	plan.Id = resolved.Id
	plan.CreateTime = resolved.CreateTime

	// Volatile Computed-only: from the API when unknown. ModifyPlan marks them
	// unknown on every update, so this keeps only a value that the plan holds
	// as known on purpose.
	if plan.Etag.IsUnknown() {
		plan.Etag = resolved.Etag
	}
	if plan.Directory.IsUnknown() {
		plan.Directory = resolved.Directory
	}
	if plan.FocusDirectory.IsUnknown() {
		plan.FocusDirectory = resolved.FocusDirectory
	}
	if plan.AmortizedCostEnabled.IsUnknown() {
		plan.AmortizedCostEnabled = resolved.AmortizedCostEnabled
	}
	if plan.IsBillingIngested.IsUnknown() {
		plan.IsBillingIngested = resolved.IsBillingIngested
	}

	// resource_group, container and directory_prefix have a Default, so the
	// plan always holds them and keeps its spelling.
}

// toCreateRequest builds the create body from the plan. resource_group,
// container and directory_prefix have a Default, so they are always sent.
func (plan *billingV2AzureSubscriptionResourceModel) toCreateRequest() modelsv2.AzureBillingSubscriptionCreate {
	return modelsv2.AzureBillingSubscriptionCreate{
		SubscriptionId:  plan.SubscriptionId.ValueString(),
		StorageAccount:  plan.StorageAccount.ValueString(),
		ResourceGroup:   plan.ResourceGroup.ValueStringPointer(),
		Container:       plan.Container.ValueStringPointer(),
		DirectoryPrefix: plan.DirectoryPrefix.ValueStringPointer(),
	}
}

// toUpdateRequest builds the merge-patch body from the fields that the plan
// changes compared with state. changed is false when there is nothing to send: the API compares
// resource groups without case and keeps the stored spelling, so a resource
// group that differs only in case is not sent (the stored connection does not
// change), and nor is the subscription id, which the PATCH cannot change.
func (plan *billingV2AzureSubscriptionResourceModel) toUpdateRequest(state *billingV2AzureSubscriptionResourceModel) (req modelsv2.AzureBillingSubscriptionPatch, changed bool) {
	differs := func(planned, stored types.String, equal func(a, b string) bool) bool {
		return !planned.IsNull() && !planned.IsUnknown() && (stored.IsNull() || stored.IsUnknown() ||
			!equal(planned.ValueString(), stored.ValueString()))
	}
	exact := func(a, b string) bool { return a == b }

	if differs(plan.StorageAccount, state.StorageAccount, exact) {
		req.StorageAccount = plan.StorageAccount.ValueStringPointer()
		changed = true
	}
	if differs(plan.ResourceGroup, state.ResourceGroup, strings.EqualFold) {
		req.ResourceGroup = plan.ResourceGroup.ValueStringPointer()
		changed = true
	}
	if differs(plan.Container, state.Container, exact) {
		req.Container = plan.Container.ValueStringPointer()
		changed = true
	}
	if differs(plan.DirectoryPrefix, state.DirectoryPrefix, exact) {
		req.DirectoryPrefix = plan.DirectoryPrefix.ValueStringPointer()
		changed = true
	}
	return req, changed
}

// billingV2AzureCreateHint returns what the user can do about a refused
// create, or "".
func billingV2AzureCreateHint(err error, subscriptionID string) string {
	problem, ok := problemFromError(err)
	if ok {
		switch problem.Code {
		case problemCodeAzureSubscriptionExportMismatch:
			return "\n\nYour DoiT customer has connected this subscription with another storage location already. " +
				"Nothing was saved in Terraform state; import the connection first:\n\n" +
				"  terraform import <resource address> " + strings.ToLower(subscriptionID) + "\n\n" +
				"The next apply then moves it to the storage location of the configuration."
		case problemCodeAzureSubscriptionAlreadyConnected:
			return "\n\nThe Azure subscription is connected to another DoiT customer. It has to be disconnected there first."
		}
	}
	if hint := billingV2AzureEntitlementHint(err); hint != "" {
		return hint
	}
	return billingV2AzureDiscoveryHint(err, subscriptionID)
}

// billingV2AzureEntitlementHint explains the refusal of any Azure billing
// operation for a customer whose DoiT plan has no Azure, or returns "".
func billingV2AzureEntitlementHint(err error) string {
	problem, ok := problemFromError(err)
	if !ok || problem.Code != problemCodeForbidden {
		return ""
	}
	for _, d := range problem.Details {
		if d.Issue == problemIssueCapabilityNotEntitled {
			return "\n\nYour DoiT plan does not include Azure."
		}
	}
	return ""
}

// billingV2AzureDiscoveryHint explains a create or PATCH that the API refused
// because it could not find the exports, or that still met a propagation
// refusal when its timeout ended. It returns "" for other errors.
// subscriptionID goes into the command that runs the export.
func billingV2AzureDiscoveryHint(err error, subscriptionID string) string {
	failure, ok := asAPIError(err)
	if !ok {
		return ""
	}
	problem, ok := failure.problem()
	if !ok {
		return ""
	}
	switch {
	case problem.Code == problemCodeAzureManifestNotFound || problem.Code == problemCodeAzureActualCostExportMissing:
		return "\n\nDoiT reads the manifests that a Cost Management export writes when it runs, and a new export runs on its schedule. " +
			"Run the ActualCost export once (Run now in the Azure portal, or az rest --method post --url " +
			"\"https://management.azure.com/subscriptions/" + strings.ToLower(subscriptionID) +
			"/providers/Microsoft.CostManagement/exports/<export name>/run?api-version=2023-08-01\"), " +
			"wait until its manifest is in the container under the directory prefix, and apply again."
	case errors.Is(err, context.DeadlineExceeded) &&
		slices.Contains(billingV2AzurePropagationCodes, problem.Code):
		return "\n\nAzure can take several minutes to make a new Lighthouse delegation, tag, container or role assignment visible to DoiT, " +
			"and the provider retried until the timeout. Apply again, or raise the timeout in the resource's timeouts block."
	}
	return ""
}
