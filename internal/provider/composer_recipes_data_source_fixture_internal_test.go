package provider_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
)

func TestSelectComposerRecipeTestFixture(t *testing.T) {
	t.Run("skips recipe with only older resolved findings and uses default results query count", func(t *testing.T) {
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/insights/v2/recipes/100/results":
				// Recipe 100 has TotalResultsCount=3 from an older scan, but 0 rows under default last_scan_only:true.
				_, _ = w.Write([]byte(`{"items": [], "rowCount": 0}`))
			case "/insights/v2/recipes/200/results":
				// Recipe 200 has TotalResultsCount=3 on summary, but only 1 row under default last_scan_only:true.
				_, _ = w.Write([]byte(`{"items": [{"id": 1, "ruleId": 200, "accountId": "a", "issuedResourceId": "r1", "issuedResourceName": "r1", "provider": "azure", "detectionTime": "2026-03-02T16:46:39Z", "isActive": true, "solved": false}], "rowCount": 1}`))
			default:
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
		}))

		httpClient := server.Client()
		client, err := models.NewClientWithResponses(server.URL, models.WithHTTPClient(httpClient))
		if err != nil {
			t.Fatal(err)
		}

		recipes := []models.ComposerRecipe{
			{Id: 100, ActiveResultsCount: 0, ResolvedResultsCount: 3, TotalResultsCount: 3},
			{Id: 200, ActiveResultsCount: 1, ResolvedResultsCount: 2, TotalResultsCount: 3},
		}

		gotID, gotCount, err := selectComposerRecipeTestFixture(t.Context(), client, recipes)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotID != 200 {
			t.Errorf("recipeID = %d, want 200 (recipe 100 has 0 default results)", gotID)
		}
		if gotCount != 1 {
			t.Errorf("resultsCount = %d, want 1 (default query rowCount, not summary TotalResultsCount=3)", gotCount)
		}
	})

	t.Run("prefers recipe with at least 2 default results for pagination tests", func(t *testing.T) {
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/insights/v2/recipes/200/results":
				_, _ = w.Write([]byte(`{"items": [{"id": 1, "ruleId": 200, "accountId": "a", "issuedResourceId": "r1", "issuedResourceName": "r1", "provider": "azure", "detectionTime": "2026-03-02T16:46:39Z", "isActive": true, "solved": false}], "rowCount": 1}`))
			case "/insights/v2/recipes/300/results":
				_, _ = w.Write([]byte(`{"items": [
					{"id": 2, "ruleId": 300, "accountId": "a", "issuedResourceId": "r2", "issuedResourceName": "r2", "provider": "azure", "detectionTime": "2026-03-02T16:46:39Z", "isActive": true, "solved": false},
					{"id": 3, "ruleId": 300, "accountId": "a", "issuedResourceId": "r3", "issuedResourceName": "r3", "provider": "azure", "detectionTime": "2026-03-02T16:46:39Z", "isActive": true, "solved": false}
				], "rowCount": 2}`))
			default:
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
		}))

		httpClient := server.Client()
		client, err := models.NewClientWithResponses(server.URL, models.WithHTTPClient(httpClient))
		if err != nil {
			t.Fatal(err)
		}

		recipes := []models.ComposerRecipe{
			{Id: 200, ActiveResultsCount: 1, TotalResultsCount: 1},
			{Id: 300, ActiveResultsCount: 2, TotalResultsCount: 2},
		}

		gotID, gotCount, err := selectComposerRecipeTestFixture(t.Context(), client, recipes)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotID != 300 || gotCount != 2 {
			t.Errorf("got (%d, %d), want (300, 2)", gotID, gotCount)
		}
	})
}
