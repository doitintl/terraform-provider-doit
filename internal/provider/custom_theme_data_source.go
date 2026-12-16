package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_custom_theme"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*customThemeDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*customThemeDataSource)(nil)

func NewCustomThemeDataSource() datasource.DataSource {
	return &customThemeDataSource{}
}

type (
	customThemeDataSource struct {
		client *models.ClientWithResponses
	}
	customThemeDataSourceModel struct {
		datasource_custom_theme.CustomThemeModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *customThemeDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_custom_theme"
}

func (d *customThemeDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_custom_theme.CustomThemeDataSourceSchema(ctx)

	s.Description = "Retrieve a custom color theme by its ID."
	s.MarkdownDescription = s.Description

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *customThemeDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *customThemeDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data customThemeDataSourceModel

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
		data.PrimaryColor = types.StringUnknown()
		data.CreateTime = types.StringUnknown()
		data.UpdateTime = types.StringUnknown()
		data.Colors = datasource_custom_theme.NewColorsValueUnknown()
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// Call API to get custom theme
	themeResp, err := d.client.GetCustomThemeWithResponse(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Custom Theme",
			"Could not read custom theme ID "+data.Id.ValueString()+": "+err.Error(),
		)
		return
	}

	if themeResp.StatusCode() != 200 || themeResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Custom Theme",
			fmt.Sprintf("Could not read custom theme ID %s, status: %d, body: %s", data.Id.ValueString(), themeResp.StatusCode(), string(themeResp.Body)),
		)
		return
	}

	tv, diags := customThemeTerraformValue(ctx, themeResp.JSON200, customThemeAttrTypes(ctx))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_custom_theme.CustomThemeDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.CustomThemeModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
