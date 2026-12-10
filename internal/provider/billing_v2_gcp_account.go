package provider

import (
	"context"
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_gcp_account"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Problem codes of the GCP billing onboarding API that the resource handles,
// next to problemCodeBillingAccountBusy, which the billing APIs share.
const (
	problemCodeBillingAccountAccessMissing = "onboarding.billing_account_access_missing"
	problemCodeBillingExportNotReady       = "onboarding.billing_export_not_ready"
	problemCodeBillingConnectionActivating = "onboarding.billing_connection_activating"
)

type billingV2GcpAccountResourceModel struct {
	resource_billing_v2_gcp_account.BillingV2GcpAccountModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

// populateState fetches the billing account connection and maps it into state.
// On 404, state.Id is set to null so that Read removes the resource.
func (r *billingV2GcpAccountResource) populateState(ctx context.Context, state *billingV2GcpAccountResourceModel) diag.Diagnostics {
	apiResp, found, diags := r.getAccount(ctx, state.Id.ValueString(), "Error Reading GCP Billing Account")
	if diags.HasError() {
		return diags
	}
	if !found {
		state.Id = types.StringNull()
		return diags
	}
	mapBillingV2GcpAccountToModel(apiResp, state)
	return diags
}

// getAccount fetches the billing account connection. found is false on 404.
func (r *billingV2GcpAccountResource) getAccount(ctx context.Context, id, summary string) (*modelsv2.GcpBillingAccount, bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	getResp, err := r.client.GetGcpBillingAccountWithResponse(ctx, id, &modelsv2.GetGcpBillingAccountParams{})
	if err != nil {
		diags.AddError(summary, apiErrorDetail("Could not read GCP billing account connection "+id, err))
		return nil, false, diags
	}
	if getResp.StatusCode() == 404 {
		return nil, false, diags
	}
	if getResp.StatusCode() != 200 || getResp.JSON200 == nil {
		diags.AddError(summary, fmt.Sprintf("Could not read GCP billing account connection %s, status: %d, body: %s",
			id, getResp.StatusCode(), string(getResp.Body)))
		return nil, false, diags
	}
	return getResp.JSON200, true, diags
}

// mapBillingV2GcpAccountToModel maps the API response to the Terraform model. The
// export fields are absent only on a failed connection whose export is no longer
// known; they then read as null and the configured values plan a replacement.
func mapBillingV2GcpAccountToModel(resp *modelsv2.GcpBillingAccount, state *billingV2GcpAccountResourceModel) {
	state.Id = types.StringPointerValue(resp.Id)
	state.BillingAccountId = types.StringValue(resp.BillingAccountId)
	state.ExportProjectId = types.StringPointerValue(resp.ExportProjectId)
	state.ExportDatasetId = types.StringPointerValue(resp.ExportDatasetId)
	state.FailureReason = types.StringPointerValue(resp.FailureReason)
	state.Status = types.StringNull()
	if resp.Status != nil {
		state.Status = types.StringValue(string(*resp.Status))
	}
}

// overlayBillingV2GcpAccountComputedFields keeps the planned values and takes the
// Computed-only fields from the API response.
func overlayBillingV2GcpAccountComputedFields(resp *modelsv2.GcpBillingAccount, plan *billingV2GcpAccountResourceModel) {
	resolved := *plan
	mapBillingV2GcpAccountToModel(resp, &resolved)

	plan.Id = resolved.Id
	plan.Status = resolved.Status
	plan.FailureReason = resolved.FailureReason
}

// toCreateRequest converts the plan to a connect request.
func (plan *billingV2GcpAccountResourceModel) toCreateRequest() modelsv2.CreateGcpBillingAccountJSONRequestBody {
	return modelsv2.CreateGcpBillingAccountJSONRequestBody{
		BillingAccountId: plan.BillingAccountId.ValueString(),
		ExportProjectId:  plan.ExportProjectId.ValueString(),
		ExportDatasetId:  plan.ExportDatasetId.ValueString(),
	}
}
