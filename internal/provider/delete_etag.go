package provider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// etagDeleteResponse is the part shared by the generated DELETE responses.
type etagDeleteResponse struct {
	status int
	body   []byte
}

type etagDelete struct {
	currentEtag func(context.Context, string) (string, bool, diag.Diagnostics)
	// Each call must mint a new key, either directly with newIdempotencyKey
	// or through a problem-code retry helper that also handles busy responses.
	deleteWith  func(ifMatch string) (etagDeleteResponse, error)
	summary     string
	detail      string
	errorDetail func(error) string // optional override for DELETE errors and cancellation
}

func (op etagDelete) formatError(err error) string {
	if op.errorDetail != nil {
		return op.errorDetail(err)
	}
	return apiErrorDetail(op.detail, err)
}

// deleteWithETagRetry retries a stale If-Match once. Pass an empty etag to
// fetch it before the first DELETE. A missing resource is already deleted.
// PATCH cannot use this policy: a retry could overwrite a concurrent change.
func deleteWithETagRetry(ctx context.Context, id, etag string, op etagDelete) diag.Diagnostics {
	var diags diag.Diagnostics
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			diags.AddError(op.summary, op.formatError(err))
			return diags
		}
		if etag == "" || attempt > 0 {
			current, found, d := op.currentEtag(ctx, id)
			diags.Append(d...)
			if d.HasError() || !found {
				return diags
			}
			if current == "" {
				diags.AddError(op.summary, op.detail+": received an empty ETag")
				return diags
			}
			etag = current
		}

		resp, err := op.deleteWith(etag)
		if err != nil {
			diags.AddError(op.summary, op.formatError(err))
			return diags
		}
		if resp.status == http.StatusPreconditionFailed && attempt == 0 {
			continue
		}
		if resp.status != http.StatusOK && resp.status != http.StatusNoContent && resp.status != http.StatusNotFound {
			diags.AddError(op.summary, fmt.Sprintf("%s, status: %d, body: %s", op.detail, resp.status, resp.body))
		}
		return diags
	}
}
