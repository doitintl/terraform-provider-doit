package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_budget"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/float64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const budgetSchemaVersion = 1

type (
	budgetResource struct {
		client *models.ClientWithResponses
	}
	budgetResourceModel struct {
		resource_budget.BudgetModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

// Ensure the implementation satisfies expected interfaces.
var (
	_ resource.Resource                     = (*budgetResource)(nil)
	_ resource.ResourceWithConfigure        = (*budgetResource)(nil)
	_ resource.ResourceWithUpgradeState     = (*budgetResource)(nil)
	_ resource.ResourceWithImportState      = (*budgetResource)(nil)
	_ resource.ResourceWithConfigValidators = (*budgetResource)(nil)
	_ resource.ResourceWithModifyPlan       = (*budgetResource)(nil)
)

// NewBudgetResource creates a new budget resource instance.
func NewBudgetResource() resource.Resource {
	return &budgetResource{}
}

// Configure adds the provider configured client to the resource.
func (r *budgetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	r.client = clients.v1
}

func (r *budgetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_budget"
}

func (r *budgetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *budgetResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_budget.BudgetResourceSchema(ctx)
	s.Version = budgetSchemaVersion
	appendDimensionsTypeDeprecationValidators(s.Attributes, "scopes[*].type")
	// Tier dimensions need the "attribution" data source, which budgets reject,
	// so the generated enum leaves them out.
	describeAttributionTierTypes(s.Attributes, "scopes[*].type")
	if attr, ok := s.Attributes["start_period"].(schema.Int64Attribute); ok {
		attr.Validators = append(attr.Validators, budgetStartPeriodValidator{})
		s.Attributes["start_period"] = attr
	}
	if attr, ok := s.Attributes["time_interval"].(schema.StringAttribute); ok {
		attr.Validators = append(attr.Validators, budgetTimeIntervalValidator{})
		s.Attributes["time_interval"] = attr
	}

	// Add manual validator for end_period
	if endPeriod, ok := s.Attributes["end_period"]; ok {
		// We need to type assert to the specific attribute type to access Validators field
		// end_period is an Int64Attribute
		if int64Attr, ok := endPeriod.(schema.Int64Attribute); ok {
			int64Attr.Validators = append(int64Attr.Validators, budgetEndPeriodValidator{})
			s.Attributes["end_period"] = int64Attr
		}
	}

	// Add UseStateForUnknown to stable Computed-only fields so they don't
	// show as "(known after apply)" on every plan that modifies the resource.
	if attr, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["id"] = attr
	}
	if attr, ok := s.Attributes["create_time"].(schema.Int64Attribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, int64planmodifier.UseStateForUnknown())
		s.Attributes["create_time"] = attr
	}

	// Classify Optional+Computed attributes (clearableattr).
	// See: https://github.com/doitintl/terraform-provider-doit/issues/233

	// Category B: API defaults, state-retained values, or legacy fields — not clearable.
	acknowledgeNotClearable(s,
		"time_interval", // omitting on update retains the prior value
		"amount",        // absent for use_prev_spend and seasonal budgets
		"allow_growth",  // API infers it from growth_per_period on create; PATCH keeps the stored value
		"public",        // the API has no value that removes domain access; omitted keeps the stored value
		"data_source",   // API resolves default (billing-datahub with DataHub metrics, else billing)
		"end_period",    // API rejects clearing (endPeriod=0/null)
		"recipients",    // API auto-assigns creator's email on create

		// recipients_slack_channels — API-populated Slack metadata
		"recipients_slack_channels[*].customer_id", // API-populated
		"recipients_slack_channels[*].name",        // API-populated
		"recipients_slack_channels[*].shared",      // API-populated
		"recipients_slack_channels[*].type",        // API-populated
		"recipients_slack_channels[*].workspace",   // API-populated

		// collaborators — identity/API defaults
		"collaborators[*].email", // identity field
		"collaborators[*].role",  // API defaults role

		// alerts — identity field within list
		"alerts[*].percentage", // identity field within list

		// scopes
		"scopes[*].inverse", // API defaults to false
	)

	// The use_prev_spend check reads the configuration (budgetUsePrevSpendValidator),
	// so an amount that lifecycle.ignore_changes keeps in the plan reaches the API.
	if attr, ok := s.Attributes["amount"].(schema.Float64Attribute); ok {
		note := " The provider rejects `amount` together with `use_prev_spend = true` at plan time. " +
			"An `amount` that `lifecycle { ignore_changes }` keeps is not checked there; the API rejects it at apply."
		attr.Description += note
		attr.MarkdownDescription += note
		s.Attributes["amount"] = attr
	}

	// public: budgets saved before the API validated this value can hold
	// "owner", which Read writes into state and generated configuration. The API
	// accepts it only unchanged (omni#75520), so the schema accepts it too and
	// validateBudgetLegacyPublic rejects it on create and as a change.
	if attr, ok := s.Attributes["public"].(schema.StringAttribute); ok {
		attr.Validators = []validator.String{stringvalidator.OneOf("editor", "viewer", "owner")}
		note := " After creation, removing `public` from this resource keeps the stored value: a budget update has no value that removes domain access (`doit_sharing` can remove it). " +
			"Only the budget owner, an editor collaborator or a service account with Cloud Analytics Admin can change it; the API refuses a change by anyone else with `403`. " +
			"Budgets saved before the API validated this value can hold `owner`, which is accepted only unchanged."
		attr.Description = insertBeforePossibleValues(attr.Description, note)
		attr.MarkdownDescription = insertBeforePossibleValues(attr.MarkdownDescription, note)
		s.Attributes["public"] = attr
	}

	// collaborators: the generated description comes from the create request,
	// which calls the budget a report and leaves out who may change the owner.
	if attr, ok := s.Attributes["collaborators"].(schema.ListNestedAttribute); ok { //nolint:clearableattr // Category B container; its leaves are acknowledged above
		desc := "List of users who can view or edit the budget. A configured list needs exactly one `owner` entry; omit the attribute to make the creator the owner. " +
			"Only the budget owner can change the owner: anyone else, including a service account (which is never the owner), gets `403` for naming another owner or giving the owner's entry another role. " +
			"An unchanged list is not sent on update. A budget saved with more than one owner keeps its list only while it is unchanged."
		attr.Description = desc
		attr.MarkdownDescription = desc
		s.Attributes["collaborators"] = attr
	}

	// Category A: omitting seasonal_amounts removes them. The API then needs
	// amount or use_prev_spend in the same request, which a budget without
	// seasonal amounts has.
	if attr, ok := s.Attributes["seasonal_amounts"].(schema.ListAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, useNullForUnknownListWhenConfigNull())
		attr.Validators = append(attr.Validators, listvalidator.ValueFloat64sAre(float64validator.AtLeast(0)))
		s.Attributes["seasonal_amounts"] = attr
	}

	// Category A: omitting rollover disables it. The request field is a plain
	// pointer, so the update sends enabled = false instead of a JSON null
	// (toUpdateRequest).
	if attr, ok := s.Attributes["rollover"].(schema.SingleNestedAttribute); ok { //nolint:clearableattr // cleared by sending enabled = false, the field has no null representation
		attr.PlanModifiers = append(attr.PlanModifiers, useNullForOmittedBudgetRollover())
		attr.Description += " Removing the block disables rollover."
		attr.MarkdownDescription += " Removing the block disables rollover."
		s.Attributes["rollover"] = attr
	}

	// Category A: nested clearable attributes.
	if scopesAttr, ok := s.Attributes["scopes"].(schema.ListNestedAttribute); ok {
		if attr, ok := scopesAttr.NestedObject.Attributes["values"].(schema.ListAttribute); ok {
			attr.PlanModifiers = append(attr.PlanModifiers, useNullForUnknownListWhenConfigNull())
			scopesAttr.NestedObject.Attributes["values"] = attr
		}
		if attr, ok := scopesAttr.NestedObject.Attributes["mode"].(schema.StringAttribute); ok {
			attr.PlanModifiers = append(attr.PlanModifiers, useNullForUnknownStringWhenConfigNull())
			scopesAttr.NestedObject.Attributes["mode"] = attr
		}
		s.Attributes["scopes"] = scopesAttr
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{
		Create: true,
		Read:   true,
		Update: true,
		Delete: true,
	})

	rejectNullCollectionElements(s.Attributes)
	resp.Schema = s
}

func (r *budgetResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		budgetTypeEndPeriodValidator{},
		budgetAlertsLengthValidator{},
		budgetRecipientsMinLengthValidator{},
		budgetCollaboratorsOwnerValidator{},
		budgetCollaboratorsRoleValidator{},
		budgetSlackChannelsValidator{},
		budgetSeasonalAmountsValidator{},
		budgetRolloverValidator{},
		budgetGrowthValidator{},
		budgetFixedValidator{},
		budgetUsePrevSpendValidator{},
		// Warn when legacy [... N/A] NullFallback sentinels are used in scope values.
		budgetScopeNAValidator{},
	}
}

func (r *budgetResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.Type() == nil || req.Plan.Raw.IsNull() {
		return // destroy
	}
	isCreate := req.State.Raw.Type() == nil || req.State.Raw.IsNull()

	// The clearing modifiers (seasonal_amounts, scopes[*].values and mode) can
	// plan an update on their own, which leaves these server-maintained values
	// at their stored ones.
	planVolatileAttributesUnknownOnUpdate(ctx, req, resp,
		path.Root("update_time"),
		path.Root("current_utilization"),
		path.Root("forecasted_utilization"),
		path.Root("current_period_amount"),
	)

	// Checks that need the stored budget or the create/update distinction,
	// which the config validators do not have.
	validateBudgetSeasonalGrowth(ctx, req, resp, isCreate)
	validateBudgetLegacyPublic(ctx, req, resp, isCreate)
	validateBudgetCollaboratorOwners(ctx, req, resp, isCreate)
	if !isCreate {
		validateBudgetPlanAgainstStoredInterval(ctx, req, resp)
		validateBudgetSeasonalRemoval(ctx, req, resp)
		validateBudgetUsePrevSpendRemoval(ctx, req, resp)
	}

	// Optional+Computed values may be omitted on update and carried forward from
	// state. On create, the backend has no prior values to use.
	if !isCreate {
		return
	}

	var budgetType, timeInterval types.String
	typeDiags := req.Config.GetAttribute(ctx, path.Root("type"), &budgetType)
	intervalDiags := req.Config.GetAttribute(ctx, path.Root("time_interval"), &timeInterval)
	resp.Diagnostics.Append(typeDiags...)
	resp.Diagnostics.Append(intervalDiags...)
	if typeDiags.HasError() || intervalDiags.HasError() {
		return
	}
	if budgetType.IsNull() || budgetType.IsUnknown() || timeInterval.IsUnknown() {
		return
	}

	switch budgetType.ValueString() {
	case "recurring":
		if timeInterval.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("time_interval"), "Missing Required Attribute",
				"Attribute time_interval is required when creating a recurring budget.")
		}
	case "fixed":
		if !timeInterval.IsUnknown() && !timeInterval.IsNull() {
			if timeInterval.ValueString() != "month" {
				resp.Diagnostics.AddAttributeError(path.Root("time_interval"), "Invalid Budget Time Interval",
					"A fixed budget can only use time_interval \"month\" when creating a budget.")
			}
		}
	}
}

func (r *budgetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan budgetResourceModel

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

	// Convert model to API budget type
	budget, diags := plan.toCreateRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create new budget via API
	budgetResp, err := r.client.CreateBudgetWithResponse(ctx, budget)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Budget",
			"Could not create budget, unexpected error: "+err.Error(),
		)
		return
	}

	if budgetResp.StatusCode() != 201 {
		resp.Diagnostics.AddError(
			"Error Creating Budget",
			fmt.Sprintf("Could not create budget, status: %d, body: %s", budgetResp.StatusCode(), string(budgetResp.Body)),
		)
		return
	}

	if budgetResp.JSON201 == nil {
		resp.Diagnostics.AddError(
			"Error creating budget",
			"Could not create budget, empty response",
		)
		return
	}

	// Plan-first state pattern: keep all user-configured values from the plan
	// exactly as-is, and only overlay Computed-only fields from the API response.
	// This prevents "Provider produced inconsistent result" errors caused by the
	// API normalizing user-provided values (stripping sentinels, renaming types).
	// Read and ImportState still use mapBudgetToModel for the full API response.
	resp.Diagnostics.Append(overlayBudgetComputedFields(ctx, budgetResp.JSON201, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *budgetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state budgetResourceModel

	// Read Terraform prior state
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

	// Populate state
	resp.Diagnostics.Append(r.populateState(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Handle externally deleted resource (populateState sets Id to null on 404)
	if state.Id.IsNull() {
		resp.State.RemoveResource(ctx)
		return
	}

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *budgetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan budgetResourceModel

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

	var state budgetResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	budgetID := state.Id.ValueString()

	// Convert model to API budget type
	budget, diags := plan.toUpdateRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	omitUnchangedBudgetUpdateParts(&budget, &plan, &state)

	// Update budget via API
	updateResp, err := r.client.UpdateBudgetWithResponse(ctx, budgetID, budget)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Budget",
			"Could not update budget, unexpected error: "+err.Error(),
		)
		return
	}

	if updateResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error Updating Budget",
			fmt.Sprintf("Could not update budget, status: %d, body: %s", updateResp.StatusCode(), string(updateResp.Body)),
		)
		return
	}

	// Map response directly to state
	if updateResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Updating Budget",
			"Received empty response body",
		)
		return
	}

	// Plan-first state pattern: preserve user's plan values, overlay computed fields only.
	plan.Id = state.Id
	resp.Diagnostics.Append(overlayBudgetComputedFields(ctx, updateResp.JSON200, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *budgetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state budgetResourceModel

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

	// Delete budget via API
	deleteResp, err := r.client.DeleteBudgetWithResponse(ctx, state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting DoiT Budget",
			"Could not delete budget, unexpected error: "+err.Error(),
		)
		return
	}

	// Treat 404 as success - resource is already gone (deleted outside Terraform)
	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		resp.Diagnostics.AddError(
			"Error Deleting DoiT Budget",
			fmt.Sprintf("Could not delete budget, status: %d, body: %s", deleteResp.StatusCode(), string(deleteResp.Body)),
		)
		return
	}
}

// insertBeforePossibleValues adds note to a generated description before its
// trailing "Possible values" line, or at the end when it has none.
func insertBeforePossibleValues(description, note string) string {
	const marker = "\nPossible values"
	before, after, found := strings.Cut(description, marker)
	if !found {
		return description + note
	}
	return before + note + marker + after
}
