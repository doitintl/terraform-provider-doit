package provider

import (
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

// The JSON-form helpers (testCCV2ReqConfig, testCCV2ReqJSON,
// assertCCV2ReqEqualJSON, newTestCCV2ReqServerAt, testCCV2ReqReadWith) are
// shared with cloudconnect_v2_aws_requirements_internal_test.go.

const testBillingV2GcpReqPath = "/onboarding/v2/billing/gcp/requirements"

const testBillingV2GcpReqResponse = `{
  "serviceAccountEmail": "doit-billing@example-project.iam.gserviceaccount.com",
  "grants": [
    {"role": "roles/billing.viewer", "target": "billing_account"},
    {"role": "roles/bigquery.dataViewer", "target": "export_dataset"}
  ],
  "prerequisites": ["Enable the detailed usage cost export."]
}`

func testBillingV2GcpReqSchema(t *testing.T) schema.Schema {
	t.Helper()
	return testCCV2ReqSchemaOf(t, NewBillingV2GcpRequirementsDataSource)
}

func newTestBillingV2GcpReqServer(t *testing.T, status int, contentType, body string) *testCCV2ReqServer {
	t.Helper()
	return newTestCCV2ReqServerAt(t, testBillingV2GcpReqPath, status, contentType, body)
}

func testBillingV2GcpReqRead(t *testing.T, server *testCCV2ReqServer, config tfsdk.Config) datasource.ReadResponse {
	t.Helper()
	return testCCV2ReqReadWith(t, NewBillingV2GcpRequirementsDataSource, server.Server, config)
}

func TestBillingV2GcpRequirementsRead_RequestAndMapping(t *testing.T) {
	s := testBillingV2GcpReqSchema(t)
	server := newTestBillingV2GcpReqServer(t, http.StatusOK, "application/json", testBillingV2GcpReqResponse)
	resp := testBillingV2GcpReqRead(t, server, testCCV2ReqConfig(t, s, nil))
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if got := server.calls.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
	// The operation has no request body; the server checks method, path, the
	// absence of a query and of an Idempotency-Key.
	if body := <-server.bodies; len(body) != 0 {
		t.Errorf("request body = %q, want none", body)
	}

	assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), map[string]any{
		"timeouts":              nil,
		"service_account_email": "doit-billing@example-project.iam.gserviceaccount.com",
		"grants": []any{
			map[string]any{"role": "roles/billing.viewer", "target": "billing_account"},
			map[string]any{"role": "roles/bigquery.dataViewer", "target": "export_dataset"},
		},
		"prerequisites": []any{"Enable the detailed usage cost export."},
	})
}

// Lists the API sends empty, leaves out or sends as null are empty in state,
// never null, so that a module can iterate them.
func TestBillingV2GcpRequirementsRead_NoGrantsOrPrerequisites(t *testing.T) {
	s := testBillingV2GcpReqSchema(t)
	for name, body := range map[string]string{
		"empty":   `{"serviceAccountEmail": "doit-billing@example-project.iam.gserviceaccount.com", "grants": [], "prerequisites": []}`,
		"missing": `{"serviceAccountEmail": "doit-billing@example-project.iam.gserviceaccount.com"}`,
		"null":    `{"serviceAccountEmail": "doit-billing@example-project.iam.gserviceaccount.com", "grants": null, "prerequisites": null}`,
	} {
		t.Run(name, func(t *testing.T) {
			server := newTestBillingV2GcpReqServer(t, http.StatusOK, "application/json", body)
			resp := testBillingV2GcpReqRead(t, server, testCCV2ReqConfig(t, s, nil))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), map[string]any{
				"timeouts":              nil,
				"service_account_email": "doit-billing@example-project.iam.gserviceaccount.com",
				"grants":                []any{},
				"prerequisites":         []any{},
			})
		})
	}
}

func TestBillingV2GcpRequirementsRead_Errors(t *testing.T) {
	s := testBillingV2GcpReqSchema(t)
	for _, tc := range []struct {
		name        string
		status      int
		contentType string
		body        string
		want        []string
	}{
		{
			name:        "reader mismatch",
			status:      http.StatusConflict,
			contentType: "application/problem+json",
			body: `{"type":"https://developer.doit.com/errors/onboarding.billing_reader_mismatch",` +
				`"title":"DoiT's record of the customer's billing service account is inconsistent; contact DoiT support","status":409,` +
				`"detail":"The customer has more than one billing service account on record.",` +
				`"instance":"https://api.doit.com/requests/req_1","code":"onboarding.billing_reader_mismatch","retryable":false}`,
			want: []string{
				"Could not resolve GCP billing requirements: DoiT's record of the customer's billing service account is inconsistent; contact DoiT support (HTTP 409, onboarding.billing_reader_mismatch).",
				"The customer has more than one billing service account on record.",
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
			server := newTestBillingV2GcpReqServer(t, tc.status, tc.contentType, tc.body)
			resp := testBillingV2GcpReqRead(t, server, testCCV2ReqConfig(t, s, nil))
			if got := resp.Diagnostics.ErrorsCount(); got != 1 {
				t.Fatalf("errors = %d, want 1: %v", got, resp.Diagnostics)
			}
			if got := resp.Diagnostics.Errors()[0].Summary(); got != "Error Reading GCP Billing Requirements" {
				t.Errorf("summary = %q", got)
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

// timeouts is the only input, so an unknown timeout is the only way the
// configuration can be not fully known: no request, every result unknown,
// timeouts as configured.
func TestBillingV2GcpRequirementsRead_UnknownConfig(t *testing.T) {
	s := testBillingV2GcpReqSchema(t)
	server := newTestBillingV2GcpReqServer(t, http.StatusOK, "application/json", testBillingV2GcpReqResponse)
	unknownTimeouts := timeouts.Value{Object: types.ObjectValueMust(
		map[string]attr.Type{"read": types.StringType},
		map[string]attr.Value{"read": types.StringUnknown()})}
	resp := testBillingV2GcpReqRead(t, server, testCCV2ReqConfig(t, s, map[string]attr.Value{"timeouts": unknownTimeouts}))
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if got := server.calls.Load(); got != 0 {
		t.Fatalf("requests = %d, want 0", got)
	}
	assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), map[string]any{
		"timeouts":              map[string]any{"read": testCCV2ReqUnknown},
		"service_account_email": testCCV2ReqUnknown,
		"grants":                testCCV2ReqUnknown,
		"prerequisites":         testCCV2ReqUnknown,
	})
}

func TestBillingV2GcpRequirementsSchema_GrantsDescription(t *testing.T) {
	got := testBillingV2GcpReqSchema(t).Attributes["grants"].GetMarkdownDescription()
	if !strings.Contains(got, "`service_account_email`") || strings.Contains(got, "serviceAccountEmail") {
		t.Errorf("grants description = %q, want it to name service_account_email", got)
	}
}
