package provider

import (
	"context"
	"errors"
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
// problemRetryInterval. Retry-After is capped at maxRetryAfter (as for every
// retry, see parseRetryAfter): a longer one makes the next attempt come early,
// and the refusal it gets carries the remaining delay.
//
// When ctx ends after a refusal, during the wait or by cutting off the next
// attempt, the result wraps ctx.Err() together with the last response: the
// refusal, or a newer response that the cut-off attempt got (a 429 or 503
// that the retry client was still retrying). errors.Is(err,
// context.DeadlineExceeded) (or context.Canceled) holds, the response stays
// reachable with errors.As for the message, and problemFromError reports
// false, so a caller does not mistake a timeout for a final refusal. Unlike
// DCIRetryClient.Do, which drops an earlier response when a later attempt is
// cut off without one, the refusal is kept even then: it is the API's last
// answer, and a user who waited out the timeout needs it to see why the
// retries never succeeded.
func retryOnProblemCodes(ctx context.Context, codes []string, call func(idempotencyKey string) error) error {
	return retryRefusals(ctx, func(err error) (*apiProblem, bool) { return retryableRefusal(err, codes) }, call)
}

// retryOnProblemCodesRegardlessOfFlag is retryOnProblemCodes for refusals
// that clear by themselves although their body says "retryable": false. It
// retries a 4xx refusal with one of codes whatever its retryable field says.
//
// It is for codes whose flag the API's rules force to false, such as
// onboarding.billing_account_busy of the AWS billing API: the spec documents it
// as "retry later, honouring Retry-After", but its shared error rules require
// retryable: false for every 409. Everything else (Retry-After, a new key per
// attempt, the handling of ctx) is the same as for retryOnProblemCodes.
func retryOnProblemCodesRegardlessOfFlag(ctx context.Context, codes []string, call func(idempotencyKey string) error) error {
	return retryRefusals(ctx, func(err error) (*apiProblem, bool) { return refusalWithCode(err, codes) }, call)
}

// retryRefusals is the loop of retryOnProblemCodes: it calls call until
// retryable reports false for its error or ctx ends.
func retryRefusals(ctx context.Context, retryable func(error) (*apiProblem, bool), call func(idempotencyKey string) error) error {
	var lastRefusal error
	for {
		err := call(newIdempotencyKey())
		if lastRefusal != nil && ctx.Err() != nil && (errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)) {
			// The context cut this attempt off. If the attempt got a response
			// (the retry client attaches its last retried 429 or 503 to the
			// deadline error), that newer response is why the operation ended
			// and stays. Otherwise report the refusal that kept the retries
			// going.
			if _, answered := asAPIError(err); answered {
				return err
			}
			return giveUpAfterRefusal(ctx, lastRefusal)
		}
		problem, ok := retryable(err)
		if !ok {
			return err
		}
		lastRefusal = err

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
			return giveUpAfterRefusal(ctx, err)
		case <-timer.C:
			// The deadline may be due at the same instant, and select picks
			// either ready case. Do not start an attempt on an expired context.
			if ctx.Err() != nil {
				return giveUpAfterRefusal(ctx, err)
			}
		}
	}
}

// giveUpAfterRefusal is the result of retryOnProblemCodes when ctx ended after
// refusal: the context error, with the refusal attached as DCIRetryClient.Do
// attaches its last retried response.
func giveUpAfterRefusal(ctx context.Context, refusal error) error {
	return fmt.Errorf("%w (last response before giving up: %w)", ctx.Err(), refusal)
}

// retryableRefusal returns the Problem Details of err when err is a 4xx
// response whose body has one of codes and says "retryable": true.
func retryableRefusal(err error, codes []string) (*apiProblem, bool) {
	problem, ok := refusalWithCode(err, codes)
	if !ok || problem.Retryable == nil || !*problem.Retryable {
		return nil, false
	}
	return problem, true
}

// refusalWithCode returns the Problem Details of err when err is a 4xx
// response whose body has one of codes, whatever its retryable field says.
func refusalWithCode(err error, codes []string) (*apiProblem, bool) {
	failure, ok := asAPIError(err)
	if !ok || failure.StatusCode < 400 || failure.StatusCode >= 500 {
		return nil, false
	}
	problem, ok := problemFromError(err)
	if !ok || !slices.Contains(codes, problem.Code) {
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
