package provider

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

var (
	errTestRead  = errors.New("connection reset")
	errTestClose = errors.New("close failed")
)

// testBody is a response body whose read and close results are scripted.
type testBody struct {
	r        io.Reader
	readErr  error
	closeErr error
}

func (b *testBody) Read(p []byte) (int, error) {
	if b.readErr != nil {
		return 0, b.readErr
	}
	return b.r.Read(p)
}

func (b *testBody) Close() error { return b.closeErr }

func testResponse(status int, body *testBody) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Request-Id": []string{"req_1"}},
		Body:       body,
	}
}

// TestAPIError_Text pins the messages of every failure variant. Callers match
// substrings of them (invalidCursorMarker, resultsTooLargeMarker,
// activeOperationsLimitMarker), so they must not change.
func TestAPIError_Text(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		failure func() *apiError
		want    string
		wantIs  error
	}{
		{
			name: "permanent",
			failure: func() *apiError {
				return permanentFailure(testResponse(400, &testBody{r: strings.NewReader(`{"code":"x"}`)}))
			},
			want: `non-retryable error: 400, body: {"code":"x"}`,
		},
		{
			name:    "permanent, read failed",
			failure: func() *apiError { return permanentFailure(testResponse(413, &testBody{readErr: errTestRead})) },
			want:    "non-retryable error: 413, failed to read body: connection reset",
			wantIs:  errTestRead,
		},
		{
			name: "permanent, close failed",
			failure: func() *apiError {
				return permanentFailure(testResponse(403, &testBody{r: strings.NewReader("denied"), closeErr: errTestClose}))
			},
			want:   "non-retryable error: 403, body: denied, failed to close body: close failed",
			wantIs: errTestClose,
		},
		{
			name: "retryable",
			failure: func() *apiError {
				return retryableFailure(testResponse(429, &testBody{r: strings.NewReader("slow down")}))
			},
			want: "status: 429, body: slow down",
		},
		{
			name:    "retryable, read failed",
			failure: func() *apiError { return retryableFailure(testResponse(503, &testBody{readErr: errTestRead})) },
			want:    "status: 503, failed to read body: connection reset",
			wantIs:  errTestRead,
		},
		{
			name: "retryable, body not received",
			failure: func() *apiError {
				return &apiError{StatusCode: 504, retried: true, bodyNotReceivedWithin: retryableFailureReadTimeout}
			},
			want: "status: 504, body: not received within 2s",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			failure := tt.failure()
			if got := failure.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
			if tt.wantIs != nil && !errors.Is(failure, tt.wantIs) {
				t.Errorf("errors.Is(%v, %v) = false, want true", failure, tt.wantIs)
			}
			if got := failure.Header.Get("Request-Id"); tt.name != "retryable, body not received" && got != "req_1" {
				t.Errorf("Header Request-Id = %q, want req_1", got)
			}
		})
	}
}

// TestRetryableFailure_Truncated checks that a body over the limit is cut and
// flagged, and that a body of exactly the limit is not.
func TestRetryableFailure_Truncated(t *testing.T) {
	t.Parallel()

	for _, size := range []int{maxRetryableFailureBody, maxRetryableFailureBody + 1} {
		failure := retryableFailure(testResponse(429, &testBody{r: strings.NewReader(strings.Repeat("a", size))}))
		wantTruncated := size > maxRetryableFailureBody
		if failure.Truncated != wantTruncated {
			t.Errorf("size %d: Truncated = %v, want %v", size, failure.Truncated, wantTruncated)
		}
		if len(failure.Body) != maxRetryableFailureBody {
			t.Errorf("size %d: len(Body) = %d, want %d", size, len(failure.Body), maxRetryableFailureBody)
		}
		if failure.bodyReceived() == wantTruncated {
			t.Errorf("size %d: bodyReceived() = %v, want %v", size, failure.bodyReceived(), !wantTruncated)
		}
	}
}

// TestRetryableFailure_StalledBody checks that a body that never arrives is
// reported as not received after retryableFailureReadTimeout instead of holding
// the retry back. It runs on virtual time, so the wait is exact and free.
func TestRetryableFailure_StalledBody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stalled, writer := io.Pipe()
		start := time.Now()
		failure := retryableFailure(testResponse(503, &testBody{r: stalled}))
		if elapsed := time.Since(start); elapsed != retryableFailureReadTimeout {
			t.Errorf("elapsed = %v, want retryableFailureReadTimeout (%v)", elapsed, retryableFailureReadTimeout)
		}
		if failure.bodyNotReceivedWithin != retryableFailureReadTimeout {
			t.Errorf("bodyNotReceivedWithin = %v, want %v", failure.bodyNotReceivedWithin, retryableFailureReadTimeout)
		}
		if failure.bodyReceived() {
			t.Error("bodyReceived() = true for a stalled body")
		}
		// End the abandoned read, as the attempt's cancellation does in Do, so
		// the reading goroutine exits inside the bubble.
		_ = writer.Close()
		synctest.Wait()
	})
}
