package provider

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestSingularDataSource_Read(t *testing.T) {
	t.Parallel()
	for _, ds := range []struct {
		name              string
		newSource         func() datasource.DataSource
		notFound, nonJSON string
	}{
		{"report", NewReportDataSource, "status: 404", "empty response body"},
		{"annotation", NewAnnotationDataSource, "status: 404", "empty response body"},
		{"alert", NewAlertDataSource, "not found", "Unexpected status: 200"},
		{"budget", NewBudgetDataSource, "status: 404", "empty response body"},
		{"allocation", NewAllocationDataSource, "status: 404", "empty response body"},
	} {
		t.Run(ds.name+"/unknown ID", func(t *testing.T) {
			server := newRecordingServer(t, func(w http.ResponseWriter, _ url.Values) {
				w.WriteHeader(http.StatusNotFound)
			})
			state, diags := readTestDataSource(t, ds.newSource(), server.Server, map[string]tftypes.Value{
				"id": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			})
			requireNoDiags(t, "read", diags)
			if n := len(server.calls()); n != 0 {
				t.Errorf("made %d API calls with an unknown ID", n)
			}
			if state.Raw.IsNull() {
				t.Fatal("expected state with unknown results")
			}
			var fields map[string]tftypes.Value
			if err := state.Raw.As(&fields); err != nil {
				t.Fatal(err)
			}
			for name, value := range fields {
				if name != "timeouts" && value.IsKnown() {
					t.Errorf("%s = %s, want unknown", name, value)
				}
			}
		})
		for _, tc := range []struct {
			name                          string
			status                        int
			contentType, body, wantDetail string
		}{
			{"not found", http.StatusNotFound, "application/json", `{"error":"missing"}`, ds.notFound},
			{"server error", http.StatusInternalServerError, "application/json", `{"message":"failed"}`, "500"},
			{"empty body", http.StatusOK, "application/json", "", "unexpected end of JSON input"},
			{"non-JSON", http.StatusOK, "text/html", "<html/>", ds.nonJSON},
		} {
			t.Run(ds.name+"/"+tc.name, func(t *testing.T) {
				server := newRecordingServer(t, func(w http.ResponseWriter, _ url.Values) {
					w.Header().Set("Content-Type", tc.contentType)
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				})
				state, diags := readTestDataSource(t, ds.newSource(), server.Server, map[string]tftypes.Value{
					"id": tftypes.NewValue(tftypes.String, "test-id"),
				})
				if !diags.HasError() || !strings.Contains(diags.Errors()[0].Detail(), tc.wantDetail) || !state.Raw.IsNull() {
					t.Fatalf("want error containing %q with no state, got %v, %s", tc.wantDetail, diags, state.Raw)
				}
			})
		}
	}
}
