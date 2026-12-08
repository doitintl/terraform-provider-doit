package provider

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/cenkalti/backoff/v5"
)

// apiError is the error DCIRetryClient.Do returns for a response it does not
// hand back to the caller: a status it does not retry, or the last retryable
// response before the deadline ended the retries (attached to that deadline
// error with %w).
//
// Callers read it with errors.As instead of parsing the message: status,
// headers and body are fields. problemFromError (api_problem.go) decodes the
// body as RFC 9457 Problem Details.
//
// Error() keeps the exact text the client produced before this type existed,
// because existing callers match substrings of it (invalidCursorMarker,
// resultsTooLargeMarker, activeOperationsLimitMarker) and users see it in
// diagnostics.
type apiError struct {
	// StatusCode is the HTTP status of the response.
	StatusCode int
	// Header is the response's header.
	Header http.Header
	// Body is the response body. For a retryable response it holds at most
	// maxRetryableFailureBody bytes; see Truncated.
	Body []byte
	// Truncated reports that Body was cut at maxRetryableFailureBody, so it
	// must not be decoded.
	Truncated bool

	// retried marks a response of a status the client retries. It only selects
	// the message prefix: "status: N" instead of "non-retryable error: N".
	retried bool
	// bodyNotReceivedWithin is set when the body of a retryable response did
	// not arrive within retryableFailureReadTimeout.
	bodyNotReceivedWithin time.Duration
	// readErr and closeErr are the errors of reading and closing the body.
	readErr  error
	closeErr error
}

func (e *apiError) Error() string {
	prefix := fmt.Sprintf("non-retryable error: %d", e.StatusCode)
	if e.retried {
		prefix = fmt.Sprintf("status: %d", e.StatusCode)
	}
	switch {
	case e.readErr != nil:
		return fmt.Sprintf("%s, failed to read body: %v", prefix, e.readErr)
	case e.bodyNotReceivedWithin > 0:
		return fmt.Sprintf("%s, body: not received within %s", prefix, e.bodyNotReceivedWithin)
	case e.closeErr != nil:
		return fmt.Sprintf("%s, body: %s, failed to close body: %v", prefix, string(e.Body), e.closeErr)
	default:
		return fmt.Sprintf("%s, body: %s", prefix, string(e.Body))
	}
}

// Unwrap returns the error of reading or closing the body, so errors.Is
// behaves as it did when those errors were wrapped with %w.
func (e *apiError) Unwrap() error {
	if e.readErr != nil {
		return e.readErr
	}
	return e.closeErr
}

// bodyReceived reports whether Body holds the complete response body.
func (e *apiError) bodyReceived() bool {
	return e.readErr == nil && e.bodyNotReceivedWithin == 0 && !e.Truncated
}

// permanentFailure reads and closes the body of a response the client does not
// retry and describes it as an *apiError.
func permanentFailure(resp *http.Response) *apiError {
	failure := &apiError{StatusCode: resp.StatusCode, Header: resp.Header}
	body, readErr := io.ReadAll(resp.Body)
	closeErr := resp.Body.Close()
	if readErr != nil {
		failure.readErr = readErr
		return failure
	}
	failure.Body = body
	failure.closeErr = closeErr
	return failure
}

// maxRetryableFailureBody bounds how much of a retryable response is kept for
// the error that reports it.
const maxRetryableFailureBody = 4096

// retryableFailureReadTimeout bounds how long capturing a retryable response's
// body may hold the retry back. The body only enriches an error, so a server
// that sends headers and then stalls must not cost the request timeout.
const retryableFailureReadTimeout = 2 * time.Second

// retryableFailure reads the body of a response that may be retried and
// describes the response as an *apiError: its status and what the API said.
//
// The body is read and closed on a goroutine, and the wait for it is bounded.
// Closing a body from another goroutine cannot interrupt a stalled read (Close
// waits for the reader), so a stalled body is abandoned instead: the goroutine
// ends, and closes the body, when the attempt's context is cancelled, which Do
// does as soon as the attempt is over.
func retryableFailure(resp *http.Response) *apiError {
	type captured struct {
		body []byte
		err  error
	}
	done := make(chan captured, 1)
	go func() {
		// One byte past the limit tells a body of exactly the limit from a
		// longer one.
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxRetryableFailureBody+1))
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.Printf("[WARN] Error closing response body: %v", closeErr)
		}
		done <- captured{body: body, err: err}
	}()

	timer := time.NewTimer(retryableFailureReadTimeout)
	defer timer.Stop()

	failure := &apiError{StatusCode: resp.StatusCode, Header: resp.Header, retried: true}
	select {
	case c := <-done:
		if c.err != nil {
			failure.readErr = c.err
			return failure
		}
		if len(c.body) > maxRetryableFailureBody {
			c.body = c.body[:maxRetryableFailureBody]
			failure.Truncated = true
		}
		failure.Body = c.body
	case <-timer.C:
		failure.bodyNotReceivedWithin = retryableFailureReadTimeout
	}
	return failure
}

// capForRetry marks a response the client is about to retry, after it has been
// classified from its full body: like every retried response, it keeps at most
// maxRetryableFailureBody bytes (copied, so the full body can be released) and
// is flagged Truncated when cut.
func (e *apiError) capForRetry() {
	e.retried = true
	if len(e.Body) > maxRetryableFailureBody {
		e.Body = bytes.Clone(e.Body[:maxRetryableFailureBody])
		e.Truncated = true
	}
}

// declinedRetry turns the retryable response *failure into the permanent error
// Do returns when the response's Problem Details body says retryable: false.
// It clears *failure, because that response is now the result rather than the
// reason for a retry.
func declinedRetry(failure **apiError) error {
	final := *failure
	*failure = nil
	final.retried = false
	return backoff.Permanent(final)
}

// asAPIError returns the *apiError in err's chain.
func asAPIError(err error) (*apiError, bool) {
	return errors.AsType[*apiError](err)
}
