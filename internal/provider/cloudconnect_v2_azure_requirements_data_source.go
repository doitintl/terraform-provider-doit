package provider

import (
	"context"
	"fmt"

	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_cloudconnect_v2_azure_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*cloudconnectV2AzureRequirementsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*cloudconnectV2AzureRequirementsDataSource)(nil)
)

// NewCloudconnectV2AzureRequirementsDataSource creates the data source for
// the Azure Cloud Connect requirements (onboarding API v2).
func NewCloudconnectV2AzureRequirementsDataSource() datasource.DataSource {
	return &cloudconnectV2AzureRequirementsDataSource{}
}

type (
	cloudconnectV2AzureRequirementsDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	// cloudconnectV2AzureRequirementsDataSourceModel adds the inputs of the
	// request body, which the generator leaves out, to the generated model.
	cloudconnectV2AzureRequirementsDataSourceModel struct {
		ds.CloudconnectV2AzureRequirementsModel
		FeatureIds types.Set      `tfsdk:"feature_ids"`
		Timeouts   timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *cloudconnectV2AzureRequirementsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloudconnect_v2_azure_requirements"
}

func (d *cloudconnectV2AzureRequirementsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := ds.CloudconnectV2AzureRequirementsDataSourceSchema(ctx)

	s.Description = "Resolves what an Azure management group needs for DoiT Cloud Connect (onboarding API v2): " +
		"DoiT's multi-tenant Microsoft Entra application, the built-in roles of the selected features, " +
		"the customer binding that each role assignment must carry as its description, and the setup script. " +
		"Use the output to create the service principal and the role assignments that doit_cloudconnect_v2_azure_management_group needs. " +
		"The read has no side effects."
	s.MarkdownDescription = "Resolves what an Azure management group needs for DoiT Cloud Connect (onboarding API v2): " +
		"DoiT's multi-tenant Microsoft Entra application, the built-in roles of the selected features, " +
		"the customer binding that each role assignment must carry as its description, and the setup script. " +
		"The read has no side effects.\n\n" +
		"Use the output to create the service principal of `identity.application_id` and, for each entry of `roles`, " +
		"a role assignment at the management group with `identity.customer_binding` as its description. " +
		"`doit_cloudconnect_v2_azure_management_group` can only connect the group once those exist.\n\n" +
		"~> Pin `policy_version` in configurations that build role assignments from this data source. " +
		"Without it the latest policy snapshot is used, and a new snapshot that adds roles changes the role assignments on the next plan."

	// Inputs of the request body. The generator builds the schema from the
	// response, where the echoed inputs are Computed.
	s.Attributes["tenant_id"] = cloudconnectV2RequirementsEchoedInput(
		"Microsoft Entra tenant ID (a UUID) of the management group. " +
			"Omit it, together with `management_group_id`, to discover the catalog; `identity.customer_binding` is null unless both are set. " +
			"The value is kept as configured.")
	s.Attributes["management_group_id"] = cloudconnectV2RequirementsEchoedInput(
		"ID of the Azure management group, as in `/providers/Microsoft.Management/managementGroups/<id>`. " +
			"Omit it, together with `tenant_id`, to discover the catalog; `identity.customer_binding` is null unless both are set. " +
			"The value is kept as configured.")
	s.Attributes["policy_version"] = cloudconnectV2RequirementsEchoedInput(
		"Policy snapshot version (`YYYY-MM-DD`) to resolve the roles against. " +
			"When omitted, the latest snapshot is used and this attribute shows its version. " +
			"Pin it in configurations that build role assignments from this data source, so that a new snapshot does not change them. " +
			"An unknown version fails with the list of supported versions.")
	s.Attributes["feature_ids"] = schema.SetAttribute{
		ElementType: types.StringType,
		Optional:    true,
		Description: "Cloud Connect features to resolve, such as `advisor`, `attribute`, `cloud-diagrams` or `composer`. " +
			"`core` is not an Azure feature. " +
			"Omit it, or set it to `[]`, to list every feature of the catalog in `features`; `roles` is then empty.",
		MarkdownDescription: "Cloud Connect features to resolve, such as `advisor`, `attribute`, `cloud-diagrams` or `composer`. " +
			"`core` is not an Azure feature. " +
			"Omit it, or set it to `[]`, to list every feature of the catalog in `features`; `roles` is then empty.",
	}

	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"catalog_version": "Version of the Cloud Connect feature catalog the requirements were resolved against.",
		"identity": "DoiT's multi-tenant Microsoft Entra application (`application_id`, the `client_id` of its service principal in your tenant) " +
			"and the customer binding (`customer_binding`). Every role assignment for DoiT at the management group must have the customer binding as its description, " +
			"or connecting the group fails. `customer_binding` is null unless `tenant_id` and `management_group_id` are both set.",
		"roles": "Built-in Azure roles that DoiT's application needs at the management group for the selected features, deduplicated and sorted. " +
			"`role_definition_id` is the role's GUID. Empty when no features are selected.",
		"features": "Evaluation of each selected feature, or of every feature of the catalog when `feature_ids` is omitted: " +
			"its `status`, the roles it needs and its health checks.",
		"artifacts": "Reference setup artifacts for the resolved requirements: an Azure CLI script (`kind = \"shell\"`) that creates the service principal and the role assignments. " +
			"`requirements_satisfied` is false while no features are selected or `tenant_id` or `management_group_id` is missing.",
		"follow_ups": "Steps DoiT or the customer runs after the role assignments exist.",
	})

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	rejectNullDataSourceCollectionElements(s.Attributes)
	resp.Schema = s
}

func (d *cloudconnectV2AzureRequirementsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *cloudconnectV2AzureRequirementsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data cloudconnectV2AzureRequirementsDataSourceModel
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

	// A configuration that is not fully known (a feature_ids element or a
	// management group ID from another resource) cannot be sent yet.
	if !req.Config.Raw.IsFullyKnown() {
		setCloudconnectV2AzureRequirementsUnknown(ctx, &data)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	body, diags := data.toCloudconnectV2AzureRequirementsRequest(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := d.client.ResolveAzureCloudConnectRequirementsWithResponse(ctx, &modelsv2.ResolveAzureCloudConnectRequirementsParams{}, body)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Azure Cloud Connect Requirements",
			apiErrorDetail("Could not resolve the Azure Cloud Connect requirements", err),
		)
		return
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Azure Cloud Connect Requirements",
			fmt.Sprintf("Could not resolve the Azure Cloud Connect requirements, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	resp.Diagnostics.Append(mapCloudconnectV2AzureRequirementsToModel(ctx, apiResp.JSON200, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
