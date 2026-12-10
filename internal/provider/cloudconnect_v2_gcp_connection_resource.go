package provider

import (
	"context"
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_gcp_connection"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type cloudconnectV2GcpConnectionResource struct {
	client *modelsv2.ClientWithResponses
}

// Ensure the implementation satisfies expected interfaces.
var (
	_ resource.Resource                = (*cloudconnectV2GcpConnectionResource)(nil)
	_ resource.ResourceWithConfigure   = (*cloudconnectV2GcpConnectionResource)(nil)
	_ resource.ResourceWithImportState = (*cloudconnectV2GcpConnectionResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*cloudconnectV2GcpConnectionResource)(nil)
)

// NewCloudconnectV2GcpConnectionResource creates a new GCP Cloud Connect connection resource instance.
func NewCloudconnectV2GcpConnectionResource() resource.Resource {
	return &cloudconnectV2GcpConnectionResource{}
}

func (r *cloudconnectV2GcpConnectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	r.client = clients.v2
}

func (r *cloudconnectV2GcpConnectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_gcp_connection"
}

// ImportState imports a connection by its ID.
func (r *cloudconnectV2GcpConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *cloudconnectV2GcpConnectionResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_cloudconnect_v2_gcp_connection.CloudconnectV2GcpConnectionResourceSchema(ctx)

	// Stable Computed-only attributes.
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
	if attr, ok := s.Attributes["registration"].(schema.SingleNestedAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, objectplanmodifier.UseStateForUnknown())
		s.Attributes["registration"] = attr
	}

	// The scope and the service account cannot change after creation.
	if attr, ok := s.Attributes["scope_kind"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.RequiresReplace())
		s.Attributes["scope_kind"] = attr
	}
	if attr, ok := s.Attributes["service_account"].(schema.SingleNestedAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, objectplanmodifier.RequiresReplace())
		s.Attributes["service_account"] = attr
	}
	// The scope IDs and role_id are Optional+Computed: omitted, they read back
	// as the API's value (null for an ID the scope does not use, the default
	// role), so only a configured value can require replacement.
	for _, name := range []string{"organization_id", "project_id", "dataset_id", "role_id"} {
		if attr, ok := s.Attributes[name].(schema.StringAttribute); ok {
			attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.RequiresReplaceIfConfigured())
			s.Attributes[name] = attr
		}
	}

	// Omitting feature_inputs resets the stored inputs to the API defaults.
	if attr, ok := s.Attributes["feature_inputs"].(schema.SingleNestedAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, planGcpFeatureInputsDefaultsWhenConfigNull())
		attr.Validators = append(attr.Validators, objectvalidator.AlsoRequires(path.MatchRelative().AtName("bigquery_finops")))
		if finops, ok := attr.Attributes["bigquery_finops"].(schema.SingleNestedAttribute); ok {
			finops.Description = "Inputs of the `bigquery-finops` feature. Requires `bigquery-finops` in `feature_ids`, which only the `gcp_organization` scope offers."
			finops.MarkdownDescription = finops.Description
			attr.Attributes["bigquery_finops"] = finops
		}
		attr.Description = "Inputs of features that need them. Omit it to use the defaults (`US` for the `bigquery-finops` location); removing it resets the stored inputs to the defaults. " +
			"A connection registered before DoiT recorded the location reads back without inputs, also after an import. Leave `feature_inputs` out for it unless the location is known: setting it stores that location and runs the log-sink step again."
		attr.MarkdownDescription = attr.Description
		s.Attributes["feature_inputs"] = attr
	}

	acknowledgeNotClearable(s,
		"organization_id",                // immutable; null unless the scope uses it
		"project_id",                     // immutable; null unless the scope uses it
		"dataset_id",                     // immutable; null unless the scope uses it
		"role_id",                        // immutable; the API defaults it
		"feature_inputs.bigquery_finops", // required by its validator while feature_inputs is set
		"feature_inputs.bigquery_finops.location", // defaults to US
	)

	setAttributeDescriptions(s.Attributes, map[string]string{
		"id":                "The ID of the connection.",
		"etag":              "Current ETag of the connection. The provider sends it with updates and deletes to detect changes made outside Terraform.",
		"revision":          "Configuration revision of the connection.",
		"registered_via":    "How the connection was registered: `api`, `console` or `cloudformation_callback`.",
		"client_user_agent": "User-Agent of the client that last changed the connection.",
		"binding_id":        "Key that relates `follow_ups` entries to this connection.",
		"scope_kind":        "Google Cloud resource the connection grants access to: `gcp_organization`, `gcp_project` or `gcp_dataset`. Changing it replaces the connection.",
		"organization_id":   "Numeric Google Cloud organization ID. Required when `scope_kind` is `gcp_organization`. Changing it replaces the connection.",
		"project_id":        "Google Cloud project ID. Required when `scope_kind` is `gcp_project` or `gcp_dataset`. Changing it replaces the connection.",
		"dataset_id":        "BigQuery dataset ID. Required when `scope_kind` is `gcp_dataset`. Changing it replaces the connection.",
		"role_id":           "ID of the custom IAM role created for the connection. Defaults to `doit_cmp_role` for an organization or project and to a dataset role for a dataset. Changing it replaces the connection.",
		"service_account":   "The customer's Google Cloud service account that DoiT impersonates. One service account can hold only one connection. Changing it replaces the connection.",
		"catalog_version":   "Version of the Cloud Connect feature catalog that the API recorded when the connection was last created or changed. Unset for connections not changed since before the v2 API.",
	})
	if attr, ok := s.Attributes["health"].(schema.SingleNestedAttribute); ok {
		if features, ok := attr.Attributes["features"].(schema.ListNestedAttribute); ok {
			setAttributeDescriptions(features.NestedObject.Attributes, map[string]string{
				"status": "Last known health of the feature.",
			})
			attr.Attributes["features"] = features
		}
		setAttributeDescriptions(attr.Attributes, map[string]string{
			"features": "Last known health of each enabled feature.",
			"status":   "Last known overall health of the connection.",
		})
		attr.Description = "Last health check DoiT recorded for the connection, or null when there is none yet. DoiT updates it in the background, so it can change between refreshes."
		attr.MarkdownDescription = attr.Description
		s.Attributes["health"] = attr
	}
	if attr, ok := s.Attributes["feature_ids"].(schema.SetAttribute); ok {
		attr.Description = "Cloud Connect features to enable. Valid IDs depend on the customer and the scope; `doit_cloudconnect_v2_gcp_requirements` lists them."
		attr.MarkdownDescription = attr.Description
		s.Attributes["feature_ids"] = attr
	}

	s.Description = "Registers a Google Cloud organization, project or BigQuery dataset with DoiT Cloud Connect, so DoiT can read it through a customer service account it impersonates.\n\n" +
		"Use `doit_cloudconnect_v2_gcp_requirements` to find the service account placement, the IAM permissions and the feature IDs for the scope. " +
		"The API refuses the registration until IAM changes have propagated, which Google documents as typically 2 minutes and sometimes 7 or more. " +
		"The provider retries until the create timeout ends; when access is granted in the same apply, raise `timeouts.create` or wait first, for example with `time_sleep`.\n\n" +
		"~> **Note:** One Google Cloud service account can hold only one connection. A second connection with the same service account fails with `409 onboarding.connection_exists`. A connection that already exists is imported by its ID, `google-cloud-<service account unique ID>`.\n\n" +
		"Destroying the resource removes DoiT's record only. The service account, its IAM bindings and what DoiT created in Google Cloud for a feature (such as the BigQuery FinOps log sink and dataset) stay in place."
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

// ModifyPlan checks the BigQuery FinOps inputs against the planned features of
// a plan that writes, and marks the attributes the API changes on every write
// unknown on updates, including one that only clears feature_inputs.
func (r *cloudconnectV2GcpConnectionResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	validateCloudconnectV2GcpBigQueryFinOpsPlan(ctx, req, resp)
	if resp.Diagnostics.HasError() {
		return
	}
	planVolatileAttributesUnknownOnUpdate(ctx, req, resp,
		path.Root("etag"),
		path.Root("revision"),
		path.Root("client_user_agent"),
		path.Root("catalog_version"),
		path.Root("follow_ups"),
		path.Root("baseline_checks"),
		path.Root("feature_verification"),
		path.Root("health"),
	)
}

func (r *cloudconnectV2GcpConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan cloudconnectV2GcpConnectionResourceModel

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

	// IAM access granted in the same apply can take a while to propagate; the
	// API refuses the registration with a retryable gate failure until it has.
	var createResp *modelsv2.CreateGcpCloudConnectConnectionResp
	err := retryOnProblemCodes(ctx, cloudconnectV2GcpRetriedCodes, func(idempotencyKey string) error {
		var callErr error
		createResp, callErr = r.client.CreateGcpCloudConnectConnectionWithResponse(ctx,
			&modelsv2.CreateGcpCloudConnectConnectionParams{IdempotencyKey: idempotencyKey}, apiReq)
		return callErr
	})
	if err != nil {
		detail := apiErrorDetail("Could not register GCP Cloud Connect connection", err)
		if problem, ok := problemFromError(err); ok && problem.Code == problemCodeConnectionExists {
			detail += fmt.Sprintf("\n\nThe service account is connected already, and one service account holds one connection. "+
				"If the existing connection is for this same scope, import it instead of creating a new one:\n\n"+
				"  terraform import <resource address> google-cloud-%s\n\n"+
				"For another scope, use a different service account. If the import reports that the connection does not exist, "+
				"the service account is connected in another DoiT account, or was connected before it was recreated with a new unique ID.",
				plan.ServiceAccount.UniqueId.ValueString())
		}
		resp.Diagnostics.AddError("Error Creating GCP Cloud Connect Connection", detail)
		return
	}

	if createResp.StatusCode() != 201 {
		resp.Diagnostics.AddError(
			"Error Creating GCP Cloud Connect Connection",
			fmt.Sprintf("Could not register GCP Cloud Connect connection, status: %d, body: %s", createResp.StatusCode(), string(createResp.Body)),
		)
		return
	}

	if createResp.JSON201 == nil {
		resp.Diagnostics.AddError(
			"Error Creating GCP Cloud Connect Connection",
			"Received empty response body for registered GCP Cloud Connect connection",
		)
		return
	}

	// Plan-first state pattern: overlay Computed-only and resolved fields from the API response.
	resp.Diagnostics.Append(overlayCloudconnectV2GcpConnectionComputedFields(ctx, createResp.JSON201, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	addCloudconnectV2FollowUpWarnings(&resp.Diagnostics,
		failedCloudconnectV2FollowUps(createResp.JSON201.FollowUps, plan.FeatureIds))
}

func (r *cloudconnectV2GcpConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state cloudconnectV2GcpConnectionResourceModel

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

	// Disconnected outside Terraform
	if state.Id.IsNull() {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *cloudconnectV2GcpConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan cloudconnectV2GcpConnectionResourceModel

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
	var state cloudconnectV2GcpConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.Id.ValueString()

	// feature_ids and feature_inputs are all the PATCH can change. When both
	// are unchanged (a timeouts-only update), nothing is written: a write
	// makes the API run a failed follow-up step again. The volatile
	// attributes, which the plan holds as unknown, come from a read. A read
	// whose etag differs from the stored one found a connection that changed
	// since the last refresh; it is reported as a stale PATCH is.
	if plan.FeatureIds.Equal(state.FeatureIds) && (plan.FeatureInputs.IsUnknown() || plan.FeatureInputs.Equal(state.FeatureInputs)) {
		apiResp, found, getDiags := r.get(ctx, id, "Error Updating GCP Cloud Connect Connection")
		resp.Diagnostics.Append(getDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		if !found {
			resp.Diagnostics.AddError("GCP Cloud Connect Connection Not Found",
				fmt.Sprintf("GCP Cloud Connect connection %s no longer exists. Run terraform plan or apply again to create it.", id))
			return
		}
		if !types.StringPointerValue(apiResp.Etag).Equal(state.Etag) {
			resp.Diagnostics.AddError("GCP Cloud Connect Connection Changed Outside Terraform",
				fmt.Sprintf("GCP Cloud Connect connection %s changed since Terraform last read it, so the update was not applied. "+
					"Run terraform plan or apply again: the refresh shows the current values.", id))
			return
		}
		resp.Diagnostics.Append(overlayCloudconnectV2GcpConnectionComputedFields(ctx, apiResp, &plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}

	apiReq, diags := plan.toUpdateRequest(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var updateResp *modelsv2.UpdateGcpCloudConnectConnectionResp
	err := retryOnProblemCodes(ctx, cloudconnectV2GcpRetriedCodes, func(idempotencyKey string) error {
		var callErr error
		updateResp, callErr = r.client.UpdateGcpCloudConnectConnectionWithApplicationMergePatchPlusJSONBodyWithResponse(ctx, id,
			&modelsv2.UpdateGcpCloudConnectConnectionParams{
				IfMatch:        state.Etag.ValueString(),
				IdempotencyKey: idempotencyKey,
			}, apiReq)
		return callErr
	})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating GCP Cloud Connect Connection",
			apiErrorDetail("Could not update GCP Cloud Connect connection "+id, err),
		)
		return
	}

	// A stale ETag means the connection changed since the last refresh. It is
	// not retried with the current one: that would overwrite the other change.
	if updateResp.StatusCode() == 412 {
		resp.Diagnostics.AddError(
			"GCP Cloud Connect Connection Changed Outside Terraform",
			fmt.Sprintf("GCP Cloud Connect connection %s changed since Terraform last read it, so the update was not applied. "+
				"Run terraform plan or apply again: the refresh shows the current values.", id),
		)
		return
	}

	if updateResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("GCP Cloud Connect Connection Not Found",
			fmt.Sprintf("GCP Cloud Connect connection %s no longer exists. Run terraform plan or apply again to create it.", id))
		return
	}

	if updateResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error Updating GCP Cloud Connect Connection",
			fmt.Sprintf("Could not update GCP Cloud Connect connection, status: %d, body: %s", updateResp.StatusCode(), string(updateResp.Body)),
		)
		return
	}

	if updateResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Updating GCP Cloud Connect Connection",
			"Received empty response body for updated GCP Cloud Connect connection",
		)
		return
	}

	// Plan-first state pattern: overlay Computed-only and resolved fields from the API response.
	resp.Diagnostics.Append(overlayCloudconnectV2GcpConnectionComputedFields(ctx, updateResp.JSON200, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	addCloudconnectV2FollowUpWarnings(&resp.Diagnostics,
		failedCloudconnectV2FollowUps(updateResp.JSON200.FollowUps, plan.FeatureIds, state.FeatureIds))
}

func (r *cloudconnectV2GcpConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state cloudconnectV2GcpConnectionResourceModel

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
		// A connection that is already gone is treated as deleted.
		current, found, diags := r.currentEtag(ctx, id)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() || !found {
			return
		}
		etag = current
	}

	deleteResp, err := r.disconnect(ctx, id, etag)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting GCP Cloud Connect Connection",
			apiErrorDetail("Could not disconnect GCP Cloud Connect connection "+id, err),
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
		deleteResp, err = r.disconnect(ctx, id, current)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Deleting GCP Cloud Connect Connection",
				apiErrorDetail("Could not disconnect GCP Cloud Connect connection "+id, err),
			)
			return
		}
	}

	// Treat 404 as success: the connection is already gone.
	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		resp.Diagnostics.AddError(
			"Error Deleting GCP Cloud Connect Connection",
			fmt.Sprintf("Could not disconnect GCP Cloud Connect connection, status: %d, body: %s", deleteResp.StatusCode(), string(deleteResp.Body)),
		)
	}
}

// disconnect removes DoiT's record of the connection. A refusal because another
// request is changing the connection is retried.
func (r *cloudconnectV2GcpConnectionResource) disconnect(ctx context.Context, id, etag string) (*modelsv2.DeleteGcpCloudConnectConnectionResp, error) {
	var deleteResp *modelsv2.DeleteGcpCloudConnectConnectionResp
	err := retryOnProblemCodes(ctx, []string{problemCodeConnectionBusy}, func(idempotencyKey string) error {
		var callErr error
		deleteResp, callErr = r.client.DeleteGcpCloudConnectConnectionWithResponse(ctx, id, &modelsv2.DeleteGcpCloudConnectConnectionParams{
			CleanupScope:   modelsv2.DeleteGcpCloudConnectConnectionParamsCleanupScopeDoitOnly,
			IfMatch:        etag,
			IdempotencyKey: idempotencyKey,
		})
		return callErr
	})
	return deleteResp, err
}

// currentEtag fetches the connection's current ETag. found is false when the
// connection no longer exists.
func (r *cloudconnectV2GcpConnectionResource) currentEtag(ctx context.Context, id string) (etag string, found bool, diags diag.Diagnostics) {
	apiResp, found, diags := r.get(ctx, id, "Error Deleting GCP Cloud Connect Connection")
	if diags.HasError() || !found {
		return "", false, diags
	}
	if apiResp.Etag == nil || *apiResp.Etag == "" {
		diags.AddError("Error Deleting GCP Cloud Connect Connection",
			"Received no ETag for GCP Cloud Connect connection "+id)
		return "", false, diags
	}
	return *apiResp.Etag, true, diags
}
