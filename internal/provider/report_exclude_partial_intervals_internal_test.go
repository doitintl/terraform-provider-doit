package provider

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Read maps an omitted API value of config.exclude_partial_intervals to false, the
// API's default, not null: a configured false must read back as false. Both mappers
// read the same response.
func TestMapReportToModel_ExcludePartialIntervals(t *testing.T) {
	ctx := t.Context()

	tests := []struct {
		name string
		api  *bool
		want bool
	}{
		{name: "true", api: new(true), want: true},
		{name: "false", api: new(false), want: false},
		{name: "omitted by the API is the default", api: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &models.ExternalReport{Config: &models.ExternalConfig{ExcludePartialIntervals: tt.api}}

			state := &reportResourceModel{}
			if diags := mapReportToModel(ctx, resp, state); diags.HasError() {
				t.Fatalf("mapReportToModel: %v", diags)
			}
			got := state.Config.ExcludePartialIntervals
			if got.IsNull() || got.IsUnknown() || got.ValueBool() != tt.want {
				t.Errorf("resource exclude_partial_intervals = %v, want %v", got, tt.want)
			}

			dsState := &reportDataSourceModel{}
			if diags := (&reportDataSource{}).populateState(ctx, dsState, resp); diags.HasError() {
				t.Fatalf("populateState: %v", diags)
			}
			dsGot := dsState.Config.ExcludePartialIntervals
			if dsGot.IsNull() || dsGot.IsUnknown() || dsGot.ValueBool() != tt.want {
				t.Errorf("data source exclude_partial_intervals = %v, want %v", dsGot, tt.want)
			}
		})
	}
}

// An explicit false has to reach the API: a PATCH that leaves the field out keeps
// the stored value, so false is how removing the attribute switches a console-set
// true off. Null (a data source query that omits it) is left out of the request. The value has a
// schema Default, so it is never unknown at plan time.
func TestToExternalConfig_SendsExcludePartialIntervals(t *testing.T) {
	ctx := t.Context()

	tests := []struct {
		name    string
		exclude types.Bool
		want    *bool
	}{
		{name: "true", exclude: types.BoolValue(true), want: new(true)},
		{name: "false is sent explicitly", exclude: types.BoolValue(false), want: new(false)},
		{name: "null is omitted", exclude: types.BoolNull(), want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfgMap := validCumulativeComparisonConfigMap(ctx, t)
			cfgMap["exclude_partial_intervals"] = tt.exclude
			cfgVal, diags := resource_report.NewConfigValue(resource_report.ConfigValue{}.AttributeTypes(ctx), cfgMap)
			if diags.HasError() {
				t.Fatalf("NewConfigValue: %v", diags)
			}

			query, diags := toExternalConfig(ctx, cfgVal)
			if diags.HasError() {
				t.Fatalf("toExternalConfig: %v", diags)
			}
			write, diags := toExternalConfigWrite(ctx, cfgVal)
			if diags.HasError() {
				t.Fatalf("toExternalConfigWrite: %v", diags)
			}

			for name, got := range map[string]*bool{"query": query.ExcludePartialIntervals, "write": write.ExcludePartialIntervals} {
				switch {
				case tt.want == nil && got != nil:
					t.Errorf("%s: excludePartialIntervals = %v, want it omitted", name, *got)
				case tt.want != nil && (got == nil || *got != *tt.want):
					t.Errorf("%s: excludePartialIntervals = %v, want %v", name, got, *tt.want)
				}
			}

			// The JSON key is what the API sees: present for true and false, absent otherwise.
			raw, err := json.Marshal(write)
			if err != nil {
				t.Fatalf("marshal write config: %v", err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatalf("unmarshal write config: %v", err)
			}
			value, present := fields["excludePartialIntervals"]
			switch {
			case tt.want == nil && present:
				t.Errorf("excludePartialIntervals = %s in the request, want the key omitted", value)
			case tt.want != nil && (!present || string(value) != map[bool]string{true: "true", false: "false"}[*tt.want]):
				t.Errorf("excludePartialIntervals = %s (present=%v), want %v", value, present, *tt.want)
			}
		})
	}
}

// The generated "If omitted, a new report or query uses false and an update keeps
// the current value" sentence is not what the resource does, so the resource, the
// query data source and the report data source replace it.
func TestExcludePartialIntervalsDescriptions(t *testing.T) {
	ctx := t.Context()
	const generatedSentence = "an update keeps the current value"

	if !strings.Contains(resource_report.ReportResourceSchema(ctx).Attributes["config"].(schema.SingleNestedAttribute).Attributes["exclude_partial_intervals"].(schema.BoolAttribute).Description, generatedSentence) {
		t.Fatal("the generated description no longer has the default sentence: update the override")
	}

	var resourceResp resource.SchemaResponse
	(&reportResource{}).Schema(ctx, resource.SchemaRequest{}, &resourceResp)
	resourceAttr := resourceResp.Schema.Attributes["config"].(schema.SingleNestedAttribute).Attributes["exclude_partial_intervals"].(schema.BoolAttribute)

	for name, description := range map[string]string{"description": resourceAttr.Description, "markdown description": resourceAttr.MarkdownDescription} {
		if strings.Contains(description, generatedSentence) {
			t.Errorf("resource %s still has the generated default sentence: %q", name, description)
		}
		if !strings.Contains(description, "removing the attribute") {
			t.Errorf("resource %s does not say what removing the attribute does: %q", name, description)
		}
	}
	// The data sources: the report data source drops the sentence, the query data
	// source replaces it with its own note.
	var dsResp datasource.SchemaResponse
	(&reportDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &dsResp)
	dsAttr := dsResp.Schema.Attributes["config"].(dsschema.SingleNestedAttribute).Attributes["exclude_partial_intervals"].(dsschema.BoolAttribute)
	var queryResp datasource.SchemaResponse
	(&reportQueryDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &queryResp)
	queryAttr := queryResp.Schema.Attributes["config"].(dsschema.SingleNestedAttribute).Attributes["exclude_partial_intervals"].(dsschema.BoolAttribute)
	for name, description := range map[string]string{
		"report data source description": dsAttr.Description, "report data source markdown": dsAttr.MarkdownDescription,
		"query description": queryAttr.Description, "query markdown": queryAttr.MarkdownDescription,
	} {
		if strings.Contains(description, generatedSentence) {
			t.Errorf("%s still has the generated default sentence: %q", name, description)
		}
		if description == "" {
			t.Errorf("%s is empty", name)
		}
	}
	if !strings.HasSuffix(queryAttr.MarkdownDescription, excludePartialIntervalsQueryNote) {
		t.Errorf("query markdown does not end with the query note: %q", queryAttr.MarkdownDescription)
	}
	if want := strings.ReplaceAll(excludePartialIntervalsQueryNote, "`", ""); !strings.HasSuffix(queryAttr.Description, want) {
		t.Errorf("query description does not end with the query note without markdown: %q", queryAttr.Description)
	}

	if want := strings.ReplaceAll(excludePartialIntervalsResourceNote, "`", ""); !strings.HasSuffix(resourceAttr.Description, want) {
		t.Errorf("the plain description does not end with the note without markdown: %q", resourceAttr.Description)
	}
	if !strings.HasSuffix(resourceAttr.MarkdownDescription, excludePartialIntervalsResourceNote) {
		t.Errorf("the markdown description does not end with the note: %q", resourceAttr.MarkdownDescription)
	}
}

// Read maps a nil API value of a defaulted config attribute to its schema default, in
// the resource and the data source mapper.
func TestMapReportToModel_DefaultedAttributesNil(t *testing.T) {
	ctx := t.Context()
	resp := &models.ExternalReport{Config: &models.ExternalConfig{}}

	state := &reportResourceModel{}
	if diags := mapReportToModel(ctx, resp, state); diags.HasError() {
		t.Fatalf("mapReportToModel: %v", diags)
	}
	dsState := &reportDataSourceModel{}
	if diags := (&reportDataSource{}).populateState(ctx, dsState, resp); diags.HasError() {
		t.Fatalf("populateState: %v", diags)
	}

	wantBool := map[string][2]types.Bool{
		"include_subtotals":         {state.Config.IncludeSubtotals, dsState.Config.IncludeSubtotals},
		"exclude_partial_intervals": {state.Config.ExcludePartialIntervals, dsState.Config.ExcludePartialIntervals},
	}
	for name, got := range wantBool {
		for i, v := range got {
			if !v.Equal(types.BoolValue(false)) {
				t.Errorf("%s (mapper %d) = %v, want false", name, i, v)
			}
		}
	}
	wantString := map[string]struct {
		got  [2]types.String
		want string
	}{
		"sort_dimensions":   {[2]types.String{state.Config.SortDimensions, dsState.Config.SortDimensions}, "desc"},
		"sort_groups":       {[2]types.String{state.Config.SortGroups, dsState.Config.SortGroups}, "asc"},
		"limit_aggregation": {[2]types.String{state.Config.LimitAggregation, dsState.Config.LimitAggregation}, "none"},
	}
	for name, c := range wantString {
		for i, v := range c.got {
			if !v.Equal(types.StringValue(c.want)) {
				t.Errorf("%s (mapper %d) = %v, want %q", name, i, v, c.want)
			}
		}
	}
}
