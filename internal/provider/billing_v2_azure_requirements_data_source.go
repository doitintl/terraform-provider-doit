package provider

import (
	"context"
	"fmt"

	ds "github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_azure_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

var (
	_ datasource.DataSource              = (*billingV2AzureRequirementsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*billingV2AzureRequirementsDataSource)(nil)
)

// NewBillingV2AzureRequirementsDataSource creates the data source for the
// Azure billing onboarding requirements (onboarding API v2).
func NewBillingV2AzureRequirementsDataSource() datasource.DataSource {
	return &billingV2AzureRequirementsDataSource{}
}

type (
	billingV2AzureRequirementsDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	// billingV2AzureRequirementsDataSourceModel adds timeouts to the generated
	// model. The request has no body and no inputs.
	billingV2AzureRequirementsDataSourceModel struct {
		ds.BillingV2AzureRequirementsModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *billingV2AzureRequirementsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_azure_requirements"
}

// billingV2AzureStorageAccountNameDescription describes how the API derives
// the name: the lowercased customer ID while the customer has no Azure billing
// connection, then with the next free number appended, so the value changes
// once a subscription is connected with it.
const billingV2AzureStorageAccountNameDescription = "Globally unique name DoiT suggests for the next storage account that receives the billing exports. " +
	"It is the DoiT customer ID in lower case while the customer has no Azure billing subscription, " +
	"and the customer ID followed by the next free number (`2`, `3`, ...) after that. " +
	"The value therefore changes once a subscription is connected: when a storage account is named from it, " +
	"keep that name from following it, for example with `lifecycle { ignore_changes = [name] }`, " +
	"or the storage account is replaced on the next apply."

func (d *billingV2AzureRequirementsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := ds.BillingV2AzureRequirementsDataSourceSchema(ctx)

	s.Description = "Resolves what DoiT needs in an Azure subscription to onboard its billing (onboarding API v2): " +
		"the name and tags of the storage account that receives the Cost Management exports, " +
		"the Azure Lighthouse delegation that gives DoiT access to it, the default resource group, container and folder, " +
		"the settings the exports must have, and the steps to take before connecting the subscription. " +
		"Build these with the azurerm provider before connecting the subscription. The read has no side effects."
	s.MarkdownDescription = "Resolves what DoiT needs in an Azure subscription to onboard its billing (onboarding API v2): " +
		"the name and tags of the storage account that receives the Cost Management exports, " +
		"the Azure Lighthouse delegation that gives DoiT access to it, the default resource group, container and folder, " +
		"the settings the exports must have, and the steps to take before connecting the subscription. " +
		"The read has no side effects.\n\n" +
		"Build these with the `azurerm` provider (`azurerm_storage_account`, `azurerm_storage_container`, " +
		"`azurerm_lighthouse_definition`, `azurerm_lighthouse_assignment`, `azurerm_subscription_cost_management_export`) " +
		"before connecting the subscription. `storage_account_name` changes once a subscription is connected; see its description."

	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"storage_account_name": billingV2AzureStorageAccountNameDescription,
		"required_storage_account_tags": "Tags the storage account must have when a subscription is connected to it, or moved to it: " +
			"`doit-customer-id` set to the DoiT customer ID. Merge them into the `tags` of the storage account.",
		"prerequisites": "Steps to take in Azure before connecting the subscription, in order.",
	})

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *billingV2AzureRequirementsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *billingV2AzureRequirementsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data billingV2AzureRequirementsDataSourceModel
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

	// Only timeouts can be configured, so only an unknown timeout makes the
	// configuration not fully known.
	if !req.Config.Raw.IsFullyKnown() {
		setBillingV2AzureRequirementsUnknown(ctx, &data)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// dryRun is never sent.
	apiResp, err := d.client.ResolveAzureBillingRequirementsWithResponse(ctx, &modelsv2.ResolveAzureBillingRequirementsParams{})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Azure Billing Requirements",
			apiErrorDetail("Could not resolve the Azure billing onboarding requirements", err),
		)
		return
	}
	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Azure Billing Requirements",
			fmt.Sprintf("Could not resolve the Azure billing onboarding requirements, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	resp.Diagnostics.Append(mapBillingV2AzureRequirementsToModel(ctx, apiResp.JSON200, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
