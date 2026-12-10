package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_azure_management_group"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	testCCV2AzureTenantID = "11111111-1111-4111-8111-11111111abcd"
	testCCV2AzureGroupID  = "example-platform"
	testCCV2AzureID       = "microsoft-azure-" + testCCV2AzureTenantID
	testCCV2AzurePath     = "/onboarding/v2/cloud-connect/azure/management-groups"
)

func testCloudconnectV2AzureSchema(t *testing.T) schema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	(&cloudconnectV2AzureManagementGroupResource{}).Schema(t.Context(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", resp.Diagnostics)
	}
	return resp.Schema
}

// testCloudconnectV2AzureModel returns a model with the Required attributes
// set (feature_ids = ["advisor"]) and every other attribute null.
func testCloudconnectV2AzureModel(ctx context.Context) cloudconnectV2AzureManagementGroupResourceModel {
	var m cloudconnectV2AzureManagementGroupResourceModel
	m.TenantId = types.StringValue(testCCV2AzureTenantID)
	m.ManagementGroupId = types.StringValue(testCCV2AzureGroupID)
	m.FeatureIds = testCCV2AzureFeatureIDs("advisor")
	m.BaselineChecks = resource_cloudconnect_v2_azure_management_group.NewBaselineChecksValueNull()
	m.FeatureVerification = resource_cloudconnect_v2_azure_management_group.NewFeatureVerificationValueNull()
	m.Registration = resource_cloudconnect_v2_azure_management_group.NewRegistrationValueNull()
	m.FollowUps = types.ListNull(testCCV2AzureFollowUpType(ctx))
	for _, s := range []*types.String{&m.BindingId, &m.CatalogVersion, &m.ClientUserAgent, &m.Etag, &m.Id, &m.RegisteredVia, &m.Revision} {
		*s = types.StringNull()
	}
	m.Timeouts = timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{
		"create": types.StringType, "read": types.StringType, "update": types.StringType, "delete": types.StringType,
	})}
	return m
}

func testCCV2AzureFeatureIDs(ids ...string) types.Set {
	values := make([]attr.Value, 0, len(ids))
	for _, id := range ids {
		values = append(values, types.StringValue(id))
	}
	return types.SetValueMust(types.StringType, values)
}

func testCCV2AzureFollowUpType(ctx context.Context) resource_cloudconnect_v2_azure_management_group.FollowUpsType {
	return resource_cloudconnect_v2_azure_management_group.FollowUpsType{
		AttrTypes: resource_cloudconnect_v2_azure_management_group.FollowUpsValue{}.AttributeTypes(ctx),
	}
}

// testCloudconnectV2AzureCreatePlan is the plan of a create: every attribute
// the configuration does not set, and that no plan modifier sets, is unknown.
func testCloudconnectV2AzureCreatePlan(ctx context.Context) cloudconnectV2AzureManagementGroupResourceModel {
	m := testCloudconnectV2AzureModel(ctx)
	m.BaselineChecks = resource_cloudconnect_v2_azure_management_group.NewBaselineChecksValueUnknown()
	m.FeatureVerification = resource_cloudconnect_v2_azure_management_group.NewFeatureVerificationValueUnknown()
	m.Registration = resource_cloudconnect_v2_azure_management_group.NewRegistrationValueUnknown()
	m.FollowUps = types.ListUnknown(testCCV2AzureFollowUpType(ctx))
	for _, s := range []*types.String{&m.BindingId, &m.CatalogVersion, &m.ClientUserAgent, &m.Etag, &m.Id, &m.RegisteredVia, &m.Revision} {
		*s = types.StringUnknown()
	}
	return m
}

// testCCV2AzureJSON is an API response for the connection. The API returns
// the ids in lower case.
func testCCV2AzureJSON(etag, featureIDs, followUps string) string {
	return `{
  "id": "` + testCCV2AzureID + `", "etag": ` + jsonString(etag) + `, "revision": "1",
  "tenantId": "` + testCCV2AzureTenantID + `", "managementGroupId": "` + testCCV2AzureGroupID + `",
  "bindingId": "binding_azure_management_group_0123", "featureIds": ` + featureIDs + `,
  "catalogVersion": "sha256-abc", "registeredVia": "api", "clientUserAgent": "test",
  "registration": {"status": "registered", "registrationTime": "2026-12-09T07:01:16.758382Z"},
  "baselineChecks": {"status": "passed", "checkTime": "2026-12-09T07:01:16Z"},
  "featureVerification": {"status": "not_checked", "observationTime": null, "checkedRevision": null, "catalogVersion": null,
    "checks": [{"bindingId": "b", "featureId": "advisor", "status": "not_checked", "observationTime": null}]},
  "followUps": ` + followUps + `
}`
}

func newTestCCV2AzureResource(t *testing.T, server *httptest.Server) *cloudconnectV2AzureManagementGroupResource {
	t.Helper()
	httpClient := server.Client() // starts the server and sets server.URL
	clients, err := newAPIClientsWithHTTPClient(server.URL, "token", "", "test", "dev", httpClient)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	return &cloudconnectV2AzureManagementGroupResource{client: clients.v2}
}

func testCCV2AzurePlan(t *testing.T, m cloudconnectV2AzureManagementGroupResourceModel) tfsdk.Plan {
	t.Helper()
	ctx := t.Context()
	s := testCloudconnectV2AzureSchema(t)
	p := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}
	if diags := p.Set(ctx, &m); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}
	return p
}

func testCCV2AzureState(t *testing.T, m cloudconnectV2AzureManagementGroupResourceModel) tfsdk.State {
	t.Helper()
	p := testCCV2AzurePlan(t, m)
	return tfsdk.State(p)
}

func testCCV2AzureConfig(t *testing.T, m cloudconnectV2AzureManagementGroupResourceModel) tfsdk.Config {
	t.Helper()
	p := testCCV2AzurePlan(t, m)
	return tfsdk.Config(p)
}

func testCCV2AzureEmptyState(t *testing.T) tfsdk.State {
	t.Helper()
	s := testCloudconnectV2AzureSchema(t)
	return tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(t.Context()), nil)}
}

// testCCV2AzureStoredModel is the state of a connection created with the ids
// spelled tenantID and groupID, mapped from the API response.
func testCCV2AzureStoredModel(t *testing.T, etag, featureIDs, tenantID, groupID string) cloudconnectV2AzureManagementGroupResourceModel {
	t.Helper()
	ctx := t.Context()
	var apiResp modelsv2.AzureCloudConnectManagementGroup
	if err := json.Unmarshal([]byte(testCCV2AzureJSON(etag, featureIDs, "[]")), &apiResp); err != nil {
		t.Fatal(err)
	}
	m := testCloudconnectV2AzureModel(ctx)
	m.TenantId = types.StringValue(tenantID)
	m.ManagementGroupId = types.StringValue(groupID)
	if diags := mapCloudconnectV2AzureManagementGroupToModel(ctx, &apiResp, &m); diags.HasError() {
		t.Fatalf("map: %v", diags)
	}
	return m
}

func TestCloudconnectV2AzureManagementGroupSchema(t *testing.T) {
	ctx := t.Context()
	s := testCloudconnectV2AzureSchema(t)

	descriptions := func(name string) []string {
		attr, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s is %T", name, s.Attributes[name])
		}
		var out []string
		for _, m := range attr.PlanModifiers {
			out = append(out, m.Description(ctx))
		}
		return out
	}
	caseOnly := requiresReplaceUnlessCaseOnly().Description(ctx)
	usfu := stringplanmodifier.UseStateForUnknown().Description(ctx)
	for name, want := range map[string][]string{
		"tenant_id":           {caseOnly},
		"management_group_id": {caseOnly},
		"id":                  {usfu},
		"binding_id":          {usfu},
		"registered_via":      {usfu},
		"etag":                nil,
		"revision":            nil,
		"client_user_agent":   nil,
		"catalog_version":     nil,
	} {
		if got := descriptions(name); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s plan modifiers = %q, want %q", name, got, want)
		}
	}

	for _, name := range []string{"registration", "baseline_checks", "feature_verification"} {
		if attr, ok := s.Attributes[name].(schema.SingleNestedAttribute); !ok || len(attr.PlanModifiers) != 0 {
			t.Errorf("%s plan modifiers = %v, want none (volatile)", name, attr.PlanModifiers)
		}
	}

	// catalog_version is read-only (CMP-57943).
	cv, ok := s.Attributes["catalog_version"].(schema.StringAttribute)
	if !ok || cv.Optional || cv.Required || !cv.Computed {
		t.Errorf("catalog_version: Optional=%v Required=%v Computed=%v, want Computed only", cv.Optional, cv.Required, cv.Computed)
	}
}

// TestRequiresReplaceUnlessCaseOnly: a create-only id replaces the resource
// when it names another object, and updates in place when only its case
// changes.
func TestRequiresReplaceUnlessCaseOnly(t *testing.T) {
	ctx := t.Context()
	m := requiresReplaceUnlessCaseOnly()
	schemaType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"id": tftypes.String}}
	raw := func(present bool) tftypes.Value {
		if !present {
			return tftypes.NewValue(schemaType, nil)
		}
		return tftypes.NewValue(schemaType, map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "x")})
	}

	tests := []struct {
		name         string
		hasState     bool // false: create
		hasPlan      bool // false: destroy
		state, plan  types.String
		wantReplaces bool
	}{
		{"create", false, true, types.StringNull(), types.StringValue("Contoso-Prod"), false},
		{"destroy", true, false, types.StringValue("contoso-prod"), types.StringNull(), false},
		{"unchanged", true, true, types.StringValue("contoso-prod"), types.StringValue("contoso-prod"), false},
		{"case only, upper", true, true, types.StringValue("contoso-prod"), types.StringValue("Contoso-Prod"), false},
		{"case only, lower", true, true, types.StringValue("Contoso-Prod"), types.StringValue("contoso-prod"), false},
		{"other id", true, true, types.StringValue("contoso-prod"), types.StringValue("contoso-dev"), true},
		{"other id differing in case too", true, true, types.StringValue("contoso-prod"), types.StringValue("Contoso-Dev"), true},
		{"unknown plan", true, true, types.StringValue("contoso-prod"), types.StringUnknown(), true},
		{"null stored value", true, true, types.StringNull(), types.StringValue("contoso-prod"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := planmodifier.StringRequest{
				State:       tfsdk.State{Raw: raw(tt.hasState)},
				Plan:        tfsdk.Plan{Raw: raw(tt.hasPlan)},
				Config:      tfsdk.Config{Raw: raw(tt.hasPlan)},
				StateValue:  tt.state,
				PlanValue:   tt.plan,
				ConfigValue: tt.plan,
			}
			resp := &planmodifier.StringResponse{PlanValue: tt.plan}
			m.PlanModifyString(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if resp.RequiresReplace != tt.wantReplaces {
				t.Errorf("RequiresReplace = %v, want %v", resp.RequiresReplace, tt.wantReplaces)
			}
			if !resp.PlanValue.Equal(tt.plan) {
				t.Errorf("PlanValue = %v, want it unchanged (%v)", resp.PlanValue, tt.plan)
			}
		})
	}
}

// TestMapCloudconnectV2AzureManagementGroupToModel_KeepsSpelling: the API
// returns the ids in lower case; Read keeps the spelling of state when it
// differs only in case, so a mixed-case configuration plans no change.
func TestMapCloudconnectV2AzureManagementGroupToModel_KeepsSpelling(t *testing.T) {
	ctx := t.Context()
	upperTenant := strings.ToUpper(testCCV2AzureTenantID)

	tests := []struct {
		name                     string
		priorTenant, priorGroup  types.String
		wantTenant, wantGroup    string
		apiTenantOverride, apiMG string
	}{
		{"mixed case kept", types.StringValue(upperTenant), types.StringValue("Example-Platform"), upperTenant, "Example-Platform", "", ""},
		{"lower case", types.StringValue(testCCV2AzureTenantID), types.StringValue(testCCV2AzureGroupID), testCCV2AzureTenantID, testCCV2AzureGroupID, "", ""},
		{"import: no prior value", types.StringNull(), types.StringNull(), testCCV2AzureTenantID, testCCV2AzureGroupID, "", ""},
		{"another value from the API wins", types.StringValue("Example-Platform"), types.StringValue("Example-Platform"),
			"22222222-2222-4222-8222-222222222222", "other-group", "22222222-2222-4222-8222-222222222222", "other-group"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := testCCV2AzureJSON(`"1.a"`, `["advisor"]`, "null")
			if tt.apiTenantOverride != "" {
				body = strings.ReplaceAll(body, `"tenantId": "`+testCCV2AzureTenantID+`"`, `"tenantId": "`+tt.apiTenantOverride+`"`)
				body = strings.ReplaceAll(body, `"managementGroupId": "`+testCCV2AzureGroupID+`"`, `"managementGroupId": "`+tt.apiMG+`"`)
			}
			var apiResp modelsv2.AzureCloudConnectManagementGroup
			if err := json.Unmarshal([]byte(body), &apiResp); err != nil {
				t.Fatal(err)
			}
			m := testCloudconnectV2AzureModel(ctx)
			m.TenantId = tt.priorTenant
			m.ManagementGroupId = tt.priorGroup
			if diags := mapCloudconnectV2AzureManagementGroupToModel(ctx, &apiResp, &m); diags.HasError() {
				t.Fatalf("map: %v", diags)
			}
			if !m.TenantId.Equal(types.StringValue(tt.wantTenant)) || !m.ManagementGroupId.Equal(types.StringValue(tt.wantGroup)) {
				t.Errorf("tenant_id = %v, management_group_id = %v, want %q, %q", m.TenantId, m.ManagementGroupId, tt.wantTenant, tt.wantGroup)
			}
			// followUps null → [] (a computed list is never null in state).
			if m.FollowUps.IsNull() || len(m.FollowUps.Elements()) != 0 {
				t.Errorf("follow_ups = %v, want []", m.FollowUps)
			}
			if got := m.CatalogVersion.ValueString(); got != "sha256-abc" {
				t.Errorf("catalog_version = %q", got)
			}
		})
	}
}

func TestCloudconnectV2AzureManagementGroupRequests(t *testing.T) {
	ctx := t.Context()
	plan := testCloudconnectV2AzureCreatePlan(ctx)
	plan.TenantId = types.StringValue(strings.ToUpper(testCCV2AzureTenantID))
	plan.ManagementGroupId = types.StringValue("Example-Platform")
	plan.FeatureIds = testCCV2AzureFeatureIDs("advisor", "composer")

	normalized := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var generic any
		_ = json.Unmarshal(b, &generic)
		out, _ := json.Marshal(generic)
		return string(out)
	}

	createReq, diags := plan.toCreateRequest(ctx)
	if diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	// The configured spelling is sent.
	wantCreate := `{"featureIds":["advisor","composer"],"managementGroupId":"Example-Platform","tenantId":"` +
		strings.ToUpper(testCCV2AzureTenantID) + `"}`
	if got := normalized(createReq); got != wantCreate {
		t.Errorf("create body = %s, want %s", got, wantCreate)
	}

	updateReq, diags := plan.toUpdateRequest(ctx)
	if diags.HasError() {
		t.Fatalf("update: %v", diags)
	}
	if got, want := normalized(updateReq), `{"featureIds":["advisor","composer"]}`; got != want {
		t.Errorf("update body = %s, want %s", got, want)
	}
}

// TestCloudconnectV2AzureManagementGroupCreate covers the create: the planned
// spelling of the ids is kept in state, and a failed follow-up step saves the
// connection with a warning.
func TestCloudconnectV2AzureManagementGroupCreate(t *testing.T) {
	ctx := t.Context()
	followUps := `[{"bindingId": "b", "featureId": "advisor", "kind": "enable_feature_consumers", "status": "failed",
	  "lastError": {"code": "access_denied", "message": "denied"}}]`
	rec := &testCCV2Server{}
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		writeCCV2Response(w, http.StatusCreated, "application/json", testCCV2AzureJSON(`"1.a"`, `["advisor"]`, followUps))
	}))
	r := newTestCCV2AzureResource(t, server)

	plan := testCloudconnectV2AzureCreatePlan(ctx)
	plan.TenantId = types.StringValue(strings.ToUpper(testCCV2AzureTenantID))
	plan.ManagementGroupId = types.StringValue("Example-Platform")
	resp := &resource.CreateResponse{State: testCCV2AzureEmptyState(t)}
	r.Create(ctx, resource.CreateRequest{Plan: testCCV2AzurePlan(t, plan)}, resp)

	if got := summaries(resp.Diagnostics); len(got) != 1 || got[0] != "Warning: Cloud Connect Follow-Up Step Failed" {
		t.Fatalf("diagnostics = %v, want one follow-up warning", got)
	}
	var state cloudconnectV2AzureManagementGroupResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if state.Id.ValueString() != testCCV2AzureID || state.Etag.ValueString() != `"1.a"` {
		t.Errorf("state id = %v, etag = %v", state.Id, state.Etag)
	}
	if state.TenantId.ValueString() != strings.ToUpper(testCCV2AzureTenantID) || state.ManagementGroupId.ValueString() != "Example-Platform" {
		t.Errorf("state ids = %v, %v, want the planned spelling", state.TenantId, state.ManagementGroupId)
	}
	requests := rec.all()
	if len(requests) != 1 || requests[0].method != http.MethodPost || requests[0].path != testCCV2AzurePath ||
		requests[0].header.Get("Idempotency-Key") == "" {
		t.Errorf("requests = %+v", requests)
	}
}

// TestCloudconnectV2AzureManagementGroupCreate_Retries: a retryable gate
// refusal and a busy connection are retried with a new Idempotency-Key; the
// gate refusal for a role assignment without the customer binding says
// "retryable": false and is not.
func TestCloudconnectV2AzureManagementGroupCreate_Retries(t *testing.T) {
	bindingRequired := `{"title": "The live registration gate did not pass", "status": 422,
	  "code": "onboarding.registration_gate_failed", "retryable": false,
	  "details": [{"featureId": "advisor", "issue": "azure_customer_binding_required"}]}`
	tests := []struct {
		name         string
		status       int
		body         string
		wantRequests int
		wantElapsed  time.Duration
		wantError    bool
	}{
		{"gate, retryable", http.StatusUnprocessableEntity,
			testCCV2Problem(http.StatusUnprocessableEntity, problemCodeRegistrationGateFailed, true), 2, problemRetryInterval, false},
		{"gate, customer binding missing", http.StatusUnprocessableEntity, bindingRequired, 1, 0, true},
		{"connection busy", http.StatusConflict,
			testCCV2Problem(http.StatusConflict, problemCodeConnectionBusy, true), 2, problemRetryInterval, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				rec := &testCCV2Server{}
				server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					rec.record(r)
					if len(rec.all()) == 1 {
						writeCCV2Response(w, tt.status, "application/problem+json", tt.body)
						return
					}
					writeCCV2Response(w, http.StatusCreated, "application/json", testCCV2AzureJSON(`"1.a"`, `["advisor"]`, "[]"))
				}))
				r := newTestCCV2AzureResource(t, server)

				resp := &resource.CreateResponse{State: testCCV2AzureEmptyState(t)}
				start := time.Now()
				r.Create(ctx, resource.CreateRequest{Plan: testCCV2AzurePlan(t, testCloudconnectV2AzureCreatePlan(ctx))}, resp)
				elapsed := time.Since(start)

				if resp.Diagnostics.HasError() != tt.wantError {
					t.Fatalf("diagnostics = %v, want error %v", resp.Diagnostics, tt.wantError)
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
				if tt.wantError {
					if detail := resp.Diagnostics[0].Detail(); !strings.Contains(detail, "azure_customer_binding_required") {
						t.Errorf("detail = %q, want the gate's issue", detail)
					}
				}
			})
		})
	}
}

// TestCloudconnectV2AzureManagementGroupCreate_ConnectionExistsHint: a tenant
// has one connection, across DoiT customers. The hint names the connection of
// this customer when the list finds it, and says that another customer holds
// the tenant when it does not.
func TestCloudconnectV2AzureManagementGroupCreate_ConnectionExistsHint(t *testing.T) {
	sameGroup := testCCV2AzureJSON(`"3.a"`, `["advisor"]`, "[]")
	otherGroup := strings.ReplaceAll(sameGroup, `"managementGroupId": "`+testCCV2AzureGroupID+`"`, `"managementGroupId": "other-group"`)
	otherTenant := strings.ReplaceAll(sameGroup, `"tenantId": "`+testCCV2AzureTenantID+`"`, `"tenantId": "22222222-2222-4222-8222-222222222222"`)

	tests := []struct {
		name       string
		items      string
		wantDetail string
	}{
		{"same management group", sameGroup,
			"The management group is connected already. Import the existing connection instead of creating a new one:\n\n" +
				"  terraform import <resource address> " + testCCV2AzureID},
		{"other management group", otherGroup,
			`The tenant is connected through management group "other-group" already, and a tenant can have one connection. ` +
				"Import that connection and change its management_group_id, or delete it first:\n\n" +
				"  terraform import <resource address> " + testCCV2AzureID},
		{"another DoiT customer", "",
			"Your DoiT customer has no connection for this tenant, so another DoiT customer has connected it: " +
				"an Azure tenant can be connected to one DoiT customer only."},
		{"list returns another tenant only", otherTenant,
			"Your DoiT customer has no connection for this tenant, so another DoiT customer has connected it: " +
				"an Azure tenant can be connected to one DoiT customer only."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			rec := &testCCV2Server{}
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				req := rec.record(r)
				if req.method == http.MethodPost {
					writeCCV2Response(w, http.StatusConflict, "application/problem+json", `{"title": "Connection exists",
					  "detail": "The Azure tenant is already linked to another customer; contact DoiT support to reconcile ownership.",
					  "status": 409, "code": "onboarding.connection_exists", "retryable": false, "details": [{"issue": "connection_exists"}]}`)
					return
				}
				writeCCV2Response(w, http.StatusOK, "application/json", `{"items": [`+tt.items+`], "rowCount": 1}`)
			}))
			r := newTestCCV2AzureResource(t, server)

			plan := testCloudconnectV2AzureCreatePlan(ctx)
			plan.TenantId = types.StringValue(strings.ToUpper(testCCV2AzureTenantID))
			resp := &resource.CreateResponse{State: testCCV2AzureEmptyState(t)}
			r.Create(ctx, resource.CreateRequest{Plan: testCCV2AzurePlan(t, plan)}, resp)

			if got := summaries(resp.Diagnostics); len(got) != 1 || got[0] != "Error: Error Creating Cloud Connect Azure Management Group" {
				t.Fatalf("diagnostics = %v", got)
			}
			if detail := resp.Diagnostics[0].Detail(); !strings.HasSuffix(detail, "\n\n"+tt.wantDetail) {
				t.Errorf("detail = %q, want it to end with %q", detail, tt.wantDetail)
			}
			requests := rec.all()
			// The list filter uses the lower-case tenant id, as the API stores it.
			if len(requests) != 2 || requests[1].method != http.MethodGet ||
				requests[1].query != "filter=tenantId%3A"+testCCV2AzureTenantID {
				t.Errorf("requests = %+v, want the create and a list filtered by tenant id", requests)
			}
		})
	}
}

// TestCloudconnectV2AzureManagementGroupUpdate covers the PATCH (If-Match from
// state, merge-patch body, a stale ETag reported without a retry) and an
// update that changes only the case of the ids, which writes nothing.
func TestCloudconnectV2AzureManagementGroupUpdate(t *testing.T) {
	tests := []struct {
		name       string
		featureIDs types.Set
		// planGroup is the planned management_group_id; the stored one is
		// testCCV2AzureGroupID.
		planGroup   string
		status      int
		wantMethod  string
		wantSummary []string
	}{
		{"feature change", testCCV2AzureFeatureIDs("advisor", "composer"), testCCV2AzureGroupID, http.StatusOK, http.MethodPatch, nil},
		{"feature and case change", testCCV2AzureFeatureIDs("advisor", "composer"), "Example-Platform", http.StatusOK, http.MethodPatch, nil},
		{"case only: no write", testCCV2AzureFeatureIDs("advisor"), "Example-Platform", http.StatusOK, http.MethodGet, nil},
		{"stale etag", testCCV2AzureFeatureIDs("advisor", "composer"), testCCV2AzureGroupID, http.StatusPreconditionFailed, http.MethodPatch,
			[]string{"Error: Cloud Connect Azure Management Group Changed Outside Terraform"}},
		{"deleted outside terraform", testCCV2AzureFeatureIDs("advisor", "composer"), testCCV2AzureGroupID, http.StatusNotFound, http.MethodPatch,
			[]string{"Error: Cloud Connect Azure Management Group Not Found"}},
		{"case only, deleted outside terraform", testCCV2AzureFeatureIDs("advisor"), "Example-Platform", http.StatusNotFound, http.MethodGet,
			[]string{"Error: Cloud Connect Azure Management Group Not Found"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			rec := &testCCV2Server{}
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				req := rec.record(r)
				if tt.status != http.StatusOK {
					writeCCV2Response(w, tt.status, "application/problem+json", `{"title": "x", "status": 412, "code": "precondition_failed", "retryable": false}`)
					return
				}
				if req.method == http.MethodGet {
					writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AzureJSON(`"1.a"`, `["advisor"]`, "[]"))
					return
				}
				writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AzureJSON(`"2.a"`, `["advisor","composer"]`, "[]"))
			}))
			r := newTestCCV2AzureResource(t, server)

			stored := testCCV2AzureStoredModel(t, `"1.a"`, `["advisor"]`, testCCV2AzureTenantID, testCCV2AzureGroupID)
			plan := stored
			plan.FeatureIds = tt.featureIDs
			plan.ManagementGroupId = types.StringValue(tt.planGroup)
			// ModifyPlan marks the volatile attributes unknown on an update.
			plan.Etag = types.StringUnknown()
			plan.Revision = types.StringUnknown()
			plan.FollowUps = types.ListUnknown(testCCV2AzureFollowUpType(ctx))
			config := testCloudconnectV2AzureModel(ctx)
			config.FeatureIds = plan.FeatureIds
			config.ManagementGroupId = plan.ManagementGroupId

			resp := &resource.UpdateResponse{State: testCCV2AzureState(t, stored)}
			r.Update(ctx, resource.UpdateRequest{
				Config: testCCV2AzureConfig(t, config),
				Plan:   testCCV2AzurePlan(t, plan),
				State:  testCCV2AzureState(t, stored),
			}, resp)

			if got := summaries(resp.Diagnostics); strings.Join(got, "|") != strings.Join(tt.wantSummary, "|") {
				t.Fatalf("diagnostics = %v, want %v", got, tt.wantSummary)
			}
			requests := rec.all()
			if len(requests) != 1 {
				t.Fatalf("requests = %d, want 1 (no retry)", len(requests))
			}
			req := requests[0]
			if req.method != tt.wantMethod || req.path != testCCV2AzurePath+"/"+testCCV2AzureID {
				t.Errorf("request = %s %s, want %s", req.method, req.path, tt.wantMethod)
			}
			if req.method == http.MethodPatch {
				if got := req.header.Get("If-Match"); got != `"1.a"` {
					t.Errorf("If-Match = %q, want the stored etag", got)
				}
				if got := req.header.Get("Content-Type"); got != "application/merge-patch+json" {
					t.Errorf("Content-Type = %q", got)
				}
				if req.header.Get("Idempotency-Key") == "" {
					t.Error("no Idempotency-Key")
				}
				if want := `{"featureIds":["advisor","composer"]}`; req.body != want {
					t.Errorf("body = %s, want %s", req.body, want)
				}
			}
			if tt.wantSummary != nil {
				return
			}
			var state cloudconnectV2AzureManagementGroupResourceModel
			resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
			wantEtag := `"2.a"`
			if tt.wantMethod == http.MethodGet {
				wantEtag = `"1.a"`
			}
			if state.Etag.ValueString() != wantEtag || state.Revision.IsUnknown() || state.FollowUps.IsUnknown() {
				t.Errorf("state etag = %v (want %s), revision = %v, follow_ups = %v", state.Etag, wantEtag, state.Revision, state.FollowUps)
			}
			if state.ManagementGroupId.ValueString() != tt.planGroup {
				t.Errorf("state management_group_id = %v, want the planned spelling %q", state.ManagementGroupId, tt.planGroup)
			}
		})
	}
}

func TestCloudconnectV2AzureManagementGroupDelete(t *testing.T) {
	tests := []struct {
		name string
		// statuses answers the DELETE requests in order.
		statuses []int
		// noStoredEtag leaves the etag out of the stored state; getStatus
		// answers the GET that fetches the current one (200 when zero).
		noStoredEtag bool
		getStatus    int
		// emptyFetchedEtag makes the GET return an empty etag.
		emptyFetchedEtag bool
		wantIfMatch      []string
		wantSummary      []string
	}{
		{"deleted", []int{http.StatusNoContent}, false, 0, false, []string{`"1.a"`}, nil},
		{"already gone", []int{http.StatusNotFound}, false, 0, false, []string{`"1.a"`}, nil},
		{"stale etag, retried once with the current one", []int{http.StatusPreconditionFailed, http.StatusNoContent}, false, 0, false,
			[]string{`"1.a"`, `"5.a"`}, nil},
		{"refused", []int{http.StatusForbidden}, false, 0, false, []string{`"1.a"`}, []string{"Error: Error Deleting Cloud Connect Azure Management Group"}},
		// The retry happens once: a second stale etag is an error.
		{"stale etag twice", []int{http.StatusPreconditionFailed, http.StatusPreconditionFailed}, false, 0, false,
			[]string{`"1.a"`, `"5.a"`}, []string{"Error: Error Deleting Cloud Connect Azure Management Group"}},
		// The connection was deleted between the 412 and the refetch.
		{"stale etag, gone at the refetch", []int{http.StatusPreconditionFailed}, false, http.StatusNotFound, false,
			[]string{`"1.a"`}, nil},
		// No stored etag: the current one is fetched first.
		{"no stored etag", []int{http.StatusNoContent}, true, 0, false, []string{`"5.a"`}, nil},
		{"no stored etag, gone", nil, true, http.StatusNotFound, false, nil, nil},
		// An empty etag is not sent as If-Match.
		{"no stored etag, empty fetched etag", nil, true, 0, true, nil, []string{"Error: Error Deleting Cloud Connect Azure Management Group"}},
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
					etag := `"5.a"`
					if tt.emptyFetchedEtag {
						etag = ""
					}
					writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AzureJSON(etag, `["advisor"]`, "[]"))
					return
				}
				mu.Lock()
				n := deletes
				deletes++
				mu.Unlock()
				if n >= len(tt.statuses) {
					t.Errorf("unexpected DELETE %d (If-Match %q); the test expects %d", n+1, req.header.Get("If-Match"), len(tt.statuses))
					writeCCV2Response(w, http.StatusBadRequest, "application/problem+json", `{"title": "x", "status": 400, "code": "x", "retryable": false}`)
					return
				}
				status := tt.statuses[n]
				if status == http.StatusNoContent {
					w.WriteHeader(status)
					return
				}
				writeCCV2Response(w, status, "application/problem+json", `{"title": "x", "status": 400, "code": "x", "retryable": false}`)
			}))
			r := newTestCCV2AzureResource(t, server)

			resp := &resource.DeleteResponse{}
			stored := testCCV2AzureStoredModel(t, `"1.a"`, `["advisor"]`, testCCV2AzureTenantID, testCCV2AzureGroupID)
			if tt.noStoredEtag {
				stored.Etag = types.StringNull()
			}
			r.Delete(ctx, resource.DeleteRequest{State: testCCV2AzureState(t, stored)}, resp)

			if got := summaries(resp.Diagnostics); strings.Join(got, "|") != strings.Join(tt.wantSummary, "|") {
				t.Fatalf("diagnostics = %v, want %v", got, tt.wantSummary)
			}
			var ifMatch []string
			keys := map[string]bool{}
			for _, req := range rec.all() {
				if req.method != http.MethodDelete {
					continue
				}
				ifMatch = append(ifMatch, req.header.Get("If-Match"))
				if req.query != "cleanupScope=doit_only" {
					t.Errorf("query = %q, want cleanupScope=doit_only", req.query)
				}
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

func TestCloudconnectV2AzureManagementGroupRead(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		wantRemoved bool
	}{
		{"found", http.StatusOK, false},
		{"not found removes the resource", http.StatusNotFound, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.status == http.StatusNotFound {
					writeCCV2Response(w, http.StatusNotFound, "application/problem+json", `{"title": "not found", "status": 404, "code": "not_found"}`)
					return
				}
				writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AzureJSON(`"1.a"`, `["advisor"]`, "[]"))
			}))
			r := newTestCCV2AzureResource(t, server)

			// Stored with the configured, mixed-case spelling.
			stored := testCCV2AzureState(t, testCCV2AzureStoredModel(t, `"1.a"`, `["advisor"]`,
				strings.ToUpper(testCCV2AzureTenantID), "Example-Platform"))
			resp := &resource.ReadResponse{State: stored}
			r.Read(ctx, resource.ReadRequest{State: stored}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if resp.State.Raw.IsNull() != tt.wantRemoved {
				t.Fatalf("removed = %v, want %v", resp.State.Raw.IsNull(), tt.wantRemoved)
			}
			if tt.wantRemoved {
				return
			}
			if !resp.State.Raw.Equal(stored.Raw) {
				t.Errorf("state changed on a refresh that returns the same connection in lower case")
			}
		})
	}
}

// TestCloudconnectV2AzureManagementGroupUpdate_NoWriteExternalChange: an update
// that writes nothing (a change in case only) reads the connection. When the
// connection changed since the last refresh, its etag differs from the stored
// one. The update must report that, as a PATCH does with a 412, instead of
// saving the planned feature_ids next to the new etag.
func TestCloudconnectV2AzureManagementGroupUpdate_NoWriteExternalChange(t *testing.T) {
	ctx := t.Context()
	rec := &testCCV2Server{}
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		// Someone added composer after the last refresh.
		writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AzureJSON(`"2.a"`, `["advisor","composer"]`, "[]"))
	}))
	r := newTestCCV2AzureResource(t, server)

	stored := testCCV2AzureStoredModel(t, `"1.a"`, `["advisor"]`, testCCV2AzureTenantID, testCCV2AzureGroupID)
	plan := stored
	plan.ManagementGroupId = types.StringValue("Example-Platform") // case only
	plan.Etag = types.StringUnknown()
	plan.Revision = types.StringUnknown()
	plan.FollowUps = types.ListUnknown(testCCV2AzureFollowUpType(ctx))

	resp := &resource.UpdateResponse{State: testCCV2AzureState(t, stored)}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  testCCV2AzurePlan(t, plan),
		State: testCCV2AzureState(t, stored),
	}, resp)

	if got := strings.Join(summaries(resp.Diagnostics), "|"); got != "Error: Cloud Connect Azure Management Group Changed Outside Terraform" {
		t.Errorf("diagnostics = %q, want the changed-outside-Terraform error", got)
	}
	if requests := rec.all(); len(requests) != 1 || requests[0].method != http.MethodGet {
		t.Errorf("requests = %+v, want one GET and no PATCH", requests)
	}
}

// TestCloudconnectV2AzureManagementGroupUpdate_TimeoutsOnly: an update whose
// only change is the timeouts block writes nothing, keeps the identity and the
// features, and saves a state that a following read leaves unchanged (so the
// next plan is empty).
func TestCloudconnectV2AzureManagementGroupUpdate_TimeoutsOnly(t *testing.T) {
	ctx := t.Context()
	rec := &testCCV2Server{}
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AzureJSON(`"1.a"`, `["advisor"]`, "[]"))
	}))
	r := newTestCCV2AzureResource(t, server)

	stored := testCCV2AzureStoredModel(t, `"1.a"`, `["advisor"]`, testCCV2AzureTenantID, testCCV2AzureGroupID)
	plan := stored
	plan.Timeouts = timeouts.Value{Object: types.ObjectValueMust(
		map[string]attr.Type{"create": types.StringType, "read": types.StringType, "update": types.StringType, "delete": types.StringType},
		map[string]attr.Value{
			"create": types.StringNull(), "read": types.StringNull(), "update": types.StringValue("30m"), "delete": types.StringNull(),
		})}
	// ModifyPlan marks the volatile attributes unknown on an update.
	plan.Etag = types.StringUnknown()
	plan.Revision = types.StringUnknown()
	plan.FollowUps = types.ListUnknown(testCCV2AzureFollowUpType(ctx))

	resp := &resource.UpdateResponse{State: testCCV2AzureState(t, stored)}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  testCCV2AzurePlan(t, plan),
		State: testCCV2AzureState(t, stored),
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("diagnostics = %v", summaries(resp.Diagnostics))
	}
	if requests := rec.all(); len(requests) != 1 || requests[0].method != http.MethodGet {
		t.Fatalf("requests = %+v, want one GET and no PATCH", requests)
	}

	var saved cloudconnectV2AzureManagementGroupResourceModel
	if diags := resp.State.Get(ctx, &saved); diags.HasError() {
		t.Fatalf("state: %v", diags)
	}
	if !saved.Timeouts.Equal(plan.Timeouts) {
		t.Errorf("state timeouts = %v, want the planned %v", saved.Timeouts, plan.Timeouts)
	}
	if saved.Id.ValueString() != testCCV2AzureID || !saved.FeatureIds.Equal(stored.FeatureIds) ||
		saved.Etag.ValueString() != `"1.a"` || saved.Revision.IsUnknown() || saved.FollowUps.IsUnknown() {
		t.Errorf("state id=%v feature_ids=%v etag=%v revision=%v follow_ups=%v, want the identity and features kept and the volatile values resolved",
			saved.Id, saved.FeatureIds, saved.Etag, saved.Revision, saved.FollowUps)
	}

	// The next read finds nothing to change: the plan after it is empty.
	readResp := &resource.ReadResponse{State: resp.State}
	r.Read(ctx, resource.ReadRequest{State: resp.State}, readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("read: %v", summaries(readResp.Diagnostics))
	}
	if !readResp.State.Raw.Equal(resp.State.Raw) {
		t.Errorf("a read after the update changed the state:\n%v\nwas\n%v", readResp.State.Raw, resp.State.Raw)
	}
}

// testCCV2AzureUpdateFeatures runs an update of the stored connection (etag
// 1.a, features storedFeatures) to the planned features and returns the
// response.
func testCCV2AzureUpdateFeatures(t *testing.T, r *cloudconnectV2AzureManagementGroupResource, storedFeatures string, planned ...string) *resource.UpdateResponse {
	t.Helper()
	ctx := t.Context()
	stored := testCCV2AzureStoredModel(t, `"1.a"`, storedFeatures, testCCV2AzureTenantID, testCCV2AzureGroupID)
	plan := stored
	plan.FeatureIds = testCCV2AzureFeatureIDs(planned...)
	plan.Etag = types.StringUnknown()
	plan.Revision = types.StringUnknown()
	plan.FollowUps = types.ListUnknown(testCCV2AzureFollowUpType(ctx))
	config := testCloudconnectV2AzureModel(ctx)
	config.FeatureIds = plan.FeatureIds
	resp := &resource.UpdateResponse{State: testCCV2AzureState(t, stored)}
	r.Update(ctx, resource.UpdateRequest{
		Config: testCCV2AzureConfig(t, config),
		Plan:   testCCV2AzurePlan(t, plan),
		State:  testCCV2AzureState(t, stored),
	}, resp)
	return resp
}

// TestCloudconnectV2AzureManagementGroupUpdate_Retries: a PATCH retries the
// refusals the API marks retryable (a role assignment that is not visible yet,
// a busy connection) with the stored If-Match and a new Idempotency-Key, and
// does not retry the others.
func TestCloudconnectV2AzureManagementGroupUpdate_Retries(t *testing.T) {
	bindingRequired := `{"title": "The live registration gate did not pass", "status": 422,
	  "code": "onboarding.registration_gate_failed", "retryable": false,
	  "details": [{"featureId": "composer", "issue": "azure_customer_binding_required"}]}`
	tests := []struct {
		name         string
		status       int
		body         string
		wantRequests int
		wantElapsed  time.Duration
		wantError    bool
	}{
		{"gate, retryable", http.StatusUnprocessableEntity,
			testCCV2Problem(http.StatusUnprocessableEntity, problemCodeRegistrationGateFailed, true), 2, problemRetryInterval, false},
		{"connection busy", http.StatusConflict,
			testCCV2Problem(http.StatusConflict, problemCodeConnectionBusy, true), 2, problemRetryInterval, false},
		{"gate, customer binding missing", http.StatusUnprocessableEntity, bindingRequired, 1, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				rec := &testCCV2Server{}
				server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					rec.record(r)
					if len(rec.all()) == 1 {
						writeCCV2Response(w, tt.status, "application/problem+json", tt.body)
						return
					}
					writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AzureJSON(`"2.a"`, `["advisor","composer"]`, "[]"))
				}))
				r := newTestCCV2AzureResource(t, server)

				start := time.Now()
				resp := testCCV2AzureUpdateFeatures(t, r, `["advisor"]`, "advisor", "composer")
				elapsed := time.Since(start)

				if resp.Diagnostics.HasError() != tt.wantError {
					t.Fatalf("diagnostics = %v, want error %v", resp.Diagnostics, tt.wantError)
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
					if req.method != http.MethodPatch {
						t.Errorf("method = %s, want PATCH", req.method)
					}
					if got := req.header.Get("If-Match"); got != `"1.a"` {
						t.Errorf("If-Match = %q, want the stored etag on every attempt", got)
					}
					key := req.header.Get("Idempotency-Key")
					if key == "" || keys[key] {
						t.Errorf("Idempotency-Key %q is empty or reused", key)
					}
					keys[key] = true
				}
			})
		})
	}
}

// TestCloudconnectV2AzureManagementGroupDelete_RetriesConnectionBusy: a DELETE
// of a busy connection is retried with the same If-Match and a new key.
func TestCloudconnectV2AzureManagementGroupDelete_RetriesConnectionBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		rec := &testCCV2Server{}
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec.record(r)
			if len(rec.all()) == 1 {
				writeCCV2Response(w, http.StatusConflict, "application/problem+json",
					testCCV2Problem(http.StatusConflict, problemCodeConnectionBusy, true))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}))
		r := newTestCCV2AzureResource(t, server)

		resp := &resource.DeleteResponse{}
		start := time.Now()
		r.Delete(ctx, resource.DeleteRequest{State: testCCV2AzureState(t,
			testCCV2AzureStoredModel(t, `"1.a"`, `["advisor"]`, testCCV2AzureTenantID, testCCV2AzureGroupID))}, resp)
		elapsed := time.Since(start)

		if resp.Diagnostics.HasError() {
			t.Fatalf("diagnostics: %v", resp.Diagnostics)
		}
		requests := rec.all()
		if len(requests) != 2 {
			t.Fatalf("requests = %d, want 2", len(requests))
		}
		if elapsed != problemRetryInterval {
			t.Errorf("elapsed = %v, want %v", elapsed, problemRetryInterval)
		}
		for _, req := range requests {
			if req.method != http.MethodDelete || req.header.Get("If-Match") != `"1.a"` {
				t.Errorf("request = %s If-Match %q, want DELETE with the stored etag", req.method, req.header.Get("If-Match"))
			}
		}
		if a, b := requests[0].header.Get("Idempotency-Key"), requests[1].header.Get("Idempotency-Key"); a == "" || a == b {
			t.Errorf("Idempotency-Keys %q, %q: want a new key per attempt", a, b)
		}
	})
}

// TestCloudconnectV2AzureManagementGroupUpdate_FollowUpWarnings: a failed
// follow-up step warns when it belongs to a feature of the plan or of the
// state (a deselected feature's cleanup), and not when it belongs to another
// feature. The connection is saved either way.
func TestCloudconnectV2AzureManagementGroupUpdate_FollowUpWarnings(t *testing.T) {
	failed := func(feature string) string {
		f := ""
		if feature != "" {
			f = `"featureId": "` + feature + `", `
		}
		return `[{"bindingId": "b", ` + f + `"kind": "role_check", "status": "failed",
		  "lastError": {"code": "access_denied", "message": "denied"}}]`
	}
	tests := []struct {
		name         string
		followUps    string
		wantWarnings int
	}{
		{"deselected feature", failed("composer"), 1},
		{"kept feature", failed("advisor"), 1},
		{"connection-level step", failed(""), 1},
		{"feature of neither", failed("attribute"), 0},
		{"succeeded", `[{"bindingId": "b", "featureId": "composer", "kind": "role_check", "status": "succeeded"}]`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeCCV2Response(w, http.StatusOK, "application/json", testCCV2AzureJSON(`"2.a"`, `["advisor"]`, tt.followUps))
			}))
			r := newTestCCV2AzureResource(t, server)

			// composer is deselected: it is in the state, not in the plan.
			resp := testCCV2AzureUpdateFeatures(t, r, `["advisor","composer"]`, "advisor")

			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics = %v", summaries(resp.Diagnostics))
			}
			if got := summaries(resp.Diagnostics); len(got) != tt.wantWarnings {
				t.Errorf("diagnostics = %v, want %d warning(s)", got, tt.wantWarnings)
			}
			var saved cloudconnectV2AzureManagementGroupResourceModel
			if diags := resp.State.Get(t.Context(), &saved); diags.HasError() || saved.Etag.ValueString() != `"2.a"` {
				t.Errorf("state etag = %v (%v), want the updated connection saved", saved.Etag, diags)
			}
		})
	}
}

// TestCloudconnectV2AzureManagementGroupCreate_ConnectionExistsHint_ListFails:
// when the lookup of the existing connection is refused, the error still says
// that the tenant has a connection and how to import it.
func TestCloudconnectV2AzureManagementGroupCreate_ConnectionExistsHint_ListFails(t *testing.T) {
	ctx := t.Context()
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writeCCV2Response(w, http.StatusConflict, "application/problem+json",
				testCCV2Problem(http.StatusConflict, problemCodeConnectionExists, false))
			return
		}
		writeCCV2Response(w, http.StatusForbidden, "application/problem+json", testCCV2Problem(http.StatusForbidden, "forbidden", false))
	}))
	r := newTestCCV2AzureResource(t, server)

	resp := &resource.CreateResponse{State: testCCV2AzureEmptyState(t)}
	r.Create(ctx, resource.CreateRequest{Plan: testCCV2AzurePlan(t, testCloudconnectV2AzureCreatePlan(ctx))}, resp)

	if got := summaries(resp.Diagnostics); len(got) != 1 || got[0] != "Error: Error Creating Cloud Connect Azure Management Group" {
		t.Fatalf("diagnostics = %v", got)
	}
	want := "\n\nThe tenant has a connection already. If it belongs to your DoiT customer, import it by its id instead of creating a new one."
	if detail := resp.Diagnostics[0].Detail(); !strings.HasSuffix(detail, want) {
		t.Errorf("detail = %q, want it to end with %q", detail, want)
	}
}

// TestCloudconnectV2AzureManagementGroupUpdate_NoWriteMissingEtag: the
// no-write update fails closed when the stored or the fetched etag is missing.
func TestCloudconnectV2AzureManagementGroupUpdate_NoWriteMissingEtag(t *testing.T) {
	tests := []struct {
		name       string
		storedNull bool
		apiBody    string
	}{
		{"no stored etag", true, testCCV2AzureJSON(`"1.a"`, `["advisor"]`, "[]")},
		{"no etag in the response", false,
			strings.Replace(testCCV2AzureJSON(`"1.a"`, `["advisor"]`, "[]"), `"etag": "\"1.a\"", `, "", 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if !tt.storedNull && strings.Contains(tt.apiBody, `"etag"`) {
				t.Fatal("the test body still has an etag")
			}
			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeCCV2Response(w, http.StatusOK, "application/json", tt.apiBody)
			}))
			r := newTestCCV2AzureResource(t, server)

			stored := testCCV2AzureStoredModel(t, `"1.a"`, `["advisor"]`, testCCV2AzureTenantID, testCCV2AzureGroupID)
			if tt.storedNull {
				stored.Etag = types.StringNull()
			}
			plan := stored
			plan.ManagementGroupId = types.StringValue("Example-Platform") // case only
			plan.Etag = types.StringUnknown()
			plan.Revision = types.StringUnknown()
			plan.FollowUps = types.ListUnknown(testCCV2AzureFollowUpType(ctx))
			resp := &resource.UpdateResponse{State: testCCV2AzureState(t, stored)}
			r.Update(ctx, resource.UpdateRequest{
				Plan:  testCCV2AzurePlan(t, plan),
				State: testCCV2AzureState(t, stored),
			}, resp)

			if got := strings.Join(summaries(resp.Diagnostics), "|"); got != "Error: Cloud Connect Azure Management Group Changed Outside Terraform" {
				t.Errorf("diagnostics = %q, want the changed-outside-Terraform error", got)
			}
		})
	}
}

// TestCloudconnectV2AzureManagementGroupModifyPlan: an update marks the
// volatile attributes unknown, whatever changed (the features, only the case
// of an id, only the timeouts), keeps the stable ones, and leaves a plan
// without changes alone.
func TestCloudconnectV2AzureManagementGroupModifyPlan(t *testing.T) {
	type change func(m *cloudconnectV2AzureManagementGroupResourceModel)
	timeoutsUpdate := timeouts.Value{Object: types.ObjectValueMust(
		map[string]attr.Type{"create": types.StringType, "read": types.StringType, "update": types.StringType, "delete": types.StringType},
		map[string]attr.Value{"create": types.StringNull(), "read": types.StringNull(), "update": types.StringValue("30m"), "delete": types.StringNull()})}
	tests := []struct {
		name        string
		change      change
		wantUnknown bool
	}{
		{"feature change", func(m *cloudconnectV2AzureManagementGroupResourceModel) {
			m.FeatureIds = testCCV2AzureFeatureIDs("advisor", "composer")
		}, true},
		{"case only", func(m *cloudconnectV2AzureManagementGroupResourceModel) {
			m.ManagementGroupId = types.StringValue("Example-Platform")
		}, true},
		{"timeouts only", func(m *cloudconnectV2AzureManagementGroupResourceModel) { m.Timeouts = timeoutsUpdate }, true},
		{"no change", func(*cloudconnectV2AzureManagementGroupResourceModel) {}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			r := &cloudconnectV2AzureManagementGroupResource{}
			stored := testCCV2AzureStoredModel(t, `"1.a"`, `["advisor"]`, testCCV2AzureTenantID, testCCV2AzureGroupID)
			planned := stored
			tt.change(&planned)
			req := resource.ModifyPlanRequest{
				Config: testCCV2AzureConfig(t, planned),
				Plan:   testCCV2AzurePlan(t, planned),
				State:  testCCV2AzureState(t, stored),
			}
			resp := &resource.ModifyPlanResponse{Plan: req.Plan}
			r.ModifyPlan(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}

			var got cloudconnectV2AzureManagementGroupResourceModel
			if diags := resp.Plan.Get(ctx, &got); diags.HasError() {
				t.Fatalf("plan: %v", diags)
			}
			volatile := map[string]bool{
				"etag": got.Etag.IsUnknown(), "revision": got.Revision.IsUnknown(), "registration": got.Registration.IsUnknown(),
				"baseline_checks": got.BaselineChecks.IsUnknown(), "feature_verification": got.FeatureVerification.IsUnknown(),
				"follow_ups": got.FollowUps.IsUnknown(), "client_user_agent": got.ClientUserAgent.IsUnknown(),
				"catalog_version": got.CatalogVersion.IsUnknown(),
			}
			for name, unknown := range volatile {
				if unknown != tt.wantUnknown {
					t.Errorf("%s unknown = %v, want %v", name, unknown, tt.wantUnknown)
				}
			}
			if got.Id.IsUnknown() || got.BindingId.IsUnknown() || got.RegisteredVia.IsUnknown() {
				t.Errorf("stable attributes became unknown: id=%v binding_id=%v registered_via=%v", got.Id, got.BindingId, got.RegisteredVia)
			}
		})
	}
}
