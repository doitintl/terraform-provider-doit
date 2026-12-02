package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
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
	if want := strings.ReplaceAll(excludePartialIntervalsResourceNote, "`", ""); !strings.HasSuffix(resourceAttr.Description, want) {
		t.Errorf("the plain description does not end with the note without markdown: %q", resourceAttr.Description)
	}
	if !strings.HasSuffix(resourceAttr.MarkdownDescription, excludePartialIntervalsResourceNote) {
		t.Errorf("the markdown description does not end with the note: %q", resourceAttr.MarkdownDescription)
	}
}

// excludePartialRaw builds the raw value of a report resource whose config is the
// given value and whose other attributes are null.
func excludePartialRaw(t *testing.T, config tftypes.Value) tftypes.Value {
	t.Helper()
	ctx := t.Context()
	resourceSchema := resource_report.ReportResourceSchema(ctx)
	schemaType := resourceSchema.Type().TerraformType(ctx)
	objType, ok := schemaType.(tftypes.Object)
	if !ok {
		t.Fatalf("expected schema to be tftypes.Object, got %T", schemaType)
	}
	attrValues := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, attrType := range objType.AttributeTypes {
		attrValues[name] = tftypes.NewValue(attrType, nil)
	}
	attrValues["config"] = config
	return tftypes.NewValue(schemaType, attrValues)
}

// excludePartialConfigMap is a stored config with the option set as given.
func excludePartialConfigMap(ctx context.Context, t *testing.T, exclude types.Bool) map[string]attr.Value {
	t.Helper()
	cfgMap := validCumulativeComparisonConfigMap(ctx, t)
	cfgMap["layout"] = types.StringValue("table")
	cfgMap["secondary_time_range"] = resource_report.NewSecondaryTimeRangeValueNull()
	cfgMap["exclude_partial_intervals"] = exclude
	return cfgMap
}

func excludePartialConfigValue(ctx context.Context, t *testing.T, exclude types.Bool) resource_report.ConfigValue {
	t.Helper()
	value, diags := resource_report.NewConfigValue(resource_report.ConfigValue{}.AttributeTypes(ctx), excludePartialConfigMap(ctx, t, exclude))
	if diags.HasError() {
		t.Fatalf("NewConfigValue: %v", diags)
	}
	return value
}

func excludePartialTF(ctx context.Context, t *testing.T, value resource_report.ConfigValue) tftypes.Value {
	t.Helper()
	tfValue, err := value.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("ToTerraformValue: %v", err)
	}
	return tfValue
}

// A report declared without a config block, whose option was turned on in the
// console, must show the switch-off in the plan: the framework applies the schema
// Default below the omitted block, so the plan would otherwise show config as known
// after apply. Every other plan is left to the framework.
func TestPlanExcludePartialIntervalsWhenConfigOmitted(t *testing.T) {
	ctx := t.Context()
	resourceSchema := resource_report.ReportResourceSchema(ctx)
	configType := resource_report.ConfigValue{}.Type(ctx).TerraformType(ctx)

	yes, no := types.BoolValue(true), types.BoolValue(false)
	omitted := tftypes.NewValue(configType, nil)
	unknown := tftypes.NewValue(configType, tftypes.UnknownValue)
	stored := func(exclude types.Bool) tftypes.Value {
		return excludePartialTF(ctx, t, excludePartialConfigValue(ctx, t, exclude))
	}

	tests := []struct {
		name   string
		config tftypes.Value // the configuration's config block
		plan   tftypes.Value // the planned config
		state  *tftypes.Value
		want   tftypes.Value // the planned config afterwards
	}{
		{name: "stored true, plan unknown: the option is planned false", config: omitted, plan: unknown, state: new(stored(yes)), want: stored(no)},
		{name: "stored false: left to the framework", config: omitted, plan: unknown, state: new(stored(no)), want: unknown},
		{name: "stored null: left to the framework", config: omitted, plan: unknown, state: new(stored(types.BoolNull())), want: unknown},
		{name: "stored unknown: left to the framework", config: omitted, plan: unknown, state: new(stored(types.BoolUnknown())), want: unknown},
		{name: "no stored config: left to the framework", config: omitted, plan: unknown, state: new(omitted), want: unknown},
		{name: "plan holds the stored config: nothing to do", config: omitted, plan: stored(yes), state: new(stored(yes)), want: stored(yes)},
		{name: "configured config block: left to the framework", config: stored(no), plan: unknown, state: new(stored(yes)), want: unknown},
		{name: "unknown config block: left to the framework", config: unknown, plan: unknown, state: new(stored(yes)), want: unknown},
		{name: "create: no state", config: omitted, plan: unknown, state: nil, want: unknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateRaw := tftypes.NewValue(resourceSchema.Type().TerraformType(ctx), nil)
			if tt.state != nil {
				stateRaw = excludePartialRaw(t, *tt.state)
			}
			planRaw := excludePartialRaw(t, tt.plan)
			req := resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: resourceSchema, Raw: excludePartialRaw(t, tt.config)},
				Plan:   tfsdk.Plan{Schema: resourceSchema, Raw: planRaw.Copy()},
				State:  tfsdk.State{Schema: resourceSchema, Raw: stateRaw},
			}
			resp := &resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: resourceSchema, Raw: planRaw.Copy()}}

			planExcludePartialIntervalsWhenConfigOmitted(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}

			wantRaw := excludePartialRaw(t, tt.want)
			if !resp.Plan.Raw.Equal(wantRaw) {
				t.Errorf("planned value differs\n got: %v\nwant: %v", resp.Plan.Raw, wantRaw)
			}
		})
	}
}

// The switch-off of a report declared without a config block sends only the option
// (an explicit false), not the whole stored config the plan holds. Any other update
// of such a report, and every update of a configured report, is unchanged.
func TestSwitchOffExcludePartialIntervalsRequest(t *testing.T) {
	ctx := t.Context()
	resourceSchema := resource_report.ReportResourceSchema(ctx)
	configType := resource_report.ConfigValue{}.Type(ctx).TerraformType(ctx)
	yes, no := types.BoolValue(true), types.BoolValue(false)

	model := func(exclude types.Bool) reportResourceModel {
		return reportResourceModel{Config: excludePartialConfigValue(ctx, t, exclude)}
	}
	unknownModel := reportResourceModel{Config: resource_report.NewConfigValueUnknown()}
	omitted := tftypes.NewValue(configType, nil)
	configured := excludePartialTF(ctx, t, excludePartialConfigValue(ctx, t, no))

	tests := []struct {
		name        string
		config      tftypes.Value
		plan, state reportResourceModel
		// the request config before the call: set to what toUpdateRequest builds
		before   *models.ExternalConfigWrite
		wantSent bool
		wantKeep bool // the request config is left as built
	}{
		{name: "config omitted, stored true, planned false: only the option", config: omitted, plan: model(no), state: model(yes), before: &models.ExternalConfigWrite{}, wantSent: true},
		{name: "config omitted, stored false", config: omitted, plan: model(no), state: model(no), before: &models.ExternalConfigWrite{}},
		{name: "config omitted, plan unknown", config: omitted, plan: unknownModel, state: model(yes), before: nil},
		{name: "config omitted, planned true", config: omitted, plan: model(yes), state: model(yes), before: &models.ExternalConfigWrite{}},
		{name: "config omitted, stored unknown", config: omitted, plan: model(no), state: unknownModel, before: &models.ExternalConfigWrite{}},
		{name: "config configured: request left as built", config: configured, plan: model(no), state: model(yes), before: &models.ExternalConfigWrite{}, wantKeep: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := resource.UpdateRequest{Config: tfsdk.Config{Schema: resourceSchema, Raw: excludePartialRaw(t, tt.config)}}
			update := &models.ExternalUpdateReport{Config: tt.before}
			switchOffExcludePartialIntervalsRequest(ctx, req, tt.plan, tt.state, update)

			switch {
			case tt.wantKeep:
				if update.Config != tt.before {
					t.Errorf("config = %+v, want it left as built", update.Config)
				}
			case tt.wantSent:
				if update.Config == nil || update.Config.ExcludePartialIntervals == nil || *update.Config.ExcludePartialIntervals {
					t.Fatalf("config = %+v, want only excludePartialIntervals = false", update.Config)
				}
				raw, err := json.Marshal(update.Config)
				if err != nil {
					t.Fatalf("marshal: %v", err)
				}
				if string(raw) != `{"excludePartialIntervals":false}` {
					t.Errorf("request config = %s, want only the option", raw)
				}
			default:
				if update.Config != nil {
					t.Errorf("config = %+v, want none", update.Config)
				}
			}
		})
	}
}
