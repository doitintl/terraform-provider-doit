package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_gcp_requirements"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
)

var _ datasource.DataSource = (*billingV2GcpRequirementsDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*billingV2GcpRequirementsDataSource)(nil)

// NewBillingV2GcpRequirementsDataSource creates a new GCP billing requirements data source instance.
func NewBillingV2GcpRequirementsDataSource() datasource.DataSource {
	return &billingV2GcpRequirementsDataSource{}
}

type billingV2GcpRequirementsDataSource struct {
	client *modelsv2.ClientWithResponses
}

type billingV2GcpRequirementsDataSourceModel struct {
	datasource_billing_v2_gcp_requirements.BillingV2GcpRequirementsModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *billingV2GcpRequirementsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_gcp_requirements"
}

func (d *billingV2GcpRequirementsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *billingV2GcpRequirementsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_billing_v2_gcp_requirements.BillingV2GcpRequirementsDataSourceSchema(ctx)

	s.Description = "Returns what to set up before connecting a Google Cloud billing account with `doit_billing_v2_gcp_account`: " +
		"the DoiT service account, the IAM roles to grant it and where, and the steps Google offers no API for. " +
		"The first read for a customer reserves its DoiT service account; later reads return the same account."
	s.MarkdownDescription = s.Description

	// The spec names the API's field.
	setDataSourceAttributeDescriptions(s.Attributes, map[string]string{
		"grants": "IAM roles to grant to `service_account_email` before connecting, always in this order.",
	})

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	rejectNullDataSourceCollectionElements(s.Attributes)
	resp.Schema = s
}

func (d *billingV2GcpRequirementsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data billingV2GcpRequirementsDataSourceModel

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

	// The only input is timeouts; an unknown one defers the read.
	if !req.Config.Raw.IsFullyKnown() {
		setBillingV2GcpRequirementsUnknown(ctx, &data)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	apiResp, err := d.client.ResolveGcpBillingRequirementsWithResponse(ctx, &modelsv2.ResolveGcpBillingRequirementsParams{})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading GCP Billing Requirements",
			apiErrorDetail("Could not resolve GCP billing requirements", err),
		)
		return
	}

	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading GCP Billing Requirements",
			fmt.Sprintf("Unable to resolve GCP billing requirements, status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	resp.Diagnostics.Append(mapBillingV2GcpRequirementsToModel(ctx, apiResp.JSON200, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
