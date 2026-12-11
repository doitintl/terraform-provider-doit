package provider

import (
	"context"
	"fmt"
	"maps"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_azure_subscription"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ datasource.DataSource              = (*billingV2AzureSubscriptionDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*billingV2AzureSubscriptionDataSource)(nil)
)

// NewBillingV2AzureSubscriptionDataSource creates the Azure billing
// subscription data source.
func NewBillingV2AzureSubscriptionDataSource() datasource.DataSource {
	return &billingV2AzureSubscriptionDataSource{}
}

type (
	billingV2AzureSubscriptionDataSource struct {
		client *modelsv2.ClientWithResponses
	}
	billingV2AzureSubscriptionDataSourceModel struct {
		datasource_billing_v2_azure_subscription.BillingV2AzureSubscriptionModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

// billingV2AzureSubscriptionDataSourceDescriptions replace the spec's text for
// the attributes of a connection where it names API fields or operations
// instead of Terraform attributes. doit_billing_v2_azure_subscriptions uses
// them for its items.
var billingV2AzureSubscriptionDataSourceDescriptions = map[string]string{
	"subscription_id": "ID (a UUID) of the Azure subscription whose Cost Management exports DoiT ingests, in lower case " +
		"(the API stores it in lower case, whatever the spelling it was connected with).",
	"storage_account":  "Name of the Azure storage account that receives the exports.",
	"resource_group":   "Resource group of the storage account, in the spelling the connection was first made with.",
	"container":        "Blob container that receives the exports.",
	"directory_prefix": "Folder in the container under which DoiT looks for the export manifests.",
	"directory": "Folder of the `ActualCost` export that DoiT ingests (`<directory_prefix>/<export name>`), " +
		"as discovered when the connection was made or last moved.",
	"focus_directory": "Folder of the `FocusCost` export that DoiT ingests for amortized costs, " +
		"as discovered when the connection was made or last moved; unset when there is none.",
	"amortized_cost_enabled": "Whether DoiT ingests amortized costs, that is whether `focus_directory` is set.",
	"is_billing_ingested": "Whether DoiT's daily billing import has read the exports from the current location. `false` after the connection " +
		"is made and after a move of the storage account, resource group or container, and `true` after the next import (usually within 24 hours). " +
		"It changes in the background; a `postcondition` on this data source can check it.",
	"etag": "Current ETag of the connection. It changes when the storage location or the discovered exports change; " +
		"the billing import does not change it.",
	"create_time": "When the connection was created. Unset for connections made before the API recorded it.",
}

func (d *billingV2AzureSubscriptionDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_azure_subscription"
}

func (d *billingV2AzureSubscriptionDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *billingV2AzureSubscriptionDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_billing_v2_azure_subscription.BillingV2AzureSubscriptionDataSourceSchema(ctx)

	s.Description = "Reads the Azure billing connection (onboarding API v2) of a Microsoft Azure subscription by its subscription ID: " +
		"the storage location of its Cost Management exports, the exports DoiT discovered and whether DoiT has ingested them. " +
		"It reads connections made with doit_billing_v2_azure_subscription as well as in the DoiT console."
	s.MarkdownDescription = "Reads the Azure billing connection (onboarding API v2) of a Microsoft Azure subscription by its subscription ID: " +
		"the storage location of its Cost Management exports, the exports DoiT discovered and whether DoiT has ingested them.\n\n" +
		"It reads connections made with `doit_billing_v2_azure_subscription` as well as in the DoiT console. " +
		"A subscription without a billing connection fails with a not-found error; to read all connections, use `doit_billing_v2_azure_subscriptions`."

	descriptions := map[string]string{
		"id": "ID (a UUID) of the Azure subscription, the `id` of `doit_billing_v2_azure_subscription`. " +
			"The API matches it without case; the spelling in the configuration is kept, and `subscription_id` holds the lower-case form.",
	}
	maps.Copy(descriptions, billingV2AzureSubscriptionDataSourceDescriptions)
	setDataSourceAttributeDescriptions(s.Attributes, descriptions)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)
	resp.Schema = s
}

func (d *billingV2AzureSubscriptionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data billingV2AzureSubscriptionDataSourceModel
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
		setBillingV2AzureSubscriptionDataSourceUnknown(&data.BillingV2AzureSubscriptionModel)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// An id that is not a UUID gets 400 validation_failed, which the retry
	// client returns as an error (checked 2026-12-11).
	id := data.Id.ValueString()
	getResp, err := d.client.GetAzureBillingSubscriptionWithResponse(ctx, id, &modelsv2.GetAzureBillingSubscriptionParams{})
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Azure Billing Subscription",
			apiErrorDetail("Could not read the Azure billing connection of subscription "+id, err)+billingV2AzureEntitlementHint(err))
		return
	}
	// The API answers 404 not_found for a subscription without a billing
	// connection (checked 2026-12-11).
	if getResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Azure Billing Subscription Not Found",
			fmt.Sprintf("No Azure billing connection exists for subscription %q, status: %d, body: %s\n"+
				"To list the connected subscriptions, use doit_billing_v2_azure_subscriptions.",
				id, getResp.StatusCode(), string(getResp.Body)))
		return
	}
	if getResp.StatusCode() != 200 || getResp.JSON200 == nil {
		resp.Diagnostics.AddError("Error Reading Azure Billing Subscription",
			fmt.Sprintf("Could not read the Azure billing connection of subscription %s, status: %d, body: %s",
				id, getResp.StatusCode(), string(getResp.Body)))
		return
	}

	resp.Diagnostics.Append(mapBillingV2AzureSubscriptionToDataSourceModel(ctx, getResp.JSON200, &data.BillingV2AzureSubscriptionModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapBillingV2AzureSubscriptionToDataSourceModel maps a connection with the
// resource's mapper and converts the result into the data source's types. id,
// the input, keeps the spelling of the configuration: the API returns it in
// lower case. subscription_id holds the API's lower-case spelling.
func mapBillingV2AzureSubscriptionToDataSourceModel(ctx context.Context, apiResp *modelsv2.AzureBillingSubscription, data *datasource_billing_v2_azure_subscription.BillingV2AzureSubscriptionModel) diag.Diagnostics {
	configuredID := data.Id
	tv, diags := billingV2AzureSubscriptionTerraformValue(ctx, apiResp)
	if diags.HasError() {
		return diags
	}
	obj, d := convertGeneratedValue[basetypes.ObjectValue](ctx, tv, billingV2AzureSubscriptionDataSourceObjectType(ctx))
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}
	diags.Append(obj.As(ctx, data, basetypes.ObjectAsOptions{})...)
	data.Id = configuredID
	return diags
}

// billingV2AzureSubscriptionDataSourceObjectType is the object type of the
// data source's generated schema (without timeouts).
func billingV2AzureSubscriptionDataSourceObjectType(ctx context.Context) basetypes.ObjectType {
	s := datasource_billing_v2_azure_subscription.BillingV2AzureSubscriptionDataSourceSchema(ctx)
	attrTypes := make(map[string]attr.Type, len(s.Attributes))
	for name, a := range s.Attributes {
		attrTypes[name] = a.GetType()
	}
	return basetypes.ObjectType{AttrTypes: attrTypes}
}

// setBillingV2AzureSubscriptionDataSourceUnknown marks every attribute that a
// read takes from the API unknown. id, the input, is left as configured.
func setBillingV2AzureSubscriptionDataSourceUnknown(data *datasource_billing_v2_azure_subscription.BillingV2AzureSubscriptionModel) {
	data.AmortizedCostEnabled = types.BoolUnknown()
	data.Container = types.StringUnknown()
	data.CreateTime = types.StringUnknown()
	data.Directory = types.StringUnknown()
	data.DirectoryPrefix = types.StringUnknown()
	data.Etag = types.StringUnknown()
	data.FocusDirectory = types.StringUnknown()
	data.IsBillingIngested = types.BoolUnknown()
	data.ResourceGroup = types.StringUnknown()
	data.StorageAccount = types.StringUnknown()
	data.SubscriptionId = types.StringUnknown()
}
