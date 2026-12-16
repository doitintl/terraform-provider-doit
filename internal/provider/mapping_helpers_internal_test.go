package provider

import (
	"slices"
	"testing"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_allocation"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestMapStringList(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		input []string
		want  types.List
	}{
		{"nil slice", nil, testStrings(t)},
		{"empty", []string{}, testStrings(t)},
		{"order and duplicates", []string{"b", "", "a", "b"}, testStrings(t, "b", "", "a", "b")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, d := mapStringSlice(t.Context(), tt.input)
			requireNoDiags(t, "slice", d)
			if !got.Equal(tt.want) {
				t.Errorf("slice = %s, want %s", got, tt.want)
			}
			got, d = mapStringList(t.Context(), &tt.input)
			requireNoDiags(t, "pointer", d)
			if !got.Equal(tt.want) {
				t.Errorf("pointer = %s, want %s", got, tt.want)
			}
		})
	}
	got, d := mapStringList(t.Context(), nil)
	requireNoDiags(t, "nil pointer", d)
	if !got.Equal(testStrings(t)) {
		t.Errorf("nil pointer = %s, want []", got)
	}
}

func TestStringListPointer(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		input     types.List
		want      []string
		wantError bool
	}{
		{"null", types.ListNull(types.StringType), nil, false},
		{"unknown", types.ListUnknown(types.StringType), nil, false},
		{"clear", testStrings(t), []string{}, false},
		{"populated", testStrings(t, "b", "", "a", "b"), []string{"b", "", "a", "b"}, false},
		{"unknown element", stringList(t, types.StringValue("a"), types.StringUnknown()), nil, true},
		{"null element", stringList(t, types.StringNull()), nil, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, d := stringListPointer(t.Context(), tt.input)
			if d.HasError() != tt.wantError {
				t.Fatalf("diagnostics = %v, want error = %v", d, tt.wantError)
			}
			if tt.want == nil {
				if got != nil {
					t.Errorf("got %#v, want nil pointer", got)
				}
			} else if got == nil || *got == nil || !slices.Equal(*got, tt.want) {
				t.Errorf("got %#v, want pointer to %#v", got, tt.want)
			}
		})
	}
}

func TestRolePermissionRequests(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name           string
		input          types.List
		create, update bool
	}{
		{"null clears only on update", types.ListNull(types.StringType), false, true},
		{"unknown always omitted", types.ListUnknown(types.StringType), false, false},
		{"explicit empty", testStrings(t), true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var plan roleResourceModel
			plan.Permissions = tt.input
			create, d := plan.toCreateRequest(t.Context())
			requireNoDiags(t, "create", d)
			update, d := plan.toUpdateRequest(t.Context())
			requireNoDiags(t, "update", d)
			for _, check := range []struct {
				op   string
				got  *[]string
				send bool
			}{{"create", create.Permissions, tt.create}, {"update", update.Permissions, tt.update}} {
				if (check.got != nil) != check.send || (check.got != nil && (*check.got == nil || len(*check.got) != 0)) {
					t.Errorf("%s permissions = %#v, want explicit [] = %t", check.op, check.got, check.send)
				}
			}
		})
	}
}

func TestAllocationProvidersMapping(t *testing.T) {
	t.Parallel()
	api := valueToNullable(models.AllocationValueExtraction{Sources: []models.AllocationValueExtractionSource{
		{Key: "absent"}, {Key: "empty", Providers: valueToNullable([]string{})},
	}})
	for _, target := range []mappingTarget{resourceMapping, dataSourceMapping} {
		mapped, d := toValueExtractionValue(t.Context(), api, target)
		requireNoDiags(t, "extraction", d)
		var sources []resource_allocation.SourcesValue
		requireNoDiags(t, "sources", mapped.Sources.ElementsAs(t.Context(), &sources, false))
		want := testStrings(t)
		if target == resourceMapping {
			want = types.ListNull(types.StringType)
		}
		if len(sources) != 2 || !sources[0].Providers.Equal(want) || !sources[1].Providers.Equal(testStrings(t)) {
			t.Errorf("target %d: sources = %s, want providers %s and []", target, mapped.Sources, want)
		}
	}
}
