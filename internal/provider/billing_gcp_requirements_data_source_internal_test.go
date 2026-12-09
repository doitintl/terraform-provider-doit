package provider

import (
	"testing"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
)

// Lists the API leaves out read as empty, never null, so that a module can
// iterate them.
func TestMapBillingGcpRequirementsToModel_NoGrantsOrPrerequisites(t *testing.T) {
	var data billingGcpRequirementsDataSourceModel
	diags := mapBillingGcpRequirementsToModel(t.Context(), &modelsv2.GcpBillingRequirementsResponse{
		ServiceAccountEmail: "doit-billing@example-project.iam.gserviceaccount.com",
	}, &data)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}

	if data.Grants.IsNull() || len(data.Grants.Elements()) != 0 {
		t.Errorf("grants = %v, want an empty list", data.Grants)
	}
	if data.Prerequisites.IsNull() || len(data.Prerequisites.Elements()) != 0 {
		t.Errorf("prerequisites = %v, want an empty list", data.Prerequisites)
	}
}
