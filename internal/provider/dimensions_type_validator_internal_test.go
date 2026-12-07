package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestDeprecatedDimensionsTypeValidator(t *testing.T) {
	t.Parallel()

	testPath := path.Root("config").AtName("type")
	tests := []struct {
		name       string
		value      types.String
		idHint     bool
		wantDetail string
	}{
		{
			name:  "null",
			value: types.StringNull(),
		},
		{
			name:  "unknown",
			value: types.StringUnknown(),
		},
		{
			name:  "ordinary dimension type",
			value: types.StringValue("fixed"),
		},
		{
			name:  "allocation",
			value: types.StringValue("allocation"),
		},
		{
			name:  "allocation rule",
			value: types.StringValue("allocation_rule"),
		},
		{
			name:  "empty string",
			value: types.StringValue(""),
		},
		{
			name:  "case-sensitive match",
			value: types.StringValue("Attribution"),
		},
		{
			// Attribute attribution tiers share the "attribution" prefix but
			// are unrelated to the deprecated type.
			name:  "attribution tier",
			value: types.StringValue("attribution_tier_1"),
		},
		{
			name:       "attribution",
			value:      types.StringValue("attribution"),
			idHint:     true,
			wantDetail: `Dimension type "attribution" is deprecated and will soon no longer be supported by the DoiT API. Use "allocation_rule" instead. If this block also sets "id", change it from "attribution" to "allocation_rule" as well.`,
		},
		{
			// Report splits: the id of a split origin or target is the
			// allocation rule's id, which does not change.
			name:       "attribution without id hint",
			value:      types.StringValue("attribution"),
			wantDetail: `Dimension type "attribution" is deprecated and will soon no longer be supported by the DoiT API. Use "allocation_rule" instead.`,
		},
		{
			name:       "attribution group",
			value:      types.StringValue("attribution_group"),
			idHint:     true,
			wantDetail: `Dimension type "attribution_group" is deprecated and will soon no longer be supported by the DoiT API. Use "allocation" instead.`,
		},
		{
			name:       "attribution group without id hint",
			value:      types.StringValue("attribution_group"),
			wantDetail: `Dimension type "attribution_group" is deprecated and will soon no longer be supported by the DoiT API. Use "allocation" instead.`,
		},
		{
			name:   "allocation rule with id hint",
			value:  types.StringValue("allocation_rule"),
			idHint: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			request := validator.StringRequest{
				Path:        testPath,
				ConfigValue: test.value,
			}
			response := &validator.StringResponse{}

			deprecatedDimensionsTypeValidator{idHint: test.idHint}.ValidateString(t.Context(), request, response)

			if response.Diagnostics.HasError() {
				t.Fatalf("unexpected errors: %v", response.Diagnostics.Errors())
			}

			wantWarnings := 0
			if test.wantDetail != "" {
				wantWarnings = 1
			}
			if got := response.Diagnostics.WarningsCount(); got != wantWarnings {
				t.Fatalf("warnings = %d, want %d: %v", got, wantWarnings, response.Diagnostics)
			}
			if wantWarnings == 0 {
				return
			}

			diagnostic := response.Diagnostics.Warnings()[0]
			if got := diagnostic.Severity(); got != diag.SeverityWarning {
				t.Errorf("severity = %v, want %v", got, diag.SeverityWarning)
			}
			if got := diagnostic.Summary(); got != deprecatedDimensionsTypeWarningSummary {
				t.Errorf("summary = %q, want %q", got, deprecatedDimensionsTypeWarningSummary)
			}
			if got := diagnostic.Detail(); got != test.wantDetail {
				t.Errorf("detail = %q, want %q", got, test.wantDetail)
			}

			withPath, ok := diagnostic.(diag.DiagnosticWithPath)
			if !ok {
				t.Fatalf("diagnostic is not associated with an attribute path: %T", diagnostic)
			}
			if got := withPath.Path(); !got.Equal(testPath) {
				t.Errorf("path = %s, want %s", got, testPath)
			}
		})
	}
}

func TestDeprecatedDimensionsTypeValidatorResourceSchemaWiring(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	resourceSchemas := map[string]struct {
		schema        resourceschema.Schema
		paths         []string
		pathsNoIDHint []string
	}{
		"budget": {
			schema: resourceSchemaForTest(ctx, &budgetResource{}),
			paths:  []string{"scopes[*].type"},
		},
		"report": {
			schema: resourceSchemaForTest(ctx, &reportResource{}),
			paths:  reportDimensionsTypeAttributePaths,
			pathsNoIDHint: []string{
				"config.splits[*].type",
				"config.splits[*].origin.type",
				"config.splits[*].targets[*].type",
			},
		},
		"alert": {
			schema: resourceSchemaForTest(ctx, &alertResource{}),
			paths:  []string{"config.scopes[*].type"},
		},
	}

	for name, test := range resourceSchemas {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for _, attributePath := range test.paths {
				attribute := resourceStringAttributeAtPath(t, test.schema.Attributes, attributePath)
				assertHasDeprecatedDimensionsTypeValidator(t, attribute.Validators, true)
			}
			for _, attributePath := range test.pathsNoIDHint {
				attribute := resourceStringAttributeAtPath(t, test.schema.Attributes, attributePath)
				assertHasDeprecatedDimensionsTypeValidator(t, attribute.Validators, false)
			}
		})
	}
}

// The dimensions API resolves "allocation_rule"/"allocation" lookups (#443),
// so the deprecation warning is attached to the dimension data source type.
func TestDeprecatedDimensionsTypeValidatorWiredForDimensionDataSource(t *testing.T) {
	t.Parallel()

	var response datasource.SchemaResponse
	(&dimensionDataSource{}).Schema(t.Context(), datasource.SchemaRequest{}, &response)
	if response.Diagnostics.HasError() {
		t.Fatalf("building dimension schema: %v", response.Diagnostics.Errors())
	}

	attribute := dataSourceStringAttributeAtPath(t, response.Schema.Attributes, "type")
	assertHasDeprecatedDimensionsTypeValidator(t, attribute.Validators, true)
}

// The id hint applies to "attribution" only: "attribution_group" and its
// replacement "allocation" share the same allocation ID.
func TestDeprecatedDimensionsTypeValidatorIDHintOnlyForAttribution(t *testing.T) {
	t.Parallel()

	for _, idHint := range []bool{true, false} {
		for value, wantHint := range map[string]bool{"attribution": idHint, "attribution_group": false} {
			response := &validator.StringResponse{}
			deprecatedDimensionsTypeValidator{idHint: idHint}.ValidateString(t.Context(), validator.StringRequest{
				Path:        path.Root("type"),
				ConfigValue: types.StringValue(value),
			}, response)

			if got := strings.Contains(response.Diagnostics.Warnings()[0].Detail(), `"id"`); got != wantHint {
				t.Errorf("%s (idHint %t): id hint present = %t, want %t", value, idHint, got, wantHint)
			}
		}
	}
}

func TestAppendDimensionsTypeDeprecationValidatorsPaths(t *testing.T) {
	t.Parallel()

	newAttributes := func() map[string]resourceschema.Attribute {
		leaf := func() map[string]resourceschema.Attribute {
			return map[string]resourceschema.Attribute{"type": resourceschema.StringAttribute{Optional: true}}
		}
		return map[string]resourceschema.Attribute{
			"top":    resourceschema.StringAttribute{Optional: true},
			"single": resourceschema.SingleNestedAttribute{Attributes: leaf()},
			"list":   resourceschema.ListNestedAttribute{NestedObject: resourceschema.NestedAttributeObject{Attributes: leaf()}},
			"set":    resourceschema.SetNestedAttribute{NestedObject: resourceschema.NestedAttributeObject{Attributes: leaf()}},
			"map":    resourceschema.MapNestedAttribute{NestedObject: resourceschema.NestedAttributeObject{Attributes: leaf()}},
			"nested": resourceschema.SingleNestedAttribute{Attributes: map[string]resourceschema.Attribute{
				"items": resourceschema.ListNestedAttribute{NestedObject: resourceschema.NestedAttributeObject{Attributes: leaf()}},
			}},
		}
	}

	t.Run("resolves every nested attribute kind", func(t *testing.T) {
		t.Parallel()

		attributes := newAttributes()
		appendDimensionsTypeDeprecationValidators(attributes,
			"top", "single.type", "list[*].type", "set[*].type", "map[*].type", "nested.items[*].type")

		assertHasDeprecatedDimensionsTypeValidator(t, attributes["top"].(resourceschema.StringAttribute).Validators, true)
		assertHasDeprecatedDimensionsTypeValidator(t, attributes["single"].(resourceschema.SingleNestedAttribute).Attributes["type"].(resourceschema.StringAttribute).Validators, true)
		assertHasDeprecatedDimensionsTypeValidator(t, attributes["list"].(resourceschema.ListNestedAttribute).NestedObject.Attributes["type"].(resourceschema.StringAttribute).Validators, true)
		assertHasDeprecatedDimensionsTypeValidator(t, attributes["set"].(resourceschema.SetNestedAttribute).NestedObject.Attributes["type"].(resourceschema.StringAttribute).Validators, true)
		assertHasDeprecatedDimensionsTypeValidator(t, attributes["map"].(resourceschema.MapNestedAttribute).NestedObject.Attributes["type"].(resourceschema.StringAttribute).Validators, true)
		items := attributes["nested"].(resourceschema.SingleNestedAttribute).Attributes["items"].(resourceschema.ListNestedAttribute)
		assertHasDeprecatedDimensionsTypeValidator(t, items.NestedObject.Attributes["type"].(resourceschema.StringAttribute).Validators, true)
	})

	for name, attributePath := range map[string]string{
		"missing root":      "nope.type",
		"missing leaf":      "list[*].nope",
		"non-nested parent": "top.type",
		"non-string leaf":   "list",
	} {
		t.Run("panics on "+name, func(t *testing.T) {
			t.Parallel()

			defer func() {
				if recover() == nil {
					t.Errorf("expected panic for path %q", attributePath)
				}
			}()
			appendDimensionsTypeDeprecationValidators(newAttributes(), attributePath)
		})
	}
}

func TestDeprecatedDimensionsTypeValidatorDataSourceSchemaWiring(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	t.Run("report query", func(t *testing.T) {
		t.Parallel()

		var response datasource.SchemaResponse
		(&reportQueryDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &response)
		if response.Diagnostics.HasError() {
			t.Fatalf("building report query schema: %v", response.Diagnostics.Errors())
		}

		for _, attributePath := range reportDimensionsTypeAttributePaths {
			attribute := dataSourceStringAttributeAtPath(t, response.Schema.Attributes, attributePath)
			assertHasDeprecatedDimensionsTypeValidator(t, attribute.Validators, true)
		}
		for _, attributePath := range reportSplitTypeAttributePaths {
			attribute := dataSourceStringAttributeAtPath(t, response.Schema.Attributes, attributePath)
			assertHasDeprecatedDimensionsTypeValidator(t, attribute.Validators, false)
		}
	})
}

type resourceWithSchema interface {
	Schema(context.Context, resource.SchemaRequest, *resource.SchemaResponse)
}

func resourceSchemaForTest(ctx context.Context, providerResource resourceWithSchema) resourceschema.Schema {
	var response resource.SchemaResponse
	providerResource.Schema(ctx, resource.SchemaRequest{}, &response)
	return response.Schema
}

func resourceStringAttributeAtPath(t *testing.T, attributes map[string]resourceschema.Attribute, attributePath string) resourceschema.StringAttribute {
	t.Helper()

	segments := strings.Split(attributePath, ".")
	for index, segment := range segments {
		name := strings.TrimSuffix(segment, "[*]")
		attribute, ok := attributes[name]
		if !ok {
			t.Fatalf("resource attribute %q not found while resolving %q", name, attributePath)
		}

		if index == len(segments)-1 {
			stringAttribute, ok := attribute.(resourceschema.StringAttribute)
			if !ok {
				t.Fatalf("resource attribute %q has type %T, want schema.StringAttribute", attributePath, attribute)
			}
			return stringAttribute
		}

		switch nestedAttribute := attribute.(type) {
		case resourceschema.SingleNestedAttribute:
			attributes = nestedAttribute.Attributes
		case resourceschema.ListNestedAttribute:
			attributes = nestedAttribute.NestedObject.Attributes
		default:
			t.Fatalf("resource attribute %q has non-nested type %T while resolving %q", name, attribute, attributePath)
		}
	}

	t.Fatalf("resource attribute path %q did not resolve", attributePath)
	return resourceschema.StringAttribute{}
}

func dataSourceStringAttributeAtPath(t *testing.T, attributes map[string]datasourceschema.Attribute, attributePath string) datasourceschema.StringAttribute {
	t.Helper()

	segments := strings.Split(attributePath, ".")
	for index, segment := range segments {
		name := strings.TrimSuffix(segment, "[*]")
		attribute, ok := attributes[name]
		if !ok {
			t.Fatalf("data source attribute %q not found while resolving %q", name, attributePath)
		}

		if index == len(segments)-1 {
			stringAttribute, ok := attribute.(datasourceschema.StringAttribute)
			if !ok {
				t.Fatalf("data source attribute %q has type %T, want schema.StringAttribute", attributePath, attribute)
			}
			return stringAttribute
		}

		switch nestedAttribute := attribute.(type) {
		case datasourceschema.SingleNestedAttribute:
			attributes = nestedAttribute.Attributes
		case datasourceschema.ListNestedAttribute:
			attributes = nestedAttribute.NestedObject.Attributes
		default:
			t.Fatalf("data source attribute %q has non-nested type %T while resolving %q", name, attribute, attributePath)
		}
	}

	t.Fatalf("data source attribute path %q did not resolve", attributePath)
	return datasourceschema.StringAttribute{}
}

func assertHasDeprecatedDimensionsTypeValidator(t *testing.T, validators []validator.String, wantIDHint bool) {
	t.Helper()

	var found []deprecatedDimensionsTypeValidator
	for _, candidate := range validators {
		if v, ok := candidate.(deprecatedDimensionsTypeValidator); ok {
			found = append(found, v)
		}
	}
	if len(found) != 1 {
		t.Fatalf("deprecated dimension type validator count = %d, want 1", len(found))
	}
	if found[0].idHint != wantIDHint {
		t.Errorf("deprecated dimension type validator idHint = %t, want %t", found[0].idHint, wantIDHint)
	}
}
