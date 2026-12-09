package provider

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v5"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"golang.org/x/oauth2"
)

// DCIRetryClient wraps an HTTP client with retry logic tailored for the DoiT Console API (DCI).
//
// # Why a Custom Client?
//
// This client is specifically designed for the DoiT Console API and has opinionated
// behavior that may not be appropriate for general-purpose HTTP clients. Key differences
// from standard retry libraries (like go-retryablehttp):
//
// # 404 Passthrough (Critical for Terraform)
//
// This client explicitly passes 404 responses through WITHOUT treating them as errors.
// This is essential for Terraform resource lifecycle:
//   - Read: 404 means "externally deleted" → remove from state
//   - Delete: 404 means "already gone" → success (idempotent)
//   - Create/Update: 404 after operation → handled by resource logic
//
// Standard retry libraries would block or error on 404, breaking Terraform semantics.
//
// 425 is passed through for a different reason: it means "ask again shortly",
// and the caller polling an async operation owns that cadence. See Do.
//
// # Retry Strategy
//
// Only specific transient errors trigger retries:
//   - 429 (Too Many Requests): Respects Retry-After header (seconds or HTTP-date format)
//   - 502 (Bad Gateway): Temporary upstream issue
//   - 503 (Service Unavailable): Temporary server overload; respects Retry-After when present, else exponential backoff
//   - 504 (Gateway Timeout): Temporary timeout
//   - 409 (Conflict) with the Problem code idempotency_request_in_progress, on a
//     request that carries an Idempotency-Key: the request with that key is
//     still running, and sending the same request again is answered once it
//     completes
//
// A 429, 502, 503, 504 or 409 idempotency_request_in_progress whose Problem
// Details body says "retryable": false is not retried: the API states that the
// same request cannot succeed (for example 429 quota_exceeded). A body without
// the field is retried as before.
//
// Apart from the 404 and 425 passthroughs described above and below, all other
// 4xx/5xx errors are treated as permanent failures (no retry). This deliberately
// includes 524 — see httpStatusCloudflareTimeout.
//
// Every error for a response is an *apiError (see api_error.go): status,
// headers and body as fields, read with errors.As.
//
// # NOT Suitable For
//
// Do NOT use this client for:
//   - Non-DCI APIs that expect standard 404 handling
//   - APIs where 500 should be retried (we don't retry 500)
//   - APIs with different retry semantics
//
// If you need a general-purpose retry client, use go-retryablehttp instead.
type DCIRetryClient struct {
	client *http.Client

	// newBackOff builds the retry policy for a single Do call. When nil,
	// newRetryBackOff is used. Tests inject a fast policy so they do not sleep
	// for real — the backoff library's timer hook is unexported, so this is the
	// only way to control retry timing.
	//
	// This is deliberately a factory rather than a backoff.BackOff value:
	// ExponentialBackOff is not thread-safe and NextBackOff mutates its own
	// state, while one DCIRetryClient is shared by every resource for the whole
	// provider lifetime and Terraform runs operations concurrently. A shared
	// instance would have concurrent Do calls resetting and advancing each
	// other's intervals.
	newBackOff func() backoff.BackOff
}

// httpStatusCloudflareTimeout is Cloudflare's non-standard 524 "A Timeout
// Occurred" status, returned when the origin does not respond within the edge
// timeout (see cloudflareEdgeTimeout). Go's net/http has no constant for it.
//
// It is intentionally NOT retryable: the query already ran for the full edge
// timeout, so an immediate identical retry would only re-run an expensive query
// that is going to time out again. Falling through to the permanent-error branch
// turns it into one fast, self-explanatory failure.
const httpStatusCloudflareTimeout = 524

// Retry policy tuning. The DoiT API returns 429 without a Retry-After header,
// so the exponential policy — not the server's guidance — governs the pace of
// nearly every retry. It therefore starts conservatively: a 429 means the
// backend is already under pressure, and retrying a few hundred milliseconds
// later just sustains the condition.
const (
	retryInitialInterval = 2 * time.Second
	retryMultiplier      = 2.0
	retryMaxInterval     = 60 * time.Second

	// maxRetryAfter caps how long a server-supplied Retry-After is honored.
	// Without it, an outsized value (e.g. "86400") would sit and burn the whole
	// operation budget doing nothing: the retry loop waits on the context, so
	// once the wait reaches the operation timeout no retry can ever happen.
	//
	// It is deliberately tied to retryMaxInterval — we never wait longer than
	// our own policy's ceiling — which also keeps it well inside the smallest
	// operation default, so a capped wait still leaves budget for the retry it
	// was waiting for.
	maxRetryAfter = retryMaxInterval
)

// The Retry-After cap is only meaningful if a capped wait still leaves room for
// the retry itself. Enforced at compile time; see timeouts.go for the same
// technique applied to the timeout defaults, and for why this is uint64 rather
// than uint.
const _ = uint64(DefaultReadTimeout - maxRetryAfter - minRetryHeadroom)

// newRetryBackOff builds the default exponential retry policy.
//
// It returns the concrete type rather than backoff.BackOff so tests can assert
// on the configured fields directly.
func newRetryBackOff() *backoff.ExponentialBackOff {
	b := backoff.NewExponentialBackOff()
	b.InitialInterval = retryInitialInterval
	b.Multiplier = retryMultiplier
	b.MaxInterval = retryMaxInterval
	return b
}

// parseRetryAfter interprets an HTTP Retry-After header value for the retry
// path, returning the duration to wait and whether the header was usable.
//
// It clamps to [retryInitialInterval, maxRetryAfter] — the bounds tuned for
// retrying a 429. Async operation polling has its own, much tighter bounds; see
// parseRetryAfterBounded and the asyncPoll* constants in timeouts.go.
func parseRetryAfter(header string, now time.Time) (time.Duration, bool) {
	return parseRetryAfterBounded(header, now, retryInitialInterval, maxRetryAfter)
}

// parseRetryAfterBounded interprets an HTTP Retry-After header value, returning
// the duration to wait and whether the header was usable.
//
// Both forms from RFC 7231 are accepted: delay-seconds, and an HTTP-date (all
// three date formats, via http.ParseTime). An absent, malformed, or already-past
// value returns false, leaving the caller on its own fallback schedule.
//
// Non-positive values ("0", "-5", or a date already in the past) are rejected
// rather than honored as "retry immediately". Honoring them would be actively
// harmful twice over: it schedules a retry with no delay, and because the
// backoff library resets the exponential policy whenever a Retry-After is
// honored, a server repeatedly sending such a value would pin us to a flat
// cadence that never grows. Falling back instead keeps the waits spreading out.
//
// An honored value is clamped to [minWait, maxWait], so a date a few
// milliseconds out cannot produce a near-immediate retry either. The bounds are
// parameters rather than constants because the two callers want very different
// pacing: retrying a rate-limited request starts at seconds and tolerates a
// minute, while polling an async operation follows the API's own 1s-to-30s
// guidance.
func parseRetryAfterBounded(header string, now time.Time, minWait, maxWait time.Duration) (time.Duration, bool) {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0, false
	}

	var wait time.Duration
	if seconds, err := strconv.Atoi(header); err == nil {
		// Reject and cap in units of seconds, before converting to a Duration:
		// seconds * time.Second overflows int64 for large magnitudes, and a
		// large negative value would wrap to a positive duration that then
		// looks like a legitimate wait.
		if seconds <= 0 {
			return 0, false
		}
		if seconds >= int(maxWait/time.Second) {
			return maxWait, true
		}
		wait = time.Duration(seconds) * time.Second
	} else {
		t, parseErr := http.ParseTime(header)
		if parseErr != nil {
			return 0, false
		}
		wait = t.Sub(now)
	}

	if wait <= 0 {
		return 0, false
	}
	return min(max(wait, minWait), maxWait), true
}

// Do executes an HTTP request with retry logic for transient errors.
//
// # Request Body Handling
//
// The request body is buffered on first read to allow re-sending on retries.
// This is necessary because http.Request.Body is a one-time stream.
//
// # Status Code Behavior
//
// | Status Code | Behavior |
// |-------------|----------|
// | 200, 201, 202, 204 | Success - return response |
// | 404 | Pass through - NOT an error (for Terraform resource semantics) |
// | 425 | Pass through - NOT an error (caller owns the retry cadence) |
// | 429 | Retry with Retry-After or exponential backoff |
// | 503 | Retry with Retry-After when usable, else exponential backoff |
// | 502, 504 | Retry with exponential backoff |
// | 409 idempotency_request_in_progress | Retry the same request (same Idempotency-Key) with exponential backoff |
// | 429, 502, 503, 504, 409 in progress with "retryable": false | Permanent error - no retry |
// | 524 | Permanent error - no retry (Cloudflare edge timeout) |
// | Other 4xx/5xx | Permanent error - no retry |
//
// The pass-through case of the switch below is also what the retrystatus linter
// reads: it flags resource code that branches on any status not returned here.
//
// # Timeout
//
// The retry loop has no elapsed-time limit of its own (MaxElapsedTime is 0). It
// defers entirely to the deadline on the request's context, which is the
// Terraform operation timeout — see timeouts.go.
func (c *DCIRetryClient) Do(req *http.Request) (*http.Response, error) {
	// Preserve the original body for retries.
	// If the request has a body, we need to be able to re-read it on retries.
	var bodyBytes []byte
	if req.Body != nil && req.Body != http.NoBody {
		var err error
		bodyBytes, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to read request body: %w", err)
		}
		if closeErr := req.Body.Close(); closeErr != nil {
			log.Printf("[WARN] Error closing original request body: %v", closeErr)
		}
	}

	// lastFailure is the most recent retryable response (429, 502, 503, 504, or
	// 409 idempotency_request_in_progress).
	// The retry loop reports only the context error when the deadline ends it,
	// which hides why every attempt was refused, so it is attached to that error
	// below. The operation closure runs sequentially, so no lock is needed.
	var lastFailure *apiError

	// doAttempt sends one attempt and classifies the response. It returns a
	// response only for the statuses handed back to the caller.
	doAttempt := func(attemptReq *http.Request) (*http.Response, error) {
		// Whether the attempt began before the deadline. Asked now, because a
		// deadline that cuts the attempt off makes the context done by the time
		// it fails.
		attemptStartedLive := req.Context().Err() == nil

		resp, err := c.client.Do(attemptReq) //nolint:gosec // G704: host is operator-controlled provider config, paths are generated by oapi-codegen client
		if err != nil {
			if attemptStartedLive {
				// A real attempt got no response (it timed out, or the deadline
				// cut it off while unanswered), so an earlier refusal is no
				// longer the latest word and must not be reported as why the
				// retries ended. An attempt that never started because the
				// deadline had already passed says nothing new.
				lastFailure = nil
			}
			return nil, err
		}

		// A response arrived, so whatever an earlier attempt was refused with is
		// no longer the latest word. The retryable statuses below record theirs.
		lastFailure = nil

		// Retryable status codes:
		// - 429: Too Many Requests (rate limiting)
		// - 502: Bad Gateway (temporary upstream issue)
		// - 503: Service Unavailable (temporary server overload)
		// - 504: Gateway Timeout (temporary timeout)
		switch resp.StatusCode {
		case http.StatusTooManyRequests:
			// Respect Retry-After header if present
			retryAfter := resp.Header.Get("Retry-After")
			lastFailure = retryableFailure(resp)
			if lastFailure.declinesRetry() {
				return nil, declinedRetry(&lastFailure)
			}

			if wait, ok := parseRetryAfter(retryAfter, time.Now()); ok {
				tflog.Debug(req.Context(), "Rate limited, honoring Retry-After", map[string]any{
					"url":         req.URL.String(),
					"retry_after": retryAfter,
					"wait":        wait.String(),
				})
				return nil, &backoff.RetryAfterError{Duration: wait}
			}
			tflog.Debug(req.Context(), "Rate limited, falling back to exponential backoff", map[string]any{
				"url":         req.URL.String(),
				"retry_after": retryAfter,
			})
			return nil, fmt.Errorf("rate limit exceeded: %d", resp.StatusCode)

		case http.StatusServiceUnavailable:
			// Some endpoints (e.g. Slack channel discovery) send Retry-After on a
			// 503. Honor it when usable; otherwise fall back to exponential backoff.
			retryAfter := resp.Header.Get("Retry-After")
			lastFailure = retryableFailure(resp)
			if lastFailure.declinesRetry() {
				return nil, declinedRetry(&lastFailure)
			}
			if wait, ok := parseRetryAfter(retryAfter, time.Now()); ok {
				tflog.Debug(req.Context(), "Service unavailable, honoring Retry-After", map[string]any{
					"url":         req.URL.String(),
					"retry_after": retryAfter,
					"wait":        wait.String(),
				})
				return nil, &backoff.RetryAfterError{Duration: wait}
			}
			return nil, fmt.Errorf("temporary server error: %d", resp.StatusCode)

		case http.StatusBadGateway, http.StatusGatewayTimeout:
			// Temporary server errors - retry with backoff
			lastFailure = retryableFailure(resp)
			if lastFailure.declinesRetry() {
				return nil, declinedRetry(&lastFailure)
			}
			return nil, fmt.Errorf("temporary server error: %d", resp.StatusCode)

		case http.StatusConflict:
			// A 409 is final, except when the Idempotency-Key of this request
			// belongs to a request that is still running: typically the
			// attempt that a 502, 503 or 504 cut off. Sending the same request
			// (same key) again is answered once that one completes, with its
			// result. A new key instead would run the write a second time.
			failure := permanentFailure(resp)
			if req.Header.Get("Idempotency-Key") != "" {
				if problem, ok := failure.problem(); ok && problem.Code == problemCodeIdempotencyInProgress && !failure.declinesRetry() {
					failure.capForRetry()
					lastFailure = failure
					tflog.Debug(req.Context(), "Request with this Idempotency-Key still in progress, retrying", map[string]any{
						"url": req.URL.String(),
					})
					return nil, fmt.Errorf("idempotent request in progress: %d", resp.StatusCode)
				}
			}
			return nil, backoff.Permanent(failure)

		case http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNoContent,
			http.StatusNotFound,           // 404 - INTENTIONALLY passed through for Terraform resource semantics
			http.StatusPreconditionFailed, // 412 - INTENTIONALLY passed through, see below
			http.StatusTooEarly:           // 425 - INTENTIONALLY passed through, see below
			// These codes don't need retry - return response for downstream handling
			// Note: 404 is NOT an error here. Resource handlers interpret it contextually:
			// - Read: externally deleted → remove from state
			// - Delete: already gone → success
			//
			// 412 means the If-Match ETag is stale. Resources that send If-Match
			// refetch the current ETag and retry their delete once, so they need
			// the status; every other caller reports it as an error.
			//
			// 425 is likewise not an error: the async report results endpoint
			// returns it while an operation's result is still being written.
			// The caller waits and asks again on its own schedule, so it has to
			// be able to see the status rather than a transport error. Retrying
			// it here instead would be wrong — the poll loop, not the retry
			// policy, owns that cadence.
			return resp, nil

		default:
			// All other status codes are considered permanent errors
			// This includes:
			// - 4xx client errors (400, 401, 403, etc.)
			// - 5xx server errors that shouldn't be retried (500, 501, etc.)
			// - 524 (httpStatusCloudflareTimeout): the edge already waited out
			//   the full origin timeout, so retrying re-runs a query that will
			//   time out again. Failing fast here is what surfaces the 524 to
			//   the user instead of an opaque deadline error.
			if resp.StatusCode >= 400 {
				return nil, backoff.Permanent(permanentFailure(resp))
			}
			// 2xx and 3xx codes that aren't explicitly handled above
			return resp, nil
		}
	}

	// operation runs one attempt on a context of its own. An attempt that ends
	// in a retry or an error is torn down at once, which also ends a read of a
	// body the retry gave up on (see retryableFailure), so abandoned attempts do
	// not pile up behind the retries. A response handed back is torn down when
	// the caller closes its body, since the caller reads it later.
	operation := func() (*http.Response, error) {
		attemptCtx, cancelAttempt := context.WithCancel(req.Context())
		attemptReq := req.Clone(attemptCtx)

		// Reset the body for each retry attempt
		if bodyBytes != nil {
			attemptReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			attemptReq.ContentLength = int64(len(bodyBytes))
		}

		resp, err := doAttempt(attemptReq)
		if err != nil || resp == nil {
			cancelAttempt()
			return resp, err
		}
		resp.Body = &cancelOnCloseBody{ReadCloser: resp.Body, cancel: cancelAttempt}
		return resp, nil
	}

	// A fresh policy per call: ExponentialBackOff is not thread-safe, and this
	// client is shared across concurrent Terraform operations.
	newBackOff := c.newBackOff
	if newBackOff == nil {
		newBackOff = func() backoff.BackOff { return newRetryBackOff() }
	}

	// Retry with exponential backoff. MaxElapsedTime is disabled (0) so the
	// retry loop defers entirely to the provided context's deadline
	// (e.g., Terraform's timeouts {} block).
	resp, err := backoff.Retry(req.Context(), operation,
		backoff.WithBackOff(newBackOff()),
		backoff.WithMaxElapsedTime(0),
	)
	if err != nil && lastFailure != nil && req.Context().Err() != nil {
		// The deadline or a cancellation ended the retries. Say what the API was
		// answering, so a 429 that held every attempt (for example the cap on
		// active report operations) is not reported as a bare timeout.
		return resp, fmt.Errorf("%w (last response before giving up: %w)", err, lastFailure)
	}
	return resp, err
}

// cancelOnCloseBody ends the context of the attempt that produced a response
// once the caller closes the body.
type cancelOnCloseBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelOnCloseBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

// apiClients holds the generated clients of both API generations: v1
// (OpenAPI/openapi_spec_full.yml, package models) and v2 (api-specs
// external-api-v2, package modelsv2). The provider builds one value in
// Configure and hands it to every resource and data source as provider data
// (see provider_data.go).
//
// Both clients share one transport and one request editor, so they send the
// same token, User-Agent and X-Tenant-Id, use the same host, and retry through
// the same DCIRetryClient.
type apiClients struct {
	v1 *models.ClientWithResponses
	v2 *modelsv2.ClientWithResponses
}

// NewClient creates a new v1 API client with retry logic.
//
// The terraformVersion and providerVersion parameters are used to construct
// a User-Agent header following HashiCorp conventions:
//
//	Terraform/{tfVersion} terraform-provider-doit/{provVersion}
//
// The TF_APPEND_USER_AGENT environment variable is also respected, allowing
// users to append custom identifiers (e.g., CI system, org name).
//
// The provider itself uses newAPIClients, which builds the v2 client next to
// this one. NewClient stays for callers that only need v1, such as the
// acceptance test sweepers.
func NewClient(host, apiToken, customerContext, terraformVersion, providerVersion string, requestTimeout time.Duration) (*models.ClientWithResponses, error) {
	return newClientWithHTTPClient(host, apiToken, customerContext, terraformVersion, providerVersion, &http.Client{
		Timeout: requestTimeout,
	})
}

// newAPIClients creates the v1 and v2 API clients on one transport with a
// per-request timeout of requestTimeout. See NewClient for the User-Agent.
func newAPIClients(host, apiToken, customerContext, terraformVersion, providerVersion string, requestTimeout time.Duration) (*apiClients, error) {
	return newAPIClientsWithHTTPClient(host, apiToken, customerContext, terraformVersion, providerVersion, &http.Client{
		Timeout: requestTimeout,
	})
}

// newClientWithHTTPClient creates a v1 client using an explicit *http.Client.
// This allows test servers (such as httptest.NewTestServer) to route in-memory
// without TCP listeners.
func newClientWithHTTPClient(host, apiToken, customerContext, terraformVersion, providerVersion string, httpClient *http.Client) (*models.ClientWithResponses, error) {
	clients, err := newAPIClientsWithHTTPClient(host, apiToken, customerContext, terraformVersion, providerVersion, httpClient)
	if err != nil {
		return nil, err
	}
	return clients.v1, nil
}

// newAPIClientsWithHTTPClient creates both clients using an explicit
// *http.Client, wrapped once in a DCIRetryClient that both share.
func newAPIClientsWithHTTPClient(host, apiToken, customerContext, terraformVersion, providerVersion string, httpClient *http.Client) (*apiClients, error) {
	if err := validateAPIHost(host); err != nil {
		return nil, err
	}
	retryClient := &DCIRetryClient{
		client: httpClient,
	}
	editor := newRequestEditor(apiToken, customerContext, terraformVersion, providerVersion)

	v1, err := models.NewClientWithResponses(host,
		models.WithHTTPClient(retryClient),
		models.WithRequestEditorFn(editor))
	if err != nil {
		return nil, fmt.Errorf("creating the v1 API client: %w", err)
	}
	v2, err := modelsv2.NewClientWithResponses(host,
		modelsv2.WithHTTPClient(retryClient),
		modelsv2.WithRequestEditorFn(editor))
	if err != nil {
		return nil, fmt.Errorf("creating the v2 API client: %w", err)
	}
	return &apiClients{v1: v1, v2: v2}, nil
}

// validateAPIHost accepts a host only if requests to it can reach a server: an
// http or https scheme and a non-empty hostname. Those are the two things the
// transport needs from the URL. Without them every request fails without
// reaching an API, either in the transport (no scheme, unsupported scheme) or
// by dialing the local machine (a port with no hostname, such as
// "https://:443"). The retry client cannot tell those failures from transient
// network errors and retries them until the context deadline, which reports a
// timeout instead of the misconfiguration.
//
// The standard library has no validator for this: url.Parse and
// url.ParseRequestURI are lenient parsers and accept "htps://api.doit.com",
// "https://" and "https://:443".
func validateAPIHost(host string) error {
	u, err := url.Parse(host)
	if err != nil {
		return fmt.Errorf("invalid API host %q: %w", host, err)
	}
	// url.Parse lowercases the scheme, so "HTTPS://..." is accepted too.
	// Hostname() is empty both without a host part and with a port only.
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("invalid API host %q: must be an absolute http or https URL such as %s", host, HostURL)
	}
	return nil
}

// newRequestEditor returns the request editor of both clients: the bearer
// token, the User-Agent and, when set, the X-Tenant-Id header.
func newRequestEditor(apiToken, customerContext, terraformVersion, providerVersion string) func(context.Context, *http.Request) error {
	ts := oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: apiToken},
	)

	userAgent := fmt.Sprintf("Terraform/%s terraform-provider-doit/%s", terraformVersion, providerVersion)
	if add := strings.TrimSpace(os.Getenv("TF_APPEND_USER_AGENT")); add != "" {
		userAgent += " " + add
	}

	return func(_ context.Context, req *http.Request) error {
		token, err := ts.Token()
		if err != nil {
			return err
		}
		token.SetAuthHeader(req)
		req.Header.Set("User-Agent", userAgent)
		if customerContext != "" {
			// DoiT employees scope requests to a customer via the
			// X-Tenant-Id header. This replaced the former
			// customerContext query parameter.
			req.Header.Set("X-Tenant-Id", customerContext)
		}
		return nil
	}
}
