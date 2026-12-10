package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func testFailure(status int, header http.Header, body string) *apiError {
	return &apiError{StatusCode: status, Header: header, Body: []byte(body)}
}

func TestProblemFromError(t *testing.T) {
	t.Parallel()

	full := `{"type":"https://developer.doit.com/errors/validation_failed","title":"The request failed validation","status":422,` +
		`"detail":"exportDatasetId is missing","instance":"https://api.doit.com/requests/req_from_instance","code":"validation_failed",` +
		`"retryable":false,"details":[{"issue":"required","field":"exportDatasetId"},{"issue":"other"}],"docsUrl":"https://developer.doit.com/docs/errors/validation_failed","extra":1}`

	tests := []struct {
		name          string
		err           error
		wantOK        bool
		wantCode      string
		wantRetryable *bool
		wantRequestID string
	}{
		{name: "nil", err: nil},
		{name: "not an API error", err: errors.New("dial tcp: connection refused")},
		{name: "full problem", err: testFailure(422, nil, full), wantOK: true, wantCode: "validation_failed", wantRetryable: new(false), wantRequestID: "req_from_instance"},
		{name: "request ID header wins", err: testFailure(422, http.Header{"Request-Id": {"req_from_header"}}, full), wantOK: true, wantCode: "validation_failed", wantRetryable: new(false), wantRequestID: "req_from_header"},
		{name: "retryable missing", err: testFailure(429, nil, `{"code":"too_many_active_operations_for_user","status":429}`), wantOK: true, wantCode: "too_many_active_operations_for_user"},
		{name: "wrapped", err: fmt.Errorf("creating: %w", testFailure(409, nil, `{"code":"conflict","retryable":false}`)), wantOK: true, wantCode: "conflict", wantRetryable: new(false)},
		{name: "not JSON", err: testFailure(502, nil, "<html>bad gateway</html>")},
		{name: "JSON without code", err: testFailure(400, nil, `{"error":"bad request"}`)},
		{name: "truncated", err: &apiError{StatusCode: 429, Body: []byte(`{"code":"rate_limited"}`), Truncated: true}},
		{
			name: "deadline with the last response attached",
			err:  fmt.Errorf("%w (last response before giving up: %w)", context.DeadlineExceeded, testFailure(429, nil, `{"code":"rate_limited","retryable":true}`)),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			problem, ok := problemFromError(tt.err)
			if ok != tt.wantOK {
				t.Fatalf("problemFromError() ok = %v, want %v (problem %+v)", ok, tt.wantOK, problem)
			}
			if !ok {
				return
			}
			if problem.Code != tt.wantCode {
				t.Errorf("Code = %q, want %q", problem.Code, tt.wantCode)
			}
			if (problem.Retryable == nil) != (tt.wantRetryable == nil) ||
				(problem.Retryable != nil && *problem.Retryable != *tt.wantRetryable) {
				t.Errorf("Retryable = %v, want %v", problem.Retryable, tt.wantRetryable)
			}
			if got := problem.RequestID(); got != tt.wantRequestID {
				t.Errorf("RequestID() = %q, want %q", got, tt.wantRequestID)
			}
			if problem.Status == 0 {
				t.Error("Status = 0, want the response status")
			}
		})
	}
}

func TestAPIErrorDetail(t *testing.T) {
	t.Parallel()

	body := `{"title":"The request failed validation.","status":422,"detail":"exportDatasetId is missing",` +
		`"instance":"https://api.doit.com/requests/req_1","code":"validation_failed","retryable":false,` +
		`"details":[{"issue":"required","field":"exportDatasetId"},{"issue":"other"}],"docsUrl":"https://developer.doit.com/docs/errors/validation_failed"}`
	got := apiErrorDetail("Could not connect the billing account", testFailure(422, nil, body))
	want := "Could not connect the billing account: The request failed validation (HTTP 422, validation_failed).\n\n" +
		"exportDatasetId is missing\n\n" +
		"- exportDatasetId: required\n" +
		"- other\n\n" +
		"Request ID: req_1\n" +
		"Documentation: https://developer.doit.com/docs/errors/validation_failed"
	if got != want {
		t.Errorf("apiErrorDetail() =\n%s\nwant\n%s", got, want)
	}

	// An entry names its feature when it has no field, and carries its message.
	entitled := apiErrorDetail("Could not update", testFailure(422, nil,
		`{"code":"validation_failed","details":[{"featureId":"cloud-diagrams","issue":"feature_not_entitled","message":"Feature is not included in the customer's plan"},`+
			`{"field":"tenantId","featureId":"ignored","issue":"invalid","message":"Not a UUID"},{"issue":"bare","message":"only a message"}]}`))
	wantEntitled := "Could not update: The API refused the request (HTTP 422, validation_failed).\n\n" +
		"- cloud-diagrams: feature_not_entitled (Feature is not included in the customer's plan)\n" +
		"- tenantId: invalid (Not a UUID)\n" +
		"- bare (only a message)"
	if entitled != wantEntitled {
		t.Errorf("apiErrorDetail(details with featureId and message) =\n%s\nwant\n%s", entitled, wantEntitled)
	}

	// AWS billing details carry the failed step and the accounts a delete is
	// blocked by.
	billing := apiErrorDetail("Could not onboard",
		testFailure(422, nil, `{"code":"onboarding.billing_activation_failed","details":[{"field":"exportName","issue":"export_not_found","step":"activation"},{"issue":"role_not_assumable","step":"export_discovery"}]}`))
	if want := "Could not onboard: The API refused the request (HTTP 422, onboarding.billing_activation_failed).\n\n" +
		"- exportName: export_not_found (step activation)\n" +
		"- role_not_assumable (step export_discovery)"; billing != want {
		t.Errorf("apiErrorDetail(steps) =\n%s\nwant\n%s", billing, want)
	}
	blocked := apiErrorDetail("Could not delete",
		testFailure(409, nil, `{"code":"delete_blocked_by_dependencies","details":[{"issue":"dependent_resource","accountId":"111111111111"},{"issue":"dependent_resource","field":"id","accountId":"222222222222"}]}`))
	if want := "Could not delete: The API refused the request (HTTP 409, delete_blocked_by_dependencies).\n\n" +
		"- account 111111111111: dependent_resource\n" +
		"- account 222222222222: dependent_resource"; blocked != want {
		t.Errorf("apiErrorDetail(accounts) =\n%s\nwant\n%s", blocked, want)
	}

	minimal := apiErrorDetail("Could not read", testFailure(404, nil, `{"code":"not_found"}`))
	if want := "Could not read: The API refused the request (HTTP 404, not_found)."; minimal != want {
		t.Errorf("apiErrorDetail(minimal) = %q, want %q", minimal, want)
	}

	docsOnly := apiErrorDetail("Could not read", testFailure(400, nil, `{"code":"bad","detail":"d","docsUrl":"https://developer.doit.com/docs/errors/bad"}`))
	if want := "Could not read: The API refused the request (HTTP 400, bad).\n\nd\n\nDocumentation: https://developer.doit.com/docs/errors/bad"; docsOnly != want {
		t.Errorf("apiErrorDetail(docs without request ID) = %q, want %q", docsOnly, want)
	}

	idOnly := apiErrorDetail("Could not read", testFailure(400, http.Header{"Request-Id": {"req_2"}}, `{"code":"bad"}`))
	if want := "Could not read: The API refused the request (HTTP 400, bad).\n\nRequest ID: req_2"; idOnly != want {
		t.Errorf("apiErrorDetail(request ID without docs) = %q, want %q", idOnly, want)
	}

	// The response status is what happened; a body that says otherwise must not
	// turn a server failure into a client refusal.
	mismatched := apiErrorDetail("Could not read", testFailure(500, nil, `{"status":422,"code":"bad"}`))
	if want := "Could not read: The API refused the request (HTTP 500, bad)."; mismatched != want {
		t.Errorf("apiErrorDetail(500 with body status 422) = %q, want %q", mismatched, want)
	}

	plain := apiErrorDetail("Could not read", errors.New("dial tcp: connection refused"))
	if want := "Could not read: dial tcp: connection refused"; plain != want {
		t.Errorf("apiErrorDetail(plain) = %q, want %q", plain, want)
	}
}

// problemRefusal is an API refusal as the retry client reports it.
func problemRefusal(code string, retryable *bool, header http.Header) error {
	field := ""
	if retryable != nil {
		field = fmt.Sprintf(`,"retryable":%t`, *retryable)
	}
	return fmt.Errorf("creating: %w", testFailure(422, header, fmt.Sprintf(`{"code":%q%s}`, code, field)))
}

// retryTripwire bounds the contexts of the retry tests that are expected to
// finish early. It is not a multiple of problemRetryInterval or of the
// transport tests' retryInterval, so on a failure path the deadline and a
// retry never come due at the same virtual instant.
const retryTripwire = 10*time.Minute + 7*time.Second

// TestRetryOnProblemCodes runs the helper on virtual time with its production
// wait (problemRetryInterval), so the elapsed times are exact.
func TestRetryOnProblemCodes(t *testing.T) {
	codes := []string{"onboarding.billing_export_not_ready"}

	t.Run("listed retryable code is retried with a new key each time", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), retryTripwire)
			defer cancel()
			var keys []string
			start := time.Now()
			err := retryOnProblemCodes(ctx, codes, func(key string) error {
				keys = append(keys, key)
				if len(keys) < 3 {
					return problemRefusal("onboarding.billing_export_not_ready", new(true), nil)
				}
				return nil
			})
			if err != nil {
				t.Fatalf("error = %v, want success on the third attempt", err)
			}
			if elapsed := time.Since(start); elapsed != 2*problemRetryInterval {
				t.Errorf("elapsed = %v, want two waits of problemRetryInterval (%v)", elapsed, 2*problemRetryInterval)
			}
			if len(keys) != 3 {
				t.Fatalf("attempts = %d, want 3", len(keys))
			}
			sorted := slices.Clone(keys)
			slices.Sort(sorted)
			if len(slices.Compact(sorted)) != 3 || slices.Contains(keys, "") {
				t.Errorf("keys = %q, want three distinct non-empty keys", keys)
			}
		})
	})

	for _, tt := range []struct {
		name string
		err  error
	}{
		{"unlisted code", problemRefusal("onboarding.billing_connection_activating", new(true), nil)},
		{"retryable false", problemRefusal("onboarding.billing_export_not_ready", new(false), nil)},
		{"retryable missing", problemRefusal("onboarding.billing_export_not_ready", nil, nil)},
		{"not a problem", errors.New("dial tcp: connection refused")},
		// A 5xx does not guarantee the request had no effect, so it is never
		// retried with a new key, whatever its body says. The body's status
		// field (422) must not override the response's.
		{"500 with a listed retryable code", testFailure(500, nil, `{"status":422,"code":"onboarding.billing_export_not_ready","retryable":true}`)},
	} {
		t.Run(tt.name+" is returned at once", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), retryTripwire)
				defer cancel()
				calls := 0
				start := time.Now()
				err := retryOnProblemCodes(ctx, codes, func(string) error {
					calls++
					return tt.err
				})
				if calls != 1 || err != tt.err { //nolint:errorlint // the very error must come back unwrapped
					t.Errorf("calls = %d, error = %v; want 1 call returning the error", calls, err)
				}
				if elapsed := time.Since(start); elapsed != 0 {
					t.Errorf("elapsed = %v, want no wait", elapsed)
				}
			})
		})
	}

	t.Run("Retry-After is honored", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), retryTripwire)
			defer cancel()
			calls := 0
			start := time.Now()
			err := retryOnProblemCodes(ctx, codes, func(string) error {
				calls++
				if calls == 1 {
					return problemRefusal("onboarding.billing_export_not_ready", new(true), http.Header{"Retry-After": {"7"}})
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if elapsed := time.Since(start); elapsed != 7*time.Second {
				t.Errorf("elapsed = %v, want the Retry-After of 7s", elapsed)
			}
		})
	})

	// An attempt that the context cuts off (as the retry client reports it:
	// a context error, no response) keeps the previous refusal attached.
	t.Run("attempt cut off by the context", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), retryTripwire)
			defer cancel()
			calls := 0
			err := retryOnProblemCodes(ctx, codes, func(string) error {
				calls++
				if calls == 1 {
					return problemRefusal("onboarding.billing_export_not_ready", new(true), nil)
				}
				cancel()
				return fmt.Errorf("Post \"https://api.doit.com/x\": %w", ctx.Err())
			})
			if calls != 2 {
				t.Errorf("calls = %d, want 2", calls)
			}
			if !errors.Is(err, context.Canceled) {
				t.Errorf("errors.Is(%v, Canceled) = false", err)
			}
			if failure, ok := asAPIError(err); !ok || failure.StatusCode != 422 {
				t.Errorf("error = %v, want the refusal attached", err)
			}
			if _, ok := problemFromError(err); ok {
				t.Error("problemFromError() = true, want false for an error the context ended")
			}
		})
	})

	// The deadline and the retry timer come due at the same virtual instant
	// (here on purpose), so the helper may wake for the retry and start an
	// attempt that the deadline cuts off. Either way the result must be the
	// deadline with the last refusal attached. Repeated, because a single run
	// may pass by luck: the losing order showed up in about 2% of runs.
	t.Run("deadline and retry due together", func(t *testing.T) {
		for range 50 {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), problemRetryInterval)
				defer cancel()
				calls := 0
				err := retryOnProblemCodes(ctx, codes, func(string) error {
					calls++
					if ctx.Err() != nil {
						// What an HTTP call on an expired context returns.
						return ctx.Err()
					}
					return problemRefusal("onboarding.billing_export_not_ready", new(true), nil)
				})
				if calls > 2 {
					t.Errorf("calls = %d, want at most 2", calls)
				}
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("errors.Is(%v, DeadlineExceeded) = false", err)
				}
				if _, ok := asAPIError(err); !ok {
					t.Errorf("error = %v, want the last refusal attached", err)
				}
			})
		}
	})

	// The context ends during a wait. The result must say so, keep the last
	// refusal reachable for the message, and not read as a plain refusal.
	for _, tt := range []struct {
		name      string
		stop      func(context.Context) (context.Context, context.CancelFunc)
		wantErr   error
		wantAt    time.Duration
		wantCalls int
	}{
		{
			name: "deadline",
			stop: func(ctx context.Context) (context.Context, context.CancelFunc) {
				return context.WithTimeout(ctx, 20*time.Second)
			},
			wantErr:   context.DeadlineExceeded,
			wantAt:    20 * time.Second,
			wantCalls: 2, // at 0s and 15s
		},
		{
			name: "cancellation",
			stop: func(ctx context.Context) (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(ctx)
				time.AfterFunc(5*time.Second, cancel)
				return ctx, cancel
			},
			wantErr:   context.Canceled,
			wantAt:    5 * time.Second,
			wantCalls: 1,
		},
	} {
		t.Run("context "+tt.name+" during the wait", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := tt.stop(t.Context())
				defer cancel()
				calls := 0
				start := time.Now()
				err := retryOnProblemCodes(ctx, codes, func(string) error {
					calls++
					return problemRefusal("onboarding.billing_export_not_ready", new(true), nil)
				})
				if elapsed := time.Since(start); elapsed != tt.wantAt {
					t.Errorf("elapsed = %v, want %v", elapsed, tt.wantAt)
				}
				if calls != tt.wantCalls {
					t.Errorf("calls = %d, want %d", calls, tt.wantCalls)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("errors.Is(%v, %v) = false", err, tt.wantErr)
				}
				if failure, ok := asAPIError(err); !ok || failure.StatusCode != 422 {
					t.Errorf("error = %v, want the last refusal attached", err)
				}
				if problem, ok := problemFromError(err); ok {
					t.Errorf("problemFromError() = %+v, want false for an error the context ended", problem)
				}
			})
		})
	}
}

// TestRetryOnProblemCodesRegardlessOfFlag: a listed code is retried whatever
// its retryable field says (onboarding.billing_account_busy is documented as
// "retry later" but carries retryable: false); everything else is returned at
// once, as for retryOnProblemCodes.
func TestRetryOnProblemCodesRegardlessOfFlag(t *testing.T) {
	codes := []string{"onboarding.billing_account_busy"}

	for _, tt := range []struct {
		name      string
		retryable *bool
	}{
		{"retryable false", new(false)},
		{"retryable true", new(true)},
		{"retryable missing", nil},
	} {
		t.Run("listed code, "+tt.name+", is retried with a new key, honouring Retry-After", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), retryTripwire)
				defer cancel()
				var keys []string
				start := time.Now()
				err := retryOnProblemCodesRegardlessOfFlag(ctx, codes, func(key string) error {
					keys = append(keys, key)
					switch len(keys) {
					case 1:
						return problemRefusal("onboarding.billing_account_busy", tt.retryable, http.Header{"Retry-After": {"7"}})
					case 2:
						return problemRefusal("onboarding.billing_account_busy", tt.retryable, nil)
					}
					return nil
				})
				if err != nil {
					t.Fatalf("error = %v, want success on the third attempt", err)
				}
				if elapsed, want := time.Since(start), 7*time.Second+problemRetryInterval; elapsed != want {
					t.Errorf("elapsed = %v, want %v (Retry-After, then problemRetryInterval)", elapsed, want)
				}
				sorted := slices.Clone(keys)
				slices.Sort(sorted)
				if len(keys) != 3 || len(slices.Compact(sorted)) != 3 || slices.Contains(keys, "") {
					t.Errorf("keys = %q, want three distinct non-empty keys", keys)
				}
			})
		})
	}

	for _, tt := range []struct {
		name string
		err  error
	}{
		{"unlisted code", problemRefusal("onboarding.billing_activation_failed", new(false), nil)},
		{"not a problem", errors.New("dial tcp: connection refused")},
		{"500 with a listed code", testFailure(500, nil, `{"code":"onboarding.billing_account_busy","retryable":false}`)},
	} {
		t.Run(tt.name+" is returned at once", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), retryTripwire)
				defer cancel()
				calls := 0
				start := time.Now()
				err := retryOnProblemCodesRegardlessOfFlag(ctx, codes, func(string) error {
					calls++
					return tt.err
				})
				if calls != 1 || err != tt.err { //nolint:errorlint // the very error must come back unwrapped
					t.Errorf("calls = %d, error = %v; want 1 call returning the error", calls, err)
				}
				if elapsed := time.Since(start); elapsed != 0 {
					t.Errorf("elapsed = %v, want no wait", elapsed)
				}
			})
		})
	}

	// A Retry-After above maxRetryAfter is waited for maxRetryAfter (the cap
	// parseRetryAfter applies to every retry): the attempt comes early, is
	// refused again with the remaining delay, and the next one succeeds at the
	// server's time.
	t.Run("Retry-After above the cap", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), retryTripwire)
			defer cancel()
			start := time.Now()
			var waits []time.Duration
			err := retryOnProblemCodesRegardlessOfFlag(ctx, codes, func(string) error {
				waits = append(waits, time.Since(start))
				if remaining := 120*time.Second - time.Since(start); remaining > 0 {
					return problemRefusal("onboarding.billing_account_busy", new(false),
						http.Header{"Retry-After": {strconv.Itoa(int(remaining.Seconds()))}})
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if want := []time.Duration{0, maxRetryAfter, 120 * time.Second}; !slices.Equal(waits, want) {
				t.Errorf("attempts at %v, want %v", waits, want)
			}
		})
	})

	t.Run("deadline during the wait reports the refusal", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute+3*time.Second)
			defer cancel()
			calls := 0
			start := time.Now()
			err := retryOnProblemCodesRegardlessOfFlag(ctx, codes, func(string) error {
				calls++
				return problemRefusal("onboarding.billing_account_busy", new(false), nil)
			})
			if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "onboarding.billing_account_busy") {
				t.Errorf("error = %v, want the deadline with the busy refusal attached", err)
			}
			if _, ok := problemFromError(err); ok {
				t.Error("problemFromError reports the refusal; a timeout must not read as a final refusal")
			}
			if elapsed, want := time.Since(start), time.Minute+3*time.Second; elapsed != want {
				t.Errorf("elapsed = %v, want %v", elapsed, want)
			}
			if calls != 5 {
				t.Errorf("calls = %d, want 5 (at 0, 15, 30, 45 and 60s)", calls)
			}
		})
	})
}
