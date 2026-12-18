package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

// The client omits null filters, sends an empty value for [] and repeats
// the query key for multiple values. Read must also preserve the input in state.
func TestCloudDiagramListInputs(t *testing.T) {
	schemes := []string{"scheme_ids", "layer_ids", "type"}
	tags := []string{"tags"}
	for _, tc := range []struct {
		name, config, response, body string
		lists                        []string
		query                        url.Values
	}{
		{"cloud_diagrams", `{"resources":[]}`, "[]", `{"resources":[]}`, []string{"resources"}, url.Values{}},
		{"cloud_diagrams_schemes", `{}`, "{}", "{}", schemes, url.Values{}},
		{"cloud_diagrams_schemes", `{"scheme_ids":[]}`, "{}", `{"scheme":[]}`, schemes, url.Values{}},
		{"cloud_diagrams_schemes", `{"layer_ids":[]}`, "{}", `{"statussheet":[]}`, schemes, url.Values{}},
		{"cloud_diagrams_schemes", `{"type":[]}`, "{}", "{}", schemes, url.Values{"type": {""}}},
		{"cloud_diagrams_schemes", `{"type":["network","application"]}`, "{}", "{}", schemes,
			url.Values{"type": {"network", "application"}}},
		{"cloud_diagrams_activity_groups", `{"ss_id":"test"}`, "[]", "", tags, url.Values{"ss_id": {"test"}}},
		{"cloud_diagrams_activity_groups", `{"ss_id":"test","tags":[]}`, "[]", "", tags,
			url.Values{"ss_id": {"test"}, "tags": {""}}},
		{"cloud_diagrams_activity_groups", `{"ss_id":"test","tags":["team","prod"]}`, "[]", "", tags,
			url.Values{"ss_id": {"test"}, "tags": {"team", "prod"}}},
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
			query, err := url.ParseQuery(calls[0].query)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(query, tc.query) {
				t.Errorf("query = %q, want %q", query, tc.query)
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
