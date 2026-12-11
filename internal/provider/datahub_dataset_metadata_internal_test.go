package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_datahub_dataset"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_datahub_datasets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_datahub_dataset"
)

// Expected lists are built from the generated constructors, not from the code
// under test.
func wantResourceDimensions(t *testing.T, dims ...[2]string) types.List {
	t.Helper()
	ctx := t.Context()
	values := make([]attr.Value, 0, len(dims))
	for _, d := range dims {
		values = append(values, resource_datahub_dataset.NewDimensionsValueMust(
			resource_datahub_dataset.DimensionsValue{}.AttributeTypes(ctx),
			map[string]attr.Value{"key": types.StringValue(d[0]), "type": types.StringValue(d[1])}))
	}
	return types.ListValueMust(resource_datahub_dataset.DimensionsValue{}.Type(ctx), values)
}

func wantResourceMetrics(t *testing.T, metrics ...struct {
	key   string
	count int64
}) types.List {
	t.Helper()
	ctx := t.Context()
	values := make([]attr.Value, 0, len(metrics))
	for _, m := range metrics {
		values = append(values, resource_datahub_dataset.NewMetricsValueMust(
			resource_datahub_dataset.MetricsValue{}.AttributeTypes(ctx),
			map[string]attr.Value{"key": types.StringValue(m.key), "count": types.Int64Value(m.count)}))
	}
	return types.ListValueMust(resource_datahub_dataset.MetricsValue{}.Type(ctx), values)
}

type metricSpec = struct {
	key   string
	count int64
}

func TestMapDatahubDatasetToModel_DimensionsAndMetrics(t *testing.T) {
	tests := []struct {
		name        string
		dimensions  []datahubDimension
		metrics     []datahubMetric
		wantDims    func(t *testing.T) types.List
		wantMetrics func(t *testing.T) types.List
	}{
		{
			name:        "absent gives empty lists, not null",
			wantDims:    func(t *testing.T) types.List { return wantResourceDimensions(t) },
			wantMetrics: func(t *testing.T) types.List { return wantResourceMetrics(t) },
		},
		{
			name:        "empty gives empty lists",
			dimensions:  []datahubDimension{},
			metrics:     []datahubMetric{},
			wantDims:    func(t *testing.T) types.List { return wantResourceDimensions(t) },
			wantMetrics: func(t *testing.T) types.List { return wantResourceMetrics(t) },
		},
		{
			name:        "one entry each, fields not swapped",
			dimensions:  []datahubDimension{{Key: "service", Type: "label"}},
			metrics:     []datahubMetric{{Key: "active_users", Count: 1500}},
			wantDims:    func(t *testing.T) types.List { return wantResourceDimensions(t, [2]string{"service", "label"}) },
			wantMetrics: func(t *testing.T) types.List { return wantResourceMetrics(t, metricSpec{"active_users", 1500}) },
		},
		{
			name:       "several entries keep their order",
			dimensions: []datahubDimension{{Key: "b", Type: "fixed"}, {Key: "a", Type: "system_label"}, {Key: "c", Type: "project_label"}},
			metrics:    []datahubMetric{{Key: "cost", Count: 3}, {Key: "usage", Count: 0}},
			wantDims: func(t *testing.T) types.List {
				return wantResourceDimensions(t, [2]string{"b", "fixed"}, [2]string{"a", "system_label"}, [2]string{"c", "project_label"})
			},
			wantMetrics: func(t *testing.T) types.List {
				return wantResourceMetrics(t, metricSpec{"cost", 3}, metricSpec{"usage", 0})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var state datahubDatasetResourceModel
			name := "n"
			diags := mapDatahubDatasetToModel(t.Context(), datahubDatasetFields{Name: &name, Dimensions: tt.dimensions, Metrics: tt.metrics}, &state)
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if want := tt.wantDims(t); !state.Dimensions.Equal(want) {
				t.Errorf("Dimensions = %v, want %v", state.Dimensions, want)
			}
			if want := tt.wantMetrics(t); !state.Metrics.Equal(want) {
				t.Errorf("Metrics = %v, want %v", state.Metrics, want)
			}
		})
	}
}

// TestOverlayDatahubDatasetComputedFields_DimensionsAndMetrics: both are
// computed-only, so the overlay always takes the API's value. A create response
// has none, which gives empty lists; a stale known plan value never survives.
func TestOverlayDatahubDatasetComputedFields_DimensionsAndMetrics(t *testing.T) {
	ctx := t.Context()
	dimType := resource_datahub_dataset.DimensionsValue{}.Type(ctx)
	metType := resource_datahub_dataset.MetricsValue{}.Type(ctx)
	tests := []struct {
		name        string
		planDims    types.List
		planMetrics types.List
		api         datahubDatasetFields
		wantDims    types.List
		wantMetrics types.List
	}{
		{
			name:     "create: unknown plan, no fields in the response",
			planDims: types.ListUnknown(dimType), planMetrics: types.ListUnknown(metType),
			wantDims: wantResourceDimensions(t), wantMetrics: wantResourceMetrics(t),
		},
		{
			name:     "update: unknown plan resolves from the response",
			planDims: types.ListUnknown(dimType), planMetrics: types.ListUnknown(metType),
			api: datahubDatasetFields{
				Dimensions: []datahubDimension{{Key: "service", Type: "label"}},
				Metrics:    []datahubMetric{{Key: "cost", Count: 7}},
			},
			wantDims:    wantResourceDimensions(t, [2]string{"service", "label"}),
			wantMetrics: wantResourceMetrics(t, metricSpec{"cost", 7}),
		},
		{
			name:     "known stored plan is replaced by the response",
			planDims: wantResourceDimensions(t, [2]string{"old", "fixed"}), planMetrics: wantResourceMetrics(t, metricSpec{"old", 1}),
			api: datahubDatasetFields{
				Dimensions: []datahubDimension{{Key: "new", Type: "label"}},
				Metrics:    []datahubMetric{{Key: "new", Count: 2}},
			},
			wantDims:    wantResourceDimensions(t, [2]string{"new", "label"}),
			wantMetrics: wantResourceMetrics(t, metricSpec{"new", 2}),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name := "n"
			tt.api.Name = &name
			plan := datahubModel(resource_datahub_dataset.DatahubDatasetModel{
				Name: types.StringValue("n"), Dimensions: tt.planDims, Metrics: tt.planMetrics,
			})
			if diags := overlayDatahubDatasetComputedFields(ctx, tt.api, &plan); diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if !plan.Dimensions.Equal(tt.wantDims) {
				t.Errorf("Dimensions = %v, want %v", plan.Dimensions, tt.wantDims)
			}
			if !plan.Metrics.Equal(tt.wantMetrics) {
				t.Errorf("Metrics = %v, want %v", plan.Metrics, tt.wantMetrics)
			}
		})
	}
}

// TestDatahubDatasetResource_ModifyPlan_DimensionsAndMetricsVolatile: an update
// that only clears an attribute plans the stored lists, which the PATCH response
// may change. ModifyPlan has to plan them unknown, as it does for records.
func TestDatahubDatasetResource_ModifyPlan_DimensionsAndMetricsVolatile(t *testing.T) {
	ctx := t.Context()
	r := &datahubDatasetResource{}
	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)
	s := schemaResp.Schema

	timeoutsAttrTypes := s.Attributes["timeouts"].GetType().(timeouts.Type).AttrTypes //nolint:forcetypeassert // schema is fixed
	model := func(description string) datahubDatasetResourceModel {
		return datahubDatasetResourceModel{
			Name:             types.StringValue("n"),
			Description:      types.StringValue(description),
			DisplayName:      types.StringNull(),
			LogoName:         types.StringNull(),
			AnomalyDetection: types.BoolValue(false),
			Records:          types.Int64Value(5),
			UpdatedBy:        types.StringValue("u"),
			LastUpdated:      types.StringValue("t"),
			Dimensions:       wantResourceDimensions(t, [2]string{"service", "label"}),
			Metrics:          wantResourceMetrics(t, metricSpec{"cost", 7}),
			Timeouts:         timeouts.Value{Object: types.ObjectNull(timeoutsAttrTypes)},
		}
	}
	rawOf := func(m datahubDatasetResourceModel) tftypes.Value {
		st := tfsdk.State{Schema: s}
		if d := st.Set(ctx, &m); d.HasError() {
			t.Fatalf("building state: %v", d)
		}
		return st.Raw
	}
	stored := rawOf(model("d"))
	cleared := rawOf(model("")) // clear-only update: only description differs, computed values keep their stored values

	tests := []struct {
		name         string
		plan         tftypes.Value
		wantUnknown  bool
		wantUnchaged bool
	}{
		{"clear-only update", cleared, true, false},
		{"no change", stored, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := resource.ModifyPlanRequest{
				State: tfsdk.State{Schema: s, Raw: stored},
				Plan:  tfsdk.Plan{Schema: s, Raw: tt.plan},
			}
			resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: tt.plan.Copy()}}
			r.ModifyPlan(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			for _, p := range []string{"dimensions", "metrics", "records"} {
				var v attr.Value
				if d := resp.Plan.GetAttribute(ctx, path.Root(p), &v); d.HasError() {
					t.Fatalf("reading %s: %v", p, d)
				}
				if v.IsUnknown() != tt.wantUnknown {
					t.Errorf("%s unknown = %v, want %v", p, v.IsUnknown(), tt.wantUnknown)
				}
			}
			if tt.wantUnchaged && !resp.Plan.Raw.Equal(stored) {
				t.Errorf("plan changed on a plan without changes")
			}
		})
	}
}

// --- data sources -----------------------------------------------------------

const datahubDatasetJSONWithMetadata = `{
  "name": "ds1", "description": "d", "records": 4,
  "dimensions": [{"type": "label", "key": "service"}, {"type": "fixed", "key": "region"}],
  "metrics": [{"key": "active_users", "count": 1500}, {"key": "cost", "count": 0}]
}`

func newDatahubTestClient(t *testing.T, handler http.HandlerFunc) (*models.ClientWithResponses, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		handler(w, r)
	}))
	httpClient := server.Client() // starts the server; URL is set after this call
	client, err := models.NewClientWithResponses(server.URL, models.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatalf("creating client: %v", err)
	}
	return client, &requests
}

func readDatahubDatasetDataSource(t *testing.T, client *models.ClientWithResponses, name tftypes.Value) (datasource.ReadResponse, datahubDatasetDataSourceModel) {
	t.Helper()
	ctx := t.Context()
	ds := &datahubDatasetDataSource{client: client}
	schemaResp := &datasource.SchemaResponse{}
	ds.Schema(ctx, datasource.SchemaRequest{}, schemaResp)

	attrTypes := map[string]tftypes.Type{}
	values := map[string]tftypes.Value{}
	for n, a := range schemaResp.Schema.Attributes {
		attrTypes[n] = a.GetType().TerraformType(ctx)
		values[n] = tftypes.NewValue(attrTypes[n], nil)
	}
	values["name"] = name
	config := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tftypes.Object{AttributeTypes: attrTypes}, values)}

	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	ds.Read(ctx, datasource.ReadRequest{Config: config}, &resp)
	var data datahubDatasetDataSourceModel
	if !resp.Diagnostics.HasError() {
		if d := resp.State.Get(ctx, &data); d.HasError() {
			t.Fatalf("reading state: %v", d)
		}
	}
	return resp, data
}

func TestDatahubDatasetDataSource_Read_DimensionsAndMetrics(t *testing.T) {
	ctx := t.Context()
	tests := []struct {
		name     string
		body     string
		wantDims []datasource_datahub_dataset.DimensionsValue
		wantMet  []datasource_datahub_dataset.MetricsValue
	}{
		{
			name: "materialized",
			body: datahubDatasetJSONWithMetadata,
			wantDims: []datasource_datahub_dataset.DimensionsValue{
				datasource_datahub_dataset.NewDimensionsValueMust(datasource_datahub_dataset.DimensionsValue{}.AttributeTypes(ctx), map[string]attr.Value{"key": types.StringValue("service"), "type": types.StringValue("label")}),
				datasource_datahub_dataset.NewDimensionsValueMust(datasource_datahub_dataset.DimensionsValue{}.AttributeTypes(ctx), map[string]attr.Value{"key": types.StringValue("region"), "type": types.StringValue("fixed")}),
			},
			wantMet: []datasource_datahub_dataset.MetricsValue{
				datasource_datahub_dataset.NewMetricsValueMust(datasource_datahub_dataset.MetricsValue{}.AttributeTypes(ctx), map[string]attr.Value{"key": types.StringValue("active_users"), "count": types.Int64Value(1500)}),
				datasource_datahub_dataset.NewMetricsValueMust(datasource_datahub_dataset.MetricsValue{}.AttributeTypes(ctx), map[string]attr.Value{"key": types.StringValue("cost"), "count": types.Int64Value(0)}),
			},
		},
		{name: "absent in the response", body: `{"name": "ds1"}`, wantDims: []datasource_datahub_dataset.DimensionsValue{}, wantMet: []datasource_datahub_dataset.MetricsValue{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := newDatahubTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.body))
			})
			resp, data := readDatahubDatasetDataSource(t, client, tftypes.NewValue(tftypes.String, "ds1"))
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			wantDims := types.ListValueMust(datasource_datahub_dataset.DimensionsValue{}.Type(ctx), toAttrValues(tt.wantDims))
			wantMet := types.ListValueMust(datasource_datahub_dataset.MetricsValue{}.Type(ctx), toAttrValues(tt.wantMet))
			if !data.Dimensions.Equal(wantDims) {
				t.Errorf("Dimensions = %v, want %v", data.Dimensions, wantDims)
			}
			if !data.Metrics.Equal(wantMet) {
				t.Errorf("Metrics = %v, want %v", data.Metrics, wantMet)
			}
		})
	}
}

func toAttrValues[V attr.Value](in []V) []attr.Value {
	out := make([]attr.Value, 0, len(in))
	for _, v := range in {
		out = append(out, v)
	}
	return out
}

// TestDatahubDatasetDataSource_Read_UnknownName: a read of an unknown name
// makes no request and plans every API-derived value, the lists included, unknown.
func TestDatahubDatasetDataSource_Read_UnknownName(t *testing.T) {
	client, requests := newDatahubTestClient(t, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
	})
	resp, data := readDatahubDatasetDataSource(t, client, tftypes.NewValue(tftypes.String, tftypes.UnknownValue))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
	if !data.Dimensions.IsUnknown() || !data.Metrics.IsUnknown() {
		t.Errorf("dimensions/metrics = %v / %v, want unknown", data.Dimensions, data.Metrics)
	}
}

func TestDatahubDatasetsDataSource_Read_DimensionsAndMetrics(t *testing.T) {
	ctx := t.Context()
	client, _ := newDatahubTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var one, none map[string]any
		_ = json.Unmarshal([]byte(datahubDatasetJSONWithMetadata), &one)
		none = map[string]any{"name": "ds2"}
		_ = json.NewEncoder(w).Encode(map[string]any{"datasets": []any{one, none}})
	})

	ds := &datahubDatasetsDataSource{client: client}
	schemaResp := &datasource.SchemaResponse{}
	ds.Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	attrTypes := map[string]tftypes.Type{}
	values := map[string]tftypes.Value{}
	for n, a := range schemaResp.Schema.Attributes {
		attrTypes[n] = a.GetType().TerraformType(ctx)
		values[n] = tftypes.NewValue(attrTypes[n], nil)
	}
	config := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tftypes.Object{AttributeTypes: attrTypes}, values)}
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	ds.Read(ctx, datasource.ReadRequest{Config: config}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	var data datahubDatasetsDataSourceModel
	if d := resp.State.Get(ctx, &data); d.HasError() {
		t.Fatalf("reading state: %v", d)
	}

	var items []datasource_datahub_datasets.DatasetsValue
	if d := data.Datasets.ElementsAs(ctx, &items, false); d.HasError() || len(items) != 2 {
		t.Fatalf("datasets = %v (%v), want 2 items", data.Datasets, d)
	}

	dimAttrs := datasource_datahub_datasets.DimensionsValue{}.AttributeTypes(ctx)
	metAttrs := datasource_datahub_datasets.MetricsValue{}.AttributeTypes(ctx)
	dim := func(k, ty string) attr.Value {
		return datasource_datahub_datasets.NewDimensionsValueMust(dimAttrs, map[string]attr.Value{"key": types.StringValue(k), "type": types.StringValue(ty)})
	}
	met := func(k string, c int64) attr.Value {
		return datasource_datahub_datasets.NewMetricsValueMust(metAttrs, map[string]attr.Value{"key": types.StringValue(k), "count": types.Int64Value(c)})
	}
	dimType := datasource_datahub_datasets.DimensionsValue{}.Type(ctx)
	metType := datasource_datahub_datasets.MetricsValue{}.Type(ctx)
	want := []struct {
		dims, mets types.List
	}{
		{
			types.ListValueMust(dimType, []attr.Value{dim("service", "label"), dim("region", "fixed")}),
			types.ListValueMust(metType, []attr.Value{met("active_users", 1500), met("cost", 0)}),
		},
		{types.ListValueMust(dimType, []attr.Value{}), types.ListValueMust(metType, []attr.Value{})},
	}
	for i, w := range want {
		if !items[i].Dimensions.Equal(w.dims) {
			t.Errorf("dataset %d dimensions = %v, want %v", i, items[i].Dimensions, w.dims)
		}
		if !items[i].Metrics.Equal(w.mets) {
			t.Errorf("dataset %d metrics = %v, want %v", i, items[i].Metrics, w.mets)
		}
	}
}
