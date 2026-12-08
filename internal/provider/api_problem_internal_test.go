package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/cenkalti/backoff/v5"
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

	minimal := apiErrorDetail("Could not read", testFailure(404, nil, `{"code":"not_found"}`))
	if want := "Could not read: The API refused the request (HTTP 404, not_found)."; minimal != want {
		t.Errorf("apiErrorDetail(minimal) = %q, want %q", minimal, want)
	}

	plain := apiErrorDetail("Could not read", errors.New("dial tcp: connection refused"))
	if want := "Could not read: dial tcp: connection refused"; plain != want {
		t.Errorf("apiErrorDetail(plain) = %q, want %q", plain, want)
	}
}

// fastProblemRetry is a wait policy for tests: no real sleeping.
func fastProblemRetry() backoff.BackOff { return backoff.NewConstantBackOff(time.Millisecond) }

func TestRetryOnProblemCodes(t *testing.T) {
	t.Parallel()

	refusal := func(code string, retryable *bool, header http.Header) error {
		field := ""
		if retryable != nil {
			field = fmt.Sprintf(`,"retryable":%t`, *retryable)
		}
		return fmt.Errorf("creating: %w", testFailure(422, header, fmt.Sprintf(`{"code":%q%s}`, code, field)))
	}
	codes := []string{"onboarding.billing_export_not_ready"}

	t.Run("listed retryable code is retried with a new key each time", func(t *testing.T) {
		t.Parallel()
		var keys []string
		err := retryOnProblemCodesWith(t.Context(), codes, fastProblemRetry, func(key string) error {
			keys = append(keys, key)
			if len(keys) < 3 {
				return refusal("onboarding.billing_export_not_ready", new(true), nil)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("error = %v, want success on the third attempt", err)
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

	for _, tt := range []struct {
		name string
		err  error
	}{
		{"unlisted code", refusal("onboarding.billing_connection_activating", new(true), nil)},
		{"retryable false", refusal("onboarding.billing_export_not_ready", new(false), nil)},
		{"retryable missing", refusal("onboarding.billing_export_not_ready", nil, nil)},
		{"not a problem", errors.New("dial tcp: connection refused")},
	} {
		t.Run(tt.name+" is returned at once", func(t *testing.T) {
			t.Parallel()
			calls := 0
			err := retryOnProblemCodesWith(t.Context(), codes, fastProblemRetry, func(string) error {
				calls++
				return tt.err
			})
			if calls != 1 || !errors.Is(err, tt.err) {
				t.Errorf("calls = %d, error = %v; want 1 call returning the error", calls, err)
			}
		})
	}

	t.Run("Retry-After is honored", func(t *testing.T) {
		t.Parallel()
		var mu sync.Mutex
		var times []time.Time
		err := retryOnProblemCodesWith(t.Context(), codes, fastProblemRetry, func(string) error {
			mu.Lock()
			defer mu.Unlock()
			times = append(times, time.Now())
			if len(times) == 1 {
				return refusal("onboarding.billing_export_not_ready", new(true), http.Header{"Retry-After": {"2"}})
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if gap := times[1].Sub(times[0]); gap < 2*time.Second {
			t.Errorf("waited %v, want the Retry-After of 2s", gap)
		}
	})

	t.Run("production policy", func(t *testing.T) {
		t.Parallel()
		if got := newProblemRetryBackOff().NextBackOff(); got != problemRetryInterval {
			t.Errorf("wait = %v, want problemRetryInterval (%v)", got, problemRetryInterval)
		}
		// A final refusal returns at once through the production entry point,
		// without waiting problemRetryInterval.
		want := refusal("onboarding.billing_export_not_ready", new(false), nil)
		calls := 0
		err := retryOnProblemCodes(t.Context(), codes, func(string) error {
			calls++
			return want
		})
		if calls != 1 || !errors.Is(err, want) {
			t.Errorf("calls = %d, error = %v; want 1 call returning the refusal", calls, err)
		}
	})

	t.Run("context end returns the last error", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		slow := func() backoff.BackOff { return backoff.NewConstantBackOff(time.Hour) }
		want := refusal("onboarding.billing_export_not_ready", new(true), nil)
		err := retryOnProblemCodesWith(ctx, codes, slow, func(string) error { return want })
		if !errors.Is(err, want) {
			t.Errorf("error = %v, want the last refusal", err)
		}
	})
}
