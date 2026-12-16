package deletetest

import "net/http"

type etagDeleteResponse struct {
	status int
	body   []byte
}

type etagDelete struct {
	currentEtag func() (string, bool)
	deleteWith  func(string) (etagDeleteResponse, error)
}

func deleteWithETagRetry(op etagDelete) (diags diagList) {
	for attempt := 0; ; attempt++ {
		tag, found := op.currentEtag()
		if !found {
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
			diags.AddError("Error", "failed")
		}
		return diags
	}
}

// The lookup's 404 and the retry are independent of the final DELETE result.
func badRetry(op etagDelete, lookup httpResponse) (diags diagList) {
	if lookup.StatusCode() == 404 {
		return diags
	}
	for attempt := 0; ; attempt++ {
		resp, err := op.deleteWith("tag")
		if err != nil {
			diags.AddError("Error", err.Error())
			return diags
		}
		if resp.status == http.StatusPreconditionFailed && attempt == 0 {
			continue
		}
		if resp.status != http.StatusOK && resp.status != http.StatusNoContent { // want "must treat 404 as success.*resp.status"
			diags.AddError("Error", "failed")
		}
		return diags
	}
}

// Multiple callers, including an intermediate wrapper, must stay quiet even
// when the helper is broken.
type delegatingResource struct{}

func (delegatingResource) Delete(d diagList, raw httpResponse) {
	d.Append(badRetry(etagDelete{
		deleteWith: func(string) (etagDeleteResponse, error) {
			return etagDeleteResponse{status: raw.StatusCode(), body: raw.Body}, nil
		},
	}, raw))
}

type wrappedResource struct{}

func (r wrappedResource) Delete(d diagList) { d.Append(r.deleteAccount()) }
func (wrappedResource) deleteAccount() diagList {
	return badRetry(etagDelete{}, httpResponse{})
}

func literal(result etagDeleteResponse, d diagList) {
	if result.status != 200 && result.status != 404 {
		d.AddError("Error", "failed")
	}
}

func earlyReturn(result etagDeleteResponse, d diagList) diagList {
	const gone = http.StatusNotFound
	if gone == result.status {
		return d
	}
	if result.status != http.StatusOK {
		d.AddError("Error", "failed")
	}
	return d
}

func wrongResponse(lookup, result etagDeleteResponse, d diagList) {
	if lookup.status == http.StatusNotFound {
		return
	}
	if result.status != 200 && lookup.status != 404 { // want "must treat 404 as success.*result.status"
		d.AddError("Error", "failed")
	}
}

func wrongBranch(result etagDeleteResponse, d diagList) {
	if result.status == 404 {
		d.AddError("Error", "gone")
		return
	}
	if result.status != 200 { // want "must treat 404 as success.*result.status"
		d.AddError("Error", "failed")
	}
}

type other struct {
	status int
	body   []byte
}

func unrelated(result other, d diagList) {
	if result.status != 200 {
		d.AddError("Error", "failed")
	}
}

type directResource struct{}

func (directResource) Delete(result httpResponse, d diagList) {
	if result.StatusCode() != http.StatusOK && result.StatusCode() != http.StatusNotFound {
		d.AddError("Error", "failed")
	}
}

type directWithLookup struct{}

func (directWithLookup) Delete(lookup, result httpResponse, d diagList) {
	if lookup.StatusCode() == http.StatusNotFound {
		return
	}
	if lookup.StatusCode() != http.StatusOK {
		d.AddError("Lookup", "failed")
		return
	}
	if result.StatusCode() == http.StatusPreconditionFailed {
		return
	}
	if result.StatusCode() != http.StatusOK { // want "Delete method must treat 404 as success.*result.StatusCode"
		d.AddError("Delete", "failed")
	}
}

type directRange struct{}

func (directRange) Delete(result httpResponse, d diagList) {
	if result.StatusCode() >= 400 { // want "Delete method must treat 404 as success"
		d.AddError("Error", "failed")
	}
}

type directSuccess struct{}

func (directSuccess) Delete(result httpResponse, d diagList) {
	if result.StatusCode() == 200 || result.StatusCode() == 404 {
		return
	}
	d.AddError("Error", "failed")
}

type retryCallback struct{}

func (retryCallback) Delete(retry func(func()), result httpResponse, d diagList) {
	retry(func() {
		if result.StatusCode() != http.StatusOK { // want "Delete method must treat 404 as success"
			d.AddError("Error", "failed")
		}
	})
	retry(func() {
		if result.StatusCode() != http.StatusOK && result.StatusCode() != http.StatusNotFound {
			d.AddError("Error", "failed")
		}
	})
}

type rangeWithLookup struct{}

func (rangeWithLookup) Delete(lookup, result httpResponse, d diagList) {
	if lookup.StatusCode() == 404 {
		return
	}
	if result.StatusCode() >= 400 { // want "Delete method must treat 404 as success"
		d.AddError("Delete", "failed")
	}
}

type nestedGuard struct{}

func (nestedGuard) Delete(result httpResponse, d diagList) {
	if result.StatusCode() != 200 {
		if result.StatusCode() == http.StatusNotFound {
			return
		}
		d.AddError("Delete", "failed")
	}
}

func wrongNestedGuard(result, lookup etagDeleteResponse, d diagList) {
	if result.status != 200 { // want "must treat 404 as success.*result.status"
		if lookup.status == 404 {
			return
		}
		d.AddError("Delete", "failed")
	}
}

type retryReassigned struct{}

func (retryReassigned) Delete(result httpResponse, retry func() httpResponse, d diagList) {
	if result.StatusCode() == 404 {
		return
	}
	if result.StatusCode() == 412 {
		result = retry()
	}
	if result.StatusCode() != 200 { // want "Delete method must treat 404 as success.*result.StatusCode"
		d.AddError("Delete", "failed")
	}
}

func newAttempt(result etagDeleteResponse, op etagDelete, d diagList) {
	if result.status == 404 {
		return
	}
	result, err := op.deleteWith("new")
	if err != nil {
		return
	}
	if result.status != 200 { // want "must treat 404 as success.*result.status"
		d.AddError("Delete", "failed")
	}
}

func unaffectedGuard(result etagDeleteResponse, other etagDeleteResponse, d diagList) {
	if result.status == 404 {
		return
	}
	if result.status == 412 {
		result := other
		_ = result
	}
	if result.status != 200 {
		d.AddError("Delete", "failed")
	}
}

type callbackCondition struct{}

func (callbackCondition) Delete(retry func(func()) error, result httpResponse, d diagList) {
	if err := retry(func() {
		if result.StatusCode() != 200 && result.StatusCode() != 404 {
			d.AddError("Delete", "failed")
		}
	}); err != nil {
		d.AddError("Retry", err.Error())
	}
	if retry(func() {
		if result.StatusCode() != 200 { // want "Delete method must treat 404 as success"
			d.AddError("Delete", "failed")
		}
	}) != nil {
		d.AddError("Retry", "failed")
	}
}

type rangeAfterRetry struct{}

func (rangeAfterRetry) Delete(result httpResponse, retry func() httpResponse, d diagList) {
	if result.StatusCode() == 404 {
		return
	}
	result = retry()
	if result.StatusCode() >= 400 { // want "Delete method must treat 404 as success"
		d.AddError("Delete", "failed")
	}
}
