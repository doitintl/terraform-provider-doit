package provider

import "uuid"

// newIdempotencyKey mints an Idempotency-Key value. Mint one per request and
// reuse it only to resend that same request: async report submits, v2 writes
// and the attempts of retryOnProblemCodes each get their own.
//
// Version 7 is time-ordered, so keys sort by when they were minted — which makes
// correlating one with a log line or an operation record straightforward.
func newIdempotencyKey() string {
	return uuid.NewV7().String()
}
