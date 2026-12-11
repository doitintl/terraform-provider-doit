package provider

import (
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Helpers shared by the Cloud Connect v2 resources and data sources (AWS
// accounts, Azure management groups, GCP connections).

// Problem codes of the Cloud Connect v2 API that the resources act on.
const (
	// problemCodeRegistrationGateFailed refuses a create (or an update that
	// needs new access) while the customer-side identity has not propagated
	// yet. It says "retryable": true only when every failed check is
	// propagation-sensitive; retryOnProblemCodes retries only then.
	problemCodeRegistrationGateFailed = "onboarding.registration_gate_failed"
	// problemCodeConnectionExists refuses a create for a scope (an AWS account,
	// an Azure tenant) that already has a connection.
	problemCodeConnectionExists = "onboarding.connection_exists"
	// problemCodeConnectionBusy refuses a write while another request is
	// applying changes to the connection: a follow-up step of an earlier
	// write still running (for up to 90 seconds), or another create of the
	// same scope in flight (for up to 2 minutes). It is retryable and does
	// not change the revision.
	problemCodeConnectionBusy = "onboarding.connection_busy"
)

// Problem codes of the Cloud Connect v2 list requests that the list data
// sources give a hint for.
const (
	problemCodeFilterKeyNotSupported  = "filter_key_not_supported"
	problemCodePaginationTokenInvalid = "pagination_token_invalid"
	problemCodePaginationTokenExpired = "pagination_token_expired"
)

// failedCloudconnectV2FollowUps returns the failed follow-up steps of the
// API response that the write may have run: steps of a feature in one of
// featureIDs (the features before and after the write, so the removal steps
// of a feature the write deselects count too) and steps without a feature.
//
// The API keeps one entry per feature and step kind, and the backend reruns
// failed steps of selected features when the connection is written
// (retryableSteps in doiteng/omni server/shared/cloudconnect). The response
// has no attempt time, so a failed entry that state already shows can be a
// new failure of the same step; it is reported again. Only entries of
// features that an earlier write deselected are left out: no current write
// touches them.
func failedCloudconnectV2FollowUps(apiFollowUps *[]modelsv2.FollowUp, featureIDs ...types.Set) []modelsv2.FollowUp {
	if apiFollowUps == nil {
		return nil
	}
	touched := map[string]bool{}
	for _, ids := range featureIDs {
		if ids.IsNull() || ids.IsUnknown() {
			continue
		}
		for _, element := range ids.Elements() {
			id, ok := element.(types.String)
			if !ok || id.IsNull() || id.IsUnknown() {
				continue
			}
			touched[id.ValueString()] = true
		}
	}

	var failed []modelsv2.FollowUp
	for _, f := range *apiFollowUps {
		if f.Status != modelsv2.FollowUpStatusFailed {
			continue
		}
		if id := nullableToPointer(f.FeatureId); id != nil && !touched[*id] {
			continue
		}
		failed = append(failed, f)
	}
	return failed
}

// addCloudconnectV2FollowUpWarnings warns about each failed follow-up. The
// connection itself is saved: the API committed it, and a follow-up step (an
// S3 bucket notification, for example) failed afterwards.
func addCloudconnectV2FollowUpWarnings(diags *diag.Diagnostics, failed []modelsv2.FollowUp) {
	for _, f := range failed {
		feature := "the connection"
		if id := nullableToPointer(f.FeatureId); id != nil {
			feature = fmt.Sprintf("feature %q", *id)
		}
		detail := fmt.Sprintf("The connection was saved, but the follow-up step %q for %s failed.", f.Kind, feature)
		if e := nullableToPointer(f.LastError); e != nil {
			detail += fmt.Sprintf(" %s (%s)", e.Message, e.Code)
		}
		detail += " follow_ups in state records the step; check the connection in the DoiT console."
		diags.AddWarning("Cloud Connect Follow-Up Step Failed", detail)
	}
}
