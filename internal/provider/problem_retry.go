package provider

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// retryOnProblemCodes calls call until it returns something other than an API
// refusal whose Problem Details body has one of codes and says
// "retryable": true, or until ctx ends. It returns the error of the last call.
//
// It is for refusals that a resource knows will clear by themselves, such as
// customer-side access that has not propagated yet
// (onboarding.registration_gate_failed, onboarding.billing_export_not_ready).
// The caller lists the codes: a retryable refusal can also last far longer
// than an apply should wait (onboarding.billing_connection_activating, about 40
// minutes), so retryable alone is not enough. Transient failures (429, 502,
// 503, 504, 409 idempotency_request_in_progress) are retried by DCIRetryClient
// already and never reach here. Only a 4xx refusal is retried: a 5xx (500,
// 501, 524, ...) does not guarantee that the request had no effect, so it is
// never repeated with a new key, whatever its body says. The status is the
// response's, not the body's status field.
//
// Every attempt gets a new Idempotency-Key, passed to call. The API's shared
// idempotency store keeps a refused (non-5xx) response for 24 hours and
// replays it for the same key, so a retry with the same key would get the same
// refusal back. A new key cannot run the write twice: a refusal means the
// request had no effect.
//
// The wait between attempts is the response's Retry-After when usable, else
// problemRetryInterval.
//
// When ctx ends during a wait, the result wraps ctx.Err() together with the
// last refusal, as DCIRetryClient.Do does: errors.Is(err,
// context.DeadlineExceeded) (or context.Canceled) holds, the refusal stays
// reachable with errors.As for the message, and problemFromError reports false,
// so a caller does not mistake a timeout for a final refusal.
func retryOnProblemCodes(ctx context.Context, codes []string, call func(idempotencyKey string) error) error {
	for {
		err := call(newIdempotencyKey())
		problem, ok := retryableRefusal(err, codes)
		if !ok {
			return err
		}

		wait := problemRetryInterval
		if retryAfter, ok := retryAfterOf(err); ok {
			wait = retryAfter
		}

		tflog.Debug(ctx, "API refused the request with a retryable problem, retrying", map[string]any{
			"code":       problem.Code,
			"request_id": problem.RequestID(),
			"wait":       wait.String(),
		})
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("%w (last response before giving up: %w)", ctx.Err(), err)
		case <-timer.C:
		}
	}
}

// retryableRefusal returns the Problem Details of err when err is a 4xx
// response whose body has one of codes and says "retryable": true.
func retryableRefusal(err error, codes []string) (*apiProblem, bool) {
	failure, ok := asAPIError(err)
	if !ok || failure.StatusCode < 400 || failure.StatusCode >= 500 {
		return nil, false
	}
	problem, ok := problemFromError(err)
	if !ok || problem.Retryable == nil || !*problem.Retryable || !slices.Contains(codes, problem.Code) {
		return nil, false
	}
	return problem, true
}

// retryAfterOf returns the usable Retry-After of the response err reports.
func retryAfterOf(err error) (time.Duration, bool) {
	failure, ok := asAPIError(err)
	if !ok {
		return 0, false
	}
	return parseRetryAfter(failure.Header.Get("Retry-After"), time.Now())
}
