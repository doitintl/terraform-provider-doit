package provider

import (
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The JSON-form helpers (testCCV2ReqConfig, testCCV2ReqJSON, testCCV2ReqDecode,
// assertCCV2ReqEqualJSON) are shared with
// cloudconnect_v2_aws_requirements_internal_test.go.

const testBillingV2AwsReqPath = "/onboarding/v2/billing/aws/requirements"

// testBillingV2AwsReqResponse is the spec example, with escaped quotes in the
// documents so that a mapping that re-encodes or normalizes them fails.
const testBillingV2AwsReqResponse = `{
  "roleName": "doitintl_cmp",
  "rolePath": "/",
  "roleDescription": "DoiT International SaaS Console",
  "externalId": "EXAMPLECUSTOMERID",
  "trustPolicyDocument": "{\"Version\":\"2012-10-17\",\"Statement\":[{\"Sid\":\"Management\",\"Effect\":\"Allow\",\"Principal\":{\"AWS\":[\"arn:aws:iam::068664126052:role/doitintl_cmp_prod\"]},\"Action\":\"sts:AssumeRole\",\"Condition\":{\"StringEquals\":{\"sts:ExternalId\":\"EXAMPLECUSTOMERID\"}}}]}",
  "policies": [
    {
      "name": "doitintl_cmp",
      "path": "/",
      "description": "DoiT billing onboarding permissions, a customer managed policy attached to the role.",
      "document": "{\"Version\":\"2012-10-17\",\"Statement\":[{\"Sid\":\"BillingBucket\",\"Effect\":\"Allow\",\"Action\":[\"s3:ListBucket\"],\"Resource\":\"arn:aws:s3:::example-cur-bucket\"}]}"
    },
    {
      "name": "doitintl_cmp_extra",
      "path": "/doit/",
      "document": "{\"Version\":\"2012-10-17\",\"Statement\":[]}"
    }
  ],
  "export": {
    "defaultVersion": "2.0",
    "s3Encryption": "AES256",
    "dataExport": {
      "table": "COST_AND_USAGE_REPORT",
      "supportedFormats": [
        {"format": "PARQUET", "compression": "PARQUET"},
        {"format": "TEXT_OR_CSV", "compression": "GZIP"}
      ],
      "recommendedFormat": {"format": "PARQUET", "compression": "PARQUET"},
      "overwrite": "OVERWRITE_REPORT",
      "outputType": "CUSTOM",
      "refreshCadence": "SYNCHRONOUS",
      "tableConfigurations": {"TIME_GRANULARITY": "HOURLY", "INCLUDE_RESOURCES": "TRUE"},
      "requiredColumns": ["line_item_usage_account_id", "product", "tags"],
      "recommendedColumns": ["bill_bill_type", "line_item_resource_id", "line_item_usage_account_id", "product", "tags"],
      "s3BucketPolicyDocument": "{\"Version\":\"2012-10-17\",\"Statement\":[{\"Sid\":\"AllowDataExportsToWriteAndCheckPolicy\",\"Effect\":\"Allow\",\"Principal\":{\"Service\":\"bcm-data-exports.amazonaws.com\"}}]}"
    }
  },
  "prerequisites": [
    "Create the IAM role doitintl_cmp at path / with trustPolicyDocument.",
    "Configure s3Bucket with SSE-S3 (AES256) encryption.",
    "Create a Data Export (2.0) writing to s3Bucket."
  ]
}`

func testBillingV2AwsReqSchema(t *testing.T) schema.Schema {
	t.Helper()
	var resp datasource.SchemaResponse
	NewBillingV2AwsRequirementsDataSource().Schema(t.Context(), datasource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if diags := resp.Schema.ValidateImplementation(t.Context()); diags.HasError() {
		t.Fatal(diags)
	}
	return resp.Schema
}

// testBillingV2AwsReqServer answers every request with status and body, and
// records the request bodies.
type testBillingV2AwsReqServer struct {
	*httptest.Server
	calls  atomic.Int32
	bodies chan []byte
}

func newTestBillingV2AwsReqServer(t *testing.T, status int, contentType, body string) *testBillingV2AwsReqServer {
	t.Helper()
	s := &testBillingV2AwsReqServer{bodies: make(chan []byte, 10)}
	s.Server = httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != testBillingV2AwsReqPath || r.URL.RawQuery != "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		if key := r.Header.Get("Idempotency-Key"); key != "" {
			t.Errorf("Idempotency-Key = %q, want none", key)
		}
		reqBody, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		s.bodies <- reqBody
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	return s
}

// testBillingV2AwsReqRead runs Read against server through the provider's
// retry client.
func testBillingV2AwsReqRead(t *testing.T, server *httptest.Server, config tfsdk.Config) datasource.ReadResponse {
	t.Helper()
	ctx := t.Context()
	httpClient := server.Client() // starts the server and sets server.URL
	clients, err := newAPIClientsWithHTTPClient(server.URL, "token", "", "test", "dev", httpClient)
	if err != nil {
		t.Fatal(err)
	}
	d := NewBillingV2AwsRequirementsDataSource()
	var configureResp datasource.ConfigureResponse
	d.(datasource.DataSourceWithConfigure).Configure(ctx, datasource.ConfigureRequest{ProviderData: clients}, &configureResp)
	if configureResp.Diagnostics.HasError() {
		t.Fatal(configureResp.Diagnostics)
	}
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: config.Schema}}
	d.Read(ctx, datasource.ReadRequest{Config: config}, &resp)
	return resp
}

func testBillingV2AwsReqInputs() map[string]attr.Value {
	return map[string]attr.Value{
		"account_id": types.StringValue("123456789012"),
		"s3_bucket":  types.StringValue("example-cur-bucket"),
	}
}

func TestBillingV2AwsRequirementsRead_RequestAndMapping(t *testing.T) {
	s := testBillingV2AwsReqSchema(t)
	server := newTestBillingV2AwsReqServer(t, http.StatusOK, "application/json", testBillingV2AwsReqResponse)
	resp := testBillingV2AwsReqRead(t, server.Server, testCCV2ReqConfig(t, s, testBillingV2AwsReqInputs()))
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if got := server.calls.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
	// Exactly the two inputs: no dryRun, nothing else.
	assertCCV2ReqEqualJSON(t, "request body", testCCV2ReqDecode(t, string(<-server.bodies)),
		testCCV2ReqDecode(t, `{"accountId":"123456789012","s3Bucket":"example-cur-bucket"}`))

	want := map[string]any{
		"account_id":            "123456789012",
		"s3_bucket":             "example-cur-bucket",
		"timeouts":              nil,
		"role_name":             "doitintl_cmp",
		"role_path":             "/",
		"role_description":      "DoiT International SaaS Console",
		"external_id":           "EXAMPLECUSTOMERID",
		"trust_policy_document": `{"Version":"2012-10-17","Statement":[{"Sid":"Management","Effect":"Allow","Principal":{"AWS":["arn:aws:iam::068664126052:role/doitintl_cmp_prod"]},"Action":"sts:AssumeRole","Condition":{"StringEquals":{"sts:ExternalId":"EXAMPLECUSTOMERID"}}}]}`,
		"policies": []any{
			map[string]any{
				"name":        "doitintl_cmp",
				"path":        "/",
				"description": "DoiT billing onboarding permissions, a customer managed policy attached to the role.",
				"document":    `{"Version":"2012-10-17","Statement":[{"Sid":"BillingBucket","Effect":"Allow","Action":["s3:ListBucket"],"Resource":"arn:aws:s3:::example-cur-bucket"}]}`,
			},
			map[string]any{
				"name":        "doitintl_cmp_extra",
				"path":        "/doit/",
				"description": nil,
				"document":    `{"Version":"2012-10-17","Statement":[]}`,
			},
		},
		"export": map[string]any{
			"default_version": "2.0",
			"s3encryption":    "AES256",
			"data_export": map[string]any{
				"table": "COST_AND_USAGE_REPORT",
				"supported_formats": []any{
					map[string]any{"format": "PARQUET", "compression": "PARQUET"},
					map[string]any{"format": "TEXT_OR_CSV", "compression": "GZIP"},
				},
				"recommended_format":       map[string]any{"format": "PARQUET", "compression": "PARQUET"},
				"overwrite":                "OVERWRITE_REPORT",
				"output_type":              "CUSTOM",
				"refresh_cadence":          "SYNCHRONOUS",
				"table_configurations":     map[string]any{"TIME_GRANULARITY": "HOURLY", "INCLUDE_RESOURCES": "TRUE"},
				"required_columns":         []any{"line_item_usage_account_id", "product", "tags"},
				"recommended_columns":      []any{"bill_bill_type", "line_item_resource_id", "line_item_usage_account_id", "product", "tags"},
				"s3bucket_policy_document": `{"Version":"2012-10-17","Statement":[{"Sid":"AllowDataExportsToWriteAndCheckPolicy","Effect":"Allow","Principal":{"Service":"bcm-data-exports.amazonaws.com"}}]}`,
			},
		},
		"prerequisites": []any{
			"Create the IAM role doitintl_cmp at path / with trustPolicyDocument.",
			"Configure s3Bucket with SSE-S3 (AES256) encryption.",
			"Create a Data Export (2.0) writing to s3Bucket.",
		},
	}
	assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), want)
}

// TestBillingV2AwsRequirementsRead_EmptyLists checks that lists and maps the
// API sends empty, null or not at all are [] and {} in state, not null, so they
// can be iterated.
func TestBillingV2AwsRequirementsRead_EmptyLists(t *testing.T) {
	s := testBillingV2AwsReqSchema(t)
	emptyDataExport := map[string]any{
		"table": "COST_AND_USAGE_REPORT", "supported_formats": []any{}, "recommended_format": map[string]any{"format": "PARQUET", "compression": "PARQUET"},
		"overwrite": "OVERWRITE_REPORT", "output_type": "CUSTOM", "refresh_cadence": "SYNCHRONOUS",
		"table_configurations": map[string]any{}, "required_columns": []any{}, "recommended_columns": []any{}, "s3bucket_policy_document": "{}",
	}
	for name, collections := range map[string]string{
		"empty":   `"supportedFormats":[],"tableConfigurations":{},"requiredColumns":[],"recommendedColumns":[]`,
		"null":    `"supportedFormats":null,"tableConfigurations":null,"requiredColumns":null,"recommendedColumns":null`,
		"omitted": ``,
	} {
		t.Run(name, func(t *testing.T) {
			if collections != "" {
				collections += ","
			}
			server := newTestBillingV2AwsReqServer(t, http.StatusOK, "application/json",
				`{"roleName":"doitintl_cmp","rolePath":"/","roleDescription":"D","externalId":"X","trustPolicyDocument":"{}","policies":[],`+
					`"export":{"defaultVersion":"2.0","s3Encryption":"AES256","dataExport":{"table":"COST_AND_USAGE_REPORT",`+collections+
					`"recommendedFormat":{"format":"PARQUET","compression":"PARQUET"},"overwrite":"OVERWRITE_REPORT","outputType":"CUSTOM",`+
					`"refreshCadence":"SYNCHRONOUS","s3BucketPolicyDocument":"{}"}},"prerequisites":[]}`)
			resp := testBillingV2AwsReqRead(t, server.Server, testCCV2ReqConfig(t, s, testBillingV2AwsReqInputs()))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), map[string]any{
				"account_id": "123456789012", "s3_bucket": "example-cur-bucket", "timeouts": nil,
				"role_name": "doitintl_cmp", "role_path": "/", "role_description": "D", "external_id": "X", "trust_policy_document": "{}",
				"policies": []any{}, "prerequisites": []any{},
				"export": map[string]any{"default_version": "2.0", "s3encryption": "AES256", "data_export": emptyDataExport},
			})
		})
	}
}

// TestBillingV2AwsRequirementsRead_MissingExportObjects checks that a response
// without one of the objects the spec requires (the generated model has
// pointers for them) maps it to null instead of failing the read.
func TestBillingV2AwsRequirementsRead_MissingExportObjects(t *testing.T) {
	s := testBillingV2AwsReqSchema(t)
	const base = `{"roleName":"doitintl_cmp","rolePath":"/","roleDescription":"D","externalId":"X","trustPolicyDocument":"{}",` +
		`"policies":[],"prerequisites":[]`
	for _, tc := range []struct {
		name   string
		export string
		want   any
	}{
		{name: "export omitted", export: ``, want: nil},
		{name: "export null", export: `,"export":null`, want: nil},
		{
			name:   "dataExport omitted",
			export: `,"export":{"defaultVersion":"2.0","s3Encryption":"AES256"}`,
			want:   map[string]any{"default_version": "2.0", "s3encryption": "AES256", "data_export": nil},
		},
		{
			name: "recommendedFormat omitted",
			export: `,"export":{"defaultVersion":"2.0","s3Encryption":"AES256","dataExport":{"table":"T",` +
				`"supportedFormats":[{"format":"PARQUET","compression":"PARQUET"}],"overwrite":"O","outputType":"C","refreshCadence":"S",` +
				`"tableConfigurations":{"K":"V"},"requiredColumns":["c"],"s3BucketPolicyDocument":"{}"}}`,
			want: map[string]any{"default_version": "2.0", "s3encryption": "AES256", "data_export": map[string]any{
				"table": "T", "supported_formats": []any{map[string]any{"format": "PARQUET", "compression": "PARQUET"}},
				"recommended_format": nil, "overwrite": "O", "output_type": "C", "refresh_cadence": "S",
				"table_configurations": map[string]any{"K": "V"}, "required_columns": []any{"c"}, "recommended_columns": []any{}, "s3bucket_policy_document": "{}",
			}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestBillingV2AwsReqServer(t, http.StatusOK, "application/json", base+tc.export+`}`)
			resp := testBillingV2AwsReqRead(t, server.Server, testCCV2ReqConfig(t, s, testBillingV2AwsReqInputs()))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), map[string]any{
				"account_id": "123456789012", "s3_bucket": "example-cur-bucket", "timeouts": nil,
				"role_name": "doitintl_cmp", "role_path": "/", "role_description": "D", "external_id": "X", "trust_policy_document": "{}",
				"policies": []any{}, "prerequisites": []any{}, "export": tc.want,
			})
		})
	}
}

func TestBillingV2AwsRequirementsRead_Errors(t *testing.T) {
	s := testBillingV2AwsReqSchema(t)
	for _, tc := range []struct {
		name        string
		status      int
		contentType string
		body        string
		want        []string
	}{
		{
			name:        "customer type unsupported",
			status:      http.StatusForbidden,
			contentType: "application/problem+json",
			body: `{"type":"https://developer.doit.com/errors/onboarding.billing_customer_type_unsupported",` +
				`"title":"This customer type cannot onboard AWS billing through the API","status":403,` +
				`"detail":"Customers of a reseller or distributor onboard AWS billing in the console.",` +
				`"instance":"https://api.doit.com/requests/req_1","code":"onboarding.billing_customer_type_unsupported","retryable":false,` +
				`"details":[{"issue":"mts_customer"}]}`,
			want: []string{
				"Could not resolve the AWS billing onboarding requirements: This customer type cannot onboard AWS billing through the API (HTTP 403, onboarding.billing_customer_type_unsupported).",
				"Customers of a reseller or distributor onboard AWS billing in the console.",
				"Request ID: req_1",
			},
		},
		{
			name:        "validation failed",
			status:      http.StatusBadRequest,
			contentType: "application/problem+json",
			body: `{"type":"https://developer.doit.com/errors/validation_failed","title":"The request body or parameters failed validation",` +
				`"status":400,"detail":"accountId must be a 12-digit AWS account ID.",` +
				`"instance":"https://api.doit.com/requests/req_2","code":"validation_failed","retryable":false,` +
				`"details":[{"field":"accountId","issue":"invalid_format"}]}`,
			want: []string{
				"(HTTP 400, validation_failed)",
				"accountId must be a 12-digit AWS account ID.",
				"- accountId: invalid_format",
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
			server := newTestBillingV2AwsReqServer(t, tc.status, tc.contentType, tc.body)
			resp := testBillingV2AwsReqRead(t, server.Server, testCCV2ReqConfig(t, s, testBillingV2AwsReqInputs()))
			if got := resp.Diagnostics.ErrorsCount(); got != 1 {
				t.Fatalf("errors = %d, want 1: %v", got, resp.Diagnostics)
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

// TestBillingV2AwsRequirementsRead_UnknownConfig checks the defensive guard:
// no request, every result unknown, the inputs as configured.
func TestBillingV2AwsRequirementsRead_UnknownConfig(t *testing.T) {
	s := testBillingV2AwsReqSchema(t)
	results := map[string]any{
		"role_name": testCCV2ReqUnknown, "role_path": testCCV2ReqUnknown, "role_description": testCCV2ReqUnknown,
		"external_id": testCCV2ReqUnknown, "trust_policy_document": testCCV2ReqUnknown,
		"policies": testCCV2ReqUnknown, "export": testCCV2ReqUnknown, "prerequisites": testCCV2ReqUnknown,
	}
	unknownTimeouts := timeouts.Value{Object: types.ObjectValueMust(
		map[string]attr.Type{"read": types.StringType},
		map[string]attr.Value{"read": types.StringUnknown()})}
	for _, tc := range []struct {
		name   string
		config map[string]attr.Value
		inputs map[string]any
	}{
		{
			name:   "unknown account_id",
			config: map[string]attr.Value{"account_id": types.StringUnknown(), "s3_bucket": types.StringValue("example-cur-bucket")},
			inputs: map[string]any{"account_id": testCCV2ReqUnknown, "s3_bucket": "example-cur-bucket", "timeouts": nil},
		},
		{
			name:   "unknown s3_bucket",
			config: map[string]attr.Value{"account_id": types.StringValue("123456789012"), "s3_bucket": types.StringUnknown()},
			inputs: map[string]any{"account_id": "123456789012", "s3_bucket": testCCV2ReqUnknown, "timeouts": nil},
		},
		{
			name: "only timeouts unknown",
			config: map[string]attr.Value{
				"account_id": types.StringValue("123456789012"),
				"s3_bucket":  types.StringValue("example-cur-bucket"),
				"timeouts":   unknownTimeouts,
			},
			inputs: map[string]any{"account_id": "123456789012", "s3_bucket": "example-cur-bucket", "timeouts": map[string]any{"read": testCCV2ReqUnknown}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestBillingV2AwsReqServer(t, http.StatusOK, "application/json", testBillingV2AwsReqResponse)
			resp := testBillingV2AwsReqRead(t, server.Server, testCCV2ReqConfig(t, s, tc.config))
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if got := server.calls.Load(); got != 0 {
				t.Fatalf("requests = %d, want 0", got)
			}
			want := map[string]any{}
			maps.Copy(want, results)
			maps.Copy(want, tc.inputs)
			assertCCV2ReqEqualJSON(t, "state", testCCV2ReqJSON(t, resp.State.Raw), want)
		})
	}
}

func TestBillingV2AwsRequirementsSchema_Attributes(t *testing.T) {
	s := testBillingV2AwsReqSchema(t)
	for name, want := range map[string]struct{ required, optional, computed bool }{
		"account_id":            {required: true},
		"s3_bucket":             {required: true},
		"role_name":             {computed: true},
		"role_path":             {computed: true},
		"role_description":      {computed: true},
		"external_id":           {computed: true},
		"trust_policy_document": {computed: true},
		"policies":              {computed: true},
		"export":                {computed: true},
		"prerequisites":         {computed: true},
		"timeouts":              {optional: true},
	} {
		a, ok := s.Attributes[name]
		if !ok {
			t.Errorf("%s: missing", name)
			continue
		}
		if a.IsRequired() != want.required || a.IsOptional() != want.optional || a.IsComputed() != want.computed {
			t.Errorf("%s: required=%v optional=%v computed=%v, want %+v", name, a.IsRequired(), a.IsOptional(), a.IsComputed(), want)
		}
	}
	if got, want := len(s.Attributes), 11; got != want {
		t.Errorf("attributes = %d, want %d", got, want)
	}

	policies, ok := s.Attributes["policies"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("policies is %T", s.Attributes["policies"])
	}
	if got := policies.NestedObject.Attributes["name"].GetDescription(); strings.Contains(got, "suffix") {
		t.Errorf("policies.name description %q describes a suffix; billing policy names are exact", got)
	}
	if _, ok := policies.NestedObject.Attributes["path"]; !ok {
		t.Error("policies.path: missing")
	}
}

// TestBillingV2AwsRequirementsSchema_ExportDescriptions checks the statements
// the export descriptions make that the API documents: what DoiT enforces,
// that required_columns is a minimum and recommended_columns includes it, and that the bucket policy is merged
// into an existing one.
func TestBillingV2AwsRequirementsSchema_ExportDescriptions(t *testing.T) {
	s := testBillingV2AwsReqSchema(t)
	export, ok := s.Attributes["export"].(schema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("export is %T", s.Attributes["export"])
	}
	dataExport, ok := export.Attributes["data_export"].(schema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("export.data_export is %T", export.Attributes["data_export"])
	}
	for _, tc := range []struct {
		path        string
		description string
		want        []string
	}{
		{"export.s3encryption", export.Attributes["s3encryption"].GetMarkdownDescription(), []string{"`AES256`", "sse_algorithm"}},
		{"export.data_export", export.Attributes["data_export"].GetMarkdownDescription(),
			[]string{"enforces only `supported_formats` and `required_columns`", "`recommended_columns` among them", "recommendations"}},
		{"export.data_export.required_columns", dataExport.Attributes["required_columns"].GetMarkdownDescription(),
			[]string{"at least", "more columns are allowed", "minimum", "Select `recommended_columns` instead"}},
		{"export.data_export.recommended_columns", dataExport.Attributes["recommended_columns"].GetMarkdownDescription(),
			[]string{"`query_statement`", "includes every column of `required_columns`", "`table_configurations`", "`INCLUDE_RESOURCES`", "is safe"}},
		{"export.data_export.s3bucket_policy_document", dataExport.Attributes["s3bucket_policy_document"].GetMarkdownDescription(),
			[]string{"`aws_s3_bucket_policy`", "merge its `Statement`"}},
	} {
		for _, want := range tc.want {
			if !strings.Contains(tc.description, want) {
				t.Errorf("%s description %q does not contain %q", tc.path, tc.description, want)
			}
		}
	}
	// The generated descriptions are written for API clients; every
	// attribute below export gets one that names the aws provider argument.
	for name, a := range dataExport.Attributes {
		if a.GetDescription() == "" {
			t.Errorf("export.data_export.%s has no description", name)
		}
	}
}

// TestBillingV2AwsRequirementsSchema_Validators checks the plan-time
// validators built from the spec's patterns.
func TestBillingV2AwsRequirementsSchema_Validators(t *testing.T) {
	s := testBillingV2AwsReqSchema(t)
	for _, tc := range []struct {
		attribute string
		value     types.String
		valid     bool
	}{
		{"account_id", types.StringValue("123456789012"), true},
		{"account_id", types.StringValue("000000000000"), true},
		{"account_id", types.StringValue("12345678901"), false},
		{"account_id", types.StringValue("1234567890123"), false},
		{"account_id", types.StringValue("12345678901a"), false},
		{"account_id", types.StringValue(" 123456789012"), false},
		{"account_id", types.StringValue(""), false},
		{"account_id", types.StringNull(), true},
		{"account_id", types.StringUnknown(), true},

		{"s3_bucket", types.StringValue("example-cur-bucket"), true},
		{"s3_bucket", types.StringValue("a.b-c"), true},
		{"s3_bucket", types.StringValue("abc"), true},
		{"s3_bucket", types.StringValue("1-2"), true},
		{"s3_bucket", types.StringValue(strings.Repeat("a", 63)), true},
		{"s3_bucket", types.StringValue("ab"), false},
		{"s3_bucket", types.StringValue(strings.Repeat("a", 64)), false},
		{"s3_bucket", types.StringValue("a..b"), false},
		{"s3_bucket", types.StringValue("-abc"), false},
		{"s3_bucket", types.StringValue("abc-"), false},
		{"s3_bucket", types.StringValue(".abc"), false},
		{"s3_bucket", types.StringValue("abc."), false},
		{"s3_bucket", types.StringValue("Example"), false},
		{"s3_bucket", types.StringValue("a_b_c"), false},
		{"s3_bucket", types.StringNull(), true},
		{"s3_bucket", types.StringUnknown(), true},
	} {
		t.Run(tc.attribute+"/"+tc.value.String(), func(t *testing.T) {
			a, ok := s.Attributes[tc.attribute].(schema.StringAttribute)
			if !ok {
				t.Fatalf("%s is %T", tc.attribute, s.Attributes[tc.attribute])
			}
			req := validator.StringRequest{Path: path.Root(tc.attribute), ConfigValue: tc.value}
			var resp validator.StringResponse
			for _, v := range a.Validators {
				v.ValidateString(t.Context(), req, &resp)
			}
			if got := !resp.Diagnostics.HasError(); got != tc.valid {
				t.Errorf("valid = %v, want %v: %v", got, tc.valid, resp.Diagnostics)
			}
		})
	}
}
