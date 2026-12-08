package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_dimension"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*dimensionDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*dimensionDataSource)(nil)

func NewDimensionDataSource() datasource.DataSource {
	return &dimensionDataSource{}
}

type dimensionDataSource struct {
	client *models.ClientWithResponses
}

type dimensionDataSourceModel struct {
	datasource_dimension.DimensionModel
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (d *dimensionDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dimension"
}

func (d *dimensionDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*models.ClientWithResponses)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *models.ClientWithResponses, got: %T", req.ProviderData),
		)
		return
	}
	d.client = client
}

func (d *dimensionDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_dimension.DimensionDataSourceSchema(ctx)
	// No validator for the Attribute attribution tier types either: the API
	// lists them only on the dimensions list endpoint, and whether this lookup
	// resolves them is unverified (the CI tenant has no Attribute plan).
	if typeAttr, ok := s.Attributes["type"].(dsschema.StringAttribute); ok {
		typeAttr.Validators = append(typeAttr.Validators, deprecatedDimensionsTypeValidator{idHint: true})
		typeAttr.Description = appendDescriptionNote(typeAttr.Description, attributionTierDimensionPlainNote)
		typeAttr.MarkdownDescription = appendDescriptionNote(typeAttr.MarkdownDescription, attributionTierDimensionNote)
		s.Attributes["type"] = typeAttr
	}
	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *dimensionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state dimensionDataSourceModel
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

	// If required inputs are unknown (depend on resources not yet created),
	// set all computed attributes to unknown so consumers don't treat null as
	// a real value during planning.
	if state.Id.IsUnknown() || state.Type.IsUnknown() {
		state.Label = types.StringUnknown()
		state.Values = types.ListUnknown(datasource_dimension.ValuesValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}

	// Build query parameters
	params := &models.GetDimensionsParams{
		Type: models.DimensionsTypes(state.Type.ValueString()),
		Id:   state.Id.ValueString(),
	}

	apiResp, err := d.client.GetDimensionsWithResponse(ctx, params)
	if err != nil {
		resp.Diagnostics.AddError("Error reading dimension", err.Error())
		return
	}

	if apiResp.StatusCode() == 404 {
		resp.Diagnostics.AddError(
			"Dimension not found",
			fmt.Sprintf("Dimension with type %q and id %q not found", state.Type.ValueString(), state.Id.ValueString()),
		)
		return
	}

	if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error reading dimension",
			fmt.Sprintf("Unexpected status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)),
		)
		return
	}

	dimension := apiResp.JSON200

	// Map scalar fields — preserve user's configured type when the API
	// returns a canonical alias (e.g. user sends "allocation", API returns
	// "attribution_group"). Without this, re-reads would cause perpetual drift.
	// The id pairs with the type ("attribution" is looked up as id
	// "attribution" but comes back as "allocation_rule"), so it is normalized
	// the same way.
	userType := state.Type.ValueString()
	userID := state.Id.ValueString()
	state.Id = types.StringPointerValue(dimension.Id)
	if dimension.Id != nil {
		// The response may omit the type; the lookup resolved the requested
		// one, so it stands in for the type of the returned id.
		apiType := userType
		if dimension.Type != nil {
			apiType = string(*dimension.Type)
		}
		state.Id = types.StringValue(normalizeDimensionsID(*dimension.Id, userID, apiType, userType))
	}
	state.Label = types.StringPointerValue(dimension.Label)
	if dimension.Type != nil {
		state.Type = types.StringValue(normalizeDimensionsType(string(*dimension.Type), userType))
	}

	// Map values list
	if dimension.Values != nil && len(*dimension.Values) > 0 {
		valVals := make([]datasource_dimension.ValuesValue, 0, len(*dimension.Values))
		for _, v := range *dimension.Values {
			valVal, diags := datasource_dimension.NewValuesValue(
				datasource_dimension.ValuesValue{}.AttributeTypes(ctx),
				map[string]attr.Value{
					"cloud": types.StringPointerValue(v.Cloud),
					"value": types.StringPointerValue(v.Value),
				},
			)
			resp.Diagnostics.Append(diags...)
			valVals = append(valVals, valVal)
		}
		valuesList, diags := types.ListValueFrom(ctx, datasource_dimension.ValuesValue{}.Type(ctx), valVals)
		resp.Diagnostics.Append(diags...)
		state.Values = valuesList
	} else {
		emptyList, diags := types.ListValueFrom(ctx, datasource_dimension.ValuesValue{}.Type(ctx), []datasource_dimension.ValuesValue{})
		resp.Diagnostics.Append(diags...)
		state.Values = emptyList
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
