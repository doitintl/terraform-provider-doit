package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_custom_themes"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*customThemesDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*customThemesDataSource)(nil)

func NewCustomThemesDataSource() datasource.DataSource {
	return &customThemesDataSource{}
}

type (
	customThemesDataSource struct {
		client *models.ClientWithResponses
	}
	customThemesDataSourceModel struct {
		datasource_custom_themes.CustomThemesModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *customThemesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_custom_themes"
}

func (d *customThemesDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_custom_themes.CustomThemesDataSourceSchema(ctx)

	s.Description = "List all custom color themes."
	s.MarkdownDescription = s.Description

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *customThemesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *customThemesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data customThemesDataSourceModel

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
		data.RowCount = types.Int64Unknown()
		data.Themes = types.ListUnknown(datasource_custom_themes.ThemesValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	// List API has no inputs to check for unknown — no pagination params.

	apiResp, err := d.client.ListCustomThemesWithResponse(ctx)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Custom Themes",
			fmt.Sprintf("Unable to read custom themes: %v", err),
		)
		return
	}

	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Custom Themes",
			fmt.Sprintf("API returned status %d: %s", apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	result := apiResp.JSON200

	// Deterministic rowCount fallback
	var allThemes []models.CustomTheme
	if result.Themes != nil {
		allThemes = *result.Themes
	}

	if result.RowCount != nil {
		data.RowCount = types.Int64Value(int64(*result.RowCount))
	} else {
		data.RowCount = types.Int64Value(int64(len(allThemes)))
	}

	values, diags := convertGeneratedList(ctx, allThemes, datasource_custom_themes.ThemesValue{}.Type(ctx),
		customThemeAttrTypes(ctx), customThemeTerraformValue)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Themes = values
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
