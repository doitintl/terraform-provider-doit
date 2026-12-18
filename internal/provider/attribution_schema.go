package provider

import (
	"fmt"
	"strings"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// DoiT Attribute attributions (Attribution Center sets) are queried with the
// report data source "attribution", the tier dimension types
// attribution_tier_1/2/3, and the mapping dimension type attribution_mapping.
// They are unrelated to the deprecated "attribution" and "attribution_group"
// dimension types, which are the old names of allocation rules and allocations
// (see dimensions_type_validator.go).
//
// The API only runs them as ad-hoc queries (doit_report_query): report
// create/PATCH reject the "attribution" data source, reports reject tier and
// mapping dimensions without it, and alert and budget scopes do not take tier
// or mapping dimensions. In addition, attribution_mapping is only accepted in
// group and filters (not dimensions); its id is the mapping field name, joined
// on tier 1. The API spec gives those requests their own enums without the
// Attribute values, so the generated schemas of doit_report, doit_alert and
// doit_budget already reject them. doit_report_query derives its schema from
// doit_report, so it restores the values here.

const (
	attributionReportDataSource = string(models.CloudAnalyticsExternalConfigDataSourceAttribution)

	attributionMappingType = string(models.DimensionsTypesAttributionMapping)

	attributionReportReadOnlySummary = "Attribution Reports Are Read-Only"

	attributeAttributionsGuideURL = "https://registry.terraform.io/providers/doitintl/doit/latest/docs/guides/attribute_attributions"
)

// isAttributionTierType reports whether value is one of the Attribute
// attribution tier dimension types.
func isAttributionTierType(value string) bool {
	switch models.DimensionsTypes(value) {
	case models.DimensionsTypesAttributionTier1, models.DimensionsTypesAttributionTier2, models.DimensionsTypesAttributionTier3:
		return true
	default:
		return false
	}
}

// isAttributionMappingType reports whether value is the Attribute attribution
// mapping dimension type.
func isAttributionMappingType(value string) bool {
	return models.DimensionsTypes(value) == models.DimensionsTypesAttributionMapping
}

var attributionReportReadOnlyDetail = fmt.Sprintf(
	"The %q data source queries DoiT Attribute attributions, and the DoiT API cannot create or update "+
		"reports that use it. Run the query with the doit_report_query data source instead; saved "+
		"attribution reports can be read with the doit_report data source. See %s",
	attributionReportDataSource,
	attributeAttributionsGuideURL,
)

// Values doit_report_query accepts. The report resource's generated schema leaves
// out the Attribute values, which only an ad-hoc query can use, so the query
// schema lists its own. TestReportQueryAttributionValuesExtendReportResource
// keeps these in step with the generated enums.
var (
	reportQueryDataSources = []string{
		string(models.CloudAnalyticsExternalConfigDataSourceBilling),
		string(models.CloudAnalyticsExternalConfigDataSourceBqlens),
		string(models.CloudAnalyticsExternalConfigDataSourceBillingDatahub),
		string(models.CloudAnalyticsExternalConfigDataSourceKubernetesUtilization),
		string(models.CloudAnalyticsExternalConfigDataSourceAttribution),
	}

	reportQueryDimensionsTypes = []string{
		string(models.DimensionsTypesDatetime),
		string(models.DimensionsTypesFixed),
		string(models.DimensionsTypesOptional),
		string(models.DimensionsTypesLabel),
		string(models.DimensionsTypesTag),
		string(models.DimensionsTypesProjectLabel),
		string(models.DimensionsTypesSystemLabel),
		string(models.DimensionsTypesAttribution),
		string(models.DimensionsTypesAttributionGroup),
		string(models.DimensionsTypesAllocation),
		string(models.DimensionsTypesAllocationRule),
		string(models.DimensionsTypesGke),
		string(models.DimensionsTypesGkeLabel),
		string(models.DimensionsTypesAttributionTier1),
		string(models.DimensionsTypesAttributionTier2),
		string(models.DimensionsTypesAttributionTier3),
		string(models.DimensionsTypesAttributionMapping),
	}

	// reportQueryColumnDimensionsTypes are the dimension types accepted in
	// doit_report_query's config.dimensions (attribution_mapping is only
	// supported in group and filters).
	reportQueryColumnDimensionsTypes = []string{
		string(models.DimensionsTypesDatetime),
		string(models.DimensionsTypesFixed),
		string(models.DimensionsTypesOptional),
		string(models.DimensionsTypesLabel),
		string(models.DimensionsTypesTag),
		string(models.DimensionsTypesProjectLabel),
		string(models.DimensionsTypesSystemLabel),
		string(models.DimensionsTypesAttribution),
		string(models.DimensionsTypesAttributionGroup),
		string(models.DimensionsTypesAllocation),
		string(models.DimensionsTypesAllocationRule),
		string(models.DimensionsTypesGke),
		string(models.DimensionsTypesGkeLabel),
		string(models.DimensionsTypesAttributionTier1),
		string(models.DimensionsTypesAttributionTier2),
		string(models.DimensionsTypesAttributionTier3),
	}

	reportQueryMappingDimensionsTypeAttributePaths = []string{
		"config.filters[*].type",
		"config.group[*].type",
	}

	reportQueryColumnDimensionsTypeAttributePaths = []string{
		"config.dimensions[*].type",
	}
)

// Documentation notes appended to the generated attribute descriptions of the
// resources that cannot use the Attribute values.
const (
	attributionTierTypeNote = "The DoiT Attribute attribution types (`attribution_tier_1`, `attribution_tier_2`, " +
		"`attribution_tier_3` and `attribution_mapping`) are only available in the `doit_report_query` data source. " +
		"They are unrelated to the deprecated `attribution` type. See the [Attribute attributions guide](../guides/attribute_attributions)."
	attributionTierTypePlainNote = "The DoiT Attribute attribution types (attribution_tier_1, attribution_tier_2, " +
		"attribution_tier_3 and attribution_mapping) are only available in the doit_report_query data source. " +
		"They are unrelated to the deprecated attribution type."

	attributionDataSourceReadOnlyNote = "The DoiT Attribute `attribution` data source is only available in the " +
		"`doit_report_query` data source, because the API cannot save attribution reports. " +
		"See the [Attribute attributions guide](../guides/attribute_attributions)."
	attributionDataSourceReadOnlyPlainNote = "The DoiT Attribute attribution data source is only available in the " +
		"doit_report_query data source, because the API cannot save attribution reports."
)

// describeAttributionTierTypes appends the tier type note to the dimension type
// attributes at attributePaths, whose generated enum leaves the tier types out.
func describeAttributionTierTypes(attributes map[string]schema.Attribute, attributePaths ...string) {
	updateStringAttributesAtPaths(attributes, "describeAttributionTierTypes", func(attribute schema.StringAttribute) schema.StringAttribute {
		attribute.Description = appendDescriptionNote(attribute.Description, attributionTierTypePlainNote)
		attribute.MarkdownDescription = appendDescriptionNote(attribute.MarkdownDescription, attributionTierTypeNote)
		return attribute
	}, attributePaths...)
}

// describeAttributionReportDataSource appends the read-only note to the report
// data source attribute, whose generated enum leaves "attribution" out.
func describeAttributionReportDataSource(attributes map[string]schema.Attribute, attributePath string) {
	updateStringAttributesAtPaths(attributes, "describeAttributionReportDataSource", func(attribute schema.StringAttribute) schema.StringAttribute {
		attribute.Description = appendDescriptionNote(attribute.Description, attributionDataSourceReadOnlyPlainNote)
		attribute.MarkdownDescription = appendDescriptionNote(attribute.MarkdownDescription, attributionDataSourceReadOnlyNote)
		return attribute
	}, attributePath)
}

// Documentation for doit_report_query, the one place attribution queries work.
const (
	attributionQueryDataSourceNote = "`attribution` queries one DoiT Attribute attribution. It needs an Attribute " +
		"subscription and at least one `attribution_tier_1`, `attribution_tier_2` or `attribution_tier_3` dimension " +
		"in `group`, `dimensions` or `filters`, all with the same attribution `id`. See the " +
		"[Attribute attributions guide](../guides/attribute_attributions)."
	attributionQueryDataSourcePlainNote = "attribution queries one DoiT Attribute attribution. It needs an Attribute " +
		"subscription and at least one attribution_tier_1, attribution_tier_2 or attribution_tier_3 dimension " +
		"in group, dimensions or filters, all with the same attribution id."

	attributionQueryTierTypeNote = "The `attribution_tier_1`, `attribution_tier_2` and `attribution_tier_3` types " +
		"select DoiT Attribute attributions and require `data_source = \"attribution\"`; their `id` is the " +
		"attribution set ID with `-` replaced by `_`. The `attribution_mapping` type selects a field of the customer's " +
		"Attribute attribution mapping joined on tier 1 (in `group` and `filters` only, alongside at least one tier " +
		"dimension); its `id` is the mapping field name. They are unrelated to the deprecated `attribution` type. " +
		"See the [Attribute attributions guide](../guides/attribute_attributions)."
	attributionQueryTierTypePlainNote = "The attribution_tier_1, attribution_tier_2 and attribution_tier_3 types " +
		"select DoiT Attribute attributions and require data_source = \"attribution\"; their id is the " +
		"attribution set ID with - replaced by _. The attribution_mapping type selects a field of the customer's " +
		"Attribute attribution mapping joined on tier 1 (in group and filters only, alongside at least one tier " +
		"dimension); its id is the mapping field name. They are unrelated to the deprecated attribution type."

	attributionQueryColumnTierTypeNote = "The `attribution_tier_1`, `attribution_tier_2` and `attribution_tier_3` types " +
		"select DoiT Attribute attributions and require `data_source = \"attribution\"`; their `id` is the " +
		"attribution set ID with `-` replaced by `_`. `attribution_mapping` is only available in `group` and `filters`. " +
		"They are unrelated to the deprecated `attribution` type. " +
		"See the [Attribute attributions guide](../guides/attribute_attributions)."
	attributionQueryColumnTierTypePlainNote = "The attribution_tier_1, attribution_tier_2 and attribution_tier_3 types " +
		"select DoiT Attribute attributions and require data_source = \"attribution\"; their id is the " +
		"attribution set ID with - replaced by _. attribution_mapping is only available in group and filters. " +
		"They are unrelated to the deprecated attribution type."
)

// possibleValuesLine formats an enum the way the generated descriptions do.
func possibleValuesLine(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = "`" + value + "`"
	}
	return "Possible values: " + strings.Join(quoted, ", ")
}

// allowAttributionQueryValues makes the report config attributes that
// doit_report_query derives its schema from accept the Attribute values and
// describes them. It replaces the generated enum validators and descriptions of
// config.data_source and the dimension type attributes, because those describe
// report create and update requests, which reject the Attribute values.
func allowAttributionQueryValues(attributes map[string]schema.Attribute) {
	updateStringAttributesAtPaths(attributes, "allowAttributionQueryValues", func(attribute schema.StringAttribute) schema.StringAttribute {
		description := "Data source of the query.\n" +
			"When omitted, the API resolves the data source to `billing-datahub` if the customer has DataHub metrics configured, otherwise `billing`.\n" +
			possibleValuesLine(reportQueryDataSources)
		attribute.Validators = []validator.String{stringvalidator.OneOf(reportQueryDataSources...)}
		attribute.Description = appendDescriptionNote(description, attributionQueryDataSourcePlainNote)
		attribute.MarkdownDescription = appendDescriptionNote(description, attributionQueryDataSourceNote)
		return attribute
	}, "config.data_source")

	updateStringAttributesAtPaths(attributes, "allowAttributionQueryValues", func(attribute schema.StringAttribute) schema.StringAttribute {
		description := "Dimension type. Pair it with `id`; list the valid `id` and `type` pairs of your account with the " +
			"`doit_dimensions` data source. `allocation_rule` replaces `attribution`; `allocation` replaces `attribution_group`.\n" +
			possibleValuesLine(reportQueryDimensionsTypes)
		attribute.Validators = []validator.String{stringvalidator.OneOf(reportQueryDimensionsTypes...)}
		attribute.Description = appendDescriptionNote(description, attributionQueryTierTypePlainNote)
		attribute.MarkdownDescription = appendDescriptionNote(description, attributionQueryTierTypeNote)
		return attribute
	}, reportQueryMappingDimensionsTypeAttributePaths...)

	updateStringAttributesAtPaths(attributes, "allowAttributionQueryValues", func(attribute schema.StringAttribute) schema.StringAttribute {
		description := "Dimension type. Pair it with `id`; list the valid `id` and `type` pairs of your account with the " +
			"`doit_dimensions` data source. `allocation_rule` replaces `attribution`; `allocation` replaces `attribution_group`.\n" +
			possibleValuesLine(reportQueryColumnDimensionsTypes)
		attribute.Validators = []validator.String{stringvalidator.OneOf(reportQueryColumnDimensionsTypes...)}
		attribute.Description = appendDescriptionNote(description, attributionQueryColumnTierTypePlainNote)
		attribute.MarkdownDescription = appendDescriptionNote(description, attributionQueryColumnTierTypeNote)
		return attribute
	}, reportQueryColumnDimensionsTypeAttributePaths...)
}

// Documentation note for the doit_dimension type input.
const (
	attributionTierDimensionNote = "The `attribution_tier_1`, `attribution_tier_2`, `attribution_tier_3` and `attribution_mapping` types " +
		"select DoiT Attribute attributions; use the `doit_dimensions` data source to list the ones your account " +
		"has data for. They are unrelated to the deprecated `attribution` type. See the " +
		"[Attribute attributions guide](../guides/attribute_attributions)."
	attributionTierDimensionPlainNote = "The attribution_tier_1, attribution_tier_2, attribution_tier_3 and attribution_mapping types " +
		"select DoiT Attribute attributions; use the doit_dimensions data source to list the ones your account " +
		"has data for. They are unrelated to the deprecated attribution type."
)
