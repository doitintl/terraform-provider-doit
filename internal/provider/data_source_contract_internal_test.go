package provider

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Each fixture must get as far as the indicated request with known inputs.
// The schema supplies the input types and the computed-only output names.
type dataSourceContractCase struct {
	path   string
	method string // GET unless specified
	config string // Terraform JSON, default {}
	// Optional+Computed fields replaced by the API on every read (results)
	// or only when the caller omitted them (echoes).
	results, echoes []string
	checkTimeouts   bool // also exercise unknown timeouts with known lookup inputs
}

func idDataSourceCase(path string) dataSourceContractCase {
	return dataSourceContractCase{path: path, config: `{"id":"test-id"}`}
}

var dataSourceContractCases = map[string]dataSourceContractCase{
	"account_team":           {path: "/customers/v1/accountTeam"},
	"active_theme":           {path: "/analytics/v1/settings/active-theme"},
	"alert":                  idDataSourceCase("/analytics/v1/alerts/test-id"),
	"allocation":             idDataSourceCase("/analytics/v1/allocations/test-id"),
	"annotation":             idDataSourceCase("/analytics/v1/annotations/test-id"),
	"anomaly":                idDataSourceCase("/anomalies/v1/test-id"),
	"anomaly_explanation":    idDataSourceCase("/anomalies/v1/test-id/explanation"),
	"asset":                  idDataSourceCase("/billing/v1/assets/test-id"),
	"ava":                    {path: "/ava/v1/askSync", method: http.MethodPost, config: `{"question":"What did I spend yesterday?"}`},
	"billing_explainer":      {path: "/billing/v1/billing-explainers/2025-12", config: `{"invoice_month":"2025-12"}`},
	"billing_v2_aws_account": {checkTimeouts: true, path: "/onboarding/v2/billing/aws/accounts/123456789012", config: `{"id":"123456789012"}`},
	"billing_v2_aws_requirements": {
		checkTimeouts: true,
		path:          "/onboarding/v2/billing/aws/requirements", method: http.MethodPost,
		config: `{"account_id":"123456789012","s3_bucket":"test-bucket"}`,
	},
	"billing_v2_azure_requirements": {path: "/onboarding/v2/billing/azure/requirements", method: http.MethodPost},
	"billing_v2_azure_subscription": {
		checkTimeouts: true,
		path:          "/onboarding/v2/billing/azure/subscriptions/AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA",
		config:        `{"id":"AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"}`,
	},
	"billing_v2_gcp_account":         {checkTimeouts: true, path: "/onboarding/v2/billing/gcp/accounts/012345-6789AB-CDEF01", config: `{"id":"012345-6789AB-CDEF01"}`},
	"billing_v2_gcp_requirements":    {path: "/onboarding/v2/billing/gcp/requirements", method: http.MethodPost},
	"budget":                         idDataSourceCase("/analytics/v1/budgets/test-id"),
	"budget_suggestions":             {path: "/analytics/v1/budget-suggestions"},
	"cloud_diagrams":                 {checkTimeouts: true, path: "/clouddiagrams/v1/scheme/find", method: http.MethodPost, config: `{"resources":["resource-1"]}`},
	"cloud_diagrams_activity_groups": {checkTimeouts: true, path: "/clouddiagrams/v1/activity", config: `{"ss_id":"layer","limit":10}`},
	"cloud_diagrams_cost_snapshot": {
		checkTimeouts: true,
		path:          "/clouddiagrams/v1/statussheet/layer/costs",
		config:        `{"id":"layer","start_date":"2026-01-01","end_date":"2026-01-31","interval":"week"}`,
		results:       []string{"interval"},
	},
	"cloud_diagrams_export":          {checkTimeouts: true, path: "/clouddiagrams/v1/statussheet/test-id/export-json", config: `{"id":"test-id"}`},
	"cloud_diagrams_node_activities": {checkTimeouts: true, path: "/clouddiagrams/v1/activity/node-activities", config: `{"ss_id":"layer","node_id":"node"}`},
	"cloud_diagrams_relationships": {
		checkTimeouts: true,
		path:          "/clouddiagrams/v1/statussheet/layer/resources/node/relationships",
		config:        `{"id":"layer","rid":"node","direction":"upstream","depth":"transitive","kind":"both"}`,
		results:       []string{"direction", "depth", "kind"},
	},
	"cloud_diagrams_schemes":          {checkTimeouts: true, path: "/clouddiagrams/v1/scheme/get", method: http.MethodPost, config: `{"scheme_ids":["scheme"]}`},
	"cloud_diagrams_search":           {checkTimeouts: true, path: "/clouddiagrams/v1/scheme/search", method: http.MethodPost, config: `{"query":"node","size":10}`},
	"cloud_diagrams_snapshot":         {checkTimeouts: true, path: "/clouddiagrams/v1/statussheet/layer/snapshot", config: `{"id":"layer","snapshot_id":"snapshot"}`},
	"cloud_diagrams_snapshots":        idDataSourceCase("/clouddiagrams/v1/statussheet/test-id/snapshots"),
	"cloud_diagrams_stats":            {checkTimeouts: true, path: "/clouddiagrams/v1/scheme/stats", config: `{"start":"2026-01-01T00:00:00Z","end":"2026-01-02T00:00:00Z"}`},
	"cloud_diagrams_statussheet":      {checkTimeouts: true, path: "/clouddiagrams/v1/statussheet/layer/get", method: http.MethodPost, config: `{"id":"layer","node_ids":["node"]}`},
	"cloud_incident":                  idDataSourceCase("/core/v1/cloudincidents/test-id"),
	"cloudconnect_aws_account":        {path: "/core/v1/cloudconnect/aws/accounts/123456789012", config: `{"account_id":"123456789012"}`},
	"cloudconnect_supported_features": {path: "/core/v1/cloudconnect/supportedFeatures/123456789012", config: `{"account_id":"123456789012"}`},
	"cloudconnect_v2_aws_account":     {checkTimeouts: true, path: "/onboarding/v2/cloud-connect/aws/accounts/test-id", config: `{"id":"test-id"}`},
	"cloudconnect_v2_aws_requirements": {
		checkTimeouts: true,
		path:          "/onboarding/v2/cloud-connect/aws/requirements", method: http.MethodPost,
		config: `{"scope_kind":"aws_account","account_id":"123456789012"}`,
		echoes: []string{"account_id", "management_account_id", "target_id", "policy_version"},
	},
	"cloudconnect_v2_azure_management_group": {checkTimeouts: true, path: "/onboarding/v2/cloud-connect/azure/management-groups/test-id", config: `{"id":"test-id"}`},
	"cloudconnect_v2_azure_requirements": {
		checkTimeouts: true,
		path:          "/onboarding/v2/cloud-connect/azure/requirements", method: http.MethodPost,
		config: `{"tenant_id":"11111111-1111-4111-8111-111111111111"}`,
		echoes: []string{"tenant_id", "management_group_id", "policy_version"},
	},
	"cloudconnect_v2_gcp_connection": {checkTimeouts: true, path: "/onboarding/v2/cloud-connect/gcp/connections/test-id", config: `{"id":"test-id"}`},
	"cloudconnect_v2_gcp_requirements": {
		checkTimeouts: true,
		path:          "/onboarding/v2/cloud-connect/gcp/requirements", method: http.MethodPost,
		config: `{"scope_kind":"gcp_project","project_id":"example-project"}`,
		echoes: []string{"organization_id", "project_id", "dataset_id", "policy_version"},
	},
	"commitment":             idDataSourceCase("/analytics/v1/commitment-manager/test-id"),
	"current_user":           {path: "/auth/v1/validate"},
	"custom_metric":          idDataSourceCase("/analytics/v1/custom-metrics/test-id"),
	"custom_theme":           idDataSourceCase("/analytics/v1/settings/themes/test-id"),
	"custom_themes":          {path: "/analytics/v1/settings/themes"},
	"customer":               {path: "/customers/v1/customers/customer", config: `{"customer_id":"customer"}`},
	"customer_notification":  idDataSourceCase("/customers/v1/notifications/test-id"),
	"customer_notifications": {path: "/customers/v1/notifications"},
	"customer_subscription":  idDataSourceCase("/customers/v1/subscriptions/test-id"),
	"datahub_dataset":        {path: "/datahub/v1/datasets/events", config: `{"name":"events"}`},
	"datahub_datasets":       {path: "/datahub/v1/datasets"},

	"datahub_warehouse_integration": {
		checkTimeouts: true, path: "/datahub/v2/warehouse-integrations/test-id", config: `{"id":"test-id"}`,
	},

	"dimension":                {path: "/analytics/v1/dimension", config: `{"type":"fixed","id":"cloud_provider"}`},
	"folder":                   idDataSourceCase("/analytics/v1/folders/test-id"),
	"invoice":                  idDataSourceCase("/billing/v1/invoices/test-id"),
	"invoice_pdf":              idDataSourceCase("/billing/v1/invoices/test-id/pdf"),
	"label":                    idDataSourceCase("/analytics/v1/labels/test-id"),
	"label_assignments":        idDataSourceCase("/analytics/v1/labels/test-id/assignments"),
	"organizations":            {path: "/iam/v1/organizations"},
	"platforms":                {path: "/support/v1/metadata/platforms"},
	"products":                 {path: "/support/v1/metadata/products", config: `{"platform":"aws"}`},
	"ps4c_aws_organization":    {checkTimeouts: true, path: "/ps4commitments/v1/aws/organizations/123456789012", config: `{"management_account_id":"123456789012"}`},
	"ps4c_commitment_policy":   {path: "/ps4commitments/v1/general/policies/policy", config: `{"policy_id":"policy"}`},
	"ps4c_gcp_billing_account": {path: "/ps4commitments/v1/gcp/billing-accounts/ba1", config: `{"billing_account_id":"ba1"}`},
	"ps4c_gcp_recommendation": {
		path:   "/ps4commitments/v1/gcp/billing-accounts/ba1/recommendations/compute",
		config: `{"billing_account_id":"ba1","gcp_service":"compute","region":"global","granularity":"hour"}`,
		echoes: []string{"region", "granularity"},
	},
	"ps4c_gcp_recommendations": {path: "/ps4commitments/v1/gcp/billing-accounts/ba1/recommendations", config: `{"billing_account_id":"ba1","gcp_service":"compute"}`},
	"rbac_countries":           {path: "/rbac/v1/countries"},
	"report":                   idDataSourceCase("/analytics/v1/reports/test-id/config"),
	"report_query": {
		checkTimeouts: true,
		path:          "/analytics/v1/reports/actions/run", method: http.MethodPost,
		config: `{"config":{"metrics":[{"type":"basic","value":"cost"}],"aggregation":"total",
			"dimensions":[{"id":"month","type":"datetime"}],
			"filters":[{"id":"cloud_provider","type":"fixed","inverse":true,"values":["amazon-web-services"]}],
			"time_interval":"month","time_range":{"mode":"last","amount":3,"include_current":true,"unit":"month"}}}`,
	},
	"report_result":            {path: "/analytics/v1/reports/test-id/actions/run", method: http.MethodPost, config: `{"id":"test-id"}`},
	"role":                     idDataSourceCase("/iam/v1/roles/test-id"),
	"roles":                    {path: "/iam/v1/roles"},
	"service_account":          idDataSourceCase("/iam/v1/service-accounts/test-id"),
	"service_account_token":    {path: "/iam/v1/service-accounts/sa/api-tokens/token", config: `{"service_account_id":"sa","id":"token"}`},
	"service_account_tokens":   {path: "/iam/v1/service-accounts/sa/api-tokens", config: `{"service_account_id":"sa"}`},
	"service_accounts":         {path: "/iam/v1/service-accounts"},
	"sharing":                  {path: "/sharing/v1/reports/report", config: `{"resource_type":"reports","resource_id":"report"}`},
	"support_request":          {path: "/support/v1/tickets/123", config: `{"ticket_id":123}`},
	"support_request_comments": {path: "/support/v1/tickets/123/comments", config: `{"ticket_id":123}`},
	"user_notification":        {path: "/iam/v1/users/user/notifications/n1", config: `{"user_id":"user","id":"n1"}`},
	"user_notifications":       {path: "/iam/v1/users/user/notifications", config: `{"user_id":"user"}`},
	"users":                    {path: "/iam/v1/users", config: `{"email":"test@example.com"}`},
	"widget":                   {path: "/analytics/v1/widgets/widget", config: `{"widget_id":"widget"}`},
	"widgets":                  {path: "/analytics/v1/widgets"},
}

func TestDataSourceContractCoverage(t *testing.T) {
	registered := registeredDataSources(t)
	for name := range registered {
		_, paged := listDataSourceCases[name]
		_, contract := dataSourceContractCases[name]
		switch {
		case paged && contract:
			t.Errorf("doit_%s appears in both data source suites", name)
		case !paged && !contract:
			t.Errorf("doit_%s is missing from dataSourceContractCases and listDataSourceCases", name)
		}
	}
	for name := range dataSourceContractCases {
		if _, ok := registered[name]; !ok {
			t.Errorf("dataSourceContractCases contains unregistered data source %q", name)
		}
	}
	for name := range listDataSourceCases {
		if _, ok := registered[name]; !ok {
			t.Errorf("listDataSourceCases contains unregistered data source %q", name)
		}
	}
}

func TestDataSourceContract(t *testing.T) {
	for name, factory := range registeredDataSources(t) {
		if _, paged := listDataSourceCases[name]; paged {
			continue
		}
		t.Run(name, func(t *testing.T) {
			c, ok := dataSourceContractCases[name]
			if !ok {
				t.Fatal("missing contract case")
			}
			if c.method == "" {
				c.method = http.MethodGet
			}
			if c.config == "" {
				c.config = "{}"
			}
			s := dataSourceSchemaForTest(t.Context(), t, factory())
			config := dataSourceConfigFromJSON(t, s.Type().TerraformType(t.Context()), c.config)
			for attr, a := range s.Attributes {
				if a.IsRequired() && config[attr].IsNull() {
					t.Fatalf("missing required input %s", attr)
				}
			}
			for _, name := range c.results {
				if v, ok := config[name]; !ok || v.IsNull() {
					t.Fatalf("configure %s so the contract can detect a read that preserves it instead of marking it unknown", name)
				}
			}
			c.testUnknownInputs(t, factory, s, config)
			for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError} {
				t.Run(strconv.Itoa(status), func(t *testing.T) {
					// If a permanent status starts retrying, let the read deadline
					// expire in virtual time so the request count still gets checked.
					synctest.Test(t, func(t *testing.T) {
						c.testHTTPError(t, factory(), config, status)
					})
				})
			}
		})
	}
}

func (c dataSourceContractCase) testUnknownInputs(t *testing.T, factory func() datasource.DataSource, s schema.Schema, config map[string]tftypes.Value) {
	t.Helper()
	check := func(name string, input map[string]tftypes.Value) {
		t.Run("unknown/"+name, func(t *testing.T) {
			server, rec := dataSourceContractServer(t, http.StatusInternalServerError)
			state, diags := readTestDataSource(t, factory(), server, input)
			if got := rec.all(); len(got) != 0 {
				t.Errorf("expected no requests, got %d (first: %s %s)", len(got), got[0].method, got[0].path)
			}
			requireNoDiags(t, "deferred read", diags)
			assertDeferredDataSourceState(t, s, dataSourceStateValues(t, state), input, c.results, c.echoes)
		})
	}

	withInput := func(attr string, v tftypes.Value) map[string]tftypes.Value {
		input := maps.Clone(config)
		input[attr] = v
		return input
	}

	var configuredEchoes []string
	for _, echo := range c.echoes {
		if !config[echo].IsNull() {
			configuredEchoes = append(configuredEchoes, echo)
		}
	}

	// Change one input at a time. An unknown sibling could hide a missing guard.
	timeouts, ok := config["timeouts"]
	if !ok {
		t.Fatal("missing timeouts input for deferral test")
	}
	hasInputs := false
	for _, name := range slices.Sorted(maps.Keys(s.Attributes)) {
		a := s.Attributes[name]
		if name == "timeouts" || (!a.IsRequired() && !a.IsOptional()) {
			continue
		}
		typ := a.GetType().TerraformType(t.Context())
		input := withInput(name, tftypes.NewValue(typ, tftypes.UnknownValue))
		check(name, input)
		if !hasInputs {
			// A deferred read must also preserve an explicit read timeout.
			withTimeout := maps.Clone(input)
			withTimeout["timeouts"] = tftypes.NewValue(timeouts.Type(), map[string]tftypes.Value{
				"read": tfString("45s"),
			})
			check(name+"_with_read_timeout", withTimeout)
			hasInputs = true
		}
		if a.IsRequired() && len(configuredEchoes) > 0 {
			omitted := maps.Clone(input)
			for _, echo := range configuredEchoes {
				delete(omitted, echo)
				// Omit just this field as well when a sibling must stay configured.
				if len(configuredEchoes) > 1 {
					mixed := maps.Clone(input)
					delete(mixed, echo)
					check(name+"_omitted_"+echo, mixed)
				}
			}
			check(name+"_omitted_echoes", omitted)
		}
		partial := unknownDescendants(t, name, config[name])
		for _, path := range slices.Sorted(maps.Keys(partial)) {
			check(path, withInput(name, partial[path]))
		}
		if list, ok := typ.(tftypes.List); ok && list.ElementType.Is(tftypes.String) {
			check(name+"_element", withInput(name, tftypes.NewValue(typ, []tftypes.Value{
				tfString("known"), tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			})))
		}
	}
	if !hasInputs || c.checkTimeouts {
		typ := timeouts.Type()
		unknownTimeouts := tftypes.NewValue(typ, tftypes.UnknownValue)
		check("timeouts", withInput("timeouts", unknownTimeouts))
		check("timeouts.read", withInput("timeouts", tftypes.NewValue(typ, map[string]tftypes.Value{
			"read": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		})))
		// API results must become unknown whether configured or omitted.
		if len(c.results) > 0 {
			omitted := withInput("timeouts", unknownTimeouts)
			for _, name := range c.results {
				delete(omitted, name)
			}
			check("timeouts_omitted_results", omitted)
		}
	}
}

// unknownDescendants replaces one populated descendant at a time, leaving
// containers and siblings known even for paths like config.metrics[0].value.
func unknownDescendants(t *testing.T, name string, input tftypes.Value) map[string]tftypes.Value {
	t.Helper()
	cases := map[string]tftypes.Value{}
	err := tftypes.Walk(input, func(target *tftypes.AttributePath, v tftypes.Value) (bool, error) {
		if v.IsNull() || target.LastStep() == nil {
			return true, nil
		}
		partial, err := tftypes.Transform(input, func(path *tftypes.AttributePath, current tftypes.Value) (tftypes.Value, error) {
			if path.Equal(target) {
				return tftypes.NewValue(current.Type(), tftypes.UnknownValue), nil
			}
			return current, nil
		})
		if err != nil {
			return false, err
		}
		cases[tfPath(name, target)] = partial
		return true, nil
	})
	if err != nil {
		t.Fatalf("building unknown inputs for %s: %v", name, err)
	}
	return cases
}

func dataSourceContractServer(t *testing.T, status int) (*httptest.Server, *testRequestRecorder) {
	t.Helper()
	var rec testRequestRecorder
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		w.Header().Set("Content-Type", "application/json")
		writeJSON(w, status, `{"error":"contract failure"}`)
	}))
	return server, &rec
}

// A 404 reaches the response handler. A 500 arrives as an *apiError through
// DCIRetryClient. Both must identify the failure after reaching the right API.
func (c dataSourceContractCase) testHTTPError(t *testing.T, ds datasource.DataSource, config map[string]tftypes.Value, status int) {
	t.Helper()
	server, rec := dataSourceContractServer(t, status)
	start := time.Now()
	state, diags := readTestDataSource(t, ds, server, config)
	if elapsed := time.Since(start); elapsed != 0 {
		t.Errorf("HTTP %d waited %v, want no retry delay", status, elapsed)
	}
	if !state.Raw.IsNull() {
		t.Errorf("HTTP %d wrote state: %v", status, state.Raw)
	}
	requests := rec.all()
	if len(requests) != 1 {
		t.Fatalf("got %d requests, want one %s %s (diagnostics: %v)", len(requests), c.method, c.path, diags)
	}
	if r := requests[0]; r.method != c.method || r.path != c.path {
		t.Errorf("got %s %s, want %s %s", r.method, r.path, c.method, c.path)
	}
	errs := diags.Errors()
	if len(errs) != 1 || strings.TrimSpace(errs[0].Summary()) == "" || strings.TrimSpace(errs[0].Detail()) == "" {
		t.Fatalf("want one error with summary and detail for HTTP %d, got %v", status, diags)
	}
	message := errs[0].Summary() + " " + errs[0].Detail()
	notFound := status == http.StatusNotFound && strings.Contains(strings.ToLower(message), "not found")
	if !notFound && !strings.Contains(message, strconv.Itoa(status)) {
		t.Errorf("error does not identify HTTP %d: %s", status, message)
	}
}
