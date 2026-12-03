package provider

import (
	"strings"

	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// The generated description of config.exclude_partial_intervals ends with the API's
// own default sentence ("If omitted, a new report or query uses false and an update
// keeps the current value"). That is not what the resource does: the attribute has a
// schema default, so omitting it from a config block plans false and an update sends
// it. The sentence is replaced by what the provider does.
const (
	excludePartialIntervalsOmittedMarker = " If omitted, "

	excludePartialIntervalsResourceNote = "If omitted from the `config` block, the option is off (`false`): removing the attribute " +
		"switches it off again, also when it was turned on in the console. A report declared without a `config` block keeps the " +
		"stored option, like the rest of its configuration. " +
		"A time range that is always inside the current interval, for example `time_range.mode = \"current\"` with " +
		"`unit = \"quarter\"` and `time_interval = \"quarter\"`, plans with a warning: the API saves the report, but running it fails. " +
		"With a `secondary_time_range` the API rejects it, and the plan fails. " + excludePartialIntervalsLegacyNote

	excludePartialIntervalsQueryNote = "If omitted, the query runs with the option off, and the attribute stays null in the data source's `config`, " +
		"like the other omitted `config` attributes. A time range that is always inside the current interval, for example " +
		"`time_range.mode = \"current\"` with `unit = \"quarter\"` and `time_interval = \"quarter\"`, is rejected at plan time. " +
		excludePartialIntervalsLegacyNote

	excludePartialIntervalsLegacyNote = "The option has no effect with the legacy `time_interval` values `dayCumSum`, `isoweek` and `week_day`."
)

// excludePartialIntervalsDescription replaces the generated default sentence of a
// description with note. A description without the sentence only gets the note.
func excludePartialIntervalsDescription(description, note string) string {
	if idx := strings.LastIndex(description, excludePartialIntervalsOmittedMarker); idx >= 0 {
		description = description[:idx]
	}
	if note == "" {
		return description
	}
	return description + " " + note
}

// describeExcludePartialIntervals rewrites the description of
// config.exclude_partial_intervals in a schema derived from the report resource
// schema (doit_report and doit_report_query). It panics when the attribute is
// missing, so a renamed generated attribute fails loudly in the unit tests.
func describeExcludePartialIntervals(attributes map[string]schema.Attribute, note string) {
	configAttr, ok := attributes["config"].(schema.SingleNestedAttribute)
	if !ok {
		panic("describeExcludePartialIntervals: config attribute not found in schema")
	}
	attr, ok := configAttr.Attributes["exclude_partial_intervals"].(schema.BoolAttribute)
	if !ok {
		panic("describeExcludePartialIntervals: config.exclude_partial_intervals not found in schema")
	}
	attr.Description = excludePartialIntervalsDescription(attr.Description, strings.ReplaceAll(note, "`", ""))
	attr.MarkdownDescription = excludePartialIntervalsDescription(attr.MarkdownDescription, note)
	configAttr.Attributes["exclude_partial_intervals"] = attr
	attributes["config"] = configAttr
}

// describeExcludePartialIntervalsDataSource drops the generated default sentence from
// the read-only doit_report data source attribute: it reports the stored option and
// has no default of its own.
func describeExcludePartialIntervalsDataSource(attributes map[string]dsschema.Attribute) {
	configAttr, ok := attributes["config"].(dsschema.SingleNestedAttribute)
	if !ok {
		panic("describeExcludePartialIntervalsDataSource: config attribute not found in schema")
	}
	attr, ok := configAttr.Attributes["exclude_partial_intervals"].(dsschema.BoolAttribute)
	if !ok {
		panic("describeExcludePartialIntervalsDataSource: config.exclude_partial_intervals not found in schema")
	}
	attr.Description = excludePartialIntervalsDescription(attr.Description, "")
	attr.MarkdownDescription = excludePartialIntervalsDescription(attr.MarkdownDescription, "")
	configAttr.Attributes["exclude_partial_intervals"] = attr
	attributes["config"] = configAttr
}
