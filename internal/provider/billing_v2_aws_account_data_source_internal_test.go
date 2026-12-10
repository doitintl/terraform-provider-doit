package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_aws_account"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_aws_accounts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// testBillingAwsActiveDataSourceItem is the account of
// testBillingAwsActiveJSON as the data sources hold it. Each call builds a
// new value.
func testBillingAwsActiveDataSourceItem(etag string) map[string]any {
	return map[string]any{
		"id":                testBillingAwsAccountID,
		"etag":              etag,
		"account_id":        testBillingAwsAccountID,
		"s3bucket":          testBillingAwsBucket,
		"export_name":       testBillingAwsExport,
		"export_version":    "2.0",
		"ready_to_activate": true,
		"state":             "active",
		"next":              nil,
		"stack": map[string]any{
			"state": "skipped", "update_time": "2026-12-10T08:53:32.346293Z", "template_url": "", "stack_name": "",
			"region": "", "role_name": "", "parameters": map[string]any{}, "quick_create_url": nil,
		},
		"exports": map[string]any{
			"state": "valid",
			"items": []any{map[string]any{
				"id": "ff743ce7f2e43fe4", "name": testBillingAwsExport, "version": "2.0", "bucket": testBillingAwsBucket,
				"path_prefix": "doit", "selected": true, "validation_errors": []any{}, "format": nil, "granularity": nil,
			}},
		},
		"errors":        []any{},
		"activate_time": "2026-12-10T08:53:32.346286Z",
	}
}

// testBillingAwsPendingDataSourceItem is the account of
// testBillingAwsPendingJSON as the data sources hold it: no bucket, export or
// exports, and an error whose time is converted to UTC.
func testBillingAwsPendingDataSourceItem() map[string]any {
	return map[string]any{
		"id":                "078091753773",
		"etag":              `"b1.p"`,
		"account_id":        "078091753773",
		"s3bucket":          nil,
		"export_name":       nil,
		"export_version":    nil,
		"ready_to_activate": false,
		"state":             "pending_stack",
		"next":              "deploy_stack",
		"stack": map[string]any{
			"state": "pending", "update_time": "2024-11-11T15:51:39.281098Z",
			"template_url": "https://doit-cmp-ops-pub.s3.amazonaws.com/prod/saas_create_role_N_policies.yml",
			"stack_name":   "DoiTSaaSAddBillingOrg", "region": "us-east-1", "role_name": "doitintl_cmp",
			"parameters": map[string]any{"CustomerId": "C1"}, "quick_create_url": nil,
		},
		"exports": nil,
		"errors": []any{map[string]any{
			"step": "export_discovery", "type": "role_not_assumable", "message": "m", "update_time": "2026-12-10T06:00:00Z",
		}},
		"activate_time": nil,
	}
}

// testDataSourceStateJSON renders the whole state as JSON for exact
// comparisons.
func testDataSourceStateJSON(t *testing.T, state tfsdk.State) string {
	t.Helper()
	return testJSON(t, testTerraformValueToAny(t, state.Raw))
}

func testJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestBillingV2AwsAccountDataSourceSchemasMatchResource pins what the
// conversion relies on: the singular data source's type and the list's item
// type are the resource's generated type without activation, which only a
// create returns. A spec change that gives one of them an attribute the
// others lack fails here.
func TestBillingV2AwsAccountDataSourceSchemasMatchResource(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	resourceSchema := testBillingAwsSchema(t)
	want := tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}
	for name, a := range resourceSchema.Attributes {
		if name == "timeouts" || name == "activation" {
			continue
		}
		want.AttributeTypes[name] = a.GetType().TerraformType(ctx)
	}
	if _, ok := resourceSchema.Attributes["activation"]; !ok {
		t.Fatal("the resource has no activation: drop the special case in billingV2AwsAccountTerraformValue")
	}
	for name, got := range map[string]tftypes.Type{
		"doit_billing_v2_aws_account":          billingV2AwsAccountDataSourceObjectType(ctx).TerraformType(ctx),
		"doit_billing_v2_aws_accounts (items)": datasource_billing_v2_aws_accounts.ItemsValue{}.Type(ctx).TerraformType(ctx),
	} {
		if !got.Equal(want) {
			t.Errorf("%s has type\n%s\nwant the resource's without activation\n%s", name, got, want)
		}
	}
}

// TestBillingV2AwsAccountDataSourceSchemaComputed: id is the only input; the
// data source takes nothing else from the configuration, and has none of the
// resource's defaults or validators.
func TestBillingV2AwsAccountDataSourceSchemaComputed(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	for name, ds := range map[string]datasource.DataSource{
		"doit_billing_v2_aws_account":  NewBillingV2AwsAccountDataSource(),
		"doit_billing_v2_aws_accounts": NewBillingV2AwsAccountsDataSource(),
	} {
		s := listDataSourceSchema(ctx, t, ds)
		attrs := s.Attributes
		if items, ok := attrs["items"].(schema.ListNestedAttribute); ok {
			attrs = items.NestedObject.Attributes
		}
		for attrName, a := range attrs {
			switch {
			case name == "doit_billing_v2_aws_account" && attrName == "id":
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

func TestBillingV2AwsAccountDataSourceRead(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		body string
		id   string
		want map[string]any
	}{
		{
			// The body of a create, with activation, maps too: the data
			// source does not have the attribute.
			name: "active, onboarded with doit_billing_v2_aws_account",
			body: testBillingAwsActiveJSON(`"b1.a"`, true),
			id:   testBillingAwsAccountID,
			want: testBillingAwsActiveDataSourceItem(`"b1.a"`),
		},
		{
			name: "onboarded in the console, waiting for the stack",
			body: testBillingAwsPendingJSON,
			id:   "078091753773",
			want: testBillingAwsPendingDataSourceItem(),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, requests := testCCV2JSONServer(t, http.StatusOK, "application/json", tt.body)
			state, diags := readTestCCV2DataSource(t, NewBillingV2AwsAccountDataSource(), server,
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

func TestBillingV2AwsAccountDataSourceReadErrors(t *testing.T) {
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
			// The API answers an unknown account ID with 404 not_found
			// (checked 2026-12-10).
			name:        "no onboarding for the account",
			status:      http.StatusNotFound,
			contentType: "application/problem+json",
			body:        `{"title": "Not found", "status": 404, "code": "not_found", "detail": "No AWS billing onboarding exists for this account."}`,
			wantSummary: "AWS Billing Account Not Found",
			wantDetail:  []string{`"111111111111"`, "status: 404", "No AWS billing onboarding exists for this account.", "doit_billing_v2_aws_accounts"},
		},
		{
			// The retry client returns a 403 as an error, not as a response.
			name:        "reseller customer",
			status:      http.StatusForbidden,
			contentType: "application/problem+json",
			body:        `{"title": "Forbidden", "status": 403, "code": "onboarding.billing_customer_type_unsupported", "detail": "MTS customers onboard in the Console."}`,
			wantSummary: "Error Reading AWS Billing Account",
			wantDetail:  []string{"111111111111", "403", "MTS customers onboard in the Console.", "onboard AWS billing in the DoiT console"},
		},
		{
			name:        "server error",
			status:      http.StatusInternalServerError,
			contentType: "application/problem+json",
			body:        `{"title": "Internal", "status": 500, "code": "internal"}`,
			wantSummary: "Error Reading AWS Billing Account",
			wantDetail:  []string{"111111111111", "500"},
		},
		{
			name:        "not JSON",
			status:      http.StatusOK,
			contentType: "text/plain",
			body:        "ok",
			wantSummary: "Error Reading AWS Billing Account",
			wantDetail:  []string{"111111111111", "status: 200", "body: ok"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, _ := testCCV2JSONServer(t, tt.status, tt.contentType, tt.body)
			_, diags := readTestCCV2DataSource(t, NewBillingV2AwsAccountDataSource(), server,
				map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "111111111111")})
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

// TestBillingV2AwsAccountDataSourceUnknownConfig: with unknown configuration
// the read makes no request, marks everything it would take from the API
// unknown and keeps id as configured.
func TestBillingV2AwsAccountDataSourceUnknownConfig(t *testing.T) {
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
				"id":       tftypes.NewValue(tftypes.String, testBillingAwsAccountID),
				"timeouts": tftypes.NewValue(timeoutsType, tftypes.UnknownValue),
			},
			wantID: testBillingAwsAccountID,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, requests := testCCV2JSONServer(t, http.StatusOK, "application/json", testBillingAwsActiveJSON(`"b1.a"`, false))
			state, diags := readTestCCV2DataSource(t, NewBillingV2AwsAccountDataSource(), server, tt.config)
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
			if want := len(datasource_billing_v2_aws_account.BillingV2AwsAccountDataSourceSchema(t.Context()).Attributes) - 1; checked != want {
				t.Errorf("checked %d attributes, want %d", checked, want)
			}
		})
	}
}

func TestBillingV2AwsCustomerTypeHint(t *testing.T) {
	t.Parallel()
	problem := func(status int, body string) error { return testFailure(status, nil, body) }
	for _, tt := range []struct {
		name string
		err  error
		want string
	}{
		{"reseller customer", problem(403, `{"code":"onboarding.billing_customer_type_unsupported"}`),
			"\n\nResellers, their customers and shared payers onboard AWS billing in the DoiT console."},
		{"other refusal", problem(403, `{"code":"forbidden"}`), ""},
		{"not a problem", context.DeadlineExceeded, ""},
		{"no error body", errors.New("boom"), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := billingV2AwsCustomerTypeHint(tt.err); got != tt.want {
				t.Errorf("hint = %q, want %q", got, tt.want)
			}
		})
	}
}
