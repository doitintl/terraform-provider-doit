package provider

import (
	"context"
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_azure_subscription"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type (
	billingV2AzureSubscriptionResource struct {
		client *modelsv2.ClientWithResponses
	}
	billingV2AzureSubscriptionResourceModel struct {
		resource_billing_v2_azure_subscription.BillingV2AzureSubscriptionModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

var (
	_ resource.Resource                = (*billingV2AzureSubscriptionResource)(nil)
	_ resource.ResourceWithConfigure   = (*billingV2AzureSubscriptionResource)(nil)
	_ resource.ResourceWithImportState = (*billingV2AzureSubscriptionResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*billingV2AzureSubscriptionResource)(nil)
)

// NewBillingV2AzureSubscriptionResource creates the Azure billing subscription
// resource.
func NewBillingV2AzureSubscriptionResource() resource.Resource {
	return &billingV2AzureSubscriptionResource{}
}

func (r *billingV2AzureSubscriptionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	r.client = clients.v2
}

func (r *billingV2AzureSubscriptionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_azure_subscription"
}

// ImportState imports by the Azure subscription ID, which is the resource's
// id. The API matches it without case; Read stores it in lower case.
func (r *billingV2AzureSubscriptionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *billingV2AzureSubscriptionResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_billing_v2_azure_subscription.BillingV2AzureSubscriptionResourceSchema(ctx)

	s.Description = "Connects the Cost Management exports of a Microsoft Azure subscription to DoiT billing (onboarding API v2). " +
		"DoiT checks its Azure Lighthouse access and the export manifests in the storage container, then ingests the exports. " +
		"Destroying the resource disconnects DoiT; the delegation, the storage account, the exports and the billing history in DoiT stay."
	s.MarkdownDescription = "Connects the Cost Management exports of a Microsoft Azure subscription to DoiT billing (onboarding API v2). " +
		"DoiT checks its Azure Lighthouse access to the storage account and the export manifests in the container, then ingests the exports " +
		"with its daily billing import.\n\n" +
		"Create the prerequisites first, with the values of the `doit_billing_v2_azure_requirements` data source: the Lighthouse delegation, " +
		"the storage account with the required tags, the container, and a daily `ActualCost` export (optionally a `FocusCost` export for " +
		"amortized costs) that has **run at least once**. DoiT finds the exports by the manifests a run writes, and a new export runs on its " +
		"schedule, so a create right after creating the export fails until it has run (run it once with *Run now* in the Azure portal).\n\n" +
		"Changing `storage_account`, `resource_group`, `container` or `directory_prefix` moves the connection in place, and DoiT discovers " +
		"the exports again. Changing `subscription_id` replaces the resource. If the subscription is connected already with the same storage " +
		"location, for example in the DoiT console, the create takes the connection over.\n\n" +
		"-> Azure can take several minutes to make a new delegation, tag, container or role assignment visible to DoiT. The provider retries " +
		"those refusals until the create or update timeout ends.\n\n" +
		"~> `resource_group`, `container` and `directory_prefix` have defaults. When importing a connection whose values differ from them, " +
		"set those values in the configuration: an omitted one plans its default, and the next apply moves the connection there.\n\n" +
		"Destroying this resource disconnects DoiT, which stops the billing import. The Lighthouse delegation, the storage account, " +
		"the exports and the billing data DoiT has imported stay."

	// Create-only in the API. The API stores the subscription id in lower
	// case, so a change in case only names the same subscription and updates
	// in place (Update writes nothing to the API then).
	if attr, ok := s.Attributes["subscription_id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, requiresReplaceUnlessCaseOnly())
		s.Attributes["subscription_id"] = attr
	}

	// Stable after create.
	if attr, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["id"] = attr
	}
	if attr, ok := s.Attributes["create_time"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["create_time"] = attr
	}

	// etag, directory, focus_directory and amortized_cost_enabled change when
	// DoiT discovers the exports again (create, PATCH), is_billing_ingested
	// in the background: no UseStateForUnknown, and ModifyPlan marks them
	// unknown on every update.

	// Where the spec's text describes the API, say what the attribute does in
	// Terraform.
	setAttributeDescriptions(s.Attributes, map[string]string{
		"id": "The Azure subscription ID in lower case, the import ID.",
		"subscription_id": "ID (a UUID) of the Azure subscription whose Cost Management exports DoiT ingests. " +
			"The API stores it in lower case; the spelling in the configuration is kept. " +
			"Changing it to another subscription replaces the resource; a change in case only updates it in place without a request.",
		"storage_account": "Name of the Azure storage account that receives the exports. Changing it moves the connection in place.",
		"resource_group": "Resource group of the storage account. `doit-billing-data-export` when omitted. " +
			"Azure compares resource group names without case, and so does DoiT: a change in case only is not sent. " +
			"Changing it moves the connection in place.",
		"container": "Blob container that receives the exports. `exportcontainer` when omitted. Changing it moves the connection in place.",
		"directory_prefix": "Folder in the container under which DoiT looks for the export manifests, without a leading or trailing `/`. " +
			"`exportfiles` when omitted. Changing it moves the connection in place.",
		"directory": "Folder of the `ActualCost` export that DoiT ingests (`<directory_prefix>/<export name>`), as discovered by the last create or update.",
		"focus_directory": "Folder of the `FocusCost` export that DoiT ingests for amortized costs, as discovered by the last create or update; " +
			"unset when there is none. Moving the connection to a location without a `FocusCost` export unsets it.",
		"amortized_cost_enabled": "Whether DoiT ingests amortized costs, that is whether `focus_directory` is set.",
		"is_billing_ingested": "Whether DoiT's daily billing import has read the exports from the current location. `false` after the create " +
			"and after a move of the storage account, resource group or container, and `true` after the next import (usually within 24 hours). " +
			"Terraform does not wait for it; a `postcondition` on a later read can.",
		"etag": "Current ETag of the connection. The provider sends it with updates and deletes to detect changes made outside Terraform. " +
			"The billing import does not change it.",
		"create_time": "When the connection was created. Unset for connections made before the API recorded it.",
	})

	s.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{
		Create: true,
		Read:   true,
		Update: true,
		Delete: true,
	})

	resp.Schema = s
}

// ModifyPlan marks the volatile computed attributes unknown on every update.
func (r *billingV2AzureSubscriptionResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	planVolatileAttributesUnknownOnUpdate(ctx, req, resp,
		path.Root("etag"),
		path.Root("directory"),
		path.Root("focus_directory"),
		path.Root("amortized_cost_enabled"),
		path.Root("is_billing_ingested"),
	)
}

func (r *billingV2AzureSubscriptionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan billingV2AzureSubscriptionResourceModel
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

	apiReq := plan.toCreateRequest()

	// Every attempt gets a new Idempotency-Key: the API replays a refused
	// create for the same key.
	var createResp *modelsv2.CreateAzureBillingSubscriptionResp
	err := retryOnProblemCodes(ctx, billingV2AzurePropagationCodes, func(idempotencyKey string) error {
		var err error
		createResp, err = r.client.CreateAzureBillingSubscriptionWithResponse(ctx,
			&modelsv2.CreateAzureBillingSubscriptionParams{IdempotencyKey: idempotencyKey}, apiReq)
		return err
	})
	if err != nil {
		resp.Diagnostics.AddError("Error Creating Azure Billing Subscription",
			apiErrorDetail("Could not connect the billing exports of Azure subscription "+apiReq.SubscriptionId, err)+
				billingV2AzureCreateHint(err, apiReq.SubscriptionId))
		return
	}

	if createResp.StatusCode() != 201 {
		resp.Diagnostics.AddError("Error Creating Azure Billing Subscription",
			fmt.Sprintf("Could not connect the billing exports of Azure subscription %s, status: %d, body: %s",
				apiReq.SubscriptionId, createResp.StatusCode(), string(createResp.Body)))
		return
	}
	if createResp.JSON201 == nil {
		resp.Diagnostics.AddError("Error Creating Azure Billing Subscription",
			"Received an empty response body for Azure subscription "+apiReq.SubscriptionId)
		return
	}

	overlayBillingV2AzureSubscriptionComputedFields(createResp.JSON201, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *billingV2AzureSubscriptionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state billingV2AzureSubscriptionResourceModel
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

func (r *billingV2AzureSubscriptionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan billingV2AzureSubscriptionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state billingV2AzureSubscriptionResourceModel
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

	apiReq, changed := plan.toUpdateRequest(&state)
	if !changed {
		// The update changes only what the API does not store: the case of
		// the subscription id or resource group, or the timeouts. Nothing is
		// written; the volatile attributes, which the plan holds as unknown,
		// come from a read. A read whose etag differs from the stored one
		// found a connection that changed since the last refresh: saving the
		// planned values next to its etag would record a state the API never
		// had. Report it as a stale PATCH does.
		apiResp, found, getDiags := r.getSubscription(ctx, id, "Error Updating Azure Billing Subscription")
		resp.Diagnostics.Append(getDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		if !found {
			resp.Diagnostics.AddError("Azure Billing Subscription Not Found", billingV2AzureNotFoundDetail(id))
			return
		}
		if !types.StringPointerValue(apiResp.Etag).Equal(state.Etag) {
			resp.Diagnostics.AddError("Azure Billing Subscription Changed Outside Terraform", billingV2AzureChangedDetail(id))
			return
		}
		overlayBillingV2AzureSubscriptionComputedFields(apiResp, &plan)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}

	// The plan's etag is unknown (ModifyPlan); If-Match takes the stored one.
	// A refusal leaves the connection unchanged, so the retries keep it.
	var patchResp *modelsv2.PatchAzureBillingSubscriptionResp
	err := retryOnProblemCodes(ctx, billingV2AzurePropagationCodes, func(idempotencyKey string) error {
		var err error
		patchResp, err = r.client.PatchAzureBillingSubscriptionWithApplicationMergePatchPlusJSONBodyWithResponse(ctx, id,
			&modelsv2.PatchAzureBillingSubscriptionParams{
				IfMatch:        state.Etag.ValueString(),
				IdempotencyKey: idempotencyKey,
			}, apiReq)
		return err
	})
	if err != nil {
		resp.Diagnostics.AddError("Error Updating Azure Billing Subscription",
			apiErrorDetail("Could not update the Azure billing connection of subscription "+id, err)+billingV2AzureDiscoveryHint(err, id))
		return
	}

	// A stale ETag means the connection changed since the last refresh. Do
	// not retry with the current one: that would overwrite the other change.
	if patchResp.StatusCode() == 412 {
		resp.Diagnostics.AddError("Azure Billing Subscription Changed Outside Terraform", billingV2AzureChangedDetail(id))
		return
	}
	if patchResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Azure Billing Subscription Not Found", billingV2AzureNotFoundDetail(id))
		return
	}
	if patchResp.StatusCode() != 200 {
		resp.Diagnostics.AddError("Error Updating Azure Billing Subscription",
			fmt.Sprintf("Could not update the Azure billing connection of subscription %s, status: %d, body: %s",
				id, patchResp.StatusCode(), string(patchResp.Body)))
		return
	}
	if patchResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Updating Azure Billing Subscription",
			"Received an empty response body for the Azure billing connection of subscription "+id)
		return
	}

	overlayBillingV2AzureSubscriptionComputedFields(patchResp.JSON200, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func billingV2AzureNotFoundDetail(id string) string {
	return fmt.Sprintf("The Azure billing connection of subscription %s no longer exists. Run terraform plan or apply again to create it.", id)
}

func billingV2AzureChangedDetail(id string) string {
	return fmt.Sprintf("The Azure billing connection of subscription %s changed since Terraform last read it, so the update was not applied. "+
		"Run terraform plan or apply again: the refresh shows the current values.", id)
}

func (r *billingV2AzureSubscriptionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state billingV2AzureSubscriptionResourceModel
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

	// Deleting removes DoiT's connection only. Each request gets a new
	// Idempotency-Key.
	deleteWith := func(ifMatch string) (*modelsv2.DeleteAzureBillingSubscriptionResp, error) {
		return r.client.DeleteAzureBillingSubscriptionWithResponse(ctx, id, &modelsv2.DeleteAzureBillingSubscriptionParams{
			IfMatch:        ifMatch,
			IdempotencyKey: newIdempotencyKey(),
		})
	}
	deleteResp, err := deleteWith(etag)
	if err != nil {
		resp.Diagnostics.AddError("Error Deleting Azure Billing Subscription",
			apiErrorDetail("Could not disconnect the Azure billing connection of subscription "+id, err))
		return
	}

	// A stale ETag (the connection changed since the last refresh): the
	// resource is being destroyed either way, so retry once with the current
	// one.
	if deleteResp.StatusCode() == 412 {
		current, found, diags := r.currentEtag(ctx, id)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() || !found {
			return
		}
		deleteResp, err = deleteWith(current)
		if err != nil {
			resp.Diagnostics.AddError("Error Deleting Azure Billing Subscription",
				apiErrorDetail("Could not disconnect the Azure billing connection of subscription "+id, err))
			return
		}
	}

	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Error Deleting Azure Billing Subscription",
			fmt.Sprintf("Could not disconnect the Azure billing connection of subscription %s, status: %d, body: %s",
				id, deleteResp.StatusCode(), string(deleteResp.Body)))
	}
}

// currentEtag fetches the connection's current ETag. found is false when the
// connection no longer exists.
func (r *billingV2AzureSubscriptionResource) currentEtag(ctx context.Context, id string) (etag string, found bool, diags diag.Diagnostics) {
	apiResp, found, diags := r.getSubscription(ctx, id, "Error Deleting Azure Billing Subscription")
	if diags.HasError() || !found {
		return "", false, diags
	}
	if apiResp.Etag == nil || *apiResp.Etag == "" {
		diags.AddError("Error Deleting Azure Billing Subscription",
			"Received no ETag for the Azure billing connection of subscription "+id)
		return "", false, diags
	}
	return *apiResp.Etag, true, diags
}
