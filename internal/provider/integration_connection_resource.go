//go:build integrationpreview

package provider

import (
	"context"
	"encoding/json"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_integration_connection"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*integrationConnectionResource)(nil)
	_ resource.ResourceWithConfigure   = (*integrationConnectionResource)(nil)
	_ resource.ResourceWithImportState = (*integrationConnectionResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*integrationConnectionResource)(nil)
)

type integrationConnectionResource struct {
	client *modelsv2.ClientWithResponses
}

// The generated model has a persistable "credentials" field. Use a separate
// model matching the overridden schema so that field can never enter state.
type integrationConnectionResourceModel struct {
	Id                  types.String                                            `tfsdk:"id"`
	ProviderId          types.String                                            `tfsdk:"provider_id"`
	AuthMethod          types.String                                            `tfsdk:"auth_method"`
	Config              types.Map                                               `tfsdk:"config"`
	CredentialsWO       types.Map                                               `tfsdk:"credentials_wo"`
	CredentialVersion   types.Int64                                             `tfsdk:"credential_version"`
	RequirementsVersion types.String                                            `tfsdk:"requirements_version"`
	CredentialMetadata  resource_integration_connection.CredentialMetadataValue `tfsdk:"credential_metadata"`
	Status              types.String                                            `tfsdk:"status"`
	Etag                types.String                                            `tfsdk:"etag"`
	CreateTime          types.String                                            `tfsdk:"create_time"`
	UpdateTime          types.String                                            `tfsdk:"update_time"`
	Timeouts            timeouts.Value                                          `tfsdk:"timeouts"`
}

func NewIntegrationConnectionResource() resource.Resource {
	return &integrationConnectionResource{}
}

func (r *integrationConnectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	clients, diags := resourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients != nil {
		r.client = clients.v2
	}
}

func (r *integrationConnectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_integration_connection"
}

func (r *integrationConnectionResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := resource_integration_connection.IntegrationConnectionResourceSchema(ctx)
	s.Description = "Manages one integration connection using the provider requirements available to the selected tenant. Internal alpha. Requires Terraform 1.11 or later."
	s.MarkdownDescription = s.Description
	delete(s.Attributes, "credentials")
	s.Attributes["credentials_wo"] = schema.MapAttribute{
		Optional: true, Sensitive: true, WriteOnly: true, ElementType: types.StringType,
		Description: "Complete credential bundle from ephemeral inputs. Required on create and when increasing credential_version. Never stored in a plan or state.",
	}
	s.Attributes["credential_version"] = schema.Int64Attribute{
		Optional: true, Computed: true,
		Validators:  []validator.Int64{int64validator.AtLeast(1)},
		Description: "Local rotation counter. Defaults to 1 on create and import. Increase to replace the complete bundle in place. Omitting it preserves the current value.",
	}
	s.Attributes["requirements_version"] = schema.StringAttribute{
		Computed:    true,
		Description: "Requirements revision used to plan the last write. Unset after import until the first change. A refresh alone never advances it.",
	}
	if id, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		id.PlanModifiers = append(id.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["id"] = id
	}
	if created, ok := s.Attributes["create_time"].(schema.StringAttribute); ok {
		created.PlanModifiers = append(created.PlanModifiers, stringplanmodifier.UseStateForUnknown())
		s.Attributes["create_time"] = created
	}
	if config, ok := s.Attributes["config"].(schema.MapAttribute); ok {
		config.Description = "Public string settings stored in plans and state. Never put credentials here. Remove a managed optional mutable key to clear it."
		config.MarkdownDescription = config.Description
		config.Validators = append(config.Validators, mapvalidator.NoNullValues())
		s.Attributes["config"] = config
	}
	acknowledgeNotClearable(s, "auth_method", "credential_version")
	setAttributeDescriptions(s.Attributes, map[string]string{
		"auth_method": "Method ID. Omit only when one method is available on create. Existing connections keep their saved method.",
	})
	s.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{Create: true, Read: true, Update: true, Delete: true})
	resp.Schema = s
}

func (r *integrationConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("credential_version"), types.Int64Value(1))...)
}

func (r *integrationConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan integrationConnectionResourceModel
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

	apiReq, diags := plan.toCreateRequest(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	createResp, err := r.client.CreateIntegrationConnectionWithResponse(ctx, &modelsv2.CreateIntegrationConnectionParams{
		IdempotencyKey: newIdempotencyKey(), IfRequirementsVersion: plan.RequirementsVersion.ValueStringPointer(),
	}, apiReq)
	if err != nil {
		integrationFailure(&resp.Diagnostics, "create connection", err, 0)
		return
	}
	if createResp.StatusCode() != 201 || createResp.JSON201 == nil {
		integrationFailure(&resp.Diagnostics, "create connection", nil, createResp.StatusCode())
		return
	}
	resp.Diagnostics.Append(overlayIntegrationConnectionComputedFields(ctx, createResp.JSON201, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *integrationConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state integrationConnectionResourceModel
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

func (r *integrationConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state integrationConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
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

	// A timeout edit changes only local state.
	if plan.Config.Equal(state.Config) && plan.CredentialVersion.Equal(state.CredentialVersion) {
		state.Timeouts = plan.Timeouts
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	data, d := req.Private.GetKey(ctx, integrationPlanKey)
	resp.Diagnostics.Append(d...)
	var contract integrationWritePlan
	if json.Unmarshal(data, &contract) != nil || contract.Version == "" || contract.Version != plan.RequirementsVersion.ValueString() || state.Etag.ValueString() == "" {
		resp.Diagnostics.AddError("Missing integration precondition", "Refresh the connection and run terraform plan again.")
		return
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, integrationPlanKey, nil)...)
	apiReq, diags := plan.toUpdateRequest(ctx, &state, req.Config, contract)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if apiReq.Config == nil && apiReq.Credentials == nil {
		// No known managed keys changed. Forget undeclared keys locally only.
		state.Config = plan.Config
		state.Timeouts = plan.Timeouts
		state.RequirementsVersion = plan.RequirementsVersion
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	updateResp, err := r.client.UpdateIntegrationConnectionWithApplicationMergePatchPlusJSONBody(ctx, state.Id.ValueString(), &modelsv2.UpdateIntegrationConnectionParams{
		IdempotencyKey: newIdempotencyKey(), IfMatch: state.Etag.ValueString(), IfRequirementsVersion: &contract.Version,
	}, apiReq)
	if err != nil {
		integrationFailure(&resp.Diagnostics, "update connection", err, 0)
		return
	}
	if updateResp.StatusCode != 200 {
		updateResp.Body.Close()
		integrationFailure(&resp.Diagnostics, "update connection", nil, updateResp.StatusCode)
		return
	}
	updated, err := modelsv2.ParseUpdateIntegrationConnectionResp(updateResp)
	if err != nil || updated.JSON200 == nil {
		integrationFailure(&resp.Diagnostics, "update connection", nil, updateResp.StatusCode)
		return
	}
	resp.Diagnostics.Append(overlayIntegrationConnectionComputedFields(ctx, updated.JSON200, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *integrationConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state integrationConnectionResourceModel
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

	// A stale delete needs new approval just like a stale patch. Never refetch
	// and delete a revision the user did not plan to remove.
	if state.Etag.ValueString() == "" {
		resp.Diagnostics.AddError("Missing connection ETag", "Refresh the connection and run terraform plan again.")
		return
	}
	deleteResp, err := r.client.DeleteIntegrationConnection(ctx, state.Id.ValueString(), &modelsv2.DeleteIntegrationConnectionParams{
		IdempotencyKey: newIdempotencyKey(), IfMatch: state.Etag.ValueString(),
	})
	if err != nil {
		integrationFailure(&resp.Diagnostics, "delete connection", err, 0)
		return
	}
	defer deleteResp.Body.Close()
	if deleteResp.StatusCode != 204 && deleteResp.StatusCode != 200 && deleteResp.StatusCode != 404 {
		integrationFailure(&resp.Diagnostics, "delete connection", nil, deleteResp.StatusCode)
	}
}
