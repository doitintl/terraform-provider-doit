package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"

	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_allocation"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
)

type (
	allocationResource struct {
		client *models.ClientWithResponses
	}
	allocationResourceModel struct {
		resource_allocation.AllocationModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                     = (*allocationResource)(nil)
	_ resource.ResourceWithConfigure        = (*allocationResource)(nil)
	_ resource.ResourceWithImportState      = (*allocationResource)(nil)
	_ resource.ResourceWithConfigValidators = (*allocationResource)(nil)
	_ resource.ResourceWithModifyPlan       = (*allocationResource)(nil)
)

// NewAllocationResource creates a new allocation resource instance.
func NewAllocationResource() resource.Resource {
	return &allocationResource{}
}

// Configure adds the provider configured client to the resource.
func (r *allocationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *allocationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *allocationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_allocation"
}

func (r *allocationResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_allocation.AllocationResourceSchema(ctx)

	// Inject validator for rules attribute to enforce 'name' is required for 'create'/'update' actions.
	// See allocationRulesValidator for context on why this workaround is needed.
	if rules, ok := s.Attributes["rules"].(schema.ListNestedAttribute); ok {
		rules.Validators = append(rules.Validators, allocationRulesValidator{})

		// Also inject components validator into rules[].components
		if components, ok := rules.NestedObject.Attributes["components"].(schema.ListNestedAttribute); ok {
			components.Validators = append(components.Validators, allocationComponentsValidator{})
			rules.NestedObject.Attributes["components"] = components
		}

		if vp, ok := rules.NestedObject.Attributes["validity_periods"].(schema.ListNestedAttribute); ok {
			vp.Validators = append(vp.Validators, allocationValidityPeriodsValidator{})
			vp.PlanModifiers = append(vp.PlanModifiers, useNullForUnknownListWhenConfigNull())
			if sd, ok := vp.NestedObject.Attributes["start_date"].(schema.StringAttribute); ok {
				sd.Validators = append(sd.Validators, dateValidator{})
				sd.PlanModifiers = append(sd.PlanModifiers, useNullForUnknownStringWhenConfigNull())
				vp.NestedObject.Attributes["start_date"] = sd
			}
			if ed, ok := vp.NestedObject.Attributes["end_date"].(schema.StringAttribute); ok {
				ed.Validators = append(ed.Validators, dateValidator{})
				ed.PlanModifiers = append(ed.PlanModifiers, useNullForUnknownStringWhenConfigNull())
				vp.NestedObject.Attributes["end_date"] = ed
			}
			rules.NestedObject.Attributes["validity_periods"] = vp
		}

		if ve, ok := rules.NestedObject.Attributes["value_extraction"].(schema.SingleNestedAttribute); ok {
			ve.Validators = append(ve.Validators, allocationValueExtractionValidator{})
			ve.PlanModifiers = append(ve.PlanModifiers, useNullForUnknownValueExtraction())
			if fb, ok := ve.Attributes["fallback"].(schema.StringAttribute); ok {
				fb.PlanModifiers = append(fb.PlanModifiers, useNullForUnknownStringWhenConfigNull())
				ve.Attributes["fallback"] = fb
			}
			if sources, ok := ve.Attributes["sources"].(schema.ListNestedAttribute); ok {
				sources.Validators = append(sources.Validators, allocationValueExtractionSourcesValidator{})
				if prov, ok := sources.NestedObject.Attributes["providers"].(schema.ListAttribute); ok {
					prov.PlanModifiers = append(prov.PlanModifiers, useNullForUnknownListNullWhenConfigNull(types.StringType))
					sources.NestedObject.Attributes["providers"] = prov
				}
				ve.Attributes["sources"] = sources
			}
			rules.NestedObject.Attributes["value_extraction"] = ve
		}

		s.Attributes["rules"] = rules
	}

	// Inject components validator into rule.components
	if rule, ok := s.Attributes["rule"].(schema.SingleNestedAttribute); ok {
		if components, ok := rule.Attributes["components"].(schema.ListNestedAttribute); ok {
			components.Validators = append(components.Validators, allocationComponentsValidator{})
			rule.Attributes["components"] = components
		}
		if vp, ok := rule.Attributes["validity_periods"].(schema.ListNestedAttribute); ok {
			vp.Validators = append(vp.Validators, allocationValidityPeriodsValidator{})
			vp.PlanModifiers = append(vp.PlanModifiers, useNullForUnknownListWhenConfigNull())
			if sd, ok := vp.NestedObject.Attributes["start_date"].(schema.StringAttribute); ok {
				sd.Validators = append(sd.Validators, dateValidator{})
				sd.PlanModifiers = append(sd.PlanModifiers, useNullForUnknownStringWhenConfigNull())
				vp.NestedObject.Attributes["start_date"] = sd
			}
			if ed, ok := vp.NestedObject.Attributes["end_date"].(schema.StringAttribute); ok {
				ed.Validators = append(ed.Validators, dateValidator{})
				ed.PlanModifiers = append(ed.PlanModifiers, useNullForUnknownStringWhenConfigNull())
				vp.NestedObject.Attributes["end_date"] = ed
			}
			rule.Attributes["validity_periods"] = vp
		}
		// Category A: null is a valid stored state and the API clears it on an explicit
		// null (omitting it keeps the stored value), same wiring as rules[*].value_extraction.
		if ve, ok := rule.Attributes["value_extraction"].(schema.SingleNestedAttribute); ok {
			ve.Validators = append(ve.Validators, allocationValueExtractionValidator{})
			ve.PlanModifiers = append(ve.PlanModifiers, useNullForUnknownValueExtraction())
			if fb, ok := ve.Attributes["fallback"].(schema.StringAttribute); ok {
				fb.PlanModifiers = append(fb.PlanModifiers, useNullForUnknownStringWhenConfigNull())
				ve.Attributes["fallback"] = fb
			}
			if sources, ok := ve.Attributes["sources"].(schema.ListNestedAttribute); ok {
				sources.Validators = append(sources.Validators, allocationValueExtractionSourcesValidator{})
				if prov, ok := sources.NestedObject.Attributes["providers"].(schema.ListAttribute); ok {
					prov.PlanModifiers = append(prov.PlanModifiers, useNullForUnknownListNullWhenConfigNull(types.StringType))
					sources.NestedObject.Attributes["providers"] = prov
				}
				ve.Attributes["sources"] = sources
			}
			// The API wording ("omit it to keep the stored value") describes a raw PATCH.
			// Here the configuration is the source of truth: omitting the block plans
			// null and sends an explicit null.
			ve.Description = "Extracts a value (for example a label or tag value) from the rows the rule matches. " +
				"The configuration is the source of truth: removing this block clears the stored extraction, " +
				"so declare it to keep it."
			ve.MarkdownDescription = ve.Description
			rule.Attributes["value_extraction"] = ve
		}
		s.Attributes["rule"] = rule
	}

	// Category A: splits are user-authored and the configuration is the source of
	// truth. Omitting the attribute plans [] and the update sends [], which removes
	// the stored splits (the API treats a null splits as "keep"). Inside an element,
	// every Optional+Computed field is one the API never fills in, so a null config
	// value plans null and the field is left out of the replaced split.
	if splits, ok := s.Attributes["splits"].(schema.ListNestedAttribute); ok {
		splits.Validators = append(splits.Validators, allocationSplitsValidator{})
		splits.PlanModifiers = append(splits.PlanModifiers, useNullForUnknownListWhenConfigNull())
		if driver, ok := splits.NestedObject.Attributes["driver"].(schema.SingleNestedAttribute); ok {
			driver.PlanModifiers = append(driver.PlanModifiers, useNullForUnknownSplitDriver())
			splits.NestedObject.Attributes["driver"] = driver
		}
		if origin, ok := splits.NestedObject.Attributes["origin"].(schema.SingleNestedAttribute); ok {
			if id, ok := origin.Attributes["id"].(schema.StringAttribute); ok {
				id.PlanModifiers = append(id.PlanModifiers, useNullForUnknownStringWhenConfigNull())
				origin.Attributes["id"] = id
			}
			splits.NestedObject.Attributes["origin"] = origin
		}
		if targets, ok := splits.NestedObject.Attributes["targets"].(schema.ListNestedAttribute); ok {
			if id, ok := targets.NestedObject.Attributes["id"].(schema.StringAttribute); ok {
				id.PlanModifiers = append(id.PlanModifiers, useNullForUnknownStringWhenConfigNull())
				targets.NestedObject.Attributes["id"] = id
			}
			if value, ok := targets.NestedObject.Attributes["value"].(schema.Float64Attribute); ok {
				value.PlanModifiers = append(value.PlanModifiers, useNullForUnknownFloat64WhenConfigNull())
				// The spec says the values "must total 1", but the API accepts any total
				// up to 1 and rejects only a larger one.
				value.Description = "Share of the origin's cost as a fraction, so 0.3 is 30%. Required in `custom` mode " +
					"and not allowed in any other. The values of one split can total at most 1; the API rejects a larger total."
				value.MarkdownDescription = value.Description
				targets.NestedObject.Attributes["value"] = value
			}
			splits.NestedObject.Attributes["targets"] = targets
		}
		splits.Description = "Cost splits of a group allocation. A split takes the cost of one bucket (`origin`: a rule " +
			"of this group, or its unallocated costs) and distributes it across other buckets of the same group (`targets`). " +
			"Splits apply in order to every report that uses this allocation. A rule is named by its `id`, the id of the " +
			"allocation the rule references: reference a rule with `action = \"select\"` and `id = doit_allocation.<name>.id`, " +
			"and use the same reference in `origin.id` or `targets[*].id`. The ids of rules with `action = \"create\"` are " +
			"only known after apply. Not allowed on single allocations. The configuration is the source of truth: " +
			"removing this attribute removes the stored splits, including splits saved in the DoiT console."
		splits.MarkdownDescription = splits.Description
		s.Attributes["splits"] = splits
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
	if attr, ok := s.Attributes["allocation_type"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["allocation_type"] = attr
	}
	if attr, ok := s.Attributes["type"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["type"] = attr
	}

	// Category B: rule nested attributes are rule-type-dependent.
	// For "select" rules, name/description/formula are API-computed from the
	// source allocation. For "create" rules, they are user-authored. Since
	// schema-level modifiers fire at plan time and can't distinguish rule types,
	// we must classify as Cat B to avoid drift on select rules. This means users
	// cannot clear these fields on create rules via config removal — they must
	// explicitly set them to "" instead.
	acknowledgeNotClearable(s,
		"rule",                 // top-level O+C object; ExactlyOneOf(rule,rules) fixes the allocation type after create — switching/removing it forces replacement in ModifyPlan (API rejects an in-place switch)
		"rules[*].id",          // API-assigned on create, preserved when config null
		"rules[*].name",        // API-computed for select rules
		"rules[*].description", // API-computed for select rules
		"rules[*].formula",     // API-computed for select rules
	)

	// Category A: user-authored label for unallocated costs in group allocations.
	if attr, ok := s.Attributes["unallocated_costs"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, useEmptyForUnknownWhenConfigNull())
		s.Attributes["unallocated_costs"] = attr
	}

	// Category A: user-controlled toggle, cleared with an explicit false rather than
	// null — the API returns 200 for a null anomalyDetection but leaves the stored
	// value untouched, so planning null would drift permanently.
	if attr, ok := s.Attributes["anomaly_detection"].(schema.BoolAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, useEmptyForUnknownBoolWhenConfigNull())
		s.Attributes["anomaly_detection"] = attr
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

func (r *allocationResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			path.MatchRoot("rule"),
			path.MatchRoot("rules"),
		),
		resourcevalidator.RequiredTogether(
			path.MatchRoot("rules"),
			path.MatchRoot("unallocated_costs"),
		),
		resourcevalidator.Conflicting(
			path.MatchRoot("rule"),
			path.MatchRoot("unallocated_costs"),
		),
		// The API rejects anomalyDetection on group allocations with a 400
		// ("group allocation can not have 'anomalyDetection' field") on both
		// create and update. Catch it at plan time instead.
		resourcevalidator.Conflicting(
			path.MatchRoot("anomaly_detection"),
			path.MatchRoot("rules"),
		),
		// Only group allocations carry splits: the API rejects splits (even an
		// empty list) on a single allocation update with a 400 ("single allocation
		// can not have 'splits' field"). Read keeps splits null for singles, so
		// generated import configuration passes this check.
		resourcevalidator.Conflicting(
			path.MatchRoot("rule"),
			path.MatchRoot("splits"),
		),
	}
}

func (r *allocationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan allocationResourceModel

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

	// Generate API request body from state
	allocationReq, diags := plan.toCreateRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Save state into Terraform state
	allocationResp, err := r.client.CreateAllocationWithResponse(ctx, allocationReq)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating allocation",
			"Could not create allocation, unexpected error: "+err.Error(),
		)
		return
	}

	if allocationResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error creating allocation",
			fmt.Sprintf("Could not create allocation, status: %d, body: %s", allocationResp.StatusCode(), string(allocationResp.Body)),
		)
		return
	}

	if allocationResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error creating allocation",
			"Could not create allocation, empty response",
		)
		return
	}

	if allocationResp.JSON200.Id == nil {
		resp.Diagnostics.AddError(
			"Error creating allocation",
			"Could not create allocation, response missing ID",
		)
		return
	}

	// Plan-first state pattern: keep all user-configured values from the plan
	// exactly as-is, and only overlay Computed-only fields from the API response.
	// This prevents "Provider produced inconsistent result" errors caused by the
	// API normalizing user-provided values (stripping sentinels, renaming services).
	// Read and ImportState still use mapAllocationToModel for the full API response.
	resp.Diagnostics.Append(r.overlayAllocationComputedFields(ctx, allocationResp.JSON200, &plan)...)
	if resp.Diagnostics.HasError() {
		if !plan.Id.IsUnknown() && !plan.Id.IsNull() {
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		}
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *allocationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state allocationResourceModel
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
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Handle externally deleted resource (populateState sets Id to null on 404)
	if state.Id.IsNull() {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *allocationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan allocationResourceModel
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

	// Generate API request body from plan
	allocation, diags := plan.toUpdateRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// We need the allocation ID from state for the API call.
	var stateId types.String
	diags = req.State.GetAttribute(ctx, path.Root("id"), &stateId)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if stateId.IsNull() || stateId.IsUnknown() {
		resp.Diagnostics.AddError(
			"Error updating allocation",
			"Could not update allocation because the resource ID in state is null or unknown.",
		)
		return
	}

	// Prior-state rules identify the members this group defines inline, so ones dropped by this
	// update can be deleted afterwards.
	var priorRules types.List
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("rules"), &priorRules)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update the allocation
	updateResp, err := r.client.UpdateAllocationWithResponse(ctx, stateId.ValueString(), allocation)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error updating allocation",
			"Could not update allocation, unexpected error: "+err.Error(),
		)
		return
	}

	if updateResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error updating allocation",
			fmt.Sprintf("Could not update allocation, status: %d, body: %s", updateResp.StatusCode(), string(updateResp.Body)),
		)
		return
	}

	if updateResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error updating allocation",
			"Could not update allocation, empty response",
		)
		return
	}

	if updateResp.JSON200.Id == nil {
		resp.Diagnostics.AddError(
			"Error updating allocation",
			"Could not update allocation, response missing ID",
		)
		return
	}

	// Plan-first state pattern: keep all user-configured values from the plan
	// exactly as-is, and only overlay Computed-only fields from the API response.
	prior, d := rulesFromList(ctx, priorRules)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.overlayAllocationComputedFields(ctx, updateResp.JSON200, &plan)...)
	// The PATCH has already changed group membership. Delete removed owned members
	// even if reading details of a surviving member failed during the overlay.
	if removed, confirmed := removedInlineRuleIDsFromResponse(prior, updateResp.JSON200); confirmed {
		resp.Diagnostics.Append(r.deleteAllocations(ctx, removed)...)
	} else if ids := inlineRuleIDs(prior); len(ids) > 0 {
		resp.Diagnostics.AddWarning("Inline allocation cleanup could not be confirmed",
			"The update response omitted complete group membership; check previously owned allocation IDs for orphaned members: "+strings.Join(ids, ", "))
	}
	if resp.Diagnostics.HasError() {
		if !plan.Id.IsUnknown() && !plan.Id.IsNull() {
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		}
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *allocationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state allocationResourceModel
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

	deleteResp, err := r.client.DeleteAllocationWithResponse(ctx, state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting DoiT Allocation",
			"Could not delete allocation, unexpected error: "+err.Error(),
		)
		return
	}

	// Treat 404 as success - resource is already gone (deleted outside Terraform)
	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		resp.Diagnostics.AddError(
			"Error Deleting DoiT Allocation",
			fmt.Sprintf("Could not delete allocation, status: %d, body: %s", deleteResp.StatusCode(), string(deleteResp.Body)),
		)
		return
	}

	// The API does not delete group members with the group. Remove the inline ones
	// (action="create" or "update") now that nothing references them. A failed delete is
	// reported as a warning, since a retry is impossible once the group is gone.
	rules, d := rulesFromList(ctx, state.Rules)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.deleteAllocations(ctx, inlineRuleIDs(rules))...)
}

// deleteAllocations deletes the given allocations, treating 404 as already deleted. It attempts
// every id. A failure is reported as a warning naming the allocation rather than an error: by
// the time this runs the group is already deleted or updated, so failing would keep the old
// state, and the next refresh would drop the ids (the group is gone, or no longer lists the
// rule) and make the cleanup impossible to retry. The warning gives the id to delete by hand.
func (r *allocationResource) deleteAllocations(ctx context.Context, ids []string) diag.Diagnostics {
	var diags diag.Diagnostics
	warn := func(id, reason string) {
		diags.AddWarning(
			"Inline allocation was not deleted",
			fmt.Sprintf("The group no longer references allocation %s, which it defined inline, but deleting it failed (%s). "+
				"It still exists and is no longer managed by Terraform; delete it manually.", id, reason),
		)
	}
	for _, id := range ids {
		delResp, err := r.client.DeleteAllocationWithResponse(ctx, id)
		if err != nil {
			warn(id, "unexpected error: "+err.Error())
			continue
		}
		if sc := delResp.StatusCode(); sc != 200 && sc != 204 && sc != 404 {
			warn(id, fmt.Sprintf("status: %d, body: %s", sc, string(delResp.Body)))
		}
	}
	return diags
}

// rulesFromList decodes a group's rules list, tolerating unknown elements (plans can contain
// them). Null and unknown lists yield no rules.
func rulesFromList(ctx context.Context, rules types.List) ([]resource_allocation.RulesValue, diag.Diagnostics) {
	if rules.IsNull() || rules.IsUnknown() {
		return nil, nil
	}
	var out []resource_allocation.RulesValue
	diags := rules.ElementsAs(ctx, &out, true)
	return out, diags
}

// inlineRuleIDs returns the ids of allocations a group defines itself. The API has no notion of
// inline rules: a rule sent with action="create" becomes an ordinary single allocation, identical
// to one referenced with action="select", and "update" is the verb the API expects to change
// such a rule later (the provider sends it for create rules that already have an id). The action
// kept in state is therefore the only record of ownership: "create" and "update" rules are
// inline definitions, "select" rules only reference an allocation managed elsewhere. Rules
// without an id, and the all-"select" rules of an imported group, are never owned.
func inlineRuleIDs(rules []resource_allocation.RulesValue) []string {
	var ids []string
	seen := make(map[string]struct{}, len(rules))
	for _, rule := range rules {
		if action := rule.Action.ValueString(); action != "create" && action != "update" {
			continue
		}
		if rule.Id.IsNull() || rule.Id.IsUnknown() || rule.Id.ValueString() == "" {
			continue
		}
		id := rule.Id.ValueString()
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

// removedInlineRuleIDs returns inline allocations present in the prior rules that no planned
// rule references any more. Matching is by id regardless of action, so a rule that merely
// changed action (or was renamed and kept its id) is not deleted.
func removedInlineRuleIDs(prior, planned []resource_allocation.RulesValue) []string {
	stillReferenced := make(map[string]struct{}, len(planned))
	for _, rule := range planned {
		if !rule.Id.IsNull() && !rule.Id.IsUnknown() {
			stillReferenced[rule.Id.ValueString()] = struct{}{}
		}
	}
	var removed []string
	for _, id := range inlineRuleIDs(prior) {
		if _, ok := stillReferenced[id]; !ok {
			removed = append(removed, id)
		}
	}
	return removed
}

// removedInlineRuleIDsFromResponse uses confirmed post-PATCH membership. A nil
// rules field does not prove that every prior member was removed.
func removedInlineRuleIDsFromResponse(prior []resource_allocation.RulesValue, response *models.Allocation) ([]string, bool) {
	if response.Rules == nil {
		return nil, false
	}
	stillReferenced := make(map[string]struct{}, len(*response.Rules))
	for _, rule := range *response.Rules {
		member := nullableToPointer(rule)
		if member == nil || member.Id == nil || *member.Id == "" {
			return nil, false
		}
		stillReferenced[*member.Id] = struct{}{}
	}
	var removed []string
	for _, id := range inlineRuleIDs(prior) {
		if _, ok := stillReferenced[id]; !ok {
			removed = append(removed, id)
		}
	}
	return removed, true
}

// ModifyPlan implements identity-aware rule ID matching for group allocation in-line rules.
// Pass 1 matches by exact name. Pass 2 uses tiered content-based matching for renamed rules:
//   - Tier 1: formula + components both match (pure rename)
//   - Tier 2: components only match (rename + formula change)
//   - Tier 3: formula only match (rename + component change)
//
// Each tier requires a unique 1:1 match. If all three fields change simultaneously (name,
// formula, and components), the rule cannot be matched and a warning is emitted for
// action="update" rules — set the id attribute explicitly in that case.
func (r *allocationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Skip if state or plan is null (e.g. resource creation or deletion)
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	// The allocation type is fixed after create: rule (single) and rules (group) are
	// mutually exclusive (ExactlyOneOf) and the API rejects switching between them in
	// place (rule->rules => 400, rules->rule => 500). Force replacement when one is
	// cleared from config, so a type switch becomes a clean destroy+create instead of
	// an API error (Category C, like config.count on doit_report). Within-type edits
	// (rule->rule, rules->rules add/remove) leave both attributes set and are
	// unaffected. This runs before the rules-null early return below, since a type
	// switch always has rules null on one side.
	requiresReplaceWhenCleared[resource_allocation.RuleValue](ctx, req, resp, path.Root("rule"))
	requiresReplaceWhenCleared[types.List](ctx, req, resp, path.Root("rules"))
	if resp.Diagnostics.HasError() {
		return
	}

	// The clearing modifiers can plan an update on their own, which leaves
	// update_time at its stored value.
	planVolatileAttributesUnknownOnUpdate(ctx, req, resp, path.Root("update_time"))

	var stateModel allocationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &stateModel)...)
	// Read the plan from the response: the rule ID matching below sets the
	// whole plan, which must keep update_time unknown.
	var planModel allocationResourceModel
	resp.Diagnostics.Append(resp.Plan.Get(ctx, &planModel)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Skip if rules list in state or plan is null or unknown
	if stateModel.Rules.IsNull() || stateModel.Rules.IsUnknown() ||
		planModel.Rules.IsNull() || planModel.Rules.IsUnknown() {
		return
	}

	var stateRules []resource_allocation.RulesValue
	resp.Diagnostics.Append(stateModel.Rules.ElementsAs(ctx, &stateRules, false)...)
	var planRules []resource_allocation.RulesValue
	resp.Diagnostics.Append(planModel.Rules.ElementsAs(ctx, &planRules, true)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Collect state rule candidates with known non-empty IDs.
	// All actions are included (not just "create"/"update") because after ImportState,
	// fillAllocationCommon defaults every rule to action="select" since the API doesn't
	// return the action field. Filtering on action would prevent ID recovery on reapply.
	// Plan-side gating (isInlineRuleNeedingID) restricts matching to "create"/"update"
	// plan rules, so genuine "select" plan rules won't consume candidates.
	type inlineStateRule struct {
		stateIdx int
		id       string
		name     string
		formula  string
		used     bool
	}

	var inlineCandidates []inlineStateRule
	for i, sRule := range stateRules {
		if sRule.Id.IsNull() || sRule.Id.IsUnknown() || sRule.Id.ValueString() == "" {
			continue
		}
		inlineCandidates = append(inlineCandidates, inlineStateRule{
			stateIdx: i,
			id:       sRule.Id.ValueString(),
			name:     sRule.Name.ValueString(),
			formula:  sRule.Formula.ValueString(),
			used:     false,
		})
	}

	// Pre-reserve candidates whose IDs already appear as explicit IDs in plan rules
	// (e.g. action="select" with id="X"). This prevents content-matching from also
	// claiming the same candidate for a different rule.
	for _, pRule := range planRules {
		if pRule.Id.IsNull() || pRule.Id.IsUnknown() {
			continue
		}
		explicitID := pRule.Id.ValueString()
		if explicitID == "" {
			continue
		}
		for cIdx := range inlineCandidates {
			if !inlineCandidates[cIdx].used && inlineCandidates[cIdx].id == explicitID {
				inlineCandidates[cIdx].used = true
				break
			}
		}
	}

	isInlineRuleNeedingID := func(pRule resource_allocation.RulesValue) bool {
		action := pRule.Action.ValueString()
		if action != "create" && action != "update" {
			return false
		}
		if !pRule.Id.IsNull() && !pRule.Id.IsUnknown() && pRule.Id.ValueString() != "" {
			return false
		}
		return true
	}

	planModified := false

	// Pass 1: Exact Name Match
	for i := range planRules {
		if !isInlineRuleNeedingID(planRules[i]) {
			continue
		}
		planName := planRules[i].Name.ValueString()
		if planName == "" {
			continue
		}

		for cIdx := range inlineCandidates {
			cand := &inlineCandidates[cIdx]
			if !cand.used && cand.name == planName {
				cand.used = true
				planRules[i].Id = types.StringValue(cand.id)
				planModified = true
				break
			}
		}
	}

	// Pass 2: Tiered content-based matching for renamed rules.
	// When a rule is renamed, Pass 1 (name match) misses it. We try three tiers of
	// decreasing specificity, each requiring a unique 1:1 match. This ensures any
	// single-field change (name, formula, or components) still produces an in-place update.
	type tierMatch struct {
		planIdx int
		candIdx int
	}

	commitMatches := func(matches []tierMatch) {
		for _, m := range matches {
			cand := &inlineCandidates[m.candIdx]
			cand.used = true
			planRules[m.planIdx].Id = types.StringValue(cand.id)
			planModified = true
		}
	}

	runTier := func(matchFn func(planIdx, candIdx int) bool) []tierMatch {
		type tentative struct {
			candIdx int
			count   int
		}
		planHits := map[int]*tentative{}
		for i := range planRules {
			if !isInlineRuleNeedingID(planRules[i]) {
				continue
			}
			for cIdx := range inlineCandidates {
				if inlineCandidates[cIdx].used {
					continue
				}
				if matchFn(i, cIdx) {
					if h, ok := planHits[i]; ok {
						h.count++
					} else {
						planHits[i] = &tentative{candIdx: cIdx, count: 1}
					}
				}
			}
		}
		// Only keep plan rules with exactly 1 candidate match.
		var unique []tierMatch
		for pIdx, h := range planHits {
			if h.count == 1 {
				unique = append(unique, tierMatch{planIdx: pIdx, candIdx: h.candIdx})
			}
		}
		// Count how many plan rules claimed each candidate. Drop any candidate
		// claimed by more than one plan rule — neither claim is a true 1:1 match.
		candClaims := map[int]int{}
		for _, m := range unique {
			candClaims[m.candIdx]++
		}
		var result []tierMatch
		for _, m := range unique {
			if candClaims[m.candIdx] == 1 {
				result = append(result, m)
			}
		}
		return result
	}

	// Tier 1: Formula + Components match (pure rename — strongest signal)
	commitMatches(runTier(func(pIdx, cIdx int) bool {
		return planRules[pIdx].Formula.Equal(stateRules[inlineCandidates[cIdx].stateIdx].Formula) &&
			planRules[pIdx].Components.Equal(stateRules[inlineCandidates[cIdx].stateIdx].Components)
	}))

	// Tier 2: Components only match (rename + formula change)
	commitMatches(runTier(func(pIdx, cIdx int) bool {
		pc := planRules[pIdx].Components
		if pc.IsNull() || pc.IsUnknown() {
			return false
		}
		return pc.Equal(stateRules[inlineCandidates[cIdx].stateIdx].Components)
	}))

	// Tier 3: Formula only match (rename + component change — weakest signal)
	commitMatches(runTier(func(pIdx, cIdx int) bool {
		pf := planRules[pIdx].Formula
		if pf.IsNull() || pf.IsUnknown() || pf.ValueString() == "" {
			return false
		}
		return pf.Equal(stateRules[inlineCandidates[cIdx].stateIdx].Formula)
	}))

	// Error on unmatched action="update" rules — the API requires an ID for updates.
	for i := range planRules {
		if planRules[i].Action.ValueString() == "update" && isInlineRuleNeedingID(planRules[i]) {
			resp.Diagnostics.AddError(
				"Unmatched allocation rule",
				fmt.Sprintf("Rule %q has action \"update\" but could not be matched to an existing rule by name, formula, or components. "+
					"Either set the rule's id attribute explicitly to target an existing rule, "+
					"or change the action to \"create\" to create a new rule.",
					planRules[i].Name.ValueString()),
			)
		}
	}

	if !planModified {
		return
	}

	rulesValue, diags := types.ListValueFrom(ctx, resource_allocation.RulesValue{}.Type(ctx), planRules)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	planModel.Rules = rulesValue
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &planModel)...)
}
