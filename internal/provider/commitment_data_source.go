package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_commitment"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*commitmentDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*commitmentDataSource)(nil)

func NewCommitmentDataSource() datasource.DataSource {
	return &commitmentDataSource{}
}

type commitmentDataSource struct {
	client *models.ClientWithResponses
}

type commitmentDataSourceModel struct {
	datasource_commitment.CommitmentModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (ds *commitmentDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_commitment"
}

func (ds *commitmentDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	ds.client = clients.v1
}

func (ds *commitmentDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_commitment.CommitmentDataSourceSchema(ctx)

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
	resp.Schema.Description = "Retrieves details of a specific commitment contract."
	resp.Schema.MarkdownDescription = resp.Schema.Description
}

func (ds *commitmentDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state commitmentDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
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

	// If ID is unknown (depends on a resource not yet created), set all computed
	// attributes to unknown so consumers don't treat null as a real value during planning.
	if state.Id.IsUnknown() {
		state.Name = types.StringUnknown()
		state.Currency = types.StringUnknown()
		state.CloudProvider = types.StringUnknown()
		state.CreateTime = types.Int64Unknown()
		state.UpdateTime = types.Int64Unknown()
		state.TotalCommitmentValue = types.Float64Unknown()
		state.TotalCurrentAttainment = types.Float64Unknown()
		state.TotalForecastValue = types.Float64Unknown()
		state.TotalMarketplaceSpend = types.Float64Unknown()
		state.StartDate = types.StringUnknown()
		state.EndDate = types.StringUnknown()
		state.Periods = types.ListUnknown(datasource_commitment.PeriodsValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}

	id := state.Id.ValueString()
	apiResp, err := ds.client.GetCommitmentWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading commitment", err.Error())
		return
	}
	if apiResp.StatusCode() == 404 {
		resp.Diagnostics.AddError("Commitment not found",
			fmt.Sprintf("Commitment with ID %s not found", id))
		return
	}
	if apiResp.JSON200 == nil {
		resp.Diagnostics.AddError("Unexpected API response",
			fmt.Sprintf("Status: %d, Body: %s", apiResp.StatusCode(), string(apiResp.Body)))
		return
	}

	// The lookup ID is authoritative even if the response omits or changes it.
	resp.Diagnostics.Append(mapCommitmentToModel(ctx, apiResp.JSON200, state.Id, &state.CommitmentModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
