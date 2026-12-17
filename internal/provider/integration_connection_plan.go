//go:build integrationpreview

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const integrationPlanKey = "integration_write"

// Only public data. Clear lists the managed keys that may be sent as null.
type integrationWritePlan struct {
	Version string   `json:"requirementsVersion"`
	Clear   []string `json:"clear,omitempty"`
}

func (r *integrationConnectionResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.Plan.Raw.Equal(req.State.Raw) {
		return
	}
	var plan, state integrationConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	creating := req.State.Raw.IsNull()
	if !creating {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	var auth types.String
	var version types.Int64
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("auth_method"), &auth)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("credential_version"), &version)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if version.IsNull() {
		plan.CredentialVersion = state.CredentialVersion
		if creating {
			plan.CredentialVersion = types.Int64Value(1)
		}
	}
	if !creating {
		if auth.IsNull() {
			plan.AuthMethod = state.AuthMethod
		}
		if !plan.ProviderId.IsUnknown() && !plan.ProviderId.Equal(state.ProviderId) {
			resp.Diagnostics.AddAttributeError(path.Root("provider_id"), "Cannot change integration provider", "Create a separate connection for the new provider.")
		}
		if !plan.AuthMethod.IsUnknown() && !plan.AuthMethod.Equal(state.AuthMethod) {
			resp.Diagnostics.AddAttributeError(path.Root("auth_method"), "Cannot change authentication method", "Use the stored method or create a separate connection.")
		}
		if !plan.CredentialVersion.IsUnknown() && plan.CredentialVersion.ValueInt64() < state.CredentialVersion.ValueInt64() {
			resp.Diagnostics.AddAttributeError(path.Root("credential_version"), "Cannot decrease credential version", "Keep the saved counter or increase it to rotate credentials.")
		}
		if resp.Diagnostics.HasError() {
			return
		}
		if plan.Config.Equal(state.Config) && plan.CredentialVersion.Equal(state.CredentialVersion) && plan.AuthMethod.Equal(state.AuthMethod) && plan.ProviderId.Equal(state.ProviderId) {
			state.Timeouts = plan.Timeouts
			resp.Diagnostics.Append(resp.Plan.Set(ctx, &state)...)
			return
		}
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() || plan.ProviderId.IsUnknown() || plan.ProviderId.IsNull() || r.client == nil {
		return
	}

	// No cache across provider instances: the v2 client's request editor binds
	// discovery to the same authorization and tenant as the eventual write.
	ctx, cancel := context.WithTimeout(ctx, DefaultReadTimeout)
	defer cancel()
	getResp, err := r.client.GetIntegrationProviderRequirements(ctx, plan.ProviderId.ValueString(), &modelsv2.GetIntegrationProviderRequirementsParams{})
	if err != nil {
		integrationFailure(&resp.Diagnostics, "discover provider requirements", err, 0)
		return
	}
	result, err := modelsv2.ParseGetIntegrationProviderRequirementsResp(getResp)
	if err != nil || getResp.StatusCode != 200 || result.JSON200 == nil {
		integrationFailure(&resp.Diagnostics, "discover provider requirements", nil, getResp.StatusCode)
		return
	}
	requirements := result.JSON200
	if requirements.ProviderId != plan.ProviderId.ValueString() || strings.TrimSpace(requirements.RequirementsVersion) == "" || len(requirements.AuthMethods) == 0 || requirements.Config == nil {
		resp.Diagnostics.AddError("Invalid integration requirements", "The service returned incomplete or mismatched requirements. Retry discovery before applying.")
		return
	}
	if creating && auth.IsNull() {
		if len(requirements.AuthMethods) != 1 {
			resp.Diagnostics.AddAttributeError(path.Root("auth_method"), "Choose an authentication method", "Set auth_method to one of the method IDs advertised for this provider.")
			return
		}
		plan.AuthMethod = types.StringValue(requirements.AuthMethods[0].Id)
	}
	contract := integrationWritePlan{Version: requirements.RequirementsVersion}
	contract.Clear = validateIntegrationConfig(&resp.Diagnostics, requirements, plan.Config, state.Config, creating)
	rotate := !creating && !plan.CredentialVersion.IsUnknown() && !plan.CredentialVersion.Equal(state.CredentialVersion)
	if rotate && !requirements.Capabilities.RotateCredentials {
		resp.Diagnostics.AddAttributeError(path.Root("credential_version"), "Rotation unavailable", "This provider does not support in-place credential rotation. Keep the saved version.")
	}
	if !plan.AuthMethod.IsUnknown() {
		method := slices.IndexFunc(requirements.AuthMethods, func(m modelsv2.IntegrationAuthMethod) bool { return m.Id == plan.AuthMethod.ValueString() })
		if method < 0 || plan.AuthMethod.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(path.Root("auth_method"), "Unsupported authentication method", "Check the methods available to this tenant. Existing connections cannot switch methods.")
		} else if creating || rotate {
			var credentials types.Map
			resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("credentials_wo"), &credentials)...)
			validateIntegrationCredentials(&resp.Diagnostics, requirements.AuthMethods[method], credentials)
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	// Terraform plans again at apply and compares known values, not private
	// data. Mirror the public revision so a saved plan cannot silently adopt a
	// newer contract. Framework v1.19 also drops PlannedPrivate on Create
	// (internal/fwserver/server_createresource.go), unlike Update.
	plan.RequirementsVersion = types.StringValue(contract.Version)
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
	data, err := json.Marshal(contract)
	if err != nil {
		resp.Diagnostics.AddError("Cannot save integration requirements", "Run terraform plan again.")
		return
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, integrationPlanKey, data)...)
}

func validateIntegrationConfig(diags *diag.Diagnostics, requirements *modelsv2.IntegrationProviderRequirements, config, prior types.Map, creating bool) []string {
	if config.IsUnknown() || config.IsNull() {
		return nil
	}
	fields := make(map[string]modelsv2.IntegrationConfigField, len(requirements.Config))
	public, stored := config.Elements(), prior.Elements()
	var removals []string
	for _, field := range requirements.Config {
		fields[field.Name] = field
		p := path.Root("config").AtMapKey(field.Name)
		value, exists := public[field.Name]
		old, managed := stored[field.Name]
		if !exists && creating && field.Required {
			diags.AddAttributeError(path.Root("config"), "Missing required setting", fmt.Sprintf("Add %q to config.", field.Name))
			continue
		}
		if !exists && !managed {
			continue
		}
		if exists && value.IsUnknown() {
			continue
		}
		if managed && exists && value.Equal(old) {
			continue
		}
		if !creating && (!field.Mutable || (field.Identity != nil && *field.Identity)) {
			diags.AddAttributeError(p, "Immutable integration setting", fmt.Sprintf("Keep %q unchanged or create a separate connection.", field.Name))
			continue
		}
		if !exists {
			if field.Required {
				diags.AddAttributeError(p, "Cannot clear required setting", fmt.Sprintf("Keep %q in config.", field.Name))
			} else {
				removals = append(removals, field.Name)
			}
			continue
		}
		setting, ok := value.(types.String)
		if field.Type != "string" || !ok || value.IsNull() {
			diags.AddAttributeError(p, "Invalid integration setting", "Supply a non-null string for a supported field.")
		} else if field.Options != nil && !slices.Contains(*field.Options, setting.ValueString()) {
			diags.AddAttributeError(p, "Unsupported integration setting", fmt.Sprintf("Choose a published option for %q from this tenant's requirements.", field.Name))
		}
	}
	credentialKeys := map[string]bool{}
	for _, method := range requirements.AuthMethods {
		for _, field := range method.Credentials {
			credentialKeys[field.Name] = true
		}
	}
	for key, value := range public {
		p := path.Root("config").AtMapKey(key)
		if credentialKeys[key] {
			diags.AddAttributeError(p, "Credential in public settings", "Remove the credential from config and use credentials_wo with an ephemeral input.")
		} else if _, declared := fields[key]; !declared && !value.Equal(stored[key]) {
			diags.AddAttributeError(p, "Unknown public setting", "Use only declared settings. Put credentials in credentials_wo.")
		}
	}
	return removals
}

func validateIntegrationCredentials(diags *diag.Diagnostics, method modelsv2.IntegrationAuthMethod, credentials types.Map) {
	if credentials.IsUnknown() {
		return
	}
	p := path.Root("credentials_wo")
	values := credentials.Elements()
	if len(values) == 0 {
		diags.AddAttributeError(p, "Missing credential bundle", "Supply the complete credentials_wo map on creation or rotation.")
		return
	}
	for _, field := range method.Credentials {
		value, exists := values[field.Name]
		if field.Required && !exists {
			diags.AddAttributeError(p, "Incomplete credential bundle", fmt.Sprintf("Supply the required %q credential.", field.Name))
		}
		if exists && (field.Type != "string" || value.IsNull()) {
			diags.AddAttributeError(p, "Invalid credential field", "Use non-null string credentials for this method.")
		}
		delete(values, field.Name)
	}
	if len(values) > 0 {
		diags.AddAttributeError(p, "Unexpected credential fields", "Supply only the credentials declared for the selected method. Do not combine methods.")
	}
}
