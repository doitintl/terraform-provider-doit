package provider

import (
	"context"
	"fmt"

	"github.com/doitintl/terraform-provider-doit/internal/provider/datasource_sharing"
	"github.com/doitintl/terraform-provider-doit/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = (*sharingDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*sharingDataSource)(nil)

func NewSharingDataSource() datasource.DataSource {
	return &sharingDataSource{}
}

type (
	sharingDataSource struct {
		client *models.ClientWithResponses
	}
	sharingDataSourceModel struct {
		datasource_sharing.SharingModel
		Timeouts timeouts.Value `tfsdk:"timeouts"`
	}
)

func (d *sharingDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sharing"
}

func (d *sharingDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	s := datasource_sharing.SharingDataSourceSchema(ctx)

	// Override the generated description which says "Manage" (inherited from the
	// resource's OpenAPI tag) — this is a read-only data source.
	desc := "Retrieve permissions associated with specified Cloud Analytics resources."
	s.Description = desc
	s.MarkdownDescription = desc

	s.Attributes["timeouts"] = timeouts.Attributes(ctx)

	resp.Schema = s
}

func (d *sharingDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	clients, diags := dataSourceClients(req.ProviderData)
	resp.Diagnostics.Append(diags...)
	if clients == nil {
		return
	}
	d.client = clients.v1
}

func (d *sharingDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data sharingDataSourceModel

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

	// If either input is unknown (depends on a resource not yet created),
	// set all computed attributes to unknown so consumers don't treat null as
	// a real value during planning.
	if data.ResourceType.IsUnknown() || data.ResourceId.IsUnknown() {
		data.Id = types.StringUnknown()
		data.Name = types.StringUnknown()
		data.Description = types.StringUnknown()
		data.CreateTime = types.Int64Unknown()
		data.UpdateTime = types.Int64Unknown()
		data.Public = types.StringUnknown()
		data.Permissions = types.ListUnknown(datasource_sharing.PermissionsValue{}.Type(ctx))
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
		return
	}

	resType := models.GetResourcePermissionParamsResourceType(data.ResourceType.ValueString())
	resID := data.ResourceId.ValueString()

	getResp, err := d.client.GetResourcePermissionWithResponse(ctx, resType, resID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Resource Sharing",
			fmt.Sprintf("Could not read resource permissions for %s/%s: %s", data.ResourceType.ValueString(), resID, err.Error()),
		)
		return
	}

	if getResp.StatusCode() == 404 {
		resp.Diagnostics.AddError(
			"Resource not found",
			fmt.Sprintf("No %s resource found with ID %s", data.ResourceType.ValueString(), resID),
		)
		return
	}

	if getResp.StatusCode() != 200 || getResp.JSON200 == nil {
		resp.Diagnostics.AddError(
			"Error Reading Resource Sharing",
			fmt.Sprintf("Could not read resource permissions for %s/%s, status: %d, body: %s",
				data.ResourceType.ValueString(), resID, getResp.StatusCode(), string(getResp.Body)),
		)
		return
	}

	tv, diags := sharingTerraformValue(ctx, getResp.JSON200, sharingAttrTypes(ctx), data.ResourceType, data.ResourceId)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	targetTypes := schemaAttrTypes(datasource_sharing.SharingDataSourceSchema(ctx).Attributes)
	resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.SharingModel)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
