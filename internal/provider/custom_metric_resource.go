package provider

import (
	"context"
	"fmt"
	"uuid"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_custom_metric"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
)

type customMetricResource struct {
	client *models.ClientWithResponses
}

// Ensure the implementation satisfies expected interfaces.
var (
	_ resource.Resource                = (*customMetricResource)(nil)
	_ resource.ResourceWithConfigure   = (*customMetricResource)(nil)
	_ resource.ResourceWithImportState = (*customMetricResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*customMetricResource)(nil)
)

// NewCustomMetricResource creates a new custom metric resource instance.
func NewCustomMetricResource() resource.Resource {
	return &customMetricResource{}
}

// Configure adds the provider configured client to the resource.
func (r *customMetricResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	r.client = clients.v1
}

func (r *customMetricResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_custom_metric"
}

// ImportState imports a custom metric by its ID.
func (r *customMetricResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// ModifyPlan plans the stored state when only the unconfigured computed
// attributes differ (a variable whose window the configuration spells as
// window_length and window_unit while data_window plans its default first), and
// marks etag and update_time unknown on updates that only clear decimals; the
// framework leaves them known in that case.
func (r *customMetricResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	planPriorStateWhenOnlyUnconfiguredUnknowns(req, resp)
	planVolatileAttributesUnknownOnUpdate(ctx, req, resp, path.Root("etag"), path.Root("update_time"))
}

func (r *customMetricResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_custom_metric.CustomMetricResourceSchema(ctx)

	// Add UseStateForUnknown to stable Computed fields so they don't show as
	// "(known after apply)" on every plan that modifies the resource. etag and
	// update_time are intentionally excluded: the API changes them on updates.
	if attr, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["id"] = attr
	}
	if attr, ok := s.Attributes["owner"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["owner"] = attr
	}
	if attr, ok := s.Attributes["create_time"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["create_time"] = attr
	}

	// decimals is user-authored and the API never fills it in: omitting the
	// block removes the display precision (the API clears it with null).
	if attr, ok := s.Attributes["decimals"].(schema.SingleNestedAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, useNullForUnknownCustomMetricDecimalsWhenConfigNull())
		attr.Validators = append(attr.Validators, customMetricDecimalsRangeValidator{})
		s.Attributes["decimals"] = attr
	}

	if attr, ok := s.Attributes["variables"].(schema.ListNestedAttribute); ok {
		if letter, ok := attr.NestedObject.Attributes["letter"].(schema.StringAttribute); ok {
			letter.PlanModifiers = append(letter.PlanModifiers, customMetricVariableLetterFromPosition())
			attr.NestedObject.Attributes["letter"] = letter
		}
		if allocationID, ok := attr.NestedObject.Attributes["allocation_id"].(schema.StringAttribute); ok {
			allocationID.Description = "ID of the single allocation the variable measures, such as `doit_allocation.example.id`. A group allocation is rejected, and a preset allocation needs the preset allocations entitlement."
			allocationID.MarkdownDescription = allocationID.Description
			attr.NestedObject.Attributes["allocation_id"] = allocationID
		}
		// combine_as and data_window keep their generated defaults: omitting them
		// resets the variable to sum and the report interval, which is what an
		// update that leaves the field out does.
		if dataWindow, ok := attr.NestedObject.Attributes["data_window"].(schema.StringAttribute); ok {
			dataWindow.PlanModifiers = append(dataWindow.PlanModifiers, customMetricDataWindowFromWindowPair())
			dataWindow.Description = "The window the variable measures. `reportInterval` (the default) measures each report row's own interval. `rollingWindow` measures the last seven days ending on each row's day; it sets `window_length` to `7` and `window_unit` to `day`. Setting `window_length` or `window_unit` selects the rolling window when this is omitted, and `reportInterval` cannot be combined with them."
			dataWindow.MarkdownDescription = dataWindow.Description
			attr.NestedObject.Attributes["data_window"] = dataWindow
		}
		// window_length and window_unit mirror data_window: the API fills in 7
		// and day for a rolling window, so omitting them cannot clear them. They
		// plan from the window the configuration selects.
		if windowLength, ok := attr.NestedObject.Attributes["window_length"].(schema.Int64Attribute); ok {
			windowLength.PlanModifiers = append(windowLength.PlanModifiers, customMetricWindowLengthFromDataWindow())
			windowLength.Description = "Length of the rolling window in `window_unit` units. The API currently supports `7` only. It is `7` for a rolling window and null for `reportInterval`, so there is no need to set it; setting it selects the rolling window."
			windowLength.MarkdownDescription = windowLength.Description
			attr.NestedObject.Attributes["window_length"] = windowLength
		}
		if windowUnit, ok := attr.NestedObject.Attributes["window_unit"].(schema.StringAttribute); ok {
			windowUnit.PlanModifiers = append(windowUnit.PlanModifiers, customMetricWindowUnitFromDataWindow())
			windowUnit.Description = "Unit of `window_length`. The API supports `day` only. It is `day` for a rolling window and null for `reportInterval`, so there is no need to set it; setting it selects the rolling window."
			windowUnit.MarkdownDescription = windowUnit.Description
			attr.NestedObject.Attributes["window_unit"] = windowUnit
		}
		if daysOfWeek, ok := attr.NestedObject.Attributes["days_of_week"].(schema.ListAttribute); ok {
			daysOfWeek.PlanModifiers = append(daysOfWeek.PlanModifiers, useNullForUnknownCustomMetricDaysOfWeekWhenConfigNull())
			daysOfWeek.Validators = append(daysOfWeek.Validators,
				listvalidator.ValueStringsAre(stringvalidator.OneOf(customMetricDayNameValues...)),
				listvalidator.UniqueValues(),
				customMetricDaysOfWeekValidator{},
			)
			daysOfWeek.Description = "Days of the week a rolling window counts, as lowercase day names such as `saturday` and `sunday`, each at most once. Needs a rolling window (`data_window = \"rollingWindow\"`). Omit it to count every day: the API stores a selection of all seven days as a plain rolling window and reads it back without the days, so that selection is rejected. The order is kept as written."
			daysOfWeek.MarkdownDescription = daysOfWeek.Description
			attr.NestedObject.Attributes["days_of_week"] = daysOfWeek
		}
		if combineAs, ok := attr.NestedObject.Attributes["combine_as"].(schema.StringAttribute); ok {
			combineAs.Description = "How the variable's values combine into one number per report row. `sum` (the default) adds them, `average` takes their mean, `countDistinct` counts distinct values, and `countAverageDaily` counts distinct values per day and averages over the window."
			combineAs.MarkdownDescription = combineAs.Description
			attr.NestedObject.Attributes["combine_as"] = combineAs
		}
		if countDimension, ok := attr.NestedObject.Attributes["count_dimension"].(schema.SingleNestedAttribute); ok {
			countDimension.PlanModifiers = append(countDimension.PlanModifiers, useNullForUnknownObjectWhenConfigNull())
			countDimension.Description = "The dimension a `countDistinct` or `countAverageDaily` variable counts instead of the report's count field. It is the same `type` and `key` pair a report uses for its groups and filters, with the key unencoded. The API rejects a pair that is not a countable column. Omitting it counts the report's count field; any other `combine_as` rejects it."
			countDimension.MarkdownDescription = countDimension.Description
			if key, ok := countDimension.Attributes["key"].(schema.StringAttribute); ok {
				key.Description = "Key of the dimension, unencoded: `project_id` counts each project, `env` counts the label whose key is `env`. The API rejects a key that the type does not know."
				key.MarkdownDescription = key.Description
				countDimension.Attributes["key"] = key
			}
			if dimensionType, ok := countDimension.Attributes["type"].(schema.StringAttribute); ok {
				dimensionType.Description = "Kind of metadata dimension the variable counts, such as `fixed`, `label` or `project_label`. The list is closed: `gke_label` and `tokenomics_attribute` cannot be counted.\nPossible values: `datetime`, `fixed`, `gke`, `label`, `tag`, `project_label`, `system_label`, `identifier`, `workload_label`, `attribution_tier_1`, `attribution_tier_2`, `attribution_tier_3`"
				dimensionType.MarkdownDescription = dimensionType.Description
				countDimension.Attributes["type"] = dimensionType
			}
			attr.NestedObject.Attributes["count_dimension"] = countDimension
		}
		attr.Validators = append(attr.Validators, customMetricVariablesValidator{})
		if metric, ok := attr.NestedObject.Attributes["metric"].(schema.SingleNestedAttribute); ok {
			if value, ok := metric.Attributes["value"].(schema.StringAttribute); ok {
				value.Description = "For `basic`: `cost`, `usage` or `savings`. For `extended`: the key of an extended metric of the `billing` or `billing-datahub` data source, the same key a report uses with `type = \"extended\"`. The API rejects any other value."
				value.MarkdownDescription = value.Description
				metric.Attributes["value"] = value
			}
			metric.Description = "The metric the variable measures. A custom metric cannot be a variable of another custom metric."
			metric.MarkdownDescription = metric.Description
			attr.NestedObject.Attributes["metric"] = metric
		}
		s.Attributes["variables"] = attr
	}

	// window_length and window_unit are Category B: the API fills in 7 and day
	// for a rolling window, so omitting them does not clear them. They plan from
	// data_window (customMetricWindowLengthFromDataWindow and its unit twin).
	acknowledgeNotClearable(s,
		"variables[*].window_length", // 7 for a rolling window, null for the report interval
		"variables[*].window_unit",   // day for a rolling window, null for the report interval
	)

	// The generated descriptions are written for API clients (If-Match,
	// camelCase names); describe the Terraform behavior instead.
	setAttributeDescriptions(s.Attributes, map[string]string{
		"id":          "The ID of the custom metric. Reports use it as `metric = { type = \"custom\", value = <id> }`.",
		"etag":        "Current ETag of the custom metric. The provider sends it with updates and deletes to detect changes made outside Terraform.",
		"owner":       "Email address of the user or service account that created the custom metric. Only the owner can delete it.",
		"name":        "Name of the custom metric. It must contain a character other than a space and is stored exactly as written.",
		"description": "Description of the custom metric. Defaults to an empty string.",
		"formula":     "Arithmetic over the variable letters: `A` for the first entry of `variables`, `B` for the second, up to `E`. Allowed are those letters, numbers such as `100` or `0.5`, the operators `+`, `-`, `*` and `/`, parentheses and spaces. The formula is stored exactly as written (`A / B` stays `A / B`). The API rejects a formula that does not parse, divides by a literal `0`, or uses a letter without a variable.",
		"unit_type":   "How reports show the value: a plain `number`, a `percentage`, or a `currency` amount in the customer's currency. Defaults to `number`.",
		"decimals":    "Number of decimal places reports show, from `min` to `max`. Omit it to use the reports' default formatting.",
		"variables":   "The variables of the formula, 1 to 5. Their order sets their letters: the first is `A`, the second `B`, up to `E`. Reordering the list changes which variable a letter in `formula` refers to. Each variable is sent in full, so an omitted `combine_as`, `data_window`, `window_length`, `window_unit`, `days_of_week` or `count_dimension` resets it to its default.",
	})

	s.Description = "Manages a custom metric: a formula over the costs, usage, savings or extended metrics of single allocations, such as cost per ride. Reports, alerts and allocation splits can use it as a metric.\n\n" +
		"~> **Note:** Custom metrics require the calculated metrics entitlement. A custom metric that a report, an alert or an allocation uses cannot be deleted; remove it from them first."
	s.MarkdownDescription = s.Description

	s.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{
		Create: true,
		Read:   true,
		Update: true,
		Delete: true,
	})

	rejectNullCollectionElements(s.Attributes)
	resp.Schema = s
}

func (r *customMetricResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan customMetricResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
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

	apiReq, diags := plan.toCreateRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	params := &models.CreateCustomMetricParams{
		IdempotencyKey: uuid.NewV4().String(),
	}

	createResp, err := r.client.CreateCustomMetricWithResponse(ctx, params, apiReq)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Custom Metric",
			"Could not create custom metric, unexpected error: "+err.Error(),
		)
		return
	}

	if createResp.StatusCode() != 201 {
		resp.Diagnostics.AddError(
			"Error Creating Custom Metric",
			fmt.Sprintf("Could not create custom metric, status: %d, body: %s", createResp.StatusCode(), string(createResp.Body)),
		)
		return
	}

	if createResp.JSON201 == nil {
		resp.Diagnostics.AddError(
			"Error Creating Custom Metric",
			"Received empty response body for created custom metric",
		)
		return
	}

	// Plan-first state pattern: overlay Computed-only and resolved fields from API response.
	resp.Diagnostics.Append(overlayCustomMetricComputedFields(ctx, createResp.JSON201, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *customMetricResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state customMetricResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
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

	resp.Diagnostics.Append(r.populateState(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Resource was deleted outside Terraform
	if state.Id.IsNull() {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *customMetricResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan customMetricResourceModel

	// Read Terraform plan data
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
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

	// Get the ID and ETag from the prior state
	var state customMetricResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiReq, diags := plan.toUpdateRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	params := &models.UpdateCustomMetricParams{
		IfMatch:        state.Etag.ValueString(),
		IdempotencyKey: uuid.NewV4().String(),
	}

	updateResp, err := r.client.UpdateCustomMetricWithApplicationMergePatchPlusJSONBodyWithResponse(ctx, state.Id.ValueString(), params, apiReq)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Custom Metric",
			"Could not update custom metric, unexpected error: "+err.Error(),
		)
		return
	}

	if updateResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error Updating Custom Metric",
			fmt.Sprintf("Could not update custom metric, status: %d, body: %s", updateResp.StatusCode(), string(updateResp.Body)),
		)
		return
	}

	if updateResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Updating Custom Metric",
			"Received empty response body for updated custom metric",
		)
		return
	}

	// Plan-first state pattern: overlay Computed-only and resolved fields from API response.
	resp.Diagnostics.Append(overlayCustomMetricComputedFields(ctx, updateResp.JSON200, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *customMetricResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state customMetricResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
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

	id := state.Id.ValueString()

	etag := state.Etag.ValueString()
	if etag == "" {
		// If state lacks ETag, fetch it from API. A metric that is already
		// gone is treated as deleted rather than sent without If-Match.
		current, found, diags := r.currentEtag(ctx, id)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() || !found {
			return
		}
		etag = current
	}

	params := &models.DeleteCustomMetricParams{
		IfMatch:        etag,
		IdempotencyKey: uuid.NewV4().String(),
	}

	deleteResp, err := r.client.DeleteCustomMetricWithResponse(ctx, id, params)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting Custom Metric",
			"Could not delete custom metric, unexpected error: "+err.Error(),
		)
		return
	}

	// If 412 (stale ETag), retry once with a fresh ETag
	if deleteResp.StatusCode() == 412 {
		current, found, diags := r.currentEtag(ctx, id)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() || !found {
			return
		}
		params.IfMatch = current
		params.IdempotencyKey = uuid.NewV4().String()
		deleteResp, err = r.client.DeleteCustomMetricWithResponse(ctx, id, params)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Deleting Custom Metric",
				"Could not delete custom metric on retry: "+err.Error(),
			)
			return
		}
	}

	// The API returns 404 for a metric that is already deleted.
	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		resp.Diagnostics.AddError(
			"Error Deleting Custom Metric",
			fmt.Sprintf("Could not delete custom metric, status: %d, body: %s", deleteResp.StatusCode(), string(deleteResp.Body)),
		)
	}
}

// currentEtag fetches the custom metric's current ETag. found is false when the
// metric no longer exists.
func (r *customMetricResource) currentEtag(ctx context.Context, id string) (etag string, found bool, diags diag.Diagnostics) {
	getResp, err := r.client.GetCustomMetricWithResponse(ctx, id, &models.GetCustomMetricParams{})
	if err != nil {
		diags.AddError(
			"Error Deleting Custom Metric",
			"Could not fetch custom metric to get ETag: "+err.Error(),
		)
		return "", false, diags
	}
	if getResp.StatusCode() == 404 {
		return "", false, diags
	}
	if getResp.StatusCode() != 200 || getResp.JSON200 == nil {
		diags.AddError(
			"Error Deleting Custom Metric",
			fmt.Sprintf("Could not fetch custom metric to get ETag, status: %d, body: %s", getResp.StatusCode(), string(getResp.Body)),
		)
		return "", false, diags
	}
	if getResp.JSON200.Etag != nil {
		etag = *getResp.JSON200.Etag
	}
	return etag, true, diags
}
