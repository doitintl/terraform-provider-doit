package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cenkalti/backoff/v5"
)

// problemBody renders a Problem Details body. retryable is omitted when nil,
// as the async report 429 does.
func problemBody(status int, code string, retryable *bool) string {
	field := ""
	if retryable != nil {
		field = fmt.Sprintf(`,"retryable":%t`, *retryable)
	}
	return fmt.Sprintf(`{"type":"https://developer.doit.com/errors/%[2]s","title":"t","status":%[1]d,"detail":"d","instance":"https://api.doit.com/requests/req_1","code":%[2]q%[3]s}`,
		status, code, field)
}

// scriptedResponse is one answer of a scriptedServer.
type scriptedResponse struct {
	status int
	body   string
}

// scriptedServer answers the n-th request with the n-th script entry (the last
// one repeats) and records each request's Idempotency-Key.
type scriptedServer struct {
	mu     sync.Mutex
	script []scriptedResponse
	keys   []string
}

func (s *scriptedServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.keys = append(s.keys, r.Header.Get("Idempotency-Key"))
	answer := s.script[min(len(s.keys), len(s.script))-1]
	s.mu.Unlock()
	if answer.body != "" {
		w.Header().Set("Content-Type", "application/problem+json")
	}
	w.WriteHeader(answer.status)
	_, _ = w.Write([]byte(answer.body))
}

func (s *scriptedServer) attempts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.keys...)
}

// doScripted sends one POST through the real retry client, waiting interval
// between attempts.
func doScripted(t *testing.T, script []scriptedResponse, idempotencyKey string, interval, timeout time.Duration) (*scriptedServer, *http.Response, error) {
	t.Helper()
	scripted := &scriptedServer{script: script}
	server := httptest.NewTestServer(t, scripted)
	client := newTestRetryClient(server, 5*time.Second, func() backoff.BackOff {
		return backoff.NewConstantBackOff(interval)
	})

	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/v2/things", strings.NewReader(`{"name":"a"}`))
	if err != nil {
		t.Fatal(err)
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := client.Do(req)
	if resp != nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	return scripted, resp, err
}

// TestDCIRetryClient_IdempotencyInProgress covers the 409 the API answers when
// the Idempotency-Key belongs to a request that is still running, typically the
// attempt a gateway timeout cut off.
func TestDCIRetryClient_IdempotencyInProgress(t *testing.T) {
	t.Parallel()

	inProgress := scriptedResponse{http.StatusConflict, problemBody(409, problemCodeIdempotencyInProgress, new(true))}

	t.Run("504 then in progress then created", func(t *testing.T) {
		t.Parallel()
		scripted, resp, err := doScripted(t, []scriptedResponse{
			{http.StatusGatewayTimeout, ""},
			inProgress,
			{http.StatusCreated, ""},
		}, "key-1", time.Millisecond, 5*time.Second)
		if err != nil {
			t.Fatalf("Do() error = %v, want the created response", err)
		}
		if resp.StatusCode != http.StatusCreated {
			t.Errorf("status = %d, want 201", resp.StatusCode)
		}
		keys := scripted.attempts()
		if len(keys) != 3 {
			t.Fatalf("attempts = %d, want 3", len(keys))
		}
		for i, key := range keys {
			if key != "key-1" {
				t.Errorf("attempt %d sent Idempotency-Key %q, want the original key-1", i+1, key)
			}
		}
	})

	t.Run("without an Idempotency-Key it is final", func(t *testing.T) {
		t.Parallel()
		scripted, _, err := doScripted(t, []scriptedResponse{inProgress}, "", time.Millisecond, 5*time.Second)
		if got := len(scripted.attempts()); got != 1 {
			t.Errorf("attempts = %d, want 1", got)
		}
		if err == nil || !strings.HasPrefix(err.Error(), "non-retryable error: 409, body: ") {
			t.Errorf("error = %v, want the permanent 409", err)
		}
	})

	t.Run("another conflict is final", func(t *testing.T) {
		t.Parallel()
		body := problemBody(409, "onboarding.connection_exists", new(false))
		scripted, _, err := doScripted(t, []scriptedResponse{{http.StatusConflict, body}}, "key-1", time.Millisecond, 5*time.Second)
		if got := len(scripted.attempts()); got != 1 {
			t.Errorf("attempts = %d, want 1", got)
		}
		if want := "non-retryable error: 409, body: " + body; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("still in progress at the deadline", func(t *testing.T) {
		t.Parallel()
		// The deadline has to fall in the wait between two attempts: one that
		// cuts an attempt off leaves no response to report (see Do).
		// Attempts at 0 and 60ms, deadline at 100ms, next attempt due at 120ms.
		scripted, _, err := doScripted(t, []scriptedResponse{inProgress}, "key-1", 60*time.Millisecond, 100*time.Millisecond)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want the deadline", err)
		}
		var failure *apiError
		if !errors.As(err, &failure) || failure.StatusCode != http.StatusConflict {
			t.Errorf("error = %v, want the last 409 attached", err)
		}
		if got := len(scripted.attempts()); got < 2 {
			t.Errorf("attempts = %d, want the request repeated", got)
		}
	})
}

// TestDCIRetryClient_RetryableFalse checks that a retryable status is not
// retried when its Problem Details body says retryable: false, and still is
// when the body says true, omits the field, or is not a problem.
func TestDCIRetryClient_RetryableFalse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		first        scriptedResponse
		wantAttempts int
	}{
		{"429 quota_exceeded", scriptedResponse{429, problemBody(429, "quota_exceeded", new(false))}, 1},
		{"503 retryable false", scriptedResponse{503, problemBody(503, "service_unavailable", new(false))}, 1},
		{"502 retryable false", scriptedResponse{502, problemBody(502, "bad_gateway", new(false))}, 1},
		{"504 retryable false", scriptedResponse{504, problemBody(504, "gateway_timeout", new(false))}, 1},
		{"429 rate_limited", scriptedResponse{429, problemBody(429, "rate_limited", new(true))}, 2},
		// The async report cap's 429 has no retryable field, and the provider
		// waits it out.
		{"429 without retryable", scriptedResponse{429, problemBody(429, "too_many_active_operations_for_user", nil)}, 2},
		{"503 not a problem", scriptedResponse{503, "<html>maintenance</html>"}, 2},
		{"429 truncated problem", scriptedResponse{429, problemBody(429, "quota_exceeded", new(false)) + strings.Repeat(" ", maxRetryableFailureBody)}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			scripted, resp, err := doScripted(t, []scriptedResponse{tt.first, {http.StatusOK, ""}}, "key-1", time.Millisecond, 5*time.Second)
			if got := len(scripted.attempts()); got != tt.wantAttempts {
				t.Errorf("attempts = %d, want %d", got, tt.wantAttempts)
			}
			if tt.wantAttempts == 2 {
				if err != nil || resp.StatusCode != http.StatusOK {
					t.Errorf("Do() = %v, %v; want the 200 after the retry", resp, err)
				}
				return
			}
			want := fmt.Sprintf("non-retryable error: %d, body: %s", tt.first.status, tt.first.body)
			if err == nil || err.Error() != want {
				t.Fatalf("error = %v, want %q", err, want)
			}
			var failure *apiError
			if !errors.As(err, &failure) || failure.StatusCode != tt.first.status {
				t.Errorf("errors.As(*apiError) = %v, status %d", failure, tt.first.status)
			}
		})
	}
}
