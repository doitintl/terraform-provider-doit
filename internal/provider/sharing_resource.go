package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_sharing"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
)

type (
	sharingResource struct {
		client *models.ClientWithResponses
	}
	sharingResourceModel struct {
		resource_sharing.SharingModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

// Ensure the implementation satisfies expected interfaces.
var (
	_ resource.Resource                     = (*sharingResource)(nil)
	_ resource.ResourceWithConfigure        = (*sharingResource)(nil)
	_ resource.ResourceWithImportState      = (*sharingResource)(nil)
	_ resource.ResourceWithConfigValidators = (*sharingResource)(nil)
)

// NewSharingResource creates a new resource sharing resource instance.
func NewSharingResource() resource.Resource {
	return &sharingResource{}
}

// Configure adds the provider configured client to the resource.
func (r *sharingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	r.client = clients.v1
}

func (r *sharingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sharing"
}

func (r *sharingResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_sharing.SharingResourceSchema(ctx)

	s.Description = "Manage permissions associated with specified Cloud Analytics resources. " +
		"Destroying the resource resets the sharing to the owner alone and removes public access " +
		"(allocations keep viewer access). With a service account token, the service account needs edit access " +
		"(public access as editor, or the Cloud Analytics Admin permission), it cannot change the owner, and changing " +
		"public access, which destroying does, needs Cloud Analytics Admin."
	s.MarkdownDescription = "Manage permissions associated with specified Cloud Analytics resources.\n\n" +
		"Destroying the resource resets the sharing to the owner alone and removes public access " +
		"(allocations keep `viewer` access).\n\n" +
		"-> **Service account tokens.** The service account needs the permission that edits the resource type " +
		"(reports and alerts: `cloudAnalyticsUser`; budgets: `budgetsManager`; allocations: `allocationsAdmin`; " +
		"`cloudAnalyticsAdmin` covers every type), and edit access to the resource itself: `public = \"editor\"`, " +
		"or the Cloud Analytics Admin permission (`cloudAnalyticsAdmin`). Without Cloud Analytics Admin, the user who " +
		"created the service account must also be the resource's owner or an editor. A service account can add, change " +
		"and remove editors and viewers. It can never change the owner, and changing `public` needs Cloud Analytics " +
		"Admin. For every resource type except allocations, omitting `public` removes public access, which is a change. " +
		"Destroying changes `public` too, so a service account without Cloud Analytics Admin cannot destroy this " +
		"resource. Destroy it with a user token, or stop managing the sharing without resetting it with a " +
		"`removed` block and `lifecycle { destroy = false }`."

	// resource_type: RequiresReplace
	if attr, ok := s.Attributes["resource_type"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.RequiresReplace())
		s.Attributes["resource_type"] = attr
	}

	// resource_id: RequiresReplace
	if attr, ok := s.Attributes["resource_id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.RequiresReplace())
		s.Attributes["resource_id"] = attr
	}

	// permissions: make Required (not Optional+Computed — user must always specify permissions)
	if attr, ok := s.Attributes["permissions"].(schema.ListNestedAttribute); ok {
		attr.Required = true
		attr.Optional = false
		attr.Computed = false

		// user and role: make Required inside nested permissions
		// The codegen generates these as Optional+Computed because the response schema
		// includes them, but they are required inputs for each permission entry.
		if userAttr, uOk := attr.NestedObject.Attributes["user"].(schema.StringAttribute); uOk {
			userAttr.Required = true
			userAttr.Optional = false
			userAttr.Computed = false
			attr.NestedObject.Attributes["user"] = userAttr
		}
		if roleAttr, rOk := attr.NestedObject.Attributes["role"].(schema.StringAttribute); rOk {
			roleAttr.Required = true
			roleAttr.Optional = false
			roleAttr.Computed = false
			attr.NestedObject.Attributes["role"] = roleAttr
		}

		s.Attributes["permissions"] = attr
	}

	// UseStateForUnknown on stable Computed-only fields so they don't clutter plans
	if attr, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["id"] = attr
	}
	if attr, ok := s.Attributes["name"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["name"] = attr
	}
	if attr, ok := s.Attributes["description"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["description"] = attr
	}
	if attr, ok := s.Attributes["create_time"].(schema.Int64Attribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, int64planmodifier.UseStateForUnknown())
		s.Attributes["create_time"] = attr
	}
	if attr, ok := s.Attributes["update_time"].(schema.Int64Attribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, int64planmodifier.UseStateForUnknown())
		s.Attributes["update_time"] = attr
	}

	// public: for reports, budgets and alerts, allow clearing by setting null in config
	// (workaround for framework issue #603). Allocations always have at least "viewer"
	// public access and cannot be cleared, so an omitted `public` keeps the prior value.
	// sharingPublicClearable also restores the prior value when the framework marks `public`
	// unknown only because another attribute changed (avoids "known after apply" noise),
	// which is why there is no separate UseStateForUnknown here.
	if attr, ok := s.Attributes["public"].(schema.StringAttribute); ok { //nolint:clearableattr // clearable except for allocations (Category A/B by resource_type), see sharingPublicClearable
		attr.PlanModifiers = append(attr.PlanModifiers, sharingPublicClearable())
		s.Attributes["public"] = attr
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{
		Create: true,
		Read:   true,
		Update: true,
		Delete: true,
	})

	resp.Schema = s
}

func (r *sharingResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		sharingOwnerValidator{},
	}
}

func (r *sharingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan sharingResourceModel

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

	// Build API request from plan
	apiReq, diags := buildSharingRequest(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resType := models.UpdateResourcePermissionParamsResourceType(plan.ResourceType.ValueString())
	resID := plan.ResourceId.ValueString()

	// Create (PUT) permissions via API
	putResp, err := r.client.UpdateResourcePermissionWithResponse(ctx, resType, resID, apiReq)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Resource Sharing",
			"Could not set resource permissions, unexpected error: "+err.Error(),
		)
		return
	}

	if putResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error Creating Resource Sharing",
			fmt.Sprintf("Could not set resource permissions, status: %d, body: %s", putResp.StatusCode(), string(putResp.Body)),
		)
		return
	}

	if putResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Creating Resource Sharing",
			"Received empty response body",
		)
		return
	}

	// Plan-first state pattern: keep user values, overlay only Computed-only fields
	resp.Diagnostics.Append(overlaySharingComputedFields(ctx, putResp.JSON200, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sharingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state sharingResourceModel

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

	// Handle externally deleted resource (populateState sets Id to null on 404)
	if state.Id.IsNull() {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *sharingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan sharingResourceModel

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

	// Build API request from plan
	apiReq, diags := buildSharingRequest(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resType := models.UpdateResourcePermissionParamsResourceType(plan.ResourceType.ValueString())
	resID := plan.ResourceId.ValueString()

	// Update (PUT) permissions via API
	putResp, err := r.client.UpdateResourcePermissionWithResponse(ctx, resType, resID, apiReq)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Resource Sharing",
			"Could not update resource permissions, unexpected error: "+err.Error(),
		)
		return
	}

	if putResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error Updating Resource Sharing",
			fmt.Sprintf("Could not update resource permissions, status: %d, body: %s", putResp.StatusCode(), string(putResp.Body)),
		)
		return
	}

	if putResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Updating Resource Sharing",
			"Received empty response body",
		)
		return
	}

	// Plan-first state pattern: preserve user's plan values, overlay computed fields only
	resp.Diagnostics.Append(overlaySharingComputedFields(ctx, putResp.JSON200, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sharingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state sharingResourceModel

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

	resType := state.ResourceType.ValueString()
	resID := state.ResourceId.ValueString()

	// Step 1: GET current permissions to discover the current owner
	getResp, err := r.client.GetResourcePermissionWithResponse(
		ctx,
		models.GetResourcePermissionParamsResourceType(resType),
		resID,
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting Resource Sharing",
			"Could not read current resource permissions: "+err.Error(),
		)
		return
	}

	// Treat 404 as success — resource is already gone
	if getResp.StatusCode() == 404 {
		return
	}

	if getResp.StatusCode() != 200 || getResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Deleting Resource Sharing",
			fmt.Sprintf("Could not read current resource permissions, status: %d, body: %s", getResp.StatusCode(), string(getResp.Body)),
		)
		return
	}

	// Step 2: Find the current owner from the existing permissions
	var ownerPerm *models.ResourcePermission
	if getResp.JSON200.Permissions != nil {
		for _, p := range *getResp.JSON200.Permissions {
			if p.Role != nil && string(*p.Role) == "owner" {
				ownerPerm = &models.ResourcePermission{
					User: p.User,
					Role: p.Role,
				}
				break
			}
		}
	}

	if ownerPerm == nil {
		resp.Diagnostics.AddError(
			"Error Deleting Resource Sharing",
			"Could not find the current owner in the resource permissions. Cannot safely reset permissions.",
		)
		return
	}

	// Step 3: PUT with just the owner (strips all editors/viewers) and no public access.
	// Other resource types treat an omitted public as null. Allocations always have at
	// least "viewer" and keep the stored value when public is omitted, so reset it to
	// "viewer" explicitly; otherwise an "editor" set through Terraform would survive.
	resetPerms := []models.ResourcePermission{*ownerPerm}
	resetReq := models.UpdateResourcePermissionJSONRequestBody{
		Permissions: &resetPerms,
	}
	if resType == sharingAllocationsResourceType {
		resetReq.Public = valueToNullable(models.UpdateResourcePermissionRequestBodyPublic("viewer"))
	}

	putResp, err := r.client.UpdateResourcePermissionWithResponse(
		ctx,
		models.UpdateResourcePermissionParamsResourceType(resType),
		resID,
		resetReq,
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting Resource Sharing",
			"Could not reset resource permissions: "+err.Error()+sharingResetForbiddenHint(err, resType),
		)
		return
	}

	// Treat 404 as success — resource is already gone
	if putResp.StatusCode() != 200 && putResp.StatusCode() != 404 {
		resp.Diagnostics.AddError(
			"Error Deleting Resource Sharing",
			fmt.Sprintf("Could not reset resource permissions, status: %d, body: %s", putResp.StatusCode(), string(putResp.Body)),
		)
	}
}

func (r *sharingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import ID format: {resourceType}/{resourceId}
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Expected import ID in the format 'resourceType/resourceId' (e.g. 'reports/abc123'), got: %s", req.ID),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("resource_type"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("resource_id"), parts[1])...)
}
