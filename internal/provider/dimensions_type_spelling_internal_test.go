package provider

// Spelling matrix for the CMP-51621 migration from "attribution" /
// "attribution_group" to "allocation_rule" / "allocation".
//
// The API cannot remember which spelling a client sent: report configurations
// return the legacy spelling today, and will return the new one once the API
// switches. Every mapping site must keep the configured spelling in state
// whichever spelling the API returns, and expose the new spelling where there
// is no configuration (import, an element that is new to the state, data
// sources). Only unit tests can exercise "API returns the new spelling for a
// report configuration" before the API switches.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_alerts"
	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budgets"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_allocation"
)

// spelling selects the legacy or the new names of the two allocation types.
type spelling string

const (
	legacySpelling spelling = "legacy"
	newSpelling    spelling = "new"
)

var spellings = []spelling{legacySpelling, newSpelling}

// ruleType is the type of an allocation rule (a single allocation); its id
// in dimensions, filters, group and scopes is the type name itself.
func ruleType(s spelling) string {
	if s == legacySpelling {
		return "attribution"
	}
	return "allocation_rule"
}

// groupType is the type of an allocation (a group allocation); its id is the
// allocation's id.
func groupType(s spelling) string {
	if s == legacySpelling {
		return "attribution_group"
	}
	return "allocation"
}

// ── Raw value helpers ────────────────────────────────────────────────────────

// tfPath renders a tftypes path as "config.filters[0].type".
func tfPath(prefix string, p *tftypes.AttributePath) string {
	var b strings.Builder
	b.WriteString(prefix)
	for _, step := range p.Steps() {
		switch s := step.(type) {
		case tftypes.AttributeName:
			if b.Len() > 0 {
				b.WriteString(".")
			}
			b.WriteString(string(s))
		case tftypes.ElementKeyInt:
			fmt.Fprintf(&b, "[%d]", int64(s))
		default:
			fmt.Fprintf(&b, "<%v>", s)
		}
	}
	return b.String()
}

// typeAndIDStrings collects every "type" and "id" string below one of the
// given roots, keyed by path. Only list elements are collected, so the
// resource's own top-level id and type stay out.
func typeAndIDStrings(t *testing.T, prefix string, value tftypes.Value, roots ...string) map[string]string {
	t.Helper()

	got := map[string]string{}
	err := tftypes.Walk(value, func(p *tftypes.AttributePath, v tftypes.Value) (bool, error) {
		steps := p.Steps()
		if len(steps) == 0 {
			return true, nil
		}
		last, ok := steps[len(steps)-1].(tftypes.AttributeName)
		if !ok || (last != "type" && last != "id") || !v.Type().Is(tftypes.String) {
			return true, nil
		}
		key := tfPath(prefix, p)
		if !slices.ContainsFunc(roots, func(root string) bool { return strings.HasPrefix(key, root+"[") }) {
			return true, nil
		}
		switch {
		case !v.IsKnown():
			got[key] = "<unknown>"
		case v.IsNull():
			got[key] = "<null>"
		default:
			var s string
			if err := v.As(&s); err != nil {
				return false, err
			}
			got[key] = s
		}
		return true, nil
	})
	if err != nil {
		t.Fatalf("walking value: %v", err)
	}
	return got
}

// respell rewrites every object with an allocation "type" to the spelling s:
// the type, and the id of a rule-type object, whose id is the type name.
// Other ids (allocation ids, label keys) are left alone. It is how a test
// builds the state Terraform holds for a configuration in that spelling.
func respell(t *testing.T, value tftypes.Value, s spelling) tftypes.Value {
	t.Helper()

	toSpelling := map[string]string{
		"attribution": ruleType(s), "allocation_rule": ruleType(s),
		"attribution_group": groupType(s), "allocation": groupType(s),
	}
	out, err := tftypes.Transform(value, func(_ *tftypes.AttributePath, v tftypes.Value) (tftypes.Value, error) {
		if !v.Type().Is(tftypes.Object{}) || !v.IsKnown() || v.IsNull() {
			return v, nil
		}
		var attrs map[string]tftypes.Value
		if err := v.As(&attrs); err != nil {
			return v, err
		}
		typeValue, ok := attrs["type"]
		if !ok || !typeValue.Type().Is(tftypes.String) || !typeValue.IsKnown() || typeValue.IsNull() {
			return v, nil
		}
		var typ string
		if err := typeValue.As(&typ); err != nil {
			return v, err
		}
		newType, ok := toSpelling[typ]
		if !ok {
			return v, nil
		}
		attrs = maps.Clone(attrs)
		attrs["type"] = tftypes.NewValue(tftypes.String, newType)
		if idValue, ok := attrs["id"]; ok && idValue.IsKnown() && !idValue.IsNull() && newType == ruleType(s) {
			var id string
			if err := idValue.As(&id); err != nil {
				return v, err
			}
			if id == "attribution" || id == "allocation_rule" {
				attrs["id"] = tftypes.NewValue(tftypes.String, ruleType(s))
			}
		}
		return tftypes.NewValue(v.Type(), attrs), nil
	})
	if err != nil {
		t.Fatalf("respelling value: %v", err)
	}
	return out
}

// setString replaces the string at path (rendered as by tfPath) in value.
func setString(t *testing.T, value tftypes.Value, path, to string) tftypes.Value {
	t.Helper()

	found := false
	out, err := tftypes.Transform(value, func(p *tftypes.AttributePath, v tftypes.Value) (tftypes.Value, error) {
		if tfPath("", p) != path {
			return v, nil
		}
		found = true
		return tftypes.NewValue(tftypes.String, to), nil
	})
	if err != nil {
		t.Fatalf("setting %s: %v", path, err)
	}
	if !found {
		t.Fatalf("path %s not found", path)
	}
	return out
}

// modelToRaw and rawToModel convert a resource model to and from its raw
// value through the framework, the way Terraform hands state to Read.
func modelToRaw(ctx context.Context, t *testing.T, s resourceschema.Schema, model any) tftypes.Value {
	t.Helper()

	state := tfsdk.State{Schema: s}
	if diags := state.Set(ctx, model); diags.HasError() {
		t.Fatalf("setting state: %v", diags)
	}
	return state.Raw
}

func rawToModel(ctx context.Context, t *testing.T, s resourceschema.Schema, raw tftypes.Value, model any) {
	t.Helper()

	state := tfsdk.State{Schema: s, Raw: raw}
	if diags := state.Get(ctx, model); diags.HasError() {
		t.Fatalf("getting state: %v", diags)
	}
}

func nullTimeouts(t *testing.T, s resourceschema.Schema) timeouts.Value {
	t.Helper()

	typ, ok := s.Attributes["timeouts"].GetType().(timeouts.Type)
	if !ok {
		t.Fatalf("timeouts attribute has type %T", s.Attributes["timeouts"].GetType())
	}
	return timeouts.Value{Object: types.ObjectNull(typ.AttrTypes)}
}

// assertSpellings compares the collected type and id strings with the
// expected ones, listing every difference.
func assertSpellings(t *testing.T, got, want map[string]string) {
	t.Helper()

	for _, key := range slices.Sorted(maps.Keys(want)) {
		if got[key] != want[key] {
			t.Errorf("%s = %q, want %q", key, got[key], want[key])
		}
	}
	for _, key := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[key]; !ok {
			t.Errorf("unexpected %s = %q", key, got[key])
		}
	}
}

// merge returns the union of the maps; later maps win.
func merge(ms ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range ms {
		maps.Copy(out, m)
	}
	return out
}

// ── doit_report ──────────────────────────────────────────────────────────────

var reportSpellingRoots = []string{"config.dimensions", "config.filters", "config.group", "config.splits"}

// reportSpellingFixture is a report response whose dimensions, filters, group
// and splits use the allocation types in spelling s. With extra, each list has
// one more element (and the split one more target) than the base fixture.
func reportSpellingFixture(s spelling, extra bool) *models.ExternalReport {
	r, g := ruleType(s), groupType(s)
	dimType := func(v string) *models.DimensionsTypes { return new(models.DimensionsTypes(v)) }
	target := func(id, typ string) models.ExternalSplitTarget {
		return models.ExternalSplitTarget{Id: new(id), Type: new(models.ExternalSplitTargetType(typ)), Value: new(0.5)}
	}

	dimensions := []models.Dimension{
		{Type: dimType(r), Id: new(r)},
		{Type: dimType(g), Id: new("grp-1")},
	}
	filters := []models.ExternalConfigFilter{
		{Type: models.DimensionsTypes(r), Id: r, Values: &[]string{"rule-1"}},
		// A label whose key happens to be "attribution" keeps its key.
		{Type: models.DimensionsTypesLabel, Id: "attribution", Values: &[]string{"v"}},
	}
	group := []models.Group{
		{Type: dimType(g), Id: new("grp-1")},
		{Type: dimType(r), Id: new(r)},
	}
	targets := []models.ExternalSplitTarget{target("rule-2", r), target("rule-3", r)}
	splits := []models.ExternalSplit{{
		Id:            new("grp-1"),
		Type:          new(models.ExternalSplitType(g)),
		Mode:          new(models.ExternalSplitMode("even")),
		IncludeOrigin: new(true),
		Origin:        &models.ExternalOrigin{Id: new("rule-1"), Type: new(models.ExternalOriginType(r))},
		Targets:       &targets,
	}}
	if extra {
		dimensions = append(dimensions, models.Dimension{Type: dimType(r), Id: new(r)})
		filters = append(filters, models.ExternalConfigFilter{Type: models.DimensionsTypes(g), Id: "grp-2", Values: &[]string{"x"}})
		group = append(group, models.Group{Type: dimType(r), Id: new(r)})
		*splits[0].Targets = append(*splits[0].Targets, target("rule-4", r))
		splitTargets := []models.ExternalSplitTarget{target("rule-6", r)}
		splits = append(splits, models.ExternalSplit{
			Id:      new("grp-2"),
			Type:    new(models.ExternalSplitType(g)),
			Mode:    new(models.ExternalSplitMode("custom")),
			Origin:  &models.ExternalOrigin{Id: new("rule-5"), Type: new(models.ExternalOriginType(r))},
			Targets: &splitTargets,
		})
	}

	return &models.ExternalReport{
		Id:   new("report-1"),
		Name: "spelling",
		Config: &models.ExternalConfig{
			Dimensions: &dimensions,
			Filters:    &filters,
			Group:      &group,
			Splits:     &splits,
		},
	}
}

// wantReportSpellings is the expected state of reportSpellingFixture's base
// elements in spelling s, written out independently of the code under test.
func wantReportSpellings(s spelling) map[string]string {
	r, g := ruleType(s), groupType(s)
	return map[string]string{
		"config.dimensions[0].type":        r,
		"config.dimensions[0].id":          r,
		"config.dimensions[1].type":        g,
		"config.dimensions[1].id":          "grp-1",
		"config.filters[0].type":           r,
		"config.filters[0].id":             r,
		"config.filters[1].type":           "label",
		"config.filters[1].id":             "attribution",
		"config.group[0].type":             g,
		"config.group[0].id":               "grp-1",
		"config.group[1].type":             r,
		"config.group[1].id":               r,
		"config.splits[0].type":            g,
		"config.splits[0].id":              "grp-1",
		"config.splits[0].origin.type":     r,
		"config.splits[0].origin.id":       "rule-1",
		"config.splits[0].targets[0].type": r,
		"config.splits[0].targets[0].id":   "rule-2",
		"config.splits[0].targets[1].type": r,
		"config.splits[0].targets[1].id":   "rule-3",
	}
}

// wantReportExtraSpellings is the expected state of the extra elements, which
// have no prior value and therefore always get the new spelling.
func wantReportExtraSpellings() map[string]string {
	return map[string]string{
		"config.dimensions[2].type":        "allocation_rule",
		"config.dimensions[2].id":          "allocation_rule",
		"config.filters[2].type":           "allocation",
		"config.filters[2].id":             "grp-2",
		"config.group[2].type":             "allocation_rule",
		"config.group[2].id":               "allocation_rule",
		"config.splits[0].targets[2].type": "allocation_rule",
		"config.splits[0].targets[2].id":   "rule-4",
		"config.splits[1].type":            "allocation",
		"config.splits[1].id":              "grp-2",
		"config.splits[1].origin.type":     "allocation_rule",
		"config.splits[1].origin.id":       "rule-5",
		"config.splits[1].targets[0].type": "allocation_rule",
		"config.splits[1].targets[0].id":   "rule-6",
	}
}

// reportStateIn returns the report state Terraform holds for a configuration
// in spelling s: the fixture read once, then every allocation type (and the
// id of a rule type) rewritten to s.
func reportStateIn(ctx context.Context, t *testing.T, s resourceschema.Schema, sp spelling) tftypes.Value {
	t.Helper()

	var state reportResourceModel
	requireNoDiags(t, "mapping the base fixture", mapReportToModel(ctx, reportSpellingFixture(newSpelling, false), &state))
	state.Timeouts = nullTimeouts(t, s)
	raw := respell(t, modelToRaw(ctx, t, s, &state), sp)
	assertSpellings(t, typeAndIDStrings(t, "", raw, reportSpellingRoots...), wantReportSpellings(sp))
	return raw
}

func reportSpellings(ctx context.Context, t *testing.T, s resourceschema.Schema, model *reportResourceModel) map[string]string {
	t.Helper()
	model.Timeouts = nullTimeouts(t, s)
	return typeAndIDStrings(t, "", modelToRaw(ctx, t, s, model), reportSpellingRoots...)
}

func TestReportDimensionsTypeSpellingMatrix(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s := resourceSchemaForTest(ctx, &reportResource{})

	for _, configSpelling := range spellings {
		for _, apiSpelling := range spellings {
			name := fmt.Sprintf("config %s, API %s", configSpelling, apiSpelling)
			want := wantReportSpellings(configSpelling)

			t.Run(name+"/read", func(t *testing.T) {
				t.Parallel()
				var state reportResourceModel
				rawToModel(ctx, t, s, reportStateIn(ctx, t, s, configSpelling), &state)
				requireNoDiags(t, "mapReportToModel", mapReportToModel(ctx, reportSpellingFixture(apiSpelling, false), &state))
				assertSpellings(t, reportSpellings(ctx, t, s, &state), want)
			})

			t.Run(name+"/apply then refresh", func(t *testing.T) {
				t.Parallel()
				var plan reportResourceModel
				rawToModel(ctx, t, s, reportStateIn(ctx, t, s, configSpelling), &plan)
				apiResp := reportSpellingFixture(apiSpelling, false)
				requireNoDiags(t, "overlayReportComputedFields", overlayReportComputedFields(ctx, apiResp, &plan))
				assertSpellings(t, reportSpellings(ctx, t, s, &plan), want)

				requireNoDiags(t, "mapReportToModel", mapReportToModel(ctx, apiResp, &plan))
				assertSpellings(t, reportSpellings(ctx, t, s, &plan), want)
			})

			t.Run(name+"/elements without a prior element", func(t *testing.T) {
				t.Parallel()
				var state reportResourceModel
				rawToModel(ctx, t, s, reportStateIn(ctx, t, s, configSpelling), &state)
				requireNoDiags(t, "mapReportToModel", mapReportToModel(ctx, reportSpellingFixture(apiSpelling, true), &state))
				assertSpellings(t, reportSpellings(ctx, t, s, &state), merge(want, wantReportExtraSpellings()))
			})

			t.Run(name+"/changed outside Terraform", func(t *testing.T) {
				t.Parallel()
				raw := reportStateIn(ctx, t, s, configSpelling)
				raw = setString(t, raw, "config.filters[0].type", "fixed")
				raw = setString(t, raw, "config.filters[0].id", "service_description")
				raw = setString(t, raw, "config.splits[0].origin.type", "fixed")
				var state reportResourceModel
				rawToModel(ctx, t, s, raw, &state)
				requireNoDiags(t, "mapReportToModel", mapReportToModel(ctx, reportSpellingFixture(apiSpelling, false), &state))
				assertSpellings(t, reportSpellings(ctx, t, s, &state), merge(want, map[string]string{
					"config.filters[0].type":       "allocation_rule",
					"config.filters[0].id":         "allocation_rule",
					"config.splits[0].origin.type": "allocation_rule",
				}))
			})
		}

		for _, apiSpelling := range spellings {
			name := fmt.Sprintf("config %s, API %s", configSpelling, apiSpelling)
			want := wantReportSpellings(configSpelling)

			// A label filter whose key is "attribution" changed outside
			// Terraform to the rule type: type and id must both get the
			// current spelling, never a mixed pair the API rejects.
			t.Run(name+"/label key changed to the rule type outside Terraform", func(t *testing.T) {
				t.Parallel()
				raw := reportStateIn(ctx, t, s, configSpelling)
				raw = setString(t, raw, "config.filters[0].type", "label")
				raw = setString(t, raw, "config.filters[0].id", "attribution")
				var state reportResourceModel
				rawToModel(ctx, t, s, raw, &state)
				requireNoDiags(t, "mapReportToModel", mapReportToModel(ctx, reportSpellingFixture(apiSpelling, false), &state))
				assertSpellings(t, reportSpellings(ctx, t, s, &state), merge(want, map[string]string{
					"config.filters[0].type": "allocation_rule",
					"config.filters[0].id":   "allocation_rule",
				}))
			})

			// Label keys are not aliases: a label key changed outside
			// Terraform from "allocation_rule" to "attribution" is drift.
			t.Run(name+"/label key changed outside Terraform", func(t *testing.T) {
				t.Parallel()
				raw := setString(t, reportStateIn(ctx, t, s, configSpelling), "config.filters[1].id", "allocation_rule")
				var state reportResourceModel
				rawToModel(ctx, t, s, raw, &state)
				requireNoDiags(t, "mapReportToModel", mapReportToModel(ctx, reportSpellingFixture(apiSpelling, false), &state))
				assertSpellings(t, reportSpellings(ctx, t, s, &state), want)
			})
		}

		t.Run(fmt.Sprintf("import, API %s", configSpelling), func(t *testing.T) {
			t.Parallel()
			var state reportResourceModel
			requireNoDiags(t, "mapReportToModel", mapReportToModel(ctx, reportSpellingFixture(configSpelling, false), &state))
			assertSpellings(t, reportSpellings(ctx, t, s, &state), wantReportSpellings(newSpelling))
		})

		t.Run(fmt.Sprintf("data source, API %s", configSpelling), func(t *testing.T) {
			t.Parallel()
			var state reportDataSourceModel
			readDataSourceFixture(t, NewReportDataSource(), "report-1", reportSpellingFixture(configSpelling, true), &state)
			raw, err := state.Config.ToTerraformValue(ctx)
			if err != nil {
				t.Fatalf("config value: %v", err)
			}
			assertSpellings(t, typeAndIDStrings(t, "config", raw, reportSpellingRoots...),
				merge(wantReportSpellings(newSpelling), wantReportExtraSpellings()))
		})
	}
}

// ── Scopes: doit_budget and doit_alert ───────────────────────────────────────

// scopeSpellingFixture holds a rule scope, an allocation scope and a label
// scope whose key is "attribution", in spelling s; with extra, a fourth rule
// scope follows.
func scopeSpellingFixture(s spelling, extra bool) []models.ExternalScopeFilter {
	r, g := ruleType(s), groupType(s)
	scopes := []models.ExternalScopeFilter{
		{Type: models.ScopeDimensionsTypes(r), Id: r, Values: &[]string{"rule-1"}},
		{Type: models.ScopeDimensionsTypes(g), Id: "grp-1", Values: &[]string{"grp-1"}},
		{Type: models.ScopeDimensionsTypesLabel, Id: "attribution", Values: &[]string{"v"}},
	}
	if extra {
		scopes = append(scopes, models.ExternalScopeFilter{Type: models.ScopeDimensionsTypes(r), Id: r, Values: &[]string{"rule-2"}})
	}
	return scopes
}

// budgetScopeSpellingFixture is scopeSpellingFixture in the budget's filter type.
func budgetScopeSpellingFixture(s spelling, extra bool) []models.ExternalConfigFilter {
	scopes := scopeSpellingFixture(s, extra)
	out := make([]models.ExternalConfigFilter, len(scopes))
	for i, scope := range scopes {
		out[i] = models.ExternalConfigFilter{Type: models.DimensionsTypes(scope.Type), Id: scope.Id, Values: scope.Values}
	}
	return out
}

func wantScopeSpellings(root string, s spelling, extra bool) map[string]string {
	r, g := ruleType(s), groupType(s)
	want := map[string]string{
		root + "[0].type": r,
		root + "[0].id":   r,
		root + "[1].type": g,
		root + "[1].id":   "grp-1",
		root + "[2].type": "label",
		root + "[2].id":   "attribution",
	}
	if extra {
		want[root+"[3].type"] = "allocation_rule"
		want[root+"[3].id"] = "allocation_rule"
	}
	return want
}

// scopeSite is one resource whose scopes go through the normalizers.
type scopeSite[M any] struct {
	root    string
	schema  resourceschema.Schema
	fixture func(s spelling, extra bool) any // the API response
	read    func(ctx context.Context, apiResp any, state *M) diag.Diagnostics
	overlay func(ctx context.Context, apiResp any, plan *M) diag.Diagnostics
	setNull func(t *testing.T, model *M) // sets attributes the mapper leaves zero
}

func (site scopeSite[M]) spellings(ctx context.Context, t *testing.T, model *M) map[string]string {
	t.Helper()
	site.setNull(t, model)
	return typeAndIDStrings(t, "", modelToRaw(ctx, t, site.schema, model), site.root)
}

func (site scopeSite[M]) stateIn(ctx context.Context, t *testing.T, sp spelling) tftypes.Value {
	t.Helper()
	var state M
	requireNoDiags(t, "mapping the base fixture", site.read(ctx, site.fixture(newSpelling, false), &state))
	site.setNull(t, &state)
	raw := respell(t, modelToRaw(ctx, t, site.schema, &state), sp)
	assertSpellings(t, typeAndIDStrings(t, "", raw, site.root), wantScopeSpellings(site.root, sp, false))
	return raw
}

func runScopeSpellingMatrix[M any](t *testing.T, site scopeSite[M]) {
	ctx := t.Context()

	for _, configSpelling := range spellings {
		for _, apiSpelling := range spellings {
			name := fmt.Sprintf("config %s, API %s", configSpelling, apiSpelling)
			want := wantScopeSpellings(site.root, configSpelling, false)

			t.Run(name+"/read", func(t *testing.T) {
				t.Parallel()
				var state M
				rawToModel(ctx, t, site.schema, site.stateIn(ctx, t, configSpelling), &state)
				requireNoDiags(t, "read", site.read(ctx, site.fixture(apiSpelling, false), &state))
				assertSpellings(t, site.spellings(ctx, t, &state), want)
			})

			t.Run(name+"/apply then refresh", func(t *testing.T) {
				t.Parallel()
				var plan M
				rawToModel(ctx, t, site.schema, site.stateIn(ctx, t, configSpelling), &plan)
				apiResp := site.fixture(apiSpelling, false)
				requireNoDiags(t, "overlay", site.overlay(ctx, apiResp, &plan))
				assertSpellings(t, site.spellings(ctx, t, &plan), want)

				requireNoDiags(t, "read", site.read(ctx, apiResp, &plan))
				assertSpellings(t, site.spellings(ctx, t, &plan), want)
			})

			t.Run(name+"/elements without a prior element", func(t *testing.T) {
				t.Parallel()
				var state M
				rawToModel(ctx, t, site.schema, site.stateIn(ctx, t, configSpelling), &state)
				requireNoDiags(t, "read", site.read(ctx, site.fixture(apiSpelling, true), &state))
				assertSpellings(t, site.spellings(ctx, t, &state), merge(want, wantScopeSpellings(site.root, configSpelling, true)))
			})

			t.Run(name+"/changed outside Terraform", func(t *testing.T) {
				t.Parallel()
				raw := site.stateIn(ctx, t, configSpelling)
				raw = setString(t, raw, site.root+"[0].type", "fixed")
				raw = setString(t, raw, site.root+"[0].id", "service_description")
				var state M
				rawToModel(ctx, t, site.schema, raw, &state)
				requireNoDiags(t, "read", site.read(ctx, site.fixture(apiSpelling, false), &state))
				assertSpellings(t, site.spellings(ctx, t, &state), merge(want, map[string]string{
					site.root + "[0].type": "allocation_rule",
					site.root + "[0].id":   "allocation_rule",
				}))
			})
		}

		for _, apiSpelling := range spellings {
			name := fmt.Sprintf("config %s, API %s", configSpelling, apiSpelling)
			want := wantScopeSpellings(site.root, configSpelling, false)

			// See TestReportDimensionsTypeSpellingMatrix: a label scope
			// changed to the rule type gets a matching type and id.
			t.Run(name+"/label key changed to the rule type outside Terraform", func(t *testing.T) {
				t.Parallel()
				raw := site.stateIn(ctx, t, configSpelling)
				raw = setString(t, raw, site.root+"[0].type", "label")
				raw = setString(t, raw, site.root+"[0].id", "attribution")
				var state M
				rawToModel(ctx, t, site.schema, raw, &state)
				requireNoDiags(t, "read", site.read(ctx, site.fixture(apiSpelling, false), &state))
				assertSpellings(t, site.spellings(ctx, t, &state), merge(want, map[string]string{
					site.root + "[0].type": "allocation_rule",
					site.root + "[0].id":   "allocation_rule",
				}))
			})

			// Label keys are not aliases of each other.
			t.Run(name+"/label key changed outside Terraform", func(t *testing.T) {
				t.Parallel()
				raw := setString(t, site.stateIn(ctx, t, configSpelling), site.root+"[2].id", "allocation_rule")
				var state M
				rawToModel(ctx, t, site.schema, raw, &state)
				requireNoDiags(t, "read", site.read(ctx, site.fixture(apiSpelling, false), &state))
				assertSpellings(t, site.spellings(ctx, t, &state), want)
			})
		}

		t.Run(fmt.Sprintf("import, API %s", configSpelling), func(t *testing.T) {
			t.Parallel()
			var state M
			requireNoDiags(t, "read", site.read(ctx, site.fixture(configSpelling, false), &state))
			assertSpellings(t, site.spellings(ctx, t, &state), wantScopeSpellings(site.root, newSpelling, false))
		})
	}
}

func budgetSpellingResponse(s spelling, extra bool) *models.BudgetAPI {
	resp := minimalBudgetAPI(nil)
	resp.Scopes = budgetScopeSpellingFixture(s, extra)
	return resp
}

func TestBudgetScopesDimensionsTypeSpellingMatrix(t *testing.T) {
	t.Parallel()
	s := resourceSchemaForTest(t.Context(), &budgetResource{})

	runScopeSpellingMatrix(t, scopeSite[budgetResourceModel]{
		root:    "scopes",
		schema:  s,
		fixture: func(sp spelling, extra bool) any { return budgetSpellingResponse(sp, extra) },
		read: func(ctx context.Context, apiResp any, state *budgetResourceModel) diag.Diagnostics {
			return mapBudgetToModel(ctx, apiResp.(*models.BudgetAPI), state)
		},
		overlay: func(ctx context.Context, apiResp any, plan *budgetResourceModel) diag.Diagnostics {
			return overlayBudgetComputedFields(ctx, apiResp.(*models.BudgetAPI), plan)
		},
		setNull: func(t *testing.T, model *budgetResourceModel) { model.Timeouts = nullTimeouts(t, s) },
	})
}

func alertSpellingResponse(s spelling, extra bool) *models.Alert {
	scopes := scopeSpellingFixture(s, extra)
	return &models.Alert{
		Id:   new("alert-1"),
		Name: "spelling",
		Config: &models.AlertConfig{
			Condition:    new(models.ConditionValue),
			Metric:       models.MetricConfig{Type: "basic", Value: "cost"},
			Operator:     models.MetricFilterTextGt,
			TimeInterval: models.AlertConfigTimeIntervalMonth,
			Value:        100,
			Scopes:       &scopes,
		},
	}
}

func TestAlertScopesDimensionsTypeSpellingMatrix(t *testing.T) {
	t.Parallel()
	s := resourceSchemaForTest(t.Context(), &alertResource{})

	runScopeSpellingMatrix(t, scopeSite[alertResourceModel]{
		root:    "config.scopes",
		schema:  s,
		fixture: func(sp spelling, extra bool) any { return alertSpellingResponse(sp, extra) },
		read: func(ctx context.Context, apiResp any, state *alertResourceModel) diag.Diagnostics {
			return mapAlertToModel(ctx, apiResp.(*models.Alert), state)
		},
		overlay: func(ctx context.Context, apiResp any, plan *alertResourceModel) diag.Diagnostics {
			return overlayAlertComputedFields(ctx, apiResp.(*models.Alert), plan)
		},
		setNull: func(t *testing.T, model *alertResourceModel) { model.Timeouts = nullTimeouts(t, s) },
	})
}

// The budget and alert data sources, single and list, expose the new
// spelling whichever spelling the API returns.
func TestScopeDataSourcesUseNewDimensionsTypeSpelling(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	for _, apiSpelling := range spellings {
		want := wantScopeSpellings("scopes", newSpelling, true)

		t.Run(fmt.Sprintf("doit_budget, API %s", apiSpelling), func(t *testing.T) {
			t.Parallel()
			var data budgetDataSourceModel
			readDataSourceFixture(t, NewBudgetDataSource(), "budget-1", budgetSpellingResponse(apiSpelling, true), &data)
			raw, err := data.Scopes.ToTerraformValue(ctx)
			if err != nil {
				t.Fatalf("scopes value: %v", err)
			}
			assertSpellings(t, typeAndIDStrings(t, "scopes", raw, "scopes"), want)
		})

		t.Run(fmt.Sprintf("doit_budgets, API %s", apiSpelling), func(t *testing.T) {
			t.Parallel()
			var data budgetsDataSourceModel
			readDataSourceFixture(t, NewBudgetsDataSource(), "", map[string]any{"budgets": []any{budgetSpellingResponse(apiSpelling, true)}}, &data)
			var items []datasource_budgets.BudgetsValue
			requireNoDiags(t, "items", data.Budgets.ElementsAs(ctx, &items, false))
			if len(items) != 1 {
				t.Fatalf("got %d items, want one", len(items))
			}
			raw, err := items[0].Scopes.ToTerraformValue(ctx)
			if err != nil {
				t.Fatalf("scopes value: %v", err)
			}
			assertSpellings(t, typeAndIDStrings(t, "scopes", raw, "scopes"), want)
		})

		t.Run(fmt.Sprintf("doit_alert, API %s", apiSpelling), func(t *testing.T) {
			t.Parallel()
			var state alertDataSourceModel
			readDataSourceFixture(t, NewAlertDataSource(), "alert-1", alertSpellingResponse(apiSpelling, true), &state)
			raw, err := state.Config.ToTerraformValue(ctx)
			if err != nil {
				t.Fatalf("config value: %v", err)
			}
			assertSpellings(t, typeAndIDStrings(t, "config", raw, "config.scopes"), wantScopeSpellings("config.scopes", newSpelling, true))
		})

		t.Run(fmt.Sprintf("doit_alerts, API %s", apiSpelling), func(t *testing.T) {
			t.Parallel()
			var data alertsDataSourceModel
			readDataSourceFixture(t, NewAlertsDataSource(), "", map[string]any{"alerts": []any{alertSpellingResponse(apiSpelling, true)}}, &data)
			var items []datasource_alerts.AlertsValue
			requireNoDiags(t, "items", data.Alerts.ElementsAs(ctx, &items, false))
			if len(items) != 1 {
				t.Fatalf("got %d items, want one", len(items))
			}
			raw, err := items[0].Config.Scopes.ToTerraformValue(ctx)
			if err != nil {
				t.Fatalf("scopes value: %v", err)
			}
			assertSpellings(t, typeAndIDStrings(t, "scopes", raw, "scopes"), want)
		})
	}
}

// setUnknown replaces the string at path (rendered as by tfPath) in value with
// an unknown string, the way the plan holds an Optional+Computed attribute
// the configuration omits.
func setUnknown(t *testing.T, value tftypes.Value, path string) tftypes.Value {
	t.Helper()

	found := false
	out, err := tftypes.Transform(value, func(p *tftypes.AttributePath, v tftypes.Value) (tftypes.Value, error) {
		if tfPath("", p) != path {
			return v, nil
		}
		found = true
		return tftypes.NewValue(tftypes.String, tftypes.UnknownValue), nil
	})
	if err != nil {
		t.Fatalf("setting %s unknown: %v", path, err)
	}
	if !found {
		t.Fatalf("path %s not found", path)
	}
	return out
}

// A dimension or group of the rule type whose configuration omits the id: the
// API stores the omitted id as an empty string and returns it that way, in
// either spelling of the type (measured on the CI tenant). The plan holds the
// id unknown, the apply resolves it from the response, and the configured
// spelling of the type stays, with no id spelling invented for it.
func TestReportOmittedRuleTypeIDStaysEmpty(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s := resourceSchemaForTest(ctx, &reportResource{})

	for _, configSpelling := range spellings {
		for _, apiSpelling := range spellings {
			t.Run(fmt.Sprintf("config %s, API %s", configSpelling, apiSpelling), func(t *testing.T) {
				t.Parallel()

				raw := reportStateIn(ctx, t, s, configSpelling)
				raw = setUnknown(t, raw, "config.dimensions[0].id")
				raw = setUnknown(t, raw, "config.group[1].id")
				var plan reportResourceModel
				rawToModel(ctx, t, s, raw, &plan)

				apiResp := reportSpellingFixture(apiSpelling, false)
				(*apiResp.Config.Dimensions)[0].Id = new("")
				(*apiResp.Config.Group)[1].Id = new("")

				want := merge(wantReportSpellings(configSpelling), map[string]string{
					"config.dimensions[0].id": "",
					"config.group[1].id":      "",
				})

				requireNoDiags(t, "overlayReportComputedFields", overlayReportComputedFields(ctx, apiResp, &plan))
				assertSpellings(t, reportSpellings(ctx, t, s, &plan), want)

				requireNoDiags(t, "mapReportToModel", mapReportToModel(ctx, apiResp, &plan))
				assertSpellings(t, reportSpellings(ctx, t, s, &plan), want)
			})
		}
	}
}

// ── doit_allocation components ───────────────────────────────────────────────

// allocationSpellingComponents returns the components of an allocation rule as
// the API returns them: a component of the rule type, a fixed one and, with
// extra, a second rule-type component that has no prior component.
func allocationSpellingComponents(s spelling, extra bool) []models.AllocationComponent {
	components := []models.AllocationComponent{
		{Key: "allocation_rule", Mode: "is", Type: models.AllocationDimensionsTypes(ruleType(s)), Values: []string{"rule-1"}},
		{Key: "country", Mode: "is", Type: "fixed", Values: []string{"JP"}},
	}
	if extra {
		components = append(components, models.AllocationComponent{
			Key: "allocation_rule", Mode: "is", Type: models.AllocationDimensionsTypes(ruleType(s)), Values: []string{"rule-2"},
		})
	}
	return components
}

// allocationSpellingPrior is the state of the first two components of
// allocationSpellingComponents. The resource validator rejects the legacy
// spelling, so a configured component always has the new one.
func allocationSpellingPrior(t *testing.T) types.List {
	t.Helper()
	ctx := t.Context()
	component := func(key, typ, value string) attr.Value {
		return resource_allocation.NewComponentsValueMust(resource_allocation.ComponentsValue{}.AttributeTypes(ctx), map[string]attr.Value{
			"key": types.StringValue(key), "mode": types.StringValue("is"), "type": types.StringValue(typ),
			"values":           types.ListValueMust(types.StringType, []attr.Value{types.StringValue(value)}),
			"case_insensitive": types.BoolValue(false), "include_null": types.BoolValue(false), "inverse": types.BoolValue(false),
		})
	}
	return types.ListValueMust(resource_allocation.ComponentsValue{}.Type(ctx), []attr.Value{
		component("allocation_rule", "allocation_rule", "rule-1"),
		component("country", "fixed", "JP"),
	})
}

func wantAllocationComponentTypes(extra bool) []string {
	want := []string{"allocation_rule", "fixed"}
	if extra {
		want = append(want, "allocation_rule")
	}
	return want
}

// allocationComponentTypes collects the type of every element of a
// "components" list below value, in order.
func allocationComponentTypes(t *testing.T, value attr.Value) []string {
	t.Helper()
	raw, err := value.ToTerraformValue(t.Context())
	if err != nil {
		t.Fatalf("terraform value: %v", err)
	}
	var got []string
	err = tftypes.Walk(raw, func(p *tftypes.AttributePath, v tftypes.Value) (bool, error) {
		steps := p.Steps()
		if len(steps) < 3 || steps[len(steps)-1] != tftypes.AttributeName("type") || steps[len(steps)-3] != tftypes.AttributeName("components") {
			return true, nil
		}
		var s string
		if asErr := v.As(&s); asErr != nil {
			return false, asErr
		}
		got = append(got, s)
		return true, nil
	})
	if err != nil {
		t.Fatalf("walking value: %v", err)
	}
	return got
}

// allocationChildServer serves a group allocation with one rule ("child")
// that names nothing but its id, as the API does, and the child's components.
func allocationChildServer(t *testing.T, components []models.AllocationComponent) *httptest.Server {
	t.Helper()
	child, err := json.Marshal(models.Allocation{
		Id:   new("child"),
		Rule: valueToNullable(models.AllocationRule{Formula: "A AND B", Components: components}),
	})
	if err != nil {
		t.Fatal(err)
	}
	group, err := json.Marshal(allocationGroupForTest("child"))
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/analytics/v1/allocations/group-1":
			writeJSON(w, http.StatusOK, string(group))
		case "/analytics/v1/allocations/child":
			writeJSON(w, http.StatusOK, string(child))
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

// Allocation components of the rule type read back as "allocation_rule"
// whichever spelling the API returns. A configured component already has the
// new spelling, and import, a component added outside Terraform and the data
// source have no prior component whose spelling could be kept.
func TestAllocationComponentsDimensionsTypeSpelling(t *testing.T) {
	t.Parallel()

	for _, apiSpelling := range spellings {
		t.Run(fmt.Sprintf("resource single rule, API %s", apiSpelling), func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			for _, tc := range []struct {
				name     string
				hasPrior bool
				extra    bool
			}{
				{name: "prior state", hasPrior: true},
				{name: "import"},
				{name: "component added outside Terraform", hasPrior: true, extra: true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					state := &allocationResourceModel{}
					state.Rule = resource_allocation.NewRuleValueNull()
					if tc.hasPrior {
						state.Rule = resource_allocation.NewRuleValueMust(resource_allocation.RuleValue{}.AttributeTypes(ctx), map[string]attr.Value{
							"formula": types.StringValue("A AND B"), "components": allocationSpellingPrior(t),
							"validity_periods": types.ListValueMust(resource_allocation.ValidityPeriodsValue{}.Type(ctx), []attr.Value{}),
							"value_extraction": resource_allocation.NewValueExtractionValueNull(),
						})
					}
					api := &models.Allocation{
						Id:   new("single"),
						Rule: valueToNullable(models.AllocationRule{Formula: "A AND B", Components: allocationSpellingComponents(apiSpelling, tc.extra)}),
					}
					requireNoDiags(t, "map", mapAllocationToModel(ctx, nil, api, state))
					if got, want := allocationComponentTypes(t, state.Rule), wantAllocationComponentTypes(tc.extra); !slices.Equal(got, want) {
						t.Errorf("rule.components[*].type = %v, want %v", got, want)
					}
				})
			}
		})

		t.Run(fmt.Sprintf("resource group rule with action create, API %s", apiSpelling), func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			for _, extra := range []bool{false, true} {
				t.Run(fmt.Sprintf("component added outside Terraform %t", extra), func(t *testing.T) {
					server := allocationChildServer(t, allocationSpellingComponents(apiSpelling, extra))
					state := &allocationResourceModel{Rules: types.ListValueMust(resource_allocation.RulesValue{}.Type(ctx), []attr.Value{
						modifyPlanTestRule(t, map[string]attr.Value{
							"action": types.StringValue("create"), "id": types.StringValue("child"),
							"name": types.StringValue("child"), "description": types.StringValue(""),
							"formula": types.StringValue("A AND B"), "components": allocationSpellingPrior(t),
						}),
					})}
					requireNoDiags(t, "map", mapAllocationToModel(ctx, newTestAPIClient(t, server), allocationGroupForTest("child"), state))
					if got, want := allocationComponentTypes(t, state.Rules), wantAllocationComponentTypes(extra); !slices.Equal(got, want) {
						t.Errorf("rules[*].components[*].type = %v, want %v", got, want)
					}
				})
			}
		})

		t.Run(fmt.Sprintf("data source, API %s", apiSpelling), func(t *testing.T) {
			t.Parallel()
			want := wantAllocationComponentTypes(false)

			var single allocationDataSourceModel
			readDataSourceFixture(t, NewAllocationDataSource(), "single", &models.Allocation{
				Id:   new("single"),
				Rule: valueToNullable(models.AllocationRule{Formula: "A AND B", Components: allocationSpellingComponents(apiSpelling, false)}),
			}, &single)
			if got := allocationComponentTypes(t, single.Rule); !slices.Equal(got, want) {
				t.Errorf("rule.components[*].type = %v, want %v", got, want)
			}

			server := allocationChildServer(t, allocationSpellingComponents(apiSpelling, false))
			state, diags := readTestDataSource(t, NewAllocationDataSource(), server, map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "group-1")})
			requireNoDiags(t, "read", diags)
			var group allocationDataSourceModel
			requireNoDiags(t, "state", state.Get(t.Context(), &group))
			if got := allocationComponentTypes(t, group.Rules); !slices.Equal(got, want) {
				t.Errorf("rules[*].components[*].type = %v, want %v", got, want)
			}
		})
	}
}
