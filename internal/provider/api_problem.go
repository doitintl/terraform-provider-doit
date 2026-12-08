package provider

import (
	"encoding/json"
)

// apiProblem is an RFC 9457 Problem Details body with the DoiT extensions
// (code, retryable, details, docsUrl). Both API generations send it on errors,
// and every v2 operation documents it.
//
// The type is the provider's own rather than a generated model: the generated
// v2 package only contains what the configured operations reference, and the
// spec requires clients to tolerate unknown fields.
type apiProblem struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail"`
	Instance string `json:"instance"`
	// Code is the stable machine-readable identifier to branch on: a core code
	// (validation_failed) or a service code (onboarding.billing_export_not_ready).
	Code string `json:"code"`
	// Retryable is nil when the body does not say. Some endpoints omit the
	// field (the async report 429), which is not the same as false.
	Retryable *bool              `json:"retryable"`
	Details   []apiProblemDetail `json:"details"`
	DocsURL   string             `json:"docsUrl"`
}

// apiProblemDetail is one entry of a Problem Details body's details array.
type apiProblemDetail struct {
	Issue string `json:"issue"`
	Field string `json:"field"`
}

// Problem codes the retry client acts on itself.
const (
	// problemCodeIdempotencyInProgress answers a request whose Idempotency-Key
	// belongs to a request that is still running. The same request may be
	// sent again: it is answered once the first one completes.
	problemCodeIdempotencyInProgress = "idempotency_request_in_progress"
)

// decodeProblem decodes body as Problem Details. It reports false for a body
// that is not JSON or has no code, which is what any non-problem error body
// (an HTML gateway page, a v1 error shape) looks like.
func decodeProblem(body []byte) (*apiProblem, bool) {
	var problem apiProblem
	if json.Unmarshal(body, &problem) != nil || problem.Code == "" {
		return nil, false
	}
	return &problem, true
}

// problem decodes the error's body as Problem Details. It reports false when
// the body is incomplete (not received, unreadable or truncated) or is not a
// problem.
func (e *apiError) problem() (*apiProblem, bool) {
	if !e.bodyReceived() {
		return nil, false
	}
	return decodeProblem(e.Body)
}

// declinesRetry reports whether the response's Problem Details body says
// explicitly that retrying cannot succeed (retryable: false). A body without
// the field, or without a complete problem, does not decline.
func (e *apiError) declinesRetry() bool {
	problem, ok := e.problem()
	return ok && problem.Retryable != nil && !*problem.Retryable
}
