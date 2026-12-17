package deletetest

import (
	"log"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

type successRange struct{}

func (successRange) Delete(result httpResponse, d diagList) {
	if result.StatusCode() < 300 {
		return
	}
	if result.StatusCode() == 404 {
		return
	}
	d.AddError("Delete", "failed")
}

type loggedReturn struct{}

func (loggedReturn) Delete(result httpResponse, d diagList) {
	if result.StatusCode() == 404 {
		log.Print("already gone")
		return
	}
	if result.StatusCode() != 200 {
		d.AddError("Delete", "failed")
	}
}

func sharedRange(resp etagDeleteResponse, d diagList) {
	if resp.status >= http.StatusBadRequest { // want "must treat 404 as success.*resp.status"
		d.AddError("Delete", "failed")
	}
}

type nestedExclusion struct{}

func (nestedExclusion) Delete(result httpResponse, d diagList) {
	if result.StatusCode() != 200 && result.StatusCode() != 404 {
		if result.StatusCode() != 412 {
			d.AddError("Delete", "failed")
		}
	}
}

func nestedRetry(resp etagDeleteResponse, op etagDelete, d diagList) {
	if resp.status != 200 && resp.status != 404 {
		if resp.status != 412 {
			d.AddError("Delete", "failed")
			return
		}
		resp, _ = op.deleteWith("new")
		if resp.status != 200 { // want "must treat 404 as success.*resp.status"
			d.AddError("Retry", "failed")
		}
	}
}

func returningError(resp etagDeleteResponse) diag.Diagnostics {
	if resp.status == 404 {
		return diag.Diagnostics{diag.NewErrorDiagnostic("Delete", "not found")}
	}
	var d diag.Diagnostics
	if resp.status != 200 { // want "must treat 404 as success.*resp.status"
		d.AddError("Delete", "failed")
	}
	return d
}

type successRangeWithout404 struct{}

func (successRangeWithout404) Delete(result httpResponse, d diagList) {
	if result.StatusCode() < 300 { // want "Delete method must treat 404 as success"
		return
	}
	d.AddError("Delete", "failed")
}

func sharedExclusion(resp etagDeleteResponse, d diagList) {
	if http.StatusBadRequest <= resp.status && resp.status != http.StatusNotFound {
		d.AddError("Delete", "failed")
	}
}
