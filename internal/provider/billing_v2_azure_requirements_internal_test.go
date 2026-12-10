package provider

import (
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The JSON-form helpers (testCCV2ReqConfig, testCCV2ReqJSON, testCCV2ReqDecode,
// assertCCV2ReqEqualJSON, newTestCCV2ReqServerAt, testCCV2ReqReadWith) are
// shared with cloudconnect_v2_aws_requirements_internal_test.go.

const testBillingV2AzureReqPath = "/onboarding/v2/billing/azure/requirements"

// testBillingV2AzureReqResponse has the shape of a live response. The
// principal ID is upper case and the tag value mixed case, so that a mapping
// that normalizes case fails.
const testBillingV2AzureReqResponse = `{
  "storageAccountName": "examplecustomer2",
  "requiredStorageAccountTags": {"doit-customer-id": "ExampleCustomer"},
  "lighthouse": {
    "managedByTenantId": "5c0d2242-8740-49a1-9284-8dbb6365df6e",
    "mspOfferName": "Doit billing data export",
    "authorizations": [
      {"principalId": "D9DAD54D-C5FE-444E-84E7-0A29DB9C857D", "roleDefinitionId": "b24988ac-6180-42a0-ab88-20f7382dd24c", "displayName": "Contributor role"},
      {"principalId": "d9dad54d-c5fe-444e-84e7-0a29db9c857d", "roleDefinitionId": "91c1777a-f3dc-4fae-b103-61d183457e46", "displayName": "Managed Services Registration assignment Delete Role"}
    ]
  },
  "defaults": {"resourceGroup": "doit-billing-data-export", "container": "exportcontainer", "directoryPrefix": "exportfiles", "blobRetentionDays": 2},
  "exportSettings": {
    "requiredExportType": "ActualCost",
    "optionalExportTypes": ["FocusCost"],
    "recurrence": "Daily",
    "fileFormat": "Csv",
    "compressionMode": "None",
    "dataOverwriteBehavior": "OverwritePreviousReport"
  },
  "prerequisites": [
    "Deploy Azure Lighthouse delegation granting DoiT access to the target resource group and storage account.",
    "Tag the target storage account with doit-customer-id=ExampleCustomer.",
    "Create and run a daily ActualCost export (CSV, uncompressed, OverwritePreviousReport) to the storage container before connecting.",
    "Optionally create and run a daily FocusCost export in the same container and prefix to enable amortized cost."
  ]
}`

func testBillingV2AzureReqSchema(t *testing.T) schema.Schema {
	t.Helper()
	return testCCV2ReqSchemaOf(t, NewBillingV2AzureRequirementsDataSource)
}

func newTestBillingV2AzureReqServer(t *testing.T, status int, contentType, body string) *testCCV2ReqServer {
	t.Helper()
	return newTestCCV2ReqServerAt(t, testBillingV2AzureReqPath, status, contentType, body)
}

func testBillingV2AzureReqRead(t *testing.T, server *testCCV2ReqServer, config tfsdk.Config) datasource.ReadResponse {
	t.Helper()
	return testCCV2ReqReadWith(t, NewBillingV2AzureRequirementsDataSource, server.Server, config)
}

func TestBillingV2AzureRequirementsRead_RequestAndMapping(t *testing.T) {
	s := testBillingV2AzureReqSchema(t)
	server := newTestBillingV2AzureReqServer(t, http.StatusOK, "application/json", testBillingV2AzureReqResponse)
	resp := testBillingV2AzureReqRead(t, server, testCCV2ReqConfig(t, s, nil))
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if got := server.calls.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
	// The operation has no request body; the server checks method, path, the
	// absence of a query (no dryRun) and of an Idempotency-Key.
	if body := <-server.bodies; len(body) != 0 {
		t.Errorf("request body = %q, want none", body)
	}

	want := map[string]any{
		"timeouts":                      nil,
		"storage_account_name":          "examplecustomer2",
		"required_storage_account_tags": map[string]any{"doit-customer-id": "ExampleCustomer"},
		"lighthouse": map[string]any{
			"managed_by_tenant_id": "5c0d2242-8740-49a1-9284-8dbb6365df6e",
			"msp_offer_name":       "Doit billing data export",
			"authorizations": []any{
				map[string]any{
					"principal_id":       "D9DAD54D-C5FE-444E-84E7-0A29DB9C857D",
					"role_definition_id": "b24988ac-6180-42a0-ab88-20f7382dd24c",
					"display_name":       "Contributor role",
				},
				map[string]any{
					"principal_id":       "d9dad54d-c5fe-444e-84e7-0a29db9c857d",
					"role_definition_id": "91c1777a-f3dc-4fae-b103-61d183457e46",
					"display_name":       "Managed Services Registration assignment Delete Role",
				},
			},
		},
		"defaults": map[string]any{
			"resource_group":      "doit-billing-data-export",
			"container":           "exportcontainer",
			"directory_prefix":    "exportfiles",
			"blob_retention_days": float64(2),
		},
		"export_settings": map[string]any{
			"required_export_type":    "ActualCost",
			"optional_export_types":   []any{"FocusCost"},
			"recurrence":              "Daily",
			"file_format":             "Csv",
			"compression_mode":        "None",
			"data_overwrite_behavior": "OverwritePreviousReport",
		},
		"prerequisites": []any{
			"Deploy Azure Lighthouse delegation granting DoiT access to the target resource group and storage account.",
			"Tag the target storage account with doit-customer-id=ExampleCustomer.",
			"Create and run a daily ActualCost export (CSV, uncompressed, OverwritePreviousReport) to the storage container before connecting.",
			"Optionally create and run a daily FocusCost export in the same container and prefix to enable amortized cost.",
		},
	}
	assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), want)
}

// TestBillingV2AzureRequirementsRead_EmptyCollections checks that the map and
// the lists the API sends empty are empty in state, not null, so they can be
// iterated.
func TestBillingV2AzureRequirementsRead_EmptyCollections(t *testing.T) {
	s := testBillingV2AzureReqSchema(t)
	server := newTestBillingV2AzureReqServer(t, http.StatusOK, "application/json", `{
  "storageAccountName": "abc",
  "requiredStorageAccountTags": {},
  "lighthouse": {"managedByTenantId": "t", "mspOfferName": "o", "authorizations": []},
  "defaults": {"resourceGroup": "rg", "container": "c", "directoryPrefix": "p", "blobRetentionDays": 1},
  "exportSettings": {"requiredExportType": "ActualCost", "optionalExportTypes": [], "recurrence": "Daily", "fileFormat": "Csv", "compressionMode": "None", "dataOverwriteBehavior": "OverwritePreviousReport"},
  "prerequisites": []
}`)
	resp := testBillingV2AzureReqRead(t, server, testCCV2ReqConfig(t, s, nil))
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), map[string]any{
		"timeouts":                      nil,
		"storage_account_name":          "abc",
		"required_storage_account_tags": map[string]any{},
		"lighthouse":                    map[string]any{"managed_by_tenant_id": "t", "msp_offer_name": "o", "authorizations": []any{}},
		"defaults":                      map[string]any{"resource_group": "rg", "container": "c", "directory_prefix": "p", "blob_retention_days": float64(1)},
		"export_settings": map[string]any{
			"required_export_type": "ActualCost", "optional_export_types": []any{}, "recurrence": "Daily",
			"file_format": "Csv", "compression_mode": "None", "data_overwrite_behavior": "OverwritePreviousReport",
		},
		"prerequisites": []any{},
	})
}

// TestBillingV2AzureRequirementsRead_MissingCollections checks the same for a
// response that leaves the collections out (or sends null): the generated
// structs decode them as nil.
func TestBillingV2AzureRequirementsRead_MissingCollections(t *testing.T) {
	s := testBillingV2AzureReqSchema(t)
	server := newTestBillingV2AzureReqServer(t, http.StatusOK, "application/json", `{
  "storageAccountName": "abc",
  "requiredStorageAccountTags": null,
  "lighthouse": {"managedByTenantId": "t", "mspOfferName": "o"},
  "defaults": {"resourceGroup": "rg", "container": "c", "directoryPrefix": "p", "blobRetentionDays": 1},
  "exportSettings": {"requiredExportType": "ActualCost", "recurrence": "Daily", "fileFormat": "Csv", "compressionMode": "None", "dataOverwriteBehavior": "OverwritePreviousReport"}
}`)
	resp := testBillingV2AzureReqRead(t, server, testCCV2ReqConfig(t, s, nil))
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	got, ok := testCCV2ReqJSON(t, resp.State.Raw).(map[string]any)
	if !ok {
		t.Fatal("state is not an object")
	}
	lighthouse, _ := got["lighthouse"].(map[string]any)
	exportSettings, _ := got["export_settings"].(map[string]any)
	assertCCV2ReqEqualJSON(t, "collections", map[string]any{
		"required_storage_account_tags": got["required_storage_account_tags"],
		"authorizations":                lighthouse["authorizations"],
		"optional_export_types":         exportSettings["optional_export_types"],
		"prerequisites":                 got["prerequisites"],
	}, map[string]any{
		"required_storage_account_tags": map[string]any{},
		"authorizations":                []any{},
		"optional_export_types":         []any{},
		"prerequisites":                 []any{},
	})
}

func TestBillingV2AzureRequirementsRead_Errors(t *testing.T) {
	s := testBillingV2AzureReqSchema(t)
	for _, tc := range []struct {
		name        string
		status      int
		contentType string
		body        string
		want        []string
	}{
		{
			name:        "storage account limit reached",
			status:      http.StatusConflict,
			contentType: "application/problem+json",
			body: `{"type":"https://developer.doit.com/errors/onboarding.azure_storage_account_limit_reached",` +
				`"title":"The customer has reached the maximum number of Azure billing storage account names","status":409,` +
				`"detail":"This customer has reached the maximum number of Azure billing connections.",` +
				`"instance":"https://api.doit.com/requests/req_1","code":"onboarding.azure_storage_account_limit_reached","retryable":false}`,
			want: []string{
				"Could not resolve the Azure billing onboarding requirements: The customer has reached the maximum number of Azure billing storage account names (HTTP 409, onboarding.azure_storage_account_limit_reached).",
				"This customer has reached the maximum number of Azure billing connections.",
				"Request ID: req_1",
			},
		},
		{
			name:        "forbidden",
			status:      http.StatusForbidden,
			contentType: "application/problem+json",
			body: `{"type":"https://developer.doit.com/errors/forbidden","title":"Forbidden","status":403,` +
				`"detail":"The token lacks the required permission.",` +
				`"instance":"https://api.doit.com/requests/req_2","code":"forbidden","retryable":false}`,
			want: []string{
				"(HTTP 403, forbidden)",
				"The token lacks the required permission.",
				"Request ID: req_2",
			},
		},
		{
			name:        "success without JSON",
			status:      http.StatusOK,
			contentType: "text/plain",
			body:        "unexpected",
			want:        []string{"status: 200, body: unexpected"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestBillingV2AzureReqServer(t, tc.status, tc.contentType, tc.body)
			resp := testBillingV2AzureReqRead(t, server, testCCV2ReqConfig(t, s, nil))
			if got := resp.Diagnostics.ErrorsCount(); got != 1 {
				t.Fatalf("errors = %d, want 1: %v", got, resp.Diagnostics)
			}
			detail := resp.Diagnostics.Errors()[0].Detail()
			for _, want := range tc.want {
				if !strings.Contains(detail, want) {
					t.Errorf("detail %q does not contain %q", detail, want)
				}
			}
			if !resp.State.Raw.IsNull() {
				t.Fatal("a failed read must not write state")
			}
		})
	}
}

// TestBillingV2AzureRequirementsRead_UnknownConfig checks the defensive guard:
// timeouts is the only input, so an unknown timeout is the only way the
// configuration can be not fully known. No request, every result unknown,
// timeouts as configured.
func TestBillingV2AzureRequirementsRead_UnknownConfig(t *testing.T) {
	s := testBillingV2AzureReqSchema(t)
	server := newTestBillingV2AzureReqServer(t, http.StatusOK, "application/json", testBillingV2AzureReqResponse)
	unknownTimeouts := timeouts.Value{Object: types.ObjectValueMust(
		map[string]attr.Type{"read": types.StringType},
		map[string]attr.Value{"read": types.StringUnknown()})}
	resp := testBillingV2AzureReqRead(t, server, testCCV2ReqConfig(t, s, map[string]attr.Value{"timeouts": unknownTimeouts}))
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if got := server.calls.Load(); got != 0 {
		t.Fatalf("requests = %d, want 0", got)
	}
	want := map[string]any{"timeouts": map[string]any{"read": testCCV2ReqUnknown}}
	maps.Copy(want, map[string]any{
		"storage_account_name": testCCV2ReqUnknown, "required_storage_account_tags": testCCV2ReqUnknown,
		"lighthouse": testCCV2ReqUnknown, "defaults": testCCV2ReqUnknown, "export_settings": testCCV2ReqUnknown,
		"prerequisites": testCCV2ReqUnknown,
	})
	assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), want)
}

func TestBillingV2AzureRequirementsSchema_Attributes(t *testing.T) {
	s := testBillingV2AzureReqSchema(t)
	for name, want := range map[string]struct{ optional, computed bool }{
		"storage_account_name":          {computed: true},
		"required_storage_account_tags": {computed: true},
		"lighthouse":                    {computed: true},
		"defaults":                      {computed: true},
		"export_settings":               {computed: true},
		"prerequisites":                 {computed: true},
		"timeouts":                      {optional: true},
	} {
		a, ok := s.Attributes[name]
		if !ok {
			t.Errorf("%s: missing", name)
			continue
		}
		if a.IsRequired() || a.IsOptional() != want.optional || a.IsComputed() != want.computed {
			t.Errorf("%s: required=%v optional=%v computed=%v, want %+v", name, a.IsRequired(), a.IsOptional(), a.IsComputed(), want)
		}
	}
	// No other attribute, in particular no input from the X-Tenant-ID header
	// or the dryRun parameter.
	if got, want := len(s.Attributes), 7; got != want {
		t.Errorf("attributes = %d, want %d", got, want)
	}

	for name, wantText := range map[string]string{
		"storage_account_name":          "ignore_changes",
		"required_storage_account_tags": "doit-customer-id",
	} {
		if got := s.Attributes[name].GetMarkdownDescription(); !strings.Contains(got, wantText) {
			t.Errorf("%s description %q does not mention %q", name, got, wantText)
		}
	}
}
