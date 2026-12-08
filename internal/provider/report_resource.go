package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_report"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                     = (*reportResource)(nil)
	_ resource.ResourceWithConfigure        = (*reportResource)(nil)
	_ resource.ResourceWithImportState      = (*reportResource)(nil)
	_ resource.ResourceWithConfigValidators = (*reportResource)(nil)
	_ resource.ResourceWithModifyPlan       = (*reportResource)(nil)
)

// NewReportResource creates a new report resource instance.
func NewReportResource() resource.Resource {
	return &reportResource{}
}

type (
	reportResource struct {
		client *models.ClientWithResponses
	}
	reportResourceModel struct {
		resource_report.ReportModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (r *reportResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_report"
}

func (r *reportResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_report.ReportResourceSchema(ctx)
	appendDimensionsTypeDeprecationValidators(s.Attributes, reportDimensionsTypeAttributePaths...)
	appendSplitTypeDeprecationValidators(s.Attributes)
	// Attribute attributions are read-only: the generated enums leave out the
	// "attribution" data source and the tier dimensions, which report create and
	// update reject. doit_report_query builds its own copy of this schema.
	describeAttributionReportDataSource(s.Attributes, "config.data_source")
	describeAttributionTierTypes(s.Attributes, reportDimensionsTypeAttributePaths...)
	describeExcludePartialIntervals(s.Attributes, excludePartialIntervalsResourceNote)

	// Add UseStateForUnknown to stable Computed-only fields so they don't
	// show as "(known after apply)" on every plan that modifies the resource.
	if attr, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["id"] = attr
	}
	if attr, ok := s.Attributes["type"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["type"] = attr
	}

	// Classify Optional+Computed attributes (clearableattr).
	// See: https://github.com/doitintl/terraform-provider-doit/issues/233

	// Category A: user-authored content — clearable.
	if attr, ok := s.Attributes["description"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, useEmptyForUnknownWhenConfigNull())
		s.Attributes["description"] = attr
	}

	// Category A: nested clearable filter values and mode.
	if configAttr, ok := s.Attributes["config"].(schema.SingleNestedAttribute); ok {
		if filtersAttr, ok := configAttr.Attributes["filters"].(schema.ListNestedAttribute); ok {
			if attr, ok := filtersAttr.NestedObject.Attributes["values"].(schema.ListAttribute); ok {
				attr.PlanModifiers = append(attr.PlanModifiers, useNullForUnknownListWhenConfigNull())
				filtersAttr.NestedObject.Attributes["values"] = attr
			}
			if attr, ok := filtersAttr.NestedObject.Attributes["mode"].(schema.StringAttribute); ok {
				attr.PlanModifiers = append(attr.PlanModifiers, useNullForUnknownStringWhenConfigNull())
				filtersAttr.NestedObject.Attributes["mode"] = attr
			}
			configAttr.Attributes["filters"] = filtersAttr
		}

		// Category A: group is clearable. Omitting the block proposes [], which the
		// request builder sends as "group": [], so removal takes effect instead of
		// being dropped by the PATCH merge. Clearing a group that carries a limit
		// relies on the API pruning the limit's server-side filter on the grouped
		// dimension; that filter is not exposed through the public `filters` field,
		// so the provider cannot reconcile it itself.
		//
		// Sending [] is also what keeps plans stable: group[*].limit.metric is
		// Required, so an API-populated group left in state while absent from config
		// permanently diffs the resource — see useEmptyForUnconfiguredMetricsMirror.
		if attr, ok := configAttr.Attributes["group"].(schema.ListNestedAttribute); ok {
			attr.PlanModifiers = append(attr.PlanModifiers, useNullForUnknownListWhenConfigNull())
			configAttr.Attributes["group"] = attr
		}

		if fsAttr, ok := configAttr.Attributes["forecast_settings"].(schema.SingleNestedAttribute); ok {
			fsAttr.PlanModifiers = append(fsAttr.PlanModifiers, useNullOrDefaultForForecastSettings())
			configAttr.Attributes["forecast_settings"] = fsAttr
		}

		// Category A: count, custom_time_range, limit_by_change, and metric_filter are
		// clearable in place via explicit JSON null (doiteng/omni#68444).
		if countAttr, ok := configAttr.Attributes["count"].(schema.SingleNestedAttribute); ok {
			countAttr.PlanModifiers = append(countAttr.PlanModifiers, useNullForCount())
			configAttr.Attributes["count"] = countAttr
		}
		if ctrAttr, ok := configAttr.Attributes["custom_time_range"].(schema.SingleNestedAttribute); ok {
			ctrAttr.PlanModifiers = append(ctrAttr.PlanModifiers, useNullForCustomTimeRange())
			configAttr.Attributes["custom_time_range"] = ctrAttr
		}
		if lbcAttr, ok := configAttr.Attributes["limit_by_change"].(schema.SingleNestedAttribute); ok {
			lbcAttr.PlanModifiers = append(lbcAttr.PlanModifiers, useNullForLimitByChange())
			configAttr.Attributes["limit_by_change"] = lbcAttr
		}
		if mfAttr, ok := configAttr.Attributes["metric_filter"].(schema.SingleNestedAttribute); ok {
			mfAttr.PlanModifiers = append(mfAttr.PlanModifiers, useNullForMetricFilter())
			configAttr.Attributes["metric_filter"] = mfAttr
		}

		// metrics is Optional+Computed and its type/value leaves are Required, so an
		// API-populated list left in state while absent from config permanently
		// diffs the resource. Keep it out of state when unconfigured. Not a clearing
		// classification — it stays Category B below, since nothing is cleared
		// server-side. See useEmptyForUnconfiguredMetricsMirror.
		if attr, ok := configAttr.Attributes["metrics"].(schema.ListNestedAttribute); ok {
			attr.PlanModifiers = append(attr.PlanModifiers, useEmptyForUnconfiguredMetricsMirror())
			configAttr.Attributes["metrics"] = attr
		}

		// Category A: the chart options default to false and the API never returns
		// null, so false is the cleared state. A PATCH that omits the field keeps the
		// stored value, so clearing sends an explicit false (see toExternalConfig).
		//
		// Omitting the whole block clears them too, through an object-level modifier:
		// the leaf modifiers do not run while the block plans unknown.
		if dsAttr, ok := configAttr.Attributes["display_settings"].(schema.SingleNestedAttribute); ok {
			dsAttr.PlanModifiers = append(dsAttr.PlanModifiers, resetChartOptionsWhenDisplaySettingsOmitted())
			for _, name := range []string{"show_data_labels", "logarithmic_scale", "show_totals_panel"} {
				if attr, ok := dsAttr.Attributes[name].(schema.BoolAttribute); ok {
					attr.PlanModifiers = append(attr.PlanModifiers, useEmptyForUnknownBoolInReportConfigWhenConfigNull())
					dsAttr.Attributes[name] = attr
				}
			}
			configAttr.Attributes["display_settings"] = dsAttr
		}

		s.Attributes["config"] = configAttr
	}

	// Category B: API-computed defaults — not clearable.
	acknowledgeNotClearable(s,
		"name",   // API generates default name
		"labels", // preset labels are API-assigned

		// config top-level
		"config",                             // top-level O+C wrapper, silently preserved (no drift)
		"config.currency",                    // API defaults to org currency
		"config.time_interval",               // API defaults time interval
		"config.data_source",                 // API resolves default (billing-datahub with DataHub metrics, else billing)
		"config.aggregation",                 // API defaults aggregation
		"config.display_values",              // API defaults display values
		"config.include_promotional_credits", // API defaults to false
		"config.layout",                      // API defaults layout

		// config.dimensions
		"config.dimensions[*].type", // API provides default type
		"config.dimensions[*].id",   // API-assigned dimension ID

		// config.filters
		"config.filters[*].inverse", // API defaults to false

		// config.group
		"config.group[*].id",          // API-assigned group ID
		"config.group[*].type",        // API provides default type
		"config.group[*].limit.sort",  // API defaults sort direction
		"config.group[*].limit.value", // API defaults limit value

		// config.advanced_analysis
		"config.advanced_analysis.forecast",      // API defaults to false
		"config.advanced_analysis.not_trending",  // API defaults to false
		"config.advanced_analysis.trending_up",   // API defaults to false
		"config.advanced_analysis.trending_down", // API defaults to false

		// config.display_settings
		"config.display_settings.number_scale",         // API defaults number scale
		"config.display_settings.axis_label_font_size", // API defaults font size
		"config.display_settings.data_label_font_size", // API defaults font size
		"config.display_settings.decimal_precision",    // API defaults precision

		// config.time_range: a configured block replaces the stored time range as a
		// whole, so omitted fields are not kept from the existing report.
		"config.time_range.mode",            // required when time_range is set
		"config.time_range.unit",            // required unless mode is "custom"
		"config.time_range.amount",          // API stores 0 when omitted; ModifyPlan plans 0
		"config.time_range.include_current", // API stores false when omitted; ModifyPlan plans false

		// config.custom_time_range
		"config.custom_time_range.from", // required when custom_time_range is set
		"config.custom_time_range.to",   // required when custom_time_range is set

		// config.splits
		"config.splits[*].id",               // API-assigned split ID
		"config.splits[*].type",             // API provides default type
		"config.splits[*].mode",             // API provides default mode
		"config.splits[*].include_origin",   // API defaults to false
		"config.splits[*].origin.type",      // API provides default type
		"config.splits[*].origin.id",        // API-assigned origin ID
		"config.splits[*].targets[*].id",    // API-assigned target ID
		"config.splits[*].targets[*].type",  // API provides default type
		"config.splits[*].targets[*].value", // API provides default value

		// config.secondary_time_range: a configured block replaces the stored
		// secondary range as a whole, so omitted fields are not kept from the
		// existing report.
		"config.secondary_time_range.unit",                   // required without custom_time_range
		"config.secondary_time_range.amount",                 // required without custom_time_range
		"config.secondary_time_range.include_current",        // required without custom_time_range
		"config.secondary_time_range.custom_time_range.from", // required when custom_time_range is set
		"config.secondary_time_range.custom_time_range.to",   // required when custom_time_range is set

		// config.forecast_settings
		"config.forecast_settings.future_custom_date_range",
		"config.forecast_settings.future_custom_date_range.from",
		"config.forecast_settings.future_custom_date_range.to",
		"config.forecast_settings.historical_custom_date_range",
		"config.forecast_settings.historical_custom_date_range.from",
		"config.forecast_settings.historical_custom_date_range.to",
		"config.forecast_settings.future_time_intervals",
		"config.forecast_settings.historical_time_intervals",

		// Nested single-nested object containers that are silently preserved when
		// removed (Category B): omitting the block is idempotent — the prior value
		// sticks with no drift and no error, matching the default Optional+Computed
		// behavior for unclearable leaves. Verified by the TestAccReport_*_NotClearable
		// acceptance tests. (The clearable containers — count, limit_by_change,
		// metric_filter, custom_time_range, forecast_settings — are Category A, cleared
		// in place with an explicit null via their plan modifiers above.)
		"config.advanced_analysis",                      // silently preserved on removal
		"config.display_settings",                       // silently preserved on removal
		"config.secondary_time_range",                   // silently preserved on removal
		"config.secondary_time_range.custom_time_range", // silently preserved on removal
		"config.time_range",                             // silently preserved on removal
	)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{
		Create: true,
		Read:   true,
		Update: true,
		Delete: true,
	})

	rejectNullCollectionElements(s.Attributes)
	resp.Schema = s
}
func (r *reportResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*models.ClientWithResponses)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *models.ClientWithResponses, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

func (r *reportResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		// Must have 1-4 metrics if specified; empty list causes state inconsistency.
		reportMetricsLengthValidator{},
		// forecast_settings + forecast=false is contradictory.
		reportForecastConflictValidator{},
		// custom_time_range.from/to must be valid RFC3339 timestamps.
		reportTimestampValidator{},
		// count is only valid when aggregation is "count".
		reportCountAggregationValidator{},
		// unit has no meaning when time_range.mode is "custom".
		reportCustomTimeRangeUnitValidator{},
		// custom_time_range is required iff time_range.mode is "custom".
		reportCustomTimeRangeModeValidator{},
		// Warn when legacy [... N/A] NullFallback sentinels are used in filter values.
		reportFilterNAValidator{},
		// limit_by_change: no count aggregation with a secondary range, and its metric must be in metrics.
		reportLimitByChangeValidator{},
		// secondary_time_range must not overlap the primary time range.
		reportSecondaryTimeRangeValidator{},
		// time_range and secondary_time_range must set every field the API requires.
		reportTimeRangeRequiredFieldsValidator{},
	}
}

// ModifyPlan validates cross-field constraints that depend on resolved unknown values or
// Category B unclearable attributes inherited from prior state on update (layout,
// aggregation, time_range, secondary_time_range, and metrics). It also plans the
// values the API stores for fields omitted from a configured time_range.
func (r *reportResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Skip on destroy (no plan).
	if req.Plan.Raw.IsNull() {
		return
	}

	// A report declared without config keeps its stored config (Category B). Plan it
	// first, so the checks below see the plan the update sends: the framework's plan
	// differs from the state whenever a defaulted leaf below the omitted config does.
	planStoredReportConfigWhenOmitted(ctx, req, resp)
	if resp.Diagnostics.HasError() {
		return
	}

	// An attribution report (e.g. an imported console Attributions view) cannot
	// be updated through the API, and the enum validator on data_source never sees
	// the stored "attribution" value. The API merges an update into the stored
	// report and rejects it when the merged data source is "attribution", so fail
	// at plan time rather than at apply.
	//
	// The update request sends the planned data_source, so that value decides. It
	// can be "attribution" although config says otherwise, because
	// lifecycle.ignore_changes keeps the stored value in the plan. When the plan
	// has no value, because config omits data_source and another attribute changes
	// (the framework then plans the computed attribute as unknown), the request
	// omits dataSource, which the API resets to the tenant default instead of
	// keeping the stored one. An omitted data_source therefore means the stored
	// value, and an unknown configured one is decided at apply.
	if !req.State.Raw.IsNull() && !resp.Plan.Raw.Equal(req.State.Raw) {
		dataSourcePath := path.Root("config").AtName("data_source")

		var dataSource types.String
		resp.Diagnostics.Append(resp.Plan.GetAttribute(ctx, dataSourcePath, &dataSource)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if dataSource.IsNull() || dataSource.IsUnknown() {
			var configDataSource types.String
			resp.Diagnostics.Append(req.Config.GetAttribute(ctx, dataSourcePath, &configDataSource)...)
			if resp.Diagnostics.HasError() {
				return
			}
			switch {
			case configDataSource.IsUnknown():
				dataSource = configDataSource
			case configDataSource.IsNull():
				resp.Diagnostics.Append(req.State.GetAttribute(ctx, dataSourcePath, &dataSource)...)
				if resp.Diagnostics.HasError() {
					return
				}
			default:
				dataSource = configDataSource
			}
		}
		if !dataSource.IsUnknown() && !dataSource.IsNull() && dataSource.ValueString() == attributionReportDataSource {
			resp.Diagnostics.AddAttributeError(
				dataSourcePath,
				attributionReportReadOnlySummary,
				attributionReportReadOnlyDetail,
			)
			return
		}
	}

	// Skip the config checks below when the top-level `config` wrapper is omitted or
	// unknown: `config` itself is Category B (preserved on omission, not cleared), so the
	// stored config is not managed here. It was valid when the API stored it, and
	// validating it would also read the empty metrics mirror Read keeps for such a
	// report, rejecting a plan that changes nothing.
	var configWrapper resource_report.ConfigValue
	diags := req.Config.GetAttribute(ctx, path.Root("config"), &configWrapper)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if configWrapper.IsNull() || configWrapper.IsUnknown() {
		return
	}

	// Determine effective layout: use plan layout if known. If layout was omitted from
	// config on update (configLayout.IsNull()), inherit the stored layout from state
	// because the API retains it. If layout is explicitly unknown in config (e.g. dynamic reference),
	// do not substitute the prior state layout so validation remains deferred.
	var configLayout types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("config").AtName("layout"), &configLayout)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var layout types.String
	if configLayout.IsNull() && !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("config").AtName("layout"), &layout)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("config").AtName("layout"), &layout)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Validate proposed configuration when effective layout is cumulative_comparison. Validating
	// against req.Config on create ensures missing required attributes (like secondary_time_range
	// or dimensions) are caught before apply, rather than being treated as unknown computed values.
	// On update the plan holds an omitted Category B attribute as unknown, not as the stored
	// value the API keeps, so plannedOrStoredGetter resolves it from prior state.
	var target attributeGetter = plannedOrStoredGetter{plan: req.Plan, config: req.Config, state: req.State}
	if req.State.Raw.IsNull() {
		target = req.Config
	}
	validateReportCumulativeComparisonWithLayout(ctx, target, layout, &resp.Diagnostics)

	// A comparative display_values needs sort_dimensions = "a_to_z". Judged on the planned
	// values, after the config-omitted guard above: a report declared without config sends
	// no configuration.
	validateReportComparativeSortOnPlan(ctx, req, resp)

	// Re-run cross-field checks against priorState for Category B unclearable attributes
	// (aggregation, time_range, secondary_time_range, metrics) that the API retains on update
	// when omitted from config.
	planReportTimeRangeOmittedFields(ctx, req, resp)

	var priorState attributeGetter
	if !req.State.Raw.IsNull() && len(resp.RequiresReplace) == 0 {
		priorState = req.State
	}
	validateReportCountAggregation(ctx, req.Config, priorState, &resp.Diagnostics)
	validateReportCustomTimeRangeMode(ctx, req.Config, priorState, &resp.Diagnostics)
	validateReportLimitByChangeCountSecondary(ctx, req.Config, priorState, &resp.Diagnostics)
	validateReportLimitByChangeMetricListed(ctx, req.Config, priorState, &resp.Diagnostics)
	validateReportSecondaryTimeRange(ctx, req.Config, priorState, &resp.Diagnostics)
}

func (r *reportResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *reportResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan reportResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, DefaultCreateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	reportReq, diags := plan.toCreateRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	reportResp, err := r.client.CreateReportWithResponse(ctx, reportReq)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating report",
			"Could not create report, unexpected error: "+err.Error(),
		)
		return
	}

	if reportResp.StatusCode() != 201 {
		resp.Diagnostics.AddError(
			"Error creating report",
			fmt.Sprintf("Could not create report, status: %d, body: %s", reportResp.StatusCode(), string(reportResp.Body)),
		)
		return
	}

	if reportResp.JSON201 == nil {
		resp.Diagnostics.AddError(
			"Error creating report",
			"Could not create report, empty response",
		)
		return
	}

	if reportResp.JSON201.Id == nil {
		resp.Diagnostics.AddError(
			"Error creating report",
			"Could not create report, response missing ID",
		)
		return
	}

	// Plan-first: preserve the user's explicit plan values, while resolving Unknown
	// fields from the API response (id, type, labels, name, description, and nested
	// config fields). This avoids API normalization drift (sentinel stripping, alias
	// renaming, etc.) for all user-configured values.
	diags = overlayReportComputedFields(ctx, reportResp.JSON201, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *reportResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state reportResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, diags := state.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	diags = r.populateState(ctx, &state)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	// Handle externally deleted resource (populateState sets Id to null on 404)
	if state.Id.IsNull() {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *reportResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan reportResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout, diags := plan.Timeouts.Update(ctx, DefaultUpdateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	var state reportResourceModel
	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	// The overlay below keeps the original plan; only the request carries the stored value.
	requestPlan := plan.withStoredDataSource(state)
	reportReq, diags := requestPlan.toUpdateRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	// A report declared without config does not manage it: the plan holds the stored
	// config (planStoredReportConfigWhenOmitted), and sending it would rewrite values
	// the configuration never mentions. The PATCH keeps what it leaves out.
	configOmitted, diags := reportConfigOmitted(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if configOmitted {
		reportReq.Config = nil
	}

	reportResp, err := r.client.UpdateReportWithResponse(ctx, state.Id.ValueString(), reportReq)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error updating report",
			"Could not update report, unexpected error: "+err.Error(),
		)
		return
	}

	if reportResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error updating report",
			fmt.Sprintf("Could not update report, status: %d, body: %s", reportResp.StatusCode(), string(reportResp.Body)),
		)
		return
	}

	if reportResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error updating report",
			"Could not update report, empty response",
		)
		return
	}

	if reportResp.JSON200.Id == nil {
		resp.Diagnostics.AddError(
			"Error updating report",
			"Could not update report, response missing ID",
		)
		return
	}

	// Plan-first: preserve the user's explicit plan values, while resolving Unknown
	// fields from the API response (id, type, labels, name, description, and nested
	// config fields). This avoids API normalization drift (sentinel stripping, alias
	// renaming, etc.) for all user-configured values.
	diags = overlayReportComputedFields(ctx, reportResp.JSON200, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *reportResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state reportResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, diags := state.Timeouts.Delete(ctx, DefaultDeleteTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	deleteResp, err := r.client.DeleteReportWithResponse(ctx, state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error deleting report",
			"Could not delete report, unexpected error: "+err.Error(),
		)
		return
	}

	// Treat 404 as success - resource is already gone (deleted outside Terraform)
	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		resp.Diagnostics.AddError(
			"Error deleting report",
			fmt.Sprintf("Could not delete report, status: %d, body: %s", deleteResp.StatusCode(), string(deleteResp.Body)),
		)
		return
	}
}
