package provider

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_azure_subscription"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_azure_subscriptions"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// testBillingAzureLegacyJSON is a connection without discovered exports or a
// creation time, as the API returns records made before it recorded them: it
// sends directory as "" and focusDirectory and createTime as null.
const testBillingAzureLegacyJSON = `{
  "id": "` + testBillingAzureSubscriptionID + `", "etag": "\"0f0e\"",
  "subscriptionId": "` + testBillingAzureSubscriptionID + `", "resourceGroup": "Billing-RG",
  "storageAccount": "legacycustomer", "container": "exports", "directoryPrefix": "costs",
  "directory": "", "focusDirectory": null,
  "amortizedCostEnabled": false, "isBillingIngested": true, "createTime": null
}`

// testBillingAzureDataSourceItem is the connection of
// testBillingAzureDefaultJSON as the data sources hold it, with id as given.
// Each call builds a new value.
func testBillingAzureDataSourceItem(id, etag string) map[string]any {
	return map[string]any{
		"id":                     id,
		"etag":                   etag,
		"subscription_id":        testBillingAzureSubscriptionID,
		"resource_group":         "doit-billing-data-export",
		"storage_account":        "examplecustomer",
		"container":              "exportcontainer",
		"directory_prefix":       "exportfiles",
		"directory":              "exportfiles/DoiT-BillingDataExport",
		"focus_directory":        "exportfiles/DoiT-FocusCostExport",
		"amortized_cost_enabled": true,
		"is_billing_ingested":    false,
		"create_time":            "2026-12-10T14:42:17.5Z",
	}
}

// testBillingAzureLegacyDataSourceItem is the connection of
// testBillingAzureLegacyJSON as the data sources hold it.
func testBillingAzureLegacyDataSourceItem() map[string]any {
	return map[string]any{
		"id":                     testBillingAzureSubscriptionID,
		"etag":                   `"0f0e"`,
		"subscription_id":        testBillingAzureSubscriptionID,
		"resource_group":         "Billing-RG",
		"storage_account":        "legacycustomer",
		"container":              "exports",
		"directory_prefix":       "costs",
		"directory":              "",
		"focus_directory":        nil,
		"amortized_cost_enabled": false,
		"is_billing_ingested":    true,
		"create_time":            nil,
	}
}

// TestBillingV2AzureSubscriptionDataSourceSchemasMatchResource pins what the
// conversion relies on: the singular data source's type and the list's item
// type are the resource's generated type. A spec change that gives one of
// them an attribute the others lack fails here.
func TestBillingV2AzureSubscriptionDataSourceSchemasMatchResource(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	want := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
	for name, a := range testBillingAzureSchema(t).Attributes {
		if name == "timeouts" {
			continue
		}
		want.AttributeTypes[name] = a.GetType().TerraformType(ctx)
	}
	for name, got := range map[string]tftypes.Type{
		"doit_billing_v2_azure_subscription":          billingV2AzureSubscriptionDataSourceObjectType(ctx).TerraformType(ctx),
		"doit_billing_v2_azure_subscriptions (items)": datasource_billing_v2_azure_subscriptions.ItemsValue{}.Type(ctx).TerraformType(ctx),
	} {
		if !got.Equal(want) {
			t.Errorf("%s has type\n%s\nwant the resource's\n%s", name, got, want)
		}
	}
}

// TestBillingV2AzureSubscriptionDataSourceSchemaComputed: id is the only
// input; the data source takes nothing else from the configuration, and has
// none of the resource's defaults.
func TestBillingV2AzureSubscriptionDataSourceSchemaComputed(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	for name, ds := range map[string]datasource.DataSource{
		"doit_billing_v2_azure_subscription":  NewBillingV2AzureSubscriptionDataSource(),
		"doit_billing_v2_azure_subscriptions": NewBillingV2AzureSubscriptionsDataSource(),
	} {
		s := listDataSourceSchema(ctx, t, ds)
		attrs := s.Attributes
		if items, ok := attrs["items"].(schema.ListNestedAttribute); ok {
			attrs = items.NestedObject.Attributes
		}
		for attrName, a := range attrs {
			switch {
			case name == "doit_billing_v2_azure_subscription" && attrName == "id":
				if !a.IsRequired() {
					t.Errorf("%s: id is not Required", name)
				}
			case attrName == "timeouts":
			default:
				if !a.IsComputed() || a.IsOptional() || a.IsRequired() {
					t.Errorf("%s: %s is not Computed-only", name, attrName)
				}
			}
		}
	}
}

func TestBillingV2AzureSubscriptionDataSourceRead(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		body string
		id   string
		want map[string]any
	}{
		{
			name: "connected with the defaults and a FocusCost export",
			body: testBillingAzureDefaultJSON(`"314c"`),
			id:   testBillingAzureSubscriptionID,
			want: testBillingAzureDataSourceItem(testBillingAzureSubscriptionID, `"314c"`),
		},
		{
			name: "made before the API recorded exports and creation times",
			body: testBillingAzureLegacyJSON,
			id:   testBillingAzureSubscriptionID,
			want: testBillingAzureLegacyDataSourceItem(),
		},
		{
			// The API matches the id without case and returns it in lower
			// case. id keeps the configured spelling; subscription_id is
			// the API's.
			name: "upper-case id",
			body: testBillingAzureDefaultJSON(`"314c"`),
			id:   testBillingAzureSubscriptionIDUpper,
			want: testBillingAzureDataSourceItem(testBillingAzureSubscriptionIDUpper, `"314c"`),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, requests := testCCV2JSONServer(t, http.StatusOK, "application/json", tt.body)
			state, diags := readTestCCV2DataSource(t, NewBillingV2AzureSubscriptionDataSource(), server,
				map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, tt.id)})
			if diags.HasError() {
				t.Fatalf("read: %v", diags)
			}
			if n := requests.Load(); n != 1 {
				t.Errorf("made %d requests, want 1", n)
			}
			want := tt.want
			want["timeouts"] = nil
			if got, wantJSON := testDataSourceStateJSON(t, state), testJSON(t, want); got != wantJSON {
				t.Errorf("state =\n%s\nwant\n%s", got, wantJSON)
			}
		})
	}
}

func TestBillingV2AzureSubscriptionDataSourceReadErrors(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name        string
		status      int
		contentType string
		body        string
		wantSummary string
		wantDetail  []string
	}{
		{
			// The API answers a subscription without a billing connection
			// with 404 not_found (checked 2026-12-11).
			name:        "not connected",
			status:      http.StatusNotFound,
			contentType: "application/problem+json",
			body:        `{"title": "Not found", "status": 404, "code": "not_found", "detail": "No Azure billing connection exists for this subscription."}`,
			wantSummary: "Azure Billing Subscription Not Found",
			wantDetail: []string{`"` + testBillingAzureSubscriptionID + `"`, "status: 404",
				"No Azure billing connection exists for this subscription.", "doit_billing_v2_azure_subscriptions"},
		},
		{
			// The retry client returns a 403 as an error, not as a response.
			name:        "plan without Azure",
			status:      http.StatusForbidden,
			contentType: "application/problem+json",
			body:        `{"title": "Forbidden", "status": 403, "code": "forbidden", "details": [{"issue": "capability_not_entitled"}]}`,
			wantSummary: "Error Reading Azure Billing Subscription",
			wantDetail:  []string{testBillingAzureSubscriptionID, "403", "Your DoiT plan does not include Azure."},
		},
		{
			// An id that is not a UUID gets 400 validation_failed (checked
			// 2026-12-11), also an error of the retry client.
			name:        "malformed id",
			status:      http.StatusBadRequest,
			contentType: "application/problem+json",
			body:        `{"title": "Invalid", "status": 400, "code": "validation_failed", "detail": "id must be a valid Azure subscription UUID."}`,
			wantSummary: "Error Reading Azure Billing Subscription",
			wantDetail:  []string{"400", "id must be a valid Azure subscription UUID."},
		},
		{
			name:        "server error",
			status:      http.StatusInternalServerError,
			contentType: "application/problem+json",
			body:        `{"title": "Internal", "status": 500, "code": "internal"}`,
			wantSummary: "Error Reading Azure Billing Subscription",
			wantDetail:  []string{testBillingAzureSubscriptionID, "500"},
		},
		{
			name:        "not JSON",
			status:      http.StatusOK,
			contentType: "text/plain",
			body:        "ok",
			wantSummary: "Error Reading Azure Billing Subscription",
			wantDetail:  []string{testBillingAzureSubscriptionID, "status: 200", "body: ok"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, tt.status, tt.contentType, tt.body)
			_, diags := readTestCCV2DataSource(t, NewBillingV2AzureSubscriptionDataSource(), server,
				map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, testBillingAzureSubscriptionID)})
			errs := diags.Errors()
			if len(errs) != 1 {
				t.Fatalf("diagnostics = %v, want one error", diags)
			}
			if errs[0].Summary() != tt.wantSummary {
				t.Errorf("summary = %q, want %q", errs[0].Summary(), tt.wantSummary)
			}
			for _, want := range tt.wantDetail {
				if !strings.Contains(errs[0].Detail(), want) {
					t.Errorf("detail does not contain %q:\n%s", want, errs[0].Detail())
				}
			}
		})
	}
}

// TestBillingV2AzureSubscriptionDataSourceUnknownConfig: with unknown
// configuration the read makes no request, marks everything it would take
// from the API unknown and keeps id as configured.
func TestBillingV2AzureSubscriptionDataSourceUnknownConfig(t *testing.T) {
	t.Parallel()

	timeoutsType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"read": tftypes.String}}
	for _, tt := range []struct {
		name   string
		config map[string]tftypes.Value
		wantID string
	}{
		{
			name:   "unknown id",
			config: map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, tftypes.UnknownValue)},
			wantID: "<unknown>",
		},
		{
			name: "known id, unknown timeouts",
			config: map[string]tftypes.Value{
				"id":       tftypes.NewValue(tftypes.String, testBillingAzureSubscriptionIDUpper),
				"timeouts": tftypes.NewValue(timeoutsType, tftypes.UnknownValue),
			},
			wantID: testBillingAzureSubscriptionIDUpper,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, requests := testCCV2JSONServer(t, http.StatusOK, "application/json", testBillingAzureDefaultJSON(`"314c"`))
			state, diags := readTestCCV2DataSource(t, NewBillingV2AzureSubscriptionDataSource(), server, tt.config)
			if diags.HasError() {
				t.Fatalf("read: %v", diags)
			}
			if n := requests.Load(); n != 0 {
				t.Errorf("made %d requests, want none", n)
			}
			if got := stateString(t, state, path.Root("id")); got != tt.wantID {
				t.Errorf("id = %q, want %q", got, tt.wantID)
			}
			var attrs map[string]tftypes.Value
			if err := state.Raw.As(&attrs); err != nil {
				t.Fatal(err)
			}
			checked := 0
			for name, v := range attrs {
				if name == "id" || name == "timeouts" {
					continue
				}
				checked++
				if v.IsKnown() {
					t.Errorf("%s = %v, want unknown", name, v)
				}
			}
			if want := len(datasource_billing_v2_azure_subscription.BillingV2AzureSubscriptionDataSourceSchema(t.Context()).Attributes) - 1; checked != want {
				t.Errorf("checked %d attributes, want %d", checked, want)
			}
		})
	}
}

func TestBillingV2AzureEntitlementHint(t *testing.T) {
	t.Parallel()
	problem := func(status int, body string) error { return testFailure(status, nil, body) }
	for _, tt := range []struct {
		name string
		err  error
		want string
	}{
		{"not entitled", problem(403, `{"code":"forbidden","details":[{"issue":"capability_not_entitled"}]}`),
			"\n\nYour DoiT plan does not include Azure."},
		{"other forbidden", problem(403, `{"code":"forbidden","details":[{"issue":"tenant_not_permitted"}]}`), ""},
		{"issue under another code", problem(409, `{"code":"conflict","details":[{"issue":"capability_not_entitled"}]}`), ""},
		{"not a problem", context.DeadlineExceeded, ""},
		{"no error body", errors.New("boom"), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := billingV2AzureEntitlementHint(tt.err); got != tt.want {
				t.Errorf("hint = %q, want %q", got, tt.want)
			}
		})
	}
}
