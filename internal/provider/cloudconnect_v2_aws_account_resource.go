package provider

import (
	"context"
	"fmt"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_cloudconnect_v2_aws_account"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type (
	cloudconnectV2AwsAccountResource struct {
		client *modelsv2.ClientWithResponses
	}
	cloudconnectV2AwsAccountResourceModel struct {
		resource_cloudconnect_v2_aws_account.CloudconnectV2AwsAccountModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

var (
	_ resource.Resource                     = (*cloudconnectV2AwsAccountResource)(nil)
	_ resource.ResourceWithConfigure        = (*cloudconnectV2AwsAccountResource)(nil)
	_ resource.ResourceWithImportState      = (*cloudconnectV2AwsAccountResource)(nil)
	_ resource.ResourceWithConfigValidators = (*cloudconnectV2AwsAccountResource)(nil)
	_ resource.ResourceWithModifyPlan       = (*cloudconnectV2AwsAccountResource)(nil)
)

// NewCloudconnectV2AwsAccountResource creates the Cloud Connect v2 AWS account resource.
func NewCloudconnectV2AwsAccountResource() resource.Resource {
	return &cloudconnectV2AwsAccountResource{}
}

func (r *cloudconnectV2AwsAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	r.client = clients.v2
}

func (r *cloudconnectV2AwsAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_aws_account"
}

// ImportState imports by the connection id. The id embeds the IAM role id, so
// it cannot be derived from the account id.
func (r *cloudconnectV2AwsAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *cloudconnectV2AwsAccountResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_cloudconnect_v2_aws_account.CloudconnectV2AwsAccountResourceSchema(ctx)

	s.Description = "Connects an AWS account to DoiT Cloud Connect (onboarding API v2). " +
		"Use one Cloud Connect resource per account: this resource and doit_cloudconnect_aws_account manage the same connection."
	s.MarkdownDescription = "Connects an AWS account to DoiT Cloud Connect (onboarding API v2).\n\n" +
		"~> Do not manage the same account with this resource and `doit_cloudconnect_aws_account`: both manage the same connection."

	// Create-only in the API (PATCH accepts only feature_ids, feature_inputs
	// and the catalog_version freshness check).
	for _, name := range []string{"account_id", "role_arn"} {
		if attr, ok := s.Attributes[name].(schema.StringAttribute); ok {
			attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.RequiresReplace())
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
	if attr, ok := s.Attributes["role_id"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["role_id"] = attr
	}
	if attr, ok := s.Attributes["registered_via"].(schema.StringAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["registered_via"] = attr
	}
	if attr, ok := s.Attributes["registration"].(schema.SingleNestedAttribute); ok {
		attr.PlanModifiers = append(attr.PlanModifiers, objectplanmodifier.UseStateForUnknown())
		s.Attributes["registration"] = attr
	}

	// etag, revision, health, feature_verification, follow_ups,
	// baseline_checks, client_user_agent, stack_name, deployment_target_id
	// and catalog_version change on updates or in the background: no
	// UseStateForUnknown, and ModifyPlan marks them unknown on every update.

	// catalog_version is read-only. The spec accepts catalogVersion in create
	// and PATCH requests, but there it is a freshness check (409
	// onboarding.catalog_version_stale when the active catalog has moved on),
	// not a value the API stores: a PATCH that changes only catalogVersion is
	// a no-op and the response keeps the version of the last real change
	// (probed 2026-12-09). As a configurable attribute it would plan the same
	// update on every run. CMP-57943 asks to make the response field
	// read-only and move the check to a request header; the generator then
	// produces this Computed attribute by itself, and the check could come
	// back as a separate attribute.
	if attr, ok := s.Attributes["catalog_version"].(schema.StringAttribute); ok {
		attr.Optional = false
		attr.Computed = true
		s.Attributes["catalog_version"] = attr
	}

	// feature_inputs and feature_inputs.real_time_data (Category A): omitting
	// the block removes the stored inputs (the update sends null). Their
	// leaves are Required, so without the modifier the framework would plan
	// an omitted stored block as unknown and the update would keep it.
	if inputs, ok := s.Attributes["feature_inputs"].(schema.SingleNestedAttribute); ok {
		inputs.PlanModifiers = append(inputs.PlanModifiers, useNullForUnknownObjectWhenConfigNull())
		if rtd, ok := inputs.Attributes["real_time_data"].(schema.SingleNestedAttribute); ok {
			rtd.PlanModifiers = append(rtd.PlanModifiers, useNullForUnknownObjectWhenConfigNull())
			rtd.Description = "Inputs of the `real-time-data` feature: the S3 bucket that receives the account's CloudTrail logs. " +
				"Required when `feature_ids` contains `real-time-data`, and not allowed otherwise. " +
				"A connection created before the v2 API can have no stored region: after an import, `bucket_region` is then unset in state " +
				"and the configuration has to set the bucket's region."
			rtd.MarkdownDescription = rtd.Description
			inputs.Attributes["real_time_data"] = rtd
		}
		s.Attributes["feature_inputs"] = inputs
	}

	// Where the spec's text describes the API, say what the attribute does in
	// Terraform.
	setAttributeDescriptions(s.Attributes, map[string]string{
		"feature_ids": "Cloud Connect features to enable on the account, such as `core` or `real-time-data`. " +
			"The features available depend on the account and its entitlements.",
		"feature_inputs": "Inputs of the features that need them. Omitting it removes the stored inputs.",
		"catalog_version": "Version of the Cloud Connect feature catalog that the API recorded when the connection was last created " +
			"or changed. Unset for connections not changed since before the v2 API.",
		"follow_ups": "Follow-up steps that changes to the connection started, such as the S3 bucket notification of `real-time-data`, " +
			"including those of earlier changes. A step that fails is reported as a warning by the apply that started it.",
		"health": "Cached health of the connection per feature, including features that are no longer selected. " +
			"This replaces `supported_features` of `doit_cloudconnect_aws_account`.",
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

func (r *cloudconnectV2AwsAccountResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		cloudconnectV2AwsRealTimeDataValidator{},
	}
}

// ModifyPlan marks the volatile computed attributes unknown on every update,
// including one that only removes feature_inputs.
func (r *cloudconnectV2AwsAccountResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	planVolatileAttributesUnknownOnUpdate(ctx, req, resp,
		path.Root("etag"),
		path.Root("revision"),
		path.Root("health"),
		path.Root("feature_verification"),
		path.Root("follow_ups"),
		path.Root("baseline_checks"),
		path.Root("client_user_agent"),
		path.Root("stack_name"),
		path.Root("deployment_target_id"),
		path.Root("catalog_version"),
	)
}

func (r *cloudconnectV2AwsAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan cloudconnectV2AwsAccountResourceModel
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

	// An IAM role created in the same apply can take a while to propagate;
	// the API refuses the create with a retryable registration gate failure
	// until it has.
	var createResp *modelsv2.CreateAwsCloudConnectAccountResp
	err := retryOnProblemCodes(ctx, []string{problemCodeRegistrationGateFailed}, func(idempotencyKey string) error {
		var err error
		createResp, err = r.client.CreateAwsCloudConnectAccountWithResponse(ctx,
			&modelsv2.CreateAwsCloudConnectAccountParams{IdempotencyKey: idempotencyKey}, apiReq)
		return err
	})
	if err != nil {
		resp.Diagnostics.AddError("Error Creating Cloud Connect AWS Account",
			apiErrorDetail("Could not connect AWS account "+apiReq.AccountId, err)+r.connectionExistsHint(ctx, apiReq.AccountId, err))
		return
	}

	if createResp.StatusCode() != 201 {
		resp.Diagnostics.AddError("Error Creating Cloud Connect AWS Account",
			fmt.Sprintf("Could not connect AWS account %s, status: %d, body: %s",
				apiReq.AccountId, createResp.StatusCode(), string(createResp.Body)))
		return
	}
	if createResp.JSON201 == nil {
		resp.Diagnostics.AddError("Error Creating Cloud Connect AWS Account",
			"Received an empty response body for the new connection of AWS account "+apiReq.AccountId)
		return
	}

	resp.Diagnostics.Append(overlayCloudconnectV2AwsAccountComputedFields(ctx, createResp.JSON201, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	// A new connection has no earlier follow-ups: every failed one is new.
	addCloudconnectV2AwsFollowUpWarnings(&resp.Diagnostics,
		newFailedCloudconnectV2AwsFollowUps(ctx, createResp.JSON201.FollowUps, types.ListNull(types.StringType)))
}

// connectionExistsHint returns an import hint when err refuses a create
// because the account is connected already. The id embeds the IAM role id,
// so it is looked up by account id.
func (r *cloudconnectV2AwsAccountResource) connectionExistsHint(ctx context.Context, accountID string, err error) string {
	problem, ok := problemFromError(err)
	if !ok || problem.Code != problemCodeConnectionExists {
		return ""
	}
	listResp, listErr := r.client.ListAwsCloudConnectAccountsWithResponse(ctx,
		&modelsv2.ListAwsCloudConnectAccountsParams{Filter: new("accountId:" + accountID)})
	if listErr != nil || listResp.JSON200 == nil {
		return "\n\nThe account is connected already. Import the existing connection by its id instead of creating a new one."
	}
	for _, item := range listResp.JSON200.Items {
		if item.AccountId == accountID && item.Id != nil {
			return fmt.Sprintf("\n\nThe account is connected already. Import the existing connection instead of creating a new one:\n\n"+
				"  terraform import <resource address> %s", *item.Id)
		}
	}
	return "\n\nThe account is connected already. Import the existing connection by its id instead of creating a new one."
}

func (r *cloudconnectV2AwsAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state cloudconnectV2AwsAccountResourceModel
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

func (r *cloudconnectV2AwsAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan cloudconnectV2AwsAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state cloudconnectV2AwsAccountResourceModel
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

	apiReq, diags := plan.toUpdateRequest(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The plan's etag is unknown (ModifyPlan); If-Match takes the stored one.
	id := state.Id.ValueString()
	var updateResp *modelsv2.UpdateAwsCloudConnectAccountResp
	err := retryOnProblemCodes(ctx, []string{problemCodeRegistrationGateFailed}, func(idempotencyKey string) error {
		var err error
		updateResp, err = r.client.UpdateAwsCloudConnectAccountWithApplicationMergePatchPlusJSONBodyWithResponse(ctx, id,
			&modelsv2.UpdateAwsCloudConnectAccountParams{
				IfMatch:        state.Etag.ValueString(),
				IdempotencyKey: idempotencyKey,
			}, apiReq)
		return err
	})
	if err != nil {
		resp.Diagnostics.AddError("Error Updating Cloud Connect AWS Account",
			apiErrorDetail("Could not update AWS account connection "+id, err))
		return
	}

	// A stale ETag means the connection changed since the last refresh. Do
	// not retry with the current one: that would overwrite the other change.
	if updateResp.StatusCode() == 412 {
		resp.Diagnostics.AddError("Cloud Connect AWS Account Changed Outside Terraform",
			fmt.Sprintf("AWS account connection %s changed since Terraform last read it, so the update was not applied. "+
				"Run terraform plan or apply again: the refresh shows the current values.", id))
		return
	}
	if updateResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Cloud Connect AWS Account Not Found",
			fmt.Sprintf("AWS account connection %s no longer exists. Run terraform plan or apply again to create it.", id))
		return
	}
	if updateResp.StatusCode() != 200 {
		resp.Diagnostics.AddError("Error Updating Cloud Connect AWS Account",
			fmt.Sprintf("Could not update AWS account connection %s, status: %d, body: %s",
				id, updateResp.StatusCode(), string(updateResp.Body)))
		return
	}
	if updateResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Updating Cloud Connect AWS Account",
			"Received an empty response body for AWS account connection "+id)
		return
	}

	resp.Diagnostics.Append(overlayCloudconnectV2AwsAccountComputedFields(ctx, updateResp.JSON200, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	addCloudconnectV2AwsFollowUpWarnings(&resp.Diagnostics,
		newFailedCloudconnectV2AwsFollowUps(ctx, updateResp.JSON200.FollowUps, state.FollowUps))
}

func (r *cloudconnectV2AwsAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state cloudconnectV2AwsAccountResourceModel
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

	// Deleting removes DoiT's connection and the registrations DoiT made for
	// its features (such as S3 bucket notifications). The IAM role stays.
	params := &modelsv2.DeleteAwsCloudConnectAccountParams{
		CleanupScope:   modelsv2.DeleteAwsCloudConnectAccountParamsCleanupScopeDoitOnly,
		IfMatch:        etag,
		IdempotencyKey: newIdempotencyKey(),
	}
	deleteResp, err := r.client.DeleteAwsCloudConnectAccountWithResponse(ctx, id, params)
	if err != nil {
		resp.Diagnostics.AddError("Error Deleting Cloud Connect AWS Account",
			apiErrorDetail("Could not delete AWS account connection "+id, err))
		return
	}

	// A stale ETag (the connection changed since the last refresh): the
	// resource is being destroyed either way, so retry once with the current
	// one, under a new key (the request changed).
	if deleteResp.StatusCode() == 412 {
		current, found, diags := r.currentEtag(ctx, id)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() || !found {
			return
		}
		params.IfMatch = current
		params.IdempotencyKey = newIdempotencyKey()
		deleteResp, err = r.client.DeleteAwsCloudConnectAccountWithResponse(ctx, id, params)
		if err != nil {
			resp.Diagnostics.AddError("Error Deleting Cloud Connect AWS Account",
				apiErrorDetail("Could not delete AWS account connection "+id, err))
			return
		}
	}

	if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
		resp.Diagnostics.AddError("Error Deleting Cloud Connect AWS Account",
			fmt.Sprintf("Could not delete AWS account connection %s, status: %d, body: %s",
				id, deleteResp.StatusCode(), string(deleteResp.Body)))
	}
}

// currentEtag fetches the connection's current ETag. found is false when the
// connection no longer exists.
func (r *cloudconnectV2AwsAccountResource) currentEtag(ctx context.Context, id string) (etag string, found bool, diags diag.Diagnostics) {
	getResp, err := r.client.GetAwsCloudConnectAccountWithResponse(ctx, id, &modelsv2.GetAwsCloudConnectAccountParams{})
	if err != nil {
		diags.AddError("Error Deleting Cloud Connect AWS Account",
			apiErrorDetail("Could not read AWS account connection "+id+" for its ETag", err))
		return "", false, diags
	}
	if getResp.StatusCode() == 404 {
		return "", false, diags
	}
	if getResp.StatusCode() != 200 {
		diags.AddError("Error Deleting Cloud Connect AWS Account",
			fmt.Sprintf("Could not read AWS account connection %s for its ETag, status: %d, body: %s",
				id, getResp.StatusCode(), string(getResp.Body)))
		return "", false, diags
	}
	if getResp.JSON200 == nil || getResp.JSON200.Etag == nil {
		diags.AddError("Error Deleting Cloud Connect AWS Account",
			"Received no ETag for AWS account connection "+id)
		return "", false, diags
	}
	return *getResp.JSON200.Etag, true, diags
}
