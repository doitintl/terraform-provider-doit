package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

const deprecatedDimensionsTypeWarningSummary = "Deprecated Dimension Type"

var (
	_ validator.String = deprecatedDimensionsTypeValidator{}

	reportDimensionsTypeAttributePaths = []string{
		"config.dimensions[*].type",
		"config.filters[*].type",
		"config.group[*].type",
	}

	// reportSplitTypeAttributePaths are the report split type attributes. A
	// split's id is an allocation group id and an origin's or target's id an
	// allocation rule id, never the type name, so their deprecation warnings
	// carry no id hint.
	reportSplitTypeAttributePaths = []string{
		"config.splits[*].type",
		"config.splits[*].origin.type",
		"config.splits[*].targets[*].type",
	}
)

// deprecatedDimensionsTypeValidator warns users when they configure a legacy
// attribution dimension type that has been superseded by allocations.
//
// idHint adds the advice to change the id along with the type. Set it where
// the id of an "attribution" type is the type name itself (dimensions,
// filters, group, scopes, doit_dimension), not where it is an object id
// (report splits).
type deprecatedDimensionsTypeValidator struct {
	idHint bool
}

func (v deprecatedDimensionsTypeValidator) Description(_ context.Context) string {
	return "Warns when a deprecated attribution dimension type is configured."
}

func (v deprecatedDimensionsTypeValidator) MarkdownDescription(_ context.Context) string {
	return "Warns when a deprecated attribution dimension type is configured."
}

func (v deprecatedDimensionsTypeValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	var replacement, idHint string
	switch value {
	case "attribution":
		replacement = "allocation_rule"
		// The API pairs each type with its own id and rejects a mix
		// (400 for alert and budget scopes, 404 for dimension lookups).
		if v.idHint {
			idHint = ` If this block also sets "id", change it from "attribution" to "allocation_rule" as well.`
		}
	case "attribution_group":
		// The id is the allocation ID, which does not change.
		replacement = "allocation"
	default:
		return
	}

	resp.Diagnostics.AddAttributeWarning(
		req.Path,
		deprecatedDimensionsTypeWarningSummary,
		fmt.Sprintf(
			"Dimension type %q is deprecated and will soon no longer be supported by the DoiT API. Use %q instead.%s",
			value,
			replacement,
			idHint,
		),
	)
}

// appendDimensionsTypeDeprecationValidators adds the shared warning validator,
// with the id hint, to generated resource schema attributes without modifying
// generated files. Paths use dotted notation and [*] for nested collection
// elements.
func appendDimensionsTypeDeprecationValidators(attributes map[string]schema.Attribute, attributePaths ...string) {
	updateStringAttributesAtPaths(attributes, "appendDimensionsTypeDeprecationValidators", func(attribute schema.StringAttribute) schema.StringAttribute {
		attribute.Validators = append(attribute.Validators, deprecatedDimensionsTypeValidator{idHint: true})
		return attribute
	}, attributePaths...)
}

// appendSplitTypeDeprecationValidators adds the shared warning validator,
// without the id hint, to the report split type attributes.
func appendSplitTypeDeprecationValidators(attributes map[string]schema.Attribute) {
	updateStringAttributesAtPaths(attributes, "appendSplitTypeDeprecationValidators", func(attribute schema.StringAttribute) schema.StringAttribute {
		attribute.Validators = append(attribute.Validators, deprecatedDimensionsTypeValidator{})
		return attribute
	}, reportSplitTypeAttributePaths...)
}

// updateStringAttributesAtPaths applies update to the string attribute at each
// path and panics when a path does not resolve to a string attribute, so a
// renamed generated attribute fails loudly instead of silently losing its
// hand-written additions. caller names the public helper in the panic message.
func updateStringAttributesAtPaths(
	attributes map[string]schema.Attribute,
	caller string,
	update func(schema.StringAttribute) schema.StringAttribute,
	attributePaths ...string,
) {
	for _, attributePath := range attributePaths {
		if updateStringAttributeAtPath(attributes, strings.Split(attributePath, "."), update) {
			continue
		}

		panic(fmt.Sprintf(
			"%s: string attribute path %q not found in schema",
			caller,
			attributePath,
		))
	}
}

func updateStringAttributeAtPath(attributes map[string]schema.Attribute, segments []string, update func(schema.StringAttribute) schema.StringAttribute) bool {
	name := strings.TrimSuffix(segments[0], "[*]")
	attribute, ok := attributes[name]
	if !ok {
		return false
	}

	if len(segments) == 1 {
		stringAttribute, ok := attribute.(schema.StringAttribute)
		if !ok {
			return false
		}

		attributes[name] = update(stringAttribute)
		return true
	}

	switch nestedAttribute := attribute.(type) {
	case schema.SingleNestedAttribute:
		return updateStringAttributeAtPath(nestedAttribute.Attributes, segments[1:], update)
	case schema.ListNestedAttribute:
		return updateStringAttributeAtPath(nestedAttribute.NestedObject.Attributes, segments[1:], update)
	case schema.SetNestedAttribute:
		return updateStringAttributeAtPath(nestedAttribute.NestedObject.Attributes, segments[1:], update)
	case schema.MapNestedAttribute:
		return updateStringAttributeAtPath(nestedAttribute.NestedObject.Attributes, segments[1:], update)
	default:
		return false
	}
}
