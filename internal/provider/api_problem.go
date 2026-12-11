package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// apiProblem is an RFC 9457 Problem Details body with the DoiT extensions
// (code, retryable, details, docsUrl). Both API generations send it on errors,
// and every v2 operation documents it.
//
// The type is the provider's own rather than a generated model: the generated
// v2 package only contains what the configured operations reference, and the
// spec requires clients to tolerate unknown fields.
type apiProblem struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	// Status is the HTTP status of the response (problemFromError sets it from
	// the response, not from the body's status field).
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

	// requestIDHeader is the response's Request-Id header; see RequestID.
	requestIDHeader string
}

// apiProblemDetail is one entry of a Problem Details body's details array.
type apiProblemDetail struct {
	Issue string `json:"issue"`
	Field string `json:"field"`
	// FeatureID names the Cloud Connect feature the entry is about
	// (feature_not_entitled). Message explains the issue in words.
	FeatureID string `json:"featureId"`
	Message   string `json:"message"`
	// Step is the onboarding step that failed (AWS billing
	// onboarding.billing_activation_failed).
	Step string `json:"step"`
	// AccountID names a cloud account the entry is about (AWS billing
	// delete_blocked_by_dependencies lists the accounts whose assets a Cloud
	// Connect connection uses).
	AccountID string `json:"accountId"`
}

// Problem codes the retry client acts on itself.
const (
	// problemCodeIdempotencyInProgress answers a request whose Idempotency-Key
	// belongs to a request that is still running. The same request may be
	// sent again: it is answered once the first one completes.
	problemCodeIdempotencyInProgress = "idempotency_request_in_progress"
)

// Problem codes of the v2 list requests that the list data sources give a
// hint for.
const (
	problemCodeFilterKeyNotSupported  = "filter_key_not_supported"
	problemCodePaginationTokenInvalid = "pagination_token_invalid"
	problemCodePaginationTokenExpired = "pagination_token_expired"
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

// problemFromError returns the Problem Details body of the API response that
// err reports. It reports false when err does not come from a response, when
// the body is incomplete or not a problem, and when the context ended err: a
// deadline error carries the last retried response only as background, and
// that response must not be mistaken for the result of the call.
func problemFromError(err error) (*apiProblem, bool) {
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return nil, false
	}
	failure, ok := asAPIError(err)
	if !ok {
		return nil, false
	}
	problem, ok := failure.problem()
	if !ok {
		return nil, false
	}
	problem.requestIDHeader = failure.Header.Get("Request-Id")
	// The response's status is what happened. The body's status field should
	// match it, but a body that says otherwise must not turn a server failure
	// into a client refusal.
	problem.Status = failure.StatusCode
	return problem, true
}

// RequestID returns the DoiT request ID of the response, for support: the
// Request-Id header, else the last path segment of instance
// (https://api.doit.com/requests/{requestId}).
func (p *apiProblem) RequestID() string {
	if p.requestIDHeader != "" {
		return p.requestIDHeader
	}
	if i := strings.LastIndex(p.Instance, "/requests/"); i >= 0 {
		return p.Instance[i+len("/requests/"):]
	}
	return ""
}

// apiErrorDetail describes err for a diagnostic's detail. action says what
// failed ("Could not connect the billing account"). For an API response with a
// Problem Details body it shows the title, the detail, the status and code,
// one line per details entry, the request ID and the documentation link:
//
//	Could not connect the billing account: Billing export not ready (HTTP 422, onboarding.billing_export_not_ready).
//
//	The export table does not exist yet.
//
//	- exportDatasetId: table_missing
//
// An entry shows its field, or else its feature ID, before the issue, and its
// message in parentheses after it:
//
//   - cloud-diagrams: feature_not_entitled (Feature is not included in the customer's plan)
//
//     Request ID: req_01H5X8Z2AB3CDEFGHJKMNP0QRS
//
// Any other error is appended as it is: "<action>: <err>".
func apiErrorDetail(action string, err error) string {
	problem, ok := problemFromError(err)
	if !ok {
		return fmt.Sprintf("%s: %v", action, err)
	}

	var b strings.Builder
	title := problem.Title
	if title == "" {
		title = "The API refused the request"
	}
	fmt.Fprintf(&b, "%s: %s (HTTP %d, %s).", action, strings.TrimSuffix(title, "."), problem.Status, problem.Code)
	if problem.Detail != "" {
		fmt.Fprintf(&b, "\n\n%s", problem.Detail)
	}
	if len(problem.Details) > 0 {
		b.WriteString("\n")
		for _, d := range problem.Details {
			switch {
			case d.AccountID != "":
				fmt.Fprintf(&b, "\n- account %s: %s", d.AccountID, d.Issue)
			case d.Field != "":
				fmt.Fprintf(&b, "\n- %s: %s", d.Field, d.Issue)
			case d.FeatureID != "":
				fmt.Fprintf(&b, "\n- %s: %s", d.FeatureID, d.Issue)
			default:
				fmt.Fprintf(&b, "\n- %s", d.Issue)
			}
			if d.Message != "" {
				fmt.Fprintf(&b, " (%s)", d.Message)
			}
			if d.Step != "" {
				fmt.Fprintf(&b, " (step %s)", d.Step)
			}
		}
	}
	var footer []string
	if id := problem.RequestID(); id != "" {
		footer = append(footer, "Request ID: "+id)
	}
	if problem.DocsURL != "" {
		footer = append(footer, "Documentation: "+problem.DocsURL)
	}
	if len(footer) > 0 {
		b.WriteString("\n\n" + strings.Join(footer, "\n"))
	}
	return b.String()
}
