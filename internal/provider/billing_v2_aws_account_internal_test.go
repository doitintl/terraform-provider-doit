package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_aws_account"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/oapi-codegen/nullable"
)

const (
	testBillingAwsAccountID = "123456789012"
	testBillingAwsBucket    = "example-cur-bucket"
	testBillingAwsExport    = "doitintl-export"
)

// testBillingAwsActiveJSON is the response of a readyToActivate create, as the
// API returned it on 2026-12-10 (the GET has no activation).
func testBillingAwsActiveJSON(etag string, withActivation bool) string {
	activation := ""
	if withActivation {
		activation = `, "activation": {"assetDiscovery": "requested"}`
	}
	return `{"etag": ` + jsonString(etag) + `, "id": "` + testBillingAwsAccountID + `", "accountId": "` + testBillingAwsAccountID + `",
  "s3Bucket": "` + testBillingAwsBucket + `", "exportName": "` + testBillingAwsExport + `", "exportVersion": "2.0",
  "readyToActivate": true, "state": "active", "next": null,
  "stack": {"state": "skipped", "updateTime": "2026-12-10T08:53:32.346293Z", "templateUrl": "", "stackName": "", "region": "", "roleName": "", "parameters": {}},
  "exports": {"state": "valid", "items": [{"id": "ff743ce7f2e43fe4", "name": "` + testBillingAwsExport + `", "version": "2.0",
    "bucket": "` + testBillingAwsBucket + `", "pathPrefix": "doit", "selected": true, "validationErrors": []}], "invalidItems": []},
  "errors": [], "activateTime": "2026-12-10T08:53:32.346286Z"` + activation + `}`
}

// testBillingAwsPendingJSON is an account onboarded with the stack in the
// DoiT console, waiting for its stack, without a bucket, export or exports.
const testBillingAwsPendingJSON = `{"etag": "\"b1.p\"", "id": "078091753773", "accountId": "078091753773",
  "s3Bucket": null, "exportName": null, "exportVersion": null, "readyToActivate": false,
  "state": "pending_stack", "next": "deploy_stack",
  "stack": {"state": "pending", "updateTime": "2024-11-11T15:51:39.281098Z",
    "templateUrl": "https://doit-cmp-ops-pub.s3.amazonaws.com/prod/saas_create_role_N_policies.yml",
    "stackName": "DoiTSaaSAddBillingOrg", "region": "us-east-1", "roleName": "doitintl_cmp", "parameters": {"CustomerId": "C1"}},
  "errors": [{"step": "export_discovery", "type": "role_not_assumable", "message": "m", "updateTime": "2026-12-10T08:00:00+02:00"}]}`

// testBillingAwsDiscoveredJSON is an account whose discovery found a valid
// export and an invalid one, before activation (doiteng/omni#75639).
const testBillingAwsDiscoveredJSON = `{"etag": "\"b1.d\"", "id": "` + testBillingAwsAccountID + `", "accountId": "` + testBillingAwsAccountID + `",
  "s3Bucket": "` + testBillingAwsBucket + `", "exportName": "minimal-export", "exportVersion": "2.0", "readyToActivate": true,
  "state": "activation_failed", "next": "fix_export",
  "exports": {"state": "valid",
    "items": [{"id": "a1", "name": "` + testBillingAwsExport + `", "version": "2.0", "bucket": "` + testBillingAwsBucket + `",
      "pathPrefix": "doit", "format": "PARQUET", "granularity": "HOURLY", "selected": false, "validationErrors": []}],
    "invalidItems": [{"id": "b2", "name": "minimal-export", "version": "2.0", "bucket": "` + testBillingAwsBucket + `",
      "pathPrefix": "minimal", "selected": false,
      "validationErrors": ["Missing required columns in export query statement: identity_line_item_id"]}]},
  "errors": []}`

// testBillingAwsActivationFailed is the 422 of a create whose export is not
// among the discovered ones, as the API returned it on 2026-12-10.
const testBillingAwsActivationFailed = `{"type": "https://developer.doit.com/errors/onboarding.billing_activation_failed",
  "title": "Billing wasn't activated; the reason is in details", "status": 422,
  "detail": "export no-such-export (version 2.0) isn't among the account's discovered exports: doitintl-export (version 2.0)",
  "code": "onboarding.billing_activation_failed", "retryable": false,
  "details": [{"field": "exportName", "issue": "export_not_found", "step": "activation"}]}`

// testBillingAwsActivationFailedInvalidExport is the 422 of a create whose
// export is in the bucket but fails validation next to a valid one: detail
// gives its validation errors (doiteng/omni#75639, billing_aws_ready_test.go).
const testBillingAwsActivationFailedInvalidExport = `{"type": "https://developer.doit.com/errors/onboarding.billing_activation_failed",
  "title": "Billing wasn't activated; the reason is in details", "status": 422,
  "detail": "export minimal-export (version 2.0) failed validation: Missing required columns in export query statement: identity_line_item_id; the account's valid exports: doitintl-export (version 2.0)",
  "code": "onboarding.billing_activation_failed", "retryable": false,
  "details": [{"field": "exportName", "issue": "export_not_found", "step": "activation"}]}`

const testBillingAwsBusy = `{"title": "busy", "status": 409, "code": "onboarding.billing_account_busy", "retryable": false,
  "details": [{"issue": "operation_in_progress"}]}`

func testBillingAwsSchema(t *testing.T) schema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	(&billingV2AwsAccountResource{}).Schema(t.Context(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", resp.Diagnostics)
	}
	return resp.Schema
}

// testBillingAwsModel returns a model with every attribute null.
func testBillingAwsModel(ctx context.Context) billingV2AwsAccountResourceModel {
	var m billingV2AwsAccountResourceModel
	for _, s := range []*types.String{&m.AccountId, &m.ActivateTime, &m.Etag, &m.ExportName, &m.ExportVersion,
		&m.Id, &m.Next, &m.S3bucket, &m.State} {
		*s = types.StringNull()
	}
	m.ReadyToActivate = types.BoolNull()
	m.Activation = resource_billing_v2_aws_account.NewActivationValueNull()
	m.Exports = resource_billing_v2_aws_account.NewExportsValueNull()
	m.Stack = resource_billing_v2_aws_account.NewStackValueNull()
	m.Errors = types.ListNull(testBillingAwsErrorType(ctx))
	m.Timeouts = timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{
		"create": types.StringType, "read": types.StringType, "update": types.StringType, "delete": types.StringType,
	})}
	return m
}

func testBillingAwsErrorType(ctx context.Context) resource_billing_v2_aws_account.ErrorsType {
	return resource_billing_v2_aws_account.ErrorsType{AttrTypes: resource_billing_v2_aws_account.ErrorsValue{}.AttributeTypes(ctx)}
}

func testBillingAwsItemType(ctx context.Context) resource_billing_v2_aws_account.ItemsType {
	return resource_billing_v2_aws_account.ItemsType{AttrTypes: resource_billing_v2_aws_account.ItemsValue{}.AttributeTypes(ctx)}
}

func testBillingAwsInvalidItemType(ctx context.Context) resource_billing_v2_aws_account.InvalidItemsType {
	return resource_billing_v2_aws_account.InvalidItemsType{AttrTypes: resource_billing_v2_aws_account.InvalidItemsValue{}.AttributeTypes(ctx)}
}

// testBillingAwsExportsJSON renders exports as JSON for exact comparison.
func testBillingAwsExportsJSON(t *testing.T, v resource_billing_v2_aws_account.ExportsValue) string {
	t.Helper()
	raw, err := v.ToTerraformValue(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(testTerraformValueToAny(t, raw), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// testBillingAwsConfig is the configuration of a create: the inputs set,
// everything else null.
func testBillingAwsConfig(ctx context.Context) billingV2AwsAccountResourceModel {
	m := testBillingAwsModel(ctx)
	m.AccountId = types.StringValue(testBillingAwsAccountID)
	m.S3bucket = types.StringValue(testBillingAwsBucket)
	m.ExportName = types.StringValue(testBillingAwsExport)
	m.ReadyToActivate = types.BoolValue(true)
	return m
}

// testBillingAwsCreatePlan is the plan of testBillingAwsConfig: what the
// configuration omits and no default sets is unknown.
func testBillingAwsCreatePlan(ctx context.Context) billingV2AwsAccountResourceModel {
	m := testBillingAwsConfig(ctx)
	for _, s := range []*types.String{&m.ActivateTime, &m.Etag, &m.ExportVersion, &m.Id, &m.Next, &m.State} {
		*s = types.StringUnknown()
	}
	m.Activation = resource_billing_v2_aws_account.NewActivationValueUnknown()
	m.Exports = resource_billing_v2_aws_account.NewExportsValueUnknown()
	m.Stack = resource_billing_v2_aws_account.NewStackValueUnknown()
	m.Errors = types.ListUnknown(testBillingAwsErrorType(ctx))
	return m
}

// testBillingAwsTimeouts is a timeouts block that sets create.
func testBillingAwsTimeouts(create string) timeouts.Value {
	return timeouts.Value{Object: types.ObjectValueMust(
		map[string]attr.Type{"create": types.StringType, "read": types.StringType, "update": types.StringType, "delete": types.StringType},
		map[string]attr.Value{"create": types.StringValue(create), "read": types.StringNull(), "update": types.StringNull(), "delete": types.StringNull()})}
}

// testBillingAwsStackAccountJSON is an active account onboarded with the
// stack in the DoiT console (readyToActivate false), as an import reads it.
func testBillingAwsStackAccountJSON() string {
	return strings.Replace(testBillingAwsActiveJSON(`"b1.s"`, false), `"readyToActivate": true`, `"readyToActivate": false`, 1)
}

// testBillingAwsInputsConfig is the configuration that sets the inputs of
// stored (account_id, s3bucket, export_name, export_version,
// ready_to_activate) and nothing else.
func testBillingAwsInputsConfig(ctx context.Context, stored billingV2AwsAccountResourceModel) billingV2AwsAccountResourceModel {
	m := testBillingAwsModel(ctx)
	m.AccountId = stored.AccountId
	m.S3bucket = stored.S3bucket
	m.ExportName = stored.ExportName
	m.ExportVersion = stored.ExportVersion
	m.ReadyToActivate = stored.ReadyToActivate
	return m
}

// testBillingAwsUpdatePlan is the plan of an update of stored that changes
// something (timeouts): the framework plans every Computed attribute without
// a plan modifier unknown, and keeps id and activation (UseStateForUnknown).
func testBillingAwsUpdatePlan(ctx context.Context, stored billingV2AwsAccountResourceModel) billingV2AwsAccountResourceModel {
	m := stored
	for _, s := range []*types.String{&m.ActivateTime, &m.Etag, &m.Next, &m.State} {
		*s = types.StringUnknown()
	}
	m.Exports = resource_billing_v2_aws_account.NewExportsValueUnknown()
	m.Stack = resource_billing_v2_aws_account.NewStackValueUnknown()
	m.Errors = types.ListUnknown(testBillingAwsErrorType(ctx))
	m.Timeouts = testBillingAwsTimeouts("10m")
	return m
}

func testBillingAwsRaw(t *testing.T, m billingV2AwsAccountResourceModel) tftypes.Value {
	t.Helper()
	ctx := t.Context()
	s := testBillingAwsSchema(t)
	p := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := p.Set(ctx, &m); diags.HasError() {
		t.Fatalf("set: %v", diags)
	}
	return p.Raw
}

func testBillingAwsPlan(t *testing.T, m billingV2AwsAccountResourceModel) tfsdk.Plan {
	t.Helper()
	return tfsdk.Plan{Schema: testBillingAwsSchema(t), Raw: testBillingAwsRaw(t, m)}
}

func testBillingAwsState(t *testing.T, m billingV2AwsAccountResourceModel) tfsdk.State {
	t.Helper()
	return tfsdk.State{Schema: testBillingAwsSchema(t), Raw: testBillingAwsRaw(t, m)}
}

func testBillingAwsEmptyState(t *testing.T) tfsdk.State {
	t.Helper()
	s := testBillingAwsSchema(t)
	return tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(t.Context()), nil)}
}

// testBillingAwsMapped maps body into a fresh model, as a Read after import
// does.
func testBillingAwsMapped(t *testing.T, body string) billingV2AwsAccountResourceModel {
	t.Helper()
	ctx := t.Context()
	var apiResp modelsv2.AwsBillingAccount
	if err := json.Unmarshal([]byte(body), &apiResp); err != nil {
		t.Fatal(err)
	}
	m := testBillingAwsModel(ctx)
	if diags := mapBillingV2AwsAccountToModel(ctx, &apiResp, &m); diags.HasError() {
		t.Fatalf("map: %v", diags)
	}
	return m
}

// testBillingAwsStateJSON renders a model as Terraform JSON for exact
// comparisons.
func testBillingAwsStateJSON(t *testing.T, m billingV2AwsAccountResourceModel) string {
	t.Helper()
	b, err := json.MarshalIndent(testTerraformValueToAny(t, testBillingAwsRaw(t, m)), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newTestBillingAwsResource(t *testing.T, server *httptest.Server) *billingV2AwsAccountResource {
	t.Helper()
	httpClient := server.Client() // starts the server and sets server.URL
	clients, err := newAPIClientsWithHTTPClient(server.URL, "token", "", "test", "dev", httpClient)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	return &billingV2AwsAccountResource{client: clients.v2}
}

func TestBillingV2AwsAccountSchema_PlanModifiers(t *testing.T) {
	ctx := t.Context()
	s := testBillingAwsSchema(t)
	replace := stringplanmodifier.RequiresReplace().Description(ctx)
	usfu := stringplanmodifier.UseStateForUnknown().Description(ctx)

	descriptions := func(name string) []string {
		var out []string
		switch a := s.Attributes[name].(type) {
		case schema.StringAttribute:
			for _, m := range a.PlanModifiers {
				out = append(out, m.Description(ctx))
			}
		case schema.BoolAttribute:
			for _, m := range a.PlanModifiers {
				out = append(out, m.Description(ctx))
			}
		case schema.SingleNestedAttribute:
			for _, m := range a.PlanModifiers {
				out = append(out, m.Description(ctx))
			}
		case schema.ListNestedAttribute:
			for _, m := range a.PlanModifiers {
				out = append(out, m.Description(ctx))
			}
		default:
			t.Fatalf("%s is %T", name, s.Attributes[name])
		}
		return out
	}

	for _, name := range []string{"account_id", "s3bucket", "ready_to_activate"} {
		if got := descriptions(name); !slices.Contains(got, replace) {
			t.Errorf("%s plan modifiers = %q, want RequiresReplace", name, got)
		}
	}
	// Optional+Computed: an omitted one plans unknown on any update (a change
	// of timeouts), which must not replace the account.
	replaceIfConfigured := stringplanmodifier.RequiresReplaceIfConfigured().Description(ctx)
	for _, name := range []string{"export_name", "export_version"} {
		if got := descriptions(name); !slices.Equal(got, []string{replaceIfConfigured}) {
			t.Errorf("%s plan modifiers = %q, want only RequiresReplaceIfConfigured", name, got)
		}
	}
	if got := descriptions("id"); !slices.Equal(got, []string{usfu}) {
		t.Errorf("id plan modifiers = %q, want UseStateForUnknown", got)
	}
	if got, want := descriptions("activation"), objectplanmodifier.UseStateForUnknown().Description(ctx); !slices.Equal(got, []string{want}) {
		t.Errorf("activation plan modifiers = %q, want UseStateForUnknown", got)
	}
	// Discovery and stack callbacks change these in the background.
	for _, name := range []string{"etag", "state", "next", "stack", "exports", "errors", "activate_time"} {
		if got := descriptions(name); len(got) != 0 {
			t.Errorf("%s plan modifiers = %q, want none", name, got)
		}
	}
}

func TestBillingV2AwsAccountToCreateRequest(t *testing.T) {
	ctx := t.Context()
	for _, tt := range []struct {
		name   string
		modify func(*billingV2AwsAccountResourceModel)
		want   string
	}{
		{
			name:   "export version omitted (unknown)",
			modify: func(m *billingV2AwsAccountResourceModel) { m.ExportVersion = types.StringUnknown() },
			want:   `{"accountId":"123456789012","exportName":"doitintl-export","readyToActivate":true,"s3Bucket":"example-cur-bucket"}`,
		},
		{
			name:   "legacy CUR",
			modify: func(m *billingV2AwsAccountResourceModel) { m.ExportVersion = types.StringValue("1.0") },
			want:   `{"accountId":"123456789012","exportName":"doitintl-export","exportVersion":"1.0","readyToActivate":true,"s3Bucket":"example-cur-bucket"}`,
		},
		{
			name: "export unknown is left out",
			modify: func(m *billingV2AwsAccountResourceModel) {
				m.ExportName = types.StringUnknown()
				m.ExportVersion = types.StringUnknown()
			},
			want: `{"accountId":"123456789012","readyToActivate":true,"s3Bucket":"example-cur-bucket"}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := testBillingAwsCreatePlan(ctx)
			tt.modify(&m)
			assertJSONEqual(t, m.toCreateRequest(), tt.want)
		})
	}
}

func TestMapBillingV2AwsAccountToModel(t *testing.T) {
	ctx := t.Context()

	t.Run("active account from a create", func(t *testing.T) {
		got := testBillingAwsStateJSON(t, testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.a"`, true)))
		want := testBillingAwsStateJSON(t, func() billingV2AwsAccountResourceModel {
			m := testBillingAwsConfig(ctx)
			m.Id = types.StringValue(testBillingAwsAccountID)
			m.Etag = types.StringValue(`"b1.a"`)
			m.ExportVersion = types.StringValue("2.0")
			m.State = types.StringValue("active")
			m.ActivateTime = types.StringValue("2026-12-10T08:53:32.346286Z")
			m.Activation = resource_billing_v2_aws_account.NewActivationValueMust(
				resource_billing_v2_aws_account.ActivationValue{}.AttributeTypes(ctx),
				map[string]attr.Value{"asset_discovery": types.StringValue("requested")})
			m.Stack = resource_billing_v2_aws_account.NewStackValueMust(
				resource_billing_v2_aws_account.StackValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"parameters":       types.MapValueMust(types.StringType, map[string]attr.Value{}),
					"quick_create_url": types.StringNull(),
					"region":           types.StringValue(""),
					"role_name":        types.StringValue(""),
					"stack_name":       types.StringValue(""),
					"state":            types.StringValue("skipped"),
					"template_url":     types.StringValue(""),
					"update_time":      types.StringValue("2026-12-10T08:53:32.346293Z"),
				})
			item := resource_billing_v2_aws_account.NewItemsValueMust(
				resource_billing_v2_aws_account.ItemsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"bucket":            types.StringValue(testBillingAwsBucket),
					"format":            types.StringNull(),
					"granularity":       types.StringNull(),
					"id":                types.StringValue("ff743ce7f2e43fe4"),
					"name":              types.StringValue(testBillingAwsExport),
					"path_prefix":       types.StringValue("doit"),
					"selected":          types.BoolValue(true),
					"validation_errors": types.ListValueMust(types.StringType, []attr.Value{}),
					"version":           types.StringValue("2.0"),
				})
			m.Exports = resource_billing_v2_aws_account.NewExportsValueMust(
				resource_billing_v2_aws_account.ExportsValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"items":         types.ListValueMust(testBillingAwsItemType(ctx), []attr.Value{item}),
					"invalid_items": types.ListValueMust(testBillingAwsInvalidItemType(ctx), []attr.Value{}),
					"state":         types.StringValue("valid"),
				})
			m.Errors = types.ListValueMust(testBillingAwsErrorType(ctx), []attr.Value{})
			return m
		}())
		if got != want {
			t.Errorf("state =\n%s\nwant\n%s", got, want)
		}
	})

	// An export that failed validation next to a valid one is in
	// invalid_items with its validation errors, not in items.
	t.Run("invalid export next to a valid one", func(t *testing.T) {
		got := testBillingAwsExportsJSON(t, testBillingAwsMapped(t, testBillingAwsDiscoveredJSON).Exports)
		exportAttrs := func(id, name, prefix string, format, granularity types.String, validationErrors ...string) map[string]attr.Value {
			errs := make([]attr.Value, 0, len(validationErrors))
			for _, e := range validationErrors {
				errs = append(errs, types.StringValue(e))
			}
			return map[string]attr.Value{
				"bucket":            types.StringValue(testBillingAwsBucket),
				"format":            format,
				"granularity":       granularity,
				"id":                types.StringValue(id),
				"name":              types.StringValue(name),
				"path_prefix":       types.StringValue(prefix),
				"selected":          types.BoolValue(false),
				"validation_errors": types.ListValueMust(types.StringType, errs),
				"version":           types.StringValue("2.0"),
			}
		}
		valid := resource_billing_v2_aws_account.NewItemsValueMust(resource_billing_v2_aws_account.ItemsValue{}.AttributeTypes(ctx),
			exportAttrs("a1", testBillingAwsExport, "doit", types.StringValue("PARQUET"), types.StringValue("HOURLY")))
		invalid := resource_billing_v2_aws_account.NewInvalidItemsValueMust(resource_billing_v2_aws_account.InvalidItemsValue{}.AttributeTypes(ctx),
			exportAttrs("b2", "minimal-export", "minimal", types.StringNull(), types.StringNull(),
				"Missing required columns in export query statement: identity_line_item_id"))
		want := testBillingAwsExportsJSON(t, resource_billing_v2_aws_account.NewExportsValueMust(
			resource_billing_v2_aws_account.ExportsValue{}.AttributeTypes(ctx),
			map[string]attr.Value{
				"items":         types.ListValueMust(testBillingAwsItemType(ctx), []attr.Value{valid}),
				"invalid_items": types.ListValueMust(testBillingAwsInvalidItemType(ctx), []attr.Value{invalid}),
				"state":         types.StringValue("valid"),
			}))
		if got != want {
			t.Errorf("exports =\n%s\nwant\n%s", got, want)
		}
	})

	// invalidItems is required in the spec; a response without it, or with
	// null, maps to an empty list, which for_each can iterate.
	for name, replacement := range map[string]string{"invalid items absent": ``, "invalid items null": `, "invalidItems": null`} {
		t.Run(name, func(t *testing.T) {
			m := testBillingAwsMapped(t, strings.Replace(testBillingAwsActiveJSON(`"b1.a"`, true), `, "invalidItems": []`, replacement, 1))
			if l := m.Exports.InvalidItems; l.IsNull() || l.IsUnknown() || len(l.Elements()) != 0 {
				t.Errorf("exports.invalid_items = %v, want an empty list", l)
			}
			if l := m.Exports.Items; len(l.Elements()) != 1 {
				t.Errorf("exports.items = %v, want the valid export", l)
			}
		})
	}

	t.Run("console account waiting for its stack", func(t *testing.T) {
		m := testBillingAwsMapped(t, testBillingAwsPendingJSON)
		if !m.S3bucket.IsNull() || !m.ExportName.IsNull() || !m.ExportVersion.IsNull() {
			t.Errorf("s3bucket, export_name, export_version = %v, %v, %v; want null", m.S3bucket, m.ExportName, m.ExportVersion)
		}
		if m.ReadyToActivate.ValueBool() || m.Next.ValueString() != "deploy_stack" || m.State.ValueString() != "pending_stack" {
			t.Errorf("ready_to_activate, next, state = %v, %v, %v", m.ReadyToActivate, m.Next, m.State)
		}
		if !m.Exports.IsNull() || !m.ActivateTime.IsNull() || !m.Activation.IsNull() {
			t.Errorf("exports, activate_time, activation = %v, %v, %v; want null", m.Exports, m.ActivateTime, m.Activation)
		}
		var errs []resource_billing_v2_aws_account.ErrorsValue
		if diags := m.Errors.ElementsAs(ctx, &errs, false); diags.HasError() || len(errs) != 1 {
			t.Fatalf("errors = %v (%v)", m.Errors, diags)
		}
		// Timestamps are written in UTC.
		if got := errs[0].UpdateTime.ValueString(); got != "2026-12-10T06:00:00Z" {
			t.Errorf("errors[0].update_time = %q, want UTC", got)
		}
	})

	t.Run("stack without parameters maps to an empty map", func(t *testing.T) {
		m := testBillingAwsMapped(t, strings.Replace(testBillingAwsActiveJSON(`"b1.a"`, true), `"parameters": {}`, `"parameters": null`, 1))
		if p := m.Stack.Parameters; p.IsNull() || p.IsUnknown() || len(p.Elements()) != 0 {
			t.Errorf("stack.parameters = %v, want an empty map", p)
		}
	})

	// activation is only in the create response: a read keeps the stored
	// value.
	t.Run("read without activation keeps the stored one", func(t *testing.T) {
		stored := testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.a"`, true))
		want := testBillingAwsStateJSON(t, stored)
		var apiResp modelsv2.AwsBillingAccount
		if err := json.Unmarshal([]byte(testBillingAwsActiveJSON(`"b1.a"`, false)), &apiResp); err != nil {
			t.Fatal(err)
		}
		got := stored
		if diags := mapBillingV2AwsAccountToModel(ctx, &apiResp, &got); diags.HasError() {
			t.Fatal(diags)
		}
		if g := testBillingAwsStateJSON(t, got); g != want {
			t.Errorf("state =\n%s\nwant\n%s", g, want)
		}
	})
}

func TestOverlayBillingV2AwsAccountComputedFields(t *testing.T) {
	ctx := t.Context()
	var apiResp modelsv2.AwsBillingAccount
	if err := json.Unmarshal([]byte(testBillingAwsActiveJSON(`"b1.a"`, true)), &apiResp); err != nil {
		t.Fatal(err)
	}

	// Create: the omitted export_version resolves from the API, every
	// Computed-only attribute is the API's.
	plan := testBillingAwsCreatePlan(ctx)
	if diags := overlayBillingV2AwsAccountComputedFields(ctx, &apiResp, &plan); diags.HasError() {
		t.Fatal(diags)
	}
	if got, want := testBillingAwsStateJSON(t, plan), testBillingAwsStateJSON(t, testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.a"`, true))); got != want {
		t.Errorf("overlay =\n%s\nwant\n%s", got, want)
	}

	// A configured value is kept even if the API spells it differently.
	plan = testBillingAwsCreatePlan(ctx)
	plan.ExportVersion = types.StringValue("2.0")
	plan.ExportName = types.StringValue("configured")
	if diags := overlayBillingV2AwsAccountComputedFields(ctx, &apiResp, &plan); diags.HasError() {
		t.Fatal(diags)
	}
	if plan.ExportName.ValueString() != "configured" {
		t.Errorf("export_name = %v, want the planned value", plan.ExportName)
	}
}

func TestBillingV2AwsAccountModifyPlan(t *testing.T) {
	ctx := t.Context()
	s := testBillingAwsSchema(t)

	type row struct {
		name      string
		update    bool
		ready     types.Bool // configured value; the plan applies the default false to null
		export    types.String
		wantPaths []string
	}
	rows := []row{
		{"create, ready true, export set", false, types.BoolValue(true), types.StringValue(testBillingAwsExport), nil},
		{"create, ready omitted (default false)", false, types.BoolNull(), types.StringValue(testBillingAwsExport), []string{"ready_to_activate"}},
		{"create, ready false", false, types.BoolValue(false), types.StringValue(testBillingAwsExport), []string{"ready_to_activate"}},
		{"create, ready unknown (a reference)", false, types.BoolUnknown(), types.StringValue(testBillingAwsExport), nil},
		{"create, export omitted", false, types.BoolValue(true), types.StringNull(), []string{"export_name"}},
		{"create, export unknown (a reference)", false, types.BoolValue(true), types.StringUnknown(), nil},
		{"create, both wrong", false, types.BoolNull(), types.StringNull(), []string{"ready_to_activate", "export_name"}},
		// An imported stack account: ready_to_activate false, export omitted.
		{"update, ready false, export omitted", true, types.BoolNull(), types.StringNull(), nil},
	}
	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			config := testBillingAwsConfig(ctx)
			config.ReadyToActivate = tt.ready
			config.ExportName = tt.export

			planned := testBillingAwsCreatePlan(ctx)
			planned.ReadyToActivate = tt.ready
			if tt.ready.IsNull() {
				planned.ReadyToActivate = types.BoolValue(false) // schema Default
			}
			planned.ExportName = tt.export
			if tt.export.IsNull() {
				planned.ExportName = types.StringUnknown() // Optional+Computed without Default
			}

			state := testBillingAwsEmptyState(t)
			if tt.update {
				// An imported stack account whose configuration omits
				// ready_to_activate and the export, and changes timeouts.
				stored := testBillingAwsMapped(t, testBillingAwsStackAccountJSON())
				state = testBillingAwsState(t, stored)
				planned = testBillingAwsUpdatePlan(ctx, stored)
				planned.ExportName = types.StringUnknown()    // Optional+Computed, omitted
				planned.ExportVersion = types.StringUnknown() // Optional+Computed, omitted
				config = testBillingAwsModel(ctx)
				config.AccountId = stored.AccountId
				config.S3bucket = stored.S3bucket
				config.Timeouts = planned.Timeouts
			}

			plan := testBillingAwsPlan(t, planned)
			req := resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: s, Raw: testBillingAwsRaw(t, config)},
				Plan:   plan,
				State:  state,
			}
			resp := &resource.ModifyPlanResponse{Plan: req.Plan}
			(&billingV2AwsAccountResource{}).ModifyPlan(ctx, req, resp)

			var gotPaths []string
			for _, d := range resp.Diagnostics {
				if p, ok := d.(diag.DiagnosticWithPath); ok {
					gotPaths = append(gotPaths, p.Path().String())
					continue
				}
				gotPaths = append(gotPaths, "<no path>: "+d.Summary())
			}
			if !slices.Equal(gotPaths, tt.wantPaths) {
				t.Errorf("error paths = %q, want %q (diagnostics %v)", gotPaths, tt.wantPaths, resp.Diagnostics)
			}
			if !resp.Plan.Raw.Equal(plan.Raw) {
				t.Error("ModifyPlan changed the plan")
			}
		})
	}

	t.Run("destroy", func(t *testing.T) {
		s := testBillingAwsSchema(t)
		null := tftypes.NewValue(s.Type().TerraformType(ctx), nil)
		req := resource.ModifyPlanRequest{
			Config: tfsdk.Config{Schema: s, Raw: null},
			Plan:   tfsdk.Plan{Schema: s, Raw: null},
			State:  testBillingAwsState(t, testBillingAwsMapped(t, testBillingAwsPendingJSON)),
		}
		resp := &resource.ModifyPlanResponse{Plan: req.Plan}
		(&billingV2AwsAccountResource{}).ModifyPlan(ctx, req, resp)
		if len(resp.Diagnostics) != 0 {
			t.Errorf("diagnostics = %v", resp.Diagnostics)
		}
	})
}

func TestBillingV2AwsAccountCreate(t *testing.T) {
	ctx := t.Context()
	rec := &testCCV2Server{}
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		writeCCV2Response(w, http.StatusCreated, "application/json", testBillingAwsActiveJSON(`"b1.a"`, true))
	}))
	r := newTestBillingAwsResource(t, server)

	resp := &resource.CreateResponse{State: testBillingAwsEmptyState(t)}
	r.Create(ctx, resource.CreateRequest{Plan: testBillingAwsPlan(t, testBillingAwsCreatePlan(ctx))}, resp)
	if len(resp.Diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", resp.Diagnostics)
	}

	requests := rec.all()
	if len(requests) != 1 || requests[0].method != http.MethodPost || requests[0].path != "/onboarding/v2/billing/aws/accounts" {
		t.Fatalf("requests = %+v, want one create", requests)
	}
	if requests[0].header.Get("Idempotency-Key") == "" {
		t.Error("create sent no Idempotency-Key")
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(requests[0].body), &body)
	if body["readyToActivate"] != true || body["exportName"] != testBillingAwsExport {
		t.Errorf("body = %s", requests[0].body)
	}

	var state billingV2AwsAccountResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if got, want := testBillingAwsStateJSON(t, state), testBillingAwsStateJSON(t, testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.a"`, true))); got != want {
		t.Errorf("state =\n%s\nwant\n%s", got, want)
	}
}

// A failed activation saves no state, so the next apply creates again, with a
// new Idempotency-Key (the API replays the 422 for the same key).
func TestBillingV2AwsAccountCreate_ActivationFailedSavesNoState(t *testing.T) {
	for _, tt := range []struct {
		name string
		body string
		want []string // in the diagnostic's detail, next to the hint
	}{
		{"export not discovered", testBillingAwsActivationFailed,
			[]string{"isn't among the account's discovered exports: doitintl-export (version 2.0)"}},
		// The validation errors of the named export reach the user unchanged.
		{"export failed validation next to a valid one", testBillingAwsActivationFailedInvalidExport,
			[]string{"export minimal-export (version 2.0) failed validation: Missing required columns in export query statement: identity_line_item_id"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			rec := &testCCV2Server{}
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rec.record(r)
				if len(rec.all()) == 1 {
					writeCCV2Response(w, http.StatusUnprocessableEntity, "application/problem+json", tt.body)
					return
				}
				writeCCV2Response(w, http.StatusCreated, "application/json", testBillingAwsActiveJSON(`"b1.a"`, true))
			}))
			r := newTestBillingAwsResource(t, server)

			resp := &resource.CreateResponse{State: testBillingAwsEmptyState(t)}
			r.Create(ctx, resource.CreateRequest{Plan: testBillingAwsPlan(t, testBillingAwsCreatePlan(ctx))}, resp)
			if got := summaries(resp.Diagnostics); len(got) != 1 || got[0] != "Error: Error Creating AWS Billing Account" {
				t.Fatalf("diagnostics = %v", got)
			}
			detail := resp.Diagnostics[0].Detail()
			for _, want := range append([]string{
				"onboarding.billing_activation_failed", "exportName: export_not_found (step activation)",
				"nothing was saved in Terraform state", "exports.invalid_items", "recommended_columns",
			}, tt.want...) {
				if !strings.Contains(detail, want) {
					t.Errorf("detail does not contain %q:\n%s", want, detail)
				}
			}
			if strings.Contains(detail, "propagate") {
				t.Errorf("detail has the IAM propagation hint for export_not_found:\n%s", detail)
			}
			if !resp.State.Raw.IsNull() {
				t.Error("a failed create saved state")
			}

			// The next apply.
			resp = &resource.CreateResponse{State: testBillingAwsEmptyState(t)}
			r.Create(ctx, resource.CreateRequest{Plan: testBillingAwsPlan(t, testBillingAwsCreatePlan(ctx))}, resp)
			if len(resp.Diagnostics) != 0 {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			requests := rec.all()
			if len(requests) != 2 {
				t.Fatalf("requests = %d, want 2", len(requests))
			}
			if k0, k1 := requests[0].header.Get("Idempotency-Key"), requests[1].header.Get("Idempotency-Key"); k0 == "" || k0 == k1 {
				t.Errorf("keys = %q, %q; want a new key for the repeated create", k0, k1)
			}
		})
	}
}

func TestBillingV2AwsCreateHint(t *testing.T) {
	problem := func(status int, body string) error { return testFailure(status, nil, body) }
	exportNotFound := problem(422, `{"code":"onboarding.billing_activation_failed","details":[{"field":"exportName","issue":"export_not_found","step":"activation"}]}`)
	for _, tt := range []struct {
		name          string
		err           error
		exportVersion *string
		want          []string
		wantNone      []string
	}{
		// export_not_found also stands for an export that failed validation
		// next to valid ones; the requirements differ between a Data Export
		// and a legacy report.
		{"export not found, Data Export", exportNotFound, new("2.0"),
			[]string{"nothing was saved", "export_name, export_version and s3bucket", "validation failure", "exports.invalid_items",
				"doit_billing_v2_aws_account", "falls back to legacy", "Data Export", "required_columns", "recommended_columns", "supported_formats"},
			[]string{"propagate", "HOURLY"}},
		{"export not found, version left to the API", exportNotFound, nil,
			[]string{"Data Export", "required_columns", "recommended_columns"}, []string{"HOURLY"}},
		{"export not found, legacy CUR", exportNotFound, new("1.0"),
			[]string{"nothing was saved", "validation failure", "exports.invalid_items", "Cost and Usage Report", "HOURLY", "RESOURCES"},
			[]string{"required_columns", "recommended_columns", "supported_formats", "propagate"}},
		{"role not assumable", problem(422, `{"code":"onboarding.billing_activation_failed","details":[{"issue":"role_not_assumable","step":"export_discovery"}]}`), nil,
			[]string{"nothing was saved", "propagate"}, []string{"required_columns"}},
		{"insufficient permissions", problem(422, `{"code":"onboarding.billing_activation_failed","details":[{"issue":"insufficient_permissions"}]}`), nil,
			[]string{"propagate"}, nil},
		{"active with other settings", problem(409, `{"code":"conflict","details":[{"issue":"billing_active"}]}`), nil,
			[]string{"terraform import <resource address> 123456789012"}, nil},
		{"onboarding the other way", problem(409, `{"code":"conflict","details":[{"issue":"delete_required","field":"readyToActivate"}]}`), nil,
			[]string{"terraform import"}, nil},
		{"another customer", problem(409, `{"code":"onboarding.billing_account_already_connected","details":[{"issue":"delete_required"}]}`), nil,
			[]string{"another DoiT customer"}, []string{"terraform import"}},
		{"reseller", problem(403, `{"code":"onboarding.billing_customer_type_unsupported"}`), nil,
			[]string{"DoiT console"}, nil},
		{"other conflict", problem(409, `{"code":"conflict","details":[{"issue":"use_patch"}]}`), nil, nil, []string{"\n"}},
		{"not a problem", context.DeadlineExceeded, nil, nil, []string{"\n"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := billingV2AwsCreateHint(tt.err, testBillingAwsAccountID, tt.exportVersion)
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("hint does not contain %q: %q", w, got)
				}
			}
			for _, w := range tt.wantNone {
				if strings.Contains(got, w) {
					t.Errorf("hint contains %q: %q", w, got)
				}
			}
			if len(tt.want) == 0 && got != "" {
				t.Errorf("hint = %q, want none", got)
			}
		})
	}
}

// The busy 409 carries "retryable": false, but clears by itself: create and
// delete retry it, honouring Retry-After, with a new key per attempt.
func TestBillingV2AwsAccount_RetriesBusy(t *testing.T) {
	for _, op := range []string{http.MethodPost, http.MethodDelete} {
		t.Run(op, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				rec := &testCCV2Server{}
				server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					req := rec.record(r)
					if req.method == http.MethodGet {
						w.Header().Set("ETag", `"b1.a"`)
						writeCCV2Response(w, http.StatusOK, "application/json", testBillingAwsActiveJSON(`"b1.a"`, false))
						return
					}
					writes := 0
					for _, q := range rec.all() {
						if q.method == op {
							writes++
						}
					}
					if writes == 1 {
						w.Header().Set("Retry-After", "5")
						writeCCV2Response(w, http.StatusConflict, "application/problem+json", testBillingAwsBusy)
						return
					}
					if op == http.MethodDelete {
						w.WriteHeader(http.StatusNoContent)
						return
					}
					writeCCV2Response(w, http.StatusCreated, "application/json", testBillingAwsActiveJSON(`"b1.a"`, true))
				}))
				r := newTestBillingAwsResource(t, server)

				start := time.Now()
				var diags []string
				if op == http.MethodPost {
					resp := &resource.CreateResponse{State: testBillingAwsEmptyState(t)}
					r.Create(ctx, resource.CreateRequest{Plan: testBillingAwsPlan(t, testBillingAwsCreatePlan(ctx))}, resp)
					diags = summaries(resp.Diagnostics)
					if resp.State.Raw.IsNull() {
						t.Error("no state after the retried create")
					}
				} else {
					resp := &resource.DeleteResponse{}
					r.Delete(ctx, resource.DeleteRequest{State: testBillingAwsState(t, testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.a"`, true)))}, resp)
					diags = summaries(resp.Diagnostics)
				}
				if len(diags) != 0 {
					t.Fatalf("diagnostics = %v", diags)
				}
				if elapsed := time.Since(start); elapsed != 5*time.Second {
					t.Errorf("elapsed = %v, want the Retry-After of 5s", elapsed)
				}
				var keys []string
				for _, q := range rec.all() {
					if q.method == op {
						keys = append(keys, q.header.Get("Idempotency-Key"))
					}
				}
				if len(keys) != 2 || keys[0] == "" || keys[0] == keys[1] {
					t.Errorf("keys = %q, want two distinct keys", keys)
				}
			})
		})
	}
}

func TestBillingV2AwsAccountDelete(t *testing.T) {
	type answer struct {
		status int
		body   string
	}
	notFound := answer{404, `{"title":"not found","status":404,"code":"not_found"}`}
	blocked := answer{409, `{"title":"blocked","status":409,"code":"delete_blocked_by_dependencies","retryable":false,` +
		`"details":[{"issue":"dependent_resource","accountId":"111111111111"}]}`}
	stale := answer{412, `{"title":"stale","status":412,"code":"precondition_failed"}`}
	done := answer{204, ""}

	for _, tt := range []struct {
		name        string
		gets        []string // ETags of the successive GETs; "" answers 404
		deletes     []answer
		wantIfMatch []string
		wantSummary []string
		wantDetail  []string
	}{
		{"deletes with the current ETag", []string{`"b1.now"`}, []answer{done}, []string{`"b1.now"`}, nil, nil},
		{"already gone before the delete", []string{""}, nil, nil, nil, nil},
		{"gone at the delete", []string{`"b1.now"`}, []answer{notFound}, []string{`"b1.now"`}, nil, nil},
		{"stale ETag is retried once with the current one", []string{`"b1.now"`, `"b1.newer"`}, []answer{stale, done},
			[]string{`"b1.now"`, `"b1.newer"`}, nil, nil},
		{"stale ETag, then gone at the re-read", []string{`"b1.now"`, ""}, []answer{stale}, []string{`"b1.now"`}, nil, nil},
		{"stale twice is an error", []string{`"b1.now"`, `"b1.newer"`}, []answer{stale, stale},
			[]string{`"b1.now"`, `"b1.newer"`}, []string{"Error: Error Deleting AWS Billing Account"}, []string{"status: 412"}},
		{"blocked by Cloud Connect connections", []string{`"b1.now"`}, []answer{blocked}, []string{`"b1.now"`},
			[]string{"Error: Error Deleting AWS Billing Account"},
			[]string{"account 111111111111: dependent_resource", "Delete those connections first"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			rec := &testCCV2Server{}
			gets, deletes := 0, 0
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				req := rec.record(r)
				switch req.method {
				case http.MethodGet:
					etag := tt.gets[gets]
					gets++
					if etag == "" {
						writeCCV2Response(w, notFound.status, "application/problem+json", notFound.body)
						return
					}
					writeCCV2Response(w, http.StatusOK, "application/json", testBillingAwsActiveJSON(etag, false))
				case http.MethodDelete:
					a := tt.deletes[deletes]
					deletes++
					if a.status == 204 {
						w.WriteHeader(http.StatusNoContent)
						return
					}
					writeCCV2Response(w, a.status, "application/problem+json", a.body)
				}
			}))
			r := newTestBillingAwsResource(t, server)

			// The stored ETag is older than the account's: the delete reads
			// the current one first.
			resp := &resource.DeleteResponse{}
			r.Delete(ctx, resource.DeleteRequest{State: testBillingAwsState(t, testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.old"`, true)))}, resp)

			if got := summaries(resp.Diagnostics); !slices.Equal(got, tt.wantSummary) {
				t.Fatalf("diagnostics = %v, want %v", got, tt.wantSummary)
			}
			for _, want := range tt.wantDetail {
				if !strings.Contains(resp.Diagnostics[0].Detail(), want) {
					t.Errorf("detail does not contain %q:\n%s", want, resp.Diagnostics[0].Detail())
				}
			}
			var ifMatch, keys []string
			for _, req := range rec.all() {
				if req.method == http.MethodDelete {
					ifMatch = append(ifMatch, req.header.Get("If-Match"))
					keys = append(keys, req.header.Get("Idempotency-Key"))
				}
			}
			if !slices.Equal(ifMatch, tt.wantIfMatch) {
				t.Errorf("If-Match = %q, want %q", ifMatch, tt.wantIfMatch)
			}
			if len(keys) == 2 && keys[0] == keys[1] {
				t.Errorf("keys = %q, want a new key for the retry", keys)
			}
			if gets != len(tt.gets) || deletes != len(tt.deletes) {
				t.Errorf("GETs = %d, DELETEs = %d; want %d, %d", gets, deletes, len(tt.gets), len(tt.deletes))
			}
		})
	}
}

func TestBillingV2AwsAccountRead(t *testing.T) {
	ctx := t.Context()

	t.Run("404 removes the resource", func(t *testing.T) {
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeCCV2Response(w, http.StatusNotFound, "application/problem+json", `{"title":"not found","status":404,"code":"not_found"}`)
		}))
		r := newTestBillingAwsResource(t, server)
		stored := testBillingAwsState(t, testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.a"`, true)))
		resp := &resource.ReadResponse{State: stored}
		r.Read(ctx, resource.ReadRequest{State: stored}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("diagnostics: %v", resp.Diagnostics)
		}
		if !resp.State.Raw.IsNull() {
			t.Error("resource not removed from state")
		}
	})

	t.Run("import reads the account by its id", func(t *testing.T) {
		rec := &testCCV2Server{}
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec.record(r)
			writeCCV2Response(w, http.StatusOK, "application/json", testBillingAwsActiveJSON(`"b1.a"`, false))
		}))
		r := newTestBillingAwsResource(t, server)
		imported := testBillingAwsModel(ctx)
		imported.Id = types.StringValue(testBillingAwsAccountID)
		resp := &resource.ReadResponse{State: testBillingAwsState(t, imported)}
		r.Read(ctx, resource.ReadRequest{State: testBillingAwsState(t, imported)}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("diagnostics: %v", resp.Diagnostics)
		}
		if requests := rec.all(); len(requests) != 1 || requests[0].path != "/onboarding/v2/billing/aws/accounts/"+testBillingAwsAccountID {
			t.Errorf("requests = %+v", requests)
		}
		var state billingV2AwsAccountResourceModel
		resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
		if got, want := testBillingAwsStateJSON(t, state), testBillingAwsStateJSON(t, testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.a"`, false))); got != want {
			t.Errorf("state =\n%s\nwant\n%s", got, want)
		}
		if !state.Activation.IsNull() {
			t.Errorf("activation = %v, want null after an import", state.Activation)
		}
	})
}

// Update runs only for a change of timeouts: it refreshes the computed
// attributes with a GET and writes nothing. The configuration omits the
// export, which plans unknown on such an update; the API's value resolves it.
func TestBillingV2AwsAccountUpdate(t *testing.T) {
	ctx := t.Context()
	stored := testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.a"`, true))
	planned := testBillingAwsUpdatePlan(ctx, stored)
	planned.ExportName = types.StringUnknown()
	planned.ExportVersion = types.StringUnknown()

	t.Run("refreshes from a GET", func(t *testing.T) {
		rec := &testCCV2Server{}
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec.record(r)
			writeCCV2Response(w, http.StatusOK, "application/json", testBillingAwsActiveJSON(`"b1.newer"`, false))
		}))
		r := newTestBillingAwsResource(t, server)

		resp := &resource.UpdateResponse{State: testBillingAwsState(t, stored)}
		r.Update(ctx, resource.UpdateRequest{Plan: testBillingAwsPlan(t, planned), State: testBillingAwsState(t, stored)}, resp)
		if len(resp.Diagnostics) != 0 {
			t.Fatalf("diagnostics: %v", resp.Diagnostics)
		}
		if requests := rec.all(); len(requests) != 1 || requests[0].method != http.MethodGet ||
			requests[0].path != "/onboarding/v2/billing/aws/accounts/"+testBillingAwsAccountID {
			t.Errorf("requests = %+v, want one GET of the account", requests)
		}
		var state billingV2AwsAccountResourceModel
		resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
		want := testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.newer"`, false))
		want.Activation = stored.Activation // from the create, kept by UseStateForUnknown
		want.Timeouts = planned.Timeouts
		if got, w := testBillingAwsStateJSON(t, state), testBillingAwsStateJSON(t, want); got != w {
			t.Errorf("state =\n%s\nwant\n%s", got, w)
		}
	})

	t.Run("account gone", func(t *testing.T) {
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeCCV2Response(w, http.StatusNotFound, "application/problem+json", `{"title":"not found","status":404,"code":"not_found"}`)
		}))
		r := newTestBillingAwsResource(t, server)

		resp := &resource.UpdateResponse{State: testBillingAwsState(t, stored)}
		r.Update(ctx, resource.UpdateRequest{Plan: testBillingAwsPlan(t, planned), State: testBillingAwsState(t, stored)}, resp)
		if got := summaries(resp.Diagnostics); !slices.Equal(got, []string{"Error: AWS Billing Account Not Found"}) {
			t.Errorf("diagnostics = %v", got)
		}
	})
}

// TestBillingV2AwsAccountSchema_ReplaceDecisions runs the schema's plan
// modifiers of the inputs with the request Terraform hands them: a configured
// change replaces the account (the API cannot change it in place), while an
// omitted export, which plans unknown when anything else changes (a change of
// timeouts), keeps it. Config, plan and state of each row are built from one
// stored account, with the row's values in the attribute under test.
func TestBillingV2AwsAccountSchema_ReplaceDecisions(t *testing.T) {
	ctx := t.Context()
	s := testBillingAwsSchema(t)

	str := func(v string) attr.Value { return types.StringValue(v) }
	strNull, strUnknown := attr.Value(types.StringNull()), attr.Value(types.StringUnknown())
	set := func(m *billingV2AwsAccountResourceModel, name string, v attr.Value) {
		switch name {
		case "account_id":
			m.AccountId = v.(types.String)
		case "s3bucket":
			m.S3bucket = v.(types.String)
		case "export_name":
			m.ExportName = v.(types.String)
		case "export_version":
			m.ExportVersion = v.(types.String)
		case "ready_to_activate":
			m.ReadyToActivate = v.(types.Bool)
		default:
			t.Fatalf("unknown attribute %s", name)
		}
	}

	type row struct {
		name                   string
		attr                   string
		create                 bool
		otherChange            bool // timeouts change too: the volatile attributes plan unknown
		config, planned, prior attr.Value
		want                   bool
	}
	rows := []row{
		{"export_name changed", "export_name", false, false, str("b"), str("b"), str("a"), true},
		{"export_name unchanged", "export_name", false, false, str("a"), str("a"), str("a"), false},
		{"export_name omitted, timeouts changed", "export_name", false, true, strNull, strUnknown, str("a"), false},
		{"export_name omitted, nothing else changed", "export_name", false, false, strNull, str("a"), str("a"), false},
		{"export_name from an unknown reference", "export_name", false, false, strUnknown, strUnknown, str("a"), true},
		{"export_name on create", "export_name", true, false, str("a"), str("a"), strNull, false},
		{"export_version changed", "export_version", false, false, str("1.0"), str("1.0"), str("2.0"), true},
		{"export_version omitted, timeouts changed", "export_version", false, true, strNull, strUnknown, str("2.0"), false},
		{"export_version set to the stored default", "export_version", false, false, str("2.0"), str("2.0"), str("2.0"), false},
		{"s3bucket changed", "s3bucket", false, false, str("b"), str("b"), str("a"), true},
		{"s3bucket set where the API recorded none", "s3bucket", false, false, str("b"), str("b"), strNull, true},
		{"s3bucket unchanged, timeouts changed", "s3bucket", false, true, str("a"), str("a"), str("a"), false},
		{"account_id changed", "account_id", false, false, str("210987654321"), str("210987654321"), str(testBillingAwsAccountID), true},
		{"ready_to_activate set on an imported stack account", "ready_to_activate", false, false,
			types.BoolValue(true), types.BoolValue(true), types.BoolValue(false), true},
		{"ready_to_activate omitted on an imported stack account (default false)", "ready_to_activate", false, true,
			types.BoolNull(), types.BoolValue(false), types.BoolValue(false), false},
		{"ready_to_activate unchanged", "ready_to_activate", false, false,
			types.BoolValue(true), types.BoolValue(true), types.BoolValue(true), false},
	}
	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			var config, planned billingV2AwsAccountResourceModel
			state := testBillingAwsEmptyState(t)
			if tt.create {
				config, planned = testBillingAwsConfig(ctx), testBillingAwsCreatePlan(ctx)
			} else {
				stored := testBillingAwsMapped(t, testBillingAwsActiveJSON(`"b1.a"`, true))
				set(&stored, tt.attr, tt.prior)
				state = testBillingAwsState(t, stored)
				config = testBillingAwsInputsConfig(ctx, stored)
				planned = stored
				if tt.otherChange || !tt.planned.Equal(tt.prior) {
					planned = testBillingAwsUpdatePlan(ctx, stored)
					if !tt.otherChange {
						planned.Timeouts = stored.Timeouts
					}
				}
				if tt.otherChange {
					config.Timeouts = planned.Timeouts
				}
			}
			set(&config, tt.attr, tt.config)
			set(&planned, tt.attr, tt.planned)

			plan := testBillingAwsPlan(t, planned)
			cfg := tfsdk.Config{Schema: s, Raw: testBillingAwsRaw(t, config)}
			var got bool
			switch a := s.Attributes[tt.attr].(type) {
			case schema.StringAttribute:
				req := planmodifier.StringRequest{
					Path: path.Root(tt.attr), Config: cfg, Plan: plan, State: state,
					ConfigValue: tt.config.(types.String), PlanValue: tt.planned.(types.String), StateValue: tt.prior.(types.String),
				}
				resp := &planmodifier.StringResponse{PlanValue: req.PlanValue}
				for _, m := range a.PlanModifiers {
					m.PlanModifyString(ctx, req, resp)
				}
				if resp.Diagnostics.HasError() {
					t.Fatalf("diagnostics: %v", resp.Diagnostics)
				}
				got = resp.RequiresReplace
			case schema.BoolAttribute:
				req := planmodifier.BoolRequest{
					Path: path.Root(tt.attr), Config: cfg, Plan: plan, State: state,
					ConfigValue: tt.config.(types.Bool), PlanValue: tt.planned.(types.Bool), StateValue: tt.prior.(types.Bool),
				}
				resp := &planmodifier.BoolResponse{PlanValue: req.PlanValue}
				for _, m := range a.PlanModifiers {
					m.PlanModifyBool(ctx, req, resp)
				}
				if resp.Diagnostics.HasError() {
					t.Fatalf("diagnostics: %v", resp.Diagnostics)
				}
				got = resp.RequiresReplace
			default:
				t.Fatalf("%s is %T", tt.attr, s.Attributes[tt.attr])
			}
			if got != tt.want {
				t.Errorf("RequiresReplace = %v, want %v", got, tt.want)
			}
		})
	}
}

// A create that activated billing but could not start the discovery of the
// member accounts saves the account and warns; "requested" does not warn
// (TestBillingV2AwsAccountCreate).
func TestBillingV2AwsAccountCreate_AssetDiscoveryFailedWarns(t *testing.T) {
	ctx := t.Context()
	body := strings.Replace(testBillingAwsActiveJSON(`"b1.a"`, true), `"assetDiscovery": "requested"`, `"assetDiscovery": "failed"`, 1)
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeCCV2Response(w, http.StatusCreated, "application/json", body)
	}))
	r := newTestBillingAwsResource(t, server)

	resp := &resource.CreateResponse{State: testBillingAwsEmptyState(t)}
	r.Create(ctx, resource.CreateRequest{Plan: testBillingAwsPlan(t, testBillingAwsCreatePlan(ctx))}, resp)

	if got := summaries(resp.Diagnostics); !slices.Equal(got, []string{"Warning: AWS Member Account Discovery Failed"}) {
		t.Fatalf("diagnostics = %v, want one discovery warning", got)
	}
	if detail := resp.Diagnostics[0].Detail(); !strings.Contains(detail, testBillingAwsAccountID+" is active") {
		t.Errorf("detail = %q", detail)
	}
	var state billingV2AwsAccountResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if got, want := testBillingAwsStateJSON(t, state), testBillingAwsStateJSON(t, testBillingAwsMapped(t, body)); got != want {
		t.Errorf("state =\n%s\nwant\n%s", got, want)
	}
	if state.Activation.AssetDiscovery.ValueString() != "failed" {
		t.Errorf("activation.asset_discovery = %v", state.Activation.AssetDiscovery)
	}
}

func TestAddBillingV2AwsCreateWarnings(t *testing.T) {
	state := func(v modelsv2.AwsBillingAccountState) *modelsv2.AwsBillingAccountState { return &v }
	next := func(v modelsv2.AwsBillingAccountNext) nullable.Nullable[modelsv2.AwsBillingAccountNext] {
		return nullable.NewNullableWithValue(v)
	}
	activation := func(v string) *modelsv2.AwsBillingActivation {
		return &modelsv2.AwsBillingActivation{AssetDiscovery: v}
	}
	const notActive = "DoiT created the billing onboarding of AWS account " + testBillingAwsAccountID + ", but billing is not active (%s). " +
		"See errors in state, or the account in the DoiT console."

	for _, tt := range []struct {
		name    string
		account modelsv2.AwsBillingAccount
		want    []string // summary: detail
	}{
		{"active, discovery requested", modelsv2.AwsBillingAccount{State: state("active"), Activation: activation("requested")}, nil},
		{"active, discovery of a future value", modelsv2.AwsBillingAccount{State: state("active"), Activation: activation("deferred")}, nil},
		{"active, no activation", modelsv2.AwsBillingAccount{State: state("active")}, nil},
		{"active, discovery failed", modelsv2.AwsBillingAccount{State: state("active"), Activation: activation("failed")},
			[]string{"AWS Member Account Discovery Failed: Billing of AWS account " + testBillingAwsAccountID + " is active, but DoiT " +
				"could not start the discovery of the organization's member accounts as DoiT assets. They appear with DoiT's next scheduled " +
				"discovery. Resources that need those assets, such as Cloud Connect connections of the member accounts, may fail until then."}},
		{"not active, with a next step", modelsv2.AwsBillingAccount{State: state("activation_failed"), Next: next("fix_export")},
			[]string{"AWS Billing Not Active: " + fmt.Sprintf(notActive, "state activation_failed, next step fix_export")}},
		{"not active, next null", modelsv2.AwsBillingAccount{State: state("exports_found"), Next: nullable.NewNullNullable[modelsv2.AwsBillingAccountNext]()},
			[]string{"AWS Billing Not Active: " + fmt.Sprintf(notActive, "state exports_found")}},
		{"no state", modelsv2.AwsBillingAccount{},
			[]string{"AWS Billing Not Active: " + fmt.Sprintf(notActive, "state unknown")}},
		// Discovery is only reported for an active account: it would
		// contradict the not-active warning.
		{"not active, discovery failed", modelsv2.AwsBillingAccount{State: state("no_exports"), Activation: activation("failed")},
			[]string{"AWS Billing Not Active: " + fmt.Sprintf(notActive, "state no_exports")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.account.AccountId = testBillingAwsAccountID
			var diags diag.Diagnostics
			addBillingV2AwsCreateWarnings(&diags, &tt.account)
			var got []string
			for _, d := range diags {
				if d.Severity() != diag.SeverityWarning {
					t.Errorf("%s is not a warning", d.Summary())
				}
				got = append(got, d.Summary()+": "+d.Detail())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("warnings =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}
