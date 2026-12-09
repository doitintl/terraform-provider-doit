package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
)

// readDimensionHelper runs doit_dimension's Read for the given type and id
// against a server that answers the lookup with body, and returns the state.
func readDimensionHelper(t *testing.T, typ, id, body string) (dimensionDataSourceModel, datasource.ReadResponse) {
	t.Helper()
	ctx := t.Context()

	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("type"); got != typ {
			t.Errorf("request type = %q, want the configured %q", got, typ)
		}
		if got := r.URL.Query().Get("id"); got != id {
			t.Errorf("request id = %q, want the configured %q", got, id)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	httpClient := server.Client()
	client, err := models.NewClientWithResponses(server.URL, models.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatalf("creating client: %v", err)
	}

	ds := NewDimensionDataSource()
	var configureResp datasource.ConfigureResponse
	ds.(datasource.DataSourceWithConfigure).Configure(ctx, datasource.ConfigureRequest{ProviderData: &apiClients{v1: client}}, &configureResp)
	if configureResp.Diagnostics.HasError() {
		t.Fatalf("configuring data source: %v", configureResp.Diagnostics)
	}

	var schemaResp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	if diags := schemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("schema validation: %v", diags)
	}

	attrTypes := map[string]tftypes.Type{}
	values := map[string]tftypes.Value{}
	for name, attribute := range schemaResp.Schema.Attributes {
		tfType := attribute.GetType().TerraformType(ctx)
		attrTypes[name] = tfType
		values[name] = tftypes.NewValue(tfType, nil)
	}
	values["type"] = tftypes.NewValue(tftypes.String, typ)
	values["id"] = tftypes.NewValue(tftypes.String, id)

	config := tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(tftypes.Object{AttributeTypes: attrTypes}, values),
	}
	readResp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	ds.Read(ctx, datasource.ReadRequest{Config: config}, &readResp)

	var model dimensionDataSourceModel
	if !readResp.Diagnostics.HasError() && !readResp.State.Raw.IsNull() {
		if diags := readResp.State.Get(ctx, &model); diags.HasError() {
			t.Fatalf("getting state: %v", diags)
		}
	}
	return model, readResp
}

// type and id are the inputs of the lookup, so the state must hold the values
// that were configured, whichever spelling the API answers with and whether
// or not the response carries a type (the response schema makes it optional).
func TestDimensionDataSourceKeepsConfiguredTypeAndID(t *testing.T) {
	t.Parallel()

	const groupID = "grp-1"
	type pair struct{ typ, id string }
	configs := []pair{
		{"attribution", "attribution"},
		{"allocation_rule", "allocation_rule"},
		{"attribution_group", groupID},
		{"allocation", groupID},
		{"fixed", "cloud_provider"},
		{"label", "attribution"}, // a label whose key is the legacy type name
	}
	// What the API answers for each configured pair. The lookup resolves the
	// legacy and the new spelling to the same object.
	answers := func(c pair) map[string]pair {
		switch c.typ {
		case "attribution", "allocation_rule":
			return map[string]pair{
				"legacy": {"attribution", "attribution"},
				"new":    {"allocation_rule", "allocation_rule"},
			}
		case "attribution_group", "allocation":
			return map[string]pair{
				"legacy": {"attribution_group", groupID},
				"new":    {"allocation", groupID},
			}
		default:
			return map[string]pair{"as sent": {c.typ, c.id}}
		}
	}

	for _, config := range configs {
		for answerName, answer := range answers(config) {
			for _, withType := range []bool{true, false} {
				name := fmt.Sprintf("%s/%s, API %s, type in response %t", config.typ, config.id, answerName, withType)
				t.Run(name, func(t *testing.T) {
					t.Parallel()

					body := fmt.Sprintf(`{"id": %q, "label": "L"`, answer.id)
					if withType {
						body += fmt.Sprintf(`, "type": %q`, answer.typ)
					}
					body += "}"

					state, resp := readDimensionHelper(t, config.typ, config.id, body)
					if resp.Diagnostics.HasError() {
						t.Fatalf("Read: %v", resp.Diagnostics)
					}
					if got := state.Type.ValueString(); got != config.typ {
						t.Errorf("type = %q, want the configured %q", got, config.typ)
					}
					if got := state.Id.ValueString(); got != config.id {
						t.Errorf("id = %q, want the configured %q", got, config.id)
					}
				})
			}
		}
	}
}
