// Package provider implements the doit_report_query data source.
//
// This is a hand-written data source because the query endpoint is POST-based
// and the code generator only supports GET endpoints for data sources. The
// config schema is derived from the generated doit_report resource schema via
// a recursive converter, avoiding ~800 lines of duplication.
//
// Like report_result, the output uses a JSON string for dynamic result data
// since report rows contain mixed types (string, number, null) that cannot
// be represented in Terraform's static type system.
package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	rsschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Compile-time interface checks.
var _ datasource.DataSource = (*reportQueryDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*reportQueryDataSource)(nil)
var _ datasource.DataSourceWithValidateConfig = (*reportQueryDataSource)(nil)
var _ datasource.DataSourceWithConfigValidators = (*reportQueryDataSource)(nil)

// NewReportQueryDataSource creates a new instance of the data source.
func NewReportQueryDataSource() datasource.DataSource {
	return &reportQueryDataSource{}
}

// reportQueryDataSource implements datasource.DataSource for ad-hoc report queries.
type reportQueryDataSource struct {
	client *models.ClientWithResponses
}

// reportQueryDataSourceModel is the Terraform state model.
type reportQueryDataSourceModel struct {
	// Input: reuses the generated ConfigValue type from the report resource.
	Config     resource_report.ConfigValue `tfsdk:"config"`
	FileOutput types.String                `tfsdk:"file_output"`

	// Outputs
	ResultJSON    types.String   `tfsdk:"result_json"`
	CacheHit      types.Bool     `tfsdk:"cache_hit"`
	RowCount      types.Int64    `tfsdk:"row_count"`
	FileOutputURL types.String   `tfsdk:"file_output_url"`
	Timeouts      timeouts.Value `tfsdk:"timeouts"`
}

func (d *reportQueryDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_report_query"
}

func (d *reportQueryDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	// Get the generated report resource schema and extract its "config" attribute.
	reportSchema := resource_report.ReportResourceSchema(ctx)
	allowAttributionQueryValues(reportSchema.Attributes)
	appendDimensionsTypeDeprecationValidators(reportSchema.Attributes, reportDimensionsTypeAttributePaths...)
	rejectNullCollectionElements(reportSchema.Attributes)
	describeExcludePartialIntervals(reportSchema.Attributes, excludePartialIntervalsQueryNote)
	configAttr, ok := reportSchema.Attributes["config"].(rsschema.SingleNestedAttribute)
	if !ok {
		resp.Diagnostics.AddError(
			"Internal Error",
			"Could not convert report config schema to SingleNestedAttribute. Please report this issue to the provider developers.",
		)
		return
	}

	// Convert the resource config attribute to a data source config attribute.
	dsConfigAttrs, convertDiags := convertResourceAttrsToDataSource(configAttr.Attributes)
	resp.Diagnostics.Append(convertDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Schema = dsschema.Schema{
		Description: "Runs an ad-hoc Cloud Analytics query without persisting a report." +
			"\n\nThe query is executed with the provided config and results are returned" +
			" as a JSON string in result_json. Use Terraform's jsondecode() to parse." +
			"\n\nNote: Query results are dynamic — they change over time as new billing" +
			" data is ingested. Every terraform plan will re-execute the query." +
			" Set file_output to pdf, png, csv, or json to receive a signed file_output_url." +
			" The URL lasts up to 7 days. A failed render leaves the result available and the URL null. When a file is rendered, the API clears rows from result_json (the rows are in the file) and row_count is null. With json, the API also omits secondaryRows and forecastRows from result_json; the file holds the full result. Use file_output = \"json\" (the full result as a file) or \"csv\" (rows only) for results too large to return inline; without it, an oversized result fails with a \"too large\" error." +
			"\n\nThe result_json field contains the full result object, including the" +
			" schema (column definitions: name, type, and optional unit, currency, aggregation, and id)," +
			" rows (data), forecastRows (forecast data), secondaryRows (secondary time range data)," +
			" cacheHit (whether results were served from cache), and optional details (such as valueAliases).",
		MarkdownDescription: "Runs an ad-hoc Cloud Analytics query without persisting a report." +
			"\n\nThe query is executed with the provided config and results are returned" +
			" as a JSON string in `result_json`. Use Terraform's `jsondecode()` to parse." +
			"\n\n~> **Note:** Query results are dynamic — they change over time as new" +
			" billing data is ingested. Every `terraform plan` will re-execute the query." +
			" Set `file_output` to `pdf`, `png`, `csv`, or `json` to receive a signed `file_output_url`." +
			"\n\nThe signed URL lasts up to seven days. If rendering fails, `file_output_url` is null while `result_json` remains available; read the data source again to request a new URL. When a file is rendered, the API clears `rows` from `result_json` (the rows are in the file) and `row_count` is null. With `json`, the API also omits `secondaryRows` and `forecastRows` from `result_json`; the file holds the full result. Use `file_output = \"json\"` (the full result as a file) or `\"csv\"` (rows only) for results too large to return inline; without it, an oversized result fails with a \"too large\" error. The download example stores the URL and file contents in Terraform state, so protect that state appropriately." +
			"\n\nThe `result_json` field contains the full result object including:" +
			"\n\n- `schema`: Array of column metadata objects (`name`, `type`, and optional `unit`, `currency`, `aggregation`, and `id` for allocation dimensions)" +
			"\n- `rows`: Array of data rows, where each row is an array of cell values (`string`, `number`, or `null`)" +
			"\n- `forecastRows`: Array of forecast data rows (if applicable)" +
			"\n- `secondaryRows`: Array of secondary time range rows (if applicable)" +
			"\n- `cacheHit`: Whether results were served from cache" +
			"\n- `details`: Optional metadata about the result, such as `valueAliases` (display aliases for values that appear in `rows`, keyed by dimension ID and stored value)",
		Attributes: map[string]dsschema.Attribute{
			// --- Input ---
			"config": dsschema.SingleNestedAttribute{
				Attributes:          dsConfigAttrs,
				CustomType:          configAttr.CustomType,
				Required:            true,
				Description:         "The report configuration. Same structure as the config attribute on the doit_report resource.",
				MarkdownDescription: "The report configuration. Same structure as the `config` attribute on the `doit_report` resource.",
			},
			"file_output": dsschema.StringAttribute{
				Description:         "Optional file format to render from the query result: pdf, png, csv, or json. When a file is rendered, the API clears rows from result_json (the rows are in the file) and row_count is null. With json, the API also omits secondaryRows and forecastRows from result_json; the file holds the full result. Use file_output = \"json\" (the full result as a file) or \"csv\" (rows only) for results too large to return inline; without it, an oversized result fails with a \"too large\" error.",
				MarkdownDescription: "Optional file format to render from the query result: `pdf`, `png`, `csv`, or `json`. When a file is rendered, the API clears `rows` from `result_json` (the rows are in the file) and `row_count` is null. With `json`, the API also omits `secondaryRows` and `forecastRows` from `result_json`; the file holds the full result. Use `file_output = \"json\"` (the full result as a file) or `\"csv\"` (rows only) for results too large to return inline; without it, an oversized result fails with a \"too large\" error.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.OneOf("pdf", "png", "csv", "json")},
			},

			// --- Outputs ---
			"result_json": dsschema.StringAttribute{
				Description: "The full query result as a JSON string. " +
					"Contains schema (column definitions including name, type, and optional unit, currency, aggregation, and id), rows (data), and metadata (cacheHit, optional details with valueAliases). " +
					"Use jsondecode() to parse.",
				MarkdownDescription: "The full query result as a JSON string. Use `jsondecode()` to parse." +
					"\n\nStructure of the decoded JSON object:" +
					"\n\n- `schema`: Array of column definitions: `name` (string), `type` (string: `string`, `float`, `integer`, `timestamp`), and optional fields `unit` (`currency`, `number`, `percent`), `currency` (ISO 4217 code), `aggregation` (`total`, `percent_total`, `percent_col`, `percent_row`, `total_over_total`, `count`), and `id` (present for allocation dimensions)." +
					"\n- `rows`: Array of row arrays `[][string | number | null]` corresponding to the schema columns." +
					"\n- `forecastRows`: Array of forecast row arrays (if applicable)." +
					"\n- `secondaryRows`: Array of secondary time range row arrays (if applicable)." +
					"\n- `cacheHit`: Boolean indicating if the result was served from cache." +
					"\n- `details`: Optional metadata about the result, such as `valueAliases` (display aliases for values that appear in `rows`, keyed by dimension ID like `fixed:cloud_provider` and then by stored value).",
				Computed: true,
			},
			"cache_hit": dsschema.BoolAttribute{
				Description:         "If true, results were fetched from the cache.",
				MarkdownDescription: "If true, results were fetched from the cache.",
				Computed:            true,
			},
			"row_count": dsschema.Int64Attribute{
				Description:         "The number of data rows in the result. Null when `file_output` was rendered, because the rows are then in the file instead of inline.",
				MarkdownDescription: "The number of data rows in the result. Null when `file_output` was rendered, because the rows are then in the file instead of inline.",
				Computed:            true,
			},
			"file_output_url": dsschema.StringAttribute{
				Description:         "Signed download URL for the requested file. Null if no file was requested or rendering failed. Valid for up to 7 days.",
				MarkdownDescription: "Signed download URL for the requested file. Null if no file was requested or rendering failed. Valid for up to 7 days.",
				Computed:            true,
				Sensitive:           true,
			},
			"timeouts": timeouts.Attributes(ctx),
		},
	}
}

func (d *reportQueryDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		// Same empty-range / RFC3339 checks as the resource; the query config
		// reuses the report resource's config types.
		reportTimestampDataSourceValidator{},
		// cumulative_comparison requires daily datetime dimensions, total aggregation,
		// one metric, secondary time range, and no comparative or forecast.
		reportCumulativeComparisonDataSourceValidator{},
		// limit_by_change: no count aggregation with a secondary range, and its metric must be in metrics.
		reportLimitByChangeDataSourceValidator{},
		// data_source = "attribution" and the attribution tier dimensions require each other.
		reportAttributionQueryDataSourceValidator{},
		// secondary_time_range must not overlap the primary time range.
		reportSecondaryTimeRangeDataSourceValidator{},
		// time_range and secondary_time_range must set every field the API requires.
		reportTimeRangeRequiredFieldsDataSourceValidator{},
		// exclude_partial_intervals needs a complete interval in the time range.
		reportExcludePartialIntervalsDataSourceValidator{},
		// a comparative display_values needs sort_dimensions = "a_to_z".
		reportComparativeSortDataSourceValidator{},
	}
}

func (d *reportQueryDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*models.ClientWithResponses)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *models.ClientWithResponses, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	d.client = client
}

// ValidateConfig enforces cross-field requirements not expressible in the
// schema alone. Metric type/value are enforced by the schema itself (both are
// Required), since report_query's config schema is derived from the report
// resource schema (which now marks them Required).
func (d *reportQueryDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	validateReportCountAggregation(ctx, req.Config, nil, &resp.Diagnostics)
	validateReportCustomTimeRangeUnit(ctx, req.Config, &resp.Diagnostics)
	validateReportCustomTimeRangeMode(ctx, req.Config, nil, &resp.Diagnostics)
}

// Read reads the Timeouts value but applies it inside runAsyncReport, once the
// run holds a report run slot, so that waiting for other reports does not use
// up the timeout of this one.
//
//nolint:timeoutcheck // the read timeout starts after the report run slot is acquired; see runAsyncReport
func (d *reportQueryDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data reportQueryDataSourceModel

	// Read Terraform configuration data into the model
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, diags := data.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// If the config contains any unknown values (e.g., during a plan where
	// inputs depend on unresolved resources), we cannot make a complete API query.
	// Return all computed attributes as unknown.
	if !req.Config.Raw.IsFullyKnown() {
		data.ResultJSON = types.StringUnknown()
		data.CacheHit = types.BoolUnknown()
		data.RowCount = types.Int64Unknown()
		data.FileOutputURL = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// Convert the Terraform config to the API ExternalConfig type.
	// This reuses the same mapping function used by the doit_report resource.
	externalConfig, diags := toExternalConfig(ctx, data.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Wait for a free report run slot, then submit the query and poll to
	// completion. The Idempotency-Key is supplied by submitAsyncReport.
	result, runDiags := runAsyncReport(ctx, d.client, "query", readTimeout,
		func(ctx context.Context, idempotencyKey string) (asyncSubmission, error) {
			runResp, err := d.client.AsyncRunInlineWithResponse(ctx,
				&models.AsyncRunInlineParams{IdempotencyKey: idempotencyKey},
				models.AsyncRunInlineJSONRequestBody{Config: externalConfig},
			)
			if err != nil {
				return asyncSubmission{}, err
			}
			return asyncSubmission{
				StatusCode:  runResp.StatusCode(),
				OperationID: asyncOperationID(runResp.JSON202, runResp.JSON200),
				Body:        runResp.Body,
			}, nil
		},
		fileOutputFormat(data.FileOutput))
	resp.Diagnostics.Append(runDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.FileOutputURL = types.StringPointerValue(result.FileOutput)

	// Map result to outputs
	if result.Result != nil {
		data.CacheHit = types.BoolPointerValue(result.Result.CacheHit)

		data.RowCount = rowCountFromResult(result)

		resultJSON, marshalErr := json.Marshal(result.Result)
		if marshalErr != nil {
			resp.Diagnostics.AddError(
				"Error Serializing Query Results",
				fmt.Sprintf("Could not serialize query results to JSON: %v", marshalErr),
			)
			return
		}
		data.ResultJSON = types.StringValue(string(resultJSON))
	} else {
		data.CacheHit = types.BoolNull()
		data.RowCount = types.Int64Value(0)
		data.ResultJSON = types.StringValue("{}")
	}

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// convertResourceAttrsToDataSource recursively converts resource schema
// attributes to data source schema attributes. This allows the query data
// source to reuse the generated report resource config schema without
// duplicating ~800 lines of attribute definitions.
//
// The CustomType fields (e.g., ConfigType, MetricType) are framework-agnostic
// and work identically in both resource and data source contexts.
func convertResourceAttrsToDataSource(attrs map[string]rsschema.Attribute) (map[string]dsschema.Attribute, diag.Diagnostics) {
	var diags diag.Diagnostics
	result := make(map[string]dsschema.Attribute, len(attrs))

	for name, attr := range attrs {
		switch a := attr.(type) {
		case rsschema.StringAttribute:
			result[name] = dsschema.StringAttribute{
				Description:         a.Description,
				MarkdownDescription: a.MarkdownDescription,
				DeprecationMessage:  a.DeprecationMessage,
				Required:            a.Required,
				Optional:            a.Optional,
				Computed:            a.Computed,
				Sensitive:           a.Sensitive,
				Validators:          a.Validators,
				CustomType:          a.CustomType,
			}
		case rsschema.BoolAttribute:
			result[name] = dsschema.BoolAttribute{
				Description:         a.Description,
				MarkdownDescription: a.MarkdownDescription,
				DeprecationMessage:  a.DeprecationMessage,
				Required:            a.Required,
				Optional:            a.Optional,
				Computed:            a.Computed,
				Sensitive:           a.Sensitive,
				Validators:          a.Validators,
				CustomType:          a.CustomType,
			}
		case rsschema.Int64Attribute:
			result[name] = dsschema.Int64Attribute{
				Description:         a.Description,
				MarkdownDescription: a.MarkdownDescription,
				DeprecationMessage:  a.DeprecationMessage,
				Required:            a.Required,
				Optional:            a.Optional,
				Computed:            a.Computed,
				Sensitive:           a.Sensitive,
				Validators:          a.Validators,
				CustomType:          a.CustomType,
			}
		case rsschema.Float64Attribute:
			result[name] = dsschema.Float64Attribute{
				Description:         a.Description,
				MarkdownDescription: a.MarkdownDescription,
				DeprecationMessage:  a.DeprecationMessage,
				Required:            a.Required,
				Optional:            a.Optional,
				Computed:            a.Computed,
				Sensitive:           a.Sensitive,
				Validators:          a.Validators,
				CustomType:          a.CustomType,
			}
		case rsschema.ListAttribute:
			result[name] = dsschema.ListAttribute{
				ElementType:         a.ElementType,
				Description:         a.Description,
				MarkdownDescription: a.MarkdownDescription,
				DeprecationMessage:  a.DeprecationMessage,
				Required:            a.Required,
				Optional:            a.Optional,
				Computed:            a.Computed,
				Sensitive:           a.Sensitive,
				Validators:          a.Validators,
				CustomType:          a.CustomType,
			}
		case rsschema.SingleNestedAttribute:
			nestedAttrs, nestedDiags := convertResourceAttrsToDataSource(a.Attributes)
			diags.Append(nestedDiags...)
			result[name] = dsschema.SingleNestedAttribute{
				Attributes:          nestedAttrs,
				CustomType:          a.CustomType,
				Description:         a.Description,
				MarkdownDescription: a.MarkdownDescription,
				DeprecationMessage:  a.DeprecationMessage,
				Required:            a.Required,
				Optional:            a.Optional,
				Computed:            a.Computed,
				Sensitive:           a.Sensitive,
				Validators:          a.Validators,
			}
		case rsschema.ListNestedAttribute:
			nestedAttrs, nestedDiags := convertResourceAttrsToDataSource(a.NestedObject.Attributes)
			diags.Append(nestedDiags...)
			result[name] = dsschema.ListNestedAttribute{
				NestedObject: dsschema.NestedAttributeObject{
					Attributes: nestedAttrs,
					CustomType: a.NestedObject.CustomType,
					Validators: a.NestedObject.Validators,
				},
				Description:         a.Description,
				MarkdownDescription: a.MarkdownDescription,
				DeprecationMessage:  a.DeprecationMessage,
				Required:            a.Required,
				Optional:            a.Optional,
				Computed:            a.Computed,
				Sensitive:           a.Sensitive,
				Validators:          a.Validators,
				CustomType:          a.CustomType,
			}
		default:
			// The report schema only uses the kinds above; any other kind is
			// reported rather than dropped from the data source schema.
			diags.AddError(
				"Unsupported Attribute Type in Schema Converter",
				fmt.Sprintf("Attribute %q has type %T which is not handled by convertResourceAttrsToDataSource. "+
					"This is a provider bug — please report it to the provider developers.", name, attr),
			)
		}
	}

	return result, diags
}
