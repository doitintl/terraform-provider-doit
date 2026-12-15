package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_allocation"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*allocationDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*allocationDataSource)(nil)

func NewAllocationDataSource() datasource.DataSource {
	return &allocationDataSource{}
}

type (
	allocationDataSource struct {
		client *models.ClientWithResponses
	}
	allocationDataSourceModel struct {
		datasource_allocation.AllocationModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (ds *allocationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_allocation"
}

func (ds *allocationDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_allocation.AllocationDataSourceSchema(ctx)

	// The API wording for rule.valueExtraction describes updating, which does not apply
	// to a read-only data source.
	if rule, ok := s.Attributes["rule"].(schema.SingleNestedAttribute); ok {
		if ve, ok := rule.Attributes["value_extraction"].(schema.SingleNestedAttribute); ok {
			ve.Description = "Extracts a value (for example a label or tag value) from the rows the rule matches."
			ve.MarkdownDescription = ve.Description
			rule.Attributes["value_extraction"] = ve
		}
		s.Attributes["rule"] = rule
	}

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (ds *allocationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	ds.client = clients.v1
}

func (ds *allocationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data allocationDataSourceModel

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
		data.FolderId = types.StringUnknown()
		data.Type = types.StringUnknown()
		data.AllocationType = types.StringUnknown()
		data.AnomalyDetection = types.BoolUnknown()
		data.CreateTime = types.Int64Unknown()
		data.UpdateTime = types.Int64Unknown()
		data.UnallocatedCosts = types.StringUnknown()
		data.Rule = datasource_allocation.NewRuleValueUnknown()
		data.Rules = types.ListUnknown(datasource_allocation.RulesValue{}.Type(ctx))
		data.Splits = types.ListUnknown(datasource_allocation.SplitsValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// Call API to get allocation
	allocationResp, err := ds.client.GetAllocationWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Allocation",
			"Could not read allocation ID "+data.Id.ValueString()+": "+err.Error(),
		)
		return
	}

	if allocationResp.StatusCode() != 200 {
		resp.Diagnostics.AddError(
			"Error Reading Allocation",
			fmt.Sprintf("Could not read allocation ID %s, status: %d, body: %s", data.Id.ValueString(), allocationResp.StatusCode(), string(allocationResp.Body)),
		)
		return
	}

	if allocationResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Allocation",
			"Received empty response body for allocation ID "+data.Id.ValueString(),
		)
		return
	}

	tv, diags := allocationTerraformValue(ctx, ds.client, allocationResp.JSON200, allocationAttrTypes(ctx))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_allocation.AllocationDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.AllocationModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
