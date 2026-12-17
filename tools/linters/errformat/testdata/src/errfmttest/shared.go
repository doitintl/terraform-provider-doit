package errfmttest

import (
	"fmt"
	"net/http"
)

type etagDeleteResponse struct {
	status int
	body   []byte
}

type etagDelete struct {
	currentEtag func() (string, bool)
	deleteWith  func(string) (etagDeleteResponse, error)
}

func deleteWithETagRetry(op etagDelete, canceled bool) (diags diagList) {
	for attempt := 0; ; attempt++ {
		if canceled {
			diags.AddError("Error", "canceled")
			return diags
		}
		tag, found := op.currentEtag()
		if !found {
			return diags
		}
		if tag == "" {
			diags.AddError("Error", "empty ETag")
			return diags
		}
		resp, err := op.deleteWith(tag)
		if err != nil {
			diags.AddError("Error", err.Error())
			return diags
		}
		if resp.status == http.StatusPreconditionFailed && attempt == 0 {
			continue
		}
		if resp.status != http.StatusOK && resp.status != http.StatusNoContent && resp.status != http.StatusNotFound {
			diags.AddError("Error", fmt.Sprintf("status: %d, body: %s", resp.status, resp.body))
		}
		return diags
	}
}

func missingBoth(resp etagDeleteResponse, d diagList) {
	if resp.status != http.StatusOK && resp.status != http.StatusNoContent && resp.status != http.StatusNotFound {
		d.AddError("Error", "failed") // want "must include both resp.status and resp.body"
	}
}

func missingStatus(result etagDeleteResponse, d diagList) {
	if http.StatusOK != result.status {
		d.AddError("Error", string(result.body)) // want "includes body but is missing result.status"
	}
}

func missingBody(resp etagDeleteResponse, d diagList) {
	if resp.status != 200 && resp.status != 404 {
		d.AddError("Error", fmt.Sprint(resp.status)) // want "includes status but is missing resp.body"
	}
}

func wrongResponse(resp, other etagDeleteResponse, d diagList) {
	if resp.status != 200 {
		d.AddError("Error", fmt.Sprint(resp.status, other.body)) // want "includes status but is missing resp.body"
	}
}

func shadowed(resp, other etagDeleteResponse, d diagList) {
	if resp.status != 200 {
		resp := other
		d.AddError("Error", fmt.Sprint(resp.status, resp.body)) // want "must include both resp.status and resp.body"
	}
}

type other struct {
	status int
	body   []byte
}

func exempt(result etagDeleteResponse, job other, d diagList) {
	if result.status == http.StatusPreconditionFailed {
		d.AddError("Error", "stale ETag")
	}
	if job.status != 200 {
		d.AddError("Error", "job failed")
	}
}

func nestedStatus(resp etagDeleteResponse, lookup httpResponse, d diagList) {
	if resp.status != http.StatusOK {
		if resp.status == http.StatusPreconditionFailed {
			d.AddError("Delete", "stale ETag")
		} else {
			d.AddError("Delete", string(resp.body)) // want "missing resp.status"
		}
		if lookup.StatusCode() != 200 {
			d.AddError("Lookup", fmt.Sprint(lookup.StatusCode(), lookup.Body))
			d.AddError("Lookup", string(lookup.Body)) // want "missing lookup.StatusCode"
		}
		if len(resp.body) == 0 {
			d.AddError("Delete", fmt.Sprint(resp.status)) // want "missing resp.body"
		}
	}
}

func mixedRange(resp httpResponse, d diagList) {
	if resp.StatusCode() >= 400 && resp.StatusCode() != 404 {
		d.AddError("Delete", "failed") // want "must include both resp.StatusCode.*and resp.Body"
	}
}

func nestedRange(resp etagDeleteResponse, d diagList) {
	if resp.status != 200 {
		if resp.status >= http.StatusBadRequest {
			d.AddError("Delete", "failed") // want "must include both resp.status and resp.body"
		}
	}
}

func retryFailure(resp etagDeleteResponse, op etagDelete, d diagList) {
	if resp.status != 200 {
		_, err := op.deleteWith("new")
		if err != nil {
			d.AddError("Retry", err.Error())
			return
		}
		if resp.body != nil {
			d.AddError("Delete", string(resp.body)) // want "missing resp.status"
		}
	}
}
