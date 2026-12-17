//go:build integrationpreview

package provider

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestIntegrationConnectionSchema(t *testing.T) {
	s := resourceSchemaForTest(t.Context(), NewIntegrationConnectionResource())
	if _, exists := s.Attributes["credentials"]; exists {
		t.Fatal("persistable generated credentials must be removed")
	}
	secrets, ok := s.Attributes["credentials_wo"].(schema.MapAttribute)
	if !ok || !secrets.WriteOnly || !secrets.Sensitive || !secrets.Optional || secrets.Computed || !secrets.ElementType.Equal(types.StringType) {
		t.Fatal("expected an optional, write-only sensitive string map")
	}
	method, ok := s.Attributes["auth_method"].(schema.StringAttribute)
	if !ok || !method.Optional || !method.Computed {
		t.Fatal("auth_method must allow discovery")
	}
}

func integrationMap(values map[string]string) types.Map {
	fields := make(map[string]attr.Value, len(values))
	for key, value := range values {
		fields[key] = types.StringValue(value)
	}
	return types.MapValueMust(types.StringType, fields)
}

func TestIntegrationConnectionConfig(t *testing.T) {
	req := &modelsv2.IntegrationProviderRequirements{
		Config: []modelsv2.IntegrationConfigField{
			{Name: "identity", Type: "string", Required: true, Identity: new(true), Mutable: true},
			{Name: "plan", Type: "string", Required: true, Mutable: true, Options: new([]string{"free", "paid"})},
			{Name: "prefix", Type: "string", Mutable: true},
			{Name: "site", Type: "string"},
		},
		AuthMethods: []modelsv2.IntegrationAuthMethod{{Id: "other", Credentials: []modelsv2.IntegrationCredentialField{{Name: "token", Type: "string"}}}},
	}
	prior := integrationMap(map[string]string{"identity": "a", "plan": "free", "site": "west", "prefix": "x", "unfamiliar": "keep"})
	for _, tc := range []struct {
		name              string
		config            types.Map
		create, wantError bool
	}{
		{"missing", integrationMap(map[string]string{"identity": "a"}), true, true},
		{"option", integrationMap(map[string]string{"identity": "a", "plan": "bad"}), true, true},
		{"unknown key", integrationMap(map[string]string{"identity": "a", "plan": "free", "unknown": "bad"}), true, true},
		{"secret", integrationMap(map[string]string{"identity": "a", "plan": "free", "token": "bad"}), true, true},
		{"identity", integrationMap(map[string]string{"identity": "b", "site": "west", "plan": "free"}), false, true},
		{"immutable", integrationMap(map[string]string{"identity": "a", "site": "east", "plan": "free"}), false, true},
		{"clear required", integrationMap(map[string]string{"identity": "a", "site": "west"}), false, true},
		{"defer map", types.MapUnknown(types.StringType), true, false},
		{"defer field", types.MapValueMust(types.StringType, map[string]attr.Value{"identity": types.StringValue("a"), "plan": types.StringUnknown()}), true, false},
		{"validate known despite unknown", types.MapValueMust(types.StringType, map[string]attr.Value{"identity": types.StringUnknown(), "plan": types.StringValue("bad")}), true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diags diag.Diagnostics
			state := prior
			if tc.create {
				state = types.MapNull(types.StringType)
			}
			validateIntegrationConfig(&diags, req, tc.config, state, tc.create)
			if diags.HasError() != tc.wantError || strings.Contains(fmt.Sprint(diags), "bad") {
				t.Fatalf("incorrect or unsafe validation: %v", diags)
			}
		})
	}
	var diags diag.Diagnostics
	plan := integrationConnectionResourceModel{Config: integrationMap(map[string]string{"identity": "a", "site": "west", "plan": "paid"})}
	removals := validateIntegrationConfig(&diags, req, plan.Config, prior, false)
	requireNoDiags(t, "validate", diags)
	if !slices.Equal(removals, []string{"prefix"}) {
		t.Fatalf("unexpected clears %q", removals)
	}
	// Deliberately pass an unusable config. Settings-only updates must not
	// inspect credentials, even when new credentials are available.
	patch, d := plan.toUpdateRequest(t.Context(), &integrationConnectionResourceModel{Config: prior}, tfsdk.Config{}, integrationWritePlan{Clear: removals})
	requireNoDiags(t, "patch", d)
	body, err := json.Marshal(patch)
	if err != nil || string(body) != `{"config":{"plan":"paid","prefix":null}}` {
		t.Fatalf("wrong patch %s, %v", body, err)
	}
}

func TestIntegrationConnectionCredentialKeys(t *testing.T) {
	method := modelsv2.IntegrationAuthMethod{Id: "pair", Credentials: []modelsv2.IntegrationCredentialField{
		{Name: "first", Required: true, Type: "string"}, {Name: "second", Required: true, Type: "string"},
	}}
	for _, tc := range []struct {
		name      string
		bundle    types.Map
		wantError bool
	}{
		{"absent", types.MapNull(types.StringType), true},
		{"unknown", types.MapUnknown(types.StringType), false},
		{"incomplete", integrationMap(map[string]string{"first": "one"}), true},
		{"mixed", integrationMap(map[string]string{"first": "one", "second": "two", "other": "other"}), true},
		{"complete", integrationMap(map[string]string{"first": "one", "second": "two"}), false},
		{"defer value", types.MapValueMust(types.StringType, map[string]attr.Value{"first": types.StringUnknown(), "second": types.StringValue("two")}), false},
		{"null", types.MapValueMust(types.StringType, map[string]attr.Value{"first": types.StringNull(), "second": types.StringValue("two")}), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diags diag.Diagnostics
			validateIntegrationCredentials(&diags, method, tc.bundle)
			if diags.HasError() != tc.wantError {
				t.Fatalf("diagnostics: %v", diags)
			}
		})
	}
}

func TestIntegrationConnectionTenantDiscovery(t *testing.T) {
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tenant := r.Header.Get("X-Tenant-Id")
		if r.Method != "GET" || r.URL.Path != "/integrations/v2/providers/shared/requirements" || r.Header.Get("Authorization") != "Bearer token-"+tenant {
			t.Error("wrong request context")
		}
		w.Header().Set("Content-Type", "application/json")
		switch tenant {
		case "denied":
			w.WriteHeader(403)
		case "unsupported":
			w.WriteHeader(404)
			fmt.Fprint(w, `{}`)
		default:
			fmt.Fprintf(w, `{"providerId":"shared","config":[{"name":%q,"required":true,"type":"string"}],"authMethods":[{"id":"one","credentials":[{"name":"token","type":"string","required":true}]}],"capabilities":{"rotateCredentials":false},"requirementsVersion":"v"}`, tenant)
		}
	}))
	httpClient := server.Client()
	for _, tc := range []struct{ tenant, expected string }{{"alpha", `"alpha"`}, {"beta", `"beta"`}, {"denied", "HTTP 403"}, {"unsupported", "HTTP 404"}} {
		t.Run(tc.tenant, func(t *testing.T) {
			clients, err := newAPIClientsWithHTTPClient(server.URL, "token-"+tc.tenant, tc.tenant, "test", "dev", httpClient)
			if err != nil {
				t.Fatal(err)
			}
			r := &integrationConnectionResource{client: clients.v2}
			values := newTypedTestState(t.Context(), t, r, map[string]tftypes.Value{
				"provider_id": tfString("shared"),
				"config":      tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, map[string]tftypes.Value{}),
			})
			plan := tfsdk.Plan(values)
			req := resource.ModifyPlanRequest{Config: tfsdk.Config(values), Plan: plan, State: tfsdk.State{Schema: values.Schema, Raw: tftypes.NewValue(values.Raw.Type(), nil)}}
			resp := resource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(t.Context(), req, &resp)
			if !strings.Contains(fmt.Sprint(resp.Diagnostics), tc.expected) {
				t.Fatalf("wrong tenant diagnostics: %v", resp.Diagnostics)
			}
		})
	}
}

func TestIntegrationConnectionRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		secret := rand.Text()
		var keys, bodies []string
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			keys = append(keys, r.Header.Get("Idempotency-Key"))
			bodies = append(bodies, string(body))
			w.Header().Set("Content-Type", "application/problem+json")
			if len(keys) == 1 {
				w.WriteHeader(409)
				fmt.Fprintf(w, `{"code":"idempotency_request_in_progress","retryable":true,"detail":%q}`, secret)
				return
			}
			w.WriteHeader(422)
			fmt.Fprintf(w, `{"code":"validation_failed","detail":%q}`, secret)
		}))
		client := newTestAPIClients(t, server).v2
		ctx, cancel := context.WithTimeout(t.Context(), DefaultCreateTimeout)
		defer cancel()
		_, err := client.CreateIntegrationConnectionWithResponse(ctx, &modelsv2.CreateIntegrationConnectionParams{
			IdempotencyKey: newIdempotencyKey(), IfRequirementsVersion: new("revision"),
		}, modelsv2.CreateIntegrationConnectionRequest{ProviderId: "provider", Credentials: &modelsv2.IntegrationCredentials{"token": secret}})
		var diags diag.Diagnostics
		integrationFailure(&diags, "create connection", err, 0)
		if len(keys) != 2 || keys[0] == "" || keys[0] != keys[1] || bodies[0] != bodies[1] || !strings.Contains(bodies[0], secret) {
			t.Error("expected an identical retry with the same key")
		}
		if !strings.Contains(fmt.Sprint(diags), "422") || strings.Contains(fmt.Sprint(diags), secret) {
			t.Fatal("wrong retry diagnostics or leaked credential")
		}
	})
}
