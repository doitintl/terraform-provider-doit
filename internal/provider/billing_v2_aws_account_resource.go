package provider

import (
	"context"
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_billing_v2_aws_account"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type (
	billingV2AwsAccountResource struct {
		client *modelsv2.ClientWithResponses
	}
	billingV2AwsAccountResourceModel struct {
		resource_billing_v2_aws_account.BillingV2AwsAccountModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

var (
	_ resource.Resource                = (*billingV2AwsAccountResource)(nil)
	_ resource.ResourceWithConfigure   = (*billingV2AwsAccountResource)(nil)
	_ resource.ResourceWithImportState = (*billingV2AwsAccountResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*billingV2AwsAccountResource)(nil)
)

// NewBillingV2AwsAccountResource creates the AWS billing account resource.
func NewBillingV2AwsAccountResource() resource.Resource {
	return &billingV2AwsAccountResource{}
}

func (r *billingV2AwsAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	r.client = clients.v2
}

func (r *billingV2AwsAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_aws_account"
}

// ImportState imports by the 12-digit AWS management account ID, which is the
// resource's id.
func (r *billingV2AwsAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *billingV2AwsAccountResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_billing_v2_aws_account.BillingV2AwsAccountResourceSchema(ctx)

	s.Description = "Onboards an AWS management (payer) account for DoiT billing (onboarding API v2): " +
		"DoiT assumes the doitintl_cmp IAM role, discovers the account's exports and activates billing with export_name, " +
		"all within the create. Destroying the resource deletes the account's onboarding, the DoiT assets of the payer " +
		"and its member accounts, and its billing connection."
	s.MarkdownDescription = "Onboards an AWS management (payer) account for DoiT billing (onboarding API v2). " +
		"DoiT assumes the `doitintl_cmp` IAM role, discovers the account's exports and activates billing with `export_name`, " +
		"all within the create. Create the role, its policy and the export first, with the documents of the " +
		"`doit_billing_v2_aws_requirements` data source.\n\n" +
		"After activation the account cannot be changed: every change of `account_id`, `s3bucket`, `export_name`, " +
		"`export_version` or `ready_to_activate` replaces it.\n\n" +
		"~> **Destroying this resource deletes the account's onboarding, the DoiT assets of the payer and its member accounts, " +
		"and its billing connection.** The API refuses it while Cloud Connect connections use those assets. " +
		"Consider `lifecycle { prevent_destroy = true }`. The IAM role, its policy and the export stay in AWS.\n\n" +
		"-> A role created moments before the create may not be assumable yet: DoiT then tries it once more after 30 seconds. " +
		"The provider's `request_timeout` (more than 120 seconds, 150 by default) leaves room for that retry. " +
		"A create that fails saves nothing in state, and the next apply creates the account again. When DoiT could not activate " +
		"billing (`422 onboarding.billing_activation_failed`), it keeps the account with the error recorded, and the next apply " +
		"discovers the exports and activates again. When the create failed otherwise, for example with a timeout, after DoiT " +
		"activated billing, the next apply gets the active account back."

	// The API cannot change an account created with readyToActivate (PATCH
	// answers 409 use_create), and after activation every change is delete
	// and recreate.
	for _, name := range []string{"account_id", "s3bucket"} {
		if attr, ok := s.Attributes[name].(schema.StringAttribute); ok {
			attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.RequiresReplace())
			s.Attributes[name] = attr
		}
	}
	// export_name and export_version are Optional+Computed: on a plan that
	// changes anything else (timeouts), the framework plans an omitted one
	// unknown, which RequiresReplace would read as a change. Omitting them
	// keeps the stored export, so only a configured value can replace.
	for _, name := range []string{"export_name", "export_version"} {
		if attr, ok := s.Attributes[name].(schema.StringAttribute); ok {
			attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.RequiresReplaceIfConfigured())
			s.Attributes[name] = attr
		}
	}
	if attr, ok := s.Attributes["ready_to_activate"].(schema.BoolAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, boolplanmodifier.RequiresReplace())
		s.Attributes["ready_to_activate"] = attr
	}

	// Stable after create. activation is only in the create response; Read
	// keeps it.
	if attr, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["id"] = attr
	}
	if attr, ok := s.Attributes["activation"].(schema.SingleNestedAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, objectplanmodifier.UseStateForUnknown())
		s.Attributes["activation"] = attr
	}

	// etag, state, next, stack, exports, errors and activate_time change in
	// the background (discovery, a stack callback): no UseStateForUnknown.

	// The API rewrites export_name and export_version from the active export,
	// and export_version defaults to 2.0 (Category B).
	acknowledgeNotClearable(s, "export_name", "export_version")

	// Where the spec's text describes the API, say what the attribute does in
	// Terraform.
	setAttributeDescriptions(s.Attributes, map[string]string{
		"id":         "The 12-digit AWS management account ID, the import ID.",
		"account_id": "The 12-digit AWS management (payer) account ID. Changing it replaces the resource.",
		"s3bucket": "The S3 bucket the account's Data Export or Cost and Usage Report writes to. " +
			"Changing it replaces the resource.",
		"export_name": "The Data Export (or legacy Cost and Usage Report) to activate billing with, by its name in AWS. " +
			"Required on create. Changing it replaces the resource; removing it from the configuration (after an import) keeps the stored value.",
		"export_version": "`2.0` for a Data Export, `1.0` for a legacy Cost and Usage Report. `2.0` when omitted. " +
			"Changing it replaces the resource; removing it from the configuration keeps the stored value.",
		"ready_to_activate": "Must be `true` to create the resource: DoiT then activates billing within the create, " +
			"with the `doitintl_cmp` role and the export created beforehand. `false`, the API default, onboards with a CloudFormation stack " +
			"that Terraform does not deploy, so a create with `false` is refused at plan time. An imported account onboarded " +
			"in the DoiT console reads `false`. Changing it replaces the resource.",
		"activation": "What DoiT triggered after it activated billing, from the create. Unset after an import.",
		"stack": "The CloudFormation stack of the stack onboarding, and its state. For an account created with `ready_to_activate`, " +
			"no stack is deployed: `state` is `skipped`, `update_time` is set, `quick_create_url` is unset, and `template_url`, " +
			"`stack_name`, `region`, `role_name` and `parameters` are empty.",
		"etag": "Current ETag of the account's onboarding, as of the last read. Background steps change it, " +
			"so a delete reads the current one and sends that.",
		"next": "The next onboarding step, unset once billing is active. For an account created with this resource, billing " +
			"is active after the create.",
	})

	if stack, ok := s.Attributes["stack"].(schema.SingleNestedAttribute); ok {
		setAttributeDescriptions(stack.Attributes, map[string]string{
			"state": "`pending` until DoiT can reach the stack's role, `connected` once it can, `failed` when it can't, " +
				"`timed_out` when a pending stack has waited 10 minutes, and `skipped` when the account was created with " +
				"`ready_to_activate`, its role created without the stack (see `doit_billing_v2_aws_requirements`).",
		})
		s.Attributes["stack"] = stack
	}
	if exports, ok := s.Attributes["exports"].(schema.SingleNestedAttribute); ok {
		setAttributeDescriptions(exports.Attributes, billingV2AwsExportsDescriptions)
		s.Attributes["exports"] = exports
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{
		Create: true,
		Read:   true,
		Update: true,
		Delete: true,
	})

	resp.Schema = s
}

// ModifyPlan rejects a create that cannot activate billing in Terraform. It
// runs on create only: an imported account onboarded with the stack or in the
// DoiT console has ready_to_activate false (and possibly no export), and its
// configuration must plan without changes.
//
// Terraform plans the new object of a replacement as a create too (without
// prior state), so a change that replaces such an imported account fails here
// until the configuration sets ready_to_activate = true and export_name, before
// anything is deleted. That is also why an imported console account without a
// recorded bucket (s3bucket is Required) has no configuration that plans
// without changes: setting a bucket plans a replacement, refused here unless it
// creates the account with ready_to_activate. Such an account never activated
// billing, so it has no DoiT assets yet. Checked against a fake API on
// 2026-12-10.
func (r *billingV2AwsAccountResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if !req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return // update or destroy
	}

	var readyToActivate types.Bool
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("ready_to_activate"), &readyToActivate)...)
	var exportName types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("export_name"), &exportName)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !readyToActivate.IsUnknown() && !readyToActivate.ValueBool() {
		resp.Diagnostics.AddAttributeError(path.Root("ready_to_activate"), "Stack Onboarding Is Not Supported",
			"Set ready_to_activate = true. With false (the default), the AWS billing API onboards the account with a "+
				"CloudFormation stack that DoiT asks you to deploy, and the account waits for the stack instead of activating. "+
				"Create the doitintl_cmp role, its policy and the export with the documents of the doit_billing_v2_aws_requirements "+
				"data source, then create this resource with ready_to_activate = true.")
	}
	if exportName.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("export_name"), "Missing Export Name",
			"export_name is required to create the resource: DoiT activates billing with the export of that name, "+
				"which must write to s3bucket.")
	}
}

func (r *billingV2AwsAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan billingV2AwsAccountResourceModel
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
	// create (a 422 activation failure) for the same key, and a new apply must
	// discover again.
	var createResp *modelsv2.CreateAwsBillingAccountResp
	err := retryOnProblemCodesRegardlessOfFlag(ctx, []string{problemCodeBillingAccountBusy}, func(idempotencyKey string) error {
		var err error
		createResp, err = r.client.CreateAwsBillingAccountWithResponse(ctx,
			&modelsv2.CreateAwsBillingAccountParams{IdempotencyKey: idempotencyKey}, apiReq)
		return err
	})
	if err != nil {
		// No state: the next apply creates again (see billingV2AwsCreateHint).
		resp.Diagnostics.AddError("Error Creating AWS Billing Account",
			apiErrorDetail("Could not onboard AWS account "+apiReq.AccountId+" for billing", err)+
				billingV2AwsCreateHint(err, apiReq.AccountId, apiReq.ExportVersion))
		return
	}

	if createResp.StatusCode() != 201 {
		resp.Diagnostics.AddError("Error Creating AWS Billing Account",
			fmt.Sprintf("Could not onboard AWS account %s for billing, status: %d, body: %s",
				apiReq.AccountId, createResp.StatusCode(), string(createResp.Body)))
		return
	}
	if createResp.JSON201 == nil {
		resp.Diagnostics.AddError("Error Creating AWS Billing Account",
			"Received an empty response body for AWS account "+apiReq.AccountId)
		return
	}

	resp.Diagnostics.Append(overlayBillingV2AwsAccountComputedFields(ctx, createResp.JSON201, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	// The list of values is open; only the documented failure is reported.
	addBillingV2AwsCreateWarnings(&resp.Diagnostics, createResp.JSON201)
}

// addBillingV2AwsCreateWarnings warns about a create that did not activate
// billing, or activated it but could not start the discovery of the member
// accounts (activation.assetDiscovery "failed"; the list of values is open,
// and only the documented failure is reported).
func addBillingV2AwsCreateWarnings(diags *diag.Diagnostics, account *modelsv2.AwsBillingAccount) {
	if account.State == nil || *account.State != modelsv2.AwsBillingAccountStateActive {
		state := "unknown"
		if account.State != nil {
			state = string(*account.State)
		}
		status := "state " + state
		if next := nullableToPointer(account.Next); next != nil {
			status += ", next step " + string(*next)
		}
		diags.AddWarning("AWS Billing Not Active",
			fmt.Sprintf("DoiT created the billing onboarding of AWS account %s, but billing is not active (%s). "+
				"See errors in state, or the account in the DoiT console.", account.AccountId, status))
		return
	}
	if a := account.Activation; a != nil && a.AssetDiscovery == billingV2AwsAssetDiscoveryFailed {
		diags.AddWarning("AWS Member Account Discovery Failed",
			fmt.Sprintf("Billing of AWS account %s is active, but DoiT could not start the discovery of the organization's "+
				"member accounts as DoiT assets. They appear with DoiT's next scheduled discovery. Resources that need those assets, "+
				"such as Cloud Connect connections of the member accounts, may fail until then.", account.AccountId))
	}
}

func (r *billingV2AwsAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state billingV2AwsAccountResourceModel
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

// Update runs only for a change of timeouts: every other configurable
// attribute requires replacement. It sends nothing and refreshes the computed
// attributes.
func (r *billingV2AwsAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan billingV2AwsAccountResourceModel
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

	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	apiResp, found, diags := r.getAccount(ctx, id.ValueString(), "Error Updating AWS Billing Account")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.Diagnostics.AddError("AWS Billing Account Not Found",
			fmt.Sprintf("The billing onboarding of AWS account %s no longer exists. Run terraform plan or apply again to create it.", id.ValueString()))
		return
	}

	resp.Diagnostics.Append(overlayBillingV2AwsAccountComputedFields(ctx, apiResp, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *billingV2AwsAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state billingV2AwsAccountResourceModel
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

	resp.Diagnostics.Append(r.deleteAccount(ctx, state.Id.ValueString())...)
}

// deleteAccount deletes the billing onboarding of the AWS account id. An
// account that does not exist is not an error.
func (r *billingV2AwsAccountResource) deleteAccount(ctx context.Context, id string) diag.Diagnostics {
	// Background steps (discovery, a stack callback) change the ETag, so the
	// current one is read first instead of sending the stored one.
	etag, found, diags := r.currentEtag(ctx, id)
	if diags.HasError() || !found {
		return diags
	}

	deleteWith := func(ifMatch string) (*modelsv2.DeleteAwsBillingAccountResp, error) {
		var deleteResp *modelsv2.DeleteAwsBillingAccountResp
		err := retryOnProblemCodesRegardlessOfFlag(ctx, []string{problemCodeBillingAccountBusy}, func(idempotencyKey string) error {
			var err error
			deleteResp, err = r.client.DeleteAwsBillingAccountWithResponse(ctx, id, &modelsv2.DeleteAwsBillingAccountParams{
				IfMatch:        ifMatch,
				IdempotencyKey: idempotencyKey,
			})
			return err
		})
		return deleteResp, err
	}
	deleteResp, err := deleteWith(etag)
	if err != nil {
		diags.AddError("Error Deleting AWS Billing Account", billingV2AwsDeleteErrorDetail(id, err))
		return diags
	}

	// The account changed between the read and the delete: the resource is
	// being destroyed either way, so retry once with the current ETag
	// (deleteWith uses a new key: the request changed).
	if deleteResp.StatusCode() == 412 {
		etag, found, etagDiags := r.currentEtag(ctx, id)
		diags.Append(etagDiags...)
		if diags.HasError() || !found {
			return diags
		}
		deleteResp, err = deleteWith(etag)
		if err != nil {
			diags.AddError("Error Deleting AWS Billing Account", billingV2AwsDeleteErrorDetail(id, err))
			return diags
		}
	}

	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		diags.AddError("Error Deleting AWS Billing Account",
			fmt.Sprintf("Could not delete the billing onboarding of AWS account %s, status: %d, body: %s",
				id, deleteResp.StatusCode(), string(deleteResp.Body)))
	}
	return diags
}

// billingV2AwsDeleteErrorDetail describes a refused delete, with what to do
// when Cloud Connect connections block it.
func billingV2AwsDeleteErrorDetail(id string, err error) string {
	detail := apiErrorDetail("Could not delete the billing onboarding of AWS account "+id, err)
	if problem, ok := problemFromError(err); ok && problem.Code == problemCodeDeleteBlockedByDep {
		detail += "\n\nCloud Connect connections use the assets of the accounts listed above. " +
			"Delete those connections first, then destroy this resource again."
	}
	return detail
}

// currentEtag fetches the account's current ETag. found is false when the
// account no longer exists.
func (r *billingV2AwsAccountResource) currentEtag(ctx context.Context, id string) (string, bool, diag.Diagnostics) {
	apiResp, found, diags := r.getAccount(ctx, id, "Error Deleting AWS Billing Account")
	if diags.HasError() || !found {
		return "", false, diags
	}
	if apiResp.Etag == nil || *apiResp.Etag == "" {
		diags.AddError("Error Deleting AWS Billing Account", "Received no ETag for the AWS billing account "+id)
		return "", false, diags
	}
	return *apiResp.Etag, true, diags
}
