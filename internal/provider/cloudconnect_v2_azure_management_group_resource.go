package provider

import (
	"context"
	"fmt"
	"strings"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_azure_management_group"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type (
	cloudconnectV2AzureManagementGroupResource struct {
		client *modelsv2.ClientWithResponses
	}
	cloudconnectV2AzureManagementGroupResourceModel struct {
		resource_cloudconnect_v2_azure_management_group.CloudconnectV2AzureManagementGroupModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

var (
	_ resource.Resource                = (*cloudconnectV2AzureManagementGroupResource)(nil)
	_ resource.ResourceWithConfigure   = (*cloudconnectV2AzureManagementGroupResource)(nil)
	_ resource.ResourceWithImportState = (*cloudconnectV2AzureManagementGroupResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*cloudconnectV2AzureManagementGroupResource)(nil)
)

// NewCloudconnectV2AzureManagementGroupResource creates the Cloud Connect v2
// Azure management group resource.
func NewCloudconnectV2AzureManagementGroupResource() resource.Resource {
	return &cloudconnectV2AzureManagementGroupResource{}
}

func (r *cloudconnectV2AzureManagementGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	r.client = clients.v2
}

func (r *cloudconnectV2AzureManagementGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_azure_management_group"
}

// ImportState imports by the connection id, which the API assigns.
func (r *cloudconnectV2AzureManagementGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *cloudconnectV2AzureManagementGroupResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_cloudconnect_v2_azure_management_group.CloudconnectV2AzureManagementGroupResourceSchema(ctx)

	s.Description = "Connects a Microsoft Azure management group to DoiT Cloud Connect (onboarding API v2). " +
		"An Azure tenant can have one management group connection, across all DoiT customers."
	s.MarkdownDescription = "Connects a Microsoft Azure management group to DoiT Cloud Connect (onboarding API v2).\n\n" +
		"An Azure tenant can have one management group connection, across all DoiT customers. " +
		"Changing `tenant_id` or `management_group_id` therefore deletes the connection before it creates the new one; " +
		"`create_before_destroy` cannot work for this resource.\n\n" +
		"~> Before the connection can be created, DoiT's application needs the roles of the selected features at the management group, " +
		"each assigned with the customer binding of your DoiT customer as the role assignment's description. " +
		"The `doit_cloudconnect_v2_azure_requirements` data source resolves the roles and the customer binding (the example builds the role assignments from it). " +
		"Azure can take a few minutes to make a new role assignment visible; until then the create fails."

	// Create-only in the API (PATCH accepts only feature_ids). The API stores
	// both ids in lower case, so a change in case only names the same
	// connection and updates in place (Update writes nothing to the API then).
	for _, name := range []string{"tenant_id", "management_group_id"} {
		if attr, ok := s.Attributes[name].(schema.StringAttribute); ok {
			attr.PlanModifiers = append(attr.PlanModifiers, requiresReplaceUnlessCaseOnly())
			s.Attributes[name] = attr
		}
	}

	// Stable after create.
	if attr, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["id"] = attr
	}
	if attr, ok := s.Attributes["binding_id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["binding_id"] = attr
	}
	if attr, ok := s.Attributes["registered_via"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["registered_via"] = attr
	}

	// etag, revision, registration, baseline_checks, feature_verification,
	// follow_ups, client_user_agent and catalog_version change on updates or
	// in the background: no UseStateForUnknown, and ModifyPlan marks them
	// unknown on every update. registration is volatile although it looks
	// stable: the backend's permission checks rewrite the registration time
	// without a new revision, as for AWS accounts.

	// Where the spec's text describes the API, say what the attribute does in
	// Terraform.
	setAttributeDescriptions(s.Attributes, map[string]string{
		"id": "ID of the connection, assigned by the API. Use it to import the connection.",
		"tenant_id": "ID (a UUID) of the Microsoft Entra tenant that holds the management group. " +
			"The API stores it in lower case; the spelling in the configuration is kept. " +
			"Changing it to another tenant replaces the connection: the existing one is deleted and a new one is created. " +
			"A change in case only updates the connection in place.",
		"management_group_id": "ID of the Azure management group (not its display name or full resource path). " +
			"The API stores it in lower case; the spelling in the configuration is kept. " +
			"Changing it to another management group replaces the connection: the existing one is deleted and a new one is created. " +
			"A change in case only updates the connection in place.",
		"etag": "Current ETag of the connection. The provider sends it with updates and deletes to detect changes made outside Terraform. " +
			"Background health checks and verification runs do not change it.",
		"binding_id": "Key of the management group's binding. " +
			"Entries of `follow_ups` and `feature_verification.checks` refer to the binding by this key.",
		"baseline_checks": "Result of the checks the API ran when the management group was registered. " +
			"It describes the registration, not the connection's current state; see `feature_verification` for that.",
		"feature_ids": "Cloud Connect features to enable on the management group, such as `advisor`, `cloud-diagrams` or `composer`. " +
			"The features available depend on your entitlements, and each needs its roles at the management group.",
		"catalog_version": "Version of the Cloud Connect feature catalog that the API recorded when the connection was last created " +
			"or changed. Unset for connections not changed since before the v2 API.",
		"follow_ups": "Follow-up steps that changes to the connection started, including those of earlier changes. " +
			"A failed step of a feature is reported as a warning by every apply that changes the connection " +
			"while the feature is selected (the API retries such steps), and by the apply that deselects it.",
	})

	s.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{
		Create: true,
		Read:   true,
		Update: true,
		Delete: true,
	})

	rejectNullCollectionElements(s.Attributes)
	resp.Schema = s
}

// ModifyPlan marks the volatile computed attributes unknown on every update.
func (r *cloudconnectV2AzureManagementGroupResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	planVolatileAttributesUnknownOnUpdate(ctx, req, resp,
		path.Root("etag"),
		path.Root("revision"),
		path.Root("registration"),
		path.Root("baseline_checks"),
		path.Root("feature_verification"),
		path.Root("follow_ups"),
		path.Root("client_user_agent"),
		path.Root("catalog_version"),
	)
}

func (r *cloudconnectV2AzureManagementGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan cloudconnectV2AzureManagementGroupResourceModel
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

	// The API retries nothing itself: a registration gate refusal that says
	// "retryable": true clears once Azure has propagated the access, and a busy
	// connection once the other write is done. A role assignment without the
	// customer binding is refused as not retryable (and so is one that Azure
	// does not show yet), so that refusal is reported at once.
	var createResp *modelsv2.CreateAzureCloudConnectManagementGroupResp
	err := retryOnProblemCodes(ctx, []string{problemCodeRegistrationGateFailed, problemCodeConnectionBusy}, func(idempotencyKey string) error {
		var err error
		createResp, err = r.client.CreateAzureCloudConnectManagementGroupWithResponse(ctx,
			&modelsv2.CreateAzureCloudConnectManagementGroupParams{IdempotencyKey: idempotencyKey}, apiReq)
		return err
	})
	if err != nil {
		resp.Diagnostics.AddError("Error Creating Cloud Connect Azure Management Group",
			apiErrorDetail("Could not connect Azure management group "+apiReq.ManagementGroupId, err)+
				r.connectionExistsHint(ctx, apiReq.TenantId, apiReq.ManagementGroupId, err))
		return
	}

	if createResp.StatusCode() != 201 {
		resp.Diagnostics.AddError("Error Creating Cloud Connect Azure Management Group",
			fmt.Sprintf("Could not connect Azure management group %s, status: %d, body: %s",
				apiReq.ManagementGroupId, createResp.StatusCode(), string(createResp.Body)))
		return
	}
	if createResp.JSON201 == nil {
		resp.Diagnostics.AddError("Error Creating Cloud Connect Azure Management Group",
			"Received an empty response body for the new connection of Azure management group "+apiReq.ManagementGroupId)
		return
	}

	resp.Diagnostics.Append(overlayCloudconnectV2AzureManagementGroupComputedFields(ctx, createResp.JSON201, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	addCloudconnectV2FollowUpWarnings(&resp.Diagnostics,
		failedCloudconnectV2FollowUps(createResp.JSON201.FollowUps, plan.FeatureIds))
}

// connectionExistsHint explains a create that err refuses because the tenant
// has a connection already. The tenant's connection of this DoiT customer is
// looked up by tenant id: it can be imported. When none is found, another DoiT
// customer holds the tenant (the API checks tenants across customers and does
// not name the other connection).
func (r *cloudconnectV2AzureManagementGroupResource) connectionExistsHint(ctx context.Context, tenantID, managementGroupID string, err error) string {
	problem, ok := problemFromError(err)
	if !ok || problem.Code != problemCodeConnectionExists {
		return ""
	}
	listResp, listErr := r.client.ListAzureCloudConnectManagementGroupsWithResponse(ctx,
		&modelsv2.ListAzureCloudConnectManagementGroupsParams{Filter: new("tenantId:" + strings.ToLower(tenantID))})
	if listErr != nil || listResp.JSON200 == nil {
		return "\n\nThe tenant has a connection already. If it belongs to your DoiT customer, import it by its id instead of creating a new one."
	}
	for _, item := range listResp.JSON200.Items {
		if !strings.EqualFold(item.TenantId, tenantID) || item.Id == nil {
			continue
		}
		if !strings.EqualFold(item.ManagementGroupId, managementGroupID) {
			return fmt.Sprintf("\n\nThe tenant is connected through management group %q already, and a tenant can have one connection. "+
				"Import that connection and change its management_group_id, or delete it first:\n\n"+
				"  terraform import <resource address> %s", item.ManagementGroupId, *item.Id)
		}
		return fmt.Sprintf("\n\nThe management group is connected already. Import the existing connection instead of creating a new one:\n\n"+
			"  terraform import <resource address> %s", *item.Id)
	}
	return "\n\nYour DoiT customer has no connection for this tenant, so another DoiT customer has connected it: " +
		"an Azure tenant can be connected to one DoiT customer only."
}

func (r *cloudconnectV2AzureManagementGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state cloudconnectV2AzureManagementGroupResourceModel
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
	if state.Id.IsNull() {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *cloudconnectV2AzureManagementGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan cloudconnectV2AzureManagementGroupResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state cloudconnectV2AzureManagementGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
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

	id := state.Id.ValueString()

	// feature_ids is the only attribute the PATCH can change. When it is
	// unchanged, the update changes only what the API does not store: the
	// case of the ids (requiresReplaceUnlessCaseOnly) or the timeouts. Nothing
	// is written; the volatile attributes, which the plan holds as unknown,
	// come from a read. A read whose etag differs from the stored one found a
	// connection that changed since the last refresh: saving the planned
	// feature_ids next to its etag would record a state the API never had, and
	// the next update would send that etag as If-Match and overwrite the
	// change unseen. Report it as a stale PATCH does.
	if plan.FeatureIds.Equal(state.FeatureIds) {
		apiResp, found, getDiags := r.get(ctx, id, "Error Updating Cloud Connect Azure Management Group")
		resp.Diagnostics.Append(getDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		if !found {
			resp.Diagnostics.AddError("Cloud Connect Azure Management Group Not Found",
				fmt.Sprintf("Azure management group connection %s no longer exists. Run terraform plan or apply again to create it.", id))
			return
		}
		if !types.StringPointerValue(apiResp.Etag).Equal(state.Etag) {
			resp.Diagnostics.AddError("Cloud Connect Azure Management Group Changed Outside Terraform",
				fmt.Sprintf("Azure management group connection %s changed since Terraform last read it, so the update was not applied. "+
					"Run terraform plan or apply again: the refresh shows the current values.", id))
			return
		}
		resp.Diagnostics.Append(overlayCloudconnectV2AzureManagementGroupComputedFields(ctx, apiResp, &plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}

	apiReq, diags := plan.toUpdateRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The plan's etag is unknown (ModifyPlan); If-Match takes the stored one.
	var updateResp *modelsv2.UpdateAzureCloudConnectManagementGroupResp
	err := retryOnProblemCodes(ctx, []string{problemCodeRegistrationGateFailed, problemCodeConnectionBusy}, func(idempotencyKey string) error {
		var err error
		updateResp, err = r.client.UpdateAzureCloudConnectManagementGroupWithApplicationMergePatchPlusJSONBodyWithResponse(ctx, id,
			&modelsv2.UpdateAzureCloudConnectManagementGroupParams{
				IfMatch:        state.Etag.ValueString(),
				IdempotencyKey: idempotencyKey,
			}, apiReq)
		return err
	})
	if err != nil {
		resp.Diagnostics.AddError("Error Updating Cloud Connect Azure Management Group",
			apiErrorDetail("Could not update Azure management group connection "+id, err))
		return
	}

	// A stale ETag means the connection changed since the last refresh. Do
	// not retry with the current one: that would overwrite the other change.
	if updateResp.StatusCode() == 412 {
		resp.Diagnostics.AddError("Cloud Connect Azure Management Group Changed Outside Terraform",
			fmt.Sprintf("Azure management group connection %s changed since Terraform last read it, so the update was not applied. "+
				"Run terraform plan or apply again: the refresh shows the current values.", id))
		return
	}
	if updateResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Cloud Connect Azure Management Group Not Found",
			fmt.Sprintf("Azure management group connection %s no longer exists. Run terraform plan or apply again to create it.", id))
		return
	}
	if updateResp.StatusCode() != 200 {
		resp.Diagnostics.AddError("Error Updating Cloud Connect Azure Management Group",
			fmt.Sprintf("Could not update Azure management group connection %s, status: %d, body: %s",
				id, updateResp.StatusCode(), string(updateResp.Body)))
		return
	}
	if updateResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Updating Cloud Connect Azure Management Group",
			"Received an empty response body for Azure management group connection "+id)
		return
	}

	resp.Diagnostics.Append(overlayCloudconnectV2AzureManagementGroupComputedFields(ctx, updateResp.JSON200, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	addCloudconnectV2FollowUpWarnings(&resp.Diagnostics,
		failedCloudconnectV2FollowUps(updateResp.JSON200.FollowUps, plan.FeatureIds, state.FeatureIds))
}

func (r *cloudconnectV2AzureManagementGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state cloudconnectV2AzureManagementGroupResourceModel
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
		current, found, diags := r.currentEtag(ctx, id)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() || !found {
			return
		}
		etag = current
	}

	// Deleting removes DoiT's connection. The role assignments in Azure stay.
	//
	// A follow-up step of an earlier write that is still running refuses the
	// delete with a retryable 409 onboarding.connection_busy, which does not
	// change the revision, so the same If-Match is retried with a new key.
	deleteWith := func(ifMatch string) (*modelsv2.DeleteAzureCloudConnectManagementGroupResp, error) {
		var deleteResp *modelsv2.DeleteAzureCloudConnectManagementGroupResp
		err := retryOnProblemCodes(ctx, []string{problemCodeConnectionBusy}, func(idempotencyKey string) error {
			var err error
			deleteResp, err = r.client.DeleteAzureCloudConnectManagementGroupWithResponse(ctx, id, &modelsv2.DeleteAzureCloudConnectManagementGroupParams{
				CleanupScope:   modelsv2.DeleteAzureCloudConnectManagementGroupParamsCleanupScopeDoitOnly,
				IfMatch:        ifMatch,
				IdempotencyKey: idempotencyKey,
			})
			return err
		})
		return deleteResp, err
	}
	deleteResp, err := deleteWith(etag)
	if err != nil {
		resp.Diagnostics.AddError("Error Deleting Cloud Connect Azure Management Group",
			apiErrorDetail("Could not delete Azure management group connection "+id, err))
		return
	}

	// A stale ETag (the connection changed since the last refresh): the
	// resource is being destroyed either way, so retry once with the current
	// one (deleteWith uses a new key: the request changed).
	if deleteResp.StatusCode() == 412 {
		current, found, diags := r.currentEtag(ctx, id)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() || !found {
			return
		}
		deleteResp, err = deleteWith(current)
		if err != nil {
			resp.Diagnostics.AddError("Error Deleting Cloud Connect Azure Management Group",
				apiErrorDetail("Could not delete Azure management group connection "+id, err))
			return
		}
	}

	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Error Deleting Cloud Connect Azure Management Group",
			fmt.Sprintf("Could not delete Azure management group connection %s, status: %d, body: %s",
				id, deleteResp.StatusCode(), string(deleteResp.Body)))
	}
}

// currentEtag fetches the connection's current ETag. found is false when the
// connection no longer exists.
func (r *cloudconnectV2AzureManagementGroupResource) currentEtag(ctx context.Context, id string) (etag string, found bool, diags diag.Diagnostics) {
	apiResp, found, diags := r.get(ctx, id, "Error Deleting Cloud Connect Azure Management Group")
	if diags.HasError() || !found {
		return "", false, diags
	}
	if apiResp.Etag == nil || *apiResp.Etag == "" {
		diags.AddError("Error Deleting Cloud Connect Azure Management Group",
			"Received no ETag for Azure management group connection "+id)
		return "", false, diags
	}
	return *apiResp.Etag, true, diags
}
