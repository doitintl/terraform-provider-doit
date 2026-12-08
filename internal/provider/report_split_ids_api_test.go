package provider_test

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
)

// TestAccReport_APISplitIDsAreAllocationGroupIDs pins the API behavior that the
// report mapping relies on: the id of a split that uses an allocation type is
// always the id of an allocation group, never the name of a dimension type.
//
// The API only accepts "attribution_group" / "allocation" as the split type
// among the allocation types, and answers a group split whose id is a type name
// ("attribution", "allocation_rule") with "attribution group does not exist".
// So a split's id never pairs with its type the way a filter's, a group's or a
// scope's id does, and mapReportToModel keeps it as the API returns it. If this
// test fails because the API accepted one of the requests, a split id can be a
// type name: normalize it like the id of a filter (normalizeDimensionsID), in
// the resource and in the data source, and revisit the id hint of the split
// type deprecation warnings.
func TestAccReport_APISplitIDsAreAllocationGroupIDs(t *testing.T) {
	skipIfNoAcc(t)
	testAccPreCheckFunc(t)()

	groupID := os.Getenv("TEST_ATTRIBUTION_GROUP")
	ruleID := testAttribution()
	if groupID == "" || ruleID == "" {
		t.Skip("TEST_ATTRIBUTION and TEST_ATTRIBUTION_GROUP must be set for this test")
	}

	client := getAPIClient(t)

	for _, tc := range []struct {
		name       string
		splitType  string
		splitID    string
		originType string
		wantError  string
	}{
		{"rule type", "attribution", "attribution", "attribution", "invalid split type"},
		{"rule type, new names", "allocation_rule", "allocation_rule", "allocation_rule", "invalid split type"},
		{"rule type with a group id", "attribution", groupID, "attribution", "invalid split type"},
		{"group type with the legacy rule type as id", "attribution_group", "attribution", "attribution", "attribution group does not exist"},
		{"group type with the new rule type as id", "allocation", "allocation_rule", "allocation_rule", "attribution group does not exist"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`{
  "name": "test-api-split-ids-%d",
  "config": {
    "metrics": [{"type": "basic", "value": "cost"}],
    "aggregation": "total",
    "timeInterval": "month",
    "dataSource": "billing",
    "layout": "table",
    "group": [{"type": "attribution_group", "id": %q}],
    "splits": [{
      "id": %q, "type": %q, "mode": "even", "includeOrigin": true,
      "origin": {"id": %q, "type": %q}, "targets": []
    }]
  }
}`, acctest.RandInt(), groupID, tc.splitID, tc.splitType, ruleID, tc.originType)

			resp, err := client.CreateReportWithBodyWithResponse(t.Context(), "application/json", strings.NewReader(body))
			if err == nil && resp.StatusCode() == http.StatusCreated {
				if resp.JSON201 != nil && resp.JSON201.Id != nil {
					if _, delErr := client.DeleteReportWithResponse(t.Context(), *resp.JSON201.Id); delErr != nil {
						t.Errorf("deleting the report the API created: %v", delErr)
					}
				}
				t.Fatalf("the API accepted a split of type %q with id %q; see the test description", tc.splitType, tc.splitID)
			}

			// The provider's client returns a 400 as an error carrying the body.
			got := ""
			switch {
			case err != nil:
				got = err.Error()
			default:
				got = fmt.Sprintf("status %d: %s", resp.StatusCode(), resp.Body)
			}
			if !strings.Contains(got, "400") || !strings.Contains(got, tc.wantError) {
				t.Errorf("response = %q, want a 400 containing %q", got, tc.wantError)
			}
		})
	}
}
