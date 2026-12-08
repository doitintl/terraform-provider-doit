package provider

import (
	"context"
	"slices"
	"time"

	"github.com/cenkalti/backoff/v5"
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
// already and never reach here. A 500 is not retried by either, whatever its
// body says.
//
// Every attempt gets a new Idempotency-Key, passed to call. The API's shared
// idempotency store keeps a refused (non-5xx) response for 24 hours and
// replays it for the same key, so a retry with the same key would get the same
// refusal back. A new key cannot run the write twice: a refusal means the
// request had no effect.
//
// The wait between attempts is the response's Retry-After when usable, else
// problemRetryInterval.
func retryOnProblemCodes(ctx context.Context, codes []string, call func(idempotencyKey string) error) error {
	return retryOnProblemCodesWith(ctx, codes, newProblemRetryBackOff, call)
}

// newProblemRetryBackOff is the production wait policy of retryOnProblemCodes.
func newProblemRetryBackOff() backoff.BackOff {
	return backoff.NewConstantBackOff(problemRetryInterval)
}

// retryOnProblemCodesWith is retryOnProblemCodes with an explicit wait policy,
// so tests do not sleep for real.
func retryOnProblemCodesWith(ctx context.Context, codes []string, newBackOff func() backoff.BackOff, call func(idempotencyKey string) error) error {
	policy := newBackOff()
	for {
		err := call(newIdempotencyKey())
		problem, ok := problemFromError(err)
		if !ok || problem.Retryable == nil || !*problem.Retryable || !slices.Contains(codes, problem.Code) {
			return err
		}

		wait := policy.NextBackOff()
		if wait == backoff.Stop {
			return err
		}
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
			return err
		case <-timer.C:
		}
	}
}

// retryAfterOf returns the usable Retry-After of the response err reports.
func retryAfterOf(err error) (time.Duration, bool) {
	failure, ok := asAPIError(err)
	if !ok {
		return 0, false
	}
	return parseRetryAfter(failure.Header.Get("Retry-After"), time.Now())
}
