package provider

import (
	"context"
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_gcp_account"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
)

type billingV2GcpAccountResource struct {
	client *modelsv2.ClientWithResponses
}

// Ensure the implementation satisfies expected interfaces.
var (
	_ resource.Resource                = (*billingV2GcpAccountResource)(nil)
	_ resource.ResourceWithConfigure   = (*billingV2GcpAccountResource)(nil)
	_ resource.ResourceWithImportState = (*billingV2GcpAccountResource)(nil)
)

// NewBillingV2GcpAccountResource creates a new GCP billing account connection resource instance.
func NewBillingV2GcpAccountResource() resource.Resource {
	return &billingV2GcpAccountResource{}
}

func (r *billingV2GcpAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	r.client = clients.v2
}

func (r *billingV2GcpAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_gcp_account"
}

// ImportState imports a billing account connection by its billing account ID.
func (r *billingV2GcpAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *billingV2GcpAccountResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_billing_v2_gcp_account.BillingV2GcpAccountResourceSchema(ctx)

	if attr, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		attr.Description = "The ID of the connection, equal to `billing_account_id`."
		attr.MarkdownDescription = attr.Description
		s.Attributes["id"] = attr
	}

	// The API has no update: the billing account and the export are changed by
	// disconnecting and connecting again.
	for _, name := range []string{"billing_account_id", "export_project_id", "export_dataset_id"} {
		if attr, ok := s.Attributes[name].(schema.StringAttribute); ok {
			attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.RequiresReplace())
			s.Attributes[name] = attr
		}
	}
	// The spec's text describes the API's disconnect and connect; say what a
	// change does in Terraform.
	setAttributeDescriptions(s.Attributes, map[string]string{
		"billing_account_id": "Google Cloud billing account ID. Changing it replaces the resource.",
		"export_project_id":  "Google Cloud project holding the detailed usage cost export dataset. Changing it replaces the resource.",
		"export_dataset_id":  "BigQuery dataset the detailed usage cost export writes to. Changing it replaces the resource.",
	})

	if attr, ok := s.Attributes["status"].(schema.StringAttribute); ok {
		attr.Description = "Activation state: `pending` while DoiT activates the connection in the background, `active` once billing import is set up, `failed` (see `failure_reason`) when the activation or a disconnect did not finish. The provider does not wait for `active`; the next refresh reads the current state."
		attr.MarkdownDescription = attr.Description
		s.Attributes["status"] = attr
	}

	s.Description = "Connects a Google Cloud billing account to DoiT, so DoiT imports its billing data from the detailed usage cost export in BigQuery.\n\n" +
		"Before connecting, grant the DoiT service account from `doit_billing_v2_gcp_requirements` the roles it lists, and enable the detailed usage cost export (Google offers no API for that step). " +
		"While granted access propagates, the API refuses the connection; the provider retries until the create timeout ends.\n\n" +
		"Creating the resource records the connection as `pending` and returns; DoiT activates it in the background, which takes up to about 40 minutes. The provider does not wait for that. Read `status` and `failure_reason` to follow it.\n\n" +
		"~> **Note:** Create adopts an existing `pending` or `active` connection of the same billing account and export, including one made in the DoiT console. A later `terraform destroy` then disconnects that billing account, even though Terraform did not create the connection. Two configurations must not manage the same billing account.\n\n" +
		"~> **Note:** The connection cannot be disconnected while it is still activating. Destroying or replacing it in that time fails; retry when `status` is `active` or `failed`. Disconnecting leaves the IAM grants and the export dataset in place.\n\n" +
		"Terraform does not connect a `failed` connection again on its own: while the configuration is unchanged it plans no change for it, and every plan and apply warns about it. " +
		"After fixing the cause in `failure_reason`, connect it again with `terraform apply -replace=<address>`. " +
		"A failed connection whose export DoiT no longer knows reads without `export_project_id` and `export_dataset_id`, so the configured export plans the replacement itself."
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

func (r *billingV2GcpAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan billingV2GcpAccountResourceModel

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

	apiReq := plan.toCreateRequest()

	// A module grants DoiT's service account access seconds before it connects,
	// so the two errors for access that has not propagated yet are retried.
	var createResp *modelsv2.CreateGcpBillingAccountResp
	err := retryOnProblemCodes(ctx, []string{problemCodeBillingAccountAccessMissing, problemCodeBillingExportNotReady}, func(idempotencyKey string) error {
		var callErr error
		createResp, callErr = r.client.CreateGcpBillingAccountWithResponse(ctx,
			&modelsv2.CreateGcpBillingAccountParams{IdempotencyKey: idempotencyKey}, apiReq)
		return callErr
	})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating GCP Billing Account",
			apiErrorDetail("Could not connect GCP billing account "+apiReq.BillingAccountId, err),
		)
		return
	}

	if createResp.StatusCode() != 201 {
		resp.Diagnostics.AddError(
			"Error Creating GCP Billing Account",
			fmt.Sprintf("Could not connect GCP billing account, status: %d, body: %s", createResp.StatusCode(), string(createResp.Body)),
		)
		return
	}

	if createResp.JSON201 == nil {
		resp.Diagnostics.AddError(
			"Error Creating GCP Billing Account",
			"Received empty response body for connected GCP billing account",
		)
		return
	}

	// Plan-first state pattern: overlay Computed-only fields from the API response.
	overlayBillingV2GcpAccountComputedFields(createResp.JSON201, &plan)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *billingV2GcpAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state billingV2GcpAccountResourceModel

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

	// An unchanged configuration plans no change for a failed connection, so
	// the plan would not show it.
	if state.Status.ValueString() == string(modelsv2.GcpBillingAccountStatusFailed) {
		resp.Diagnostics.AddWarning(
			"GCP Billing Account Connection Failed",
			fmt.Sprintf("The connection of Google Cloud billing account %s failed: %s\n\nAfter fixing the cause, connect it again with terraform apply -replace=<address>.",
				state.Id.ValueString(), state.FailureReason.ValueString()),
		)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update only runs when timeouts change: every other configurable attribute
// requires replacement. It sends nothing and refreshes the connection.
func (r *billingV2GcpAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan billingV2GcpAccountResourceModel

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

	var state billingV2GcpAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, found, diags := r.getAccount(ctx, state.Id.ValueString(), "Error Updating GCP Billing Account")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.Diagnostics.AddError("GCP Billing Account Not Found",
			fmt.Sprintf("The connection of Google Cloud billing account %s no longer exists. Run terraform plan or apply again to create it.", state.Id.ValueString()))
		return
	}

	// Plan-first state pattern: overlay Computed-only fields from the API response.
	overlayBillingV2GcpAccountComputedFields(apiResp, &plan)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *billingV2GcpAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state billingV2GcpAccountResourceModel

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

	// Another connect or disconnect of the same billing account is retried,
	// whatever "retryable" says: the spec's error rules force false for a 409.
	var deleteResp *modelsv2.DeleteGcpBillingAccountResp
	err := retryOnProblemCodesRegardlessOfFlag(ctx, []string{problemCodeBillingAccountBusy}, func(idempotencyKey string) error {
		var callErr error
		deleteResp, callErr = r.client.DeleteGcpBillingAccountWithResponse(ctx, state.Id.ValueString(),
			&modelsv2.DeleteGcpBillingAccountParams{IdempotencyKey: idempotencyKey})
		return callErr
	})
	if err != nil {
		detail := apiErrorDetail("Could not disconnect GCP billing account "+state.Id.ValueString(), err)
		if problem, ok := problemFromError(err); ok && problem.Code == problemCodeBillingConnectionActivating {
			detail += "\n\nThe connection is still activating, which takes up to about 40 minutes after it was connected, and cannot be disconnected until then. Retry when the connection is active or failed."
		}
		resp.Diagnostics.AddError("Error Deleting GCP Billing Account", detail)
		return
	}

	// Treat 404 as success: the connection is already gone.
	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		resp.Diagnostics.AddError(
			"Error Deleting GCP Billing Account",
			fmt.Sprintf("Could not disconnect GCP billing account, status: %d, body: %s", deleteResp.StatusCode(), string(deleteResp.Body)),
		)
	}
}
