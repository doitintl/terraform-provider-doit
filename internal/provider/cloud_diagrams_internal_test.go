package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Empty filter lists are valid inputs. The read must preserve the user's
// spelling even when the API has no results.
func TestCloudDiagramListInputs(t *testing.T) {
	schemes := []string{"scheme_ids", "layer_ids", "type"}
	for _, tc := range []struct {
		name, config, response, body string
		lists                        []string
	}{
		{"cloud_diagrams", `{"resources":[]}`, "[]", `{"resources":[]}`, []string{"resources"}},
		{"cloud_diagrams_schemes", `{}`, "{}", "{}", schemes},
		{"cloud_diagrams_schemes", `{"scheme_ids":[]}`, "{}", `{"scheme":[]}`, schemes},
		{"cloud_diagrams_schemes", `{"layer_ids":[]}`, "{}", `{"statussheet":[]}`, schemes},
		{"cloud_diagrams_schemes", `{"type":[]}`, "{}", "{}", schemes},
		{"cloud_diagrams_activity_groups", `{"ss_id":"test","tags":[]}`, "[]", "", []string{"tags"}},
		{"cloud_diagrams_activity_groups", `{"ss_id":"test"}`, "[]", "", []string{"tags"}},
	} {
		t.Run(tc.name+"/"+tc.config, func(t *testing.T) {
			ds := registeredDataSources(t)[tc.name]()
			s := dataSourceSchemaForTest(t.Context(), t, ds)
			cfg := dataSourceConfigFromJSON(t, s.Type().TerraformType(t.Context()), tc.config)
			var requests testRequestRecorder
			srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.record(r)
				w.Header().Set("Content-Type", "application/json")
				writeJSON(w, http.StatusOK, tc.response)
			}))
			state, diags := readTestDataSource(t, ds, srv, cfg)
			requireNoDiags(t, "read", diags)
			calls := requests.all()
			if len(calls) != 1 {
				t.Fatalf("got %d requests, want 1", len(calls))
			}
			got := dataSourceStateValues(t, state)
			for _, list := range tc.lists {
				if !got[list].Equal(cfg[list]) {
					t.Errorf("%s = %v, want %v", list, got[list], cfg[list])
				}
			}
			if tc.body != "" {
				assertJSONEqual(t, json.RawMessage(calls[0].body), tc.body)
			}
		})
	}
}
