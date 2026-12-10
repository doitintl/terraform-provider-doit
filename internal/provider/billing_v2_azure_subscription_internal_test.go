package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	testBillingAzureSubscriptionID      = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaabcd"
	testBillingAzureSubscriptionIDUpper = "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAABCD"
	testBillingAzurePath                = "/onboarding/v2/billing/azure/subscriptions"
)

func testBillingAzureSchema(t *testing.T) schema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	(&billingV2AzureSubscriptionResource{}).Schema(t.Context(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func testBillingAzureTimeouts(create, update string) timeouts.Value {
	value := func(s string) types.String {
		if s == "" {
			return types.StringNull()
		}
		return types.StringValue(s)
	}
	return timeouts.Value{Object: types.ObjectValueMust(
		map[string]attr.Type{"create": types.StringType, "read": types.StringType, "update": types.StringType, "delete": types.StringType},
		map[string]attr.Value{"create": value(create), "read": types.StringNull(), "update": value(update), "delete": types.StringNull()})}
}

// testBillingAzureConfig is a configuration that sets the subscription id in
// upper case and the storage account, and omits the rest.
func testBillingAzureConfig() billingV2AzureSubscriptionResourceModel {
	var m billingV2AzureSubscriptionResourceModel
	m.SubscriptionId = types.StringValue(testBillingAzureSubscriptionIDUpper)
	m.StorageAccount = types.StringValue("examplecustomer")
	m.Timeouts = timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{
		"create": types.StringType, "read": types.StringType, "update": types.StringType, "delete": types.StringType,
	})}
	return m
}

// testBillingAzureCreatePlan is the plan of a create of testBillingAzureConfig:
// the defaults are planned, every Computed-only attribute is unknown.
func testBillingAzureCreatePlan() billingV2AzureSubscriptionResourceModel {
	m := testBillingAzureConfig()
	m.ResourceGroup = types.StringValue("doit-billing-data-export")
	m.Container = types.StringValue("exportcontainer")
	m.DirectoryPrefix = types.StringValue("exportfiles")
	for _, s := range []*types.String{&m.Id, &m.Etag, &m.Directory, &m.FocusDirectory, &m.CreateTime} {
		*s = types.StringUnknown()
	}
	m.AmortizedCostEnabled = types.BoolUnknown()
	m.IsBillingIngested = types.BoolUnknown()
	return m
}

// testBillingAzureJSON is an API response. The API returns the subscription
// id in lower case. focus is the focusDirectory JSON value.
func testBillingAzureJSON(etag, resourceGroup, prefix, focus string) string {
	amortized := "true"
	if focus == "null" {
		amortized = "false"
	}
	return `{
  "id": "` + testBillingAzureSubscriptionID + `", "etag": ` + jsonString(etag) + `,
  "subscriptionId": "` + testBillingAzureSubscriptionID + `", "resourceGroup": ` + jsonString(resourceGroup) + `,
  "storageAccount": "examplecustomer", "container": "exportcontainer", "directoryPrefix": ` + jsonString(prefix) + `,
  "directory": ` + jsonString(prefix+"/DoiT-BillingDataExport") + `, "focusDirectory": ` + focus + `,
  "amortizedCostEnabled": ` + amortized + `, "isBillingIngested": false, "createTime": "2026-12-10T14:42:17.5Z"
}`
}

func testBillingAzureDefaultJSON(etag string) string {
	return testBillingAzureJSON(etag, "doit-billing-data-export", "exportfiles", `"exportfiles/DoiT-FocusCostExport"`)
}

func testBillingAzureDecode(t *testing.T, body string) *modelsv2.AzureBillingSubscription {
	t.Helper()
	var apiResp modelsv2.AzureBillingSubscription
	if err := json.Unmarshal([]byte(body), &apiResp); err != nil {
		t.Fatal(err)
	}
	return &apiResp
}

// testBillingAzureStoredModel is the state of the connection created with
// testBillingAzureConfig, mapped from body.
func testBillingAzureStoredModel(t *testing.T, body string) billingV2AzureSubscriptionResourceModel {
	t.Helper()
	m := testBillingAzureConfig()
	mapBillingV2AzureSubscriptionToModel(testBillingAzureDecode(t, body), &m)
	return m
}

func testBillingAzurePlan(t *testing.T, m billingV2AzureSubscriptionResourceModel) tfsdk.Plan {
	t.Helper()
	ctx := t.Context()
	s := testBillingAzureSchema(t)
	p := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := p.Set(ctx, &m); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}
	return p
}

func testBillingAzureState(t *testing.T, m billingV2AzureSubscriptionResourceModel) tfsdk.State {
	t.Helper()
	return tfsdk.State(testBillingAzurePlan(t, m))
}

func testBillingAzureEmptyState(t *testing.T) tfsdk.State {
	t.Helper()
	s := testBillingAzureSchema(t)
	return tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(t.Context()), nil)}
}

// testBillingAzureJSONOf renders a model as Terraform JSON for exact
// comparisons.
func testBillingAzureJSONOf(t *testing.T, m billingV2AzureSubscriptionResourceModel) string {
	t.Helper()
	b, err := json.MarshalIndent(testTerraformValueToAny(t, testBillingAzurePlan(t, m).Raw), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func testBillingAzureStateJSON(t *testing.T, s tfsdk.State) string {
	t.Helper()
	var m billingV2AzureSubscriptionResourceModel
	if diags := s.Get(t.Context(), &m); diags.HasError() {
		t.Fatalf("state: %v", diags)
	}
	return testBillingAzureJSONOf(t, m)
}

func newTestBillingAzureResource(t *testing.T, server *httptest.Server) *billingV2AzureSubscriptionResource {
	t.Helper()
	httpClient := server.Client() // starts the server and sets server.URL
	clients, err := newAPIClientsWithHTTPClient(server.URL, "token", "", "test", "dev", httpClient)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	return &billingV2AzureSubscriptionResource{client: clients.v2}
}

func TestBillingV2AzureSubscriptionSchema(t *testing.T) {
	ctx := t.Context()
	s := testBillingAzureSchema(t)

	caseOnly := requiresReplaceUnlessCaseOnly().Description(ctx)
	usfu := stringplanmodifier.UseStateForUnknown().Description(ctx)
	for name, want := range map[string][]string{
		"subscription_id":  {caseOnly},
		"id":               {usfu},
		"create_time":      {usfu},
		"storage_account":  nil,
		"resource_group":   nil,
		"container":        nil,
		"directory_prefix": nil,
		"etag":             nil,
		"directory":        nil,
		"focus_directory":  nil,
	} {
		a, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s is %T", name, s.Attributes[name])
		}
		var got []string
		for _, m := range a.PlanModifiers {
			got = append(got, m.Description(ctx))
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s plan modifiers = %q, want %q", name, got, want)
		}
	}
	for _, name := range []string{"amortized_cost_enabled", "is_billing_ingested"} {
		if a, ok := s.Attributes[name].(schema.BoolAttribute); !ok || len(a.PlanModifiers) != 0 {
			t.Errorf("%s plan modifiers = %v, want none (volatile)", name, a.PlanModifiers)
		}
	}

	// The spec's create defaults stay the Terraform defaults.
	for name, want := range map[string]string{
		"resource_group":   "doit-billing-data-export",
		"container":        "exportcontainer",
		"directory_prefix": "exportfiles",
	} {
		a, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok || a.Default == nil || !a.Optional || !a.Computed {
			t.Errorf("%s: want Optional+Computed with a Default", name)
			continue
		}
		resp := &defaults.StringResponse{}
		a.Default.DefaultString(ctx, defaults.StringRequest{}, resp)
		if resp.PlanValue.ValueString() != want {
			t.Errorf("%s default = %q, want %q", name, resp.PlanValue.ValueString(), want)
		}
	}
	if _, ok := s.Attributes["timeouts"]; !ok {
		t.Error("timeouts missing")
	}
}

// TestMapBillingV2AzureSubscriptionToModel maps responses against priors
// shaped as Terraform hands them over: the configured spelling after a create
// or update, null after an import.
func TestMapBillingV2AzureSubscriptionToModel(t *testing.T) {
	type spelling struct{ subscription, resourceGroup string }
	tests := []struct {
		name  string
		prior *spelling // nil: import
		body  string
		// want is the expected state, built separately from the code under
		// test.
		want func() billingV2AzureSubscriptionResourceModel
	}{
		{
			name: "import",
			body: testBillingAzureDefaultJSON(`"a"`),
			want: func() billingV2AzureSubscriptionResourceModel {
				return testBillingAzureExpected(testBillingAzureSubscriptionID, "doit-billing-data-export", "exportfiles",
					types.StringValue("exportfiles/DoiT-FocusCostExport"), true)
			},
		},
		{
			name:  "keeps the configured spelling of the ids that differ only in case",
			prior: &spelling{testBillingAzureSubscriptionIDUpper, "DOIT-Billing-Data-Export"},
			body:  testBillingAzureDefaultJSON(`"a"`),
			want: func() billingV2AzureSubscriptionResourceModel {
				return testBillingAzureExpected(testBillingAzureSubscriptionIDUpper, "DOIT-Billing-Data-Export", "exportfiles",
					types.StringValue("exportfiles/DoiT-FocusCostExport"), true)
			},
		},
		{
			name:  "takes the API's values when they differ beyond case",
			prior: &spelling{"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "other-group"},
			body:  testBillingAzureDefaultJSON(`"a"`),
			want: func() billingV2AzureSubscriptionResourceModel {
				return testBillingAzureExpected(testBillingAzureSubscriptionID, "doit-billing-data-export", "exportfiles",
					types.StringValue("exportfiles/DoiT-FocusCostExport"), true)
			},
		},
		{
			name: "no FocusCost export, legacy record without create time",
			body: strings.Replace(testBillingAzureJSON(`"a"`, "doit-billing-data-export", "exportfiles2", "null"),
				`"createTime": "2026-12-10T14:42:17.5Z"`, `"createTime": null`, 1),
			want: func() billingV2AzureSubscriptionResourceModel {
				m := testBillingAzureExpected(testBillingAzureSubscriptionID, "doit-billing-data-export", "exportfiles2",
					types.StringNull(), false)
				m.CreateTime = types.StringNull()
				return m
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var m billingV2AzureSubscriptionResourceModel
			m.Timeouts = testBillingAzureConfig().Timeouts
			// Every attribute starts as something the mapping must replace.
			m.StorageAccount = types.StringValue("stale")
			m.Etag = types.StringValue(`"stale"`)
			m.FocusDirectory = types.StringValue("stale")
			if tt.prior != nil {
				m.SubscriptionId = types.StringValue(tt.prior.subscription)
				m.ResourceGroup = types.StringValue(tt.prior.resourceGroup)
			}
			mapBillingV2AzureSubscriptionToModel(testBillingAzureDecode(t, tt.body), &m)
			if got, want := testBillingAzureJSONOf(t, m), testBillingAzureJSONOf(t, tt.want()); got != want {
				t.Errorf("state =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// testBillingAzureExpected is a mapped connection with etag "a".
func testBillingAzureExpected(subscriptionID, resourceGroup, prefix string, focus types.String, amortized bool) billingV2AzureSubscriptionResourceModel {
	var m billingV2AzureSubscriptionResourceModel
	m.Timeouts = testBillingAzureConfig().Timeouts
	m.Id = types.StringValue(testBillingAzureSubscriptionID)
	m.Etag = types.StringValue(`"a"`)
	m.SubscriptionId = types.StringValue(subscriptionID)
	m.ResourceGroup = types.StringValue(resourceGroup)
	m.StorageAccount = types.StringValue("examplecustomer")
	m.Container = types.StringValue("exportcontainer")
	m.DirectoryPrefix = types.StringValue(prefix)
	m.Directory = types.StringValue(prefix + "/DoiT-BillingDataExport")
	m.FocusDirectory = focus
	m.AmortizedCostEnabled = types.BoolValue(amortized)
	m.IsBillingIngested = types.BoolValue(false)
	m.CreateTime = types.StringValue("2026-12-10T14:42:17.5Z")
	return m
}

// TestOverlayBillingV2AzureSubscriptionComputedFields: the configured values
// keep their spelling, every computed value comes from the API.
func TestOverlayBillingV2AzureSubscriptionComputedFields(t *testing.T) {
	moved := testBillingAzureJSON(`"b"`, "doit-billing-data-export", "exportfiles2", "null")
	tests := []struct {
		name string
		plan func(t *testing.T) billingV2AzureSubscriptionResourceModel
		body string
		want func() billingV2AzureSubscriptionResourceModel
	}{
		{
			name: "create",
			plan: func(*testing.T) billingV2AzureSubscriptionResourceModel {
				plan := testBillingAzureCreatePlan()
				plan.ResourceGroup = types.StringValue("DOIT-Billing-Data-Export")
				return plan
			},
			body: testBillingAzureDefaultJSON(`"a"`),
			want: func() billingV2AzureSubscriptionResourceModel {
				return testBillingAzureExpected(testBillingAzureSubscriptionIDUpper, "DOIT-Billing-Data-Export", "exportfiles",
					types.StringValue("exportfiles/DoiT-FocusCostExport"), true)
			},
		},
		{
			// ModifyPlan plans the volatile attributes unknown on every update.
			name: "update, volatile unknown",
			plan: func(t *testing.T) billingV2AzureSubscriptionResourceModel {
				return testBillingAzureUpdatePlan(testBillingAzureStoredModel(t, testBillingAzureDefaultJSON(`"a"`)),
					func(m *billingV2AzureSubscriptionResourceModel) {
						m.DirectoryPrefix = types.StringValue("exportfiles2")
					})
			},
			body: moved,
			want: func() billingV2AzureSubscriptionResourceModel {
				m := testBillingAzureExpected(testBillingAzureSubscriptionIDUpper, "doit-billing-data-export", "exportfiles2",
					types.StringNull(), false)
				m.Etag = types.StringValue(`"b"`)
				return m
			},
		},
		{
			// A volatile value the plan holds as known stays: the plan is what
			// the framework compares the result with.
			name: "update, volatile known",
			plan: func(t *testing.T) billingV2AzureSubscriptionResourceModel {
				plan := testBillingAzureUpdatePlan(testBillingAzureStoredModel(t, testBillingAzureDefaultJSON(`"a"`)),
					func(m *billingV2AzureSubscriptionResourceModel) {
						m.DirectoryPrefix = types.StringValue("exportfiles2")
					})
				plan.IsBillingIngested = types.BoolValue(true)
				plan.Etag = types.StringValue(`"a"`)
				return plan
			},
			body: moved,
			want: func() billingV2AzureSubscriptionResourceModel {
				m := testBillingAzureExpected(testBillingAzureSubscriptionIDUpper, "doit-billing-data-export", "exportfiles2",
					types.StringNull(), false)
				m.IsBillingIngested = types.BoolValue(true)
				return m
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := tt.plan(t)
			overlayBillingV2AzureSubscriptionComputedFields(testBillingAzureDecode(t, tt.body), &plan)
			if got, want := testBillingAzureJSONOf(t, plan), testBillingAzureJSONOf(t, tt.want()); got != want {
				t.Errorf("state =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestBillingV2AzureSubscriptionToCreateRequest(t *testing.T) {
	plan := testBillingAzureCreatePlan()
	b, err := json.Marshal(plan.toCreateRequest())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"container":"exportcontainer","directoryPrefix":"exportfiles","resourceGroup":"doit-billing-data-export",` +
		`"storageAccount":"examplecustomer","subscriptionId":"` + testBillingAzureSubscriptionIDUpper + `"}`
	if string(b) != want {
		t.Errorf("body = %s, want %s", b, want)
	}
}

// TestBillingV2AzureSubscriptionToUpdateRequest: the PATCH sends the fields
// the plan changes and nothing else. The API keeps the stored spelling of a
// resource group that changes only in case, so that is not sent.
func TestBillingV2AzureSubscriptionToUpdateRequest(t *testing.T) {
	type change func(m *billingV2AzureSubscriptionResourceModel)
	tests := []struct {
		name        string
		change      change
		wantBody    string
		wantChanged bool
	}{
		{"nothing", func(*billingV2AzureSubscriptionResourceModel) {}, `{}`, false},
		{"subscription id case only", func(m *billingV2AzureSubscriptionResourceModel) {
			m.SubscriptionId = types.StringValue(testBillingAzureSubscriptionID)
		}, `{}`, false},
		{"resource group case only", func(m *billingV2AzureSubscriptionResourceModel) {
			m.ResourceGroup = types.StringValue("DOIT-Billing-Data-Export")
		}, `{}`, false},
		{"timeouts only", func(m *billingV2AzureSubscriptionResourceModel) {
			m.Timeouts = testBillingAzureTimeouts("", "30m")
		}, `{}`, false},
		{"storage account", func(m *billingV2AzureSubscriptionResourceModel) {
			m.StorageAccount = types.StringValue("examplecustomer2")
		}, `{"storageAccount":"examplecustomer2"}`, true},
		{"resource group", func(m *billingV2AzureSubscriptionResourceModel) {
			m.ResourceGroup = types.StringValue("other-group")
		}, `{"resourceGroup":"other-group"}`, true},
		{"container", func(m *billingV2AzureSubscriptionResourceModel) {
			m.Container = types.StringValue("other-container")
		}, `{"container":"other-container"}`, true},
		{"directory prefix", func(m *billingV2AzureSubscriptionResourceModel) {
			m.DirectoryPrefix = types.StringValue("exportfiles2")
		}, `{"directoryPrefix":"exportfiles2"}`, true},
		{"directory prefix case only is a change", func(m *billingV2AzureSubscriptionResourceModel) {
			m.DirectoryPrefix = types.StringValue("ExportFiles")
		}, `{"directoryPrefix":"ExportFiles"}`, true},
		{"several", func(m *billingV2AzureSubscriptionResourceModel) {
			m.StorageAccount = types.StringValue("examplecustomer2")
			m.ResourceGroup = types.StringValue("other-group")
			m.DirectoryPrefix = types.StringValue("exportfiles2")
		}, `{"directoryPrefix":"exportfiles2","resourceGroup":"other-group","storageAccount":"examplecustomer2"}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := testBillingAzureStoredModel(t, testBillingAzureDefaultJSON(`"a"`))
			plan := testBillingAzureStoredModel(t, testBillingAzureDefaultJSON(`"a"`))
			tt.change(&plan)
			req, changed := plan.toUpdateRequest(&state)
			b, err := json.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != tt.wantBody || changed != tt.wantChanged {
				t.Errorf("body = %s, changed = %v, want %s, %v", b, changed, tt.wantBody, tt.wantChanged)
			}
		})
	}
}

func TestBillingV2AzureSubscriptionCreate(t *testing.T) {
	ctx := t.Context()
	rec := &testCCV2Server{}
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		writeCCV2Response(w, http.StatusCreated, "application/json", testBillingAzureDefaultJSON(`"a"`))
	}))
	r := newTestBillingAzureResource(t, server)

	resp := &resource.CreateResponse{State: testBillingAzureEmptyState(t)}
	r.Create(ctx, resource.CreateRequest{Plan: testBillingAzurePlan(t, testBillingAzureCreatePlan())}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("diagnostics: %v", resp.Diagnostics)
	}

	requests := rec.all()
	if len(requests) != 1 || requests[0].method != http.MethodPost || requests[0].path != testBillingAzurePath {
		t.Fatalf("requests = %+v, want one POST %s", requests, testBillingAzurePath)
	}
	if requests[0].header.Get("Idempotency-Key") == "" {
		t.Error("Idempotency-Key missing")
	}
	want := testBillingAzureExpected(testBillingAzureSubscriptionIDUpper, "doit-billing-data-export", "exportfiles",
		types.StringValue("exportfiles/DoiT-FocusCostExport"), true)
	if got, want := testBillingAzureStateJSON(t, resp.State), testBillingAzureJSONOf(t, want); got != want {
		t.Errorf("state =\n%s\nwant\n%s", got, want)
	}
}

func testBillingAzureProblem(status int, code string, retryable bool) string {
	return testCCV2Problem(status, code, retryable)
}

// TestBillingV2AzureSubscriptionCreate_Retries: the propagation refusals are
// retried with a new Idempotency-Key per attempt. A missing manifest says
// "retryable": true too, but is reported at once. Nothing is saved after a
// refusal.
func TestBillingV2AzureSubscriptionCreate_Retries(t *testing.T) {
	tests := []struct {
		name string
		// refusals answers the first requests; later ones get 201.
		refusals []string
		status   int
		// createTimeout is the create timeout of the plan ("" for the default).
		createTimeout string
		wantRequests  int
		wantElapsed   time.Duration
		wantDetail    []string
	}{
		{name: "not delegated yet", status: http.StatusUnprocessableEntity,
			refusals:     []string{testBillingAzureProblem(422, problemCodeAzureSubscriptionNotDelegated, true)},
			wantRequests: 2, wantElapsed: problemRetryInterval},
		{name: "each propagation code", status: http.StatusUnprocessableEntity,
			refusals: []string{
				testBillingAzureProblem(422, problemCodeAzureStorageAccountNotFound, true),
				testBillingAzureProblem(422, problemCodeAzureStorageAccountTagMissing, true),
				testBillingAzureProblem(422, problemCodeAzureContainerNotFound, true),
				testBillingAzureProblem(422, problemCodeAzureContainerUnreachable, true),
			},
			wantRequests: 5, wantElapsed: 4 * problemRetryInterval},
		{name: "manifest not found", status: http.StatusUnprocessableEntity,
			refusals:     []string{testBillingAzureProblem(422, problemCodeAzureManifestNotFound, true)},
			wantRequests: 1, wantDetail: []string{"Run the ActualCost export once"}},
		{name: "actual cost export missing", status: http.StatusUnprocessableEntity,
			refusals:     []string{testBillingAzureProblem(422, problemCodeAzureActualCostExportMissing, true)},
			wantRequests: 1, wantDetail: []string{"Run the ActualCost export once"}},
		{name: "storage access blocked", status: http.StatusUnprocessableEntity,
			refusals:     []string{testBillingAzureProblem(422, "onboarding.azure_storage_access_blocked", false)},
			wantRequests: 1, wantDetail: []string{"onboarding.azure_storage_access_blocked"}},
		// 100 s is not a multiple of the retry interval, so the deadline and a
		// retry never come due at the same instant: attempts at 0, 15, ... 90 s.
		{name: "propagation outlasts the timeout", status: http.StatusUnprocessableEntity, createTimeout: "100s",
			refusals: func() []string {
				var out []string
				for range 10 {
					out = append(out, testBillingAzureProblem(422, problemCodeAzureSubscriptionNotDelegated, true))
				}
				return out
			}(),
			wantRequests: 7, wantElapsed: 100 * time.Second,
			wantDetail: []string{"context deadline exceeded", problemCodeAzureSubscriptionNotDelegated, "retried until the timeout"}},
		{name: "connected with another location", status: http.StatusConflict,
			refusals:     []string{testBillingAzureProblem(409, problemCodeAzureSubscriptionExportMismatch, false)},
			wantRequests: 1, wantDetail: []string{"terraform import <resource address> " + testBillingAzureSubscriptionID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				rec := &testCCV2Server{}
				server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					rec.record(r)
					if n := len(rec.all()); n <= len(tt.refusals) {
						writeCCV2Response(w, tt.status, "application/problem+json", tt.refusals[n-1])
						return
					}
					writeCCV2Response(w, http.StatusCreated, "application/json", testBillingAzureDefaultJSON(`"a"`))
				}))
				r := newTestBillingAzureResource(t, server)

				plan := testBillingAzureCreatePlan()
				if tt.createTimeout != "" {
					plan.Timeouts = testBillingAzureTimeouts(tt.createTimeout, "")
				}
				resp := &resource.CreateResponse{State: testBillingAzureEmptyState(t)}
				start := time.Now()
				r.Create(ctx, resource.CreateRequest{Plan: testBillingAzurePlan(t, plan)}, resp)
				elapsed := time.Since(start)

				wantError := len(tt.wantDetail) > 0
				if resp.Diagnostics.HasError() != wantError {
					t.Fatalf("diagnostics = %v, want error %v", resp.Diagnostics, wantError)
				}
				requests := rec.all()
				if len(requests) != tt.wantRequests {
					t.Fatalf("requests = %d, want %d", len(requests), tt.wantRequests)
				}
				if elapsed != tt.wantElapsed {
					t.Errorf("elapsed = %v, want %v", elapsed, tt.wantElapsed)
				}
				keys := map[string]bool{}
				for _, req := range requests {
					key := req.header.Get("Idempotency-Key")
					if key == "" || keys[key] {
						t.Errorf("Idempotency-Key %q is empty or reused", key)
					}
					keys[key] = true
				}
				if wantError {
					detail := resp.Diagnostics[0].Detail()
					for _, w := range tt.wantDetail {
						if !strings.Contains(detail, w) {
							t.Errorf("detail does not contain %q:\n%s", w, detail)
						}
					}
					if !resp.State.Raw.IsNull() {
						t.Error("state saved after a refused create")
					}
				}
			})
		})
	}
}

func TestBillingV2AzureCreateHint(t *testing.T) {
	problem := func(status int, body string) error { return testFailure(status, nil, body) }
	endedBy := func(ctxErr error, code string) error {
		return fmt.Errorf("%w (last response before giving up: %w)", ctxErr,
			problem(422, `{"code":"`+code+`","retryable":true}`))
	}
	timedOut := func(code string) error { return endedBy(context.DeadlineExceeded, code) }
	importHint := "\n\nYour DoiT customer has connected this subscription with another storage location already. " +
		"Nothing was saved in Terraform state; import the connection first:\n\n" +
		"  terraform import <resource address> " + testBillingAzureSubscriptionID + "\n\n" +
		"The next apply then moves it to the storage location of the configuration."
	exportHint := "\n\nDoiT reads the manifests that a Cost Management export writes when it runs, and a new export runs on its schedule. " +
		"Run the ActualCost export once (Run now in the Azure portal, or az rest --method post --url " +
		"\"https://management.azure.com/subscriptions/" + testBillingAzureSubscriptionID +
		"/providers/Microsoft.CostManagement/exports/<export name>/run?api-version=2023-08-01\"), " +
		"wait until its manifest is in the container under the directory prefix, and apply again."
	propagationHint := "\n\nAzure can take several minutes to make a new Lighthouse delegation, tag, container or role assignment visible to DoiT, " +
		"and the provider retried until the timeout. Apply again, or raise the timeout in the resource's timeouts block."
	for _, tt := range []struct {
		name string
		err  error
		want string
	}{
		{"other location", problem(409, `{"code":"onboarding.billing_subscription_export_mismatch"}`), importHint},
		{"another customer", problem(409, `{"code":"onboarding.billing_subscription_already_connected"}`),
			"\n\nThe Azure subscription is connected to another DoiT customer. It has to be disconnected there first."},
		{"not entitled", problem(403, `{"code":"forbidden","details":[{"issue":"capability_not_entitled"}]}`),
			"\n\nYour DoiT plan does not include Azure."},
		{"other forbidden", problem(403, `{"code":"forbidden","details":[{"issue":"tenant_not_permitted"}]}`), ""},
		{"manifest not found", problem(422, `{"code":"onboarding.azure_manifest_not_found","retryable":true}`), exportHint},
		{"actual cost export missing", problem(422, `{"code":"onboarding.azure_actual_cost_export_missing","retryable":true}`), exportHint},
		{"propagation, timed out", timedOut(problemCodeAzureContainerUnreachable), propagationHint},
		// A cancelled apply (Ctrl-C) did not wait for the timeout.
		{"propagation, cancelled", endedBy(context.Canceled, problemCodeAzureContainerUnreachable), ""},
		// A refusal that ended the retries is reported as it is.
		{"propagation, not timed out", problem(422, `{"code":"onboarding.azure_container_unreachable","retryable":true}`), ""},
		{"timed out on another code", timedOut("onboarding.azure_storage_access_blocked"), ""},
		{"not a problem", context.DeadlineExceeded, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := billingV2AzureCreateHint(tt.err, testBillingAzureSubscriptionIDUpper); got != tt.want {
				t.Errorf("hint = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBillingV2AzureSubscriptionRead(t *testing.T) {
	for _, tt := range []struct {
		name        string
		status      int
		wantRemoved bool
	}{
		{"found", http.StatusOK, false},
		{"gone", http.StatusNotFound, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != testBillingAzurePath+"/"+testBillingAzureSubscriptionID {
					t.Errorf("path = %s", r.URL.Path)
				}
				if tt.status == http.StatusNotFound {
					writeCCV2Response(w, http.StatusNotFound, "application/problem+json", `{"title": "x", "status": 404, "code": "not_found", "retryable": false}`)
					return
				}
				// Moved outside Terraform.
				writeCCV2Response(w, http.StatusOK, "application/json",
					testBillingAzureJSON(`"b"`, "doit-billing-data-export", "exportfiles2", "null"))
			}))
			r := newTestBillingAzureResource(t, server)

			stored := testBillingAzureStoredModel(t, testBillingAzureDefaultJSON(`"a"`))
			resp := &resource.ReadResponse{State: testBillingAzureState(t, stored)}
			r.Read(ctx, resource.ReadRequest{State: testBillingAzureState(t, stored)}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if resp.State.Raw.IsNull() != tt.wantRemoved {
				t.Fatalf("removed = %v, want %v", resp.State.Raw.IsNull(), tt.wantRemoved)
			}
			if tt.wantRemoved {
				return
			}
			want := testBillingAzureExpected(testBillingAzureSubscriptionIDUpper, "doit-billing-data-export", "exportfiles2",
				types.StringNull(), false)
			want.Etag = types.StringValue(`"b"`)
			if got, want := testBillingAzureStateJSON(t, resp.State), testBillingAzureJSONOf(t, want); got != want {
				t.Errorf("state =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// testBillingAzureUpdatePlan is the plan of an update of stored: the planned
// change applied, and the volatile attributes unknown (ModifyPlan).
func testBillingAzureUpdatePlan(stored billingV2AzureSubscriptionResourceModel, change func(m *billingV2AzureSubscriptionResourceModel)) billingV2AzureSubscriptionResourceModel {
	plan := stored
	change(&plan)
	for _, s := range []*types.String{&plan.Etag, &plan.Directory, &plan.FocusDirectory} {
		*s = types.StringUnknown()
	}
	plan.AmortizedCostEnabled = types.BoolUnknown()
	plan.IsBillingIngested = types.BoolUnknown()
	return plan
}

func TestBillingV2AzureSubscriptionUpdate(t *testing.T) {
	movePrefix := func(m *billingV2AzureSubscriptionResourceModel) {
		m.DirectoryPrefix = types.StringValue("exportfiles2")
	}
	caseOnly := func(m *billingV2AzureSubscriptionResourceModel) {
		m.SubscriptionId = types.StringValue(testBillingAzureSubscriptionID)
		m.ResourceGroup = types.StringValue("DOIT-Billing-Data-Export")
	}
	moved := testBillingAzureJSON(`"b"`, "doit-billing-data-export", "exportfiles2", "null")
	tests := []struct {
		name   string
		change func(m *billingV2AzureSubscriptionResourceModel)
		// patchStatus answers the PATCH (0: no PATCH expected).
		patchStatus int
		patchBody   string
		// getBody answers the GET of the no-write path; getStatus is 200
		// when zero.
		getBody     string
		getStatus   int
		wantMethods []string
		wantPatch   string
		wantSummary []string
		// wantDetail are parts of the first error's detail.
		wantDetail []string
		// want is the expected state after a successful update.
		want func() billingV2AzureSubscriptionResourceModel
	}{
		{name: "moves the directory prefix", change: movePrefix, patchStatus: http.StatusOK, patchBody: moved,
			wantMethods: []string{http.MethodPatch}, wantPatch: `{"directoryPrefix":"exportfiles2"}`,
			want: func() billingV2AzureSubscriptionResourceModel {
				m := testBillingAzureExpected(testBillingAzureSubscriptionIDUpper, "doit-billing-data-export", "exportfiles2",
					types.StringNull(), false)
				m.Etag = types.StringValue(`"b"`)
				return m
			}},
		{name: "case only writes nothing", change: caseOnly, getBody: testBillingAzureDefaultJSON(`"a"`),
			wantMethods: []string{http.MethodGet},
			want: func() billingV2AzureSubscriptionResourceModel {
				return testBillingAzureExpected(testBillingAzureSubscriptionID, "DOIT-Billing-Data-Export", "exportfiles",
					types.StringValue("exportfiles/DoiT-FocusCostExport"), true)
			}},
		{name: "case only, gone", change: caseOnly, getStatus: http.StatusNotFound,
			getBody:     `{"title": "x", "status": 404, "code": "not_found", "retryable": false}`,
			wantMethods: []string{http.MethodGet},
			wantSummary: []string{"Error: Azure Billing Subscription Not Found"}},
		{name: "case only, changed outside Terraform", change: caseOnly, getBody: moved,
			wantMethods: []string{http.MethodGet},
			wantSummary: []string{"Error: Azure Billing Subscription Changed Outside Terraform"}},
		{name: "stale etag is not retried", change: movePrefix, patchStatus: http.StatusPreconditionFailed,
			patchBody:   `{"title": "x", "status": 412, "code": "precondition_failed", "retryable": false}`,
			wantMethods: []string{http.MethodPatch}, wantPatch: `{"directoryPrefix":"exportfiles2"}`,
			wantSummary: []string{"Error: Azure Billing Subscription Changed Outside Terraform"}},
		{name: "gone", change: movePrefix, patchStatus: http.StatusNotFound,
			patchBody:   `{"title": "x", "status": 404, "code": "not_found", "retryable": false}`,
			wantMethods: []string{http.MethodPatch}, wantPatch: `{"directoryPrefix":"exportfiles2"}`,
			wantSummary: []string{"Error: Azure Billing Subscription Not Found"}},
		{name: "no manifest under the new prefix", change: movePrefix, patchStatus: http.StatusUnprocessableEntity,
			patchBody:   testBillingAzureProblem(422, problemCodeAzureManifestNotFound, true),
			wantMethods: []string{http.MethodPatch}, wantPatch: `{"directoryPrefix":"exportfiles2"}`,
			wantSummary: []string{"Error: Error Updating Azure Billing Subscription"},
			wantDetail:  []string{problemCodeAzureManifestNotFound, "Run the ActualCost export once", "/subscriptions/" + testBillingAzureSubscriptionID + "/"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A retried refusal waits in virtual time.
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				rec := &testCCV2Server{}
				server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					req := rec.record(r)
					if req.path != testBillingAzurePath+"/"+testBillingAzureSubscriptionID {
						t.Errorf("path = %s", req.path)
					}
					switch req.method {
					case http.MethodGet:
						if tt.getStatus == http.StatusNotFound {
							writeCCV2Response(w, http.StatusNotFound, "application/problem+json", tt.getBody)
							return
						}
						writeCCV2Response(w, http.StatusOK, "application/json", tt.getBody)
					case http.MethodPatch:
						if tt.patchStatus == 0 {
							// Answer at once: a dropped connection would be retried
							// until the update timeout.
							t.Errorf("unexpected PATCH %s", req.body)
							writeCCV2Response(w, http.StatusBadRequest, "application/problem+json",
								`{"title": "x", "status": 400, "code": "x", "retryable": false}`)
							return
						}
						contentType := "application/json"
						if tt.patchStatus != http.StatusOK {
							contentType = "application/problem+json"
						}
						writeCCV2Response(w, tt.patchStatus, contentType, tt.patchBody)
					default:
						t.Errorf("unexpected %s", req.method)
					}
				}))
				r := newTestBillingAzureResource(t, server)

				stored := testBillingAzureStoredModel(t, testBillingAzureDefaultJSON(`"a"`))
				plan := testBillingAzureUpdatePlan(stored, tt.change)
				resp := &resource.UpdateResponse{State: testBillingAzureState(t, stored)}
				start := time.Now()
				r.Update(ctx, resource.UpdateRequest{
					Plan:  testBillingAzurePlan(t, plan),
					State: testBillingAzureState(t, stored),
				}, resp)

				// None of these responses is retried.
				if elapsed := time.Since(start); elapsed != 0 {
					t.Errorf("elapsed = %v, want 0", elapsed)
				}
				if got := summaries(resp.Diagnostics); strings.Join(got, "|") != strings.Join(tt.wantSummary, "|") {
					t.Fatalf("diagnostics = %v, want %v", resp.Diagnostics, tt.wantSummary)
				}
				for _, w := range tt.wantDetail {
					if detail := resp.Diagnostics[0].Detail(); !strings.Contains(detail, w) {
						t.Errorf("detail does not contain %q:\n%s", w, detail)
					}
				}
				var methods []string
				for _, req := range rec.all() {
					methods = append(methods, req.method)
					if req.method != http.MethodPatch {
						continue
					}
					if req.body != tt.wantPatch {
						t.Errorf("PATCH body = %s, want %s", req.body, tt.wantPatch)
					}
					if got := req.header.Get("If-Match"); got != `"a"` {
						t.Errorf("If-Match = %q, want the stored etag", got)
					}
					if got := req.header.Get("Content-Type"); got != "application/merge-patch+json" {
						t.Errorf("Content-Type = %q", got)
					}
					if req.header.Get("Idempotency-Key") == "" {
						t.Error("Idempotency-Key missing")
					}
				}
				if strings.Join(methods, ",") != strings.Join(tt.wantMethods, ",") {
					t.Errorf("requests = %v, want %v", methods, tt.wantMethods)
				}
				if tt.want != nil {
					if got, want := testBillingAzureStateJSON(t, resp.State), testBillingAzureJSONOf(t, tt.want()); got != want {
						t.Errorf("state =\n%s\nwant\n%s", got, want)
					}
				}
			})
		})
	}
}

// TestBillingV2AzureSubscriptionUpdate_Retries: a PATCH refused while Azure
// propagates access is retried with the same If-Match and a new key.
func TestBillingV2AzureSubscriptionUpdate_Retries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		rec := &testCCV2Server{}
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec.record(r)
			if len(rec.all()) == 1 {
				writeCCV2Response(w, http.StatusUnprocessableEntity, "application/problem+json",
					testBillingAzureProblem(422, problemCodeAzureStorageAccountTagMissing, true))
				return
			}
			writeCCV2Response(w, http.StatusOK, "application/json", testBillingAzureJSON(`"b"`, "doit-billing-data-export", "exportfiles", `"exportfiles/DoiT-FocusCostExport"`))
		}))
		r := newTestBillingAzureResource(t, server)

		stored := testBillingAzureStoredModel(t, testBillingAzureDefaultJSON(`"a"`))
		plan := testBillingAzureUpdatePlan(stored, func(m *billingV2AzureSubscriptionResourceModel) {
			m.StorageAccount = types.StringValue("examplecustomer2")
		})
		resp := &resource.UpdateResponse{State: testBillingAzureState(t, stored)}
		start := time.Now()
		r.Update(ctx, resource.UpdateRequest{Plan: testBillingAzurePlan(t, plan), State: testBillingAzureState(t, stored)}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("diagnostics: %v", resp.Diagnostics)
		}
		if elapsed := time.Since(start); elapsed != problemRetryInterval {
			t.Errorf("elapsed = %v, want %v", elapsed, problemRetryInterval)
		}
		requests := rec.all()
		if len(requests) != 2 {
			t.Fatalf("requests = %d, want 2", len(requests))
		}
		if requests[0].header.Get("Idempotency-Key") == requests[1].header.Get("Idempotency-Key") {
			t.Error("Idempotency-Key reused")
		}
		for _, req := range requests {
			if got := req.header.Get("If-Match"); got != `"a"` {
				t.Errorf("If-Match = %q, want the stored etag", got)
			}
		}
	})
}

// TestBillingV2AzureSubscriptionUpdate_PropagationOutlastsTimeout: a PATCH
// still refused when the update timeout ends reports the refusal with the
// timeout hint and leaves state as it was.
func TestBillingV2AzureSubscriptionUpdate_PropagationOutlastsTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		rec := &testCCV2Server{}
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec.record(r)
			writeCCV2Response(w, http.StatusUnprocessableEntity, "application/problem+json",
				testBillingAzureProblem(422, problemCodeAzureSubscriptionNotDelegated, true))
		}))
		r := newTestBillingAzureResource(t, server)

		stored := testBillingAzureStoredModel(t, testBillingAzureDefaultJSON(`"a"`))
		plan := testBillingAzureUpdatePlan(stored, func(m *billingV2AzureSubscriptionResourceModel) {
			m.StorageAccount = types.StringValue("examplecustomer2")
			// 100 s is not a multiple of the retry interval, so the deadline
			// and a retry never come due at the same instant: attempts at 0,
			// 15, ... 90 s.
			m.Timeouts = testBillingAzureTimeouts("", "100s")
		})
		resp := &resource.UpdateResponse{State: testBillingAzureState(t, stored)}
		start := time.Now()
		r.Update(ctx, resource.UpdateRequest{Plan: testBillingAzurePlan(t, plan), State: testBillingAzureState(t, stored)}, resp)

		if elapsed := time.Since(start); elapsed != 100*time.Second {
			t.Errorf("elapsed = %v, want 100s", elapsed)
		}
		if got := len(rec.all()); got != 7 {
			t.Errorf("requests = %d, want 7", got)
		}
		if got := summaries(resp.Diagnostics); strings.Join(got, "|") != "Error: Error Updating Azure Billing Subscription" {
			t.Fatalf("diagnostics = %v", resp.Diagnostics)
		}
		detail := resp.Diagnostics[0].Detail()
		for _, w := range []string{"context deadline exceeded", problemCodeAzureSubscriptionNotDelegated, "retried until the timeout"} {
			if !strings.Contains(detail, w) {
				t.Errorf("detail does not contain %q:\n%s", w, detail)
			}
		}
		if got, want := testBillingAzureStateJSON(t, resp.State), testBillingAzureJSONOf(t, stored); got != want {
			t.Errorf("state changed after a failed update:\n%s\nwant\n%s", got, want)
		}
	})
}

func TestBillingV2AzureSubscriptionDelete(t *testing.T) {
	tests := []struct {
		name string
		// statuses answers the DELETE requests in order.
		statuses []int
		// noStoredEtag leaves the etag out of the stored state; getStatus
		// answers the GET that fetches the current one (200 when zero).
		noStoredEtag bool
		getStatus    int
		wantIfMatch  []string
		wantSummary  []string
	}{
		{"deleted", []int{http.StatusNoContent}, false, 0, []string{`"a"`}, nil},
		{"already gone", []int{http.StatusNotFound}, false, 0, []string{`"a"`}, nil},
		{"stale etag, retried once with the current one", []int{http.StatusPreconditionFailed, http.StatusNoContent}, false, 0,
			[]string{`"a"`, `"b"`}, nil},
		{"stale etag twice", []int{http.StatusPreconditionFailed, http.StatusPreconditionFailed}, false, 0,
			[]string{`"a"`, `"b"`}, []string{"Error: Error Deleting Azure Billing Subscription"}},
		{"stale etag, gone at the refetch", []int{http.StatusPreconditionFailed}, false, http.StatusNotFound, []string{`"a"`}, nil},
		{"no stored etag", []int{http.StatusNoContent}, true, 0, []string{`"b"`}, nil},
		{"refused", []int{http.StatusForbidden}, false, 0, []string{`"a"`}, []string{"Error: Error Deleting Azure Billing Subscription"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			rec := &testCCV2Server{}
			var deletes int
			var mu sync.Mutex
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				req := rec.record(r)
				if req.method == http.MethodGet {
					if tt.getStatus == http.StatusNotFound {
						writeCCV2Response(w, http.StatusNotFound, "application/problem+json", `{"title": "x", "status": 404, "code": "not_found", "retryable": false}`)
						return
					}
					writeCCV2Response(w, http.StatusOK, "application/json", testBillingAzureDefaultJSON(`"b"`))
					return
				}
				mu.Lock()
				n := deletes
				deletes++
				mu.Unlock()
				if n >= len(tt.statuses) {
					t.Errorf("unexpected DELETE %d", n+1)
					writeCCV2Response(w, http.StatusBadRequest, "application/problem+json", `{"title": "x", "status": 400, "code": "x", "retryable": false}`)
					return
				}
				if tt.statuses[n] == http.StatusNoContent {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				writeCCV2Response(w, tt.statuses[n], "application/problem+json",
					fmt.Sprintf(`{"title": "x", "status": %d, "code": "x", "retryable": false}`, tt.statuses[n]))
			}))
			r := newTestBillingAzureResource(t, server)

			stored := testBillingAzureStoredModel(t, testBillingAzureDefaultJSON(`"a"`))
			if tt.noStoredEtag {
				stored.Etag = types.StringNull()
			}
			resp := &resource.DeleteResponse{}
			r.Delete(ctx, resource.DeleteRequest{State: testBillingAzureState(t, stored)}, resp)

			if got := summaries(resp.Diagnostics); strings.Join(got, "|") != strings.Join(tt.wantSummary, "|") {
				t.Fatalf("diagnostics = %v, want %v", resp.Diagnostics, tt.wantSummary)
			}
			var ifMatch []string
			keys := map[string]bool{}
			for _, req := range rec.all() {
				if req.method != http.MethodDelete {
					continue
				}
				ifMatch = append(ifMatch, req.header.Get("If-Match"))
				key := req.header.Get("Idempotency-Key")
				if key == "" || keys[key] {
					t.Errorf("Idempotency-Key %q is empty or reused", key)
				}
				keys[key] = true
			}
			if strings.Join(ifMatch, ",") != strings.Join(tt.wantIfMatch, ",") {
				t.Errorf("If-Match = %v, want %v", ifMatch, tt.wantIfMatch)
			}
		})
	}
}

func TestBillingV2AzureSubscriptionModifyPlan(t *testing.T) {
	tests := []struct {
		name        string
		create      bool
		destroy     bool
		change      func(m *billingV2AzureSubscriptionResourceModel)
		wantUnknown bool
	}{
		{name: "prefix change", change: func(m *billingV2AzureSubscriptionResourceModel) {
			m.DirectoryPrefix = types.StringValue("exportfiles2")
		}, wantUnknown: true},
		{name: "case only", change: func(m *billingV2AzureSubscriptionResourceModel) {
			m.SubscriptionId = types.StringValue(testBillingAzureSubscriptionID)
		}, wantUnknown: true},
		{name: "timeouts only", change: func(m *billingV2AzureSubscriptionResourceModel) {
			m.Timeouts = testBillingAzureTimeouts("", "30m")
		}, wantUnknown: true},
		{name: "no change", change: func(*billingV2AzureSubscriptionResourceModel) {}},
		{name: "create", create: true},
		{name: "destroy", destroy: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			r := &billingV2AzureSubscriptionResource{}
			stored := testBillingAzureStoredModel(t, testBillingAzureDefaultJSON(`"a"`))
			if tt.destroy {
				null := testBillingAzureEmptyState(t)
				req := resource.ModifyPlanRequest{
					Config: tfsdk.Config(null),
					Plan:   tfsdk.Plan(null),
					State:  testBillingAzureState(t, stored),
				}
				resp := &resource.ModifyPlanResponse{Plan: req.Plan}
				r.ModifyPlan(ctx, req, resp)
				if resp.Diagnostics.HasError() || !resp.Plan.Raw.IsNull() {
					t.Fatalf("destroy: diagnostics %v, plan null %v", resp.Diagnostics, resp.Plan.Raw.IsNull())
				}
				return
			}
			// The configuration holds only what it sets: the Computed-only
			// attributes and the omitted defaults are null there.
			config := testBillingAzureConfig()
			planned := stored
			state := testBillingAzureState(t, stored)
			if tt.create {
				planned = testBillingAzureCreatePlan()
				state = testBillingAzureEmptyState(t)
			} else {
				tt.change(&config)
				tt.change(&planned)
			}
			req := resource.ModifyPlanRequest{
				Config: tfsdk.Config(testBillingAzurePlan(t, config)),
				Plan:   testBillingAzurePlan(t, planned),
				State:  state,
			}
			resp := &resource.ModifyPlanResponse{Plan: req.Plan}
			r.ModifyPlan(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}

			var got billingV2AzureSubscriptionResourceModel
			if diags := resp.Plan.Get(ctx, &got); diags.HasError() {
				t.Fatalf("plan: %v", diags)
			}
			want := planned
			if tt.wantUnknown {
				want = testBillingAzureUpdatePlan(planned, func(*billingV2AzureSubscriptionResourceModel) {})
			}
			if got, want := testBillingAzureJSONOf(t, got), testBillingAzureJSONOf(t, want); got != want {
				t.Errorf("plan =\n%s\nwant\n%s", got, want)
			}
		})
	}
}
