package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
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
// between attempts, and reports how long the call took. Call it inside a
// synctest bubble: the server, client and context are created here, with the
// bubble's t, and the elapsed time is virtual and exact.
func doScripted(t *testing.T, script []scriptedResponse, idempotencyKey string, interval, timeout time.Duration) (*scriptedServer, *http.Response, time.Duration, error) {
	t.Helper()
	scripted := &scriptedServer{script: script}
	server := httptest.NewTestServer(t, scripted)
	client := newTestRetryClient(server, time.Minute, func() backoff.BackOff {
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
	start := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(start)
	if resp != nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	return scripted, resp, elapsed, err
}

// retryInterval is the constant wait between attempts in these tests. No
// deadline below is a multiple of it, so a timer and the deadline never come
// due at the same virtual instant.
const retryInterval = 3 * time.Second

// TestDCIRetryClient_IdempotencyInProgress covers the 409 the API answers when
// the Idempotency-Key belongs to a request that is still running, typically the
// attempt a gateway timeout cut off.
func TestDCIRetryClient_IdempotencyInProgress(t *testing.T) {
	inProgress := scriptedResponse{http.StatusConflict, problemBody(409, problemCodeIdempotencyInProgress, new(true))}

	t.Run("504 then in progress then created", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			scripted, resp, elapsed, err := doScripted(t, []scriptedResponse{
				{http.StatusGatewayTimeout, ""},
				inProgress,
				{http.StatusCreated, ""},
			}, "key-1", retryInterval, time.Minute)
			if err != nil {
				t.Fatalf("Do() error = %v, want the created response", err)
			}
			if resp.StatusCode != http.StatusCreated {
				t.Errorf("status = %d, want 201", resp.StatusCode)
			}
			if elapsed != 2*retryInterval {
				t.Errorf("elapsed = %v, want two waits (%v)", elapsed, 2*retryInterval)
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
	})

	t.Run("without an Idempotency-Key it is final", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			scripted, _, elapsed, err := doScripted(t, []scriptedResponse{inProgress}, "", retryInterval, time.Minute)
			if got := len(scripted.attempts()); got != 1 || elapsed != 0 {
				t.Errorf("attempts = %d, elapsed = %v; want 1 attempt and no wait", got, elapsed)
			}
			if err == nil || !strings.HasPrefix(err.Error(), "non-retryable error: 409, body: ") {
				t.Errorf("error = %v, want the permanent 409", err)
			}
		})
	})

	t.Run("a large in-progress body is capped like other retried bodies", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// JSON allows trailing whitespace, so the padded body still decodes.
			padded := scriptedResponse{http.StatusConflict, problemBody(409, problemCodeIdempotencyInProgress, new(true)) + strings.Repeat(" ", 3*maxRetryableFailureBody)}
			_, _, _, err := doScripted(t, []scriptedResponse{padded}, "key-1", retryInterval, 10*time.Second)
			failure, ok := asAPIError(err)
			if !errors.Is(err, context.DeadlineExceeded) || !ok {
				t.Fatalf("error = %v, want the deadline with the last 409 attached", err)
			}
			if len(failure.Body) > maxRetryableFailureBody || !failure.Truncated {
				t.Errorf("attached body = %d bytes, Truncated = %v; want at most %d bytes and Truncated", len(failure.Body), failure.Truncated, maxRetryableFailureBody)
			}
		})
	})

	t.Run("in progress with retryable false is final", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			body := problemBody(409, problemCodeIdempotencyInProgress, new(false))
			scripted, _, elapsed, err := doScripted(t, []scriptedResponse{{http.StatusConflict, body}}, "key-1", retryInterval, time.Minute)
			if got := len(scripted.attempts()); got != 1 || elapsed != 0 {
				t.Errorf("attempts = %d, elapsed = %v; want 1 attempt and no wait", got, elapsed)
			}
			if want := "non-retryable error: 409, body: " + body; err == nil || err.Error() != want {
				t.Errorf("error = %v, want %q", err, want)
			}
		})
	})

	t.Run("another conflict is final", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			body := problemBody(409, "onboarding.connection_exists", new(false))
			scripted, _, elapsed, err := doScripted(t, []scriptedResponse{{http.StatusConflict, body}}, "key-1", retryInterval, time.Minute)
			if got := len(scripted.attempts()); got != 1 || elapsed != 0 {
				t.Errorf("attempts = %d, elapsed = %v; want 1 attempt and no wait", got, elapsed)
			}
			if want := "non-retryable error: 409, body: " + body; err == nil || err.Error() != want {
				t.Errorf("error = %v, want %q", err, want)
			}
		})
	})

	t.Run("still in progress at the deadline", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// Attempts at 0, 3, 6 and 9s; the deadline at 10s falls in the
			// wait before the next one, so the last 409 is attached.
			scripted, _, elapsed, err := doScripted(t, []scriptedResponse{inProgress}, "key-1", retryInterval, 10*time.Second)
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("error = %v, want the deadline", err)
			}
			if failure, ok := asAPIError(err); !ok || failure.StatusCode != http.StatusConflict {
				t.Errorf("error = %v, want the last 409 attached", err)
			}
			if got := len(scripted.attempts()); got != 4 {
				t.Errorf("attempts = %d, want 4", got)
			}
			if elapsed != 10*time.Second {
				t.Errorf("elapsed = %v, want the 10s deadline", elapsed)
			}
		})
	})
}

// TestDCIRetryClient_RetryableFalse checks that a retryable status is not
// retried when its Problem Details body says retryable: false, and still is
// when the body says true, omits the field, or is not a problem.
func TestDCIRetryClient_RetryableFalse(t *testing.T) {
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
		// The async report cap's 429 says retryable: true, and the provider
		// waits it out with the same key.
		{"429 active operation limit", scriptedResponse{429, problemBody(429, "too_many_active_operations_for_user", new(true))}, 2},
		// A 429 whose body has no retryable field is retried too.
		{"429 without retryable", scriptedResponse{429, problemBody(429, "rate_limited", nil)}, 2},
		{"503 not a problem", scriptedResponse{503, "<html>maintenance</html>"}, 2},
		{"429 truncated problem", scriptedResponse{429, problemBody(429, "quota_exceeded", new(false)) + strings.Repeat(" ", maxRetryableFailureBody)}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				scripted, resp, elapsed, err := doScripted(t, []scriptedResponse{tt.first, {http.StatusOK, ""}}, "key-1", retryInterval, time.Minute)
				keys := scripted.attempts()
				if len(keys) != tt.wantAttempts {
					t.Errorf("attempts = %d, want %d", len(keys), tt.wantAttempts)
				}
				// A transport retry resends the same request: the key stays.
				for i, key := range keys {
					if key != "key-1" {
						t.Errorf("attempt %d sent Idempotency-Key %q, want the original key-1", i+1, key)
					}
				}
				if want := time.Duration(tt.wantAttempts-1) * retryInterval; elapsed != want {
					t.Errorf("elapsed = %v, want %v", elapsed, want)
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
				if failure, ok := asAPIError(err); !ok || failure.StatusCode != tt.first.status {
					t.Errorf("asAPIError() = %v, %v; want status %d", failure, ok, tt.first.status)
				}
			})
		})
	}
}

// replayingServer imitates the API's shared idempotency store: it refuses
// every request until refuseUntil with refusal, stores each answer under its
// Idempotency-Key, and replays the stored answer when a key comes back.
type replayingServer struct {
	mu          sync.Mutex
	start       time.Time
	refuseUntil time.Duration
	refusal     scriptedResponse
	stored      map[string]scriptedResponse
	keys        []string
}

func (s *replayingServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	s.mu.Lock()
	s.keys = append(s.keys, key)
	answer, replay := s.stored[key]
	if !replay {
		answer = scriptedResponse{http.StatusCreated, ""}
		if time.Since(s.start) < s.refuseUntil {
			answer = s.refusal
		}
		s.stored[key] = answer
	}
	s.mu.Unlock()
	if replay {
		w.Header().Set("Idempotency-Replayed", "true")
	}
	if answer.body != "" {
		w.Header().Set("Content-Type", "application/problem+json")
	}
	w.WriteHeader(answer.status)
	_, _ = w.Write([]byte(answer.body))
}

// TestRetryOnProblemCodes_ThroughRetryClient runs retryOnProblemCodes on the
// real retry client against a server that replays a stored refusal for a known
// key, as the API's shared idempotency store does: only a new key per attempt
// gets through once the refusal clears.
func TestRetryOnProblemCodes_ThroughRetryClient(t *testing.T) {
	for _, tt := range []struct {
		name    string
		refusal scriptedResponse
		code    string
	}{
		{"422 export not ready", scriptedResponse{422, problemBody(422, "onboarding.billing_export_not_ready", new(true))}, "onboarding.billing_export_not_ready"},
		{"409 account busy", scriptedResponse{409, problemBody(409, "onboarding.billing_account_busy", new(true))}, "onboarding.billing_account_busy"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// The refusal clears at 20s: attempts at 0 and 15s are refused,
				// the one at 30s is accepted.
				replaying := &replayingServer{start: time.Now(), refuseUntil: 20 * time.Second, refusal: tt.refusal, stored: map[string]scriptedResponse{}}
				server := httptest.NewTestServer(t, replaying)
				client := newTestRetryClient(server, time.Minute, func() backoff.BackOff {
					return backoff.NewConstantBackOff(retryInterval)
				})
				ctx, cancel := context.WithTimeout(t.Context(), retryTripwire)
				defer cancel()

				start := time.Now()
				err := retryOnProblemCodes(ctx, []string{tt.code}, func(key string) error {
					req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/onboarding/v2/billing/gcp/accounts", strings.NewReader(`{}`))
					if err != nil {
						return err
					}
					req.Header.Set("Idempotency-Key", key)
					resp, err := client.Do(req)
					if err != nil {
						return err
					}
					_ = resp.Body.Close()
					if resp.StatusCode != http.StatusCreated {
						return fmt.Errorf("status %d", resp.StatusCode)
					}
					return nil
				})
				if err != nil {
					t.Fatalf("error = %v, want the create to succeed once the refusal clears", err)
				}
				if elapsed := time.Since(start); elapsed != 2*problemRetryInterval {
					t.Errorf("elapsed = %v, want %v", elapsed, 2*problemRetryInterval)
				}
				replaying.mu.Lock()
				keys := slices.Clone(replaying.keys)
				replaying.mu.Unlock()
				if len(keys) != 3 {
					t.Fatalf("requests = %d, want 3", len(keys))
				}
				sorted := slices.Clone(keys)
				slices.Sort(sorted)
				if len(slices.Compact(sorted)) != 3 {
					t.Errorf("keys = %q, want a new key per attempt (a reused key gets the stored refusal back)", keys)
				}
			})
		})
	}
}

// TestRetryOnProblemCodes_KeepsNewerTransportFailure: when a refusal is
// followed by an attempt that the retry client retries (429) until the
// deadline, the result must report that newer 429, which is why the operation
// ended, not the earlier refusal.
func TestRetryOnProblemCodes_KeepsNewerTransportFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		scripted := &scriptedServer{script: []scriptedResponse{
			{422, problemBody(422, "onboarding.billing_export_not_ready", new(true))},
			{429, problemBody(429, "rate_limited", new(true))},
		}}
		server := httptest.NewTestServer(t, scripted)
		client := newTestRetryClient(server, time.Minute, func() backoff.BackOff {
			return backoff.NewConstantBackOff(retryInterval)
		})
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
		defer cancel()
		err := retryOnProblemCodes(ctx, []string{"onboarding.billing_export_not_ready"}, func(key string) error {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/v2/things", strings.NewReader(`{}`))
			if err != nil {
				return err
			}
			req.Header.Set("Idempotency-Key", key)
			resp, err := client.Do(req)
			if err != nil {
				return err
			}
			_ = resp.Body.Close()
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want the deadline", err)
		}
		if failure, ok := asAPIError(err); !ok || failure.StatusCode != http.StatusTooManyRequests {
			t.Errorf("error = %v, want the newer 429 attached, not the earlier 422", err)
		}
	})
}
