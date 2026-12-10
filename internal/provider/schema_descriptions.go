package provider

import (
	"fmt"

	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// Helpers that rewrite the descriptions of generated schemas, where the
// spec's wording does not fit the Terraform resource or data source.

// setAttributeDescriptions replaces the descriptions of the named attributes.
func setAttributeDescriptions(attributes map[string]schema.Attribute, descriptions map[string]string) {
	for name, description := range descriptions {
		switch a := attributes[name].(type) {
		case schema.StringAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case schema.Int64Attribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case schema.BoolAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case schema.ListAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case schema.SetAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case schema.SingleNestedAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case schema.ListNestedAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		default:
			// Only the kinds the schemas that call it use are supported; any
			// other kind panics instead of silently keeping its description.
			panic(fmt.Sprintf("setAttributeDescriptions: unsupported attribute %q (%T)", name, a))
		}
	}
}

// setDataSourceAttributeDescriptions is setAttributeDescriptions for data
// source schemas.
func setDataSourceAttributeDescriptions(attributes map[string]dsschema.Attribute, descriptions map[string]string) {
	for name, description := range descriptions {
		switch a := attributes[name].(type) {
		case dsschema.StringAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case dsschema.ListAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case dsschema.Int64Attribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case dsschema.BoolAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case dsschema.SetAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case dsschema.MapAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case dsschema.SingleNestedAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		case dsschema.ListNestedAttribute:
			a.Description, a.MarkdownDescription = description, description
			attributes[name] = a
		default:
			// Only the kinds the schemas that call it use are supported; any
			// other kind panics instead of silently keeping its description.
			panic(fmt.Sprintf("setDataSourceAttributeDescriptions: unsupported attribute %q (%T)", name, a))
		}
	}
}

// appendDescriptionNote appends note as its own line of a generated description.
func appendDescriptionNote(description, note string) string {
	if description == "" {
		return note
	}
	return description + "\n" + note
}
