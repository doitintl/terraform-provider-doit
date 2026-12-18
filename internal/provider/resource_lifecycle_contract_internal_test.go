package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The default is GET and DELETE on the same path, with id = "test-id".
// Supply just the state needed to reach the API. Lookups before a mutation
// must succeed so that the status under test reaches the mutation itself.
type resourceLifecycleCase struct {
	path                     string
	state                    map[string]tftypes.Value
	readOK                   string // optional successful Read fixture
	deletePath, deleteMethod string
	deleteBody               string // identify the intended mutation on shared endpoints
	ifMatch                  string
	prefetch                 string // JSON returned by the GET before Delete

	// Exceptions to the status matrix must explain the API semantics.
	exception        string
	emptyList        string // absence is an empty 200 list, not a 404
	stateOnlyWarning string
	reject204        bool
}

func etagLifecycleCase(path string) resourceLifecycleCase {
	return resourceLifecycleCase{
		path:    path,
		state:   map[string]tftypes.Value{"id": tfString("test-id"), "etag": tfString(`"stored"`)},
		ifMatch: `"stored"`,
	}
}

func cloudConnectLifecycleCase(path string) resourceLifecycleCase {
	c := etagLifecycleCase(path)
	c.deletePath = path + "?cleanupScope=doit_only"
	return c
}

func lifecycleAssignments() tftypes.Value {
	obj := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"object_type": tftypes.String, "object_id": tftypes.String}}
	return tftypes.NewValue(tftypes.Set{ElementType: obj}, []tftypes.Value{
		tftypes.NewValue(obj, map[string]tftypes.Value{"object_type": tfString("report"), "object_id": tfString("report-1")}),
	})
}

var resourceLifecycleCases = map[string]resourceLifecycleCase{
	"active_theme": {
		path:         "/analytics/v1/settings/active-theme",
		deleteMethod: http.MethodPut,
		deleteBody:   `{"themeId":"default"}`,
		exception:    "Resetting the active theme uses SetActiveTheme, which returns 200 on success.",
		reject204:    true,
	},
	"alert": {path: "/analytics/v1/alerts/test-id"},
	"allocation": {
		path:   "/analytics/v1/allocations/test-id",
		readOK: `{"id":"test-id","name":"Test Allocation","rules":[]}`,
	},
	"annotation": {
		path:   "/analytics/v1/annotations/test-id",
		readOK: `{"id":"test-id","content":"Test content","timestamp":"2024-01-01T00:00:00Z"}`,
	},
	"asset": {
		path:             "/billing/v1/assets/test-id",
		exception:        "The API cannot delete assets.",
		stateOnlyWarning: "Asset Not Deleted from DoiT API",
	},
	"billing_v2_aws_account": {
		// Background tasks can change the ETag, so Delete always fetches it.
		path:     "/onboarding/v2/billing/aws/accounts/test-id",
		state:    map[string]tftypes.Value{"id": tfString("test-id"), "etag": tfString(`"stored"`)},
		ifMatch:  `"fresh"`,
		prefetch: `{"etag":"\"fresh\""}`,
	},
	"billing_v2_azure_subscription": etagLifecycleCase("/onboarding/v2/billing/azure/subscriptions/test-id"),
	"billing_v2_gcp_account":        {path: "/onboarding/v2/billing/gcp/accounts/test-id"},
	"budget": {
		path:   "/analytics/v1/budgets/test-id",
		readOK: `{"id":"test-id","name":"Test Budget","amount":1000,"type":"fixed","currency":"USD","startPeriod":1704067200000,"timeInterval":"month","scopes":[]}`,
	},
	"cloudconnect_aws_account": {
		path:  "/core/v1/cloudconnect/aws/accounts/123456789012",
		state: map[string]tftypes.Value{"account_id": tfString("123456789012")},
	},
	"cloudconnect_v2_aws_account":            cloudConnectLifecycleCase("/onboarding/v2/cloud-connect/aws/accounts/test-id"),
	"cloudconnect_v2_azure_management_group": cloudConnectLifecycleCase("/onboarding/v2/cloud-connect/azure/management-groups/test-id"),
	"cloudconnect_v2_gcp_connection":         cloudConnectLifecycleCase("/onboarding/v2/cloud-connect/gcp/connections/test-id"),
	"custom_metric":                          etagLifecycleCase("/analytics/v1/custom-metrics/test-id"),
	"custom_theme":                           {path: "/analytics/v1/settings/themes/test-id"},
	"customer": {
		path:             "/customers/v1/customers/test-id",
		exception:        "Destroy preserves remote customer settings.",
		stateOnlyWarning: "Customer Settings Not Deleted from DoiT API",
	},
	"customer_notification":         etagLifecycleCase("/customers/v1/notifications/test-id"),
	"customer_subscription":         etagLifecycleCase("/customers/v1/subscriptions/test-id"),
	"datahub_dataset":               {path: "/datahub/v1/datasets/test-name", state: map[string]tftypes.Value{"name": tfString("test-name")}},
	"datahub_warehouse_integration": etagLifecycleCase("/datahub/v2/warehouse-integrations/test-id"),
	"folder":                        {path: "/analytics/v1/folders/test-id"},
	"label": {
		path:   "/analytics/v1/labels/test-id",
		readOK: `{"id":"test-id","name":"Test Label","color":"red"}`,
	},
	"label_assignments": {
		path:         "/analytics/v1/labels/test-id/assignments",
		deleteMethod: http.MethodPost,
		deleteBody:   `{"remove":[{"objectId":"report-1","objectType":"report"}]}`,
		state:        map[string]tftypes.Value{"id": tfString("test-id"), "label_id": tfString("test-id"), "assignments": lifecycleAssignments()},
	},
	"report": {
		path:       "/analytics/v1/reports/test-id/config",
		deletePath: "/analytics/v1/reports/test-id",
		readOK:     `{"id":"test-id","name":"Test Report","config":{"advancedAnalysis":{"enabled":false}}}`,
	},
	"role":            {path: "/iam/v1/roles/test-id"},
	"service_account": etagLifecycleCase("/iam/v1/service-accounts/test-id"),
	"service_account_token": {
		path:  "/iam/v1/service-accounts/sa-1/api-tokens/test-id",
		state: map[string]tftypes.Value{"id": tfString("test-id"), "service_account_id": tfString("sa-1")},
	},
	"sharing": {
		path:         "/sharing/v1/budgets/test-id",
		deleteMethod: http.MethodPut,
		state:        map[string]tftypes.Value{"id": tfString("budgets/test-id"), "resource_type": tfString("budgets"), "resource_id": tfString("test-id")},
		prefetch:     `{"permissions":[{"user":"owner@example.com","role":"owner"}]}`,
		exception:    "Resetting permissions uses UpdateResourcePermission, which returns 200 on success.",
		reject204:    true,
	},
	"support_request_tags": {
		path:       "/support/v1/tickets/123/tags",
		deleteBody: `{"tags":["billing"]}`,
		state: map[string]tftypes.Value{
			"id":        tfString("123"),
			"ticket_id": tfNumber(123),
			"tags":      tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, []tftypes.Value{tfString("billing")}),
		},
	},
	"user": {
		path:       "/iam/v1/users?email=user%40example.com",
		deletePath: "/iam/v1/users/internal-id",
		state:      map[string]tftypes.Value{"id": tfString("user@example.com"), "email": tfString("user@example.com")},
		prefetch:   `{"users":[{"email":"user@example.com","id":"internal-id"}]}`,
		exception:  "ListUsers filters by email. A 404 on the collection is a lookup error.",
		emptyList:  `{"users":[]}`,
	},
	"user_notification": {
		path:    "/iam/v1/users/user-1/notifications/test-id",
		ifMatch: `"stored"`,
		state:   map[string]tftypes.Value{"id": tfString("test-id"), "user_id": tfString("user-1"), "etag": tfString(`"stored"`)},
	},
}

func lifecycleResources(t *testing.T) map[string]func() resource.Resource {
	t.Helper()
	resources := map[string]func() resource.Resource{}
	for _, factory := range (&doitProvider{}).Resources(t.Context()) {
		var meta resource.MetadataResponse
		factory().Metadata(t.Context(), resource.MetadataRequest{ProviderTypeName: "doit"}, &meta)
		name := strings.TrimPrefix(meta.TypeName, "doit_")
		if _, exists := resources[name]; exists {
			t.Errorf("duplicate resource registration: %s", meta.TypeName)
		}
		resources[name] = factory
	}
	return resources
}

func TestResourceLifecycleCoverage(t *testing.T) {
	resources := lifecycleResources(t)
	for name := range resources {
		if _, ok := resourceLifecycleCases[name]; !ok {
			t.Errorf("doit_%s is missing from resourceLifecycleCases", name)
		}
	}
	for name, c := range resourceLifecycleCases {
		if _, ok := resources[name]; !ok {
			t.Errorf("resourceLifecycleCases contains unregistered resource %q", name)
		}
		if c.emptyList != "" && c.prefetch == "" {
			t.Errorf("%s: a list lookup needs a successful lookup fixture for Delete", name)
		}
		if (c.emptyList != "" || c.stateOnlyWarning != "" || c.reject204) && strings.TrimSpace(c.exception) == "" {
			t.Errorf("%s: document the lifecycle exception", name)
		}
	}
}

type lifecycleExchange struct {
	method, path string
	status       int
	body         string
	requestBody  string
	ifMatch      string
}

// Check the full sequence even on error paths. A diagnostic from a failed
// prerequisite or a silent early return must never satisfy the contract.
func lifecycleResource(ctx context.Context, t *testing.T, factory func() resource.Resource, steps ...lifecycleExchange) resource.Resource {
	t.Helper()
	var rec testRequestRecorder
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := rec.record(r).index
		if i >= len(steps) {
			w.WriteHeader(http.StatusNotImplemented)
			return
		}
		step := steps[i]
		if step.body != "" {
			w.Header().Set("Content-Type", "application/json")
			writeJSON(w, step.status, step.body)
			return
		}
		w.WriteHeader(step.status)
	}))
	t.Cleanup(func() {
		got := rec.all()
		if len(got) != len(steps) {
			t.Errorf("got %d requests, want %d: %+v", len(got), len(steps), got)
			return
		}
		for i, want := range steps {
			req := got[i]
			path := req.path
			if req.query != "" {
				path += "?" + req.query
			}
			if req.method != want.method || path != want.path {
				t.Errorf("request %d = %s %s, want %s %s", i, req.method, path, want.method, want.path)
			}
			if want.requestBody != "" {
				assertJSONEqual(t, json.RawMessage(req.body), want.requestBody)
			}
			if want.ifMatch != "" {
				if tag := req.header.Get("If-Match"); tag != want.ifMatch {
					t.Errorf("If-Match = %q, want %q", tag, want.ifMatch)
				}
				if req.header.Get("Idempotency-Key") == "" {
					t.Error("missing Idempotency-Key")
				}
			}
		}
	})
	r := factory()
	configurable, ok := r.(resource.ResourceWithConfigure)
	if !ok {
		t.Fatal("resource does not implement Configure")
	}
	var resp resource.ConfigureResponse
	configurable.Configure(ctx, resource.ConfigureRequest{ProviderData: newTestAPIClients(t, server)}, &resp)
	requireNoDiags(t, "configure", resp.Diagnostics)
	return r
}

func checkLifecycleError(t *testing.T, diags diag.Diagnostics, status int) {
	t.Helper()
	if errs := diags.Errors(); len(errs) != 1 || !strings.Contains(errs[0].Detail(), strconv.Itoa(status)) {
		t.Errorf("want one error identifying HTTP %d, got %v", status, diags)
	}
}

func TestResourceLifecycleContract(t *testing.T) {
	for name, factory := range lifecycleResources(t) {
		t.Run(name, func(t *testing.T) {
			c, ok := resourceLifecycleCases[name]
			if !ok {
				t.Fatal("missing lifecycle case")
			}
			if c.state == nil {
				c.state = map[string]tftypes.Value{"id": tfString("test-id")}
			}
			if c.deleteMethod == "" {
				c.deleteMethod = http.MethodDelete
			}
			if c.deletePath == "" {
				c.deletePath = c.path
			}
			c.testRead(t, factory)
			c.testDelete(t, factory)
		})
	}
}

func (c resourceLifecycleCase) testRead(t *testing.T, factory func() resource.Resource) {
	t.Helper()
	type readOutcome int
	const (
		removed readOutcome = iota
		refreshed
		failed
	)
	read := func(name string, status int, body string, want readOutcome) {
		t.Run("Read/"+name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), retryTestTimeout)
			defer cancel()
			r := lifecycleResource(ctx, t, factory, lifecycleExchange{method: http.MethodGet, path: c.path, status: status, body: body})
			state := newTypedTestState(ctx, t, r, c.state)
			resp := resource.ReadResponse{State: state}
			r.Read(ctx, resource.ReadRequest{State: state}, &resp)
			if want == failed {
				checkLifecycleError(t, resp.Diagnostics, status)
				if !resp.State.Raw.Equal(state.Raw) {
					t.Error("failed Read changed prior state")
				}
				return
			}
			requireNoDiags(t, "read", resp.Diagnostics)
			if want == refreshed && resp.State.Raw.Equal(state.Raw) {
				t.Error("successful Read did not populate the fixture state")
			}
			if resp.State.Raw.IsNull() != (want == removed) {
				t.Errorf("Read removed resource = %v, want %v", resp.State.Raw.IsNull(), want == removed)
			}
		})
	}
	if c.emptyList != "" {
		read("empty list", 200, c.emptyList, removed)
		read("404", 404, `{"message":"missing"}`, failed)
	} else {
		read("404", 404, `{"message":"missing"}`, removed)
	}
	read("500", 500, `{"message":"failed"}`, failed)
	if c.readOK != "" {
		read("200", 200, c.readOK, refreshed)
	}
}

func (c resourceLifecycleCase) testDelete(t *testing.T, factory func() resource.Resource) {
	t.Helper()
	run := func(name string, wantError bool, steps ...lifecycleExchange) {
		t.Run("Delete/"+name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), retryTestTimeout)
			defer cancel()
			r := lifecycleResource(ctx, t, factory, steps...)
			state := newTypedTestState(ctx, t, r, c.state)
			var resp resource.DeleteResponse
			r.Delete(ctx, resource.DeleteRequest{State: state}, &resp)
			if wantError {
				checkLifecycleError(t, resp.Diagnostics, steps[len(steps)-1].status)
				return
			}
			requireNoDiags(t, "delete", resp.Diagnostics)
			if c.stateOnlyWarning != "" && (len(resp.Diagnostics) != 1 || resp.Diagnostics[0].Summary() != c.stateOnlyWarning) {
				t.Errorf("want warning %q, got %v", c.stateOnlyWarning, resp.Diagnostics)
			}
		})
	}
	if c.stateOnlyWarning != "" {
		run("state only", false)
		return
	}
	var lookup []lifecycleExchange
	if c.prefetch != "" {
		lookup = []lifecycleExchange{{method: http.MethodGet, path: c.path, status: 200, body: c.prefetch}}
		if c.emptyList != "" {
			run("empty list", false, lifecycleExchange{method: http.MethodGet, path: c.path, status: 200, body: c.emptyList})
		}
		run("lookup 404", c.emptyList != "", lifecycleExchange{method: http.MethodGet, path: c.path, status: 404, body: `{"message":"missing"}`})
	}
	for _, status := range []int{200, 204, 404, 500, 403} {
		body := ""
		if status >= 400 {
			body = fmt.Sprintf(`{"message":%q}`, http.StatusText(status))
		}
		step := lifecycleExchange{
			method: c.deleteMethod, path: c.deletePath, status: status, body: body,
			requestBody: c.deleteBody, ifMatch: c.ifMatch,
		}
		run(strconv.Itoa(status), status == 500 || status == 403 || (status == 204 && c.reject204), append(lookup, step)...)
	}
}
