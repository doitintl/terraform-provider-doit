package provider

import (
	"context"
	"fmt"
	"maps"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_management_group"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ datasource.DataSource              = (*cloudconnectV2AzureManagementGroupDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*cloudconnectV2AzureManagementGroupDataSource)(nil)
)

// NewCloudconnectV2AzureManagementGroupDataSource creates the Cloud Connect v2
// Azure management group data source.
func NewCloudconnectV2AzureManagementGroupDataSource() datasource.DataSource {
	return &cloudconnectV2AzureManagementGroupDataSource{}
}

type (
	cloudconnectV2AzureManagementGroupDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	cloudconnectV2AzureManagementGroupDataSourceModel struct {
		datasource_cloudconnect_v2_azure_management_group.CloudconnectV2AzureManagementGroupModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

// cloudconnectV2AzureManagementGroupDataSourceDescriptions replace the spec's
// text for the attributes of a connection where it describes the API rather
// than what the attribute holds. doit_cloudconnect_v2_azure_management_groups
// uses them for its items.
var cloudconnectV2AzureManagementGroupDataSourceDescriptions = map[string]string{
	"tenant_id": "ID (a UUID) of the Microsoft Entra tenant that holds the management group, in lower case " +
		"(the API stores it in lower case, whatever the spelling it was connected with).",
	"management_group_id": "ID of the Azure management group, in lower case " +
		"(the API stores it in lower case, whatever the spelling it was connected with).",
	"etag": "Current ETag of the connection. It changes with every change to the connection's configuration; " +
		"background health checks and verification runs do not change it.",
	"binding_id": "Key of the management group's binding. " +
		"Entries of `follow_ups` and `feature_verification.checks` refer to the binding by this key.",
	"baseline_checks": "Result of the checks the API ran when the management group was registered. " +
		"It describes the registration, not the connection's current state; see `feature_verification` for that.",
	"catalog_version": "Version of the Cloud Connect feature catalog that the API recorded when the connection was last created " +
		"or changed. Unset for connections not changed since before the v2 API.",
	"follow_ups": "Follow-up steps that changes to the connection started, including those of earlier changes.",
}

func (d *cloudconnectV2AzureManagementGroupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_azure_management_group"
}

func (d *cloudconnectV2AzureManagementGroupDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *cloudconnectV2AzureManagementGroupDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_cloudconnect_v2_azure_management_group.CloudconnectV2AzureManagementGroupDataSourceSchema(ctx)

	s.Description = "Reads an Azure management group connection of DoiT Cloud Connect (onboarding API v2) by its id. " +
		"An Azure tenant has at most one management group connection; to find the connection of a tenant, " +
		"use doit_cloudconnect_v2_azure_management_groups with filter = \"tenantId:<tenant_id>\"."
	s.MarkdownDescription = "Reads an Azure management group connection of DoiT Cloud Connect (onboarding API v2) by its `id`.\n\n" +
		"An Azure tenant has at most one management group connection. To find the connection of a tenant, " +
		"use `doit_cloudconnect_v2_azure_management_groups` with `filter = \"tenantId:<tenant_id>\"`."

	descriptions := map[string]string{
		"id": "ID of the connection, as returned by `doit_cloudconnect_v2_azure_management_group` (the resource) or " +
			"`doit_cloudconnect_v2_azure_management_groups`. The ID is case-sensitive.",
	}
	maps.Copy(descriptions, cloudconnectV2AzureManagementGroupDataSourceDescriptions)
	setDataSourceAttributeDescriptions(s.Attributes, descriptions)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *cloudconnectV2AzureManagementGroupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data cloudconnectV2AzureManagementGroupDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readTimeout, diags := data.Timeouts.Read(ctx, DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	// Everything the read takes from the API is not yet known; id stays as
	// configured.
	if !req.Config.Raw.IsFullyKnown() {
		setCloudconnectV2AzureManagementGroupDataSourceUnknown(ctx, &data.CloudconnectV2AzureManagementGroupModel)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	id := data.Id.ValueString()
	getResp, err := d.client.GetAzureCloudConnectManagementGroupWithResponse(ctx, id, &modelsv2.GetAzureCloudConnectManagementGroupParams{})
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Cloud Connect Azure Management Group",
			apiErrorDetail("Could not read Azure management group connection "+id, err))
		return
	}
	if getResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Cloud Connect Azure Management Group Not Found",
			fmt.Sprintf("No Azure management group connection with id %q exists for this customer, status: %d, body: %s\n"+
				"The id is case-sensitive. To find the connection of an Azure tenant, use doit_cloudconnect_v2_azure_management_groups "+
				"with filter = \"tenantId:<tenant_id>\".",
				id, getResp.StatusCode(), string(getResp.Body)))
		return
	}
	if getResp.StatusCode() != 200 || getResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Reading Cloud Connect Azure Management Group",
			fmt.Sprintf("Could not read Azure management group connection %s, status: %d, body: %s", id, getResp.StatusCode(), string(getResp.Body)))
		return
	}

	resp.Diagnostics.Append(mapCloudconnectV2AzureManagementGroupToDataSourceModel(ctx, getResp.JSON200, &data.CloudconnectV2AzureManagementGroupModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapCloudconnectV2AzureManagementGroupToDataSourceModel maps a connection
// with the resource's mapper and converts the result into the data source's
// types.
func mapCloudconnectV2AzureManagementGroupToDataSourceModel(ctx context.Context, apiResp *modelsv2.AzureCloudConnectManagementGroup, data *datasource_cloudconnect_v2_azure_management_group.CloudconnectV2AzureManagementGroupModel) diag.Diagnostics {
	tv, diags := cloudconnectV2AzureManagementGroupTerraformValue(ctx, apiResp, cloudconnectV2AzureManagementGroupAttrTypes(ctx))
	if diags.HasError() {
		return diags
	}
	obj, d := convertGeneratedValue[basetypes.ObjectValue](ctx, tv, cloudconnectV2AzureManagementGroupDataSourceObjectType(ctx))
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}
	diags.Append(obj.As(ctx, data, basetypes.ObjectAsOptions{})...)
	return diags
}

// cloudconnectV2AzureManagementGroupDataSourceObjectType is the object type of
// the data source's generated schema (without timeouts).
func cloudconnectV2AzureManagementGroupDataSourceObjectType(ctx context.Context) basetypes.ObjectType {
	s := datasource_cloudconnect_v2_azure_management_group.CloudconnectV2AzureManagementGroupDataSourceSchema(ctx)
	attrTypes := make(map[string]attr.Type, len(s.Attributes))
	for name, a := range s.Attributes {
		attrTypes[name] = a.GetType()
	}
	return basetypes.ObjectType{AttrTypes: attrTypes}
}

// setCloudconnectV2AzureManagementGroupDataSourceUnknown marks every attribute
// that a read takes from the API unknown. id, the input, is left as
// configured.
func setCloudconnectV2AzureManagementGroupDataSourceUnknown(ctx context.Context, data *datasource_cloudconnect_v2_azure_management_group.CloudconnectV2AzureManagementGroupModel) {
	data.BaselineChecks = datasource_cloudconnect_v2_azure_management_group.NewBaselineChecksValueUnknown()
	data.BindingId = types.StringUnknown()
	data.CatalogVersion = types.StringUnknown()
	data.ClientUserAgent = types.StringUnknown()
	data.Etag = types.StringUnknown()
	data.FeatureIds = types.SetUnknown(types.StringType)
	data.FeatureVerification = datasource_cloudconnect_v2_azure_management_group.NewFeatureVerificationValueUnknown()
	data.FollowUps = types.ListUnknown(datasource_cloudconnect_v2_azure_management_group.FollowUpsValue{}.Type(ctx))
	data.ManagementGroupId = types.StringUnknown()
	data.RegisteredVia = types.StringUnknown()
	data.Registration = datasource_cloudconnect_v2_azure_management_group.NewRegistrationValueUnknown()
	data.Revision = types.StringUnknown()
	data.TenantId = types.StringUnknown()
}
