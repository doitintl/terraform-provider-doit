package provider

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	testBillingAccountID   = "012345-6789AB-CDEF01"
	testBillingAccountJSON = `{"id":"012345-6789AB-CDEF01","billingAccountId":"012345-6789AB-CDEF01",` +
		`"exportProjectId":"example-project","exportDatasetId":"billing_export","status":"pending"}`
)

// billingTestPlan plans a create with a 100s create timeout. The timeout is not
// a multiple of problemRetryInterval, so the deadline and a retry timer never
// come due at the same virtual instant.
func billingTestPlan(t *testing.T, r *billingV2GcpAccountResource) tfsdk.Plan {
	t.Helper()
	ctx := t.Context()
	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)
	s := schemaResp.Schema

	timeoutsType := s.Attributes["timeouts"].GetType().TerraformType(ctx)
	timeoutsObject, ok := timeoutsType.(tftypes.Object)
	if !ok {
		t.Fatalf("timeouts type = %T, want tftypes.Object", timeoutsType)
	}
	timeoutValues := map[string]tftypes.Value{}
	for name, attrType := range timeoutsObject.AttributeTypes {
		timeoutValues[name] = tftypes.NewValue(attrType, nil)
	}
	timeoutValues["create"] = tftypes.NewValue(tftypes.String, "100s")

	return tfsdk.Plan{Schema: s, Raw: onboardingTestRaw(t, s, map[string]tftypes.Value{
		"billing_account_id": tftypes.NewValue(tftypes.String, testBillingAccountID),
		"export_project_id":  tftypes.NewValue(tftypes.String, "example-project"),
		"export_dataset_id":  tftypes.NewValue(tftypes.String, "billing_export"),
		"timeouts":           tftypes.NewValue(timeoutsType, timeoutValues),
	})}
}

func billingTestSchema(t *testing.T) schema.Schema {
	t.Helper()
	schemaResp := &resource.SchemaResponse{}
	(&billingV2GcpAccountResource{}).Schema(t.Context(), resource.SchemaRequest{}, schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", schemaResp.Diagnostics)
	}
	return schemaResp.Schema
}

// billingTestTimeouts is the timeouts block with update set, or without a
// value when update is empty.
func billingTestTimeouts(t *testing.T, s schema.Schema, update string) tftypes.Value {
	t.Helper()
	timeoutsType := s.Attributes["timeouts"].GetType().TerraformType(t.Context())
	if update == "" {
		return tftypes.NewValue(timeoutsType, nil)
	}
	timeoutsObject, ok := timeoutsType.(tftypes.Object)
	if !ok {
		t.Fatalf("timeouts type = %T, want tftypes.Object", timeoutsType)
	}
	values := map[string]tftypes.Value{}
	for name, attrType := range timeoutsObject.AttributeTypes {
		values[name] = tftypes.NewValue(attrType, nil)
	}
	values["update"] = tftypes.NewValue(tftypes.String, update)
	return tftypes.NewValue(timeoutsType, values)
}

// billingTestStoredValues is a connected billing account as Terraform stores it.
func billingTestStoredValues() map[string]tftypes.Value {
	return map[string]tftypes.Value{
		"id":                 tftypes.NewValue(tftypes.String, testBillingAccountID),
		"billing_account_id": tftypes.NewValue(tftypes.String, testBillingAccountID),
		"export_project_id":  tftypes.NewValue(tftypes.String, "example-project"),
		"export_dataset_id":  tftypes.NewValue(tftypes.String, "billing_export"),
		"status":             tftypes.NewValue(tftypes.String, "pending"),
		"failure_reason":     tftypes.NewValue(tftypes.String, nil),
	}
}

func createBillingTestAccount(t *testing.T, server *httptest.Server) (billingV2GcpAccountResourceModel, diag.Diagnostics) {
	t.Helper()
	r := &billingV2GcpAccountResource{client: newTestV2Client(t, server)}
	plan := billingTestPlan(t, r)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema, Raw: tftypes.NewValue(plan.Raw.Type(), nil)}}
	r.Create(t.Context(), resource.CreateRequest{Plan: plan}, resp)

	var state billingV2GcpAccountResourceModel
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Get(t.Context(), &state)...)
	}
	return state, resp.Diagnostics
}

func deleteBillingTestAccount(t *testing.T, server *httptest.Server) diag.Diagnostics {
	t.Helper()
	r := &billingV2GcpAccountResource{client: newTestV2Client(t, server)}
	schemaResp := &resource.SchemaResponse{}
	r.Schema(t.Context(), resource.SchemaRequest{}, schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema, Raw: onboardingTestRaw(t, schemaResp.Schema, map[string]tftypes.Value{
		"id":                 tftypes.NewValue(tftypes.String, testBillingAccountID),
		"billing_account_id": tftypes.NewValue(tftypes.String, testBillingAccountID),
		"export_project_id":  tftypes.NewValue(tftypes.String, "example-project"),
		"export_dataset_id":  tftypes.NewValue(tftypes.String, "billing_export"),
		"status":             tftypes.NewValue(tftypes.String, "active"),
		"failure_reason":     tftypes.NewValue(tftypes.String, nil),
	})}
	resp := &resource.DeleteResponse{State: state}
	r.Delete(t.Context(), resource.DeleteRequest{State: state}, resp)
	return resp.Diagnostics
}

func assertDistinctKeys(t *testing.T, keys []string, want int) {
	t.Helper()
	if len(keys) != want {
		t.Fatalf("requests = %d, want %d", len(keys), want)
	}
	seen := map[string]bool{}
	for _, key := range keys {
		if key == "" || seen[key] {
			t.Errorf("Idempotency-Keys = %v, want %d distinct non-empty keys", keys, want)
			return
		}
		seen[key] = true
	}
}

func TestBillingV2GcpAccountCreate_RetriesAccessNotPropagated(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, recorder := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
			http.MethodPost: {
				problemResponse(http.StatusUnprocessableEntity, problemCodeBillingAccountAccessMissing, true),
				problemResponse(http.StatusUnprocessableEntity, problemCodeBillingExportNotReady, true),
				jsonResponse(http.StatusCreated, testBillingAccountJSON),
			},
		})

		start := time.Now()
		state, diags := createBillingTestAccount(t, server)
		elapsed := time.Since(start)

		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if got := state.Id.ValueString(); got != testBillingAccountID {
			t.Errorf("id = %q, want %q", got, testBillingAccountID)
		}
		if got := state.Status.ValueString(); got != "pending" {
			t.Errorf("status = %q, want pending", got)
		}
		if !state.FailureReason.IsNull() {
			t.Errorf("failure_reason = %v, want null", state.FailureReason)
		}
		assertDistinctKeys(t, recorder.requestKeys(http.MethodPost), 3)
		if want := 2 * problemRetryInterval; elapsed != want {
			t.Errorf("elapsed = %v, want %v", elapsed, want)
		}
	})
}

func TestBillingV2GcpAccountCreate_DoesNotRetryOtherErrors(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		code      string
		retryable bool
	}{
		// Retryable, but not one of the access errors: a pending connection with another export.
		{name: "activating with another export", status: http.StatusConflict, code: problemCodeBillingConnectionActivating, retryable: true},
		{name: "access error marked not retryable", status: http.StatusUnprocessableEntity, code: problemCodeBillingAccountAccessMissing, retryable: false},
		{name: "export mismatch", status: http.StatusConflict, code: "onboarding.billing_connection_export_mismatch", retryable: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server, recorder := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
					http.MethodPost: {problemResponse(tt.status, tt.code, tt.retryable)},
				})

				start := time.Now()
				_, diags := createBillingTestAccount(t, server)
				elapsed := time.Since(start)

				if !diags.HasError() {
					t.Fatal("expected an error")
				}
				if detail := diags.Errors()[0].Detail(); !strings.Contains(detail, tt.code) {
					t.Errorf("detail %q does not contain %q", detail, tt.code)
				}
				if got := len(recorder.requestKeys(http.MethodPost)); got != 1 {
					t.Errorf("requests = %d, want 1", got)
				}
				if elapsed != 0 {
					t.Errorf("elapsed = %v, want 0", elapsed)
				}
			})
		})
	}
}

func TestBillingV2GcpAccountCreate_StopsAtCreateTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, recorder := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
			http.MethodPost: {problemResponse(http.StatusUnprocessableEntity, problemCodeBillingExportNotReady, true)},
		})

		start := time.Now()
		_, diags := createBillingTestAccount(t, server)
		elapsed := time.Since(start)

		if !diags.HasError() {
			t.Fatal("expected an error")
		}
		if detail := diags.Errors()[0].Detail(); !strings.Contains(detail, problemCodeBillingExportNotReady) {
			t.Errorf("detail %q does not contain the last API error", detail)
		}
		// Attempts at 0s, 15s, ..., 90s; the 100s create timeout ends the wait for the next one.
		if got := len(recorder.requestKeys(http.MethodPost)); got != 7 {
			t.Errorf("requests = %d, want 7", got)
		}
		if want := 100 * time.Second; elapsed != want {
			t.Errorf("elapsed = %v, want %v", elapsed, want)
		}
	})
}

func TestBillingV2GcpAccountDelete(t *testing.T) {
	tests := []struct {
		name         string
		responses    []func(http.ResponseWriter)
		wantRequests int
		wantElapsed  time.Duration
		wantError    string
	}{
		{
			name:         "disconnected",
			responses:    []func(http.ResponseWriter){jsonResponse(http.StatusNoContent, "")},
			wantRequests: 1,
		},
		{
			name:         "already gone",
			responses:    []func(http.ResponseWriter){problemResponse(http.StatusNotFound, "not_found", false)},
			wantRequests: 1,
		},
		{
			name: "busy is retried",
			responses: []func(http.ResponseWriter){
				problemResponse(http.StatusConflict, problemCodeBillingAccountBusy, true),
				problemResponse(http.StatusConflict, problemCodeBillingAccountBusy, true),
				jsonResponse(http.StatusNoContent, ""),
			},
			wantRequests: 3,
			wantElapsed:  2 * problemRetryInterval,
		},
		{
			// The spec's error rules force "retryable": false for a 409.
			name: "busy is retried when the body says it is not retryable",
			responses: []func(http.ResponseWriter){
				problemResponse(http.StatusConflict, problemCodeBillingAccountBusy, false),
				jsonResponse(http.StatusNoContent, ""),
			},
			wantRequests: 2,
			wantElapsed:  problemRetryInterval,
		},
		{
			name:         "activating is reported with a hint",
			responses:    []func(http.ResponseWriter){problemResponse(http.StatusConflict, problemCodeBillingConnectionActivating, true)},
			wantRequests: 1,
			wantError:    "Retry when the connection is active or failed.",
		},
		{
			name:         "other errors are reported without the hint",
			responses:    []func(http.ResponseWriter){problemResponse(http.StatusForbidden, "forbidden", false)},
			wantRequests: 1,
			wantError:    "forbidden",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server, recorder := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
					http.MethodDelete: tt.responses,
				})

				start := time.Now()
				diags := deleteBillingTestAccount(t, server)
				elapsed := time.Since(start)

				switch {
				case tt.wantError == "" && diags.HasError():
					t.Fatalf("unexpected diagnostics: %v", diags)
				case tt.wantError != "" && !diags.HasError():
					t.Fatal("expected an error")
				case tt.wantError != "":
					detail := diags.Errors()[0].Detail()
					if !strings.Contains(detail, tt.wantError) {
						t.Errorf("detail %q does not contain %q", detail, tt.wantError)
					}
					if tt.wantError == "forbidden" && strings.Contains(detail, "Retry when") {
						t.Errorf("detail %q has the activating hint for another error", detail)
					}
				}
				assertDistinctKeys(t, recorder.requestKeys(http.MethodDelete), tt.wantRequests)
				if elapsed != tt.wantElapsed {
					t.Errorf("elapsed = %v, want %v", elapsed, tt.wantElapsed)
				}
			})
		})
	}
}

func TestMapBillingV2GcpAccountToModel_FailedWithoutExport(t *testing.T) {
	resp := `{"id":"012345-6789AB-CDEF01","billingAccountId":"012345-6789AB-CDEF01","status":"failed","failureReason":"connect again"}`
	server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodGet: {jsonResponse(http.StatusOK, resp)},
	})
	r := &billingV2GcpAccountResource{client: newTestV2Client(t, server)}

	var state billingV2GcpAccountResourceModel
	state.Id = types.StringValue(testBillingAccountID)
	diags := r.populateState(t.Context(), &state)

	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !state.ExportProjectId.IsNull() || !state.ExportDatasetId.IsNull() {
		t.Errorf("export = %v / %v, want null / null", state.ExportProjectId, state.ExportDatasetId)
	}
	if state.Status.ValueString() != "failed" || state.FailureReason.ValueString() != "connect again" {
		t.Errorf("status = %v, failure_reason = %v", state.Status, state.FailureReason)
	}
}

// A failed connection plans no change, so Read warns about it; a connection in
// any other state reads without a warning.
func TestBillingV2GcpAccountRead_WarnsWhileFailed(t *testing.T) {
	tests := []struct {
		name        string
		response    string
		wantWarning string
	}{
		{
			name:        "failed",
			response:    `{"id":"012345-6789AB-CDEF01","billingAccountId":"012345-6789AB-CDEF01","status":"failed","failureReason":"the export table has the wrong layout"}`,
			wantWarning: "the export table has the wrong layout",
		},
		{
			name:     "pending",
			response: testBillingAccountJSON,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
				http.MethodGet: {jsonResponse(http.StatusOK, tt.response)},
			})
			r := &billingV2GcpAccountResource{client: newTestV2Client(t, server)}
			schemaResp := &resource.SchemaResponse{}
			r.Schema(t.Context(), resource.SchemaRequest{}, schemaResp)
			state := tfsdk.State{Schema: schemaResp.Schema, Raw: onboardingTestRaw(t, schemaResp.Schema, map[string]tftypes.Value{
				"id":                 tftypes.NewValue(tftypes.String, testBillingAccountID),
				"billing_account_id": tftypes.NewValue(tftypes.String, testBillingAccountID),
				"export_project_id":  tftypes.NewValue(tftypes.String, "example-project"),
				"export_dataset_id":  tftypes.NewValue(tftypes.String, "billing_export"),
				"status":             tftypes.NewValue(tftypes.String, "pending"),
				"failure_reason":     tftypes.NewValue(tftypes.String, nil),
			})}

			resp := &resource.ReadResponse{State: state}
			r.Read(t.Context(), resource.ReadRequest{State: state}, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			warnings := resp.Diagnostics.Warnings()
			if tt.wantWarning == "" {
				if len(warnings) != 0 {
					t.Fatalf("warnings = %v, want none", warnings)
				}
				return
			}
			if len(warnings) != 1 || !strings.Contains(warnings[0].Detail(), tt.wantWarning) {
				t.Fatalf("warnings = %v, want one with %q", warnings, tt.wantWarning)
			}
		})
	}
}

func TestBillingV2GcpAccountRead_NotFoundRemovesTheResource(t *testing.T) {
	server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
		http.MethodGet: {problemResponse(http.StatusNotFound, "not_found", false)},
	})
	r := &billingV2GcpAccountResource{client: newTestV2Client(t, server)}
	s := billingTestSchema(t)
	state := tfsdk.State{Schema: s, Raw: onboardingTestRaw(t, s, billingTestStoredValues())}

	resp := &resource.ReadResponse{State: state}
	r.Read(t.Context(), resource.ReadRequest{State: state}, resp)

	if len(resp.Diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("resource not removed from state")
	}
}

// Update runs only for a change of timeouts: it refreshes the computed
// attributes with a GET and writes nothing.
func TestBillingV2GcpAccountUpdate(t *testing.T) {
	ctx := t.Context()
	s := billingTestSchema(t)
	state := tfsdk.State{Schema: s, Raw: onboardingTestRaw(t, s, billingTestStoredValues())}
	planned := billingTestStoredValues()
	delete(planned, "status")
	delete(planned, "failure_reason")
	planned["timeouts"] = billingTestTimeouts(t, s, "5m")
	plan := tfsdk.Plan{Schema: s, Raw: onboardingTestRaw(t, s, planned)}

	t.Run("refreshes from a GET", func(t *testing.T) {
		rec := &testCCV2Server{}
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec.record(r)
			writeCCV2Response(w, http.StatusOK, "application/json", strings.Replace(testBillingAccountJSON, "pending", "active", 1))
		}))
		r := &billingV2GcpAccountResource{client: newTestV2Client(t, server)}

		resp := &resource.UpdateResponse{State: state}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)

		if len(resp.Diagnostics) != 0 {
			t.Fatalf("diagnostics: %v", resp.Diagnostics)
		}
		if requests := rec.all(); len(requests) != 1 || requests[0].method != http.MethodGet ||
			requests[0].path != "/onboarding/v2/billing/gcp/accounts/"+testBillingAccountID {
			t.Errorf("requests = %+v, want one GET of the connection", requests)
		}
		want := billingTestStoredValues()
		want["status"] = tftypes.NewValue(tftypes.String, "active")
		want["timeouts"] = planned["timeouts"]
		if wantRaw := onboardingTestRaw(t, s, want); !resp.State.Raw.Equal(wantRaw) {
			t.Errorf("state =\n%s\nwant\n%s", resp.State.Raw, wantRaw)
		}
	})

	t.Run("connection gone", func(t *testing.T) {
		server, _ := newOnboardingTestServer(t, map[string][]func(http.ResponseWriter){
			http.MethodGet: {problemResponse(http.StatusNotFound, "not_found", false)},
		})
		r := &billingV2GcpAccountResource{client: newTestV2Client(t, server)}

		resp := &resource.UpdateResponse{State: state}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)

		if got := summaries(resp.Diagnostics); !slices.Equal(got, []string{"Error: GCP Billing Account Not Found"}) {
			t.Fatalf("diagnostics = %v", got)
		}
		if detail := resp.Diagnostics[0].Detail(); !strings.Contains(detail, "Run terraform plan or apply again to create it.") {
			t.Errorf("detail = %q", detail)
		}
	})
}

func TestBillingV2GcpAccountSchema_PlanModifiers(t *testing.T) {
	ctx := t.Context()
	s := billingTestSchema(t)
	replace := stringplanmodifier.RequiresReplace().Description(ctx)
	usfu := stringplanmodifier.UseStateForUnknown().Description(ctx)

	descriptions := func(name string) []string {
		a, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s is %T", name, s.Attributes[name])
		}
		var out []string
		for _, m := range a.PlanModifiers {
			out = append(out, m.Description(ctx))
		}
		return out
	}

	for _, name := range []string{"billing_account_id", "export_project_id", "export_dataset_id"} {
		if got := descriptions(name); !slices.Equal(got, []string{replace}) {
			t.Errorf("%s plan modifiers = %q, want only RequiresReplace", name, got)
		}
	}
	if got := descriptions("id"); !slices.Equal(got, []string{usfu}) {
		t.Errorf("id plan modifiers = %q, want only UseStateForUnknown", got)
	}
	// DoiT activates the connection in the background, which changes these.
	for _, name := range []string{"status", "failure_reason"} {
		if got := descriptions(name); len(got) != 0 {
			t.Errorf("%s plan modifiers = %q, want none", name, got)
		}
	}
}

// TestBillingV2GcpAccountSchema_ReplaceDecisions runs the schema's plan
// modifiers of the inputs with the request Terraform hands them: the API has
// no update, so a changed input replaces the connection, and a change of
// timeouts alone keeps it. Plan and state of each row are built from one
// stored connection, with the row's values in the attribute under test.
func TestBillingV2GcpAccountSchema_ReplaceDecisions(t *testing.T) {
	ctx := t.Context()
	s := billingTestSchema(t)

	str := func(v string) types.String { return types.StringValue(v) }
	tfValue := func(v types.String) tftypes.Value {
		tv, err := v.ToTerraformValue(ctx)
		if err != nil {
			t.Fatalf("value: %v", err)
		}
		return tv
	}

	for _, tt := range []struct {
		name            string
		attr            string
		create          bool
		timeoutsChanged bool
		planned, prior  types.String
		want            bool
	}{
		{"billing_account_id changed", "billing_account_id", false, false, str("0ABCDE-F01234-56789A"), str(testBillingAccountID), true},
		{"billing_account_id unchanged, timeouts changed", "billing_account_id", false, true, str(testBillingAccountID), str(testBillingAccountID), false},
		{"export_project_id changed", "export_project_id", false, false, str("other-project"), str("example-project"), true},
		{"export_project_id unchanged, timeouts changed", "export_project_id", false, true, str("example-project"), str("example-project"), false},
		{"export_project_id from an unknown reference", "export_project_id", false, false, types.StringUnknown(), str("example-project"), true},
		{"export_project_id of a failed connection without export", "export_project_id", false, false, str("example-project"), types.StringNull(), true},
		{"export_dataset_id changed", "export_dataset_id", false, false, str("billing_export_2"), str("billing_export"), true},
		{"export_dataset_id unchanged, timeouts changed", "export_dataset_id", false, true, str("billing_export"), str("billing_export"), false},
		{"export_dataset_id of a failed connection without export", "export_dataset_id", false, false, str("billing_export"), types.StringNull(), true},
		{"export_dataset_id on create", "export_dataset_id", true, false, str("billing_export"), types.StringNull(), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stored := billingTestStoredValues()
			stored[tt.attr] = tfValue(tt.prior)
			state := tfsdk.State{Schema: s, Raw: onboardingTestRaw(t, s, stored)}
			planned := maps.Clone(stored)
			if tt.create {
				state.Raw = tftypes.NewValue(s.Type().TerraformType(ctx), nil)
				planned = map[string]tftypes.Value{
					"billing_account_id": stored["billing_account_id"],
					"export_project_id":  stored["export_project_id"],
				}
			}
			planned[tt.attr] = tfValue(tt.planned)
			if tt.timeoutsChanged {
				planned["timeouts"] = billingTestTimeouts(t, s, "5m")
			}
			planRaw := onboardingTestRaw(t, s, planned)

			a, ok := s.Attributes[tt.attr].(schema.StringAttribute)
			if !ok {
				t.Fatalf("%s is %T", tt.attr, s.Attributes[tt.attr])
			}
			req := planmodifier.StringRequest{
				Path:        path.Root(tt.attr),
				Config:      tfsdk.Config{Schema: s, Raw: planRaw},
				Plan:        tfsdk.Plan{Schema: s, Raw: planRaw},
				State:       state,
				ConfigValue: tt.planned, PlanValue: tt.planned, StateValue: tt.prior,
			}
			resp := &planmodifier.StringResponse{PlanValue: req.PlanValue}
			for _, m := range a.PlanModifiers {
				m.PlanModifyString(ctx, req, resp)
			}
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if resp.RequiresReplace != tt.want {
				t.Errorf("RequiresReplace = %v, want %v", resp.RequiresReplace, tt.want)
			}
		})
	}
}
