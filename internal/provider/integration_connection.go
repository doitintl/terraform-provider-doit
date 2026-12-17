//go:build integrationpreview

package provider

import (
	"context"
	"fmt"
	"net/http"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/doitintl/terraform-provider-doit/internal/provider/resource_integration_connection"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// apiError.Error and Problem Details can contain request values echoed by a
// backend or proxy. Only use the HTTP status and recognized codes to select
// fixed diagnostics, including for retry exhaustion and decoding errors.
func integrationFailure(diags *diag.Diagnostics, operation string, err error, status int) {
	if failure, ok := asAPIError(err); ok {
		status = failure.StatusCode
	}
	summary := "Could not " + operation
	detail := "The service is unavailable or returned an invalid response. Check connectivity and retry the plan."
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		detail = "Check API access and the selected tenant."
	case http.StatusNotFound:
		detail = "Check that the provider or connection exists and is available to the selected tenant. Refresh and run terraform plan again."
	case http.StatusConflict:
		detail = "Resolve the connection conflict or import the existing connection before retrying."
		if problem, ok := problemFromError(err); ok && problem.Code == "integrations.requirements_version_stale" {
			summary = "Integration requirements changed"
			detail = "Discard the saved plan and run terraform plan again to fetch current requirements."
		}
	case http.StatusPreconditionFailed:
		summary = "Integration connection changed outside Terraform"
		detail = "The connection revision is stale. Refresh and run terraform plan again before retrying."
	case http.StatusUnprocessableEntity:
		detail = "Check the declared settings and the selected method's complete credential bundle and permissions."
	}
	if status != 0 {
		detail = fmt.Sprintf("HTTP %d. %s", status, detail)
	}
	diags.AddError(summary, detail)
}

func (r *integrationConnectionResource) populateState(ctx context.Context, state *integrationConnectionResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	getResp, err := r.client.GetIntegrationConnection(ctx, state.Id.ValueString(), &modelsv2.GetIntegrationConnectionParams{})
	if err != nil {
		integrationFailure(&diags, "read connection", err, 0)
		return diags
	}
	if getResp.StatusCode == 404 {
		getResp.Body.Close()
		state.Id = types.StringNull()
		return diags
	}
	connection, err := modelsv2.ParseGetIntegrationConnectionResp(getResp)
	if err != nil || getResp.StatusCode != 200 || connection.JSON200 == nil {
		integrationFailure(&diags, "read connection", nil, getResp.StatusCode)
		return diags
	}
	return mapIntegrationConnectionToModel(ctx, connection.JSON200, state)
}

func mapIntegrationConnectionToModel(ctx context.Context, apiResp *modelsv2.IntegrationConnection, state *integrationConnectionResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if apiResp.Id == nil || *apiResp.Id == "" || apiResp.Etag == nil || *apiResp.Etag == "" ||
		apiResp.AuthMethod == "" || apiResp.ProviderId == "" || apiResp.Config == nil || apiResp.CredentialMetadata == nil ||
		(!state.Id.IsNull() && !state.Id.IsUnknown() && state.Id.ValueString() != *apiResp.Id) {
		diags.AddError("Invalid integration connection", "The response was incomplete or identified a different connection. Check the connection before retrying.")
		return diags
	}
	state.Id = types.StringPointerValue(apiResp.Id)
	state.Etag = types.StringPointerValue(apiResp.Etag)
	state.ProviderId = types.StringValue(apiResp.ProviderId)
	state.AuthMethod = types.StringValue(apiResp.AuthMethod)
	state.Status = types.StringPointerValue(apiResp.Status)
	state.CreateTime = apiTimePointer(apiResp.CreateTime)
	state.UpdateTime = apiTimePointer(apiResp.UpdateTime)
	state.CredentialsWO = types.MapNull(types.StringType)
	// Import starts with no config. On ordinary refresh do not adopt settings
	// added outside Terraform: their omission must never turn into a clear.
	managed := state.Config.Elements()
	settings := make(map[string]string, len(apiResp.Config))
	for k, v := range apiResp.Config {
		if _, ok := managed[k]; ok || state.Config.IsNull() {
			settings[k] = v
		}
	}
	var d diag.Diagnostics
	state.Config, d = types.MapValueFrom(ctx, types.StringType, settings)
	diags.Append(d...)
	state.CredentialMetadata, d = resource_integration_connection.NewCredentialMetadataValue(
		resource_integration_connection.CredentialMetadataValue{}.AttributeTypes(ctx),
		map[string]attr.Value{
			"configured":         types.BoolValue(apiResp.CredentialMetadata.Configured),
			"last_rotation_time": apiTimePointer(apiResp.CredentialMetadata.LastRotationTime),
		},
	)
	diags.Append(d...)
	return diags
}

func overlayIntegrationConnectionComputedFields(ctx context.Context, apiResp *modelsv2.IntegrationConnection, plan *integrationConnectionResourceModel) diag.Diagnostics {
	resolved := *plan
	diags := mapIntegrationConnectionToModel(ctx, apiResp, &resolved)
	if diags.HasError() {
		return diags
	}
	if !plan.ProviderId.Equal(resolved.ProviderId) || (!plan.AuthMethod.IsUnknown() && !plan.AuthMethod.Equal(resolved.AuthMethod)) {
		diags.AddError("Unexpected integration identity", "The service returned a different provider or authentication method. Verify the connection before retrying.")
		return diags
	}
	if plan.AuthMethod.IsUnknown() {
		plan.AuthMethod = resolved.AuthMethod
	}
	if plan.CredentialVersion.IsUnknown() {
		plan.CredentialVersion = resolved.CredentialVersion
	}
	plan.Id = resolved.Id
	plan.Etag = resolved.Etag
	plan.Status = resolved.Status
	plan.CreateTime = resolved.CreateTime
	plan.UpdateTime = resolved.UpdateTime
	plan.CredentialMetadata = resolved.CredentialMetadata
	plan.RequirementsVersion = resolved.RequirementsVersion
	return diags
}

func integrationCredentials(ctx context.Context, config tfsdk.Config) (*modelsv2.IntegrationCredentials, diag.Diagnostics) {
	var bundle types.Map
	diags := config.GetAttribute(ctx, path.Root("credentials_wo"), &bundle)
	credentials := modelsv2.IntegrationCredentials{}
	for name, value := range bundle.Elements() {
		secret, ok := value.(types.String)
		if !ok || value.IsUnknown() || value.IsNull() {
			diags.AddAttributeError(path.Root("credentials_wo"), "Unresolved credential bundle", "Supply all required credential values before applying.")
			return nil, diags
		}
		credentials[name] = secret.ValueString()
	}
	if len(credentials) == 0 {
		diags.AddAttributeError(path.Root("credentials_wo"), "Missing credential bundle", "Supply the complete credential bundle for creation or rotation.")
		return nil, diags
	}
	return &credentials, diags
}

func (plan *integrationConnectionResourceModel) toCreateRequest(ctx context.Context, config tfsdk.Config) (modelsv2.CreateIntegrationConnectionRequest, diag.Diagnostics) {
	var req modelsv2.CreateIntegrationConnectionRequest
	var diags diag.Diagnostics
	if !plan.AuthMethod.IsUnknown() && !plan.AuthMethod.IsNull() {
		req.AuthMethod = plan.AuthMethod.ValueStringPointer()
	}
	if req.AuthMethod == nil || *req.AuthMethod == "" || plan.RequirementsVersion.ValueString() == "" || plan.ProviderId.ValueString() == "" {
		diags.AddError("Missing integration requirements", "Resolve the provider and authentication method and run terraform plan again.")
		return req, diags
	}
	req.ProviderId = plan.ProviderId.ValueString()
	req.Credentials, diags = integrationCredentials(ctx, config)
	diags.Append(plan.Config.ElementsAs(ctx, &req.Config, false)...)
	return req, diags
}

func (plan *integrationConnectionResourceModel) toUpdateRequest(ctx context.Context, state *integrationConnectionResourceModel, config tfsdk.Config, contract integrationWritePlan) (modelsv2.PatchIntegrationConnectionRequest, diag.Diagnostics) {
	var req modelsv2.PatchIntegrationConnectionRequest
	var diags diag.Diagnostics
	if !plan.AuthMethod.Equal(state.AuthMethod) || !plan.ProviderId.Equal(state.ProviderId) {
		diags.AddError("Cannot change connection identity", "Keep the saved provider and authentication method.")
		return req, diags
	}
	var settings map[string]string
	diags.Append(plan.Config.ElementsAs(ctx, &settings, false)...)
	stored := state.Config.Elements()
	changes := map[string]*string{}
	for name, value := range settings {
		if !types.StringValue(value).Equal(stored[name]) {
			changes[name] = new(value)
		}
	}
	for _, key := range contract.Clear {
		changes[key] = nil
	}
	if len(changes) > 0 {
		req.Config = &changes
	}
	if !plan.CredentialVersion.Equal(state.CredentialVersion) {
		credentials, d := integrationCredentials(ctx, config)
		diags.Append(d...)
		req.Credentials = credentials
	}
	return req, diags
}
