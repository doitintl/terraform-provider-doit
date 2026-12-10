package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_billing_v2_gcp_account"
	modelsv2 "github.com/doitintl/terraform-provider-doit/internal/provider/models/v2"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*billingV2GcpAccountDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*billingV2GcpAccountDataSource)(nil)

// NewBillingV2GcpAccountDataSource creates a new GCP billing account connection data source instance.
func NewBillingV2GcpAccountDataSource() datasource.DataSource {
	return &billingV2GcpAccountDataSource{}
}

type billingV2GcpAccountDataSource struct {
	client *modelsv2.ClientWithResponses
}

type billingV2GcpAccountDataSourceModel struct {
	datasource_billing_v2_gcp_account.BillingV2GcpAccountModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *billingV2GcpAccountDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_v2_gcp_account"
}

func (d *billingV2GcpAccountDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v2
}

func (d *billingV2GcpAccountDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_billing_v2_gcp_account.BillingV2GcpAccountDataSourceSchema(ctx)

	if attr, ok := s.Attributes["id"].(schema.StringAttribute); ok {
		attr.Description = "The Google Cloud billing account ID of the connection to read."
		attr.MarkdownDescription = attr.Description
		s.Attributes["id"] = attr
	}

	if attr, ok := s.Attributes["status"].(schema.StringAttribute); ok {
		attr.Description = "Activation state: `pending` while DoiT activates the connection in the background, `active` once billing import is set up, `failed` (see `failure_reason`) when the activation or a disconnect did not finish."
		attr.MarkdownDescription = attr.Description
		s.Attributes["status"] = attr
	}

	s.Description = "Reads the connection of a Google Cloud billing account to DoiT, made with `doit_billing_v2_gcp_account` or in the DoiT console. " +
		"DoiT activates a connection in the background, which takes up to about 40 minutes; use `status` and `failure_reason` to check how far it is, for example in a `check` block. " +
		"The read fails when the billing account is not connected."
	s.MarkdownDescription = s.Description

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *billingV2GcpAccountDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data billingV2GcpAccountDataSourceModel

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

	if !req.Config.Raw.IsFullyKnown() {
		data.BillingAccountId = types.StringUnknown()
		data.ExportProjectId = types.StringUnknown()
		data.ExportDatasetId = types.StringUnknown()
		data.Status = types.StringUnknown()
		data.FailureReason = types.StringUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	id := data.Id.ValueString()

	apiResp, err := d.client.GetGcpBillingAccountWithResponse(ctx, id, &modelsv2.GetGcpBillingAccountParams{})
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading GCP Billing Account",
			apiErrorDetail("Could not read GCP billing account connection "+id, err),
		)
		return
	}

	if apiResp.StatusCode() == 404 {
		resp.Diagnostics.AddError(
			"GCP Billing Account Not Found",
			fmt.Sprintf("The Google Cloud billing account %s is not connected to DoiT.", id),
		)
		return
	}

	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading GCP Billing Account",
			fmt.Sprintf("Could not read GCP billing account connection %s, status: %d, body: %s", id, apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	account := apiResp.JSON200
	data.BillingAccountId = types.StringValue(account.BillingAccountId)
	data.ExportProjectId = types.StringPointerValue(account.ExportProjectId)
	data.ExportDatasetId = types.StringPointerValue(account.ExportDatasetId)
	data.FailureReason = types.StringPointerValue(account.FailureReason)
	data.Status = types.StringNull()
	if account.Status != nil {
		data.Status = types.StringValue(string(*account.Status))
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
