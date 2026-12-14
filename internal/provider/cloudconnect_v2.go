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

// cloudconnectV2PageTokenNote completes the page_token description of the
// Cloud Connect v2 list data sources. A token is bound to its list and to the
// filter it was returned for; a garbage token, or one from another list or
// filter, gets 400 pagination_token_invalid (checked 2026-12-11).
const cloudconnectV2PageTokenNote = "A `page_token` works only with the `filter` it was returned for. " +
	"An invalid one, or one returned for another `filter`, fails the read; read again without `page_token` to start over."

// cloudconnectV2FilterDescription is the description of the filter of a
// Cloud Connect v2 list data source: keys says which keys the endpoint takes
// and example is a filter that uses them. The grammar is the API's (the
// Filter parameter of the spec): the API decodes percent-escapes in values,
// and a value with an unescaped `:` matches nothing instead of failing.
func cloudconnectV2FilterDescription(keys, example string) string {
	return "Returns only the connections that match. " + keys + " " +
		"Write `key:value`; separate values of one key with `,` (any of them matches) and keys with `|` (all must match), " +
		"for example `" + example + "`. " +
		"Percent-encode a `,`, `|`, `:` or space inside a value as `%2C`, `%7C`, `%3A` or `%20`. Other keys are rejected."
}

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

// cloudconnectV2ListHint explains list-request refusals that the configuration
// can cause: an invalid/expired page_token or an unsupported filter key
// (described by filterKeys, e.g. "accountId and featureIds").
func cloudconnectV2ListHint(err error, filterKeys string) string {
	if hint := paginationTokenProblemHint(err); hint != "" {
		return hint
	}
	if problem, ok := problemFromError(err); ok && problem.Code == problemCodeFilterKeyNotSupported {
		return "\nThe filter keys are " + filterKeys + "."
	}
	return ""
}
