package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_budget"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*budgetDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*budgetDataSource)(nil)

func NewBudgetDataSource() datasource.DataSource {
	return &budgetDataSource{}
}

type (
	budgetDataSource struct {
		client *models.ClientWithResponses
	}
	budgetDataSourceModel struct {
		datasource_budget.BudgetModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *budgetDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_budget"
}

func (d *budgetDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_budget.BudgetDataSourceSchema(ctx)

	// public: the generated description says that legacy budgets can return an
	// empty string, but Read maps it to null (not shared domain-wide).
	if attr, ok := s.Attributes["public"].(schema.StringAttribute); ok {
		desc := "Access for everyone in the customer's domain: `editor` or `viewer`, or null when the budget is not shared domain-wide. " +
			"Budgets saved before the API validated this value can return `owner`."
		attr.Description = desc
		attr.MarkdownDescription = desc
		s.Attributes["public"] = attr
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *budgetDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *budgetDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data budgetDataSourceModel

	// Read Terraform configuration data into the model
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

	// If ID is unknown (depends on a resource not yet created), set all computed
	// attributes to unknown so consumers don't treat null as a real value during planning.
	if data.Id.IsUnknown() {
		data.Name = types.StringUnknown()
		data.Description = types.StringUnknown()
		data.Amount = types.Float64Unknown()
		data.CurrentPeriodAmount = types.Float64Unknown()
		data.AllowGrowth = types.BoolUnknown()
		data.Rollover = datasource_budget.NewRolloverValueUnknown()
		data.Currency = types.StringUnknown()
		data.Type = types.StringUnknown()
		data.TimeInterval = types.StringUnknown()
		data.StartPeriod = types.Int64Unknown()
		data.EndPeriod = types.Int64Unknown()
		data.Metric = types.StringUnknown()
		data.GrowthPerPeriod = types.Float64Unknown()
		data.UsePrevSpend = types.BoolUnknown()
		data.Public = types.StringUnknown()
		data.DataSource = types.StringUnknown()
		data.CreateTime = types.Int64Unknown()
		data.UpdateTime = types.Int64Unknown()
		data.CurrentUtilization = types.Float64Unknown()
		data.ForecastedUtilization = types.Float64Unknown()
		data.Alerts = types.ListUnknown(datasource_budget.AlertsValue{}.Type(ctx))
		data.Collaborators = types.ListUnknown(datasource_budget.CollaboratorsValue{}.Type(ctx))
		data.Recipients = types.ListUnknown(types.StringType)
		data.RecipientsSlackChannels = types.ListUnknown(datasource_budget.RecipientsSlackChannelsValue{}.Type(ctx))
		data.Scopes = types.ListUnknown(datasource_budget.ScopesValue{}.Type(ctx))
		data.SeasonalAmounts = types.ListUnknown(types.Float64Type)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// Call API to get budget
	budgetResp, err := d.client.GetBudgetWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Budget",
			"Could not read budget ID "+data.Id.ValueString()+": "+err.Error(),
		)
		return
	}

	if budgetResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error Reading Budget",
			fmt.Sprintf("Could not read budget ID %s, status: %d, body: %s", data.Id.ValueString(), budgetResp.StatusCode(), string(budgetResp.Body)),
		)
		return
	}

	if budgetResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Budget",
			"Received empty response body for budget ID "+data.Id.ValueString(),
		)
		return
	}

	tv, diags := budgetTerraformValue(ctx, budgetResp.JSON200, budgetAttrTypes(ctx))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_budget.BudgetDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.BudgetModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
