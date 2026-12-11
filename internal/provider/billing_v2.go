package provider

// Helpers and constants shared by the Billing v2 onboarding resources and data
// sources (AWS accounts, Azure subscriptions, GCP accounts).

// Problem codes shared across Billing v2 APIs.
const (
	// problemCodeBillingAccountBusy refuses a create or delete while another
	// operation (a stack callback, another create or disconnect) holds the
	// account. The spec documents it as "retry later, honouring Retry-After",
	// but its body says "retryable": false (the spec's error rules force false
	// for a 409), so it is retried with retryOnProblemCodesRegardlessOfFlag.
	// It is not stored for the Idempotency-Key.
	problemCodeBillingAccountBusy = "onboarding.billing_account_busy"
)

// billingV2PageTokenNote completes the page_token description of the Billing v2
// list data sources. A token the API did not issue, or one from another list,
// gets 400 pagination_token_invalid.
const billingV2PageTokenNote = "An invalid `page_token` fails the read; read again without `page_token` to start over."
